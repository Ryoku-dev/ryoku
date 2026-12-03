package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"
)

var errOniContainment = errors.New("Oni cannot safely contain commands on this system")

type oniMachineFrame struct {
	State   string `json:"state"`
	Text    string `json:"text,omitempty"`
	Command string `json:"command,omitempty"`
	ID      uint64 `json:"id,omitempty"`
}

type oniMachine struct {
	mu       sync.Mutex
	enabled  bool
	full     bool
	id       uint64
	approval uint64
	steps    int
	question string
	history  string
	pending  string
	ctx      context.Context
	stop     context.CancelFunc
	frame    oniMachineFrame
	topic    *stateTopic
	run      func(context.Context, json.RawMessage) (json.RawMessage, error)
	execute  func(context.Context, string) (string, error)
}

func (m *oniMachine) publishLocked(frame oniMachineFrame) {
	m.frame = frame
	if m.topic != nil {
		data, _ := json.Marshal(frame)
		m.topic.publish(data)
	}
}

func (m *oniMachine) configure(enabled, full bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.enabled, m.full = enabled, full
	if !enabled {
		m.cancelLocked()
	}
}

func (m *oniMachine) cancelLocked() {
	if m.stop != nil {
		m.stop()
		m.stop = nil
	}
	m.id++
	m.pending, m.question, m.history = "", "", ""
	m.publishLocked(oniMachineFrame{State: "idle"})
}

func (m *oniMachine) cancel() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cancelLocked()
}

func (m *oniMachine) start(question string) error {
	question = strings.TrimSpace(question)
	if question == "" || len(question) > 2000 || !utf8.ValidString(question) {
		return errors.New("Enter a question up to 2,000 bytes")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.enabled {
		return errors.New("Turn on Oni in Settings")
	}
	m.cancelLocked()
	m.ctx, m.stop = context.WithTimeout(context.Background(), 3*time.Minute)
	m.question, m.steps = question, 0
	id := m.id
	m.publishLocked(oniMachineFrame{State: "thinking", ID: id})
	go m.plan(m.ctx, id)
	return nil
}

func (m *oniMachine) plan(ctx context.Context, id uint64) {
	m.mu.Lock()
	if !m.enabled || m.id != id || ctx.Err() != nil {
		m.mu.Unlock()
		return
	}
	question, history := m.question, m.history
	m.mu.Unlock()
	input, _ := json.Marshal(map[string]string{"action": "machine", "text": question, "context": history})
	run := m.run
	if run == nil {
		run = oniRunBackend
	}
	response, err := run(ctx, input)
	var envelope struct {
		Result string `json:"result"`
	}
	var step struct {
		Kind    string `json:"kind"`
		Text    string `json:"text"`
		Command string `json:"command"`
	}
	if err == nil {
		err = json.Unmarshal(response, &envelope)
	}
	if err == nil {
		err = json.Unmarshal([]byte(envelope.Result), &step)
	}
	if err == nil && (len(step.Text) == 0 || len(step.Text) > 6000 || !utf8.ValidString(step.Text) || (step.Kind != "answer" && step.Kind != "command") || (step.Kind == "command" && (strings.TrimSpace(step.Command) == "" || len(step.Command) > 2000 || !utf8.ValidString(step.Command) || strings.IndexFunc(step.Command, unicode.IsControl) >= 0))) {
		err = errors.New("Oni returned an invalid machine step")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.enabled || m.id != id || ctx.Err() != nil {
		return
	}
	if err != nil {
		m.publishLocked(oniMachineFrame{State: "error", Text: err.Error(), ID: id})
		return
	}
	if step.Kind == "answer" {
		m.pending = ""
		m.publishLocked(oniMachineFrame{State: "done", Text: step.Text, ID: id})
		return
	}
	if m.steps >= 6 {
		m.publishLocked(oniMachineFrame{State: "error", Text: "Oni reached the step limit. Ask again to continue.", ID: id})
		return
	}
	m.pending = step.Command
	m.approval++
	if m.full {
		m.executeLocked(ctx, id)
	} else {
		m.publishLocked(oniMachineFrame{State: "approval", Text: step.Text, Command: step.Command, ID: m.approval})
	}
}

func (m *oniMachine) approve(id uint64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.enabled || m.approval != id || m.pending == "" || m.frame.State != "approval" || m.ctx == nil || m.ctx.Err() != nil {
		return errors.New("This action is no longer available")
	}
	m.executeLocked(m.ctx, m.id)
	return nil
}

func (m *oniMachine) executeLocked(ctx context.Context, id uint64) {
	command := m.pending
	m.pending = ""
	m.steps++
	m.publishLocked(oniMachineFrame{State: "running", Text: "Running the approved command…", Command: command, ID: id})
	go func() {
		run := m.execute
		if run == nil {
			run = oniMachineCommand
		}
		output, err := run(ctx, command)
		m.mu.Lock()
		if !m.enabled || m.id != id || ctx.Err() != nil {
			m.mu.Unlock()
			return
		}
		if errors.Is(err, errOniContainment) {
			m.publishLocked(oniMachineFrame{State: "error", Text: err.Error(), ID: id})
			m.mu.Unlock()
			return
		}
		if err != nil {
			output += "\nCommand failed: " + err.Error()
		}
		output = strings.Map(func(r rune) rune {
			if unicode.IsControl(r) && r != '\n' && r != '\t' {
				return -1
			}
			return r
		}, output)
		if len(output) > 5500 {
			output = output[:5500]
			for !utf8.ValidString(output) {
				output = output[:len(output)-1]
			}
		}
		if m.history != "" {
			m.history += "\n\n"
		}
		m.history += fmt.Sprintf("Command: %s\nOutput: %s", command, output)
		if len(m.history) > 8000 {
			m.history = m.history[len(m.history)-8000:]
			for !utf8.ValidString(m.history) {
				m.history = m.history[1:]
			}
		}
		m.publishLocked(oniMachineFrame{State: "thinking", ID: id})
		m.mu.Unlock()
		m.plan(ctx, id)
	}()
}

type oniBoundedOutput struct{ bytes.Buffer }

func (b *oniBoundedOutput) Write(p []byte) (int, error) {
	n := len(p)
	if left := 6000 - b.Len(); left > 0 {
		if len(p) > left {
			p = p[:left]
		}
		_, _ = b.Buffer.Write(p)
	}
	return n, nil
}

func oniMachineCommand(parent context.Context, command string) (string, error) {
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()
	data, err := os.ReadFile("/proc/self/cgroup")
	if err != nil {
		return "", errOniContainment
	}
	var group string
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "0::/") {
			group = filepath.Join("/sys/fs/cgroup", strings.TrimPrefix(line, "0::/"))
			break
		}
	}
	if group == "" {
		return "", errOniContainment
	}
	dir, err := os.MkdirTemp(group, "oni-")
	if err != nil {
		return "", errOniContainment
	}
	defer os.Remove(dir)
	handle, err := os.Open(dir)
	if err != nil {
		return "", errOniContainment
	}
	defer handle.Close()
	kill := func() error { return os.WriteFile(filepath.Join(dir, "cgroup.kill"), []byte("1"), 0200) }
	killHandle, err := os.OpenFile(filepath.Join(dir, "cgroup.kill"), os.O_WRONLY, 0)
	if err != nil {
		return "", errOniContainment
	}
	_ = killHandle.Close()
	defer kill()
	cmd := exec.CommandContext(ctx, "/usr/bin/setpriv", "--no-new-privs", "--", "/bin/sh", "-c", command)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, UseCgroupFD: true, CgroupFD: int(handle.Fd())}
	cmd.Cancel = kill
	cmd.WaitDelay = time.Second
	var out oniBoundedOutput
	cmd.Stdout, cmd.Stderr = &out, &out
	err = cmd.Run()
	if ctx.Err() != nil {
		return out.String(), ctx.Err()
	}
	return out.String(), err
}

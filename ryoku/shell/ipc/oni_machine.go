package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

type oniMachineFrame struct {
	State   string `json:"state"`
	Text    string `json:"text,omitempty"`
	Command string `json:"command,omitempty"`
	ID      uint64 `json:"id,omitempty"`
}

type oniMachine struct {
	mu       sync.Mutex
	enabled  bool
	id       uint64
	approval uint64
	ctx      context.Context
	stop     context.CancelFunc
	pending  chan bool
	frame    oniMachineFrame
	topic    *stateTopic
	watch    func(oniMachineFrame)
	run      func(context.Context, json.RawMessage) (json.RawMessage, error)
}

func (m *oniMachine) publishLocked(frame oniMachineFrame) {
	m.frame = frame
	if m.topic != nil {
		data, _ := json.Marshal(frame)
		m.topic.publish(data)
	}
	if m.watch != nil {
		go m.watch(frame)
	}
}

func (m *oniMachine) configure(enabled bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.enabled = enabled
	if !enabled {
		m.cancelLocked()
	}
}

func (m *oniMachine) cancelLocked() {
	if m.pending != nil {
		m.pending <- false
		m.pending = nil
	}
	if m.stop != nil {
		m.stop()
		m.stop = nil
	}
	m.id++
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
	ctx, stop := context.WithTimeout(context.Background(), 310*time.Second)
	m.ctx, m.stop = ctx, stop
	id := m.id
	m.publishLocked(oniMachineFrame{State: "thinking", ID: id})
	go m.ask(ctx, id, question)
	return nil
}

func (m *oniMachine) authorize(argv []string) error {
	if len(argv) == 0 || len(argv) > 256 {
		return errors.New("Invalid command")
	}
	parts := make([]string, len(argv))
	size := 0
	for i, arg := range argv {
		size += len(arg)
		if size > 60*1024 || !utf8.ValidString(arg) || strings.IndexByte(arg, 0) >= 0 {
			return errors.New("Invalid command")
		}
		parts[i] = strconv.Quote(arg)
	}
	if argv[0] == "" {
		return errors.New("Invalid command")
	}
	m.mu.Lock()
	if !m.enabled || m.stop == nil || m.ctx == nil || m.ctx.Err() != nil || m.frame.State != "thinking" || m.pending != nil {
		m.mu.Unlock()
		return errors.New("Open the Oni assistant to approve this command, or enable full access in Settings")
	}
	m.approval++
	id, ctx := m.approval, m.ctx
	pending := make(chan bool, 1)
	m.pending = pending
	m.publishLocked(oniMachineFrame{
		State: "approval", ID: id,
		Text:    "Your selected harness wants to run a command as your user.",
		Command: strings.Join(parts, " "),
	})
	m.mu.Unlock()

	timer := time.NewTimer(90 * time.Second)
	defer timer.Stop()
	allowed := false
	select {
	case allowed = <-pending:
	case <-ctx.Done():
	case <-timer.C:
	}
	m.mu.Lock()
	if m.pending == pending {
		m.pending = nil
		if m.enabled && m.ctx == ctx && ctx.Err() == nil {
			m.publishLocked(oniMachineFrame{State: "thinking", ID: m.id})
		}
	}
	m.mu.Unlock()
	if !allowed || ctx.Err() != nil {
		return errors.New("Command was not approved")
	}
	return nil
}

func (m *oniMachine) approve(id uint64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.enabled || m.pending == nil || m.approval != id || m.frame.State != "approval" || m.ctx == nil || m.ctx.Err() != nil {
		return errors.New("This action is no longer available")
	}
	pending := m.pending
	m.pending = nil
	m.publishLocked(oniMachineFrame{State: "thinking", ID: m.id})
	pending <- true
	return nil
}

func (m *oniMachine) ask(ctx context.Context, id uint64, question string) {
	input, _ := json.Marshal(map[string]string{"text": question})
	run := m.run
	if run == nil {
		run = oniRunSelectedHarness
	}
	response, err := run(ctx, input)
	var answer struct {
		Text string `json:"text"`
	}
	if err == nil {
		err = json.Unmarshal(response, &answer)
	}
	if err == nil && (strings.TrimSpace(answer.Text) == "" || len(answer.Text) > 128*1024 || !utf8.ValidString(answer.Text)) {
		err = errors.New("The selected harness returned an invalid answer")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.enabled || m.id != id || ctx.Err() != nil {
		return
	}
	if m.stop != nil {
		m.stop()
		m.stop = nil
	}
	if err != nil {
		m.publishLocked(oniMachineFrame{State: "error", Text: err.Error(), ID: id})
		return
	}
	m.publishLocked(oniMachineFrame{State: "done", Text: answer.Text, ID: id})
}

type oniMachineOutput struct {
	bytes.Buffer
	overflow bool
}

func (b *oniMachineOutput) Write(p []byte) (int, error) {
	n := len(p)
	if remaining := 256*1024 - b.Len(); remaining < len(p) {
		b.overflow = true
		if remaining > 0 {
			_, _ = b.Buffer.Write(p[:remaining])
		}
	} else {
		_, _ = b.Buffer.Write(p)
	}
	return n, nil
}

func oniRunSelectedHarness(ctx context.Context, input json.RawMessage) (json.RawMessage, error) {
	cmd := exec.CommandContext(ctx, "ryoku-oni", "ask")
	cmd.Stdin = bytes.NewReader(input)
	var stdout, stderr oniMachineOutput
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		message := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(stderr.String()), "ryoku-oni:"))
		if message == "" {
			message = "Could not start the selected harness"
		}
		return nil, errors.New(message)
	}
	if stdout.overflow || !json.Valid(stdout.Bytes()) {
		return nil, errors.New("The selected harness returned an invalid response")
	}
	return append(json.RawMessage(nil), stdout.Bytes()...), nil
}

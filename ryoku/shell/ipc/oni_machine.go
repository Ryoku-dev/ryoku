package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

type oniMachineFrame struct {
	State    string   `json:"state"`
	Text     string   `json:"text,omitempty"`
	Command  string   `json:"command,omitempty"`
	ID       uint64   `json:"id,omitempty"`
	Approval string   `json:"approval,omitempty"`
	Options  []string `json:"options,omitempty"`
}

// oniMachineApproval is an approval from onid as the machine view shows it.
type oniMachineApproval struct {
	ID      string
	Title   string
	Subject string
	Options []string
	Arrived time.Time
}

type oniMachine struct {
	mu      sync.Mutex
	enabled bool
	id      uint64
	started time.Time
	ctx     context.Context
	stop    context.CancelFunc
	frame   oniMachineFrame
	topic   *stateTopic
	watch   func(oniMachineFrame)
	run     func(context.Context, json.RawMessage) (json.RawMessage, error)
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
	m.ctx, m.stop, m.started = ctx, stop, time.Now()
	id := m.id
	m.publishLocked(oniMachineFrame{State: "thinking", ID: id})
	go m.ask(ctx, id, question)
	return nil
}

// syncApprovals shows, while a run is waiting on its harness, the oldest
// approval onid raised since the run began, and returns to thinking once none
// is left. Answers go back through oni.approval.answer.
func (m *oniMachine) syncApprovals(pending []oniMachineApproval) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.enabled || m.stop == nil || m.ctx == nil || m.ctx.Err() != nil {
		return
	}
	if m.frame.State != "thinking" && m.frame.State != "approval" {
		return
	}
	for _, approval := range pending {
		if approval.Arrived.Before(m.started) {
			continue
		}
		if m.frame.State != "approval" || m.frame.Approval != approval.ID {
			m.publishLocked(oniMachineFrame{
				State: "approval", ID: m.id, Approval: approval.ID,
				Text: approval.Title, Command: approval.Subject, Options: approval.Options,
			})
		}
		return
	}
	if m.frame.State == "approval" {
		m.publishLocked(oniMachineFrame{State: "thinking", ID: m.id})
	}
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

// oniRunSelectedHarness runs one ask from the bar. --remember puts the prompt
// in the recent asks, which onid keeps; an ask a harness makes does not.
func oniRunSelectedHarness(ctx context.Context, input json.RawMessage) (json.RawMessage, error) {
	cmd := exec.CommandContext(ctx, "ryoni", "ask", "--remember")
	cmd.Stdin = bytes.NewReader(input)
	var stdout, stderr oniMachineOutput
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		message := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(stderr.String()), "ryoni:"))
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

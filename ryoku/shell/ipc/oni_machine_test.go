package main

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func machineState(t *testing.T, m *oniMachine, want string) oniMachineFrame {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		m.mu.Lock()
		frame := m.frame
		m.mu.Unlock()
		if frame.State == want {
			return frame
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("machine did not reach %s", want)
	return oniMachineFrame{}
}

func TestOniMachineUsesSelectedHarness(t *testing.T) {
	m := &oniMachine{run: func(_ context.Context, raw json.RawMessage) (json.RawMessage, error) {
		var input map[string]string
		if err := json.Unmarshal(raw, &input); err != nil {
			return nil, err
		}
		if input["text"] != "What uses disk?" || len(input) != 1 {
			return nil, errors.New("unexpected request")
		}
		return json.RawMessage(`{"text":"Photos use the most space."}`), nil
	}}
	m.configure(true)
	if err := m.start("  What uses disk?  "); err != nil {
		t.Fatal(err)
	}
	if got := machineState(t, m, "done"); got.Text != "Photos use the most space." {
		t.Fatalf("answer: %+v", got)
	}
}

func TestOniMachineReportsHarnessErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		run  func(context.Context, json.RawMessage) (json.RawMessage, error)
		want string
	}{
		{"not selected", func(context.Context, json.RawMessage) (json.RawMessage, error) {
			return nil, errors.New("Choose a harness in Settings")
		}, "Choose a harness in Settings"},
		{"empty answer", func(context.Context, json.RawMessage) (json.RawMessage, error) {
			return json.RawMessage(`{"text":""}`), nil
		}, "invalid answer"},
		{"invalid response", func(context.Context, json.RawMessage) (json.RawMessage, error) {
			return json.RawMessage(`{`), nil
		}, "unexpected end"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := &oniMachine{run: tc.run}
			m.configure(true)
			if err := m.start("Check memory"); err != nil {
				t.Fatal(err)
			}
			if got := machineState(t, m, "error"); !strings.Contains(got.Text, tc.want) {
				t.Fatalf("error: %+v", got)
			}
		})
	}
}

func TestOniMachineKillCancelsAndRejects(t *testing.T) {
	started := make(chan struct{})
	stopped := make(chan struct{})
	m := &oniMachine{run: func(ctx context.Context, _ json.RawMessage) (json.RawMessage, error) {
		close(started)
		<-ctx.Done()
		close(stopped)
		return nil, ctx.Err()
	}}
	m.configure(true)
	if err := m.start("Check memory"); err != nil {
		t.Fatal(err)
	}
	<-started
	m.configure(false)
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("kill did not cancel request")
	}
	if err := m.start("Check memory"); err == nil {
		t.Fatal("disabled Oni accepted request")
	}
	machineState(t, m, "idle")
}

func TestOniMachineRejectsInvalidQuestion(t *testing.T) {
	m := &oniMachine{}
	m.configure(true)
	for _, question := range []string{"", " \n", strings.Repeat("x", 2001), string([]byte{0xff})} {
		if err := m.start(question); err == nil {
			t.Fatalf("accepted invalid question %q", question)
		}
	}
}

func TestOniMachineRequiresVisibleCommandApproval(t *testing.T) {
	started := make(chan struct{})
	m := &oniMachine{run: func(ctx context.Context, _ json.RawMessage) (json.RawMessage, error) {
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	}}
	m.configure(true)
	if err := m.authorize([]string{"/bin/echo", "before"}); err == nil {
		t.Fatal("approved without an active assistant")
	}
	if err := m.start("Run the requested command"); err != nil {
		t.Fatal(err)
	}
	<-started
	result := make(chan error, 1)
	go func() { result <- m.authorize([]string{"/bin/echo", "hello\nworld"}) }()
	frame := machineState(t, m, "approval")
	if frame.Command != `"/bin/echo" "hello\nworld"` {
		t.Fatalf("command is not fully visible and escaped: %q", frame.Command)
	}
	select {
	case err := <-result:
		t.Fatalf("returned before user approval: %v", err)
	default:
	}
	if err := m.approve(frame.ID + 1); err == nil {
		t.Fatal("accepted an unrelated approval")
	}
	if err := m.approve(frame.ID); err != nil {
		t.Fatal(err)
	}
	if err := <-result; err != nil {
		t.Fatalf("approved command denied: %v", err)
	}
	if err := m.approve(frame.ID); err == nil {
		t.Fatal("replayed approval")
	}
	go func() { result <- m.authorize([]string{"/bin/echo", "second"}) }()
	second := machineState(t, m, "approval")
	if second.ID == frame.ID {
		t.Fatal("reused approval ID")
	}
	m.cancel()
	if err := <-result; err == nil {
		t.Fatal("allowed a cancelled command")
	}
	if err := m.approve(second.ID); err == nil {
		t.Fatal("approved a cancelled command")
	}
}

func TestOniMachineApprovalThroughBus(t *testing.T) {
	started := make(chan struct{})
	m := &oniMachine{run: func(ctx context.Context, _ json.RawMessage) (json.RawMessage, error) {
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	}}
	d := &daemon{oni: &oniService{enabled: true}, oniMachine: m}
	d.startOni()
	m.configure(true)
	defer m.cancel()
	if err := m.start("Inspect disk"); err != nil {
		t.Fatal(err)
	}
	<-started
	requester := shellHello(t, d)
	user := shellHello(t, d)
	requester.send(map[string]any{
		"op": "call", "id": 1, "method": "oni.machine.authorize",
		"args": map[string]any{"argv": []string{"/usr/bin/du", "-sh", "/home"}},
	})
	frame := machineState(t, m, "approval")
	if frame.Command != `"/usr/bin/du" "-sh" "/home"` {
		t.Fatalf("command: %q", frame.Command)
	}
	user.send(map[string]any{
		"op": "call", "id": 2, "method": "oni.machine.approve",
		"args": map[string]any{"id": frame.ID},
	})
	if reply := user.next(); reply.Op != "reply" || !reply.OK {
		t.Fatalf("approval reply: %+v", reply)
	}
	reply := requester.next()
	var result struct {
		Allowed bool `json:"allowed"`
	}
	if reply.Op != "reply" || !reply.OK || json.Unmarshal(reply.Result, &result) != nil || !result.Allowed {
		t.Fatalf("authorization reply: %+v", reply)
	}
}

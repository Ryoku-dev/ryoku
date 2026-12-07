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

func TestOniMachineShowsLinkApprovals(t *testing.T) {
	started := make(chan struct{})
	m := &oniMachine{run: func(ctx context.Context, _ json.RawMessage) (json.RawMessage, error) {
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	}}
	m.configure(true)
	defer m.cancel()
	board := newOniApprovals(&daemon{}, m)
	link, onid, reader := oniTestLink(t, board, nil, nil)
	before := strings.Repeat("0", 32)
	oniSendLine(t, onid, oniApprovalLine(before, time.Now().Add(time.Minute).Unix(), "once", "deny"))
	oniWait(t, func() bool { return len(oniPendingIDs(t, board)) == 1 })
	if err := m.start("Free some disk space"); err != nil {
		t.Fatal(err)
	}
	<-started
	if frame := machineState(t, m, "thinking"); frame.Approval != "" {
		t.Fatalf("an approval from before the run took the bar: %+v", frame)
	}

	first := strings.Repeat("a", 32)
	oniSendLine(t, onid, oniApprovalLine(first, time.Now().Add(time.Minute).Unix(), "once", "deny"))
	frame := machineState(t, m, "approval")
	if frame.Approval != first || frame.Text != "Run a command" || frame.Command != "du -sh /home" || strings.Join(frame.Options, ",") != "once,deny" {
		t.Fatalf("approval frame: %+v", frame)
	}
	if err := board.answer(first, "always"); err == nil {
		t.Fatal("accepted a verdict the approval did not offer")
	}
	if err := board.answer(first, "once"); err != nil {
		t.Fatal(err)
	}
	if line := oniReadLine(t, onid, reader); line != `{"t":"answer","id":"`+first+`","verdict":"once"}` {
		t.Fatalf("onid heard %s", line)
	}
	machineState(t, m, "thinking")
	if err := board.answer(first, "once"); err == nil {
		t.Fatal("answered the same approval twice")
	}

	second := strings.Repeat("b", 32)
	oniSendLine(t, onid, oniApprovalLine(second, time.Now().Add(time.Minute).Unix(), "once"))
	if frame := machineState(t, m, "approval"); frame.Approval != second {
		t.Fatalf("second approval: %+v", frame)
	}
	oniSendLine(t, onid, `{"t":"approval.end","id":"`+second+`"}`)
	machineState(t, m, "thinking")

	third := strings.Repeat("c", 32)
	oniSendLine(t, onid, oniApprovalLine(third, time.Now().Unix()+2, "once"))
	if frame := machineState(t, m, "approval"); frame.Approval != third {
		t.Fatalf("third approval: %+v", frame)
	}
	oniWait(t, func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return m.frame.State == "thinking"
	})
	link.close()
}

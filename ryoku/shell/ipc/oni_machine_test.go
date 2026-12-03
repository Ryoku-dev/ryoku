package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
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

func TestOniMachineApprovalAndFullAccess(t *testing.T) {
	var calls, executions atomic.Int32
	m := &oniMachine{
		run: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			n := calls.Add(1)
			var input map[string]string
			if err := json.Unmarshal(raw, &input); err != nil {
				return nil, err
			}
			var step string
			if n == 1 || n == 3 {
				step = `{"kind":"command","text":"Inspect disk","command":"printf sample"}`
			} else {
				if !strings.Contains(input["context"], "sample") {
					return nil, fmt.Errorf("missing command output")
				}
				step = `{"kind":"answer","text":"Disk inspected"}`
			}
			b, _ := json.Marshal(map[string]string{"result": step})
			return b, nil
		},
		execute: func(context.Context, string) (string, error) { executions.Add(1); return "sample", nil },
	}
	m.configure(true, false)
	if err := m.start("What uses disk?"); err != nil {
		t.Fatal(err)
	}
	frame := machineState(t, m, "approval")
	if executions.Load() != 0 || frame.Command != "printf sample" {
		t.Fatalf("command ran before approval: %+v", frame)
	}
	if err := m.approve(frame.ID + 1); err == nil {
		t.Fatal("accepted stale approval")
	}
	if err := m.approve(frame.ID); err != nil {
		t.Fatal(err)
	}
	if got := machineState(t, m, "done"); got.Text != "Disk inspected" {
		t.Fatalf("answer: %+v", got)
	}
	m.configure(true, true)
	if err := m.start("Inspect again"); err != nil {
		t.Fatal(err)
	}
	machineState(t, m, "done")
	if executions.Load() != 2 {
		t.Fatalf("full access did not run command: %d", executions.Load())
	}
	m.cancel()
}

func TestOniMachineKillCancelsAndRejects(t *testing.T) {
	started := make(chan struct{})
	stopped := make(chan struct{})
	m := &oniMachine{run: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
		close(started)
		<-ctx.Done()
		close(stopped)
		return nil, ctx.Err()
	}}
	m.configure(true, false)
	if err := m.start("Check memory"); err != nil {
		t.Fatal(err)
	}
	<-started
	m.configure(false, false)
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("kill did not cancel request")
	}
	if err := m.start("Check memory"); err == nil {
		t.Fatal("disabled Oni accepted request")
	}
	if got := machineState(t, m, "idle"); got.Command != "" {
		t.Fatalf("retained command: %+v", got)
	}
}

func TestOniMachineApprovalCannotBeReplayed(t *testing.T) {
	var calls, executions atomic.Int32
	m := &oniMachine{
		run: func(context.Context, json.RawMessage) (json.RawMessage, error) {
			n := calls.Add(1)
			step := `{"kind":"command","text":"Inspect","command":"printf first"}`
			if n == 2 {
				step = `{"kind":"command","text":"Inspect again","command":"printf second"}`
			}
			if n > 2 {
				step = `{"kind":"answer","text":"Done"}`
			}
			b, _ := json.Marshal(map[string]string{"result": step})
			return b, nil
		},
		execute: func(context.Context, string) (string, error) { executions.Add(1); return "ok", nil },
	}
	m.configure(true, false)
	if err := m.start("Inspect"); err != nil {
		t.Fatal(err)
	}
	first := machineState(t, m, "approval")
	if err := m.approve(first.ID); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(time.Second)
	var second oniMachineFrame
	for time.Now().Before(deadline) {
		m.mu.Lock()
		second = m.frame
		m.mu.Unlock()
		if second.State == "approval" && second.ID != first.ID {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if second.State != "approval" || second.ID == first.ID {
		t.Fatal("second approval not issued")
	}
	if err := m.approve(first.ID); err == nil {
		t.Fatal("old approval authorized a new command")
	}
	if executions.Load() != 1 {
		t.Fatal("second command ran without approval")
	}
	m.cancel()
	if err := m.approve(second.ID); err == nil {
		t.Fatal("cancelled approval was accepted")
	}
}

func TestOniMachineCommandCancellation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	out, err := oniMachineCommand(ctx, "/usr/bin/setsid /bin/sleep 20 & echo $!; wait")
	if err != nil && strings.Contains(err.Error(), "cannot safely contain") {
		t.Skip("cgroup delegation unavailable")
	}
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 2*time.Second {
		t.Fatalf("child process not cancelled: %v", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(out))
	if err != nil {
		t.Fatalf("detached child PID: %q: %v", out, err)
	}
	for until := time.Now().Add(time.Second); ; time.Sleep(10 * time.Millisecond) {
		stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
		if os.IsNotExist(err) || (err == nil && strings.Contains(string(stat), ") Z ")) {
			break
		}
		if time.Now().After(until) {
			_ = syscall.Kill(pid, syscall.SIGKILL)
			t.Fatalf("detached child %d survived cancellation", pid)
		}
	}
}

func TestOniMachineInspectsSyntheticDisk(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "photos"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "photos", "sample"), make([]byte, 8192), 0600); err != nil {
		t.Fatal(err)
	}
	out, err := oniMachineCommand(context.Background(), "/usr/bin/du -x -k -d 1 "+dir)
	if errors.Is(err, errOniContainment) {
		t.Skip("cgroup delegation unavailable")
	}
	if err != nil || !strings.Contains(out, filepath.Join(dir, "photos")) {
		t.Fatalf("disk inspection: %q %v", out, err)
	}
}

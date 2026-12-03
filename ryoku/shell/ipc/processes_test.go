package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestProcessStatWithParentheses(t *testing.T) {
	// state through rss: indices 11/12 are CPU time, 17 threads, 19 start, 21 RSS.
	line := "42 (a ) tricky name) S 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20 21"
	name, ticks, threads, start, rss, err := parseProcessStat(line)
	if err != nil || name != "a ) tricky name" || ticks != 23 || threads != 17 || start != 19 || rss != 21 {
		t.Fatalf("unexpected stat: %q %d %d %d %d %v", name, ticks, threads, start, rss, err)
	}
	if _, _, _, _, _, err := parseProcessStat("bad"); err == nil {
		t.Fatal("accepted malformed stat")
	}
}

func TestProcessSnapshotOnlyOwnUID(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "stat"), []byte("cpu 1 2 3 4 5 6 7 8 99 99\n"), 0600); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "42")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	line := "42 (name) S 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20 21"
	if err := os.WriteFile(filepath.Join(dir, "stat"), []byte(line), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "cmdline"), []byte("hello\x00world\x00"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "comm"), []byte("name\n"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := readProcessSnapshot(root, os.Geteuid())
	if err != nil || got.TotalTicks != 36 || len(got.Processes) != 1 || got.Processes[0].Key != "42:19" || got.Processes[0].Cmdline != "hello world" {
		t.Fatalf("snapshot: %+v %v", got, err)
	}
	got, err = readProcessSnapshot(root, os.Geteuid()+1)
	if err != nil || len(got.Processes) != 0 {
		t.Fatalf("foreign process leaked: %+v %v", got, err)
	}
	matched, err := findOwnProcesses(root, os.Geteuid(), "name")
	if err != nil || len(matched) != 1 || matched[0].Key != "42:19" {
		t.Fatalf("find: %+v %v", matched, err)
	}
	matched, err = findOwnProcesses(root, os.Geteuid()+1, "name")
	if err != nil || len(matched) != 0 {
		t.Fatalf("foreign match: %+v %v", matched, err)
	}
	if _, err := findOwnProcesses(root, os.Geteuid(), "../bad"); err == nil {
		t.Fatal("accepted invalid name")
	}
}

func TestProcessSignalIdentityAndScope(t *testing.T) {
	if err := signalOwnedProcess(os.Getpid(), "1", "TERM"); err == nil {
		t.Fatal("signalled daemon")
	}
	if os.Geteuid() == 0 {
		t.Skip("privileged daemon intentionally cannot signal")
	}
	cmd := exec.Command("/usr/bin/sleep", "30")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	p, err := ownProcess("/proc", cmd.Process.Pid, os.Geteuid())
	if err != nil {
		t.Fatal(err)
	}
	if err := signalOwnedProcess(p.PID, p.Start+"0", "TERM"); err == nil {
		t.Fatal("accepted recycled identity")
	}
	if err := signalOwnedProcess(p.PID, p.Start, "STOP"); err == nil {
		t.Fatal("accepted unsupported signal")
	}
	if err := signalOwnedProcess(p.PID, p.Start, "TERM"); err != nil {
		if strings.Contains(fmt.Sprint(err), "function not implemented") {
			t.Skip("pidfd unavailable")
		}
		t.Fatal(err)
	}
}

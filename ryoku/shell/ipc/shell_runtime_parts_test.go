package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestPartRuntimeRunsWhileSelectedAndStopsAfter(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", filepath.Join(dir, "state"))
	pidFile := filepath.Join(dir, "pid")
	start := filepath.Join(dir, "start")
	script := "#!/bin/sh\necho \"$$ $RYOKU_RUNTIME_MANAGED $PARTS_MODE\" > " + pidFile + "\nexec sleep 30\n"
	if err := os.WriteFile(start, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	item := shellItem{ID: "parts", Category: "subshells", Dir: dir, InUse: true, RuntimeInUse: true, Prepared: true,
		Runtime: shellRuntime{Start: start}, Env: map[string]string{"PARTS_MODE": "on"}}
	d := &daemon{quit: make(chan struct{})}
	t.Cleanup(func() { close(d.quit) })

	d.reconcilePartRuntimes(&shellIndex{Active: "base", Items: []shellItem{item}})
	var pid int
	deadline := time.Now().Add(5 * time.Second)
	for pid == 0 && time.Now().Before(deadline) {
		if raw, err := os.ReadFile(pidFile); err == nil {
			fields := strings.Fields(string(raw))
			if len(fields) == 3 && fields[1] == "1" && fields[2] == "on" {
				pid, _ = strconv.Atoi(fields[0])
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	if pid == 0 {
		t.Fatal("part runtime never started with its env")
	}

	// The active item's runtime is the desktop; it never runs as a part.
	d.reconcilePartRuntimes(&shellIndex{Active: "parts", Items: []shellItem{item}})
	for time.Now().Before(deadline.Add(5*time.Second)) && syscall.Kill(pid, 0) == nil {
		time.Sleep(20 * time.Millisecond)
	}
	if syscall.Kill(pid, 0) == nil {
		t.Fatal("deselected part runtime is still running")
	}
	d.partRuntimes.mu.Lock()
	defer d.partRuntimes.mu.Unlock()
	if len(d.partRuntimes.runs) != 0 {
		t.Fatalf("runs left = %v", d.partRuntimes.runs)
	}
}

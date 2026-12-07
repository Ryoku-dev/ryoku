package shield

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// insideReport is the mode in which the test binary, run inside the shield,
// leaves an orphaned sleep behind and waits until its stdin closes.
const insideReport = "shield-inside-report"

func orphanAndWait(length string) int {
	if err := exec.Command("/bin/sh", "-c", "sleep "+length+" &").Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Println("ready")
	_, _ = io.Copy(io.Discard, os.Stdin)
	return 0
}

// findProcess waits for the process whose arguments are exactly args.
func findProcess(t *testing.T, args ...string) int {
	t.Helper()
	want := strings.Join(args, "\x00") + "\x00"
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		entries, _ := os.ReadDir("/proc")
		for _, e := range entries {
			pid, err := strconv.Atoi(e.Name())
			if err != nil {
				continue
			}
			if cmdline, err := os.ReadFile(filepath.Join("/proc", e.Name(), "cmdline")); err == nil && string(cmdline) == want {
				return pid
			}
		}
	}
	t.Fatalf("no process runs %q", args)
	return 0
}

func TestInside(t *testing.T) {
	isolate(t)
	level := Probe()
	if level.Name == LevelNone {
		t.Skipf("the shield cannot work on this machine: %s", strings.Join(level.Reasons, " "))
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	sleep, err := exec.LookPath("sleep")
	if err != nil {
		t.Skip("no sleep program here")
	}
	tag := func(n int) string { return fmt.Sprintf("3600.%d%d", os.Getpid(), n) }

	root := t.TempDir()
	p := Profile{Home: mkdir(t, root, "home"), Workspace: mkdir(t, root, "work"), Env: []string{"PATH=/usr/bin:/bin"}}
	cmd, err := Command(p, self, []string{self, insideReport, tag(1)})
	if err != nil {
		t.Fatal(err)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { stdin.Close(); _ = cmd.Wait() })
	if line, err := bufio.NewReader(stdout).ReadString('\n'); err != nil || line != "ready\n" {
		t.Fatalf("the shielded helper said %q, %v", line, err)
	}
	helper := findProcess(t, self, insideReport, tag(1))
	orphan := findProcess(t, "sleep", tag(1))
	if parent, err := parentOf("/proc/" + strconv.Itoa(orphan)); err != nil || parent == helper {
		t.Fatalf("the sleep was not orphaned: parent %d, %v", parent, err)
	}
	if !Inside(helper) {
		t.Error("a shielded process reads as outside")
	}
	if !Inside(orphan) {
		t.Error("a process orphaned inside the shield reads as outside")
	}

	ordinary := exec.Command(sleep, tag(2))
	if err := ordinary.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ordinary.Process.Kill(); _ = ordinary.Wait() })
	if Inside(ordinary.Process.Pid) || Inside(os.Getpid()) {
		t.Error("an ordinary process reads as inside")
	}

	// Another program's bubblewrap sandbox, without Oni's hand-over.
	args := slices.Concat(namespaceArgs(false), filesystemArgs("/run"), []string{"--", sleep, tag(3)})
	foreign := exec.Command(BwrapPath, args...)
	if err := foreign.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = foreign.Process.Kill(); _ = foreign.Wait() })
	if Inside(findProcess(t, sleep, tag(3))) {
		t.Error("a process in a bubblewrap sandbox that is not Oni's reads as inside")
	}

	if !Inside(1 << 30) {
		t.Error("a missing process reads as outside")
	}
}

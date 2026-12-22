package agentdesktop

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// inFront says which process has the window in front.
func inFront(t *testing.T, pid int) {
	old := frontPid
	frontPid = func(context.Context) (int, error) { return pid, nil }
	t.Cleanup(func() { frontPid = old })
}

// inTerminal runs a program on a new terminal held by this test, as a
// terminal's window holds its own, with some of the terminal's modes off.
func inTerminal(t *testing.T, off uint32, argv ...string) {
	t.Helper()
	fd, err := unix.Open("/dev/ptmx", unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Skip("no terminals here: ", err)
	}
	master := os.NewFile(uintptr(fd), "ptmx")
	n, err := unix.IoctlGetInt(fd, unix.TIOCGPTN)
	if err != nil || unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0) != nil {
		t.Fatal("no terminal number", err)
	}
	slave, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", n), os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	mode, err := unix.IoctlGetTermios(int(slave.Fd()), unix.TCGETS)
	if err != nil {
		t.Fatal(err)
	}
	mode.Lflag &^= off
	if err := unix.IoctlSetTermios(int(slave.Fd()), unix.TCSETS, mode); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	cmd.Env = append(os.Environ(), "TERM=xterm")
	cmd.SysProcAttr = &unix.SysProcAttr{Setsid: true, Setctty: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	slave.Close()
	go func() {
		for buf := make([]byte, 4096); ; {
			if _, err := master.Read(buf); err != nil {
				return
			}
		}
	}()
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait(); _ = master.Close() })
}

func waitTyping(t *testing.T, want string) {
	t.Helper()
	got, held := "", 0 // a program that starts has the plain modes for a moment
	for range 60 {
		if got = typingInto(os.Getpid()); got != want {
			held = 0
		} else if held++; held == 8 {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("typing goes to %q, want %q", got, want)
}

func TestATerminalTellsWhenSomethingWaitsForAPassword(t *testing.T) {
	if got := typingInto(os.Getpid()); got != "" {
		t.Skipf("this process already holds a terminal: %s", got)
	}
	cases := []struct {
		name, want string
		off        uint32
		argv       []string
	}{
		{"a program that shows what is typed", typingOpen, 0, []string{"cat"}},
		{"a password prompt, whatever it says", typingSecret, unix.ECHO, []string{"cat"}},
		{"a program that reads keys out of sight", typingUnknown, unix.ECHO | unix.ICANON, []string{"cat"}},
		{"a shell at its prompt", typingOpen, 0, []string{"bash", "--norc"}},
		{"a shell with its own start file", typingOpen, 0, []string{"bash", "--rcfile", "/dev/null"}},
		{"a script that hides keys one by one", typingUnknown, unix.ECHO | unix.ICANON, []string{"bash", "-c", "read -r x; true"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			inTerminal(t, c.off, c.argv...)
			waitTyping(t, c.want)
		})
	}
	// fish's first start has one: it is in front with the shell but reads no keys
	t.Run("a helper without the terminal", func(t *testing.T) {
		rc := t.TempDir() + "/rc"
		if err := os.WriteFile(rc, []byte("set +m\nsleep 20 </dev/null >/dev/null 2>&1 &\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		inTerminal(t, 0, "bash", "--rcfile", rc, "-i")
		waitTyping(t, typingOpen)
	})
	t.Run("a prompt in one tab counts for the window", func(t *testing.T) {
		inTerminal(t, 0, "cat")
		inTerminal(t, unix.ECHO, "cat")
		inTerminal(t, unix.ECHO|unix.ICANON, "cat")
		waitTyping(t, typingSecret)
	})
}

// The prompt can appear after the last look, so the keyboard asks once more.
func TestNothingIsTypedAtAPasswordPrompt(t *testing.T) {
	allowedBox(t)
	began := slowKeyboard(t)
	inTerminal(t, unix.ECHO, "cat")
	waitTyping(t, typingSecret)
	inFront(t, os.Getpid())
	for tool, args := range map[string]map[string]any{"type": {"text": "hunter2"}, "key": {"keys": "h"}} {
		for _, known := range mcpTools() {
			if known.Name != tool {
				continue
			}
			if _, err := known.run(context.Background(), args); err == nil || !strings.Contains(err.Error(), "waits for a password") {
				t.Errorf("%s: %v", tool, err)
			}
		}
	}
	if _, err := runType(context.Background(), []string{"hunter2"}); err == nil {
		t.Error("the operation typed it")
	}
	// kitty takes text through its socket, past the keyboard
	id := fmt.Sprintf("%d-1", os.Getpid())
	if err := os.WriteFile(filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), fmt.Sprintf("kitty-%d.sock", os.Getpid())), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := typeInTerminal(context.Background(), []string{id, "hunter2", "nothing"}); !errors.Is(err, errWaitsForSecret) {
		t.Errorf("terminal.type: %v", err)
	}
	if _, err := os.Stat(began); err == nil {
		t.Error("the keyboard ran")
	}
}

func TestTypedTextPressesNoEditingKeys(t *testing.T) {
	allowedBox(t)
	began := slowKeyboard(t)
	for _, text := range []string{"ls\b\brm x", "\x7f", "\x1b"} {
		if err := typeText(context.Background(), text); err == nil {
			t.Errorf("%q was typed", text)
		}
	}
	if _, err := os.Stat(began); err == nil {
		t.Error("the keyboard ran")
	}
}

// A question about one of several buttons in a picture shows which one.
func TestPointingShowsAPlaceAndTouchesNothing(t *testing.T) {
	allowedBox(t)
	old, seen := announceCursor, cursorEvent{}
	announceCursor = func(e cursorEvent) { seen = e }
	t.Cleanup(func() { announceCursor = old })
	dir, _ := agentRuntime()
	if err := saveCapture(capture{Path: dir + "/look-1.jpg", Output: "DP-1", Width: 2560, Height: 1440, ImageWidth: 1280, ImageHeight: 720, Scale: 0.5}); err != nil {
		t.Fatal(err)
	}
	for _, tool := range mcpTools() {
		if tool.Name == "point" {
			if _, err := tool.run(context.Background(), map[string]any{"x": 100.0, "y": 50.0, "label": "Delete"}); err != nil {
				t.Fatal(err)
			}
		}
	}
	if seen.X != 200 || seen.Y != 100 || seen.Action != "ask" || seen.Label != "Delete" {
		t.Errorf("showed %+v", seen)
	}
}

func TestOnlyLeavingAPromptIsAllowed(t *testing.T) {
	for chord, want := range map[string]bool{"a": false, "ctrl+v": false, "shift+insert": false, "enter": false, "ctrl+shift+c": false, "nonsense+x": false,
		"ctrl+c": true, "escape": true} {
		if leavesPrompt(chord) != want {
			t.Errorf("%s: %v", chord, !want)
		}
	}
}

func TestWordsOfOtherWindowsAreMarked(t *testing.T) {
	window := []int{100, 100, 400, 300}
	if outside([]int{110, 110, 60, 12}, window) || !outside([]int{520, 110, 60, 12}, window) || outside([]int{520, 110, 60, 12}, nil) {
		t.Fatal("a word is placed in the wrong window")
	}
}

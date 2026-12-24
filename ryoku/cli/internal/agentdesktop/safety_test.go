package agentdesktop

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func allowedBox(t *testing.T) string {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	ownerWatching.Do(func() {})
	ownerInputAt.Store(0)
	if err := setAgentSetting("computer_use", "true"); err != nil {
		t.Fatal(err)
	}
	dir, err := agentRuntime()
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// slowKeyboard stands in for wtype: it says it began, then types for 5 s.
func slowKeyboard(t *testing.T) (began string) {
	t.Helper()
	bin := t.TempDir()
	began = filepath.Join(bin, "began")
	if err := os.WriteFile(filepath.Join(bin, "wtype"), []byte("#!/bin/sh\necho x >>'"+began+"'\nexec sleep 5\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	inFront(t, 0)
	return began
}

func waitForFile(t *testing.T, path string) {
	t.Helper()
	for range 200 {
		if _, err := os.Stat(path); err == nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("never began")
}

// A long text went on being typed for a minute after the owner stopped it.
func TestStopCutsTypingShort(t *testing.T) {
	allowedBox(t)
	began := slowKeyboard(t)
	done := make(chan error, 1)
	go func() { done <- typeText(context.Background(), strings.Repeat("a", 5000)) }()
	waitForFile(t, began)
	if err := os.WriteFile(stopPath(), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "owner stopped computer use") {
			t.Errorf("stopped with %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Error("typing went on after stop")
	}
}

// A cancelled call ends, and one waiting behind it never starts.
func TestCancelledCallsEnd(t *testing.T) {
	allowedBox(t)
	began := slowKeyboard(t)
	in, say := io.Pipe()
	hear, out := io.Pipe()
	go func() { _ = serveMCP(in, out); out.Close() }()
	send := func(line string) { _, _ = io.WriteString(say, line+"\n") }
	start := time.Now()
	send(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"type","arguments":{"text":"one"}}}`)
	waitForFile(t, began)
	send(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"type","arguments":{"text":"two"}}}`)
	send(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":2}}`)
	send(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":1}}`)
	lines := bufio.NewScanner(hear)
	for range 2 {
		var reply struct{ Result struct{ IsError bool } }
		if !lines.Scan() || json.Unmarshal(lines.Bytes(), &reply) != nil || !reply.Result.IsError {
			t.Fatalf("got %q", lines.Text())
		}
	}
	say.Close()
	for lines.Scan() { // until the server has ended
	}
	if took := time.Since(start); took > 3*time.Second {
		t.Errorf("took %v", took)
	}
	if body, _ := os.ReadFile(began); strings.Count(string(body), "x") != 1 {
		t.Errorf("the keyboard ran %d times", strings.Count(string(body), "x"))
	}
}

// run took pointer.click and ui.click, so a client that asks before a click
// had a way around its own question.
func TestRunRefusesInput(t *testing.T) {
	for _, tool := range mcpTools() {
		if tool.Name != "run" && tool.Name != "run_confirmed" {
			continue
		}
		for _, op := range []string{"ui.click", "ui.action", "pointer.click", "keyboard.key", "keyboard.type", "terminal.type"} {
			if _, err := tool.run(context.Background(), map[string]any{"operation": op}); err == nil || !strings.Contains(err.Error(), "not run") {
				t.Errorf("%s %s: %v", tool.Name, op, err)
			}
		}
		// the flag that says the owner agreed is not an operation
		if _, err := tool.run(context.Background(), map[string]any{"operation": "--confirm"}); err == nil || !strings.Contains(err.Error(), "unknown agent operation") {
			t.Errorf("%s --confirm: %v", tool.Name, err)
		}
	}
}

// Voice reads the screen into the same file. An approved e1 must not become
// whatever that reading called e1.
func TestAServerKeepsItsOwnReading(t *testing.T) {
	dir := allowedBox(t)
	session.own = true
	t.Cleanup(func() { session.own, session.ui, session.shot = false, nil, nil })
	if err := saveUI(uiSnapshot{Refs: map[string]uiRef{"e1": {Name: "Save"}}}); err != nil {
		t.Fatal(err)
	}
	other, _ := json.Marshal(savedUI{Refs: map[string]uiRef{"e1": {Name: "Delete all"}}})
	if err := os.WriteFile(filepath.Join(dir, "ui.json"), other, 0o600); err != nil {
		t.Fatal(err)
	}
	if ref, _, err := loadRef("e1"); err != nil || ref.Name != "Save" {
		t.Errorf("e1 is %q, %v", ref.Name, err)
	}
}

func TestKeyBits(t *testing.T) {
	laptop := keyBits("402000007 ff803078f800d001 feffffdfffcfffff fffffffffffffffe\n")
	if !laptop(keyEscape) || !laptop(keyA) || laptop(buttonLeft) || laptop(9999) {
		t.Error("a laptop keyboard is not read as one")
	}
	mouse := keyBits("1f0000 0 0 0 0")
	if mouse(keyEscape) || !mouse(buttonLeft) {
		t.Error("a mouse is not read as one")
	}
}

func TestStoppingByVoice(t *testing.T) {
	for said, want := range map[string]string{"stop": "pause", "stop it": "pause", "stop now": "pause", "stop stop stop": "pause",
		"please stop": "pause", "wait wait": "pause", "cancel that": "cancel", "stop the music": "", "stop recording": "", "wait for the page": ""} {
		got := ""
		for _, w := range taskWords {
			if got == "" && w.pattern.MatchString(said) {
				got = w.action
			}
		}
		if got != want {
			t.Errorf("%q is %q, want %q", said, got, want)
		}
	}
}

func TestScriptsAreNotOpened(t *testing.T) {
	path := filepath.Join(t.TempDir(), "setup.SH")
	if err := os.WriteFile(path, []byte("echo"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := openable(path); err == nil {
		t.Error("a script counts as a document")
	}
}

// Taking over from Ryoni's panel only takes the call back, and a stroke of
// forty points went on for four more seconds.
func TestAPointerStopsWithItsCall(t *testing.T) {
	allowedBox(t)
	ctx, cancel := context.WithCancel(context.Background())
	p := &pointerSession{ctx: ctx}
	if err := p.held(); err != nil {
		t.Fatal(err)
	}
	cancel()
	if p.held() == nil {
		t.Error("the pointer goes on after its call was taken back")
	}
}

// On niri the same text typed into a second new app came out as "12".
func TestAnEmptyKeyboardComesBeforeEveryKeymap(t *testing.T) {
	allowedBox(t)
	bin := t.TempDir()
	calls := filepath.Join(bin, "calls")
	if err := os.WriteFile(filepath.Join(bin, "wtype"), []byte("#!/bin/sh\necho \"$*\" >>'"+calls+"'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	inFront(t, 0)
	if err := typeText(context.Background(), "Ada"); err != nil {
		t.Fatal(err)
	}
	if err := pressKey(context.Background(), "ctrl+s", 1); err != nil {
		t.Fatal(err)
	}
	// GTK 3 never looks at the last key of a keymap, so it must not be the one pressed
	got, _ := os.ReadFile(calls)
	if want := "-M shift -m shift\n" + strings.Join(typeArgs, " ") + " -p F35\n-M shift -m shift\n-s 30 -M ctrl -k s -m ctrl -p F35\n"; string(got) != want {
		t.Errorf("ran %q, want %q", got, want)
	}
}

// GTK looks for S when ctrl+shift+s is pressed, and kitty for the s below it:
// the key has both, and wtype, which has one, is not asked.
func TestAShiftedLetterHasItsCapital(t *testing.T) {
	if keymap := letterKeymap("s"); !strings.Contains(keymap, "<AC01> = 39;") || !strings.Contains(keymap, "[ s, S ]") || !strings.Contains(keymap, "[ Shift_L ]") {
		t.Errorf("keymap %s", keymap)
	}
	for letter, code := range map[string]uint32{"a": 30, "s": 31, "p": 25, "v": 47, "z": 44, "m": 50} {
		if got := letterCode(letter); got != code {
			t.Errorf("%s is key %d, want %d", letter, got, code)
		}
	}
	allowedBox(t)
	bin := t.TempDir()
	calls := filepath.Join(bin, "calls")
	if err := os.WriteFile(filepath.Join(bin, "wtype"), []byte("#!/bin/sh\necho \"$*\" >>'"+calls+"'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("WAYLAND_DISPLAY", filepath.Join(bin, "none"))
	if err := pressKey(context.Background(), "ctrl+shift+s", 1); err == nil {
		t.Error("pressed without a desktop")
	}
	if got, _ := os.ReadFile(calls); string(got) != "-M shift -m shift\n" {
		t.Errorf("ran %q", got)
	}
}

package updater

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// promptServer listens on the daemon socket path in a throwaway runtime dir and
// answers the first call with reply. It returns the request line it read.
func promptServer(t *testing.T, reply string) <-chan string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", dir)
	t.Setenv("WAYLAND_DISPLAY", "wayland-test")
	ln, err := net.Listen("unix", filepath.Join(dir, "ryoku-shell.sock"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })

	lines := make(chan string, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		line, _ := bufio.NewReader(conn).ReadString('\n')
		lines <- strings.TrimSpace(line)
		if reply != "" {
			fmt.Fprintln(conn, reply)
		}
	}()
	return lines
}

func TestAskShellPromptSendsTheQuestionAndReadsTheChoice(t *testing.T) {
	lines := promptServer(t, `{"ok":true,"result":{"choice":"positive","id":"1"}}`)

	choice, ok := askShellPrompt("Stash your local edits?", "3 files", "Stash and move", "Keep the checkout as it is")
	if !ok || choice != "positive" {
		t.Fatalf("askShellPrompt = %q, %v; want positive, true", choice, ok)
	}

	var line string
	select {
	case line = <-lines:
	case <-time.After(3 * time.Second):
		t.Fatal("the request never reached the socket")
	}
	rest, found := strings.CutPrefix(line, "call prompt.confirm ")
	if !found {
		t.Fatalf("request = %q, want a prompt.confirm call", line)
	}
	var req shellPromptRequest
	if err := json.Unmarshal([]byte(rest), &req); err != nil {
		t.Fatalf("request payload %q: %v", rest, err)
	}
	if req.Title != "Stash your local edits?" || req.Positive != "Stash and move" {
		t.Errorf("request = %+v, want the caller's labels", req)
	}
	if req.TimeoutMs != int(consentTimeout/time.Millisecond) {
		t.Errorf("timeoutMs = %d, want %d", req.TimeoutMs, int(consentTimeout/time.Millisecond))
	}
}

func TestAskShellPromptNegativeChoice(t *testing.T) {
	promptServer(t, `{"ok":true,"result":{"choice":"negative"}}`)
	choice, ok := askShellPrompt("title", "detail", "Continue", "Don't move")
	if !ok || choice != "negative" {
		t.Fatalf("askShellPrompt = %q, %v; want negative, true", choice, ok)
	}
}

// An older daemon answers with an error; the caller must fall through to the
// terminal instead of treating the failure as a decision.
func TestAskShellPromptOldDaemonFallsThrough(t *testing.T) {
	promptServer(t, `{"ok":false,"error":"unknown method: prompt.confirm"}`)
	if choice, ok := askShellPrompt("title", "detail", "Yes", "No"); ok || choice != "" {
		t.Fatalf("askShellPrompt = %q, %v; want no answer from an old daemon", choice, ok)
	}
}

func TestAskShellPromptWithoutDisplayDoesNotDial(t *testing.T) {
	t.Setenv("WAYLAND_DISPLAY", "")
	dir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", dir)
	ln, err := net.Listen("unix", filepath.Join(dir, "ryoku-shell.sock"))
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	_ = ln.(*net.UnixListener).SetDeadline(time.Now().Add(200 * time.Millisecond))

	if choice, ok := askShellPrompt("title", "detail", "Yes", "No"); ok || choice != "" {
		t.Fatalf("askShellPrompt = %q, %v; want no answer without a display", choice, ok)
	}
	if _, err := ln.Accept(); err == nil {
		t.Fatal("the client dialled the daemon without WAYLAND_DISPLAY")
	}
}

func TestAskShellPromptSkipsSharedRuntimeDir(t *testing.T) {
	prev := dialShellPrompt
	dialled := false
	dialShellPrompt = func() (net.Conn, error) {
		dialled = true
		return nil, fmt.Errorf("dialled")
	}
	t.Cleanup(func() { dialShellPrompt = prev })
	t.Setenv("WAYLAND_DISPLAY", "wayland-test")

	for _, dir := range []string{"", "/tmp", "/tmp/"} {
		t.Run(dir, func(t *testing.T) {
			dialled = false
			t.Setenv("XDG_RUNTIME_DIR", dir)
			if choice, ok := askShellPrompt("title", "detail", "Yes", "No"); ok || choice != "" || dialled {
				t.Fatalf("askShellPrompt = %q, %v, dialled=%v; want no answer and no dial for %q", choice, ok, dialled, dir)
			}
		})
	}
}

func TestAskConsentHubDeclinesWithoutPrivateRuntime(t *testing.T) {
	t.Setenv("RYOKU_UPDATE_UI", "hub")
	t.Setenv("XDG_RUNTIME_DIR", "")
	if askConsent("stash-local-edits", "title", "detail", "Yes", "No") {
		t.Fatal("hub consent accepted without a private runtime directory")
	}
}

func TestAskShellPromptNoDaemonFallsThrough(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	t.Setenv("WAYLAND_DISPLAY", "wayland-test")
	if choice, ok := askShellPrompt("title", "detail", "Yes", "No"); ok || choice != "" {
		t.Fatalf("askShellPrompt = %q, %v; want no answer when the daemon is down", choice, ok)
	}
}

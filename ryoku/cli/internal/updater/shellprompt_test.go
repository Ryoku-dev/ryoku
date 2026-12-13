package updater

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func privateRuntime(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	return dir
}

// promptServer listens on the daemon socket path in a throwaway runtime dir and
// answers the first call with reply. It returns the request line it read.
func promptServer(t *testing.T, reply string) <-chan string {
	t.Helper()
	dir := privateRuntime(t)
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
	dir := privateRuntime(t)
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
	t.Setenv("XDG_RUNTIME_DIR", privateRuntime(t))
	t.Setenv("WAYLAND_DISPLAY", "wayland-test")
	if choice, ok := askShellPrompt("title", "detail", "Yes", "No"); ok || choice != "" {
		t.Fatalf("askShellPrompt = %q, %v; want no answer when the daemon is down", choice, ok)
	}
}

func TestConsentRequiresAPrivateRuntime(t *testing.T) {
	root := privateRuntime(t)
	child := func(name string, mode os.FileMode) string {
		t.Helper()
		path := filepath.Join(root, name)
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
		return path
	}
	private := child("personal", 0700)
	child("personal/session", 0700)
	shared := child("shared", 0777)
	nested := child("shared/session", 0700)
	linked := filepath.Join(root, "linked")
	if err := os.Symlink(private, linked); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(root, "file")
	if err := os.WriteFile(marker, []byte("not a directory"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, path string
		want       bool
	}{
		{"personal", private, true}, {"trailing slash", private + "/", true},
		{"relative", "personal", false}, {"missing", filepath.Join(root, "absent"), false},
		{"file", marker, false}, {"link", linked, false}, {"shared", shared, false},
		{"linked parent", filepath.Join(linked, "session"), false},
		{"parent traversal", linked + "/../personal", false}, {"root", "/", false},
		{"readable", child("readable", 0755), false}, {"group", child("group", 0770), false},
		{"replaceable parent", nested, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("XDG_RUNTIME_DIR", tc.path)
			if got := consentRuntimeOK(); got != tc.want {
				t.Fatalf("consentRuntimeOK(%q) = %t, want %t", tc.path, got, tc.want)
			}
		})
	}
}

func TestConsentIgnoresLinkedEndpoints(t *testing.T) {
	dir := privateRuntime(t)
	t.Setenv("XDG_RUNTIME_DIR", dir)
	t.Setenv("WAYLAND_DISPLAY", "wayland-test")
	linked := filepath.Join(dir, "linked")
	ln, err := net.Listen("unix", linked)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	if err := os.Symlink(linked, filepath.Join(dir, "ryoku-shell.sock")); err != nil {
		t.Fatal(err)
	}
	if conn, err := dialShellPrompt(); err == nil {
		conn.Close()
		t.Fatal("followed a link to a different desktop socket")
	}
	answer := filepath.Join(dir, "linked-answer")
	if err := os.WriteFile(answer, []byte("Yes"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(answer, answerPath()); err != nil {
		t.Fatal(err)
	}
	if choice, ok := awaitAnswer(20 * time.Millisecond); ok || choice != "" {
		t.Fatalf("accepted linked answer %q", choice)
	}
}

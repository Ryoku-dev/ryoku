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

func TestAskShellPromptRoundTrip(t *testing.T) {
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

func TestAskShellPromptListCarriesItems(t *testing.T) {
	lines := promptServer(t, `{"ok":true,"result":{"choice":"negative"}}`)
	items := []string{"app/new.qml", "odd name\nline"}
	choice, ok := askShellPromptList("Back up untracked files?", "2 files", items, "Back up and move", "Stay here")
	if !ok || choice != "negative" {
		t.Fatalf("askShellPromptList = %q, %v; want negative, true", choice, ok)
	}

	var line string
	select {
	case line = <-lines:
	case <-time.After(3 * time.Second):
		t.Fatal("the request never reached the socket")
	}
	rest, found := strings.CutPrefix(line, "call prompt.confirmItems ")
	if !found {
		t.Fatalf("request = %q, want a prompt.confirmItems call", line)
	}
	var req shellPromptRequest
	if err := json.Unmarshal([]byte(rest), &req); err != nil {
		t.Fatalf("request payload %q: %v", rest, err)
	}
	if req.Title != "Back up untracked files?" || req.Positive != "Back up and move" {
		t.Errorf("request = %+v, want the caller's labels", req)
	}
	if strings.Join(req.Items, "|") != strings.Join(items, "|") {
		t.Errorf("items = %q, want %q", req.Items, items)
	}
}

func TestAskShellPromptListOldDaemonFallsThrough(t *testing.T) {
	promptServer(t, `{"ok":false,"error":"unknown method: prompt.confirmItems"}`)
	if choice, ok := askShellPromptList("title", "detail", []string{"a"}, "Yes", "No"); ok || choice != "" {
		t.Fatalf("askShellPromptList = %q, %v; want no answer from an old daemon", choice, ok)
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

func waitForHubPrompt(t *testing.T, match func(runState) bool) runState {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if st, ok := readState(); ok && st.Phase == "prompt" && st.Prompt != nil && match(st) {
			return st
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out waiting for the expected Hub prompt")
	return runState{}
}

func TestAskConsentHubRepromptsWhenOldHubCannotListItems(t *testing.T) {
	dir := privateRuntime(t)
	t.Setenv("XDG_RUNTIME_DIR", dir)
	t.Setenv("RYOKU_UPDATE_UI", "hub")
	progress.begin(pkgSteps)
	t.Cleanup(progress.idle)
	items := []string{"app/new.qml", "ignored.bin"}
	got := make(chan bool, 1)
	go func() {
		got <- askConsent("untracked-blockers", "Back up untracked files?", "Move 2 file(s)?",
			"Back up and move", "Stay here", items...)
	}()

	first := waitForHubPrompt(t, func(st runState) bool {
		return len(st.Prompt.Items) == 2
	})
	if strings.Contains(first.Prompt.Detail, "app/new.qml") {
		t.Fatalf("first Hub prompt already inlined items: %q", first.Prompt.Detail)
	}
	// An old Hub answers positively without declaring item support.
	if err := os.WriteFile(answerPath(), []byte("Back up and move"), 0o600); err != nil {
		t.Fatal(err)
	}
	second := waitForHubPrompt(t, func(st runState) bool {
		return strings.Contains(st.Prompt.Detail, "app/new.qml") &&
			strings.Contains(st.Prompt.Detail, "ignored.bin") && len(st.Prompt.Items) == 0
	})
	if second.Prompt.ID != first.Prompt.ID || second.Prompt.Title != first.Prompt.Title {
		t.Errorf("fallback prompt changed identity: %+v", second.Prompt)
	}
	if err := os.WriteFile(answerPath(), []byte("Back up and move"), 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case ok := <-got:
		if !ok {
			t.Fatal("second positive answer was declined")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("askConsent did not finish after the fallback answer")
	}
}

func TestAskConsentHubAcceptsItemsWhenHubDeclaresSupport(t *testing.T) {
	dir := privateRuntime(t)
	t.Setenv("XDG_RUNTIME_DIR", dir)
	t.Setenv("RYOKU_UPDATE_UI", "hub")
	progress.begin(pkgSteps)
	t.Cleanup(progress.idle)
	items := []string{"app/new.qml", "ignored.bin"}
	got := make(chan bool, 1)
	go func() {
		got <- askConsent("untracked-blockers", "Back up untracked files?", "Move 2 file(s)?",
			"Back up and move", "Stay here", items...)
	}()

	st := waitForHubPrompt(t, func(st runState) bool {
		return len(st.Prompt.Items) == 2
	})
	if strings.Contains(st.Prompt.Detail, "app/new.qml") {
		t.Fatalf("new Hub prompt duplicated items in detail: %q", st.Prompt.Detail)
	}
	if err := os.WriteFile(answerCapabilityPath(), []byte("prompt-items=1"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(answerPath(), []byte("Back up and move"), 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case ok := <-got:
		if !ok {
			t.Fatal("declared item support was declined")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("askConsent did not finish after the declared-support answer")
	}
	if _, err := os.Lstat(answerCapabilityPath()); !os.IsNotExist(err) {
		t.Errorf("capability marker left behind: %v", err)
	}
}

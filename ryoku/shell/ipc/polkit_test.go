package main

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

// unescapeGStr must reverse g_strescape so PAM messages carrying escapes render
// as bytes, and must leave plain messages (the common case) untouched.
func TestUnescapeGStr(t *testing.T) {
	cases := map[string]string{
		"Password: ":       "Password: ",
		`line1\nline2`:     "line1\nline2",
		`tab\there`:        "tab\there",
		`back\\slash`:      `back\slash`,
		`quote\"q`:         `quote"q`,
		`octal\101`:        "octalA", // \101 == 'A'
		`plain no escapes`: "plain no escapes",
	}
	for in, want := range cases {
		if got := unescapeGStr(in); got != want {
			t.Errorf("unescapeGStr(%q) = %q, want %q", in, got, want)
		}
	}
}

func fakePolkitHelper(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "polkit-agent-helper-1")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func useFakeHelper(t *testing.T, path string) {
	t.Helper()
	old := polkitHelperPath
	polkitHelperPath = path
	// Point the socket at nothing: a box running polkit 126+ has a live
	// agent-helper socket, and openPolkitHelper prefers it, so without this the
	// fake helper is never reached and the test talks to the real one.
	oldSock := polkitHelperSocket
	polkitHelperSocket = filepath.Join(t.TempDir(), "absent.socket")
	t.Cleanup(func() {
		polkitHelperPath = old
		polkitHelperSocket = oldSock
	})
}

// A non-setuid helper takes --socket-activated and reads username then cookie on
// stdin (the mode this machine ships).
func TestPolkitHelperCommandSocketMode(t *testing.T) {
	p := fakePolkitHelper(t, "true\n")
	useFakeHelper(t, p)
	argv, initial := polkitHelperCommand("alice", "cookie123")
	if len(argv) != 2 || argv[0] != p || argv[1] != "--socket-activated" {
		t.Fatalf("argv = %v, want [%s --socket-activated]", argv, p)
	}
	if initial != "alice\ncookie123\n" {
		t.Errorf("initial stdin = %q, want %q", initial, "alice\ncookie123\n")
	}
}

// A conversation that ends in SUCCESS after one prompt gains authorization, and
// the info/prompt messages reach the published state.
func TestPolkitConverseSuccess(t *testing.T) {
	useFakeHelper(t, fakePolkitHelper(t,
		"read u\nread c\nprintf 'PAM_TEXT_INFO please authenticate\\n'\nprintf 'PAM_PROMPT_ECHO_OFF Password: \\n'\nread pw\n[ \"$pw\" = \"hunter2\" ] && printf 'SUCCESS\\n' || printf 'FAILURE\\n'\n"))
	d := &daemon{}
	a := &polkitAgent{topic: d.registerTopic("polkit")}
	p := &polkitPrompt{cookie: "C", respCh: make(chan string, 1), cancelCh: make(chan struct{})}
	p.respCh <- "hunter2"

	gained, cancelled, err := a.converse("me", "C", p)
	if err != nil {
		t.Fatalf("converse err = %v", err)
	}
	if cancelled {
		t.Fatal("converse reported cancelled")
	}
	if !gained {
		t.Fatal("correct password did not gain authorization")
	}
	if a.state.Info != "please authenticate" {
		t.Errorf("info = %q, want %q", a.state.Info, "please authenticate")
	}
	if a.state.Prompt != "Password: " || a.state.Echo {
		t.Errorf("prompt = %q echo = %v, want %q false", a.state.Prompt, a.state.Echo, "Password: ")
	}
}

// A wrong password ends in FAILURE without gaining authorization or reporting a
// cancel, so BeginAuthentication can retry.
func TestPolkitConverseFailure(t *testing.T) {
	useFakeHelper(t, fakePolkitHelper(t,
		"read u\nread c\nprintf 'PAM_PROMPT_ECHO_OFF Password: \\n'\nread pw\n[ \"$pw\" = \"hunter2\" ] && printf 'SUCCESS\\n' || printf 'FAILURE\\n'\n"))
	d := &daemon{}
	a := &polkitAgent{topic: d.registerTopic("polkit")}
	p := &polkitPrompt{cookie: "C", respCh: make(chan string, 1), cancelCh: make(chan struct{})}
	p.respCh <- "wrong"

	gained, cancelled, err := a.converse("me", "C", p)
	if err != nil || cancelled {
		t.Fatalf("converse err = %v cancelled = %v", err, cancelled)
	}
	if gained {
		t.Fatal("wrong password gained authorization")
	}
}

// A cancel while a prompt is pending unwinds the conversation as cancelled.
func TestPolkitConverseCancel(t *testing.T) {
	useFakeHelper(t, fakePolkitHelper(t,
		"read u\nread c\nprintf 'PAM_PROMPT_ECHO_OFF Password: \\n'\nread pw\nprintf 'SUCCESS\\n'\n"))
	d := &daemon{}
	a := &polkitAgent{topic: d.registerTopic("polkit")}
	p := &polkitPrompt{cookie: "C", respCh: make(chan string, 1), cancelCh: make(chan struct{})}
	p.cancel() // pre-cancel: converse must pick the cancel over the pending prompt

	gained, cancelled, err := a.converse("me", "C", p)
	if err != nil {
		t.Fatalf("converse err = %v", err)
	}
	if gained {
		t.Fatal("cancelled conversation reported gained")
	}
	if !cancelled {
		t.Fatal("cancel was not reported")
	}
}

// pam_fprintd narrates the scan through PAM messages; the agent surfaces a
// "scanning" fingerprint state on the "place your finger" info, so the reader
// animation appears exactly when PAM is asking for a touch.
func TestPolkitConverseFingerprintScanning(t *testing.T) {
	useFakeHelper(t, fakePolkitHelper(t,
		"read u\nread c\nprintf 'PAM_TEXT_INFO Place your finger on the fingerprint reader\\n'\nprintf 'PAM_PROMPT_ECHO_OFF Password: \\n'\nread pw\nprintf 'SUCCESS\\n'\n"))
	d := &daemon{}
	a := &polkitAgent{topic: d.registerTopic("polkit")}
	p := &polkitPrompt{cookie: "C", respCh: make(chan string, 1), cancelCh: make(chan struct{})}
	p.respCh <- "pw"
	if _, _, err := a.converse("me", "C", p); err != nil {
		t.Fatalf("converse err = %v", err)
	}
	if a.state.Fingerprint != "scanning" {
		t.Errorf("fingerprint = %q, want %q", a.state.Fingerprint, "scanning")
	}
}

// A fingerprint mismatch (PAM_ERROR_MSG naming the finger) flips the state to
// "fail"; a plain wrong-password error must NOT be mistaken for it.
func TestPolkitConverseFingerprintFail(t *testing.T) {
	useFakeHelper(t, fakePolkitHelper(t,
		"read u\nread c\nprintf 'PAM_ERROR_MSG Failed to match fingerprint\\n'\nprintf 'PAM_PROMPT_ECHO_OFF Password: \\n'\nread pw\nprintf 'FAILURE\\n'\n"))
	d := &daemon{}
	a := &polkitAgent{topic: d.registerTopic("polkit")}
	p := &polkitPrompt{cookie: "C", respCh: make(chan string, 1), cancelCh: make(chan struct{})}
	p.respCh <- "x"
	if _, _, err := a.converse("me", "C", p); err != nil {
		t.Fatalf("converse err = %v", err)
	}
	if a.state.Fingerprint != "fail" {
		t.Errorf("fingerprint = %q, want %q", a.state.Fingerprint, "fail")
	}
}

// A prompt-racing PAM module (pam-fprint-grosshack) leaves a password prompt on
// screen while it verifies a fingerprint from a second thread; a touch makes PAM
// return SUCCESS and the helper exit 0 without ever reading that prompt. The
// agent must complete on the helper's exit rather than block until a QML submit
// that success has already made unnecessary (issue #237). No response is ever
// sent on respCh here, so the old blocking read would hang forever.
func TestPolkitConverseFingerprintSuccessWithoutResponse(t *testing.T) {
	useFakeHelper(t, fakePolkitHelper(t,
		"read u\nread c\nprintf 'PAM_TEXT_INFO Place your finger on the reader\\n'\nprintf 'PAM_PROMPT_ECHO_OFF Password: \\n'\nprintf 'SUCCESS\\n'\n"))
	d := &daemon{}
	a := &polkitAgent{topic: d.registerTopic("polkit")}
	p := &polkitPrompt{cookie: "C", respCh: make(chan string, 1), cancelCh: make(chan struct{})}

	type result struct {
		gained, cancelled bool
		err               error
	}
	res := make(chan result, 1)
	go func() {
		g, c, err := a.converse("me", "C", p)
		res <- result{g, c, err}
	}()

	select {
	case r := <-res:
		if r.err != nil {
			t.Fatalf("converse err = %v", r.err)
		}
		if r.cancelled {
			t.Fatal("fingerprint success reported cancelled")
		}
		if !r.gained {
			t.Fatal("fingerprint success (helper exit 0) did not gain authorization")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("converse blocked on the pending prompt instead of completing on helper exit")
	}
	if a.state.Fingerprint != "scanning" {
		t.Errorf("fingerprint = %q, want %q", a.state.Fingerprint, "scanning")
	}
}

// pam_faillock sends its locked-account notice as two info lines before the
// prompt; the window must show both, in PAM's order and words.
func TestPolkitConverseKeepsEveryInfoLine(t *testing.T) {
	useFakeHelper(t, fakePolkitHelper(t,
		"read u\nread c\nprintf 'PAM_TEXT_INFO The account is locked due to 3 failed logins.\\n'\nprintf 'PAM_TEXT_INFO (10 minutes left to unlock)\\n'\nprintf 'PAM_PROMPT_ECHO_OFF Password: \\n'\nread pw\nprintf 'SUCCESS\\n'\n"))
	d := &daemon{}
	a := &polkitAgent{topic: d.registerTopic("polkit")}
	p := &polkitPrompt{cookie: "C", respCh: make(chan string, 1), cancelCh: make(chan struct{})}
	p.respCh <- "hunter2"
	if gained, _, err := a.converse("me", "C", p); err != nil || !gained {
		t.Fatalf("converse gained = %v err = %v", gained, err)
	}
	want := []string{"The account is locked due to 3 failed logins.", "(10 minutes left to unlock)"}
	if got := strings.Split(a.state.Info, "\n"); len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("info = %q, want the two lines in order", a.state.Info)
	}
}

// A retry runs a fresh helper, so the attempt's info lines must show once, not
// twice: converse starts each attempt with none.
func TestPolkitConverseRetryShowsInfoOnce(t *testing.T) {
	useFakeHelper(t, fakePolkitHelper(t,
		"read u\nread c\nprintf 'PAM_TEXT_INFO The account is locked due to 3 failed logins.\\n'\nprintf 'PAM_TEXT_INFO (10 minutes left to unlock)\\n'\nprintf 'PAM_PROMPT_ECHO_OFF Password: \\n'\nread pw\n[ \"$pw\" = \"hunter2\" ] && printf 'SUCCESS\\n' || printf 'FAILURE\\n'\n"))
	d := &daemon{}
	a := &polkitAgent{topic: d.registerTopic("polkit")}
	first := &polkitPrompt{cookie: "C", respCh: make(chan string, 1), cancelCh: make(chan struct{})}
	first.respCh <- "wrong"
	if gained, _, err := a.converse("me", "C", first); err != nil || gained {
		t.Fatalf("first converse gained = %v err = %v", gained, err)
	}
	second := &polkitPrompt{cookie: "C", respCh: make(chan string, 1), cancelCh: make(chan struct{})}
	second.respCh <- "hunter2"
	if gained, _, err := a.converse("me", "C", second); err != nil || !gained {
		t.Fatalf("second converse gained = %v err = %v", gained, err)
	}
	want := []string{"The account is locked due to 3 failed logins.", "(10 minutes left to unlock)"}
	if got := strings.Split(a.state.Info, "\n"); len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("info after retry = %q, want the two lines once", a.state.Info)
	}
}

// pam_fprintd repeats its narration, so a finger line replaces the previous
// finger line instead of piling up, and neither may throw away the locked
// account lines that came before them.
func TestPolkitConverseFingerprintInfoReplacesInsteadOfPiling(t *testing.T) {
	useFakeHelper(t, fakePolkitHelper(t,
		"read u\nread c\nprintf 'PAM_TEXT_INFO The account is locked due to 3 failed logins.\\n'\nprintf 'PAM_TEXT_INFO Place your finger on the reader\\n'\nprintf 'PAM_TEXT_INFO Still waiting for your finger\\n'\nprintf 'PAM_PROMPT_ECHO_OFF Password: \\n'\nread pw\nprintf 'SUCCESS\\n'\n"))
	d := &daemon{}
	a := &polkitAgent{topic: d.registerTopic("polkit")}
	p := &polkitPrompt{cookie: "C", respCh: make(chan string, 1), cancelCh: make(chan struct{})}
	p.respCh <- "hunter2"
	if gained, _, err := a.converse("me", "C", p); err != nil || !gained {
		t.Fatalf("converse gained = %v err = %v", gained, err)
	}
	want := []string{"The account is locked due to 3 failed logins.", "Still waiting for your finger"}
	if got := strings.Split(a.state.Info, "\n"); len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("info = %q, want the locked line then the newest finger line", a.state.Info)
	}
}

func TestMentionsFinger(t *testing.T) {
	for _, m := range []string{"Place your finger on the reader", "Swipe your finger", "Failed to match fingerprint"} {
		if !mentionsFinger(m) {
			t.Errorf("mentionsFinger(%q) = false, want true", m)
		}
	}
	for _, m := range []string{"Password: ", "Authentication failure", "Sorry, try again"} {
		if mentionsFinger(m) {
			t.Errorf("mentionsFinger(%q) = true, want false", m)
		}
	}
}

// polkitPickUser resolves the first unix-user identity's uid to a login name, and
// rejects an identity set with no unix-user (matching the reference error path).
func TestPolkitPickUser(t *testing.T) {
	me, err := user.Current()
	if err != nil {
		t.Skip("no current user")
	}
	uid, err := parseUint32(me.Uid)
	if err != nil {
		t.Skipf("non-numeric uid %q", me.Uid)
	}
	ids := []polkitIdentity{
		{Kind: "unix-group", Details: map[string]dbus.Variant{"gid": dbus.MakeVariant(uint32(0))}},
		{Kind: "unix-user", Details: map[string]dbus.Variant{"uid": dbus.MakeVariant(uid)}},
	}
	if name, ok := polkitPickUser(ids); !ok || name != me.Username {
		t.Errorf("polkitPickUser = %q,%v, want %q,true", name, ok, me.Username)
	}
	if _, ok := polkitPickUser([]polkitIdentity{{Kind: "unix-group"}}); ok {
		t.Error("polkitPickUser accepted a set with no unix-user identity")
	}
}

// submit routes the password to the active prompt; cancelCurrent fires its cancel.
func TestPolkitSubmitCancel(t *testing.T) {
	a := &polkitAgent{}
	p := &polkitPrompt{respCh: make(chan string, 1), cancelCh: make(chan struct{})}
	a.current = p

	a.submit("secret")
	if got := <-p.respCh; got != "secret" {
		t.Errorf("submit delivered %q, want secret", got)
	}
	a.cancelCurrent()
	select {
	case <-p.cancelCh:
	default:
		t.Error("cancelCurrent did not close the cancel channel")
	}

	// submit with no active prompt is a safe no-op.
	a.current = nil
	a.submit("ignored")
}

// startPolkit must register the topic and both control calls even when the agent
// is not enabled, so QML can subscribe and whatever handles polkit today keeps
// working. With the flag unset it must NOT touch the system bus.
func TestStartPolkitRegistersCallsAndTopic(t *testing.T) {
	t.Setenv("RYOKU_POLKIT_AGENT", "")
	d := &daemon{}
	d.startPolkit()
	if d.topic("polkit") == nil {
		t.Error("polkit topic not registered")
	}
	for _, m := range []string{"polkit.submit", "polkit.cancel"} {
		if d.callHandler(m) == nil {
			t.Errorf("%s call not registered", m)
		}
	}
	if d.polkit != nil && d.polkit.conn != nil {
		t.Error("polkit agent connected to the bus while disabled")
	}
}

func TestTransientPolkitRejection(t *testing.T) {
	transient := dbus.NewError("org.freedesktop.PolicyKit1.Error.Failed",
		[]any{"Passed session and the caller is in differs. They must be equal for now."})
	if !transientPolkitRejection(transient) {
		t.Error("session-differs rejection must be transient")
	}
	held := dbus.NewError("org.freedesktop.PolicyKit1.Error.Failed",
		[]any{"An authentication agent is already registered"})
	if transientPolkitRejection(held) {
		t.Error("second-agent rejection must not be transient")
	}
	if transientPolkitRejection(nil) {
		t.Error("no error is never transient")
	}
}

func TestRegisterPolkitAgentRetriesThenSucceeds(t *testing.T) {
	oldRetries, oldBackoff := polkitRegisterRetries, polkitRegisterBackoff
	polkitRegisterRetries, polkitRegisterBackoff = 5, time.Millisecond
	t.Cleanup(func() {
		polkitRegisterRetries, polkitRegisterBackoff = oldRetries, oldBackoff
	})
	d := &daemon{quit: make(chan struct{})}
	transient := dbus.NewError("org.freedesktop.PolicyKit1.Error.Failed",
		[]any{"Passed session and the caller is in differs. They must be equal for now."})
	calls := 0
	d.registerPolkitAgent(func() error {
		calls++
		if calls < 3 {
			return transient
		}
		return nil
	}, transientPolkitRejection)
	if calls != 3 {
		t.Fatalf("attempt calls = %d, want 3", calls)
	}
}

func TestRegisterPolkitAgentStopsOnHeldSlot(t *testing.T) {
	oldRetries, oldBackoff := polkitRegisterRetries, polkitRegisterBackoff
	polkitRegisterRetries, polkitRegisterBackoff = 5, time.Millisecond
	t.Cleanup(func() {
		polkitRegisterRetries, polkitRegisterBackoff = oldRetries, oldBackoff
	})
	d := &daemon{quit: make(chan struct{})}
	calls := 0
	d.registerPolkitAgent(func() error {
		calls++
		return dbus.NewError("org.freedesktop.PolicyKit1.Error.Failed",
			[]any{"An authentication agent is already registered"})
	}, transientPolkitRejection)
	if calls != 1 {
		t.Fatalf("a held slot must stop after one try, got %d calls", calls)
	}
}

// A restarted polkitd has forgotten its agents, and the password dialog stayed
// away until the shell was restarted too (#1247).
func TestPolkitAgentReturnsAfterPolkitRestarts(t *testing.T) {
	connect := polkitBus(t)
	startPolkitd := func() *dbus.Conn {
		c := connect()
		if _, err := c.RequestName(polkitAuthorityName, dbus.NameFlagDoNotQueue); err != nil {
			t.Fatal(err)
		}
		return c
	}
	polkitd := startPolkitd()

	d := &daemon{quit: make(chan struct{}), polkit: &polkitAgent{}}
	t.Cleanup(func() { close(d.quit) })
	registered := make(chan struct{}, 8)
	go d.keepPolkitAgent(connect(), func() error { registered <- struct{}{}; return nil })
	wait := func(what string, ch <-chan struct{}) {
		t.Helper()
		select {
		case <-ch:
		case <-time.After(5 * time.Second):
			t.Fatal(what)
		}
	}
	wait("the agent did not register", registered)

	p := &polkitPrompt{cookie: "c", respCh: make(chan string, 1), cancelCh: make(chan struct{})}
	d.polkit.mu.Lock()
	d.polkit.current = p
	d.polkit.mu.Unlock()
	_ = polkitd.Close()
	wait("the prompt of the stopped polkitd stayed open", p.cancelCh)
	startPolkitd()
	wait("the agent did not register again", registered)
}

// polkitFakeSocket stands in for the systemd-activated helper socket that polkit
// 126 and newer use instead of a setuid binary: openPolkitHelper dials it and
// systemd spawns a privileged helper on that connection, which we cannot signal.
// script owns every connection it accepts.
func polkitFakeSocket(t *testing.T, script func(c *net.UnixConn, n int)) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "a.sock")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	oldSocket, oldPath := polkitHelperSocket, polkitHelperPath
	polkitHelperSocket = path
	// No setuid binary down this road: falling back to exec would talk to the
	// real helper on the machine running the test.
	polkitHelperPath = filepath.Join(dir, "no-helper-binary")
	go func() {
		for n := 1; ; n++ {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			uc, ok := c.(*net.UnixConn)
			if !ok {
				_ = c.Close()
				continue
			}
			go script(uc, n)
		}
	}()
	t.Cleanup(func() {
		polkitHelperSocket, polkitHelperPath = oldSocket, oldPath
		_ = ln.Close()
	})
}

// readHelperLine takes one line the shell wrote to a fake helper.
func readHelperLine(t *testing.T, r *bufio.Reader) string {
	t.Helper()
	line, err := r.ReadString('\n')
	if err != nil {
		t.Errorf("fake helper lost its input: %v", err)
		return ""
	}
	return strings.TrimSpace(line)
}

func writeHelperPrompt(t *testing.T, c net.Conn, prompt string) bool {
	t.Helper()
	_, err := io.WriteString(c, "PAM_PROMPT_ECHO_OFF "+prompt+"\n")
	if err != nil {
		t.Errorf("fake helper could not ask: %v", err)
		return false
	}
	return true
}

// waitAwaiting blocks until a prompt is on screen and the conversation is
// waiting for the answer, which is the state a cancel is judged in.
func waitAwaiting(t *testing.T, a *polkitAgent) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for polkitStateOf(a).Prompt == "" {
		if time.Now().After(deadline) {
			t.Fatal("no prompt reached the window")
		}
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(10 * time.Millisecond)
}

func polkitStateOf(a *polkitAgent) polkitFrame {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.state
}

// beginPolkit has the agent authenticate the current user, and hands back the
// answer it gives polkitd.
func beginPolkit(t *testing.T, a *polkitAgent, cookie string) <-chan *dbus.Error {
	t.Helper()
	me, err := user.Current()
	if err != nil {
		t.Skip("no current user")
	}
	uid, err := parseUint32(me.Uid)
	if err != nil {
		t.Skipf("non-numeric uid %q", me.Uid)
	}
	ids := []polkitIdentity{{Kind: "unix-user", Details: map[string]dbus.Variant{"uid": dbus.MakeVariant(uid)}}}
	out := make(chan *dbus.Error, 1)
	go func() { out <- a.BeginAuthentication("x", "Install", "", nil, cookie, ids) }()
	return out
}

// nextAsked waits for the next helper to run.
func nextAsked(asked <-chan int, wait time.Duration) bool {
	select {
	case <-asked:
		return true
	case <-time.After(wait):
		return false
	}
}

// drainAsked drops connection notices queued before a refusal.
func drainAsked(asked chan int) {
	for {
		select {
		case <-asked:
		default:
			return
		}
	}
}

// waitRefused blocks until the refused frame of an ended run is on screen.
func waitRefused(t *testing.T, a *polkitAgent) polkitFrame {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		st := polkitStateOf(a)
		if st.Refused {
			return st
		}
		if time.Now().After(deadline) {
			t.Fatal("no refused frame reached the window")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// helperClosed reports whether the fake helper sees our end shut within wait,
// which it does as soon as the shell closes the connection.
func helperClosed(c *net.UnixConn, wait time.Duration) bool {
	deadline := time.Now().Add(wait)
	for {
		if _, err := c.Write([]byte(".")); err != nil {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// lockedWriter collects log lines written from other goroutines.
type lockedWriter struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (w *lockedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.Write(p)
}

func (w *lockedWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.String()
}

// Dismissing the window must not read as a wrong password. On polkit 126 we
// cannot kill the helper, so the connection stays open and the drop-in ends the
// helper: pam_faillock counts an end of file that arrives first.
func TestPolkitCancelKeepsTheSocketHelperOpen(t *testing.T) {
	ready := make(chan *net.UnixConn, 1)
	polkitFakeSocket(t, func(c *net.UnixConn, _ int) {
		r := bufio.NewReader(c)
		readHelperLine(t, r) // username
		readHelperLine(t, r) // cookie
		if !writeHelperPrompt(t, c, "Password: ") {
			return
		}
		ready <- c
		buf := make([]byte, 1)
		for {
			if _, err := c.Read(buf); err != nil {
				return
			}
		}
	})
	a := &polkitAgent{topic: (&daemon{}).registerTopic("polkit")}
	p := &polkitPrompt{cookie: "C", respCh: make(chan string, 1), cancelCh: make(chan struct{})}
	done := make(chan bool, 1)
	go func() {
		gained, cancelled, _ := a.converse("me", "C", p)
		done <- cancelled && !gained
	}()
	c := <-ready
	waitAwaiting(t, a)
	p.cancel()
	if !<-done {
		t.Fatal("converse kept the connection but did not answer the cancel")
	}
	// A second with no end of file: the drop-in ends the helper, not the shell.
	if err := c.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Read(make([]byte, 1)); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("the helper read %v, want its connection still open after a second", err)
	}
	// Once the helper has gone our end goes with it.
	if err := c.CloseWrite(); err != nil {
		t.Fatal(err)
	}
	if err := c.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
		t.Fatalf("our end stayed open after the helper went away: %v", err)
	}
}

// A helper that keeps waiting holds the fingerprint reader, so a dismiss during
// a scan gives the connection up as it always did.
func TestPolkitCancelDuringAScanClosesTheHelper(t *testing.T) {
	ready := make(chan *net.UnixConn, 1)
	closed := make(chan error, 1)
	polkitFakeSocket(t, func(c *net.UnixConn, _ int) {
		r := bufio.NewReader(c)
		readHelperLine(t, r)
		readHelperLine(t, r)
		if !writeHelperPrompt(t, c, "Fingerprint or password: ") {
			return
		}
		ready <- c
		buf := make([]byte, 1)
		for {
			if _, err := c.Read(buf); err != nil {
				closed <- err
				return
			}
		}
	})
	a := &polkitAgent{topic: (&daemon{}).registerTopic("polkit")}
	p := &polkitPrompt{cookie: "C", respCh: make(chan string, 1), cancelCh: make(chan struct{})}
	done := make(chan bool, 1)
	go func() {
		_, cancelled, _ := a.converse("me", "C", p)
		done <- cancelled
	}()
	<-ready
	waitAwaiting(t, a)
	a.mu.Lock()
	a.state.Fingerprint = "scanning"
	a.mu.Unlock()
	p.cancel()
	if !<-done {
		t.Fatal("converse did not answer the cancel during a scan")
	}
	select {
	case <-closed:
	case <-time.After(3 * time.Second):
		t.Fatal("the connection stayed open during a fingerprint scan")
	}
}

// A dismissed window answers polkitd with Cancelled, so pkexec says "Request
// dismissed" and exits 126 instead of reporting an authentication failure.
func TestPolkitCancelAnswersCancelled(t *testing.T) {
	ready := make(chan struct{}, 1)
	polkitFakeSocket(t, func(c *net.UnixConn, _ int) {
		r := bufio.NewReader(c)
		readHelperLine(t, r)
		readHelperLine(t, r)
		if !writeHelperPrompt(t, c, "Password: ") {
			return
		}
		ready <- struct{}{}
		buf := make([]byte, 1)
		for {
			if _, err := c.Read(buf); err != nil {
				return
			}
		}
	})
	a := &polkitAgent{topic: (&daemon{}).registerTopic("polkit")}
	errs := beginPolkit(t, a, "C")
	<-ready
	waitAwaiting(t, a)
	a.cancelCurrent()
	e := <-errs
	if e == nil {
		t.Fatal("a dismissed window answered no error at all")
	}
	if e.Name != polkitErrorCancelled {
		t.Errorf("a dismissed window answered %q, want %q", e.Name, polkitErrorCancelled)
	}
}

// A wrong password still costs an attempt and ends in Failed.
func TestPolkitThreeWrongPasswordsAnswerFailed(t *testing.T) {
	asked := make(chan int, 8)
	polkitFakeSocket(t, func(c *net.UnixConn, n int) {
		r := bufio.NewReader(c)
		readHelperLine(t, r)
		readHelperLine(t, r)
		asked <- n
		if !writeHelperPrompt(t, c, "Password: ") {
			return
		}
		readHelperLine(t, r) // the password, always wrong here
		_, _ = io.WriteString(c, "FAILURE\n")
		_ = c.CloseWrite()
	})
	a := &polkitAgent{topic: (&daemon{}).registerTopic("polkit")}
	errs := beginPolkit(t, a, "C")
	<-asked
	a.submit("nope")
	<-asked
	if got := polkitStateOf(a).Error; got != polkitRetryError {
		t.Errorf("one wrong password left %q in the window, want %q", got, polkitRetryError)
	}
	a.submit("nope")
	<-asked
	a.submit("nope")
	// The last refusal holds the window on a listening conversation, which
	// answers nothing here, so it shows with no system lines.
	if !nextAsked(asked, 3*time.Second) {
		t.Fatal("a refusal did not open the listening conversation")
	}
	waitRefused(t, a)
	a.cancelCurrent()
	e := <-errs
	if e == nil || e.Name != polkitErrorFailed {
		t.Fatalf("three wrong passwords answered %v, want %q", e, polkitErrorFailed)
	}
	select {
	case n := <-asked:
		t.Errorf("a further helper ran (connection %d), one listening conversation is the limit", n)
	case <-time.After(200 * time.Millisecond):
	}
}

// A helper that its unit timeout ends never let PAM see the password, so it is
// not a wrong answer: the window asks again with no error text, and the three
// attempts are still there afterwards.
func TestPolkitSilentHelperExitSpendsNoAttempt(t *testing.T) {
	var mu sync.Mutex
	var helpers int
	asked := make(chan int, 8)
	polkitFakeSocket(t, func(c *net.UnixConn, n int) {
		r := bufio.NewReader(c)
		readHelperLine(t, r)
		readHelperLine(t, r)
		mu.Lock()
		helpers++
		mu.Unlock()
		asked <- n
		if n > 4 {
			_ = c.CloseWrite() // the listening conversation, which says nothing here
			return
		}
		if !writeHelperPrompt(t, c, "Password: ") {
			return
		}
		if n == 1 {
			_ = c.CloseWrite() // ended mid-prompt, without an answer
			return
		}
		readHelperLine(t, r)
		_, _ = io.WriteString(c, "FAILURE\n")
		_ = c.CloseWrite()
	})
	a := &polkitAgent{topic: (&daemon{}).registerTopic("polkit")}
	errs := beginPolkit(t, a, "C")
	<-asked // the helper that is ended mid-prompt
	if !nextAsked(asked, 3*time.Second) {
		t.Fatal("a helper that went away silently was not asked again")
	}
	if got := polkitStateOf(a).Error; got != "" {
		t.Errorf("a helper that went away silently put %q in the window, want nothing", got)
	}
	for i := 0; i < 3; i++ {
		a.submit("nope")
		if i < 2 && !nextAsked(asked, 3*time.Second) {
			t.Fatal("the silent exit cost an attempt: the run ended before three wrong passwords")
		}
	}
	waitRefused(t, a)
	a.cancelCurrent()
	e := <-errs
	if e == nil || e.Name != polkitErrorFailed {
		t.Fatalf("three wrong passwords after a silent exit answered %v", e)
	}
	mu.Lock()
	defer mu.Unlock()
	if helpers != 5 {
		t.Errorf("the run took %d helpers, want 1 silent exit, 3 wrong passwords and the listening conversation", helpers)
	}
}

// Our own limit is only the backstop: when it ends a waiting connection the
// drop-in is missing, and the log has to say so.
func TestPolkitHelperGraceNamesTheDropIn(t *testing.T) {
	oldGrace, oldOut := polkitHelperGrace, log.Default().Writer()
	var got lockedWriter
	gotLog := "ryoku-shell: polkit helper outlived its limit; is 20-ryoku-timeout.conf in place?"
	polkitHelperGrace = 100 * time.Millisecond
	log.SetOutput(&got)
	t.Cleanup(func() {
		log.SetOutput(oldOut)
		polkitHelperGrace = oldGrace
	})
	ready := make(chan *net.UnixConn, 1)
	polkitFakeSocket(t, func(c *net.UnixConn, _ int) {
		r := bufio.NewReader(c)
		readHelperLine(t, r)
		readHelperLine(t, r)
		if !writeHelperPrompt(t, c, "Password: ") {
			return
		}
		ready <- c
		buf := make([]byte, 1)
		for {
			if _, err := c.Read(buf); err != nil {
				return
			}
		}
	})
	a := &polkitAgent{topic: (&daemon{}).registerTopic("polkit")}
	p := &polkitPrompt{cookie: "C", respCh: make(chan string, 1), cancelCh: make(chan struct{})}
	done := make(chan bool, 1)
	go func() {
		_, cancelled, _ := a.converse("me", "C", p)
		done <- cancelled
	}()
	c := <-ready
	waitAwaiting(t, a)
	p.cancel()
	if !<-done {
		t.Fatal("converse did not answer the cancel at its limit")
	}
	deadline := time.Now().Add(3 * time.Second)
	for !strings.Contains(got.String(), gotLog) {
		if time.Now().After(deadline) {
			t.Fatalf("the log said %q, want %q", got.String(), gotLog)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !helperClosed(c, 2*time.Second) {
		t.Fatal("the connection outlived the limit")
	}
}

// The password typed in the new window belongs to the new helper: the one the
// dismissed window left waiting must never see it.
func TestPolkitSecondWindowReachesOnlyTheNewHelper(t *testing.T) {
	waiting := make(chan *net.UnixConn, 1)
	cookies := make(chan string, 4)
	answers := make(chan string, 4)
	polkitFakeSocket(t, func(c *net.UnixConn, n int) {
		r := bufio.NewReader(c)
		readHelperLine(t, r) // username
		cookie := readHelperLine(t, r)
		if n > 1 {
			cookies <- cookie
		}
		if !writeHelperPrompt(t, c, "Password: ") {
			return
		}
		if n == 1 {
			waiting <- c
			return // dismissed: it waits for an answer that never comes
		}
		answers <- readHelperLine(t, r)
		_, _ = io.WriteString(c, "SUCCESS\n")
		_ = c.CloseWrite()
	})
	a := &polkitAgent{topic: (&daemon{}).registerTopic("polkit")}
	first := beginPolkit(t, a, "cookie-one")
	c1 := <-waiting
	waitAwaiting(t, a)
	a.cancelCurrent()
	if e := <-first; e == nil || e.Name != polkitErrorCancelled {
		t.Fatalf("the dismissed window answered %v", e)
	}
	second := beginPolkit(t, a, "cookie-two")
	if got := <-cookies; got != "cookie-two" {
		t.Fatalf("the new helper was opened with cookie %q, want cookie-two", got)
	}
	waitAwaiting(t, a)
	a.submit("hunter2")
	if got := <-answers; got != "hunter2" {
		t.Fatalf("the new helper received %q, want hunter2", got)
	}
	if e := <-second; e != nil {
		t.Fatalf("the new window failed: %v", e)
	}
	// The abandoned helper got its username and cookie and nothing after them.
	_ = c1.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
	if n, err := c1.Read(make([]byte, 1)); err == nil || n != 0 {
		t.Errorf("the dismissed helper received %d more bytes", n)
	} else if !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Errorf("the dismissed helper connection read %v, want it open and silent", err)
	}
}

// polkitBus runs a private session bus and returns a dialler for it, so a test can
// own and lose the polkitd name and watch keepPolkitAgent notice.
func polkitBus(t *testing.T) func() *dbus.Conn {
	t.Helper()
	bin, err := exec.LookPath("dbus-daemon")
	if err != nil {
		t.Skip("dbus-daemon not installed")
	}
	cmd := exec.Command(bin, "--session", "--nofork", "--print-address=1")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	addr, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	return func() *dbus.Conn {
		c, err := dbus.Connect(strings.TrimSpace(addr))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = c.Close() })
		return c
	}
}

// nextLine waits for a fake helper to report something, and fails the test instead
// of hanging when the window it belongs to never comes.
func nextLine(t *testing.T, ch <-chan string, what string) string {
	t.Helper()
	select {
	case s := <-ch:
		return s
	case <-time.After(5 * time.Second):
		t.Fatalf("no %s within 5s", what)
		return ""
	}
}

// endsPolkit waits for the answer one BeginAuthentication gave polkitd.
func endsPolkit(errs <-chan *dbus.Error, wait time.Duration) (*dbus.Error, bool) {
	select {
	case e := <-errs:
		return e, true
	case <-time.After(wait):
		return nil, false
	}
}

// Two programs asking at once must not lose one of them: the second gets its own
// window after the first has ended, and each password reaches its own helper.
func TestPolkitTwoRequestsShowOneWindowAfterTheOther(t *testing.T) {
	cookies := make(chan string, 4)
	passwords := make(chan string, 4)
	polkitFakeSocket(t, func(c *net.UnixConn, _ int) {
		r := bufio.NewReader(c)
		readHelperLine(t, r) // username
		cookies <- readHelperLine(t, r)
		if !writeHelperPrompt(t, c, "Password: ") {
			return
		}
		passwords <- readHelperLine(t, r)
		_, _ = io.WriteString(c, "SUCCESS\n")
		_ = c.CloseWrite()
	})
	a := &polkitAgent{topic: (&daemon{}).registerTopic("polkit")}
	first := beginPolkit(t, a, "cookie-one")
	if got := nextLine(t, cookies, "first helper"); got != "cookie-one" {
		t.Fatalf("the first helper was opened with cookie %q, want cookie-one", got)
	}
	waitAwaiting(t, a)

	second := beginPolkit(t, a, "cookie-two")
	select {
	case got := <-cookies:
		t.Fatalf("a helper ran for %q while the first window was on screen", got)
	case <-time.After(250 * time.Millisecond):
	}

	// The window on screen answers first, and its password reaches its own helper.
	a.submit("alpha")
	if got := nextLine(t, passwords, "the first password"); got != "alpha" {
		t.Fatalf("the first helper received %q, want alpha", got)
	}
	if e, ok := endsPolkit(first, 5*time.Second); !ok || e != nil {
		t.Fatalf("the first window answered %v (answered=%v), want success", e, ok)
	}

	// Only now does the waiting request get its window, and its own password.
	if got := nextLine(t, cookies, "the second helper"); got != "cookie-two" {
		t.Fatalf("the second helper was opened with cookie %q, want cookie-two", got)
	}
	waitAwaiting(t, a)
	a.submit("beta")
	if got := nextLine(t, passwords, "the second password"); got != "beta" {
		t.Fatalf("the second helper received %q, want beta", got)
	}
	if e, ok := endsPolkit(second, 5*time.Second); !ok || e != nil {
		t.Fatalf("the second window answered %v (answered=%v), want success", e, ok)
	}
}

// A request withdrawn while it waits for the window ends at once, starts no helper,
// and leaves the window on screen alone.
func TestPolkitWithdrawnWhileWaitingOpensNoHelper(t *testing.T) {
	cookies := make(chan string, 4)
	passwords := make(chan string, 4)
	polkitFakeSocket(t, func(c *net.UnixConn, _ int) {
		r := bufio.NewReader(c)
		readHelperLine(t, r)
		cookies <- readHelperLine(t, r)
		if !writeHelperPrompt(t, c, "Password: ") {
			return
		}
		passwords <- readHelperLine(t, r)
		_, _ = io.WriteString(c, "SUCCESS\n")
		_ = c.CloseWrite()
	})
	a := &polkitAgent{topic: (&daemon{}).registerTopic("polkit")}
	first := beginPolkit(t, a, "cookie-one")
	if got := nextLine(t, cookies, "first helper"); got != "cookie-one" {
		t.Fatalf("the first helper was opened with cookie %q", got)
	}
	waitAwaiting(t, a)
	second := beginPolkit(t, a, "cookie-two")
	time.Sleep(200 * time.Millisecond) // let it reach the queue

	a.CancelAuthentication("cookie-two")
	e, ok := endsPolkit(second, 2*time.Second)
	if !ok {
		t.Fatal("the withdrawn request did not answer while it waited")
	}
	if e == nil || e.Name != polkitErrorCancelled {
		t.Errorf("the withdrawn request answered %v, want %q", e, polkitErrorCancelled)
	}
	select {
	case got := <-cookies:
		t.Errorf("a helper was started for the withdrawn request (%q)", got)
	case <-time.After(250 * time.Millisecond):
	}

	// The first window is untouched: it is still the one on screen, and still
	// takes the typed password.
	if st := polkitStateOf(a); !st.Active || st.Prompt != "Password: " {
		t.Errorf("the waiting request changed the window: %+v", st)
	}
	a.submit("hunter2")
	if got := nextLine(t, passwords, "the typed password"); got != "hunter2" {
		t.Fatalf("the first helper received %q, want hunter2", got)
	}
	if e, ok := endsPolkit(first, 5*time.Second); !ok || e != nil {
		t.Fatalf("the first window answered %v (answered=%v), want success", e, ok)
	}
}

// polkitd going away ends every request it started, the window on screen and the
// ones still waiting for their turn at it.
func TestPolkitRestartEndsTheWaitingRequest(t *testing.T) {
	connect := polkitBus(t)
	polkitd := connect()
	if _, err := polkitd.RequestName(polkitAuthorityName, dbus.NameFlagDoNotQueue); err != nil {
		t.Fatal(err)
	}
	polkitFakeSocket(t, func(c *net.UnixConn, _ int) {
		r := bufio.NewReader(c)
		readHelperLine(t, r)
		readHelperLine(t, r)
		if !writeHelperPrompt(t, c, "Password: ") {
			return
		}
		buf := make([]byte, 1)
		for {
			if _, err := c.Read(buf); err != nil {
				return
			}
		}
	})
	a := &polkitAgent{topic: (&daemon{}).registerTopic("polkit")}
	first := beginPolkit(t, a, "cookie-one")
	waitAwaiting(t, a)
	second := beginPolkit(t, a, "cookie-two")
	time.Sleep(200 * time.Millisecond) // let it reach the queue

	d := &daemon{quit: make(chan struct{}), polkit: a}
	t.Cleanup(func() { close(d.quit) })
	registered := make(chan struct{}, 4)
	go d.keepPolkitAgent(connect(), func() error { registered <- struct{}{}; return nil })
	select {
	case <-registered:
	case <-time.After(5 * time.Second):
		t.Fatal("the agent did not register")
	}

	_ = polkitd.Close()
	for _, errs := range []<-chan *dbus.Error{first, second} {
		e, ok := endsPolkit(errs, 5*time.Second)
		if !ok {
			t.Error("a request stayed open when polkitd went away")
			continue
		}
		if e == nil || e.Name != polkitErrorCancelled {
			t.Errorf("a request of the stopped polkitd answered %v, want %q", e, polkitErrorCancelled)
		}
	}
}

func parseUint32(s string) (uint32, error) {
	v, err := strconv.ParseUint(s, 10, 32)
	return uint32(v), err
}

// polkitWaitAsked blocks until the window asks again and hands back the new count.
func polkitWaitAsked(t *testing.T, a *polkitAgent, prev int) int {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for polkitStateOf(a).Asked <= prev {
		if time.Now().After(deadline) {
			t.Fatalf("the window stopped asking after prompt %d", prev)
		}
		time.Sleep(5 * time.Millisecond)
	}
	return polkitStateOf(a).Asked
}

// A retry under the very same error text still has to reach the window as a
// new ask, or QML leaves the field stuck on "Checking..." after the second
// wrong password and only Cancel works.
func TestPolkitAskedRisesAfterEachWrongPassword(t *testing.T) {
	asked := make(chan int, 8)
	polkitFakeSocket(t, func(c *net.UnixConn, n int) {
		r := bufio.NewReader(c)
		readHelperLine(t, r)
		readHelperLine(t, r)
		asked <- n
		if !writeHelperPrompt(t, c, "Password: ") {
			return
		}
		readHelperLine(t, r)
		_, _ = io.WriteString(c, "FAILURE\n")
		_ = c.CloseWrite()
	})
	a := &polkitAgent{topic: (&daemon{}).registerTopic("polkit")}
	errs := beginPolkit(t, a, "C")
	<-asked
	first := polkitWaitAsked(t, a, 0)
	a.submit("nope")
	<-asked
	second := polkitWaitAsked(t, a, first)
	a.submit("nope")
	<-asked
	third := polkitWaitAsked(t, a, second)
	if st := polkitStateOf(a); st.Error != polkitRetryError {
		t.Fatalf("the second retry carried %q, want the same text %q", st.Error, polkitRetryError)
	}
	if !(first < second && second < third) {
		t.Errorf("the ask counts %d, %d, %d did not rise with each wrong password", first, second, third)
	}
	a.submit("nope")
	waitRefused(t, a)
	a.cancelCurrent()
	if e := <-errs; e == nil || e.Name != polkitErrorFailed {
		t.Fatalf("three wrong passwords answered %v", e)
	}
}

// A helper that went away is asked again with no error text at all, so the
// count is the only thing telling QML the window is live again.
func TestPolkitAskedRisesAfterAHelperVanishes(t *testing.T) {
	asked := make(chan int, 8)
	polkitFakeSocket(t, func(c *net.UnixConn, n int) {
		r := bufio.NewReader(c)
		readHelperLine(t, r)
		readHelperLine(t, r)
		asked <- n
		if !writeHelperPrompt(t, c, "Password: ") {
			return
		}
		if n == 1 {
			_ = c.CloseWrite() // ended mid-prompt, before any answer reached PAM
			return
		}
		readHelperLine(t, r)
		_, _ = io.WriteString(c, "FAILURE\n")
		_ = c.CloseWrite()
	})
	a := &polkitAgent{topic: (&daemon{}).registerTopic("polkit")}
	errs := beginPolkit(t, a, "C")
	<-asked
	polkitWaitAsked(t, a, 0) // the first prompt is ask 1 on a fresh agent
	<-asked                  // the silent exit asked the window again
	second := polkitWaitAsked(t, a, 1)
	if st := polkitStateOf(a); st.Error != "" {
		t.Errorf("a helper that went away put %q in the window, want no error text", st.Error)
	}
	if second != 2 {
		t.Errorf("the retry after a helper that went away was ask %d, want 2", second)
	}
	a.submit("nope")
	if !nextAsked(asked, 3*time.Second) {
		t.Fatal("the window never asked again after the wrong password")
	}
	a.cancelCurrent()
	if e := <-errs; e == nil || e.Name != polkitErrorCancelled {
		t.Fatalf("the dismissed request answered %v", e)
	}
}

// A second request follows the first closely enough that QML may never see the
// empty frame between them; its prompts must still carry a higher count.
func TestPolkitAskedRisesBetweenBackToBackRequests(t *testing.T) {
	asked := make(chan int, 8)
	polkitFakeSocket(t, func(c *net.UnixConn, n int) {
		r := bufio.NewReader(c)
		readHelperLine(t, r)
		readHelperLine(t, r)
		asked <- n
		if !writeHelperPrompt(t, c, "Password: ") {
			return
		}
		readHelperLine(t, r)
		_, _ = io.WriteString(c, "SUCCESS\n")
		_ = c.CloseWrite()
	})
	a := &polkitAgent{topic: (&daemon{}).registerTopic("polkit")}
	firstErrs := beginPolkit(t, a, "one")
	<-asked
	first := polkitWaitAsked(t, a, 0)
	a.submit("alpha")
	if e := <-firstErrs; e != nil {
		t.Fatalf("the first request answered %v, want success", e)
	}
	secondErrs := beginPolkit(t, a, "two")
	<-asked
	second := polkitWaitAsked(t, a, first)
	if second <= first {
		t.Errorf("the second request asked at %d, not above the first at %d", second, first)
	}
	a.submit("beta")
	if e := <-secondErrs; e != nil {
		t.Fatalf("the second request answered %v, want success", e)
	}
}

// After the last refusal the window stays, holding PAM's own words, and the
// extra conversation is heard but never answered. pam_faillock speaks there,
// before the first prompt, and its end is what the reader has to see.
func TestPolkitRefusalCarriesTheSystemLines(t *testing.T) {
	var mu sync.Mutex
	var listener *net.UnixConn
	polkitFakeSocket(t, func(c *net.UnixConn, n int) {
		r := bufio.NewReader(c)
		readHelperLine(t, r)
		readHelperLine(t, r)
		if n > polkitMaxAttempts {
			_, _ = io.WriteString(c,
				"PAM_TEXT_INFO The account is locked due to 3 failed logins.\n"+
					"PAM_ERROR_MSG (10 minutes left\\tto unlock)\n"+
					"PAM_TEXT_INFO Place your finger on the reader\n"+
					"PAM_PROMPT_ECHO_OFF Password: \n")
			mu.Lock()
			listener = c
			mu.Unlock()
			return // stays open, so the test itself sees any byte written to it
		}
		if !writeHelperPrompt(t, c, "Password: ") {
			return
		}
		readHelperLine(t, r)
		_, _ = io.WriteString(c, "FAILURE\n")
		_ = c.CloseWrite()
	})
	a := &polkitAgent{topic: (&daemon{}).registerTopic("polkit")}
	errs := beginPolkit(t, a, "C")
	for i := 0; i < polkitMaxAttempts; i++ {
		waitAwaiting(t, a)
		a.submit("nope")
	}
	st := waitRefused(t, a)
	if !st.Active || st.Message != "Install" || st.Refused != true {
		t.Errorf("the last frame is %+v, want an active refused Install frame", st)
	}
	if st.Info != "The account is locked due to 3 failed logins.\n(10 minutes left\tto unlock)" {
		t.Errorf("the frame carries %q, want pam_faillock's own lines in order", st.Info)
	}
	if st.Asked != polkitMaxAttempts {
		t.Errorf("the ask count is %d on the last card, want %d", st.Asked, polkitMaxAttempts)
	}
	if st.Prompt != "" || st.Error != "" || st.Fingerprint != "" {
		t.Errorf("the refused frame asks something: %+v", st)
	}
	a.cancelCurrent()
	if e := <-errs; e == nil || e.Name != polkitErrorFailed {
		t.Fatalf("closing the window answered %v, want %q", e, polkitErrorFailed)
	}
	mu.Lock()
	c := listener
	mu.Unlock()
	if c == nil {
		t.Fatal("the listening helper never connected")
	}
	// The prompt it showed is never answered: an answer would count as another
	// wrong password, and closing our end would count as one too.
	if err := c.SetReadDeadline(time.Now().Add(300 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Read(make([]byte, 1)); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("the listening helper was written to: %v", err)
	}
	if err := c.SetWriteDeadline(time.Now().Add(300 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Write([]byte(".")); err != nil {
		t.Fatalf("the listening helper's connection was closed by us: %v", err)
	}
}

// A typed answer while the refused frame is up goes nowhere: it is not consumed
// and no further helper starts.
func TestPolkitAnswerToARefusedFrameGoesNowhere(t *testing.T) {
	asked := make(chan int, 8)
	polkitFakeSocket(t, func(c *net.UnixConn, n int) {
		r := bufio.NewReader(c)
		readHelperLine(t, r)
		readHelperLine(t, r)
		asked <- n
		if n > polkitMaxAttempts {
			return // holds the refusal open, says nothing before its timeout
		}
		if !writeHelperPrompt(t, c, "Password: ") {
			return
		}
		readHelperLine(t, r)
		_, _ = io.WriteString(c, "FAILURE\n")
		_ = c.CloseWrite()
	})
	oldWait := polkitListenWait
	polkitListenWait = 300 * time.Millisecond
	t.Cleanup(func() { polkitListenWait = oldWait })
	a := &polkitAgent{topic: (&daemon{}).registerTopic("polkit")}
	errs := beginPolkit(t, a, "C")
	for i := 0; i < polkitMaxAttempts; i++ {
		<-asked
		a.submit("nope")
	}
	waitRefused(t, a)
	drainAsked(asked)
	a.submit("late")
	a.cancelCurrent()
	if e := <-errs; e == nil || e.Name != polkitErrorFailed {
		t.Fatalf("the window answered %v, want Failed after the close", e)
	}
	if nextAsked(asked, 300*time.Millisecond) {
		t.Fatal("a refused frame that took an answer started another helper")
	}
}

// The refusal frame shows with no lines when PAM says none, so the window never
// waits on words that are not there.
func TestPolkitRefusalWithoutSystemLines(t *testing.T) {
	polkitFakeSocket(t, func(c *net.UnixConn, n int) {
		r := bufio.NewReader(c)
		readHelperLine(t, r)
		readHelperLine(t, r)
		if n > polkitMaxAttempts {
			_ = c.CloseWrite() // openable but silent: the frame has no lines
			return
		}
		if !writeHelperPrompt(t, c, "Password: ") {
			return
		}
		readHelperLine(t, r)
		_, _ = io.WriteString(c, "FAILURE\n")
		_ = c.CloseWrite()
	})
	a := &polkitAgent{topic: (&daemon{}).registerTopic("polkit")}
	errs := beginPolkit(t, a, "C")
	for i := 0; i < polkitMaxAttempts; i++ {
		waitAwaiting(t, a)
		a.submit("nope")
	}
	if st := waitRefused(t, a); st.Info != "" {
		t.Errorf("a silent PAM left %q in the refused frame", st.Info)
	}
	a.cancelCurrent()
	if e := <-errs; e == nil || e.Name != polkitErrorFailed {
		t.Fatalf("the refusal answered %v, want Failed", e)
	}
}

// polkitd taking the request back closes the refused window, and the answer
// stays Failed: the password was refused, however the window went away.
func TestPolkitWithdrawalClosesARefusedFrame(t *testing.T) {
	polkitFakeSocket(t, func(c *net.UnixConn, n int) {
		r := bufio.NewReader(c)
		readHelperLine(t, r)
		readHelperLine(t, r)
		if n > polkitMaxAttempts {
			_, _ = io.WriteString(c, "PAM_TEXT_INFO The account is locked.\n")
			buf := make([]byte, 1)
			for {
				if _, err := c.Read(buf); err != nil {
					return
				}
			}
		}
		if !writeHelperPrompt(t, c, "Password: ") {
			return
		}
		readHelperLine(t, r)
		_, _ = io.WriteString(c, "FAILURE\n")
		_ = c.CloseWrite()
	})
	a := &polkitAgent{topic: (&daemon{}).registerTopic("polkit")}
	errs := beginPolkit(t, a, "C")
	for i := 0; i < polkitMaxAttempts; i++ {
		waitAwaiting(t, a)
		a.submit("nope")
	}
	waitRefused(t, a)
	if e := a.CancelAuthentication("C"); e != nil {
		t.Fatalf("CancelAuthentication answered %v", e)
	}
	if e := <-errs; e == nil || e.Name != polkitErrorFailed {
		t.Fatalf("a withdrawn refusal answered %v, want Failed, never Cancelled", e)
	}
}

// The refused window is the one window: the next request takes its turn only
// once the reader has closed it.
func TestPolkitRefusedWindowHoldsTheNextRequest(t *testing.T) {
	asked := make(chan int, 8)
	polkitFakeSocket(t, func(c *net.UnixConn, n int) {
		r := bufio.NewReader(c)
		readHelperLine(t, r)
		readHelperLine(t, r)
		asked <- n
		if n == 4 {
			_, _ = io.WriteString(c, "PAM_TEXT_INFO The account is locked.\nPAM_PROMPT_ECHO_OFF Password: \n")
			buf := make([]byte, 1)
			for {
				if _, err := c.Read(buf); err != nil {
					return
				}
			}
		}
		if !writeHelperPrompt(t, c, "Password: ") {
			return
		}
		if n <= polkitMaxAttempts {
			readHelperLine(t, r)
			_, _ = io.WriteString(c, "FAILURE\n")
			_ = c.CloseWrite()
			return
		}
		buf := make([]byte, 1)
		for {
			if _, err := c.Read(buf); err != nil {
				return
			}
		}
	})
	a := &polkitAgent{topic: (&daemon{}).registerTopic("polkit")}
	first := beginPolkit(t, a, "C")
	for i := 0; i < polkitMaxAttempts; i++ {
		<-asked
		a.submit("nope")
	}
	waitRefused(t, a)
	drainAsked(asked)
	second := beginPolkit(t, a, "D")
	if nextAsked(asked, 300*time.Millisecond) {
		t.Fatal("the waiting request opened a helper while the refusal held the window")
	}
	a.cancelCurrent()
	if e := <-first; e == nil || e.Name != polkitErrorFailed {
		t.Fatalf("the refused request answered %v, want Failed", e)
	}
	<-asked
	deadline := time.Now().Add(5 * time.Second)
	for {
		st := polkitStateOf(a)
		if st.Active && !st.Refused && st.Prompt != "" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the waiting request never got its window")
		}
		time.Sleep(5 * time.Millisecond)
	}
	a.cancelCurrent()
	if e := <-second; e == nil || e.Name != polkitErrorCancelled {
		t.Fatalf("the dismissed second request answered %v, want Cancelled", e)
	}
}

// A dismissal answers Cancelled and costs nothing: no listening conversation,
// no refused frame.
func TestPolkitCancelDoesNotListen(t *testing.T) {
	asked := make(chan int, 8)
	polkitFakeSocket(t, func(c *net.UnixConn, n int) {
		r := bufio.NewReader(c)
		readHelperLine(t, r)
		readHelperLine(t, r)
		asked <- n
		if !writeHelperPrompt(t, c, "Password: ") {
			return
		}
		buf := make([]byte, 1)
		for {
			if _, err := c.Read(buf); err != nil {
				return
			}
		}
	})
	a := &polkitAgent{topic: (&daemon{}).registerTopic("polkit")}
	errs := beginPolkit(t, a, "C")
	<-asked
	waitAwaiting(t, a)
	a.cancelCurrent()
	if e := <-errs; e == nil || e.Name != polkitErrorCancelled {
		t.Fatalf("a dismissed window answered %v, want Cancelled", e)
	}
	if polkitStateOf(a).Refused {
		t.Error("a cancel left a refused frame")
	}
	if nextAsked(asked, 300*time.Millisecond) {
		t.Fatal("a cancel opened the listening conversation")
	}
}

// A right password ends the run: nothing is asked of PAM after the SUCCESS.
func TestPolkitSuccessDoesNotListen(t *testing.T) {
	asked := make(chan int, 8)
	polkitFakeSocket(t, func(c *net.UnixConn, n int) {
		r := bufio.NewReader(c)
		readHelperLine(t, r)
		readHelperLine(t, r)
		asked <- n
		if !writeHelperPrompt(t, c, "Password: ") {
			return
		}
		readHelperLine(t, r)
		_, _ = io.WriteString(c, "SUCCESS\n")
		_ = c.CloseWrite()
	})
	a := &polkitAgent{topic: (&daemon{}).registerTopic("polkit")}
	errs := beginPolkit(t, a, "C")
	<-asked
	a.submit("right")
	if e := <-errs; e != nil {
		t.Fatalf("a success answered %v", e)
	}
	if polkitStateOf(a).Refused {
		t.Error("a success left a refused frame")
	}
	if nextAsked(asked, 300*time.Millisecond) {
		t.Fatal("a success opened the listening conversation")
	}
}

// A request polkitd takes back while the extra conversation is still being heard
// ends at once and never shows the last card.
func TestPolkitWithdrawalWhileListening(t *testing.T) {
	asked := make(chan int, 8)
	polkitFakeSocket(t, func(c *net.UnixConn, n int) {
		r := bufio.NewReader(c)
		readHelperLine(t, r)
		readHelperLine(t, r)
		asked <- n
		if n > polkitMaxAttempts {
			_, _ = c.Read(make([]byte, 1)) // silent until the test ends
			return
		}
		if !writeHelperPrompt(t, c, "Password: ") {
			return
		}
		readHelperLine(t, r)
		_, _ = io.WriteString(c, "FAILURE\n")
		_ = c.CloseWrite()
	})
	old := polkitListenWait
	polkitListenWait = time.Minute
	t.Cleanup(func() { polkitListenWait = old })
	a := &polkitAgent{topic: (&daemon{}).registerTopic("polkit")}
	errs := beginPolkit(t, a, "C")
	for i := 0; i < polkitMaxAttempts; i++ {
		<-asked
		a.submit("nope")
	}
	<-asked
	if e := a.CancelAuthentication("C"); e != nil {
		t.Fatalf("CancelAuthentication answered %v", e)
	}
	select {
	case e := <-errs:
		if e == nil || e.Name != polkitErrorFailed {
			t.Fatalf("the withdrawn request answered %v, want Failed", e)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the withdrawal waited for the listening to end")
	}
}

// A helper that cannot even be started judged no password, so there is nothing
// to say about one: the request fails and no window is left behind.
func TestPolkitBrokenHelperShowsNoRefusal(t *testing.T) {
	polkitFakeSocket(t, func(*net.UnixConn, int) {})
	polkitHelperSocket += ".gone"
	a := &polkitAgent{topic: (&daemon{}).registerTopic("polkit")}
	errs := beginPolkit(t, a, "C")
	select {
	case e := <-errs:
		if e == nil || e.Name != polkitErrorFailed {
			t.Fatalf("a broken helper answered %v, want Failed", e)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a broken helper left a window saying the password was refused")
	}
}

// A reader or a security key asked before the password would be started again by
// the extra conversation, ahead of any word about a lock. It is not opened, and
// the last card shows our line alone.
func TestPolkitRefusalDoesNotStartAReaderAgain(t *testing.T) {
	for _, line := range []string{
		"PAM_TEXT_INFO Place your finger on the reader",
		"PAM_ERROR_MSG Failed to match fingerprint",
		"PAM_TEXT_INFO Please touch the device.",
	} {
		t.Run(line, func(t *testing.T) {
			asked := make(chan int, 8)
			polkitFakeSocket(t, func(c *net.UnixConn, n int) {
				r := bufio.NewReader(c)
				readHelperLine(t, r)
				readHelperLine(t, r)
				asked <- n
				_, _ = io.WriteString(c, line+"\n")
				if n > polkitMaxAttempts || !writeHelperPrompt(t, c, "Password: ") {
					return
				}
				readHelperLine(t, r)
				_, _ = io.WriteString(c, "FAILURE\n")
				_ = c.CloseWrite()
			})
			a := &polkitAgent{topic: (&daemon{}).registerTopic("polkit")}
			errs := beginPolkit(t, a, "C")
			for i := 0; i < polkitMaxAttempts; i++ {
				<-asked
				waitAwaiting(t, a)
				a.submit("nope")
			}
			if st := waitRefused(t, a); st.Info != "" || st.Fingerprint != "" {
				t.Errorf("the last card asks for a touch: %+v", st)
			}
			if nextAsked(asked, 300*time.Millisecond) {
				t.Error("the reader was started again")
			}
			a.cancelCurrent()
			if e := <-errs; e == nil || e.Name != polkitErrorFailed {
				t.Fatalf("the refusal answered %v, want Failed", e)
			}
		})
	}
}

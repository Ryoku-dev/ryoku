package main

import (
	"bufio"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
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
	connect := func() *dbus.Conn {
		c, err := dbus.Connect(strings.TrimSpace(addr))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = c.Close() })
		return c
	}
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

func parseUint32(s string) (uint32, error) {
	v, err := strconv.ParseUint(s, 10, 32)
	return uint32(v), err
}

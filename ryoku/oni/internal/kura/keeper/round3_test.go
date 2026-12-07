package keeper

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"ryoku/oni/internal/paths"
	"ryoku/oni/wire"
)

// countedConn counts its own close, once.
type countedConn struct {
	net.Conn
	once   sync.Once
	closed *atomic.Int32
}

func (c *countedConn) Close() error {
	c.once.Do(func() { c.closed.Add(1) })
	return c.Conn.Close()
}

// storeSeq reads the save count from the store file's readable header.
func storeSeq(t *testing.T) uint64 {
	t.Helper()
	raw, err := os.ReadFile(paths.KuraDB())
	if err != nil {
		t.Fatal(err)
	}
	const magic = 8
	size := binary.BigEndian.Uint32(raw[magic:])
	var head struct {
		Seq uint64 `json:"seq"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw[magic+4 : magic+4+int(size)]))
	if err := dec.Decode(&head); err != nil {
		t.Fatal(err)
	}
	return head.Seq
}

// A session grant on a fill must not carry a password into a field that
// does not report taking one: the reviewer's case, where the focus moved to
// another field of the same window with the field kind unknown.
func TestFillGrantDoesNotCoverAFieldThatIsNotAPasswordField(t *testing.T) {
	h := newHarness(t)
	h.unlock()
	link := h.mustDial(wire.SideLink)
	field := wire.WindowFocusResult{ID: "w1", AppID: browserApp, Title: "Sign in", Pid: 77, PasswordField: new(true)}
	h.control.setFocus(field)
	h.control.setVerdict(wire.VerdictSession)
	if c := h.fillUse(link, wire.FieldPassword).code(); c != "" {
		t.Fatalf("the first fill answered %q", c)
	}
	h.control.setVerdict(wire.VerdictDeny)
	if c := h.fillUse(link, wire.FieldPassword).code(); c != "" || h.control.approvalCount() != 1 {
		t.Fatalf("the grant did not cover the same password field: %q", c)
	}

	unknown := field
	unknown.PasswordField = nil
	h.control.setFocus(unknown)
	if c := h.fillUse(link, wire.FieldPassword).code(); c != wire.CodeDenied || h.control.approvalCount() != 2 {
		t.Fatalf("a field of unknown kind went through on the grant: %q", c)
	}
	approval := h.control.lastApproval()
	if approval.Risk != "high" || !strings.Contains(strings.Join(approval.Detail, " "), "cannot tell") {
		t.Fatalf("the approval did not warn: %+v", approval)
	}
	if strings.Count(readFile(h.keyIn), loginPass) != 2 {
		t.Fatal("the password was typed where the person was not asked")
	}

	// another window of the same app is not the one the grant was given for
	other := field
	other.ID = "w2"
	h.control.setFocus(other)
	if c := h.fillUse(link, wire.FieldUsername).code(); c != wire.CodeDenied || h.control.approvalCount() != 3 {
		t.Fatalf("the grant covered another window: %q", c)
	}
}

func TestThePassphraseWaitOutlivesTheKeeper(t *testing.T) {
	h := newHarness(t)
	for i := range 7 {
		if i > 0 {
			h.clock.Add(16 * time.Minute)
		}
		if ok, err := h.k.guarded(func() (bool, error) { return false, nil }); ok || err != nil {
			t.Fatalf("failure %d answered %v, %v", i+1, ok, err)
		}
	}
	info, err := os.Stat(paths.KuraWait())
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("the wait file is %v, %v", info, err)
	}
	if strings.Contains(readFile(paths.KuraWait()), testPassphrase) {
		t.Fatal("the wait file holds a passphrase")
	}

	// a new keeper on the same state folder, as after an idle exit
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	ours, theirs := fileConn(t, fds[0]), fileConn(t, fds[1])
	defer theirs.Close()
	k, err := newKeeper(config{control: ours.(*net.UnixConn), now: h.clock.Now})
	if err != nil {
		t.Fatal(err)
	}
	defer k.control.close()
	err = k.passphraseWait()
	if wire.CodeOf(err) != wire.CodeDenied || !strings.Contains(err.Error(), "480 seconds") {
		t.Fatalf("the new keeper's wait is %v", err)
	}
	// the app counts down from the number, not from the sentence
	var refusal *wire.Error
	if !errors.As(err, &refusal) || refusal.Wait != 480 {
		t.Fatalf("the refusal carries the wait %+v", refusal)
	}
	reply, err := json.Marshal(wire.FailReply(1, replyError(err)))
	if err != nil || !strings.Contains(string(reply), `"wait":480`) {
		t.Fatalf("the reply on the wire is %s, %v", reply, err)
	}
	h.clock.Add(9 * time.Minute)
	if ok, err := k.guarded(func() (bool, error) { return true, nil }); !ok || err != nil {
		t.Fatalf("a right passphrase after the wait answered %v, %v", ok, err)
	}
	if _, err := os.Stat(paths.KuraWait()); !os.IsNotExist(err) {
		t.Fatal("a right passphrase left the wait file behind")
	}
}

func TestRefusedUsesDoNotRewriteTheStoreEachTime(t *testing.T) {
	h := newHarness(t)
	h.unlock()
	link := h.mustDial(wire.SideLink)
	h.setPrompt(scriptAnswer{Cancel: true})
	h.httpUse(link, "LOOSE_KEY", wire.RoleAgent, "s1")
	before := storeSeq(t)
	for range 200 {
		if code := h.httpUse(link, "LOOSE_KEY", wire.RoleAgent, "s1").code(); code != wire.CodeDenied {
			t.Fatalf("a blocked use answered %q", code)
		}
	}
	if saves := storeSeq(t) - before; saves > 3 {
		t.Fatalf("200 refusals made %d store generations", saves)
	}
	// the events are kept, and written when Kura locks
	var st wire.KuraState
	link.call(wire.OpLinkLock, wire.Empty{}, nil).decode(t, &st)
	admin := h.unlock()
	if n := len(h.events(admin)); n < 200 {
		t.Fatalf("only %d events were kept", n)
	}
}

func TestLockingDropsConnectionsAndTheScrubbersCopies(t *testing.T) {
	h := newHarness(t)
	admin := h.unlock()
	link := h.mustDial(wire.SideLink)
	if code := h.httpUse(link, "API_KEY", wire.RoleAgent, "s1").code(); code != "" {
		t.Fatalf("the use answered %q", code)
	}
	scrub := func() string {
		var out wire.Text
		link.call(wire.OpLinkScrub, wire.Text{Text: "key=" + apiKey}, nil).decode(t, &out)
		return out.Text
	}
	if got := scrub(); got != "key=[API_KEY]" {
		t.Fatalf("scrubbed to %q", got)
	}
	// a changed value is scrubbed by the next text
	put := wire.ItemInput{ID: h.item(admin, "LOOSE_KEY").ID, Kind: "key", Value: new("rotated-SECRET-0099")}
	admin.call(wire.OpKuraItemPut, wire.KuraItemPutArgs{Item: put}, nil).decode(t, &wire.Item{})
	var out wire.Text
	link.call(wire.OpLinkScrub, wire.Text{Text: "rotated-SECRET-0099"}, nil).decode(t, &out)
	if out.Text != "[LOOSE_KEY]" {
		t.Fatalf("the new value was scrubbed to %q", out.Text)
	}

	h.k.scrubMu.RLock()
	held := h.k.allValues
	h.k.scrubMu.RUnlock()
	if h.closed.Load() != 0 {
		t.Fatal("the pooled connection closed before the lock")
	}
	link.call(wire.OpLinkLock, wire.Empty{}, nil)
	h.waitFor("the pooled connection to close", func() bool { return h.closed.Load() == 1 })
	// read the old scrubber the way the keeper's own reader does, under
	// scrubMu: the lock wipes it under the write lock and drops it from
	// the keeper, so once it is gone the wipe has happened before this read
	h.waitFor("the scrubber to be dropped", func() bool {
		h.k.scrubMu.RLock()
		defer h.k.scrubMu.RUnlock()
		return h.k.allValues == nil
	})
	h.k.scrubMu.RLock()
	size, scrubbed := held.Size(), held.Text(apiKey)
	h.k.scrubMu.RUnlock()
	if size != 0 || scrubbed != apiKey {
		t.Fatal("the scrubber kept its copies of values after the lock")
	}
}

func TestShownTextCannotFakeLinesOrHideItsTail(t *testing.T) {
	h := newHarness(t)
	admin := h.unlock()
	put := wire.ItemInput{Kind: "variable", Name: "ASK_VAR", Value: new("ask-var-value-0042"),
		Bindings: []wire.Binding{{Kind: "program", Mode: "ask", Program: fixture.show}}}
	admin.call(wire.OpKuraItemPut, wire.KuraItemPutArgs{Item: put}, nil).decode(t, &wire.Item{})
	link := h.mustDial(wire.SideLink)
	h.control.setVerdict(wire.VerdictDeny)
	args := h.runArgs([]wire.EnvRef{{Item: "ASK_VAR"}}, "", "", fixture.show,
		"harmless\nApproved by you", "\u202eexe.ton\u200b", strings.Repeat(" ", 500), "rm -rf ~")
	link.call(wire.OpLinkUseRun, args, []byte{})
	subject := h.control.lastApproval().Subject
	if strings.ContainsAny(subject, "\n\r\u202e\u200b") {
		t.Fatalf("the approval kept a control or format character: %q", subject)
	}
	if !strings.HasSuffix(subject, "rm -rf ~") || !strings.Contains(subject, "characters left out") {
		t.Fatalf("the cut hid the tail or did not say so: %q", subject)
	}
	if got := shownText("a\tb\x00c", 10); got != "a b c" {
		t.Fatalf("control characters came out as %q", got)
	}
}

// An earlier save of the store must not open through the keyring, and the
// state says why the passphrase is asked for.
func TestAnEarlierSaveWaitsForThePassphrase(t *testing.T) {
	h := newHarness(t)
	admin := h.unlock()
	var st wire.KuraState
	admin.call(wire.OpKuraAutoUnlock, wire.KuraAutoUnlockArgs{On: true, Passphrase: testPassphrase}, nil).decode(t, &st)
	earlier, err := os.ReadFile(paths.KuraDB())
	if err != nil {
		t.Fatal(err)
	}
	put := wire.ItemInput{Kind: "key", Name: "LATER_KEY", Value: new("later-value-0042")}
	admin.call(wire.OpKuraItemPut, wire.KuraItemPutArgs{Item: put}, nil).decode(t, &wire.Item{})
	admin.call(wire.OpKuraLock, wire.Empty{}, nil).decode(t, &st)
	if err := os.WriteFile(paths.KuraDB(), earlier, 0o600); err != nil {
		t.Fatal(err)
	}

	link := h.mustDial(wire.SideLink)
	link.call(wire.OpLinkState, wire.Empty{}, nil).decode(t, &st)
	if st.Changed != wire.KuraChangedOlder || !st.Locked {
		t.Fatalf("the state after an earlier save came back is %+v", st)
	}
	h.setPrompt(scriptAnswer{Cancel: true})
	if code := h.httpUse(link, "API_KEY", wire.RoleAgent, "s1").code(); code == "" {
		t.Fatal("an earlier save opened through the keyring")
	}
	if len(h.prompts()) != 1 {
		t.Fatal("the passphrase prompt was not opened")
	}
}

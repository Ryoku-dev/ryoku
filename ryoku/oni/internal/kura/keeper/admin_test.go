package keeper

import (
	"encoding/base32"
	"errors"
	"strings"
	"testing"
	"time"

	"ryoku/oni/internal/kura/fill"
	"ryoku/oni/wire"
)

func TestLinkRefusesAProcessThatIsNotTheParent(t *testing.T) {
	h := newHarness(t, withParent(1))
	if _, err := h.dial(wire.SideLink, true); !errors.Is(err, errNoReady) {
		t.Fatalf("a process other than the parent reached the link socket: %v", err)
	}
	// the admin socket still serves the same process
	if _, err := h.dial(wire.SideKuraAdmin, true); err != nil {
		t.Fatalf("the admin socket refused the same user: %v", err)
	}
}

func TestAdminOpsNeedTheConnectionProven(t *testing.T) {
	h := newHarness(t)
	admin := h.mustDial(wire.SideKuraAdmin)
	var st wire.KuraState
	admin.call(wire.OpKuraState, wire.Empty{}, nil).decode(t, &st)
	if !st.Exists || !st.Locked {
		t.Fatalf("state before unlock is %+v", st)
	}
	for _, op := range []string{wire.OpKuraItems, wire.OpKuraLock, wire.OpKuraEvents, wire.OpKuraGrants} {
		if code := admin.call(op, wire.Empty{}, nil).code(); code != wire.CodeDenied {
			t.Errorf("%s before proof answered %q, want denied", op, code)
		}
	}
	if code := admin.call(wire.OpKuraUnlock, wire.KuraUnlockArgs{Passphrase: "not the passphrase"}, nil).code(); code != wire.CodeDenied {
		t.Fatalf("a wrong passphrase answered %q", code)
	}
	if code := admin.call(wire.OpKuraItems, wire.KuraItemsArgs{}, nil).code(); code != wire.CodeDenied {
		t.Fatalf("a wrong passphrase proved the connection: %q", code)
	}
	admin.call(wire.OpKuraUnlock, wire.KuraUnlockArgs{Passphrase: testPassphrase}, nil).decode(t, &st)
	if st.Locked || st.Items != 10 {
		t.Fatalf("state after unlock is %+v", st)
	}
	var items wire.KuraItemsResult
	admin.call(wire.OpKuraItems, wire.KuraItemsArgs{Kind: "key"}, nil).decode(t, &items)
	if len(items.Items) != 3 {
		t.Fatalf("listed %d keys, want 3", len(items.Items))
	}

	// a second connection is not proven by the first one's unlock
	other := h.mustDial(wire.SideKuraAdmin)
	if code := other.call(wire.OpKuraItems, wire.KuraItemsArgs{}, nil).code(); code != wire.CodeDenied {
		t.Fatalf("an unproven connection listed items: %q", code)
	}
	other.call(wire.OpKuraAuth, wire.PassphraseArgs{Passphrase: testPassphrase}, nil).decode(t, &st)
	other.call(wire.OpKuraItems, wire.KuraItemsArgs{}, nil).decode(t, &items)
	if len(items.Items) != 10 {
		t.Fatalf("listed %d items after auth, want 10", len(items.Items))
	}
}

func TestRevealNeedsThePassphraseEveryTime(t *testing.T) {
	h := newHarness(t)
	admin := h.unlock()
	id := h.item(admin, "API_KEY").ID
	if code := admin.call(wire.OpKuraItemReveal, wire.KuraItemRevealArgs{ID: id}, nil).code(); code != wire.CodeDenied {
		t.Fatalf("reveal without the passphrase answered %q", code)
	}
	if code := admin.call(wire.OpKuraItemReveal, wire.KuraItemRevealArgs{ID: id, Passphrase: "wrong passphrase"}, nil).code(); code != wire.CodeDenied {
		t.Fatalf("reveal with a wrong passphrase answered %q", code)
	}

	// the reveal reply is the one place a value may cross a socket, so it
	// travels on a connection the sweep does not read
	private, err := h.dial(wire.SideKuraAdmin, false)
	if err != nil {
		t.Fatal(err)
	}
	var st wire.KuraState
	private.call(wire.OpKuraAuth, wire.PassphraseArgs{Passphrase: testPassphrase}, nil).decode(t, &st)
	var res wire.KuraItemRevealResult
	private.call(wire.OpKuraItemReveal, wire.KuraItemRevealArgs{ID: id, Passphrase: testPassphrase}, nil).decode(t, &res)
	if res.Value != apiKey {
		t.Fatal("reveal returned the wrong value")
	}
	if code := private.call(wire.OpKuraItemReveal, wire.KuraItemRevealArgs{ID: id}, nil).code(); code != wire.CodeDenied {
		t.Fatalf("a second reveal without the passphrase answered %q", code)
	}
}

func TestWrongPassphrasesCountAcrossConnectionsAndThePrompt(t *testing.T) {
	h := newHarness(t)
	wrong := func(c *client) answer {
		t.Helper()
		return c.call(wire.OpKuraUnlock, wire.KuraUnlockArgs{Passphrase: "wrong passphrase"}, nil)
	}
	first, second := h.mustDial(wire.SideKuraAdmin), h.mustDial(wire.SideKuraAdmin)
	wrong(first)
	wrong(first)
	if code := wrong(second).code(); code != wire.CodeDenied {
		t.Fatalf("the third wrong passphrase answered %q", code)
	}
	// a fresh connection with the right passphrase waits too
	third := h.mustDial(wire.SideKuraAdmin)
	a := third.call(wire.OpKuraUnlock, wire.KuraUnlockArgs{Passphrase: testPassphrase}, nil)
	if a.code() != wire.CodeDenied || !strings.Contains(a.reply.Error.Message, "30 seconds") {
		t.Fatalf("the right passphrase during the wait answered %+v", a.reply)
	}
	h.clock.Add(31 * time.Second)
	wrong(third)
	a = third.call(wire.OpKuraUnlock, wire.KuraUnlockArgs{Passphrase: testPassphrase}, nil)
	if a.code() != wire.CodeDenied || !strings.Contains(a.reply.Error.Message, "60 seconds") {
		t.Fatalf("the wait did not double: %+v", a.reply)
	}
	h.clock.Add(61 * time.Second)
	var st wire.KuraState
	third.call(wire.OpKuraUnlock, wire.KuraUnlockArgs{Passphrase: testPassphrase}, nil).decode(t, &st)
	third.call(wire.OpKuraLock, wire.Empty{}, nil).decode(t, &st)

	// the success reset the counter; the prompt window counts on it too
	wrong(first)
	wrong(first)
	h.setPrompt(scriptAnswer{Passphrase: "wrong passphrase"}, scriptAnswer{Passphrase: testPassphrase})
	link := h.mustDial(wire.SideLink)
	if code := h.httpUse(link, "API_KEY", wire.RoleAgent, "s1").code(); code != wire.CodeDenied {
		t.Fatalf("the prompt took a passphrase during the wait: %q", code)
	}
	p := h.prompts()[0]
	if len(p.Replies) != 2 || !strings.Contains(string(p.Replies[1]), "30 seconds") {
		t.Fatalf("the prompt window was told %s", p.Replies)
	}
}

func TestKuraWillNotUnlockWhileTraced(t *testing.T) {
	h := newHarness(t)
	h.tracer.Store(4321)
	admin := h.mustDial(wire.SideKuraAdmin)
	for range 2 {
		a := admin.call(wire.OpKuraUnlock, wire.KuraUnlockArgs{Passphrase: testPassphrase}, nil)
		if a.code() != wire.CodeDenied || !strings.Contains(a.reply.Error.Message, "tracing") {
			t.Fatalf("a traced keeper answered %+v", a.reply)
		}
	}
	link := h.mustDial(wire.SideLink)
	if code := h.httpUse(link, "API_KEY", wire.RoleAgent, "s1").code(); code != wire.CodeDenied || h.prompts() != nil {
		t.Fatalf("a traced keeper answered a use with %q or opened the prompt", code)
	}
	if n := strings.Count(h.log.String(), "Process 4321 is tracing"); n != 1 {
		t.Fatalf("the tracer was logged %d times", n)
	}
	h.tracer.Store(0)
	var st wire.KuraState
	admin.call(wire.OpKuraUnlock, wire.KuraUnlockArgs{Passphrase: testPassphrase}, nil).decode(t, &st)
	if st.Locked {
		t.Fatal("Kura stayed locked once the tracer left")
	}
}

func TestRevealGivesTheCurrentCodeAndTheSeedSeparately(t *testing.T) {
	h := newHarness(t)
	admin := h.unlock()
	codeID, plainID := h.item(admin, codeLabel).ID, h.item(admin, loginLabel).ID
	for _, field := range []string{wire.FieldCode, wire.FieldSeed} {
		if code := admin.call(wire.OpKuraItemReveal, wire.KuraItemRevealArgs{ID: codeID, Field: field}, nil).code(); code != wire.CodeDenied {
			t.Fatalf("revealing the %s without the passphrase answered %q", field, code)
		}
	}
	private, err := h.dial(wire.SideKuraAdmin, false)
	if err != nil {
		t.Fatal(err)
	}
	var st wire.KuraState
	private.call(wire.OpKuraAuth, wire.PassphraseArgs{Passphrase: testPassphrase}, nil).decode(t, &st)
	reveal := func(id, field string) wire.KuraItemRevealResult {
		t.Helper()
		var res wire.KuraItemRevealResult
		private.call(wire.OpKuraItemReveal, wire.KuraItemRevealArgs{ID: id, Field: field, Passphrase: testPassphrase}, nil).decode(t, &res)
		return res
	}

	h.clock.Add(15 * time.Second)
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(codeSeed)
	if err != nil {
		t.Fatal(err)
	}
	want, err := fill.Code(fill.Seed{Key: key, Algorithm: "SHA256", Digits: 8, Period: 60}, h.clock.Now())
	if err != nil {
		t.Fatal(err)
	}
	if got := reveal(codeID, wire.FieldCode); got.Value != want || len(got.Value) != 8 || got.ValidFor != 45 {
		t.Fatalf("the SHA-256 code is %q valid for %d, want %q valid for 45", got.Value, got.ValidFor, want)
	}
	if got := reveal(codeID, wire.FieldSeed); got.Value != codeSeed || got.ValidFor != 0 {
		t.Fatal("the seed field did not reveal the seed as base32")
	}
	want, err = fill.Code(fill.Seed{Key: otpKey(t), Algorithm: "SHA1", Digits: 6, Period: 30}, h.clock.Now())
	if err != nil {
		t.Fatal(err)
	}
	if got := reveal(plainID, wire.FieldCode); got.Value != want || got.ValidFor != 15 {
		t.Fatalf("the SHA-1 code is %q valid for %d, want %q valid for 15", got.Value, got.ValidFor, want)
	}
}

func TestPassphraseChangeKeepsTheRecoveryCode(t *testing.T) {
	h := newHarness(t)
	admin := h.unlock()
	const next = "a brand new passphrase"
	var empty wire.Empty
	admin.call(wire.OpKuraPassphrase, wire.KuraPassphraseArgs{Current: testPassphrase, Next: next}, nil).decode(t, &empty)
	var st wire.KuraState
	admin.call(wire.OpKuraLock, wire.Empty{}, nil).decode(t, &st)

	private, err := h.dial(wire.SideKuraAdmin, false)
	if err != nil {
		t.Fatal(err)
	}
	if code := private.call(wire.OpKuraUnlock, wire.KuraUnlockArgs{Passphrase: testPassphrase}, nil).code(); code != wire.CodeDenied {
		t.Fatalf("the old passphrase answered %q", code)
	}
	private.call(wire.OpKuraUnlock, wire.KuraUnlockArgs{Recovery: fixture.recovery}, nil).decode(t, &st)
	var fresh wire.RecoveryResult
	private.call(wire.OpKuraRecovery, wire.PassphraseArgs{Passphrase: next}, nil).decode(t, &fresh)
	if fresh.Recovery == "" || fresh.Recovery == fixture.recovery {
		t.Fatal("kura.recovery did not return a new code")
	}
	private.call(wire.OpKuraLock, wire.Empty{}, nil).decode(t, &st)
	if code := private.call(wire.OpKuraUnlock, wire.KuraUnlockArgs{Recovery: fixture.recovery}, nil).code(); code != wire.CodeDenied {
		t.Fatalf("the replaced recovery code answered %q", code)
	}
	private.call(wire.OpKuraUnlock, wire.KuraUnlockArgs{Recovery: fresh.Recovery}, nil).decode(t, &st)
	if st.Locked {
		t.Fatal("the new recovery code did not unlock Kura")
	}
}

func TestStateMessagesFollowEveryChangeAndNameNoItem(t *testing.T) {
	h := newHarness(t)
	h.waitFor("the first state", func() bool { _, ok := h.control.lastState(); return ok })
	if st, _ := h.control.lastState(); !st.Locked || !st.Exists || !st.Running {
		t.Fatalf("first state is %+v", st)
	}
	admin := h.unlock()
	h.waitFor("the unlocked state", func() bool { st, _ := h.control.lastState(); return !st.Locked && st.Items == 10 })
	admin.call(wire.OpKuraLock, wire.Empty{}, nil)
	h.waitFor("the locked state", func() bool { st, _ := h.control.lastState(); return st.Locked && st.Items == 0 })
	h.control.mu.Lock()
	defer h.control.mu.Unlock()
	for _, raw := range h.control.rawStates {
		for _, name := range []string{"API_KEY", "DB_PASSWORD", loginLabel, "web"} {
			if strings.Contains(raw, name) {
				t.Fatalf("a state message named %s: %s", name, raw)
			}
		}
	}
}

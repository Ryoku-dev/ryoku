package keeper

import (
	"strings"
	"testing"
	"time"

	"ryoku/oni/wire"
)

func headStatus(t *testing.T, a answer) int {
	t.Helper()
	for _, ev := range a.events {
		if ev.Event == wire.EventHead {
			var head wire.HeadEvent
			if err := wire.DecodeArgs(ev.Data, &head); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(strings.Join(head.Header["X-Echo"], ""), "SECRET") {
				t.Fatal("a response header carried the value")
			}
			return head.Status
		}
	}
	t.Fatal("no head event")
	return 0
}

func TestAllowBindingSendsTheValueAndScrubsTheAnswer(t *testing.T) {
	h := newHarness(t)
	h.unlock()
	link := h.mustDial(wire.SideLink)
	a := h.httpUse(link, "API_KEY", wire.RoleAgent, "s1")
	var res wire.UseHTTPResult
	a.decode(t, &res)
	if res.Status != 200 || headStatus(t, a) != 200 {
		t.Fatalf("status %d", res.Status)
	}
	if got := h.auth.Load(); got != "Bearer "+apiKey {
		t.Fatal("the bound host did not receive the value as a bearer token")
	}
	if string(a.stdout) != "auth=Bearer [API_KEY] body=" {
		t.Fatalf("the answer was not scrubbed: %q", a.stdout)
	}
	if h.control.approvalCount() != 0 {
		t.Fatal("an allow binding asked for approval")
	}
	if h.prompts() != nil {
		t.Fatal("an allow binding opened the prompt")
	}
}

func TestAskBindingFollowsEachVerdict(t *testing.T) {
	h := newHarness(t)
	admin := h.unlock()
	link := h.mustDial(wire.SideLink)
	opts := wire.KuraOptions{LockOnScreen: false, LockOnSuspend: true}
	admin.call(wire.OpKuraOptionsSet, wire.KuraOptionsSetArgs{Options: opts}, nil).decode(t, &opts)

	h.control.setVerdict(wire.VerdictDeny)
	if code := h.httpUse(link, "ASK_KEY", wire.RoleAgent, "s1").code(); code != wire.CodeDenied || h.hits.Load() != 0 {
		t.Fatalf("deny answered %q and reached the host %d times", code, h.hits.Load())
	}
	approval := h.control.lastApproval()
	if approval.Kind != "use" || !strings.Contains(approval.Title, "ASK_KEY") || !strings.Contains(approval.Subject, "example.com") {
		t.Fatalf("the approval does not name the use: %+v", approval)
	}

	h.control.setVerdict(wire.VerdictOnce)
	for range 2 {
		if code := h.httpUse(link, "ASK_KEY", wire.RoleAgent, "s1").code(); code != "" {
			t.Fatalf("once answered %q", code)
		}
	}
	if n := h.control.approvalCount(); n != 3 {
		t.Fatalf("once was remembered: %d approvals", n)
	}

	h.control.setVerdict(wire.VerdictSession)
	h.httpUse(link, "ASK_KEY", wire.RoleAgent, "s1")
	h.control.setVerdict(wire.VerdictDeny)
	if code := h.httpUse(link, "ASK_KEY", wire.RoleAgent, "s1").code(); code != "" {
		t.Fatalf("the session grant did not cover its session: %q", code)
	}
	if code := h.httpUse(link, "ASK_KEY", wire.RoleAgent, "s2").code(); code != wire.CodeDenied {
		t.Fatalf("the session grant covered another session: %q", code)
	}
	var grants wire.KuraGrantsResult
	admin.call(wire.OpKuraGrants, wire.Empty{}, nil).decode(t, &grants)
	if len(grants.Grants) != 1 || grants.Grants[0].Scope != "session" {
		t.Fatalf("grants are %+v", grants.Grants)
	}
	// the screen locking ends the session's grants even when Kura stays open
	link.call(wire.OpLinkSession, wire.LinkSessionArgs{State: wire.SessionLocked}, nil)
	if code := h.httpUse(link, "ASK_KEY", wire.RoleAgent, "s1").code(); code != wire.CodeDenied {
		t.Fatalf("the session grant outlived the locked screen: %q", code)
	}

	h.control.setVerdict(wire.VerdictAlways)
	h.httpUse(link, "ASK_KEY", wire.RoleAgent, "s3")
	before := h.control.approvalCount()
	h.control.setVerdict(wire.VerdictDeny)
	if code := h.httpUse(link, "ASK_KEY", wire.RoleAgent, "s4").code(); code != "" || h.control.approvalCount() != before {
		t.Fatalf("always did not make the binding allow: %q", code)
	}
	if mode := h.item(admin, "ASK_KEY").Bindings[0].Mode; mode != "allow" {
		t.Fatalf("the binding's mode is %q", mode)
	}
}

func TestNoBindingAsksForThePassphrase(t *testing.T) {
	h := newHarness(t)
	admin := h.unlock()
	link := h.mustDial(wire.SideLink)

	h.setPrompt(scriptAnswer{Passphrase: testPassphrase, Choice: choiceOnce})
	if code := h.httpUse(link, "LOOSE_KEY", wire.RoleAgent, "s1").code(); code != "" {
		t.Fatalf("allow once answered %q", code)
	}
	if h.auth.Load() != "Bearer "+looseKey {
		t.Fatal("allow once did not send the value")
	}
	prompts := h.prompts()
	if len(prompts) != 1 || prompts[0].Asks[0].Kind != promptApprove || prompts[0].Asks[0].Item != "LOOSE_KEY" ||
		!strings.Contains(prompts[0].Asks[0].Target, "example.com/v1/echo") {
		t.Fatalf("the prompt did not name the use: %+v", prompts)
	}
	for _, e := range prompts[0].Env {
		name, _, _ := strings.Cut(e, "=")
		if !strings.Contains(" PATH ONI_PROMPT_FD XDG_RUNTIME_DIR WAYLAND_DISPLAY HOME LANG ", " "+name+" ") {
			t.Fatalf("the prompt window got %s in its environment", name)
		}
	}
	if len(h.item(admin, "LOOSE_KEY").Bindings) != 0 {
		t.Fatal("allow once added a binding")
	}

	h.setPrompt(scriptAnswer{Choice: choiceDeny})
	hits := h.hits.Load()
	if code := h.httpUse(link, "LOOSE_KEY", wire.RoleAgent, "s1").code(); code != wire.CodeDenied || h.hits.Load() != hits {
		t.Fatalf("deny answered %q", code)
	}

	h.setPrompt(scriptAnswer{Passphrase: testPassphrase, Choice: choiceBind})
	if code := h.httpUse(link, "LOOSE_KEY", wire.RoleAgent, "s1").code(); code != "" {
		t.Fatalf("allow and bind answered %q", code)
	}
	bindings := h.item(admin, "LOOSE_KEY").Bindings
	if len(bindings) != 1 || bindings[0].Host != "example.com" || bindings[0].Mode != "ask" ||
		bindings[0].PathPrefix != "/" || len(bindings[0].Methods) != 1 || bindings[0].Methods[0] != "GET" {
		t.Fatalf("the new binding is %+v", bindings)
	}
	// the next use needs one click, not the passphrase
	h.control.setVerdict(wire.VerdictOnce)
	n := len(h.prompts())
	if code := h.httpUse(link, "LOOSE_KEY", wire.RoleAgent, "s1").code(); code != "" || len(h.prompts()) != n || h.control.approvalCount() != 1 {
		t.Fatalf("the bound use did not go through one click: %q", code)
	}
	events := h.events(admin)
	if events[0].Kind != "http" || events[0].Verdict != wire.VerdictOnce || !strings.HasPrefix(events[0].Outcome, "status") {
		t.Fatalf("the last event is %+v", events[0])
	}
}

func TestThreeWrongPassphrasesInThePromptDenyAndBlock(t *testing.T) {
	h := newHarness(t)
	h.unlock()
	link := h.mustDial(wire.SideLink)
	wrong := scriptAnswer{Passphrase: "wrong passphrase", Choice: choiceOnce}
	h.setPrompt(wrong, wrong, wrong)
	if code := h.httpUse(link, "LOOSE_KEY", wire.RoleAgent, "s1").code(); code != wire.CodeDenied || h.hits.Load() != 0 {
		t.Fatalf("three wrong passphrases answered %q", code)
	}
	p := h.prompts()[0]
	if len(p.Asks) != 1 || p.Broken || len(p.Replies) != 3 || !strings.Contains(string(p.Replies[2]), `"left":0`) || !strings.Contains(string(p.Replies[0]), `"left":2`) {
		t.Fatalf("the window saw %+v", p)
	}
	h.setPrompt(scriptAnswer{Passphrase: testPassphrase, Choice: choiceOnce})
	if code := h.httpUse(link, "LOOSE_KEY", wire.RoleAgent, "s1").code(); code != wire.CodeDenied || len(h.prompts()) != 1 {
		t.Fatalf("a prompt opened during the block: %q", code)
	}
}

func TestCancelledPromptBlocksNewPromptsForThirtySeconds(t *testing.T) {
	h := newHarness(t)
	h.unlock()
	link := h.mustDial(wire.SideLink)
	h.setPrompt(scriptAnswer{Cancel: true})
	if code := h.httpUse(link, "LOOSE_KEY", wire.RoleAgent, "s1").code(); code != wire.CodeDenied {
		t.Fatalf("a cancelled prompt answered %q", code)
	}
	h.setPrompt(scriptAnswer{Passphrase: testPassphrase, Choice: choiceOnce})
	if code := h.httpUse(link, "LOOSE_KEY", wire.RoleAgent, "s1").code(); code != wire.CodeDenied || len(h.prompts()) != 1 {
		t.Fatalf("a prompt opened during the block: %q", code)
	}
	h.clock.Add(31 * time.Second)
	if code := h.httpUse(link, "LOOSE_KEY", wire.RoleAgent, "s1").code(); code != "" || len(h.prompts()) != 2 {
		t.Fatalf("the prompt stayed blocked: %q", code)
	}
}

// The window gets the question once and then one reply per answer, as the
// real window reads it: wrong, wrong, right must unlock in one window.
func TestLockedKuraUnlocksThroughThePromptOnTheThirdTry(t *testing.T) {
	h := newHarness(t)
	link := h.mustDial(wire.SideLink)
	wrong := scriptAnswer{Passphrase: "wrong passphrase"}
	h.setPrompt(wrong, wrong, scriptAnswer{Passphrase: testPassphrase})
	if code := h.httpUse(link, "API_KEY", wire.RoleAgent, "s1").code(); code != "" {
		t.Fatalf("the use after unlocking answered %q", code)
	}
	p := h.prompts()
	if len(p) != 1 || p[0].Broken || len(p[0].Asks) != 1 || p[0].Asks[0].Kind != promptUnlock || p[0].Asks[0].Attempt != 1 ||
		p[0].Asks[0].Title != "Unlock Kura so claude can use API_KEY" {
		t.Fatalf("the unlock prompt was %+v", p)
	}
	replies := []string{`"left":2`, `"left":1`, `"ok":true`}
	if len(p[0].Replies) != 3 {
		t.Fatalf("the window got %d replies", len(p[0].Replies))
	}
	for i, want := range replies {
		if !strings.Contains(string(p[0].Replies[i]), want) {
			t.Fatalf("reply %d was %s, want %s", i+1, p[0].Replies[i], want)
		}
	}
	var st wire.KuraState
	link.call(wire.OpLinkState, wire.Empty{}, nil).decode(t, &st)
	if st.Locked {
		t.Fatal("Kura is still locked")
	}
}

func TestLockedKuraUnlocksSilentlyWithAKeyringSlot(t *testing.T) {
	h := newHarness(t)
	admin := h.unlock()
	var st wire.KuraState
	admin.call(wire.OpKuraAutoUnlock, wire.KuraAutoUnlockArgs{On: true, Passphrase: testPassphrase}, nil).decode(t, &st)
	if !st.AutoUnlock {
		t.Fatal("auto unlock did not turn on")
	}
	admin.call(wire.OpKuraLock, wire.Empty{}, nil).decode(t, &st)
	if !st.Locked || !st.AutoUnlock {
		t.Fatalf("state after lock is %+v", st)
	}
	link := h.mustDial(wire.SideLink)
	if code := h.httpUse(link, "API_KEY", wire.RoleAgent, "s1").code(); code != "" {
		t.Fatalf("the use answered %q", code)
	}
	if h.prompts() != nil {
		t.Fatal("a keyring slot still opened the prompt")
	}
}

func TestGateUsesNeedABoundKeyOrVariableAndRecordNoEvent(t *testing.T) {
	h := newHarness(t, func(c *config) { c.flushEvery = 50 * time.Millisecond })
	admin := h.unlock()
	link := h.mustDial(wire.SideLink)
	before := len(h.events(admin))
	for _, item := range []string{"API_KEY", "ASK_KEY", "VAR_HOSTED"} {
		if code := h.httpUse(link, item, wire.RoleGate, ""); code.code() != "" {
			t.Fatalf("the Gate's use of %s answered %q", item, code.code())
		}
	}
	if h.control.approvalCount() != 0 {
		t.Fatal("a Gate use asked for approval")
	}
	refusals := map[string]string{
		"LOOSE_KEY":   "LOOSE_KEY is not bound to example.com, so the Gate may not send it there. Ryoni offers to bind it in Models and routing.",
		"UNBOUND_VAR": "UNBOUND_VAR is not bound to example.com, so the Gate may not send it there. Ryoni offers to bind it in Models and routing.",
		loginLabel:    "Kura holds no key or variable called " + loginLabel + " for the Gate to send.",
	}
	for item, want := range refusals {
		a := h.httpUse(link, item, wire.RoleGate, "")
		if a.code() != wire.CodeDenied || a.reply.Error.Message != want {
			t.Fatalf("the Gate's use of %s answered %q: %+v", item, a.code(), a.reply.Error)
		}
	}
	if h.prompts() != nil || h.hits.Load() != 3 {
		t.Fatalf("a refused Gate use went on: %d hits", h.hits.Load())
	}
	if after := len(h.events(admin)); after != before {
		t.Fatalf("Gate uses wrote %d events", after-before)
	}
	h.waitFor("the Gate's counters to be written", func() bool {
		return h.item(admin, "API_KEY").Uses == 1 && h.item(admin, "ASK_KEY").Uses == 1 && h.item(admin, "VAR_HOSTED").Uses == 1
	})
}

func TestEndingASessionEndsOnlyItsGrants(t *testing.T) {
	h := newHarness(t)
	h.unlock()
	link := h.mustDial(wire.SideLink)
	h.control.setVerdict(wire.VerdictSession)
	for _, session := range []string{"s1", "s2"} {
		if code := h.httpUse(link, "ASK_KEY", wire.RoleAgent, session).code(); code != "" {
			t.Fatalf("the session verdict for %s answered %q", session, code)
		}
	}
	h.control.setVerdict(wire.VerdictDeny)
	if code := h.httpUse(link, "ASK_KEY", wire.RoleAgent, "s1").code(); code != "" || h.control.approvalCount() != 2 {
		t.Fatalf("the session grant did not allow a second use: %q", code)
	}
	link.call(wire.OpLinkSessionEnd, wire.LinkSessionEndArgs{Session: "s1"}, nil).decode(t, &wire.Empty{})
	if code := h.httpUse(link, "ASK_KEY", wire.RoleAgent, "s1").code(); code != wire.CodeDenied || h.control.approvalCount() != 3 {
		t.Fatalf("the ended session's grant still held: %q", code)
	}
	if code := h.httpUse(link, "ASK_KEY", wire.RoleAgent, "s2").code(); code != "" || h.control.approvalCount() != 3 {
		t.Fatalf("ending one session ended another's grant: %q", code)
	}
	if locked := h.locked(link); locked {
		t.Fatal("ending a session locked Kura")
	}
}

// One value inside another must come out as the longer one's name: a chain
// of scrubbers, one per value, replaced the shorter first and left the rest
// of the longer value in the text.
func TestScrubReplacesAValueHoldingAnotherWhole(t *testing.T) {
	h := newHarness(t)
	admin := h.unlock()
	const short, long = "token-123456", "postgres://ana:token-123456@db.internal/app"
	for name, value := range map[string]string{"AAA_SHORT": short, "ZZZ_LONG": long} {
		put := wire.ItemInput{Kind: "variable", Name: name, Value: new(value)}
		admin.call(wire.OpKuraItemPut, wire.KuraItemPutArgs{Item: put}, nil).decode(t, &wire.Item{})
	}
	link := h.mustDial(wire.SideLink)
	var out wire.Text
	link.call(wire.OpLinkScrub, wire.Text{Text: "url=" + long + " key=" + short}, nil).decode(t, &out)
	if out.Text != "url=[ZZZ_LONG] key=[AAA_SHORT]" {
		t.Fatalf("scrubbed to %q", out.Text)
	}
}

func TestForThisSessionIsOfferedOnlyInsideASession(t *testing.T) {
	h := newHarness(t)
	h.unlock()
	link := h.mustDial(wire.SideLink)
	options := func() string { return strings.Join(h.control.lastApproval().Options, " ") }

	h.control.setVerdict(wire.VerdictOnce)
	h.httpUse(link, "ASK_KEY", wire.RoleAgent, "s1")
	if got := options(); got != "once session always deny" {
		t.Fatalf("inside a session the approval offered %q", got)
	}
	h.httpUse(link, "ASK_KEY", wire.RoleAgent, "")
	if got := options(); got != "once always deny" {
		t.Fatalf("outside a session the approval offered %q", got)
	}
	// an answer the approval did not offer is a deny
	h.control.setVerdict(wire.VerdictSession)
	if code := h.httpUse(link, "ASK_KEY", wire.RoleAgent, "").code(); code != wire.CodeDenied {
		t.Fatalf("session without a session answered %q", code)
	}

	// a grant made inside s1 covers neither a caller outside it nor s2
	if code := h.httpUse(link, "ASK_KEY", wire.RoleAgent, "s1").code(); code != "" {
		t.Fatalf("the session answer inside s1 answered %q", code)
	}
	h.control.setVerdict(wire.VerdictDeny)
	asked := h.control.approvalCount()
	for _, session := range []string{"", "s2"} {
		if code := h.httpUse(link, "ASK_KEY", wire.RoleAgent, session).code(); code != wire.CodeDenied {
			t.Fatalf("the grant of s1 covered session %q: %q", session, code)
		}
	}
	if h.control.approvalCount() != asked+2 {
		t.Fatal("a caller outside s1 was not asked")
	}

	// the passphrase window never offers a session answer
	h.setPrompt(scriptAnswer{Choice: choiceDeny})
	h.httpUse(link, "LOOSE_KEY", wire.RoleAgent, "s1")
	if got := strings.Join(h.prompts()[0].Asks[0].Choices, " "); got != "once bind deny" {
		t.Fatalf("the passphrase window offered %q", got)
	}
}

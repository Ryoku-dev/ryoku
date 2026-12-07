package keeper

import (
	"strings"
	"testing"

	"ryoku/oni/internal/kura/fill"
	"ryoku/oni/wire"
)

func (h *harness) fillUse(link *client, field string) answer {
	h.t.Helper()
	return link.call(wire.OpLinkUseFill, wire.LinkUseFillArgs{Login: loginLabel, Field: field, Requester: requester("s1")}, nil)
}

func TestFillTypesEachFieldIntoTheBoundWindow(t *testing.T) {
	h := newHarness(t)
	h.unlock()
	link := h.mustDial(wire.SideLink)
	h.control.setFocus(wire.WindowFocusResult{AppID: browserApp, Title: "Sign in", Pid: 77, PasswordField: new(true)})
	h.control.setVerdict(wire.VerdictOnce)
	code, err := fill.Code(fill.Seed{Key: otpKey(t), Algorithm: "SHA1", Digits: 6, Period: 30}, h.clock.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{wire.FieldUsername, wire.FieldPassword, wire.FieldCode, wire.FieldBoth} {
		if c := h.fillUse(link, field).code(); c != "" {
			t.Fatalf("filling the %s answered %q", field, c)
		}
	}
	want := loginUser + "\n" + loginPass + "\n" + code + "\n" + loginUser + "\n" + loginPass + "\n"
	if readFile(h.keyIn) != want {
		t.Fatal("the keyboard helper was not given the login's fields in order")
	}
	if got := readFile(h.keyArgs); got != "type -\ntype -\ntype -\ntype -\nkey Tab\ntype -\n" {
		t.Fatalf("the keyboard helper ran with %q", got)
	}
	approval := h.control.lastApproval()
	if !strings.Contains(approval.Title, loginLabel) || !strings.Contains(approval.Title, `"Sign in" (org.example.browser)`) || approval.Risk != "normal" {
		t.Fatalf("the approval is %+v", approval)
	}
	for _, option := range approval.Options {
		if option == wire.VerdictAlways {
			t.Fatal("a fill offered always, which a window binding never takes")
		}
	}

	// a field Oni cannot tell takes a password makes the approval warn
	h.control.setFocus(wire.WindowFocusResult{AppID: browserApp, Title: "Search", Pid: 77})
	h.fillUse(link, wire.FieldPassword)
	approval = h.control.lastApproval()
	if approval.Risk != "high" || !strings.Contains(strings.Join(approval.Detail, " "), "cannot tell") {
		t.Fatalf("the approval did not warn: %+v", approval)
	}
}

func TestFillIntoAWindowTheLoginIsNotBoundTo(t *testing.T) {
	h := newHarness(t)
	admin := h.unlock()
	link := h.mustDial(wire.SideLink)
	h.control.setFocus(wire.WindowFocusResult{AppID: "org.other.app", Title: "Sign in", Pid: 88, PasswordField: new(true)})
	h.control.setVerdict(wire.VerdictOnce)
	h.setPrompt(scriptAnswer{Choice: choiceDeny})
	if c := h.fillUse(link, wire.FieldPassword).code(); c != wire.CodeDenied {
		t.Fatalf("a fill into an unbound window answered %q", c)
	}
	if readFile(h.keyArgs) != "" {
		t.Fatal("a denied fill typed")
	}
	if ask := h.prompts()[0].Asks[0]; ask.Item != loginLabel || ask.Target != "org.other.app" {
		t.Fatalf("the prompt named %q for %q", ask.Item, ask.Target)
	}
	if h.control.approvalCount() != 0 {
		t.Fatal("an unbound window went through one click")
	}

	h.setPrompt(scriptAnswer{Passphrase: testPassphrase, Choice: choiceBind})
	if c := h.fillUse(link, wire.FieldUsername).code(); c != "" {
		t.Fatalf("allow and bind answered %q", c)
	}
	if readFile(h.keyIn) != loginUser+"\n" {
		t.Fatal("the user name was not typed")
	}
	var found bool
	for _, b := range h.item(admin, loginLabel).Bindings {
		found = found || (b.Kind == "window" && b.AppID == "org.other.app" && b.Title == "Sign in" && b.Mode == "ask")
	}
	if !found {
		t.Fatal("allow and bind did not bind the window by its app id and title")
	}
}

func TestFillStopsWhenTheWindowChangesBetweenSteps(t *testing.T) {
	h := newHarness(t)
	h.unlock()
	link := h.mustDial(wire.SideLink)
	h.control.setVerdict(wire.VerdictOnce)
	approved := wire.WindowFocusResult{ID: "w1", AppID: browserApp, Title: "Sign in", Pid: 77, PasswordField: new(true)}

	// the focus moves to another window of the same app after the user
	// name: Tab and the password must not follow it
	other := approved
	other.ID = "w2"
	h.control.setFocusSequence(func(n int) wire.WindowFocusResult {
		if n <= 2 {
			return approved
		}
		return other
	})
	a := h.fillUse(link, wire.FieldBoth)
	if a.code() != wire.CodeDenied || !strings.Contains(a.reply.Error.Message, "after the user name had been typed") {
		t.Fatalf("a window change after the first step answered %+v", a.reply)
	}
	if readFile(h.keyIn) != loginUser+"\n" || readFile(h.keyArgs) != "type -\n" {
		t.Fatal("the fill went on typing into the other window")
	}

	// a change before the first step types nothing
	h.control.setFocusSequence(func(n int) wire.WindowFocusResult {
		if n == 1 {
			return approved
		}
		return other
	})
	a = h.fillUse(link, wire.FieldPassword)
	if a.code() != wire.CodeDenied || !strings.Contains(a.reply.Error.Message, "nothing was typed") {
		t.Fatalf("a window change before typing answered %+v", a.reply)
	}
	if readFile(h.keyArgs) != "type -\n" {
		t.Fatal("a fill typed after the window changed")
	}
}

func TestFillAllowedOnceHoldsToTheApprovedTitle(t *testing.T) {
	h := newHarness(t)
	h.unlock()
	link := h.mustDial(wire.SideLink)
	approved := wire.WindowFocusResult{AppID: "org.other.app", Title: "Sign in", Pid: 88, PasswordField: new(true)}
	renamed := approved
	renamed.Title = "Sign in to the wrong place"
	h.control.setFocusSequence(func(n int) wire.WindowFocusResult {
		if n == 1 {
			return approved
		}
		return renamed
	})
	h.setPrompt(scriptAnswer{Passphrase: testPassphrase, Choice: choiceOnce})
	if c := h.fillUse(link, wire.FieldPassword).code(); c != wire.CodeDenied {
		t.Fatalf("a retitled window answered %q", c)
	}
	if readFile(h.keyArgs) != "" {
		t.Fatal("the login was typed into a window under another title")
	}
}

func TestFillOffersForThisSessionOnlyInsideASession(t *testing.T) {
	h := newHarness(t)
	h.unlock()
	link := h.mustDial(wire.SideLink)
	h.control.setFocus(wire.WindowFocusResult{AppID: browserApp, Title: "Sign in", Pid: 77, PasswordField: new(true)})
	h.control.setVerdict(wire.VerdictOnce)
	for session, want := range map[string]string{"s1": "once session deny", "": "once deny"} {
		link.call(wire.OpLinkUseFill, wire.LinkUseFillArgs{Login: loginLabel, Field: wire.FieldUsername, Requester: requester(session)}, nil)
		if got := strings.Join(h.control.lastApproval().Options, " "); got != want {
			t.Fatalf("a fill in session %q offered %q, want %q", session, got, want)
		}
	}
}

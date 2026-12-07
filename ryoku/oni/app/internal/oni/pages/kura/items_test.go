package kura

import (
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/semantic"

	"ryoku/oni/app/internal/oni/demo"
	"ryoku/oni/wire"
)

// item finds what the page holds under a name.
func (s *stage) item(kind, name string) wire.Item {
	s.t.Helper()
	item, ok := s.page.d.named(kind, name)
	if !ok {
		s.t.Fatalf("the page holds no %s called %s", kind, name)
	}
	return item
}

// selection names the item the work pane shows.
func (s *stage) selection() string {
	item, _ := s.page.d.byID(s.page.chosen())
	return item.Name
}

// prove types the demo's passphrase into the dialog that asked for it.
func (s *stage) prove() {
	s.t.Helper()
	s.typeText(demo.Passphrase)
	s.press(key.NameReturn)
	s.await("the keeper answers", func() bool { return !s.page.ask.busy })
}

func TestTheTabsTheArrowsAndTheSearchWalkTheList(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.unlock()
	if got := s.selection(); got != "DATABASE_URL" {
		t.Fatalf("the first variable is not selected: %q", got)
	}
	s.want("hyperion")
	s.button("Keys")
	s.want("ANTHROPIC_API_KEY")
	s.wantNot("DATABASE_URL")
	s.button("GROQ_API_KEY")
	if got := s.selection(); got != "GROQ_API_KEY" {
		t.Fatalf("a press on a line selected %q", got)
	}
	s.press(key.NameDownArrow)
	if got := s.selection(); got != "LAB_LLM_KEY" {
		t.Fatalf("Down selected %q", got)
	}
	s.press(key.NameUpArrow)
	s.press(key.NameUpArrow)
	if got := s.selection(); got != "GITHUB_TOKEN" {
		t.Fatalf("Up twice selected %q", got)
	}
	s.press(key.NameEnd)
	if got := s.selection(); got != "OPENROUTER_API_KEY" {
		t.Fatalf("End selected %q", got)
	}
	s.press(key.NameHome)
	if got := s.selection(); got != "ANTHROPIC_API_KEY" {
		t.Fatalf("Home selected %q", got)
	}
	// typing with the list in focus goes to the search
	s.typeText("git")
	if got := s.page.query.Text(); got != "git" {
		t.Fatalf("typing over the list put %q in the search", got)
	}
	s.wantNot("GROQ_API_KEY")
	if _, ok := s.control("GITHUB_TOKEN", semantic.Button); !ok {
		t.Fatal("the search hid the line it names")
	}
	// a test's typing lands at the field's start, where a hand's lands at the caret
	s.typeText("zzz")
	s.want(`Nothing here is called "zzzgit".`)
}

func TestAKeyIsAddedByKeyboardAndADuplicateIsRefusedInWords(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.unlock()
	s.button("Keys")
	s.button("Add a key")
	s.want("Add a key")
	s.typeText("stripe_api_key")
	s.press(key.NameTab)
	s.typeText("sk_live_demo_value")
	s.press(key.NameReturn)
	s.await("the key is stored", func() bool { _, ok := s.page.d.named(kindKey, "STRIPE_API_KEY"); return ok })
	if got := s.selection(); got != "STRIPE_API_KEY" {
		t.Fatalf("the new key is not the one shown: %q", got)
	}
	if !s.toasted("STRIPE_API_KEY is in Kura.") {
		t.Fatalf("nothing said the key was stored: %v", s.toasts)
	}
	s.want("Bound nowhere yet.")

	s.button("Add a key")
	s.typeText("STRIPE_API_KEY")
	s.into("Value")
	s.typeText("another value")
	s.button("Add the key")
	s.await("the keeper refuses", func() bool { return !s.page.draft.busy && s.page.draft.problem != "" })
	s.want(s.page.draft.problem)
	if s.page.view != viewDraft {
		t.Fatal("a refused draft was thrown away")
	}
	// Escape is the shell's way out of what is open on top
	s.into("Note")
	s.press(key.NameEscape)
	if s.page.view == viewDraft {
		t.Fatal("Escape left the draft open")
	}
}

func TestAnEmptyDraftSaysWhatIsMissing(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.unlock()
	s.button("Logins")
	s.button("Add a login")
	s.button("Add the login")
	s.want("Give it a name first.")
	s.typeText("Forgejo")
	s.button("Add the login")
	s.want("Type the password first.")
	s.into("Username")
	s.typeText("ana")
	s.into("Password")
	s.typeText("correct horse")
	s.press(key.NameReturn)
	s.await("the login is stored", func() bool { _, ok := s.page.d.named(kindLogin, "Forgejo"); return ok })
	if got := s.item(kindLogin, "Forgejo").Username; got != "ana" {
		t.Fatalf("the login's username is %q", got)
	}
}

func TestAValueIsRevealedForTwentySecondsAndThenSealed(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.unlock()
	s.button("Keys")
	s.button("GITHUB_TOKEN")
	if got := s.described("Value"); got != "26 bytes" {
		t.Fatalf("the sealed plate reads %q", got)
	}
	s.button("Reveal")
	s.want("It stays on screen for 20 seconds, then Kura seals it again.")
	s.typeText("not the passphrase")
	s.press(key.NameReturn)
	s.await("the keeper answers", func() bool { return !s.page.ask.busy })
	s.want("The passphrase is not right.")
	if s.page.reveal.value() != "" {
		t.Fatal("a wrong passphrase revealed the value")
	}
	s.prove()
	s.await("the value is shown", func() bool { return s.page.reveal.value() != "" })
	shown := s.page.reveal.value()
	if got := s.described("Value"); got != shown || len(shown) != 26 {
		t.Fatalf("the plate reads %q for a value of %d bytes", got, len(shown))
	}
	s.pass(19 * time.Second)
	if got := s.described("Value"); got != shown {
		t.Fatalf("the value was sealed after 19 seconds: %q", got)
	}
	s.pass(2 * time.Second)
	if got := s.described("Value"); got != "26 bytes" {
		t.Fatalf("the value is still on screen after 21 seconds: %q", got)
	}
	if s.page.reveal.value() != "" || s.page.reveal.passphrase() != "" {
		t.Fatal("the page kept the value or the passphrase after sealing")
	}
}

func TestARevealedValueIsForgottenWhenKuraLocksOrTheSelectionMoves(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.unlock()
	s.button("Keys")
	s.button("GITHUB_TOKEN")
	s.button("Reveal")
	s.prove()
	s.await("the value is shown", func() bool { return s.page.reveal.value() != "" })
	s.button("GROQ_API_KEY")
	if s.page.reveal.value() != "" {
		t.Fatal("the value outlived the selection it belonged to")
	}
	s.button("Reveal")
	s.prove()
	s.await("the value is shown", func() bool { return s.page.reveal.value() != "" })
	s.button("Lock Kura now")
	s.await("Kura locks", func() bool { return s.store.Snapshot().Kura.Locked })
	if s.page.reveal.value() != "" {
		t.Fatal("the value outlived the lock")
	}
}

func TestAValueIsReplaced(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.unlock()
	s.button("Keys")
	s.button("GITHUB_TOKEN")
	s.into("Replace the value")
	s.typeText("a-new-token")
	s.press(key.NameReturn)
	s.await("the keeper stores it", func() bool { return s.item(kindKey, "GITHUB_TOKEN").Size == len("a-new-token") })
	if !s.toasted("GITHUB_TOKEN has a new value.") {
		t.Fatalf("nothing said the value changed: %v", s.toasts)
	}
	if got := s.page.item.replace.Text(); got != "" {
		t.Fatalf("the field kept the secret: %q", got)
	}
	s.button("Reveal")
	s.prove()
	s.await("the value is shown", func() bool { return s.page.reveal.value() != "" })
	if got := s.page.reveal.value(); got != "a-new-token" {
		t.Fatalf("the keeper holds %q", got)
	}
}

func TestALoginShowsItsUsernameAndSealsTheRest(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.unlock()
	s.button("Logins")
	s.button("GitHub")
	if got := s.described("Username"); got != "ryoku-dev" {
		t.Fatalf("the username reads %q", got)
	}
	if got := s.described("Password"); got != "password" {
		t.Fatalf("the password plate reads %q", got)
	}
	s.button("Show the code")
	s.prove()
	s.await("the code is shown", func() bool { return s.page.reveal.value() != "" })
	sixDigits := regexp.MustCompile(`^\d{6}$`)
	first := s.page.reveal.value()
	if !sixDigits.MatchString(first) || s.described("One-time code") != first {
		t.Fatalf("the code reads %q on a plate that says %q", first, s.described("One-time code"))
	}
	// the code after it is asked for with the passphrase the page still remembers
	left := s.page.reveal.codeUntil.Sub(s.now)
	if left <= 0 || left > 30*time.Second {
		t.Fatalf("the code is good for %v", left)
	}
	// the plate counts the code's own life, beside the showing's
	s.want("New code in")
	s.want("Seals in")
	if left < 18*time.Second {
		s.pass(left + time.Second)
		s.await("the next code arrives", func() bool { return !s.page.reveal.asking })
		if next := s.page.reveal.value(); !sixDigits.MatchString(next) || next == first {
			t.Fatalf("the code after %q is %q", first, next)
		}
	}
	s.pass(21 * time.Second)
	if s.page.reveal.value() != "" || s.page.reveal.passphrase() != "" {
		t.Fatal("the page kept the code or the passphrase past its twenty seconds")
	}
	s.button("Show the seed")
	s.prove()
	s.await("the seed is shown", func() bool { return s.page.reveal.value() != "" })
	if s.page.reveal.field != wire.FieldSeed || sixDigits.MatchString(s.page.reveal.value()) {
		t.Fatalf("the seed plate shows %q of %s", s.page.reveal.value(), s.page.reveal.field)
	}
	if s.page.reveal.passphrase() != "" {
		t.Fatal("the page kept the passphrase for a seed, which never needs asking again")
	}
}

func TestBindingsAreAddedChangedAndRemoved(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.unlock()
	s.button("Keys")
	s.button("CEREBRAS_API_KEY")
	bindings := func() []wire.Binding { return s.item(kindKey, "CEREBRAS_API_KEY").Bindings }
	if len(bindings()) != 1 || bindings()[0].Mode != wire.ModeAllow {
		t.Fatalf("the demo's key starts with %+v", bindings())
	}
	s.button("Ask first")
	s.await("the mode is stored", func() bool { return bindings()[0].Mode == wire.ModeAsk })

	s.button("Add a place")
	s.want("Add a place")
	s.typeText("api.example.org")
	s.press(key.NameReturn)
	s.await("the place is stored", func() bool { return len(bindings()) == 2 })
	added := bindings()[1]
	if added.Host != "api.example.org" || added.Attach.Type != "bearer" || added.Mode != wire.ModeAsk {
		t.Fatalf("the new place is %+v", added)
	}
	if s.page.bind.dialog.Open {
		t.Fatal("the dialog stayed open after it saved")
	}

	s.button("Change api.example.org")
	s.want("Change a place")
	s.button("Header")
	s.into("Header name")
	s.typeText("X-Api-Key")
	s.button("Allow")
	s.button("Save")
	s.await("the change is stored", func() bool { return bindings()[1].Attach.Type == "header" })
	if changed := bindings()[1]; changed.Attach.Name != "X-Api-Key" || changed.Mode != wire.ModeAllow || changed.ID != added.ID {
		t.Fatalf("the changed place is %+v", changed)
	}

	s.button("Add a place")
	s.button("A program")
	s.want("A bound program reads its settings from the folder it runs in. Programs that run configured commands (git, npm, cargo, make) hand the value to whoever wrote those settings.")
	s.typeText("/usr/bin/no-such-program")
	s.button("Add this place")
	s.await("the keeper refuses", func() bool { return !s.page.bind.busy && s.page.bind.problem != "" })
	s.want(s.page.bind.problem)
	if !s.page.bind.dialog.Open || len(bindings()) != 2 {
		t.Fatal("a refused place closed the dialog or was stored")
	}
	s.press(key.NameEscape)
	if s.page.bind.dialog.Open {
		t.Fatal("Escape left the dialog open")
	}

	s.button("Unbind api.example.org")
	s.want("Unbind api.example.org?")
	s.button("Unbind")
	s.await("the place is gone", func() bool { return len(bindings()) == 1 })
}

func TestALoginBindsToAWindowThatAlwaysAsks(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.unlock()
	s.button("Logins")
	s.button("Proxmox")
	before := len(s.item(kindLogin, "Proxmox").Bindings)
	s.scrollTo("Where it may be used")
	s.button("Add a place")
	s.want("Typing a login into a window always asks first, and the question names the window.")
	s.typeText("chromium")
	s.press(key.NameReturn)
	s.await("the window is bound", func() bool { return len(s.item(kindLogin, "Proxmox").Bindings) == before+1 })
	bound := s.item(kindLogin, "Proxmox").Bindings[before]
	if bound.Kind != bindWindow || bound.AppID != "chromium" || bound.Mode != wire.ModeAsk {
		t.Fatalf("the window binding is %+v", bound)
	}
}

func TestDetailsAreSavedAndABadNameIsRefusedBesideTheField(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.unlock()
	s.button("DATABASE_URL")
	s.scrollTo("Details")
	s.button("site")
	s.into("Note")
	s.typeText(" Moved.")
	s.button("Save")
	s.await("the details are stored", func() bool { return s.item(kindVariable, "DATABASE_URL").Set == "site" })
	if note := s.item(kindVariable, "DATABASE_URL").Note; !strings.Contains(note, "Moved.") {
		t.Fatalf("the note is %q", note)
	}

	s.into("Name")
	s.typeText("-")
	s.press(key.NameReturn)
	s.await("the keeper refuses", func() bool { return !s.page.item.saving && s.page.item.saveProblem != "" })
	s.want(s.page.item.saveProblem)
	if _, ok := s.page.d.named(kindVariable, "DATABASE_URL"); !ok {
		t.Fatal("a refused name was stored")
	}
}

func TestAnItemIsRemovedAfterAQuestion(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.unlock()
	s.button("Keys")
	s.button("LAB_LLM_KEY")
	s.button("Remove")
	s.want("Remove LAB_LLM_KEY?")
	s.button("Cancel")
	if _, ok := s.page.d.named(kindKey, "LAB_LLM_KEY"); !ok {
		t.Fatal("Cancel removed the key")
	}
	s.button("Remove")
	if nodes := s.nodes("Remove", semantic.Button); len(nodes) < 2 {
		t.Fatalf("the question has no Remove of its own")
	}
	s.button("Remove")
	s.await("the key is gone", func() bool { _, ok := s.page.d.named(kindKey, "LAB_LLM_KEY"); return !ok })
	if got := s.selection(); got != "OPENROUTER_API_KEY" {
		t.Fatalf("the selection moved to %q", got)
	}
	if !s.toasted("LAB_LLM_KEY is removed.") {
		t.Fatalf("nothing said the key was removed: %v", s.toasts)
	}
}

func TestAFailingCallIsSaidBesideItsControl(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.unlock()
	s.button("Keys")
	s.button("GITHUB_TOKEN")
	s.daemon.KuraFail(wire.OpKuraItemPut, true)
	s.into("Replace the value")
	s.typeText("a-new-token")
	s.press(key.NameReturn)
	s.await("the keeper fails", func() bool { return !s.page.item.putting && s.page.item.putProblem != "" })
	s.want("Kura could not finish the request.")
	if s.item(kindKey, "GITHUB_TOKEN").Size != 26 {
		t.Fatal("a failed replace changed the value")
	}
	s.daemon.KuraFail(wire.OpKuraItemPut, false)
	s.into("Replace the value")
	s.typeText("a-new-token")
	s.press(key.NameReturn)
	s.await("the keeper stores it", func() bool { return s.item(kindKey, "GITHUB_TOKEN").Size == len("a-new-token") })
	s.wantNot("Kura could not finish the request.")
}

func TestStandingPermissionsAreRevoked(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.unlock()
	if len(s.page.d.grants) == 0 {
		t.Fatal("the demo has no standing permissions")
	}
	grant := s.page.d.grants[0]
	s.button("Kura itself")
	s.scrollTo("Standing permissions")
	s.want("Given to omp for its session")
	before := len(s.page.d.grants)
	nodes := s.nodes("Revoke", semantic.Button)
	if len(nodes) != before {
		t.Fatalf("%d permissions show %d Revoke controls", before, len(nodes))
	}
	bounds := nodes[0].Desc.Bounds
	s.clickAt(bounds.Min.Add(bounds.Size().Div(2)))
	s.await("the permission is gone", func() bool {
		return len(s.page.d.grants) == before-1 && !slices.ContainsFunc(s.page.d.grants, func(g wire.KuraGrant) bool { return g.ID == grant.ID })
	})
}

func TestARouteOpensATabAnItemOrKuraItself(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.page.Route("keys/GITHUB_TOKEN")
	s.unlock()
	if got := s.selection(); got != "GITHUB_TOKEN" || s.page.view != viewItem {
		t.Fatalf("the route showed %q", got)
	}
	s.page.Route("itself")
	s.frame()
	s.settle()
	if s.page.view != viewItself {
		t.Fatal("the route did not open Kura itself")
	}
	s.want("Locking")
}

// A variable takes a host binding as a key does, from an address pasted
// whole, and the page says what was stored; a refusal stays on screen.
func TestAVariableIsBoundToAPastedAddressAndThePageSaysSo(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.unlock()
	s.button("DATABASE_URL")
	bindings := func() []wire.Binding { return s.item(kindVariable, "DATABASE_URL").Bindings }
	before := len(bindings())
	s.scrollTo("Where it may be used")
	s.button("Add a place")
	s.want("Add a place")
	s.typeText("https://API.free.ai:443/v1")
	s.button("Allow")
	s.button("Add this place")
	s.await("the place is stored", func() bool { return len(bindings()) == before+1 })
	added := bindings()[before]
	if added.Kind != bindHost || added.Host != "api.free.ai" || added.PathPrefix != "" || added.AllowHTTP || added.Mode != wire.ModeAllow || added.Attach.Type != "bearer" {
		t.Fatalf("the place stored from a pasted address is %+v", added)
	}
	if !s.toasted("DATABASE_URL may be used at api.free.ai now.") {
		t.Fatalf("the page did not say what it stored: %q", s.toasts)
	}

	s.button("Add a place")
	s.typeText("not a host!")
	s.button("Add this place")
	s.await("the keeper refuses", func() bool { return !s.page.bind.busy && s.page.bind.problem != "" })
	if !s.shows(s.page.bind.problem) || !s.page.bind.dialog.Open || len(bindings()) != before+1 {
		t.Fatalf("a refused place is not said on screen, closed the dialog or was stored; there is: %s", strings.Join(s.names(), " | "))
	}
}

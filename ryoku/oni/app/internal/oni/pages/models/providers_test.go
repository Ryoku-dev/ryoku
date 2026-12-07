package models

import (
	"image"
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"
	"gioui.org/io/semantic"

	"ryoku/oni/app/internal/oni/demo"
	"ryoku/oni/wire"
)

// provider asks the daemon for one provider as it stands now.
func (s *stage) provider(id string) wire.Provider {
	s.t.Helper()
	var got wire.GateProvidersResult
	done := false
	s.store.GateProviders(func(result wire.GateProvidersResult, err error) {
		if err != nil {
			s.t.Errorf("read the providers: %v", err)
		}
		got, done = result, true
	})
	s.await("the providers are read", func() bool { return done })
	for _, p := range got.Providers {
		if p.ID == id {
			return p
		}
	}
	return wire.Provider{}
}

func (s *stage) description(label string) string {
	s.t.Helper()
	for _, node := range s.nodes() {
		if node.Desc.Label == label && node.Desc.Description != "" {
			return node.Desc.Description
		}
	}
	s.t.Fatalf("nothing on screen is called %q; there is: %s", label, strings.Join(s.names(), " | "))
	return ""
}

func TestProvidersSayTheirStateOnceAndTheLockOnce(t *testing.T) {
	s := newStage(t, stageOptions{})
	for name, state := range map[string]string{
		"Ollama": "No key needed", "llama.cpp": "Not running", "Anthropic": "Key in Kura", "Mistral": "Needs a key",
	} {
		if got := s.must(name, semantic.Button).Desc.Description; got != state {
			t.Errorf("%s says %q, want %q", name, got, state)
		}
	}
	// Kura is locked in the demo: one line says so, and no row repeats it
	if !s.shows("Kura is locked, so providers that need a key wait until it is unlocked.") {
		t.Fatal("a locked Kura is not said on the Providers tab")
	}
	for _, name := range s.names() {
		if strings.Contains(name, "locked") && !strings.HasPrefix(name, "Kura is locked, so") {
			t.Errorf("a row repeats the lock: %q", name)
		}
	}
	unlock(t, s)
	if s.shows("Unlock Kura") {
		t.Error("the lock is still said after Kura was unlocked")
	}
	if got := s.must("Groq", semantic.Button).Desc.Description; !strings.HasPrefix(got, "Rests until ") {
		t.Errorf("a resting provider says %q", got)
	}
}

func TestAProviderShowsItsAllowanceBalanceAndWhatOniSentIt(t *testing.T) {
	s := newStage(t, stageOptions{})
	unlock(t, s)
	s.click("OpenRouter", semantic.Button)
	if got := s.description("1k requests a day"); !strings.Contains(got, "884 left") {
		t.Errorf("the allowance says %q", got)
	}
	if got := s.description("6.42 USD left of 10.00 USD"); !strings.Contains(got, "3.58 USD used") {
		t.Errorf("the balance says %q", got)
	}
	p := s.provider("openrouter")
	if p.Today.Requests == 0 || !strings.Contains(s.description("Requests today"), count(p.Today.Requests)+" requests") {
		t.Errorf("today's requests say %q, the daemon counts %d", s.description("Requests today"), p.Today.Requests)
	}
	// a limit the provider has only published has no meter and says so
	s.click("Google AI Studio", semantic.Button)
	if !s.showsPart("published one") {
		t.Error("a published limit is not told apart from a reported one")
	}
}

func TestAProviderIsTurnedOffAndOnByPointer(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.click("OVHcloud AI Endpoints", semantic.Button)
	s.click("On", semantic.Switch)
	s.await("OVHcloud is off", func() bool { return !s.provider("ovh").Enabled })
	// the row left the ones that are on and now ends in the button that turns it back on
	s.clickIn("OVHcloud AI Endpoints", "Turn on")
	s.await("OVHcloud is on again", func() bool { return s.provider("ovh").Enabled })
	if got := s.must("OVHcloud AI Endpoints", semantic.Button).Desc.Description; got != "No key needed" {
		t.Errorf("turned on, the row says %q", got)
	}
}

func TestAProviderIsTurnedOffByKeyboard(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.click("OVHcloud AI Endpoints", semantic.Button)
	s.tabTo("the provider's switch", &s.page.providers.work.toggle.Clickable)
	s.press(key.NameSpace, 0)
	s.await("OVHcloud is off", func() bool { return !s.provider("ovh").Enabled })
	s.press(key.NameSpace, 0)
	s.await("OVHcloud is on", func() bool { return s.provider("ovh").Enabled })
}

func TestARefusedSwitchSaysWhyBesideIt(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.click("OVHcloud AI Endpoints", semantic.Button)
	s.daemon.FailGate(wire.OpGateProviderPut, "Oni could not write its settings.")
	s.click("On", semantic.Switch)
	s.await("the refusal is said", func() bool { return s.shows("Oni could not write its settings.") })
	if !s.provider("ovh").Enabled {
		t.Fatal("a refused switch changed the provider")
	}
	if !s.must("On", semantic.Switch).Desc.Selected {
		t.Error("the switch shows off though the provider is still on")
	}
	s.daemon.FailGate(wire.OpGateProviderPut, "")
	s.click("On", semantic.Switch)
	s.await("OVHcloud is off", func() bool { return !s.provider("ovh").Enabled })
	if s.shows("Oni could not write its settings.") {
		t.Error("the refusal stays after the switch worked")
	}
}

func TestAKeyIsStoredWithKuraLockedByPointer(t *testing.T) {
	const secret = "msk-live-0123456789abcdef"
	s := newStage(t, stageOptions{})
	s.click("Mistral", semantic.Button)
	s.click("Add key", semantic.Button)
	if !s.shows("Kura is locked. Type its passphrase to unlock it, and then the key can be stored.") {
		t.Fatalf("with Kura locked the dialog does not ask to unlock first; there is: %s", strings.Join(s.names(), " | "))
	}
	if _, ok := s.control("Key", semantic.Editor); ok {
		t.Fatal("the key can be typed before Kura is unlocked")
	}
	s.write("not the passphrase")
	s.click("Unlock", semantic.Button)
	s.await("the wrong passphrase is refused", func() bool { return s.shows("The passphrase is not right.") })
	// the refused passphrase is selected whole, so deleting or typing starts it again
	if start, end := s.page.providers.key.pass.Selection(); start == end {
		t.Error("a wrong passphrase is not selected for retyping")
	}
	s.press(key.NameDeleteBackward, 0)
	s.write(demo.Passphrase)
	s.click("Unlock", semantic.Button)
	s.await("the key field is shown", func() bool { _, ok := s.control("Key", semantic.Editor); return ok })
	s.write(secret)
	s.click("Store key", semantic.Button)
	s.await("Mistral has its key", func() bool { return s.provider("mistral").KeyState == keyStored })
	if s.shows("Store key") {
		t.Error("the dialog stays open after the key was stored")
	}
	if got := s.must("Mistral", semantic.Button).Desc.Description; got != "Key in Kura" {
		t.Errorf("with its key stored, Mistral says %q", got)
	}
	for _, name := range s.names() {
		if strings.Contains(name, secret) {
			t.Fatalf("the key is on screen: %q", name)
		}
	}
	if text := s.page.providers.key.value.Text(); text != "" {
		t.Error("the dialog keeps the key after storing it")
	}
	if len(s.toasts) == 0 || !strings.Contains(s.toasts[len(s.toasts)-1], "Mistral") {
		t.Errorf("no word that the key was stored: %v", s.toasts)
	}
}

func TestAKeyIsStoredByKeyboardAndTurnsItsProviderOn(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.daemon.KuraUnlockElsewhere()
	s.await("Kura is unlocked", func() bool { return !s.store.Snapshot().Gate.KuraLocked })
	// OpenAI is off in the demo and has no key: saving one turns it on
	s.click("OpenAI", semantic.Button)
	s.tabTo("the key button", &s.page.providers.work.keyAct.Clickable)
	s.press(key.NameReturn, 0)
	// Kura is unlocked, but this window has not proved itself to it yet
	s.await("the dialog asks for the passphrase", func() bool { _, ok := s.control("Kura passphrase", semantic.Editor); return ok })
	s.write(demo.Passphrase)
	s.press(key.NameReturn, 0)
	s.await("the key field is shown", func() bool { _, ok := s.control("Key", semantic.Editor); return ok })
	s.write("sk-proj-keyboard")
	s.press(key.NameReturn, 0)
	s.await("OpenAI is on with its key", func() bool {
		p := s.provider("openai")
		return p.Enabled && p.KeyState == keyStored
	})
	if !s.holds(&s.page.providers.work.keyAct.Clickable) {
		t.Error("the keyboard did not return to the button that opened the dialog")
	}
}

func TestEscapeLeavesTheKeyDialogWithNothingStored(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.click("Mistral", semantic.Button)
	s.click("Add key", semantic.Button)
	s.write("half a passphrase")
	s.press(key.NameEscape, 0)
	if _, ok := s.control("Kura passphrase", semantic.Editor); ok {
		t.Fatal("Escape did not close the dialog")
	}
	if s.provider("mistral").KeyState != keyMissing {
		t.Error("a key appeared without being stored")
	}
}

func TestAProviderOfOnesOwnIsAddedEditedAndRemoved(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.click("Add a provider", semantic.Button)
	s.write("Garage box")
	s.click("Add provider", semantic.Button)
	// nothing is sent while the address is missing: the keyboard goes to its field, and a line says why
	if !s.shows("Type the address of its API.") || !s.holds(&s.page.providers.form.address.Editor) {
		t.Fatalf("the missing address is not asked for; there is: %s", strings.Join(s.names(), " | "))
	}
	if s.provider("garage-box").ID != "" {
		t.Fatal("a provider without an address was sent")
	}
	s.click("Address of its API", semantic.Editor)
	s.write("http://192.168.1.20:8000/v1")
	s.click("Responses", semantic.Button)
	s.click("Keyless", semantic.Button)
	// an address on a private network is saved only once the reader allows it, and the form asks plainly
	s.click("Add provider", semantic.Button)
	if !s.shows("That address is on this computer or a private network. Turn on Allow this address to let Oni reach it.") {
		t.Fatalf("a private address is saved without being allowed; there is: %s", strings.Join(s.names(), " | "))
	}
	s.click("Allow this address", semantic.Switch)
	s.click("Add provider", semantic.Button)
	s.await("the provider is listed", func() bool { _, ok := s.control("Garage box", semantic.Button); return ok })
	added := s.provider("garage-box")
	if added.Kind != kindCustom || added.Protocol != "responses" || added.Auth != "none" || !added.Enabled {
		t.Fatalf("the daemon holds %+v", added)
	}
	if !s.shows("http://192.168.1.20:8000/v1") {
		t.Error("the new provider is not the one open in the work pane")
	}

	s.click("Edit provider", semantic.Button)
	s.click("Header", semantic.Button)
	s.click("Header name", semantic.Editor)
	s.write("X-Api-Key")
	s.click("Save provider", semantic.Button)
	s.await("the header is saved", func() bool { return s.provider("garage-box").Auth == "header:X-Api-Key" })

	s.click("Remove provider", semantic.Button)
	if s.provider("garage-box").ID == "" {
		t.Fatal("the provider was removed before the question was answered")
	}
	s.accept("Remove provider")
	s.await("the provider is gone", func() bool { return s.provider("garage-box").ID == "" })
	if _, ok := s.control("Garage box", semantic.Button); ok {
		t.Error("the removed provider is still listed")
	}
}

func TestAProviderIsAddedByKeyboard(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.tabTo("the add button", &s.page.providers.add.Clickable)
	s.press(key.NameReturn, 0)
	s.write("Spare")
	s.press(key.NameTab, 0)
	s.write("https://spare.example/v1")
	s.press(key.NameReturn, 0)
	s.await("the provider exists", func() bool { return s.provider("spare").ID != "" })
	if s.shows("Add provider") {
		t.Error("the dialog stays open after the provider was added")
	}
}

func TestABuiltInProviderCannotBeRemoved(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.click("Anthropic", semantic.Button)
	if _, ok := s.control("Remove provider", semantic.Button); ok {
		t.Error("a built-in provider offers to be removed")
	}
	s.click("Lab server", semantic.Button)
	if _, ok := s.control("Remove provider", semantic.Button); !ok {
		t.Error("a provider of one's own cannot be removed")
	}
}

func TestProvidersAreFoundByNameAndByFilter(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.press("F", key.ModShortcut)
	if !s.holds(&s.page.providers.search.Editor) {
		t.Fatal("Ctrl F did not reach the search field")
	}
	s.write("open")
	shown := func() []string {
		var names []string
		for _, p := range s.page.providers.shown {
			names = append(names, p.ID)
		}
		slices.Sort(names)
		return names
	}
	if got := shown(); !slices.Equal(got, []string{"openai", "openrouter"}) {
		t.Fatalf("searching for open shows %v", got)
	}
	s.press(key.NameEscape, 0)
	s.click("No key", semantic.Button)
	for _, p := range s.page.providers.shown {
		if !p.Keyless && p.Kind != kindLocal {
			t.Errorf("%s needs a key and is under No key", p.Name)
		}
	}
	if len(s.page.providers.shown) == 0 {
		t.Fatal("nothing is shown under No key")
	}
}

func TestTheFirstRunIsACatalogueToChooseFrom(t *testing.T) {
	s := newStage(t, stageOptions{Options: demo.Options{Fresh: true}})
	// nothing is on, and the head says what the Gate would answer
	if !s.showsPart("No model provider is switched on.") {
		t.Fatalf("the first run does not say that no provider is on; there is: %s", strings.Join(s.names(), " | "))
	}
	heads := s.page.providers.list.Heads
	var groups []string
	for _, head := range heads {
		if head != "" {
			groups = append(groups, head)
		}
	}
	// the server found on this machine is offered first, the one that does not answer last
	want := []string{"Found on this machine", "Free, no key needed", "Free with a key", "Credits", "Paid", "Not found on this machine"}
	if !slices.Equal(groups, want) {
		t.Fatalf("the list is grouped as %v, want %v", groups, want)
	}
	if got := s.must("Ollama", semantic.Button).Desc.Description; got != "Found on this machine, off" {
		t.Errorf("the found server says %q", got)
	}
	// the switch beside the open provider says the state it shows, not the one it would take
	if _, ok := s.control("Off", semantic.Switch); !ok {
		t.Errorf("a provider that is off has no switch labelled Off; there is: %s", strings.Join(s.names(), " | "))
	}
	s.clickIn("Ollama", "Turn on")
	s.await("Ollama is on", func() bool { return s.provider("ollama-local").Enabled })
	s.await("the switch says On", func() bool { _, ok := s.control("On", semantic.Switch); return ok })
	if s.showsPart("No model provider is switched on.") {
		t.Error("the head still says no provider is on")
	}
	// a free provider that needs no key is one press from on
	s.clickIn("OVHcloud AI Endpoints", "Turn on")
	s.await("OVHcloud is on", func() bool { return s.provider("ovh").Enabled })
	// one that needs a key asks for it, and saving it turns the provider on
	s.clickIn("Groq", "Add key")
	if !s.showsPart("Kura has not been set up") {
		t.Fatalf("with no Kura yet, the dialog does not say so; there is: %s", strings.Join(s.names(), " | "))
	}
	s.click("Set up Kura", semantic.Button)
	if s.went != "kura" {
		t.Errorf("Set up Kura went to %q", s.went)
	}
}

func TestWithNoProviderOnTheHeadSaysWhatTheGateWouldAnswer(t *testing.T) {
	const words = "No model provider is switched on. Turn on one found on this machine, or add a key for a hosted one, in the list below."
	fresh := newStage(t, stageOptions{Options: demo.Options{Fresh: true}})
	if !fresh.shows(words) {
		t.Fatalf("with no provider on the head does not say so; there is: %s", strings.Join(fresh.names(), " | "))
	}
	s := newStage(t, stageOptions{})
	if s.shows(words) {
		t.Fatal("the sentence shows while providers are on")
	}
}

func TestANarrowPageShowsTheListThenTheProvider(t *testing.T) {
	s := newStage(t, stageOptions{size: image.Pt(520, 620)})
	if s.shows("https://api.anthropic.com") {
		t.Fatal("a narrow page shows the work pane beside the list")
	}
	s.click("Anthropic", semantic.Button)
	if !s.shows("https://api.anthropic.com") {
		t.Fatal("choosing a provider on a narrow page does not open it")
	}
	s.click("All providers", semantic.Button)
	if _, ok := s.control("Anthropic", semantic.Button); !ok {
		t.Error("the way back does not return to the list")
	}
}

func TestAServerOniWillNotTrustSaysWhyAndCannotBeTurnedOn(t *testing.T) {
	const why = "Something other than your model server is listening at this address, so Oni sends it nothing."
	s := newStage(t, stageOptions{Options: demo.Options{Fresh: true}})
	s.daemon.RefuseLocal("ollama-local", why)
	// the list is read again when its tab is opened
	s.click("Models", semantic.Button)
	s.click("Providers", semantic.Button)
	s.await("the refusal reaches the list", func() bool { return s.provider("ollama-local").Refused == why })
	row := s.must("Ollama", semantic.Button)
	if row.Desc.Description != "Not trusted" {
		t.Errorf("the row says %q", row.Desc.Description)
	}
	for _, node := range s.nodes() {
		if node.Desc.Label == "Turn on" && centre(node).In(row.Desc.Bounds) {
			t.Error("a server Oni will not trust offers to be turned on")
		}
	}
	s.click("Ollama", semantic.Button)
	if !s.shows(why) {
		t.Fatalf("the provider does not say why it is refused; there is: %s", strings.Join(s.names(), " | "))
	}
}

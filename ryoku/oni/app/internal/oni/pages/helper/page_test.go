package helper

import (
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/semantic"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"

	"ryoku/oni/app/internal/oni/demo"
	"ryoku/oni/wire"
)

// The switch decides what the page shows: off, only the switch and the
// excerpts; on, every section. Pressing it reaches the daemon.
func TestSwitchShowsAndHidesSections(t *testing.T) {
	s := newStage(t, stageOptions{fresh: true})
	s.want("Turn it on to choose the model")
	if s.shows("Model setup") || s.shows("Read aloud") {
		t.Fatalf("an off helper shows its setup: %s", s.names())
	}
	s.want("Kept excerpts")
	if s.settings().On {
		t.Fatal("the helper starts on in a first run")
	}
	s.click("Oni Helper", semantic.Button)
	s.await("the daemon turned the helper on", func() bool { return s.settings().On })
	s.await("the sections show", func() bool { return s.shows("Model setup") && s.shows("Browsers") })
	s.click("Oni Helper", semantic.Button)
	s.await("the daemon turned the helper off", func() bool { return !s.settings().On })
	s.await("the sections go", func() bool { return !s.shows("Model setup") })
}

// A helper that cannot answer says why in words and offers the one thing
// that fixes it, and the press does it.
func TestStatusLineFixesTheGate(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.want("Quick actions answer with Auto.")
	off := false
	s.call(wire.OpGateSet, wire.GateSetArgs{On: &off}, nil)
	s.later(6 * time.Second)
	s.await("the page says why", func() bool { return s.shows("The Gate is off") })
	s.want("Turn the Gate on")
	s.click("Turn the Gate on", semantic.Button)
	s.await("the Gate is on and the helper ready", func() bool { return s.shows("Quick actions answer with Auto.") })
	var gate wire.GateStatus
	s.call(wire.OpGateStatus, wire.Empty{}, &gate)
	if !gate.On {
		t.Fatal("the fix did not turn the Gate on")
	}
}

// A model that cannot answer sends the fix to the model chooser.
func TestStatusLineOpensTheModelChooser(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.daemon.SetHelper(func(h *wire.HelperSettings, _ *[]wire.HelperBrowser, _, _ *bool) { h.ModelQuick = "nowhere/none" })
	s.await("the page says why", func() bool { return s.shows("cannot answer now") })
	s.click("Choose another model", semantic.Button)
	s.await("the chooser opens", func() bool { return s.shows("Search the Gate's models") })
}

// Each of the two rows takes Auto or a model from the Gate.
func TestModelSetup(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.clickFirst("Auto", semantic.Button)
	s.await("the chooser lists models", func() bool { return s.shows("Gemma 3 4B") })
	s.click("Gemma 3 4B", semantic.Button)
	const id = "llamacpp/gemma-3-4b-it-q4_0"
	s.await("the daemon holds the model", func() bool { return s.settings().ModelQuick == id })
	s.await("the row names it", func() bool { return s.shows("Quick actions answer with Gemma 3 4B.") })
	if s.settings().ModelAsk != "" {
		t.Fatalf("Ask changed with the quick actions: %q", s.settings().ModelAsk)
	}
	// back to Auto
	s.clickFirst("Gemma 3 4B", semantic.Button)
	s.await("the chooser opens", func() bool { return s.shows("Search the Gate's models") })
	s.click("Auto", semantic.Button)
	s.await("Auto again", func() bool { return s.settings().ModelQuick == "" })
}

// The chooser narrows by what is typed.
func TestModelChooserSearches(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.page.Route("model")
	s.settle()
	s.want("Search the Gate's models")
	s.typeText("gemma")
	s.await("the list narrows", func() bool { return s.shows("Gemma 3 4B") && !s.shows("Qwen2.5 Coder 7B Instruct") })
}

// Pins are pressed on and off; the last of a kind stays.
func TestPins(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.use("Pin Explain for text you read", semantic.Button)
	s.await("Explain is unpinned", func() bool { return !slices.Contains(s.settings().PinsRead, wire.HelperActionExplain) })
	if got := s.settings().PinsRead; !slices.Equal(got, []string{"translate", "summarize"}) {
		t.Fatalf("read pins are %v", got)
	}
	s.use("Pin Answer this question for text you read", semantic.Button)
	s.await("a pin is added at the end", func() bool {
		return slices.Equal(s.settings().PinsRead, []string{"translate", "summarize", "answer"})
	})
	// the writing pins are a list of their own
	if got := s.settings().PinsWrite; !slices.Equal(got, wire.HelperDefaultPinsWrite) {
		t.Fatalf("write pins moved with the read pins: %v", got)
	}
	// down to one: the last pin does not come off
	for _, id := range []string{"Translate", "Summarize"} {
		s.use("Pin "+id+" for text you read", semantic.Button)
		s.await(id+" is unpinned", func() bool {
			return len(s.settings().PinsRead) < 3 && !slices.Contains(s.settings().PinsRead, lower(id))
		})
	}
	s.use("Pin Answer this question for text you read", semantic.Button)
	s.settle()
	if got := s.settings().PinsRead; !slices.Equal(got, []string{"answer"}) {
		t.Fatalf("the last pin came off: %v", got)
	}
}

func lower(s string) string {
	if s == "Translate" {
		return "translate"
	}
	return "summarize"
}

// A saved action is added, changed and removed; a change moves its pins.
func TestSavedActions(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.use("Add action", semantic.Button)
	s.await("the editor opens", func() bool { return s.shows("What it does with the text") })
	s.typeText("Fix my tone")
	s.press(key.NameTab, 0)
	s.typeText("Make this friendlier")
	s.click("Write", semantic.Button)
	s.click("Save action", semantic.Button)
	s.await("the daemon kept it", func() bool { return len(s.daemon.HelperSaved()) == 2 })
	saved := s.daemon.HelperSaved()[1]
	if saved.Title != "Fix my tone" || saved.Mode != wire.HelperModeWrite {
		t.Fatalf("the saved action is %+v", saved)
	}
	s.await("the menu lists it", func() bool { return s.shows("Edit Fix my tone") })

	// pin it, then change it: it keeps its id, so the pin stays
	s.use("Pin Fix my tone for text you can change", semantic.Button)
	s.await("it is pinned", func() bool { return slices.Contains(s.settings().PinsWrite, saved.ID) })
	s.use("Edit Fix my tone", semantic.Button)
	s.await("the editor opens on it", func() bool { return s.shows("Change action") })
	s.press(key.NameTab, 0)
	s.typeText(" kindly")
	s.click("Save action", semantic.Button)
	s.await("the action changed in place", func() bool {
		list := s.daemon.HelperSaved()
		return len(list) == 2 && list[1].ID == saved.ID && strings.Contains(list[1].Prompt, "kindly")
	})
	if !slices.Contains(s.settings().PinsWrite, saved.ID) {
		t.Fatal("the pin came off a changed action")
	}
	renamed := s.daemon.HelperSaved()[1]

	s.use("Remove Fix my tone", semantic.Button)
	s.await("the action is removed", func() bool { return len(s.daemon.HelperSaved()) == 1 })
	if slices.Contains(s.settings().PinsWrite, renamed.ID) {
		t.Fatal("a removed action stayed pinned")
	}
}

// An action needs a title and a prompt before it is kept.
func TestSavedActionNeedsWords(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.use("Add action", semantic.Button)
	s.await("the editor opens", func() bool { return s.shows("What it does with the text") })
	s.click("Save action", semantic.Button)
	s.settle()
	if n := len(s.daemon.HelperSaved()); n != 1 {
		t.Fatalf("an empty action was saved: %d", n)
	}
}

// Sites and apps are added by name, a pasted address is cut to its host, and
// each is turned on again with one press.
func TestSitesAndApps(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.use("Site to turn off", semantic.Editor)
	s.typeText("https://News.Example.org/story?id=4")
	s.click("Turn off for a site", semantic.Button)
	s.await("the daemon holds the host", func() bool { return slices.Contains(s.settings().DisabledSites, "news.example.org") })
	s.use("App to turn off", semantic.Editor)
	s.typeText("org.example.Notes")
	s.click("Turn off for an app", semantic.Button)
	s.await("the daemon holds the app", func() bool { return slices.Contains(s.settings().DisabledApps, "org.example.Notes") })

	s.clickFirst("Turn on again", semantic.Button)
	s.await("the first site is on again", func() bool { return !slices.Contains(s.settings().DisabledSites, "mail.example.org") })
	if !slices.Contains(s.settings().DisabledSites, "bank.example.com") {
		t.Fatal("another site came back with it")
	}
	// the same site twice is said, not stored twice
	s.use("Site to turn off", semantic.Editor)
	s.typeText("bank.example.com")
	s.click("Turn off for a site", semantic.Button)
	s.settle()
	s.want("already in the list")
}

// Kept excerpts are listed with where they came from, and removed.
func TestExcerpts(t *testing.T) {
	s := newStage(t, stageOptions{size: image.Pt(1000, 3300)})
	s.page.Route("excerpts")
	s.settle()
	s.want("Piper runs only while it reads.")
	s.want("docs.example.org")
	s.daemon.KeepExcerpt("A third thing worth keeping.", wire.HelperSource{App: "org.kde.kate", Title: "todo.md"})
	s.later(6 * time.Second)
	s.await("the new excerpt shows first", func() bool { return s.shows("A third thing worth keeping.") })
	s.use("Remove the excerpt from todo.md · org.kde.kate", semantic.Button)
	s.await("it is gone", func() bool { return len(s.daemon.Excerpts()) == 2 })
	s.await("the page forgot it", func() bool { return !s.shows("A third thing worth keeping.") })
}

// Every listed browser says where it stands, why and what to do next,
// and none is said to be missing.
func TestBrowsersSayWhereTheyStand(t *testing.T) {
	s := newStage(t, stageOptions{size: image.Pt(1180, 3000)})
	s.page.Route("browsers")
	s.settle()
	s.want("Connected")
	s.want("Ready to add")
	s.want("Add by hand")
	s.want("only takes add-ons signed by Mozilla")
	s.want("Load Temporary Add-on")
	s.want("Press Install, then restart Brave.")
	s.want("/usr/share/ryoku/browser/firefox")
	if s.shows("Not found") || s.shows("not found") {
		t.Fatalf("a browser on this computer is said to be missing: %s", s.names())
	}

	// a browser the extension is set up for but not loaded in asks for a restart and offers Repair
	s.daemon.SetHelper(func(_ *wire.HelperSettings, browsers *[]wire.HelperBrowser, _, _ *bool) {
		b := &(*browsers)[0]
		b.Connected, b.State = false, wire.HelperBrowserInstalled
		b.Reason, b.Next = "The extension is set up for Chromium, but Chromium has not loaded it yet.", "Restart Chromium; Ryoku Oni Helper then appears under Extensions."
	})
	s.later(6 * time.Second)
	s.await("Chromium waits for a restart", func() bool { return s.shows("Waiting for the browser") })
	s.want("Restart Chromium; Ryoku Oni Helper then appears under Extensions.")
	s.click("Repair", semantic.Button)
	s.await("the installer ran", func() bool { return len(s.ran) == 1 })
	if want := []string{"ryoku-host", "oni-helper", "install", "chromium"}; !slices.Equal(s.ran[0], want) {
		t.Fatalf("Repair ran %v", s.ran[0])
	}
}

// A daemon that does not say the state yet is read from the older fields,
// and a browser it lists is never "not found".
func TestBrowserStateFromOlderFields(t *testing.T) {
	for _, c := range []struct {
		b    wire.HelperBrowser
		want string
	}{
		{wire.HelperBrowser{ID: "chromium", Installed: true, Connected: true}, wire.HelperBrowserConnected},
		{wire.HelperBrowser{ID: "chromium", Installed: true}, wire.HelperBrowserInstalled},
		{wire.HelperBrowser{ID: "firefox", Manual: "/usr/share/ryoku/browser/firefox"}, wire.HelperBrowserManual},
		{wire.HelperBrowser{ID: "zen", Manual: "/usr/share/ryoku/browser/firefox"}, wire.HelperBrowserManual},
		{wire.HelperBrowser{ID: "brave", Manual: "/usr/share/ryoku/browser/chromium"}, wire.HelperBrowserAvailable},
		{wire.HelperBrowser{ID: "zen", State: wire.HelperBrowserAvailable}, wire.HelperBrowserAvailable},
	} {
		if got := stateOf(c.b); got != c.want {
			t.Errorf("stateOf(%+v) = %q, want %q", c.b, got, c.want)
		}
	}
}

// Install shows that it runs, then says how it went in the installer's
// own words.
func TestBrowserInstallShowsProgressAndResult(t *testing.T) {
	s := newStage(t, stageOptions{size: image.Pt(1180, 3000)})
	release := make(chan struct{})
	var ran []string
	s.page.browsers.run = func(argv []string) (int, string) {
		ran = argv
		<-release
		return 0, "Brave: Restart Brave; Ryoku Oni Helper then appears under Extensions."
	}
	s.page.Route("browsers")
	s.settle()
	s.click("Install", semantic.Button)
	s.await("the page says it is adding", func() bool { return s.shows("Adding the extension to Brave") })
	close(release)
	s.await("the result shows", func() bool { return s.shows("Brave: Restart Brave; Ryoku Oni Helper then appears under Extensions.") })
	if s.shows("Adding the extension to Brave") {
		t.Fatal("the progress stayed after the run ended")
	}
	if want := []string{"ryoku-host", "oni-helper", "install", "brave"}; !slices.Equal(ran, want) {
		t.Fatalf("Install ran %v", ran)
	}
}

// Prepare on a browser that takes the add-on only by hand is expected to
// end with the installer's steps, said as such.
func TestBrowserPrepare(t *testing.T) {
	s := newStage(t, stageOptions{size: image.Pt(1180, 3000)})
	s.code, s.said = exitByHand, "Firefox: This Firefox only takes signed add-ons. Load it in about:debugging."
	s.page.Route("browsers")
	s.settle()
	s.clickFirst("Prepare", semantic.Button)
	s.await("the installer ran", func() bool { return len(s.ran) == 1 })
	if want := []string{"ryoku-host", "oni-helper", "install", "firefox"}; !slices.Equal(s.ran[0], want) {
		t.Fatalf("Prepare ran %v", s.ran[0])
	}
	s.await("the steps show", func() bool { return s.shows("Firefox: This Firefox only takes signed add-ons.") })
	if text, tone := resultWords(verbPrepare, "Firefox", exitByHand, ""); text == "" || tone == palette.Failed {
		t.Fatalf("a prepared browser reads as a failure: %q %v", text, tone)
	}
}

// A failed install says what the program said.
func TestBrowserInstallFails(t *testing.T) {
	s := newStage(t, stageOptions{size: image.Pt(1180, 3000)})
	s.code, s.said = 1, "ryoku-host: polkit refused the policy file"
	s.page.Route("browsers")
	s.settle()
	s.click("Install", semantic.Button)
	s.await("the sentence shows", func() bool { return s.shows("polkit refused the policy file") })
}

// The extension is added by itself unless the person says otherwise.
func TestBrowserAutoSwitch(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.use("Add the extension by itself", semantic.Button)
	s.await("the daemon holds it off", func() bool { return !s.settings().BrowserAuto })
}

// A sample is read in the voice shown, and Stop ends it.
func TestSample(t *testing.T) {
	s := newStage(t, stageOptions{pace: 400 * time.Millisecond})
	s.use("Sample", semantic.Button)
	s.await("the daemon was asked", func() bool { return len(s.daemon.Spoken()) == 1 })
	spoken := s.daemon.Spoken()[0]
	if spoken.Voice != "piper:en_US-lessac-medium" || spoken.Text == "" || spoken.Speed != 1 {
		t.Fatalf("the sample is %+v", spoken)
	}
	s.await("the button offers to stop", func() bool { return s.shows("Stop") })
	s.click("Stop", semantic.Button)
	s.await("it can be played again", func() bool { return s.shows("Sample") })
}

// Without Piper the page says so and the sample is not offered.
func TestNoPiper(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.daemon.SetHelper(func(_ *wire.HelperSettings, _ *[]wire.HelperBrowser, piper, _ *bool) { *piper = false })
	s.later(6 * time.Second)
	s.await("the page says Piper is missing", func() bool { return s.shows("Piper is not installed") })
	s.clickFirst("Sample", semantic.Button)
	s.settle()
	if n := len(s.daemon.Spoken()); n != 0 {
		t.Fatalf("a missing Piper was asked to read: %d", n)
	}
}

// The voice is chosen from a list and the speed with a slider.
func TestVoiceAndSpeed(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.use("Lessac · English (US)", semantic.Button)
	s.await("the voices list", func() bool { return s.shows("Alba") })
	s.click("Alba", semantic.Button)
	s.await("the daemon holds the voice", func() bool { return s.settings().TTS.Voice == "piper:en_GB-alba-medium" })
	s.use("Reading speed", semantic.Editor)
	s.press(key.NameRightArrow, 0)
	s.await("the speed moved", func() bool { return s.settings().TTS.Speed > 1 })
}

// A voice file is added by its path, found with the chooser, and forgotten.
func TestLocalVoice(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.chosen = "/home/nero/voices/en_US-amy-medium.onnx"
	s.use("Browse", semantic.Button)
	s.click("Add voice", semantic.Button)
	s.await("the daemon holds the voice", func() bool {
		return slices.Contains(s.settings().TTS.LocalVoices, s.chosen)
	})
	s.await("it is listed", func() bool { return s.shows("Forget the voice en_US-amy-medium") })
	s.use("Forget the voice en_US-amy-medium", semantic.Button)
	s.await("it is forgotten", func() bool { return len(s.settings().TTS.LocalVoices) == 0 })

	// a relative path is refused in words
	s.use("Voice file", semantic.Editor)
	s.typeText("amy.onnx")
	s.click("Add voice", semantic.Button)
	s.want("full path of a Piper .onnx file")
}

// A cloud engine's key is stored in Kura after the passphrase, bound to the
// engine's host and named in the settings.
func TestCloudKey(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.click("ElevenLabs", semantic.Button)
	s.want("No key named")
	s.use("Store key", semantic.Button)
	s.await("the dialog asks for the passphrase", func() bool { return s.shows("Kura is locked") })
	s.typeText(demo.Passphrase)
	s.press(key.NameEnter, 0)
	s.await("it asks for the key", func() bool { return s.shows("Paste the key first.") || s.shows("The key goes straight into Kura") })
	s.typeText("sk-elevenlabs-test")
	s.press(key.NameEnter, 0)
	s.await("the settings name the item", func() bool { return s.settings().TTS.ElevenLabs.Key == elevenKeyName })
	s.await("the page says the key is ready", func() bool { return s.shows("Stored and bound") })
}

// A key Kura holds but has not bound to the engine's host is bound with one
// press, after the passphrase.
func TestCloudKeyBinding(t *testing.T) {
	s := newStage(t, stageOptions{kura: demo.KuraOpen})
	s.call(wire.OpSettingsPatch, wire.SettingsPatchArgs{Key: wire.SettingHelperTTSOpenAIKey, Value: []byte(`"GROQ_API_KEY"`)}, nil)
	s.click("OpenAI-compatible", semantic.Button)
	s.later(6 * time.Second)
	s.await("the page says the key is not bound", func() bool { return s.shows("Not bound to the host") })
	s.want("api.openai.com")
	s.use("Let Oni use it at api.openai.com", semantic.Button)
	s.await("the dialog asks for the passphrase", func() bool { return s.shows("Type Kura's passphrase") })
	s.typeText(demo.Passphrase)
	s.press(key.NameEnter, 0)
	s.await("the dialog offers the binding", func() bool { return s.shows("Only you can let Oni send it") })
	s.click("Let Oni use it", semantic.Button)
	s.later(4 * time.Second)
	s.await("the key is bound", func() bool { return s.shows("Stored and bound") })
}

// A route can ask for a section.
func TestRoute(t *testing.T) {
	s := newStage(t, stageOptions{size: image.Pt(1180, 500)})
	s.page.Route("browsers")
	s.settle()
	s.want("Add the extension by itself")
}

func TestWords(t *testing.T) {
	for in, want := range map[string]string{
		"https://News.Example.org/a?b=1": "news.example.org",
		"mail.example.org":               "mail.example.org",
		"  Example.org.  ":               "example.org",
		"http://a.b:8080/x":              "a.b:8080",
	} {
		if got := siteHost(in); got != want {
			t.Errorf("siteHost(%q) = %q, want %q", in, got, want)
		}
	}
	for id, want := range map[string]string{
		"local:/a/b.onnx": wire.HelperEnginePiper, "piper:x": wire.HelperEnginePiper, "": wire.HelperEnginePiper,
		"elevenlabs:rachel": wire.HelperEngineElevenLabs, "openai:alloy": wire.HelperEngineOpenAI,
	} {
		if got := engineOf(id); got != want {
			t.Errorf("engineOf(%q) = %q, want %q", id, got, want)
		}
	}
	if !firefoxFamily("librewolf") || !firefoxFamily("zen") || firefoxFamily("chromium") || firefoxFamily("brave") {
		t.Error("the browser families are wrong")
	}
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	for ago_, want := range map[time.Duration]string{30 * time.Second: "just now", 26 * time.Minute: "26 min ago", 5 * time.Hour: "5 h ago", 72 * time.Hour: "3 days ago"} {
		if got := ago(now, now.Add(-ago_).UnixMilli()); got != want {
			t.Errorf("ago(%v) = %q, want %q", ago_, got, want)
		}
	}
}

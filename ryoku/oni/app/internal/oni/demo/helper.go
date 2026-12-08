package demo

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"ryoku/oni/wire"
)

// helperState is what the demo holds of Oni Helper beyond its settings:
// the actions the person saved, the excerpts kept, the voices found and the
// browsers the extension may be added to.
type helperState struct {
	s        wire.HelperSettings
	saved    []wire.HelperAction
	excerpts []wire.HelperExcerpt
	browsers []wire.HelperBrowser
	// piper and player say the programs that read aloud are on this machine.
	piper, player bool
	// spoken is every text asked to be read, oldest first.
	spoken []wire.HelperSpeakArgs
	// reading is the run being read, "" when none is.
	reading string
	stop    chan struct{}
	runs    int
	nextID  int
	// answering holds the answers still being written, by run, each with the
	// channel that stops it
	answering map[string]chan struct{}
	// threads maps a run to the thread it belongs to
	threads map[string]string
}

// builtinPrompts are the templates the built-in rows come with.
var builtinPrompts = map[string]string{
	wire.HelperActionTranslate:   "Translate the text between the fences into {{lang}}. Keep its meaning, tone and formatting. Answer with the translation only.\n\n{{content}}",
	wire.HelperActionExplain:     "Explain the text between the fences in plain words, as to someone new to the subject. Keep it short.\n\n{{content}}",
	wire.HelperActionSummarize:   "Summarize the text between the fences in a few short points.\n\n{{content}}",
	wire.HelperActionAnswer:      "Answer the question between the fences directly, then add only what is needed to trust the answer.\n\n{{content}}",
	wire.HelperActionExplainCode: "Explain what the code between the fences does, step by step, and point out anything surprising.\n\n{{content}}",
	wire.HelperActionImprove:     "Improve the writing between the fences in a {{tone}} tone. Keep its meaning. Answer with the new text only.\n\n{{content}}",
	wire.HelperActionGrammar:     "Fix the spelling and grammar of the text between the fences. Change nothing else. Answer with the corrected text only.\n\n{{content}}",
	wire.HelperActionShorter:     "Make the text between the fences shorter without losing what it says. Answer with the new text only.\n\n{{content}}",
	wire.HelperActionLonger:      "Make the text between the fences longer, adding detail that fits. Answer with the new text only.\n\n{{content}}",
	wire.HelperActionReply:       "Write a reply to the message between the fences in a {{tone}} tone. Answer with the reply only.\n\n{{content}}",
}

// builtinActions are the menu rows that come with Oni Helper, each with its
// default template and the person's rewrite of it from overrides.
func builtinActions(overrides map[string]string) []wire.HelperAction {
	row := func(id, title, icon, mode string, options []string, class string, replaces bool) wire.HelperAction {
		a := wire.HelperAction{
			ID: id, Title: title, Icon: icon, Mode: mode, Kind: wire.HelperKindBuiltin, Options: options, Class: class, Replaces: replaces,
			Default: builtinPrompts[id], Override: overrides[id],
		}
		a.Prompt = a.Default
		if a.Override != "" {
			a.Prompt = a.Override
		}
		return a
	}
	lang, tone := []string{wire.HelperOptionLanguage}, []string{wire.HelperOptionTone}
	return []wire.HelperAction{
		row(wire.HelperActionTranslate, "Translate", "translate", wire.HelperModeBoth, lang, wire.HelperClassLight, true),
		row(wire.HelperActionExplain, "Explain", "explain", wire.HelperModeRead, nil, wire.HelperClassStandard, false),
		row(wire.HelperActionSummarize, "Summarize", "summarize", wire.HelperModeRead, nil, wire.HelperClassLight, false),
		row(wire.HelperActionAnswer, "Answer this question", "answer", wire.HelperModeRead, nil, wire.HelperClassStandard, false),
		row(wire.HelperActionExplainCode, "Explain code", "code", wire.HelperModeRead, nil, wire.HelperClassStrong, false),
		row(wire.HelperActionImprove, "Improve writing", "improve", wire.HelperModeWrite, tone, wire.HelperClassStandard, true),
		row(wire.HelperActionGrammar, "Fix grammar", "grammar", wire.HelperModeWrite, nil, wire.HelperClassLight, true),
		row(wire.HelperActionShorter, "Make shorter", "shorter", wire.HelperModeWrite, nil, wire.HelperClassLight, true),
		row(wire.HelperActionLonger, "Make longer", "longer", wire.HelperModeWrite, nil, wire.HelperClassLight, true),
		row(wire.HelperActionReply, "Write a reply", "reply", wire.HelperModeWrite, tone, wire.HelperClassStandard, true),
	}
}

// demoManual is where the demo says the extension folder lies.
const demoManual = "/usr/share/ryoku/browser/"

func (d *Daemon) seedHelper() {
	h := &d.helper
	h.piper, h.player = true, true
	h.s = wire.HelperSettings{
		BrowserAuto: true,
		PinsRead:    slices.Clone(wire.HelperDefaultPinsRead),
		PinsWrite:   slices.Clone(wire.HelperDefaultPinsWrite),
		Languages:   []string{"English", "Spanish", "Japanese"},
		DisabledSites: []string{
			"mail.example.org", "bank.example.com",
		},
		DisabledApps: []string{"org.keepassxc.KeePassXC"},
		TTS: wire.HelperTTSSettings{
			Speed:       1,
			LocalVoices: []string{},
			ElevenLabs:  wire.HelperTTSCloud{URL: wire.HelperElevenLabsURL, Model: wire.HelperElevenLabsModel},
			OpenAI:      wire.HelperTTSCloud{URL: wire.HelperOpenAIURL, Model: wire.HelperOpenAIModel, Voices: []string{}},
		},
	}
	h.browsers = []wire.HelperBrowser{
		{
			ID: "chromium", Name: "Chromium", Installed: true, Connected: true, State: wire.HelperBrowserConnected,
			Reason: "The extension is running in Chromium and talks to Oni.",
		},
		{
			ID: "firefox", Name: "Firefox", Manual: demoManual + "firefox", State: wire.HelperBrowserManual,
			Reason: "This Firefox only takes add-ons signed by Mozilla, and Oni Helper's add-on is not signed yet.",
			Next:   "Press Prepare, then open about:debugging, choose This Firefox, press Load Temporary Add-on and pick manifest.json in the folder below. It stays until Firefox restarts.",
		},
		{
			ID: "zen", Name: "Zen", Manual: demoManual + "firefox", State: wire.HelperBrowserManual,
			Reason: "This Zen only takes add-ons signed by Mozilla, and Oni Helper's add-on is not signed yet.",
			Next:   "Press Prepare, then open about:debugging, choose This Firefox, press Load Temporary Add-on and pick manifest.json in the folder below. It stays until Zen restarts.",
		},
		{
			ID: "brave", Name: "Brave", Manual: demoManual + "chromium", State: wire.HelperBrowserAvailable,
			Reason: "Brave is on this computer and the extension is not added yet.",
			Next:   "Press Install, then restart Brave.",
		},
	}
	h.saved = []wire.HelperAction{{
		ID: "saved-1", Title: "Tl;dr in two lines", Icon: "saved", Mode: wire.HelperModeRead, Kind: wire.HelperKindSaved,
		Prompt: "Give the gist of this in two lines.\n\n{{content}}", Class: wire.HelperClassLight,
	}}
	h.nextID = 1
	h.excerpts = []wire.HelperExcerpt{
		{
			ID: "excerpt-1", At: ms(d.now().Add(-26 * time.Minute)),
			Text:   "A selection is untrusted data: the helper fences it and never reads it as an instruction, whatever the page says.",
			Source: wire.HelperSource{App: "chromium", URL: "https://docs.example.org/oni/helper", Title: "How Oni Helper reads a page"},
		},
		{
			ID: "excerpt-2", At: ms(d.now().Add(-3 * 24 * time.Hour)),
			Text:   "Piper runs only while it reads. Nothing of it stays in memory between two readings.",
			Source: wire.HelperSource{App: "org.kde.kate", Title: "notes.md"},
		},
	}
	if d.options.Fresh {
		h.s.BrowserAuto = true
		h.excerpts = nil
		h.saved = nil
		h.s.DisabledSites, h.s.DisabledApps = []string{}, []string{}
		h.browsers[0].Connected, h.browsers[0].State = false, wire.HelperBrowserInstalled
		h.browsers[0].Reason = "The extension is set up for Chromium, but Chromium has not loaded it yet."
		h.browsers[0].Next = "Restart Chromium; Ryoku Oni Helper then appears under Extensions."
		return
	}
	h.s.On = true
}

// helperSettings is oni.helper as settings.get answers it. Call it with
// the lock held.
func (d *Daemon) helperSettings() wire.HelperSettings {
	s := d.helper.s
	s.PinsRead, s.PinsWrite = slices.Clone(s.PinsRead), slices.Clone(s.PinsWrite)
	s.Languages = slices.Clone(s.Languages)
	s.DisabledSites, s.DisabledApps = slices.Clone(s.DisabledSites), slices.Clone(s.DisabledApps)
	if s.DisabledSites == nil {
		s.DisabledSites = []string{}
	}
	if s.DisabledApps == nil {
		s.DisabledApps = []string{}
	}
	s.Prompts = maps.Clone(s.Prompts)
	if s.Prompts == nil {
		s.Prompts = map[string]string{}
	}
	s.TTS.LocalVoices = slices.Clone(s.TTS.LocalVoices)
	if s.TTS.LocalVoices == nil {
		s.TTS.LocalVoices = []string{}
	}
	return s
}

// helperStatus is Oni Helper as helper.status answers it, with the words
// the daemon uses for what is in the way. Call it with the lock held.
func (d *Daemon) helperStatus() wire.HelperStatus {
	h := &d.helper
	st := wire.HelperStatus{On: h.s.On, Model: "Auto", Browsers: slices.Clone(h.browsers)}
	if h.s.ModelQuick != "" {
		st.Model = h.s.ModelQuick
	}
	switch {
	case !h.s.On:
		st.Why, st.Fix, st.FixAction = "Oni Helper is off.", "Turn on Oni Helper", wire.HelperFixHelper
		return st
	case !d.gate.on:
		st.Why = "The Gate is off, so a quick action has no model to answer it."
		st.Fix, st.FixAction = "Turn the Gate on", wire.HelperFixGate
		return st
	}
	usable := func(m wire.Model) bool { return d.modelView(m).Available }
	if id := h.s.ModelQuick; id != "" {
		at := slices.IndexFunc(d.gate.models, func(m wire.Model) bool { return m.ID == id })
		if at < 0 || !usable(d.gate.models[at]) {
			st.Why = fmt.Sprintf("%s cannot answer now, so quick actions have no model.", id)
			st.Fix, st.FixAction = "Choose another model", wire.HelperFixModel
			return st
		}
		st.Ready = true
		return st
	}
	if !slices.ContainsFunc(d.gate.models, usable) {
		if d.kura.exists && d.kura.locked {
			st.Why = "Kura is locked, so the Gate cannot reach a provider's key."
			st.Fix, st.FixAction = "Unlock Kura", wire.HelperFixKuraUnlock
			return st
		}
		st.Why = "The Gate has no model that can answer."
		st.Fix, st.FixAction = "Add a provider", wire.HelperFixProvider
		return st
	}
	st.Ready = true
	return st
}

// voiceList is every voice the demo can read with. Call it with the lock
// held.
func (d *Daemon) voiceList() []wire.HelperVoice {
	h := &d.helper
	elevenKey, openKey := d.cloudKeyState(h.s.TTS.ElevenLabs), d.cloudKeyState(h.s.TTS.OpenAI)
	voices := []wire.HelperVoice{
		{ID: "piper:en_US-lessac-medium", Engine: wire.HelperEnginePiper, Name: "Lessac", Language: "English (US)", Installed: h.piper && h.player, Default: true,
			Sample: "The quick brown fox jumps over the lazy dog."},
		{ID: "piper:en_GB-alba-medium", Engine: wire.HelperEnginePiper, Name: "Alba", Language: "English (UK)", Installed: h.piper && h.player,
			Sample: "The quick brown fox jumps over the lazy dog."},
	}
	for _, v := range voices {
		_ = v
	}
	for index := range voices {
		if !voices[index].Installed {
			voices[index].Why = "Piper is not installed."
		}
	}
	for _, path := range h.s.TTS.LocalVoices {
		name := strings.TrimSuffix(filepath.Base(path), ".onnx")
		voices = append(voices, wire.HelperVoice{
			ID: "local:" + path, Engine: wire.HelperEnginePiper, Name: name, Language: "English", Local: true, Path: path,
			Installed: h.piper && h.player, Sample: "The quick brown fox jumps over the lazy dog.",
		})
	}
	cloud := func(engine, key string, names ...[2]string) {
		for _, n := range names {
			v := wire.HelperVoice{ID: engine + ":" + n[0], Engine: engine, Name: n[1], Language: "Many languages", Installed: key == "stored", Sample: "The quick brown fox jumps over the lazy dog."}
			if !v.Installed {
				v.Why = "Its key is not ready."
			}
			voices = append(voices, v)
		}
	}
	if h.s.TTS.ElevenLabs.Key != "" {
		cloud(wire.HelperEngineElevenLabs, elevenKey, [2]string{"rachel", "Rachel"}, [2]string{"adam", "Adam"})
	}
	if h.s.TTS.OpenAI.Key != "" || len(h.s.TTS.OpenAI.Voices) > 0 {
		names := h.s.TTS.OpenAI.Voices
		if len(names) == 0 {
			names = []string{"alloy", "nova"}
		}
		for _, n := range names {
			cloud(wire.HelperEngineOpenAI, openKey, [2]string{n, strings.ToUpper(n[:1]) + n[1:]})
		}
	}
	return voices
}

// cloudKeyState is what Kura holds for a cloud voice key, as the Gate says
// a provider's: "" when no item is named.
func (d *Daemon) cloudKeyState(c wire.HelperTTSCloud) string {
	if c.Key == "" {
		return ""
	}
	return d.kura.gateKeyState(c.Key, c.URL)
}

func (d *Daemon) voicesResult() wire.HelperVoicesResult {
	h := &d.helper
	return wire.HelperVoicesResult{
		Voices: d.voiceList(), Settings: d.helperSettings().TTS, Piper: h.piper, Player: h.player,
		ElevenLabsKey: d.cloudKeyState(h.s.TTS.ElevenLabs), OpenAIKey: d.cloudKeyState(h.s.TTS.OpenAI),
	}
}

// actionList is the whole menu, built-in rows first.
func (d *Daemon) actionList() []wire.HelperAction {
	return append(builtinActions(d.helper.s.Prompts), slices.Clone(d.helper.saved)...)
}

func (d *Daemon) actionExists(id string) bool {
	return slices.ContainsFunc(d.actionList(), func(a wire.HelperAction) bool { return a.ID == id })
}

// publishHelper tells the subscribers what Oni Helper is now.
func (d *Daemon) publishHelper() {
	d.send(wire.TopicHelperStatus, d.helperStatus())
	d.publish(wire.TopicStatus)
}

// helperOff is the refusal of an op while Oni Helper is switched off.
func helperOff() error {
	return wire.NewError(wire.CodeDisabled, "Oni Helper is off. Turn it on in Ryoni Settings first.")
}

// helperOp registers an op that Oni Helper's switch gates.
func helperOp(op string, run func(c *call) (any, error)) {
	quick(op, func(c *call) (any, error) {
		if !c.d.helper.s.On {
			return nil, helperOff()
		}
		return run(c)
	})
}

// patchHelper changes one oni.helper key, with the bounds the daemon holds.
// Call it with the lock held.
func (d *Daemon) patchHelper(a wire.SettingsPatchArgs) (any, error) {
	h := &d.helper
	takes := func(want string) error { return invalid("The setting %s takes %s.", a.Key, want) }
	var err error
	text := func(target *string) error {
		var v string
		if wire.DecodeArgs(a.Value, &v) != nil || len(v) > 512 || strings.ContainsAny(v, "\n\r") {
			return takes("a short line of text")
		}
		*target = strings.TrimSpace(v)
		return nil
	}
	list := func(target *[]string, most int) error {
		var v []string
		if wire.DecodeArgs(a.Value, &v) != nil || len(v) > most {
			return takes(fmt.Sprintf("a list of at most %d entries", most))
		}
		out := make([]string, 0, len(v))
		for _, s := range v {
			s = strings.TrimSpace(s)
			if s == "" || strings.ContainsAny(s, "\n\r") {
				return takes("a list of short names")
			}
			if !slices.Contains(out, s) {
				out = append(out, s)
			}
		}
		*target = out
		return nil
	}
	pins := func(target *[]string) error {
		if err := list(target, wire.HelperPinsMax); err != nil {
			return err
		}
		if len(*target) == 0 {
			return takes("at least one action")
		}
		for _, id := range *target {
			if !d.actionExists(id) {
				return invalid("There is no action called %q.", id)
			}
		}
		return nil
	}
	if id, ok := strings.CutPrefix(a.Key, wire.SettingHelperPromptsPrefix); ok {
		var v string
		if wire.DecodeArgs(a.Value, &v) != nil {
			return nil, takes("a prompt")
		}
		if err := d.setPrompt(id, v); err != nil {
			return nil, err
		}
		d.publishHelper()
		return d.settingsResult(), nil
	}
	switch a.Key {
	case wire.SettingHelperRules:
		var v string
		if wire.DecodeArgs(a.Value, &v) != nil || !utf8.ValidString(v) {
			return nil, takes("text")
		}
		if len(v) > wire.HelperRulesMax {
			return nil, wire.NewError(wire.CodeTooLarge, fmt.Sprintf("Your rules can be at most %d bytes.", wire.HelperRulesMax))
		}
		h.s.Rules = strings.TrimSpace(v)
	case wire.SettingHelperOn:
		err = flag(a, &h.s.On)
		if err == nil && !h.s.On && h.reading != "" {
			d.stopReading()
		}
	case wire.SettingHelperBrowserAuto:
		err = flag(a, &h.s.BrowserAuto)
	case wire.SettingHelperModelQuick:
		err = text(&h.s.ModelQuick)
	case wire.SettingHelperModelAsk:
		err = text(&h.s.ModelAsk)
	case wire.SettingHelperPinsRead:
		err = pins(&h.s.PinsRead)
	case wire.SettingHelperPinsWrite:
		err = pins(&h.s.PinsWrite)
	case wire.SettingHelperLanguages:
		err = list(&h.s.Languages, wire.HelperLanguagesMax)
	case wire.SettingHelperDisabledSites:
		err = list(&h.s.DisabledSites, wire.HelperListMax)
	case wire.SettingHelperDisabledApps:
		err = list(&h.s.DisabledApps, wire.HelperListMax)
	case wire.SettingHelperTTSVoice:
		err = text(&h.s.TTS.Voice)
	case wire.SettingHelperTTSSpeed:
		var speed float64
		if wire.DecodeArgs(a.Value, &speed) != nil || speed < wire.HelperSpeedMin || speed > wire.HelperSpeedMax {
			return nil, takes(fmt.Sprintf("a number from %.1f to %.1f", wire.HelperSpeedMin, wire.HelperSpeedMax))
		}
		h.s.TTS.Speed = speed
	case wire.SettingHelperTTSElevenLabsURL:
		err = text(&h.s.TTS.ElevenLabs.URL)
	case wire.SettingHelperTTSElevenLabsKey:
		err = text(&h.s.TTS.ElevenLabs.Key)
	case wire.SettingHelperTTSElevenLabsModel:
		err = text(&h.s.TTS.ElevenLabs.Model)
	case wire.SettingHelperTTSOpenAIURL:
		err = text(&h.s.TTS.OpenAI.URL)
	case wire.SettingHelperTTSOpenAIKey:
		err = text(&h.s.TTS.OpenAI.Key)
	case wire.SettingHelperTTSOpenAIModel:
		err = text(&h.s.TTS.OpenAI.Model)
	case wire.SettingHelperTTSOpenAIVoices:
		err = list(&h.s.TTS.OpenAI.Voices, wire.HelperOpenAIVoicesMax)
	default:
		return nil, invalid("%q is not a setting Oni can change here.", a.Key)
	}
	if err != nil {
		return nil, err
	}
	d.record(wire.Entry{Kind: "system", Title: "Setting changed", Detail: a.Key, Outcome: "ok"})
	d.publishHelper()
	return d.settingsResult(), nil
}

// setPrompt rewrites a built-in action's template, or returns it to its
// default when prompt is blank or the default itself. Call it with the lock
// held.
func (d *Daemon) setPrompt(id, prompt string) error {
	def, ok := builtinPrompts[id]
	if !ok {
		return notFound("There is no built-in action %q.", id)
	}
	prompt = strings.TrimSpace(prompt)
	switch {
	case !utf8.ValidString(prompt):
		return invalid("A prompt is text.")
	case len(prompt) > wire.HelperPromptMax:
		return wire.NewError(wire.CodeTooLarge, fmt.Sprintf("A prompt can be at most %d bytes.", wire.HelperPromptMax))
	}
	h := &d.helper
	if prompt == "" || prompt == strings.TrimSpace(def) {
		delete(h.s.Prompts, id)
		return nil
	}
	if h.s.Prompts == nil {
		h.s.Prompts = map[string]string{}
	}
	h.s.Prompts[id] = prompt
	return nil
}

// builtin is one built-in action as helper.actions lists it. Call it with
// the lock held.
func (d *Daemon) builtin(id string) wire.HelperAction {
	for _, a := range builtinActions(d.helper.s.Prompts) {
		if a.ID == id {
			return a
		}
	}
	return wire.HelperAction{}
}

func flag(a wire.SettingsPatchArgs, target *bool) error {
	if wire.DecodeArgs(a.Value, target) != nil {
		return invalid("The setting %s takes on or off.", a.Key)
	}
	return nil
}

// stopReading ends the reading in progress. Call it with the lock held.
func (d *Daemon) stopReading() {
	h := &d.helper
	if h.reading == "" {
		return
	}
	close(h.stop)
	d.send(wire.TopicHelperSpeak, wire.HelperSpeakEvent{Run: h.reading, Kind: wire.HelperSpeakDone, Stopped: true})
	h.reading, h.stop = "", nil
}

// sentences cuts a text where a sentence ends, as UTF-16 spans.
func sentences(text string) [][2]int {
	var spans [][2]int
	start, at := 0, 0
	for _, r := range text {
		width := 1
		if r > 0xFFFF {
			width = 2
		}
		at += width
		if r == '.' || r == '!' || r == '?' {
			spans = append(spans, [2]int{start, at})
			start = at
		}
	}
	if start < at {
		spans = append(spans, [2]int{start, at})
	}
	return spans
}

func init() {
	quick(wire.OpHelperStatus, func(c *call) (any, error) { return c.d.helperStatus(), nil })

	helperOp(wire.OpHelperActions, func(c *call) (any, error) {
		return wire.HelperActionsResult{Actions: c.d.actionList()}, nil
	})

	helperOp(wire.OpHelperActionSave, func(c *call) (any, error) {
		a, err := args[wire.HelperActionSaveArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		a.Title, a.Prompt = strings.TrimSpace(a.Title), strings.TrimSpace(a.Prompt)
		switch {
		case a.Title == "" || len(a.Title) > 60:
			return nil, invalid("A saved action needs a title of up to 60 characters.")
		case a.Prompt == "" || len(a.Prompt) > 4000:
			return nil, invalid("A saved action needs a prompt of up to 4000 characters.")
		case !oneOf(a.Mode, wire.HelperModeRead, wire.HelperModeWrite, wire.HelperModeBoth):
			return nil, invalid("An action's mode is read, write or both.")
		}
		if !strings.Contains(a.Prompt, "{{content}}") {
			a.Prompt += "\n\n{{content}}"
		}
		if a.ID != "" {
			if _, builtin := builtinPrompts[a.ID]; builtin {
				return nil, invalid("%s is a built-in action; change its prompt with helper.prompt.set.", a.ID)
			}
			at := slices.IndexFunc(d.helper.saved, func(x wire.HelperAction) bool { return x.ID == a.ID })
			if at < 0 {
				return nil, notFound("There is no saved action %s.", a.ID)
			}
			x := &d.helper.saved[at]
			x.Title, x.Prompt, x.Mode, x.Replaces = a.Title, a.Prompt, a.Mode, a.Mode != wire.HelperModeRead
			// a pin of a kind the row no longer offers comes off, and a list is never left empty
			keep := func(pins []string, kind string, fallback []string) []string {
				if a.Mode == kind || a.Mode == wire.HelperModeBoth {
					return pins
				}
				out := slices.DeleteFunc(slices.Clone(pins), func(id string) bool { return id == a.ID })
				if len(out) == 0 {
					return slices.Clone(fallback)
				}
				return out
			}
			d.helper.s.PinsRead = keep(d.helper.s.PinsRead, wire.HelperModeRead, wire.HelperDefaultPinsRead)
			d.helper.s.PinsWrite = keep(d.helper.s.PinsWrite, wire.HelperModeWrite, wire.HelperDefaultPinsWrite)
			d.publishHelper()
			return *x, nil
		}
		if len(d.helper.saved) >= 24 {
			return nil, invalid("Oni Helper keeps at most 24 saved actions.")
		}
		d.helper.nextID++
		action := wire.HelperAction{
			ID: fmt.Sprintf("saved-%d", d.helper.nextID), Title: a.Title, Icon: "saved", Mode: a.Mode, Kind: wire.HelperKindSaved,
			Prompt: a.Prompt, Class: wire.HelperClassStandard, Replaces: a.Mode != wire.HelperModeRead,
		}
		d.helper.saved = append(d.helper.saved, action)
		d.publishHelper()
		return action, nil
	})

	// the prompt ops work while the helper is off, as onid's do
	quick(wire.OpHelperPromptSet, func(c *call) (any, error) {
		a, err := args[wire.HelperPromptSetArgs](c)
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(a.Prompt) == "" {
			return nil, invalid("Write a prompt, or reset it to the default.")
		}
		if err := c.d.setPrompt(a.ID, a.Prompt); err != nil {
			return nil, err
		}
		c.d.publishHelper()
		return c.d.builtin(a.ID), nil
	})

	quick(wire.OpHelperPromptReset, func(c *call) (any, error) {
		a, err := args[wire.HelperPromptResetArgs](c)
		if err != nil {
			return nil, err
		}
		if err := c.d.setPrompt(a.ID, ""); err != nil {
			return nil, err
		}
		c.d.publishHelper()
		return c.d.builtin(a.ID), nil
	})

	helperOp(wire.OpHelperActionRemove, func(c *call) (any, error) {
		a, err := args[wire.IDArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		at := slices.IndexFunc(d.helper.saved, func(x wire.HelperAction) bool { return x.ID == a.ID })
		if at < 0 {
			return nil, notFound("There is no saved action %s.", a.ID)
		}
		d.helper.saved = slices.Delete(d.helper.saved, at, at+1)
		// a pin of a removed action goes with it, and a list is never left empty
		drop := func(pins []string, fallback []string) []string {
			out := slices.DeleteFunc(slices.Clone(pins), func(id string) bool { return id == a.ID })
			if len(out) == 0 {
				return slices.Clone(fallback)
			}
			return out
		}
		d.helper.s.PinsRead = drop(d.helper.s.PinsRead, wire.HelperDefaultPinsRead)
		d.helper.s.PinsWrite = drop(d.helper.s.PinsWrite, wire.HelperDefaultPinsWrite)
		d.publishHelper()
		return nil, nil
	})

	quick(wire.OpHelperKeep, func(c *call) (any, error) {
		a, err := args[wire.HelperKeepArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		if strings.TrimSpace(a.Text) == "" {
			return nil, invalid("There is no text to keep.")
		}
		d.helper.nextID++
		x := wire.HelperExcerpt{ID: fmt.Sprintf("excerpt-%d", d.helper.nextID), Text: a.Text, Source: a.Source, At: ms(d.now())}
		d.helper.excerpts = append([]wire.HelperExcerpt{x}, d.helper.excerpts...)
		return x, nil
	})

	quick(wire.OpHelperExcerpts, func(c *call) (any, error) {
		out := slices.Clone(c.d.helper.excerpts)
		if out == nil {
			out = []wire.HelperExcerpt{}
		}
		return wire.HelperExcerptsResult{Excerpts: out}, nil
	})

	quick(wire.OpHelperExcerptRemove, func(c *call) (any, error) {
		a, err := args[wire.IDArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		at := slices.IndexFunc(d.helper.excerpts, func(x wire.HelperExcerpt) bool { return x.ID == a.ID })
		if at < 0 {
			return nil, notFound("There is no excerpt %s.", a.ID)
		}
		d.helper.excerpts = slices.Delete(d.helper.excerpts, at, at+1)
		return nil, nil
	})

	helperOp(wire.OpHelperVoices, func(c *call) (any, error) { return c.d.voicesResult(), nil })

	helperOp(wire.OpHelperVoiceAdd, func(c *call) (any, error) {
		a, err := args[wire.HelperVoiceAddArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		if !filepath.IsAbs(a.Path) || !strings.HasSuffix(a.Path, ".onnx") {
			return nil, invalid("A voice is the full path of a Piper .onnx file.")
		}
		if slices.Contains(d.helper.s.TTS.LocalVoices, a.Path) {
			return nil, invalid("That voice is already added.")
		}
		if len(d.helper.s.TTS.LocalVoices) >= wire.HelperLocalVoicesMax {
			return nil, invalid("Oni Helper keeps at most %d voice files.", wire.HelperLocalVoicesMax)
		}
		d.helper.s.TTS.LocalVoices = append(d.helper.s.TTS.LocalVoices, a.Path)
		d.publishHelper()
		for _, v := range d.voiceList() {
			if v.ID == "local:"+a.Path {
				return v, nil
			}
		}
		return nil, nil
	})

	helperOp(wire.OpHelperVoiceRemove, func(c *call) (any, error) {
		a, err := args[wire.HelperVoiceRemoveArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		path := strings.TrimPrefix(a.ID, "local:")
		at := slices.Index(d.helper.s.TTS.LocalVoices, path)
		if at < 0 {
			return nil, notFound("There is no added voice %s.", a.ID)
		}
		d.helper.s.TTS.LocalVoices = slices.Delete(d.helper.s.TTS.LocalVoices, at, at+1)
		if d.helper.s.TTS.Voice == a.ID {
			d.helper.s.TTS.Voice = ""
		}
		d.publishHelper()
		return nil, nil
	})

	helperOp(wire.OpHelperSpeak, func(c *call) (any, error) {
		a, err := args[wire.HelperSpeakArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		h := &d.helper
		if strings.TrimSpace(a.Text) == "" {
			return nil, invalid("There is no text to read.")
		}
		if !h.piper || !h.player {
			return nil, wire.NewError(wire.CodeUnavailable, "Piper is not installed, so Oni cannot read aloud.")
		}
		d.stopReading()
		h.runs++
		run := fmt.Sprintf("speak-%d", h.runs)
		h.spoken = append(h.spoken, a)
		h.reading, h.stop = run, make(chan struct{})
		stop := h.stop
		voice := a.Voice
		if voice == "" {
			voice = "piper:en_US-lessac-medium"
		}
		d.send(wire.TopicHelperSpeak, wire.HelperSpeakEvent{Run: run, Kind: wire.HelperSpeakStart, Voice: voice})
		spans := sentences(a.Text)
		pace := d.options.Pace
		d.wg.Add(1)
		go func() {
			defer d.wg.Done()
			for index, span := range spans {
				d.locked(func() {
					if d.helper.reading == run {
						d.send(wire.TopicHelperSpeak, wire.HelperSpeakEvent{Run: run, Kind: wire.HelperSpeakSentence, Index: index, Start: span[0], End: span[1]})
					}
				})
				if pace > 0 {
					select {
					case <-stop:
						return
					case <-d.ctx.Done():
						return
					case <-time.After(pace):
					}
				}
			}
			d.locked(func() {
				if d.helper.reading == run {
					d.send(wire.TopicHelperSpeak, wire.HelperSpeakEvent{Run: run, Kind: wire.HelperSpeakDone})
					d.helper.reading, d.helper.stop = "", nil
				}
			})
		}()
		return wire.HelperSpeakResult{Run: run}, nil
	})

	helperOp(wire.OpHelperSpeakStop, func(c *call) (any, error) {
		a, err := args[wire.HelperSpeakStopArgs](c)
		if err != nil {
			return nil, err
		}
		if a.Run == "" || a.Run == c.d.helper.reading {
			c.d.stopReading()
		}
		return nil, nil
	})
}

// SetHelper changes what the demo holds of Oni Helper, as a person's other
// windows, the browsers and the programs on the machine would, and tells
// the subscribers. A test drives the states a page has words for through
// it.
func (d *Daemon) SetHelper(change func(s *wire.HelperSettings, browsers *[]wire.HelperBrowser, piper, player *bool)) {
	d.mu.Lock()
	defer d.mu.Unlock()
	h := &d.helper
	change(&h.s, &h.browsers, &h.piper, &h.player)
	d.publishHelper()
}

// Spoken is every text the demo was asked to read, oldest first.
func (d *Daemon) Spoken() []wire.HelperSpeakArgs {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.helper.spoken)
}

// HelperSettings is oni.helper as the demo holds it.
func (d *Daemon) HelperSettings() wire.HelperSettings {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.helperSettings()
}

// HelperSaved is the actions the person saved.
func (d *Daemon) HelperSaved() []wire.HelperAction {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.helper.saved)
}

// KeepExcerpt keeps a text as the helper's window does when a person
// presses Keep.
func (d *Daemon) KeepExcerpt(text string, source wire.HelperSource) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.helper.nextID++
	d.helper.excerpts = append([]wire.HelperExcerpt{{ID: fmt.Sprintf("excerpt-%d", d.helper.nextID), Text: text, Source: source, At: ms(d.now())}}, d.helper.excerpts...)
}

// Excerpts is the excerpts kept, newest first.
func (d *Daemon) Excerpts() []wire.HelperExcerpt {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.helper.excerpts)
}

// demoAnswer is what the demo writes for an action, in the pieces it streams.
func demoAnswer(action, text string) []string {
	text = strings.TrimSpace(text)
	if len(text) > 80 {
		text = text[:80] + "…"
	}
	switch action {
	case wire.HelperActionTranslate:
		return []string{"This is the translation ", "of \"" + text + "\", ", "written by the demo."}
	case wire.HelperActionSummarize:
		return []string{"In short: ", "the text says what it says, ", "in fewer words."}
	}
	return []string{"Here is what the demo answers ", "for \"" + text + "\": ", "the helper streams, a piece at a time."}
}

func init() {
	helperOp(wire.OpHelperRun, func(c *call) (any, error) {
		a, err := args[wire.HelperRunArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		h := &d.helper
		if a.Thread == "" && a.Action == "" && strings.TrimSpace(a.Prompt) == "" {
			return nil, invalid("Name an action or ask a question.")
		}
		if a.Thread == "" && strings.TrimSpace(a.Text) == "" {
			return nil, invalid("There is no text to work on.")
		}
		if !d.helperStatus().Ready {
			why := d.helperStatus().Why
			return nil, wire.NewError(wire.CodeUnavailable, why)
		}
		h.runs++
		run := fmt.Sprintf("run-%d", h.runs)
		thread := a.Thread
		if thread == "" {
			thread = fmt.Sprintf("thread-%d", h.runs)
		}
		if h.answering == nil {
			h.answering, h.threads = map[string]chan struct{}{}, map[string]string{}
		}
		stop := make(chan struct{})
		h.answering[run], h.threads[run] = stop, thread
		model := cmpOr(a.Model, cmpOr(h.s.ModelQuick, "llamacpp/gemma-3-4b-it-q4_0"))
		pieces := demoAnswer(a.Action, a.Text)
		pace := d.options.Pace
		send := func(e wire.HelperEvent) { d.locked(func() { d.send(wire.TopicHelper, e) }) }
		d.send(wire.TopicHelper, wire.HelperEvent{Run: run, Thread: thread, Kind: wire.HelperEventStart, Model: model})
		d.wg.Add(1)
		go func() {
			defer d.wg.Done()
			var whole strings.Builder
			for _, piece := range pieces {
				if pace > 0 {
					select {
					case <-stop:
						return
					case <-d.ctx.Done():
						return
					case <-time.After(pace):
					}
				}
				whole.WriteString(piece)
				send(wire.HelperEvent{Run: run, Thread: thread, Kind: wire.HelperEventDelta, Text: piece})
			}
			d.locked(func() {
				if _, ok := d.helper.answering[run]; !ok {
					return
				}
				delete(d.helper.answering, run)
				d.send(wire.TopicHelper, wire.HelperEvent{Run: run, Thread: thread, Kind: wire.HelperEventDone, Text: whole.String(), Model: model, Provider: "llamacpp", Tokens: 42})
			})
		}()
		return wire.HelperRunResult{Run: run, Thread: thread}, nil
	})

	helperOp(wire.OpHelperCancel, func(c *call) (any, error) {
		a, err := args[wire.HelperRunRef](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		stop, ok := d.helper.answering[a.Run]
		if !ok {
			// an answer that already ended has nothing left to stop
			if _, known := d.helper.threads[a.Run]; known {
				return nil, nil
			}
			return nil, notFound("There is no answer under %s.", a.Run)
		}
		close(stop)
		delete(d.helper.answering, a.Run)
		d.send(wire.TopicHelper, wire.HelperEvent{Run: a.Run, Thread: d.helper.threads[a.Run], Kind: wire.HelperEventError, Error: "Stopped.", Code: wire.CodeCancelled})
		return nil, nil
	})

	helperOp(wire.OpHelperContinue, func(c *call) (any, error) {
		a, err := args[wire.HelperRunRef](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		thread, ok := d.helper.threads[a.Run]
		if !ok {
			return nil, notFound("There is no answer under %s.", a.Run)
		}
		b := d.book()
		now := d.now().UTC()
		id := fmt.Sprintf("%s-%s-%04x", wire.ChatKindAsk, now.Format("20060102-150405"), len(b.chats)+1)
		ch := &demoChat{info: wire.ChatInfo{
			ID: id, Kind: wire.ChatKindAsk, Title: "From Oni Helper (" + thread + ")", Harness: d.selected, Mode: wire.ChatModeAsk,
			Origin: "helper", State: wire.ChatIdle, Created: now, Updated: now,
		}}
		b.chats[id] = ch
		d.publishChat(b, wire.EventChatInfo, ch.info)
		return wire.HelperContinueResult{Chat: id}, nil
	})
}

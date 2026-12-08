package demo

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"ryoku/oni/wire"
)

func helperCall[R any](t *testing.T, op string, args any) (R, error) {
	t.Helper()
	var out R
	err := dial(t, wire.SideAdmin).Call(context.Background(), op, args, &out)
	return out, err
}

func patch(t *testing.T, key string, value any) error {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	_, err = helperCall[wire.SettingsGetResult](t, wire.OpSettingsPatch, wire.SettingsPatchArgs{Key: key, Value: raw})
	return err
}

// With the switch off every helper op but the status and the excerpts is
// refused, and the status says what to press.
func TestHelperOffRefusesItsOps(t *testing.T) {
	startDemo(t, Options{Fresh: true})
	st, err := helperCall[wire.HelperStatus](t, wire.OpHelperStatus, wire.Empty{})
	if err != nil || st.On || st.Ready || st.FixAction != wire.HelperFixHelper || st.Fix == "" {
		t.Fatalf("an off helper reads %+v, %v", st, err)
	}
	for _, op := range []string{wire.OpHelperActions, wire.OpHelperVoices} {
		if _, err := helperCall[wire.Empty](t, op, wire.Empty{}); wire.CodeOf(err) != wire.CodeDisabled {
			t.Errorf("%s answered an off helper: %v", op, err)
		}
	}
	if _, err := helperCall[wire.HelperExcerptsResult](t, wire.OpHelperExcerpts, wire.Empty{}); err != nil {
		t.Fatalf("the excerpts are refused while off: %v", err)
	}
	if err := patch(t, wire.SettingHelperOn, true); err != nil {
		t.Fatal(err)
	}
	// on, but a first run has no model for it yet: it says which step comes next
	if st, _ := helperCall[wire.HelperStatus](t, wire.OpHelperStatus, wire.Empty{}); !st.On || st.Ready || st.FixAction != wire.HelperFixProvider {
		t.Fatalf("a helper that was turned on reads %+v", st)
	}
}

// What stops the helper from answering is named with the thing that fixes it.
func TestHelperStatusNamesTheFix(t *testing.T) {
	startDemo(t, Options{})
	if st, _ := helperCall[wire.HelperStatus](t, wire.OpHelperStatus, wire.Empty{}); !st.Ready || st.Why != "" || st.Fix != "" {
		t.Fatalf("a helper with a model reads %+v", st)
	}
	off := false
	if _, err := helperCall[wire.GateStatus](t, wire.OpGateSet, wire.GateSetArgs{On: &off}); err != nil {
		t.Fatal(err)
	}
	if st, _ := helperCall[wire.HelperStatus](t, wire.OpHelperStatus, wire.Empty{}); st.Ready || st.FixAction != wire.HelperFixGate {
		t.Fatalf("a helper with the Gate off reads %+v", st)
	}
	on := true
	if _, err := helperCall[wire.GateStatus](t, wire.OpGateSet, wire.GateSetArgs{On: &on}); err != nil {
		t.Fatal(err)
	}
	if err := patch(t, wire.SettingHelperModelQuick, "nowhere/none"); err != nil {
		t.Fatal(err)
	}
	if st, _ := helperCall[wire.HelperStatus](t, wire.OpHelperStatus, wire.Empty{}); st.Ready || st.FixAction != wire.HelperFixModel || st.Model != "nowhere/none" {
		t.Fatalf("a helper with a model that cannot answer reads %+v", st)
	}
}

// The settings keep the daemon's bounds, so the page cannot talk past them.
func TestHelperSettingsKeepTheirBounds(t *testing.T) {
	startDemo(t, Options{})
	bad := map[string]any{
		wire.SettingHelperPinsRead:      []string{},
		wire.SettingHelperPinsWrite:     []string{"no-such-action"},
		wire.SettingHelperLanguages:     []string{"a", "b", "c", "d", "e", "f"},
		wire.SettingHelperTTSSpeed:      3.5,
		wire.SettingHelperModelQuick:    "two\nlines",
		wire.SettingHelperDisabledSites: []string{"has\nnewline"},
		"helper.nothing":                true,
	}
	for key, value := range bad {
		if err := patch(t, key, value); wire.CodeOf(err) != wire.CodeInvalid {
			t.Errorf("%s took %v: %v", key, value, err)
		}
	}
	if err := patch(t, wire.SettingHelperDisabledSites, []string{"a.example", "a.example", "b.example"}); err != nil {
		t.Fatal(err)
	}
	got, err := helperCall[wire.SettingsGetResult](t, wire.OpSettingsGet, wire.Empty{})
	if err != nil || !slices.Equal(got.Helper.DisabledSites, []string{"a.example", "b.example"}) {
		t.Fatalf("the sites read %v, %v", got.Helper.DisabledSites, err)
	}
}

// A saved action is kept with its template, and removing it takes its pin.
func TestHelperSavedActionsAndPins(t *testing.T) {
	startDemo(t, Options{})
	saved, err := helperCall[wire.HelperAction](t, wire.OpHelperActionSave, wire.HelperActionSaveArgs{Title: "Soften", Prompt: "Make it softer.", Mode: wire.HelperModeWrite})
	if err != nil || saved.Kind != wire.HelperKindSaved || saved.Prompt == "" || !slices.Contains([]string{saved.Prompt}, saved.Prompt) {
		t.Fatalf("saved %+v, %v", saved, err)
	}
	if err := patch(t, wire.SettingHelperPinsWrite, []string{saved.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := helperCall[wire.Empty](t, wire.OpHelperActionRemove, wire.IDArgs{ID: saved.ID}); err != nil {
		t.Fatal(err)
	}
	got, _ := helperCall[wire.SettingsGetResult](t, wire.OpSettingsGet, wire.Empty{})
	if !slices.Equal(got.Helper.PinsWrite, wire.HelperDefaultPinsWrite) {
		t.Fatalf("the write pins are %v", got.Helper.PinsWrite)
	}
	if _, err := helperCall[wire.Empty](t, wire.OpHelperActionRemove, wire.IDArgs{ID: "translate"}); wire.CodeOf(err) != wire.CodeNotFound {
		t.Fatalf("a built-in action was removed: %v", err)
	}
}

// An answer streams as events on its topic: start, pieces, done; a stopped
// one ends in an error event of code cancelled.
func TestHelperRunStreams(t *testing.T) {
	startDemo(t, Options{Pace: 30 * time.Millisecond})
	events := make(chan wire.HelperEvent, 32)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go dial(t, wire.SideAdmin).Subscribe(ctx, []string{wire.TopicHelper}, func(_ string, data json.RawMessage) {
		var e wire.HelperEvent
		if json.Unmarshal(data, &e) == nil {
			events <- e
		}
	})
	time.Sleep(50 * time.Millisecond)

	started, err := helperCall[wire.HelperRunResult](t, wire.OpHelperRun, wire.HelperRunArgs{Action: wire.HelperActionTranslate, Text: "hola"})
	if err != nil || started.Run == "" || started.Thread == "" {
		t.Fatalf("started %+v, %v", started, err)
	}
	var kinds []string
	var text string
	for e := range events {
		if e.Run != started.Run {
			continue
		}
		kinds = append(kinds, e.Kind)
		if e.Kind == wire.HelperEventDelta {
			text += e.Text
		}
		if e.Kind == wire.HelperEventDone {
			if e.Text != text || e.Model == "" {
				t.Fatalf("done carries %q (streamed %q) from %q", e.Text, text, e.Model)
			}
			break
		}
	}
	if kinds[0] != wire.HelperEventStart || len(kinds) < 3 {
		t.Fatalf("the events were %v", kinds)
	}

	second, _ := helperCall[wire.HelperRunResult](t, wire.OpHelperRun, wire.HelperRunArgs{Action: wire.HelperActionExplain, Text: "hola"})
	if _, err := helperCall[wire.Empty](t, wire.OpHelperCancel, wire.HelperRunRef{Run: second.Run}); err != nil {
		t.Fatal(err)
	}
	for e := range events {
		if e.Run == second.Run && e.Kind == wire.HelperEventError {
			if e.Code != wire.CodeCancelled {
				t.Fatalf("a stopped answer ended with %q", e.Code)
			}
			break
		}
	}
	chat, err := helperCall[wire.HelperContinueResult](t, wire.OpHelperContinue, wire.HelperRunRef{Run: second.Run})
	if err != nil || chat.Chat == "" {
		t.Fatalf("continue gave %+v, %v", chat, err)
	}
}

// A reading goes out sentence by sentence on its topic, and a new one stops
// the one before it.
func TestHelperSpeakReadsSentences(t *testing.T) {
	startDemo(t, Options{Pace: 30 * time.Millisecond})
	events := make(chan wire.HelperSpeakEvent, 32)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go dial(t, wire.SideAdmin).Subscribe(ctx, []string{wire.TopicHelperSpeak}, func(_ string, data json.RawMessage) {
		var e wire.HelperSpeakEvent
		if json.Unmarshal(data, &e) == nil {
			events <- e
		}
	})
	time.Sleep(50 * time.Millisecond)
	first, err := helperCall[wire.HelperSpeakResult](t, wire.OpHelperSpeak, wire.HelperSpeakArgs{Text: "One. Two! Three?"})
	if err != nil {
		t.Fatal(err)
	}
	var spans [][2]int
	for e := range events {
		if e.Run != first.Run {
			continue
		}
		if e.Kind == wire.HelperSpeakSentence {
			spans = append(spans, [2]int{e.Start, e.End})
		}
		if e.Kind == wire.HelperSpeakDone {
			if e.Stopped {
				t.Fatal("a reading that ran to its end says it was stopped")
			}
			break
		}
	}
	if !slices.Equal(spans, [][2]int{{0, 4}, {4, 9}, {9, 16}}) {
		t.Fatalf("the sentences were %v", spans)
	}
	long, _ := helperCall[wire.HelperSpeakResult](t, wire.OpHelperSpeak, wire.HelperSpeakArgs{Text: "A. B. C. D. E. F."})
	if _, err := helperCall[wire.Empty](t, wire.OpHelperSpeakStop, wire.HelperSpeakStopArgs{Run: long.Run}); err != nil {
		t.Fatal(err)
	}
	for e := range events {
		if e.Run == long.Run && e.Kind == wire.HelperSpeakDone {
			if !e.Stopped {
				t.Fatal("a stopped reading does not say so")
			}
			break
		}
	}
}

// A voice file is added by its full path and forgotten, and a cloud engine's
// voices appear once its key is named.
func TestHelperVoices(t *testing.T) {
	startDemo(t, Options{})
	if _, err := helperCall[wire.HelperVoice](t, wire.OpHelperVoiceAdd, wire.HelperVoiceAddArgs{Path: "amy.onnx"}); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("a relative path was taken: %v", err)
	}
	v, err := helperCall[wire.HelperVoice](t, wire.OpHelperVoiceAdd, wire.HelperVoiceAddArgs{Path: "/home/ana/voices/amy.onnx"})
	if err != nil || !v.Local || v.ID != "local:/home/ana/voices/amy.onnx" || !v.Installed {
		t.Fatalf("added %+v, %v", v, err)
	}
	got, _ := helperCall[wire.HelperVoicesResult](t, wire.OpHelperVoices, wire.Empty{})
	if !slices.ContainsFunc(got.Voices, func(x wire.HelperVoice) bool { return x.Engine == wire.HelperEngineElevenLabs }) && got.ElevenLabsKey != "" {
		t.Fatalf("elevenlabs voices without a key: %+v", got)
	}
	if err := patch(t, wire.SettingHelperTTSElevenLabsKey, "ELEVENLABS_API_KEY"); err != nil {
		t.Fatal(err)
	}
	got, _ = helperCall[wire.HelperVoicesResult](t, wire.OpHelperVoices, wire.Empty{})
	if got.ElevenLabsKey != "missing" {
		t.Fatalf("a key Kura does not hold reads %q", got.ElevenLabsKey)
	}
	if _, err := helperCall[wire.Empty](t, wire.OpHelperVoiceRemove, wire.HelperVoiceRemoveArgs{ID: v.ID}); err != nil {
		t.Fatal(err)
	}
	if got, _ = helperCall[wire.HelperVoicesResult](t, wire.OpHelperVoices, wire.Empty{}); len(got.Settings.LocalVoices) != 0 {
		t.Fatalf("the voice stayed: %v", got.Settings.LocalVoices)
	}
}

// A built-in prompt is rewritten and reset as onid does it: a blank one is
// refused, the default itself is a reset, and the menu lists both texts.
func TestHelperPromptsAndRules(t *testing.T) {
	startDemo(t, Options{})
	const own = "Explain it as a patient teacher would. {{content}}"
	a, err := helperCall[wire.HelperAction](t, wire.OpHelperPromptSet, wire.HelperPromptSetArgs{ID: wire.HelperActionExplain, Prompt: "  " + own + "\n"})
	if err != nil || a.Override != own || a.Prompt != own || a.Default == "" || a.Default == own {
		t.Fatalf("a rewrite reads %+v, %v", a, err)
	}
	if _, err := helperCall[wire.HelperAction](t, wire.OpHelperPromptSet, wire.HelperPromptSetArgs{ID: wire.HelperActionExplain, Prompt: " "}); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("a blank prompt was taken: %v", err)
	}
	for _, id := range []string{wire.HelperActionAsk, "saved-1", "nothing"} {
		if _, err := helperCall[wire.HelperAction](t, wire.OpHelperPromptSet, wire.HelperPromptSetArgs{ID: id, Prompt: own}); wire.CodeOf(err) != wire.CodeNotFound {
			t.Errorf("%s took a built-in rewrite: %v", id, err)
		}
	}
	if a, _ = helperCall[wire.HelperAction](t, wire.OpHelperPromptSet, wire.HelperPromptSetArgs{ID: wire.HelperActionExplain, Prompt: a.Default}); a.Override != "" {
		t.Fatalf("the default itself was kept as a rewrite: %+v", a)
	}
	helperCall[wire.HelperAction](t, wire.OpHelperPromptSet, wire.HelperPromptSetArgs{ID: wire.HelperActionExplain, Prompt: own})
	if a, err = helperCall[wire.HelperAction](t, wire.OpHelperPromptReset, wire.HelperPromptResetArgs{ID: wire.HelperActionExplain}); err != nil || a.Override != "" || a.Prompt != a.Default {
		t.Fatalf("a reset reads %+v, %v", a, err)
	}

	if err := patch(t, wire.SettingHelperRules, " Answer in British English.\n"); err != nil {
		t.Fatal(err)
	}
	got, _ := helperCall[wire.SettingsGetResult](t, wire.OpSettingsGet, wire.Empty{})
	if got.Helper.Rules != "Answer in British English." {
		t.Fatalf("the rules read %q", got.Helper.Rules)
	}
	if err := patch(t, wire.SettingHelperRules, string(make([]byte, wire.HelperRulesMax+1))); wire.CodeOf(err) != wire.CodeTooLarge {
		t.Fatalf("rules over the limit were taken: %v", err)
	}
}

// A saved action changed by its id keeps the id, and a built-in id is
// refused there.
func TestHelperSavedActionChangesInPlace(t *testing.T) {
	startDemo(t, Options{})
	a, err := helperCall[wire.HelperAction](t, wire.OpHelperActionSave, wire.HelperActionSaveArgs{ID: "saved-1", Title: "Gist", Prompt: "Give the gist.", Mode: wire.HelperModeRead})
	if err != nil || a.ID != "saved-1" || a.Title != "Gist" {
		t.Fatalf("an in-place change reads %+v, %v", a, err)
	}
	if _, err := helperCall[wire.HelperAction](t, wire.OpHelperActionSave, wire.HelperActionSaveArgs{ID: wire.HelperActionExplain, Title: "x", Prompt: "y", Mode: wire.HelperModeRead}); err == nil {
		t.Fatal("a built-in row was changed as a saved one")
	}
	if _, err := helperCall[wire.HelperAction](t, wire.OpHelperActionSave, wire.HelperActionSaveArgs{ID: "saved-9", Title: "x", Prompt: "y", Mode: wire.HelperModeRead}); wire.CodeOf(err) != wire.CodeNotFound {
		t.Fatalf("an unknown id was taken: %v", err)
	}
}

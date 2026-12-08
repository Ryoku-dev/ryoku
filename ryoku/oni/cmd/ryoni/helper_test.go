package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"ryoku/oni/wire"
)

// Each helper verb sends its one op on the admin side with the arguments
// its words or its stdin say, and prints the result as one line.
func TestHelperVerbs(t *testing.T) {
	action := wire.HelperAction{ID: "saved-1", Title: "Tone", Mode: "both", Kind: "saved", Prompt: "What tone?", Options: []string{}}
	excerpt := wire.HelperExcerpt{ID: "e1", Text: "kept", At: 1}
	builtin := wire.HelperAction{ID: "explain", Title: "Explain", Mode: "read", Kind: "builtin", Prompt: "Explain {{content}} simply.", Default: "Explain it.",
		Override: "Explain {{content}} simply.", Options: []string{}}
	for _, tc := range []verbCase{
		{args: []string{"helper", "status"}, op: wire.OpHelperStatus, want: wire.Empty{}, result: wire.HelperStatus{On: true, Ready: true, Model: "Auto", Browsers: []wire.HelperBrowser{}}},
		{args: []string{"helper", "actions"}, op: wire.OpHelperActions, want: wire.Empty{}, result: wire.HelperActionsResult{Actions: []wire.HelperAction{action}}},
		{args: []string{"helper", "action", "save"}, stdin: `{"title":"Tone","prompt":"What tone?","mode":"both"}`, op: wire.OpHelperActionSave,
			want: wire.HelperActionSaveArgs{Title: "Tone", Prompt: "What tone?", Mode: "both"}, result: action},
		{args: []string{"helper", "action", "remove", "saved-1"}, op: wire.OpHelperActionRemove, want: wire.IDArgs{ID: "saved-1"}, result: wire.Empty{}},
		{args: []string{"helper", "prompt", "explain", "set"}, stdin: "Explain {{content}} simply.\n", op: wire.OpHelperPromptSet,
			want: wire.HelperPromptSetArgs{ID: "explain", Prompt: "Explain {{content}} simply.\n"}, result: builtin},
		{args: []string{"helper", "prompt", "explain", "reset"}, op: wire.OpHelperPromptReset, want: wire.HelperPromptResetArgs{ID: "explain"}, result: builtin},
		{args: []string{"helper", "cancel", "r1"}, op: wire.OpHelperCancel, want: wire.HelperRunRef{Run: "r1"}, result: wire.Empty{}},
		{args: []string{"helper", "continue", "r1", "--no-open"}, op: wire.OpHelperContinue, want: wire.HelperRunRef{Run: "r1"}, result: wire.HelperContinueResult{Chat: "ask-1"}},
		{args: []string{"helper", "keep"}, stdin: `{"text":"kept","source":{"app":"kitty"}}`, op: wire.OpHelperKeep,
			want: wire.HelperKeepArgs{Text: "kept", Source: wire.HelperSource{App: "kitty"}}, result: excerpt},
		{args: []string{"helper", "excerpts"}, op: wire.OpHelperExcerpts, want: wire.Empty{}, result: wire.HelperExcerptsResult{Excerpts: []wire.HelperExcerpt{excerpt}}},
		{args: []string{"helper", "excerpt", "remove", "e1"}, op: wire.OpHelperExcerptRemove, want: wire.IDArgs{ID: "e1"}, result: wire.Empty{}},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			isolate(t)
			f := newFakeOni(t, answer(map[string]any{tc.op: tc.result}))
			code, stdout, stderr := ryoni(t, tc.stdin, tc.args...)
			if code != 0 {
				t.Fatalf("exit %d, stderr %q", code, stderr)
			}
			seen := f.seen()
			if len(seen) != 1 || seen[0].side != wire.SideAdmin || seen[0].req.Op != tc.op || !sameJSON(t, seen[0].req.Args, tc.want) {
				t.Fatalf("sent %+v", seen)
			}
			want, _ := json.Marshal(tc.result)
			if strings.TrimSuffix(stdout, "\n") != string(want) {
				t.Fatalf("printed %q, want %s", stdout, want)
			}
		})
	}
}

func TestHelperContinueOpensTheApp(t *testing.T) {
	isolate(t)
	newFakeOni(t, answer(map[string]any{wire.OpHelperContinue: wire.HelperContinueResult{Chat: "ask-9"}}))
	var opened string
	old := openAppOn
	openAppOn = func(chat string) error { opened = chat; return nil }
	t.Cleanup(func() { openAppOn = old })
	if code, _, stderr := ryoni(t, "", "helper", "continue", "r1"); code != 0 || opened != "ask-9" {
		t.Fatalf("exit %d, opened %q, stderr %q", code, opened, stderr)
	}
}

// helper run prints every event as a JSON line and exits 0 when the run
// answered, 3 when it was stopped and 1 with the sentence when it failed.
func TestHelperRunStreamsEventsAndExits(t *testing.T) {
	for _, tc := range []struct {
		name   string
		last   wire.HelperEvent
		code   int
		stderr string
	}{
		{"done", wire.HelperEvent{Kind: wire.HelperEventDone, Text: "Bonjour"}, 0, ""},
		{"cancelled", wire.HelperEvent{Kind: wire.HelperEventError, Error: "Stopped.", Code: wire.CodeCancelled}, 3, ""},
		{"failed", wire.HelperEvent{Kind: wire.HelperEventError, Error: "The Gate is off.", Code: wire.CodeUnavailable}, 1, "ryoni: The Gate is off.\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			isolate(t)
			events := []wire.HelperEvent{{Kind: wire.HelperEventStart, Model: "Auto"}, {Kind: wire.HelperEventDelta, Text: "Bon"}, tc.last}
			f := newFakeOni(t, func(_ wire.Side, req *wire.Request, c *wire.Conn) (any, error) {
				for _, ev := range events {
					ev.Run, ev.Thread = "r1", "t1"
					m, _ := wire.NewEvent(req.ID, wire.TopicHelper, ev)
					if err := c.WriteMessage(m); err != nil {
						return nil, err
					}
				}
				return wire.HelperRunResult{Run: "r1", Thread: "t1"}, nil
			})
			code, stdout, stderr := ryoni(t, `{"action":"translate","text":"Hello","language":"French"}`, "helper", "run")
			if code != tc.code || stderr != tc.stderr {
				t.Fatalf("exit %d, stderr %q", code, stderr)
			}
			lines := strings.Split(strings.TrimSuffix(stdout, "\n"), "\n")
			if len(lines) != 3 || !strings.Contains(lines[0], `"kind":"start"`) || !strings.Contains(lines[0], `"run":"r1"`) {
				t.Fatalf("printed %q", stdout)
			}
			want := wire.HelperRunArgs{Action: "translate", Text: "Hello", Language: "French", Wait: true}
			if got := f.seen()[0]; got.req.Op != wire.OpHelperRun || !sameJSON(t, got.req.Args, want) {
				t.Fatalf("sent %s %s", got.req.Op, got.req.Args)
			}
		})
	}
}

func TestHelperVerbsRefuseWhatTheyDoNotTake(t *testing.T) {
	isolate(t)
	for _, args := range [][]string{
		{"helper"}, {"helper", "nope"}, {"helper", "status", "x"}, {"helper", "cancel"},
		{"helper", "continue"}, {"helper", "continue", "a", "b"}, {"helper", "action", "save", "x"},
	} {
		if code, _, stderr := ryoni(t, "", args...); code == 0 || !strings.Contains(stderr, "Usage: ryoni helper") {
			t.Errorf("%v: exit %d, stderr %q", args, code, stderr)
		}
	}
	if code, _, stderr := ryoni(t, `{"text":"x","nope":1}`, "helper", "run"); code == 0 || !strings.Contains(stderr, "one JSON object") {
		t.Errorf("an unknown field: exit %d, stderr %q", code, stderr)
	}
}

func TestHelperModelList(t *testing.T) {
	routes := []wire.Route{{ID: "auto", Name: "Auto"}, {ID: "fast", Name: "Fast"}}
	models := []wire.Model{
		{ID: "a/big", Provider: "a", ProviderName: "Alpha Cloud", Name: "big", DisplayName: "Big One Extended Reasoning Preview", Class: "strong", Available: true, Tools: true},
		{ID: "a/mid", Provider: "a", ProviderName: "Alpha Cloud", Name: "Mid", Class: "standard", Available: true, Vision: true, Tools: true, ToolsKnown: true},
		{ID: "b/mid", Provider: "b", Name: "Mid", Class: "", Available: true},
		{ID: "a/tiny", Provider: "a", ProviderName: "Alpha Cloud", Name: "Tiny", Class: "light", Available: true, Local: true},
		{ID: "a/off", Name: "Off", Class: "light"},
	}
	got := helperModelList(routes, models, "a/tiny", "oni/auto", "gone/old-model", "oni/fast", "a/tiny")
	var rows []string
	for _, m := range got {
		rows = append(rows, fmt.Sprintf("%s:%s:%s:%s:v%t:t%t:l%t", m.Group, m.Name, m.Provider, m.Note, m.Vision, m.Tools, m.Local))
	}
	exp := []string{
		"auto:Auto:Oni:Picks a model for each question:vfalse:tfalse:lfalse",
		"chosen:Tiny:Alpha Cloud::vfalse:tfalse:ltrue",
		"chosen:old-model:::vfalse:tfalse:lfalse",
		"chosen:Fast:Oni::vfalse:tfalse:lfalse",
		"standard:Mid:Alpha Cloud::vtrue:ttrue:lfalse",
		"standard:Mid:b::vfalse:tfalse:lfalse",
		"strong:Big One Extended Reasoning Preview:Alpha Cloud::vfalse:tfalse:lfalse",
	}
	if strings.Join(rows, "|") != strings.Join(exp, "|") {
		t.Fatalf("rows %q, want %q", rows, exp)
	}
}

// helper rules set and clear patch oni.helper.rules with stdin or nothing;
// show prints the rules as they are.
func TestHelperRulesVerb(t *testing.T) {
	isolate(t)
	got := wire.SettingsGetResult{Helper: wire.HelperSettings{Rules: "- Be brief."}}
	f := newFakeOni(t, answer(map[string]any{wire.OpSettingsGet: got, wire.OpSettingsPatch: got}))
	if code, _, stderr := ryoni(t, "- Be brief.\n", "helper", "rules", "set"); code != 0 {
		t.Fatalf("set: exit %d, %q", code, stderr)
	}
	if code, _, stderr := ryoni(t, "", "helper", "rules", "clear"); code != 0 {
		t.Fatalf("clear: exit %d, %q", code, stderr)
	}
	code, stdout, _ := ryoni(t, "", "helper", "rules")
	if code != 0 || stdout != "- Be brief.\n" {
		t.Fatalf("show: exit %d, %q", code, stdout)
	}
	seen := f.seen()
	if len(seen) != 3 || seen[0].req.Op != wire.OpSettingsPatch || seen[1].req.Op != wire.OpSettingsPatch ||
		!sameJSON(t, seen[0].req.Args, wire.SettingsPatchArgs{Key: wire.SettingHelperRules, Value: json.RawMessage(`"- Be brief.\n"`)}) ||
		!sameJSON(t, seen[1].req.Args, wire.SettingsPatchArgs{Key: wire.SettingHelperRules, Value: json.RawMessage(`""`)}) {
		t.Fatalf("sent %+v", seen)
	}
	if code, _, _ := ryoni(t, strings.Repeat("a", wire.HelperRulesMax+1), "helper", "rules", "set"); code == 0 {
		t.Fatal("rules over 4 KB were sent")
	}
}

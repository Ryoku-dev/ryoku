package control

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"ryoku/oni/wire"
)

func TestHelperSettingsAreChecked(t *testing.T) {
	cases := []struct {
		key, raw string
		want     any
		ok       bool
	}{
		{wire.SettingHelperOn, `true`, true, true},
		{wire.SettingHelperOn, `"yes"`, nil, false},
		{wire.SettingHelperModelQuick, `"script/m1"`, "script/m1", true},
		{wire.SettingHelperModelQuick, `""`, "", true},
		{wire.SettingHelperModelAsk, `"a b"`, nil, false},
		{wire.SettingHelperPinsRead, `[" explain ","translate","explain"]`, []string{"explain", "translate"}, true},
		{wire.SettingHelperPinsRead, `["a","b","c","d","e","f","g","h","i"]`, nil, false},
		{wire.SettingHelperLanguages, `["French","German","Spanish","Italian","Dutch","Greek"]`, nil, false},
		{wire.SettingHelperDisabledSites, `["Example.COM"]`, []string{"example.com"}, true},
		{wire.SettingHelperDisabledApps, `["kitty",""]`, nil, false},
		{wire.SettingHelperRules, `"  - Be brief.\n"`, "- Be brief.", true},
		{wire.SettingHelperRules, `""`, "", true},
		{wire.SettingHelperRules, `"` + strings.Repeat("a", 4097) + `"`, nil, false},
		{wire.SettingHelperRules, `["no"]`, nil, false},
		{wire.SettingHelperPromptsPrefix + "explain", `"Explain {{content}} like a pirate."`, "Explain {{content}} like a pirate.", true},
		{wire.SettingHelperPromptsPrefix + "explain", `""`, nil, false},
		{wire.SettingHelperPromptsPrefix + "nope", `"x"`, nil, false},
		{wire.SettingHelperPromptsPrefix + "ask", `"x"`, nil, false},
	}
	for _, c := range cases {
		v, handled, err := helperSetting(c.key, json.RawMessage(c.raw))
		if !handled {
			t.Fatalf("%s is not handled", c.key)
		}
		if (err == nil) != c.ok || (c.ok && !reflect.DeepEqual(v, c.want)) {
			t.Errorf("%s = %s: got %#v, %v", c.key, c.raw, v, err)
		}
	}
	if _, handled, _ := helperSetting("helper.nope", json.RawMessage(`1`)); handled {
		t.Fatal("an unknown helper key was taken")
	}
}

func TestHelperBrowsersReadTheHostReport(t *testing.T) {
	out := []byte(`{"browsers":[{"id":"firefox","name":"Firefox","installed":true,"connected":false,"auto":true,"manual":"/usr/share/ryoku/browser/dist/firefox/manifest.json",` +
		`"state":"installed","reason":"Firefox has the extension but has not started it yet.","next":"Restart Firefox."},{"name":"no id"}],"package":{"crx":true}}`)
	got := parseHelperBrowsers(out)
	want := []wire.HelperBrowser{{ID: "firefox", Name: "Firefox", Installed: true, Manual: "/usr/share/ryoku/browser/dist/firefox/manifest.json",
		State: wire.HelperBrowserInstalled, Reason: "Firefox has the extension but has not started it yet.", Next: "Restart Firefox."}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
	if parseHelperBrowsers([]byte("not json")) != nil {
		t.Fatal("a broken report gave browsers")
	}
}

// A built-in prompt is rewritten and reset through the admin side, the menu
// shows the rewrite at once, and the rules setting is kept trimmed.
func TestHelperPromptsAndRulesThroughTheAdminSide(t *testing.T) {
	home(t, nil)
	start(t, nil)
	admin := dial(t, wire.SideAdmin)
	var a wire.HelperAction
	if err := do(t, admin, wire.OpHelperPromptSet, wire.HelperPromptSetArgs{ID: wire.HelperActionExplain, Prompt: " Explain {{content}} to a child. "}, &a); err != nil {
		t.Fatal(err)
	}
	if a.Override != "Explain {{content}} to a child." || a.Prompt != a.Override || a.Default == "" || a.Default == a.Override {
		t.Fatalf("set %+v", a)
	}
	var menu wire.HelperActionsResult
	if err := do(t, admin, wire.OpHelperActions, wire.Empty{}, &menu); err != nil {
		t.Fatal(err)
	}
	if i := slices.IndexFunc(menu.Actions, func(r wire.HelperAction) bool { return r.ID == wire.HelperActionExplain }); i < 0 || menu.Actions[i].Override != a.Override {
		t.Fatalf("the menu does not show the rewrite: %+v", menu.Actions)
	}
	if err := do(t, admin, wire.OpHelperPromptReset, wire.HelperPromptResetArgs{ID: wire.HelperActionExplain}, &a); err != nil {
		t.Fatal(err)
	}
	if a.Override != "" || a.Prompt != a.Default {
		t.Fatalf("reset %+v", a)
	}
	if err := do(t, admin, wire.OpHelperActions, wire.Empty{}, &menu); err != nil {
		t.Fatal(err)
	}
	for _, r := range menu.Actions {
		if r.Override != "" {
			t.Fatalf("a rewrite is left after the reset: %+v", r)
		}
	}
	wantCode(t, do(t, admin, wire.OpHelperPromptSet, wire.HelperPromptSetArgs{ID: wire.HelperActionExplain, Prompt: strings.Repeat("a", wire.HelperPromptMax+1)}, nil), wire.CodeTooLarge)
	wantCode(t, do(t, admin, wire.OpHelperPromptReset, wire.HelperPromptResetArgs{ID: "nope"}, nil), wire.CodeNotFound)

	var got wire.SettingsGetResult
	if err := do(t, admin, wire.OpSettingsPatch, wire.SettingsPatchArgs{Key: wire.SettingHelperRules, Value: json.RawMessage(`"\n- Be brief.\n"`)}, &got); err != nil {
		t.Fatal(err)
	}
	if got.Helper.Rules != "- Be brief." {
		t.Fatalf("rules %q", got.Helper.Rules)
	}
	big, _ := json.Marshal(strings.Repeat("a", wire.HelperRulesMax+1))
	wantCode(t, do(t, admin, wire.OpSettingsPatch, wire.SettingsPatchArgs{Key: wire.SettingHelperRules, Value: big}, nil), wire.CodeTooLarge)
}

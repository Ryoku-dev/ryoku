package control

import (
	"encoding/json"
	"reflect"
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
	out := []byte(`{"browsers":[{"id":"firefox","name":"Firefox","installed":true,"connected":false,"auto":true,"manual":"/usr/share/ryoku/browser/dist/firefox/manifest.json"},{"name":"no id"}],"package":{"crx":true}}`)
	got := parseHelperBrowsers(out)
	want := []wire.HelperBrowser{{ID: "firefox", Name: "Firefox", Installed: true, Manual: "/usr/share/ryoku/browser/dist/firefox/manifest.json"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
	if parseHelperBrowsers([]byte("not json")) != nil {
		t.Fatal("a broken report gave browsers")
	}
}

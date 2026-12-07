package settings

import (
	"reflect"
	"testing"
)

// oni.helper is off with Auto models and the default pins until the file
// says otherwise, and a wrongly typed key keeps its default; a patch
// writes the nested keys the shell reads.
func TestHelperSettingsReadAndPatch(t *testing.T) {
	path := isolate(t)
	got, _ := Read()
	if got.Helper.On || got.Helper.ModelQuick != "" || !got.Helper.BrowserAuto || len(got.Helper.PinsRead) != 3 || got.Helper.Languages == nil {
		t.Fatalf("defaults: %+v", got.Helper)
	}
	write(t, path, `{"oni":{"helper":{"on":true,"model":{"quick":" script/m1 ","ask":7},"browserAuto":false,"pins":{"read":["explain"],"write":null},"languages":["French"],"disabledSites":"x","tts":{"voice":"v"}}}}`)
	got, err := Read()
	if err != nil {
		t.Fatal(err)
	}
	want := helperDefaults()
	want.On, want.ModelQuick, want.BrowserAuto = true, "script/m1", false
	want.PinsRead, want.Languages = []string{"explain"}, []string{"French"}
	want.DisabledSites, want.DisabledApps = []string{}, []string{}
	if !reflect.DeepEqual(got.Helper, want) {
		t.Fatalf("Read = %+v\nwant  %+v", got.Helper, want)
	}
	if err := Patch("helper.model.ask", "script/m2"); err != nil {
		t.Fatal(err)
	}
	if err := Patch("helper.pins.write", []string{"grammar"}); err != nil {
		t.Fatal(err)
	}
	got, _ = Read()
	if got.Helper.ModelAsk != "script/m2" || !reflect.DeepEqual(got.Helper.PinsWrite, []string{"grammar"}) || got.Helper.ModelQuick != "script/m1" {
		t.Fatalf("after patch: %+v", got.Helper)
	}
	file := load(t, path)
	tts := file["oni"].(map[string]any)["helper"].(map[string]any)["tts"].(map[string]any)
	if tts["voice"] != "v" {
		t.Fatalf("a patch lost oni.helper.tts: %v", file)
	}
}

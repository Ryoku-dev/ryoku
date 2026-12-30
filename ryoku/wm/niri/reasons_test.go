package main

import (
	"encoding/json"
	"testing"
)

// #1290: Settings finds a reason in the catalogue by its whole English text, so
// a sentence built around a value stays English. These are fixed sentences.
func TestReasonsAreSentencesTheCatalogueKnows(t *testing.T) {
	var got []string
	for _, u := range unhonoredAppOverrides(json.RawMessage(`[{"shadow":"off","dim":"off","anim":"off","opaque":"on"}]`)) {
		got = append(got, u.Reason)
	}
	_, workspace := customAction(Keybind{Action: "workspace", Value: "three"})
	got = append(got, workspace)
	want := []string{
		"Niri can't turn off the shadow for one app.",
		"Niri can't turn off dimming for one app.",
		"Niri can't turn off animations for one app.",
		"Niri can't set full opacity for one app.",
		"Niri needs a workspace number here.",
	}
	if a, b := jsonOf(got), jsonOf(want); a != b {
		t.Fatalf("reasons = %s, want %s", a, b)
	}
}

func jsonOf(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

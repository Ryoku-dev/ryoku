package responses

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestRewriteChangesOnlyModelAndToolText(t *testing.T) {
	raw := []byte(`{"zeta":1,"model":"oni/auto","input":[` +
		`{"type":"message","role":"user","content":"keep <b>me</b>"},` +
		`{"type":"function_call_output","call_id":"c1","output":"long output","extra_field":true},` +
		`{"type":"custom_tool_call_output","call_id":"c2","output":[{"type":"input_text","text":"patched"},{"type":"input_image","image_url":"data:image/png;base64,AA=="}]},` +
		`{"type":"function_call","call_id":"c1","name":"f","arguments":"{\"output\":\"not a result\"}"}` +
		`],"future":{"nested":[1,{"a":null}]},"alpha":"z"}`)
	got, err := New().Rewrite(raw, "gpt-5.5", strings.ToUpper)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"zeta":1,"model":"gpt-5.5","input":[` +
		`{"type":"message","role":"user","content":"keep <b>me</b>"},` +
		`{"type":"function_call_output","call_id":"c1","output":"LONG OUTPUT","extra_field":true},` +
		`{"type":"custom_tool_call_output","call_id":"c2","output":[{"type":"input_text","text":"PATCHED"},{"type":"input_image","image_url":"data:image/png;base64,AA=="}]},` +
		`{"type":"function_call","call_id":"c1","name":"f","arguments":"{\"output\":\"not a result\"}"}` +
		`],"future":{"nested":[1,{"a":null}]},"alpha":"z"}`
	if string(got) != want {
		t.Fatalf("\n got %s\nwant %s", got, want)
	}

	untouched, err := New().Rewrite(raw, "gpt-5.5", nil)
	if err != nil {
		t.Fatal(err)
	}
	var a, b map[string]any
	json.Unmarshal(raw, &a)
	json.Unmarshal(untouched, &b)
	a["model"] = "gpt-5.5"
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("a nil tool changed more than the model: %s", untouched)
	}
}

func TestRewriteCodexFixtureKeepsEverythingElse(t *testing.T) {
	raw := fixture(t, "codex-tool-output.json")
	got, err := New().Rewrite(raw, "other-model", func(s string) string { return "[saved]" })
	if err != nil {
		t.Fatal(err)
	}
	var a, b map[string]any
	if json.Unmarshal(raw, &a) != nil || json.Unmarshal(got, &b) != nil {
		t.Fatal("not JSON")
	}
	if b["model"] != "other-model" {
		t.Fatalf("model %v", b["model"])
	}
	items := b["input"].([]any)
	last := items[len(items)-1].(map[string]any)
	if last["output"] != "[saved]" {
		t.Fatalf("tool output %v", last["output"])
	}
	a["model"] = "other-model"
	a["input"].([]any)[len(items)-1].(map[string]any)["output"] = "[saved]"
	if !reflect.DeepEqual(a, b) {
		t.Fatal("rewrite changed something besides the model and the tool output")
	}
	if !bytes.HasPrefix(got, []byte(`{"model":"other-model","instructions":`)) {
		t.Fatal("key order changed")
	}
}

func TestRewriteRefusesNonObjects(t *testing.T) {
	for _, raw := range []string{`[1]`, `{"model":`, `"text"`, `{"a":1} {"b":2}`} {
		if _, err := New().Rewrite([]byte(raw), "m", nil); err == nil {
			t.Errorf("Rewrite accepted %s", raw)
		}
	}
}

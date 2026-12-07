package anthropic

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestRewriteChangesOnlyModelAndToolResults(t *testing.T) {
	raw := []byte(`{
  "model" : "claude-opus-5-5",
  "zeta_future": {"keep": [1, 2.50, "x<y"]},
  "tools": [{"type": "web_search_20250305", "name": "web_search"}],
  "messages": [
    {"role": "user", "content": "plain user text"},
    {"role": "assistant", "content": [{"type": "tool_use", "id": "a", "name": "Read", "input": {"p": "x"}}]},
    {"role": "user", "content": [
      {"content": "raw output", "type": "tool_result", "tool_use_id": "a", "cache_control": {"type": "ephemeral"}},
      {"type": "tool_result", "tool_use_id": "b", "content": [{"type": "text", "text": "first"}, {"type": "image", "source": {"type": "base64", "media_type": "image/png", "data": "AA=="}}, {"type": "text", "text": "second"}]},
      {"type": "text", "text": "not a tool result"}
    ]}
  ],
  "stream": false
}`)
	got, err := Codec{}.Rewrite(raw, "kimi-k3", strings.ToUpper)
	if err != nil {
		t.Fatal(err)
	}
	want := raw
	for _, r := range [][2]string{
		{`"claude-opus-5-5"`, `"kimi-k3"`},
		{`"raw output"`, `"RAW OUTPUT"`},
		{`"first"`, `"FIRST"`},
		{`"second"`, `"SECOND"`},
	} {
		want = bytes.Replace(want, []byte(r[0]), []byte(r[1]), 1)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("rewritten body\n%s\nwant\n%s", got, want)
	}
}

func TestRewriteWithoutChangesIsByteIdentical(t *testing.T) {
	for _, name := range []string{"claude-text.json", "claude-tool-result.json", "claude-thinking-replay.json"} {
		raw := fixture(t, name)
		var model struct{ Model string }
		json.Unmarshal(raw, &model)
		got, err := Codec{}.Rewrite(raw, model.Model, func(s string) string { return s })
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, raw) {
			t.Errorf("%s: identity rewrite changed the body", name)
		}
	}
}

func TestRewriteKeepsMeaning(t *testing.T) {
	raw := fixture(t, "claude-tool-result.json")
	got, err := Codec{}.Rewrite(raw, "other", func(s string) string { return "[saved]" })
	if err != nil {
		t.Fatal(err)
	}
	var a, b map[string]any
	json.Unmarshal(raw, &a)
	json.Unmarshal(got, &b)
	a["model"] = "other"
	msgs := a["messages"].([]any)
	last := msgs[len(msgs)-1].(map[string]any)["content"].([]any)
	last[0].(map[string]any)["content"] = "[saved]"
	if !reflect.DeepEqual(a, b) {
		t.Fatal("rewrite changed more than the model and the tool result")
	}
}

func TestRewriteRefusesBrokenBodies(t *testing.T) {
	for _, body := range []string{`{"model":"a"`, `[]`, ``, "{\"model\":\"\xff\"}"} {
		if _, err := (Codec{}).Rewrite([]byte(body), "m", nil); err == nil {
			t.Errorf("%q: rewritten", body)
		}
	}
}

package chat

import (
	"strings"
	"testing"
)

func TestRewriteChangesOnlyTheModelAndToolResults(t *testing.T) {
	const body = `{"z_first":1, "model" : "oni/auto","messages":[
		{"role":"user","content":"keep  me","x":{"y":[1, 2]}},
		{"role":"tool","tool_call_id":"a","content":"RESULT one","extra":true},
		{"role":"tool","tool_call_id":"b","content":[{"type":"text","text":"RESULT two","cache_control":{"type":"ephemeral"}},{"type":"image_url","image_url":{"url":"data:image/png;base64,aGk="}}]},
		{"role":"assistant","content":"RESULT not a tool"}
	],"vendor":{"a":"b"}}`
	got, err := testCodec().Rewrite([]byte(body), "provider/model", func(text string) string {
		return strings.ReplaceAll(text, "RESULT", "saved")
	})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"z_first":1,"model":"provider/model","messages":[{"role":"user","content":"keep  me","x":{"y":[1, 2]}},{"role":"tool","tool_call_id":"a","content":"saved one","extra":true},{"role":"tool","tool_call_id":"b","content":[{"type":"text","text":"saved two","cache_control":{"type":"ephemeral"}},{"type":"image_url","image_url":{"url":"data:image/png;base64,aGk="}}]},{"role":"assistant","content":"RESULT not a tool"}],"vendor":{"a":"b"}}`
	if string(got) != want {
		t.Fatalf("rewrite =\n%s\nwant\n%s", got, want)
	}

	untouched, err := testCodec().Rewrite([]byte(body), "m", nil)
	if err != nil || !strings.Contains(string(untouched), `"content":"RESULT one"`) || !strings.Contains(string(untouched), `"model":"m"`) {
		t.Fatalf("rewrite without a tool function = %s, %v", untouched, err)
	}
}

func TestRewriteRefusesWhatIsNotAnObject(t *testing.T) {
	for _, body := range []string{`[1]`, `{"model":`, `"text"`, `{} {}`} {
		if _, err := testCodec().Rewrite([]byte(body), "m", nil); err == nil {
			t.Errorf("%s was rewritten", body)
		}
	}
}

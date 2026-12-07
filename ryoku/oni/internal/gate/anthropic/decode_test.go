package anthropic

import (
	"encoding/json"
	"net/http"
	"os"
	"reflect"
	"strings"
	"testing"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
)

func fixture(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func mustDecode(t *testing.T, body string) *proto.Inbound {
	t.Helper()
	in, p := Codec{}.Decode(http.Header{}, []byte(body))
	if p != nil {
		t.Fatalf("decode: %s", p.Message)
	}
	return in
}

func TestDecodeClaudeTextTurn(t *testing.T) {
	body := fixture(t, "claude-text.json")
	h := http.Header{"Anthropic-Beta": {"claude-code-20250219"}, "Anthropic-Version": {"2023-06-01"}}
	in, p := Codec{}.Decode(h, body)
	if p != nil {
		t.Fatal(p.Message)
	}
	req := in.Request
	if in.Model != "claude-opus-5-5" || req.Model != in.Model || !in.Stream {
		t.Fatalf("model %q stream %v", in.Model, in.Stream)
	}
	if req.MaxTokens != 128000 || req.Reasoning != llm.EffortMedium {
		t.Errorf("max_tokens %d reasoning %q", req.MaxTokens, req.Reasoning)
	}
	if !strings.Contains(in.Conversation, `"session_id":"session-1"`) || req.User != in.Conversation {
		t.Errorf("conversation %q", in.Conversation)
	}
	if len(req.Tools) != 3 || req.Tools[0].Name != "Bash" || !json.Valid(req.Tools[0].Parameters) {
		t.Errorf("tools %d", len(req.Tools))
	}
	var roles []llm.Role
	for _, m := range req.Messages {
		roles = append(roles, m.Role)
	}
	want := []llm.Role{llm.RoleSystem, llm.RoleSystem, llm.RoleUser, llm.RoleSystem}
	if !reflect.DeepEqual(roles, want) {
		t.Fatalf("roles %v, want %v", roles, want)
	}
	if !req.Messages[0].Cache || req.Messages[0].Content != "Header text.\nIdentity text." {
		t.Errorf("first system message %q cache %v", req.Messages[0].Content, req.Messages[0].Cache)
	}
	if !strings.HasSuffix(req.Messages[2].Content, "\nSay hi") {
		t.Errorf("user text %q", req.Messages[2].Content)
	}
	if !req.Messages[3].Cache || req.Messages[3].Content != "Environment text." {
		t.Errorf("in-conversation system message lost its place or cache mark")
	}
	if _, ok := req.Extra["anthropic.context_management"]; !ok {
		t.Errorf("context_management not kept in Extra: %v", req.Extra)
	}
	if req.Origin == nil || req.Origin.Protocol != "anthropic" || string(req.Origin.Raw) != string(body) || http.Header(req.Origin.Header).Get("Anthropic-Beta") != "claude-code-20250219" {
		t.Errorf("origin not kept")
	}
	if len(in.Native) != 0 || len(in.Lossy) != 0 {
		t.Errorf("native %q lossy %q", in.Native, in.Lossy)
	}
}

func TestDecodeClaudeToolTurns(t *testing.T) {
	in, p := Codec{}.Decode(http.Header{}, fixture(t, "claude-thinking-replay.json"))
	if p != nil {
		t.Fatal(p.Message)
	}
	msgs := in.Request.Messages
	asst, tool := msgs[len(msgs)-2], msgs[len(msgs)-1]
	wantAsst := llm.Message{
		Role: llm.RoleAssistant, Content: "Reading it.",
		Thinking:  []llm.Thinking{{Text: "thinking about it", Signature: "c2lnbmF0dXJlLWZyb20tdGVzdA=="}},
		ToolCalls: []llm.ToolCall{{ID: "call_1", Name: "Read", Arguments: `{"file_path":"/home/user/work/a.txt"}`}},
	}
	if !reflect.DeepEqual(asst, wantAsst) {
		t.Errorf("assistant %+v", asst)
	}
	wantTool := llm.Message{Role: llm.RoleTool, Content: "1\thello\n2\t", ToolCallID: "call_1", Name: "Read", Cache: true}
	if !reflect.DeepEqual(tool, wantTool) {
		t.Errorf("tool %+v", tool)
	}
}

func TestDecodeContent(t *testing.T) {
	const png = "iVBORw0KGgo="
	in := mustDecode(t, `{"model":"m","max_tokens":10,"messages":[
		{"role":"user","content":[
			{"type":"image","source":{"type":"base64","media_type":"image/png","data":"`+png+`"}},
			{"type":"text","text":"what is this"},
			{"type":"image","source":{"type":"url","url":"https://example.com/a.png"}},
			{"type":"document","title":"notes","source":{"type":"text","media_type":"text/plain","data":"line one"}},
			{"type":"document","source":{"type":"base64","media_type":"application/pdf","data":"JVBERi0="}}]},
		{"role":"assistant","content":[
			{"type":"thinking","thinking":"a","signature":"s1"},
			{"type":"text","text":"Let me"},
			{"type":"text","text":" look."},
			{"type":"tool_use","id":"t1","name":"look","input":{"x": 1}},
			{"type":"thinking","thinking":"b","signature":"s2"},
			{"type":"redacted_thinking","data":"sealed"},
			{"type":"tool_use","id":"t2","name":"look","input":{}},
			{"type":"text","text":"done"}]},
		{"role":"user","content":[
			{"type":"tool_result","tool_use_id":"t1","is_error":true,"content":"boom"},
			{"type":"tool_result","tool_use_id":"t2","content":[{"type":"text","text":"shot"},{"type":"image","source":{"type":"base64","media_type":"image/jpeg","data":"`+png+`"}}]},
			{"type":"text","text":"go on","cache_control":{"type":"ephemeral"}}]}]}`)
	img := llm.Image{Mime: "image/png", Data: []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}}
	want := []llm.Message{
		{Role: llm.RoleUser, Images: []llm.Image{img}, Content: "what is this\n[image left out: it is linked by URL and the answering model cannot fetch it]\nDocument: notes\nline one\n[attached document left out: the answering model cannot read it]"},
		{Role: llm.RoleAssistant, Content: "Let me look.", Thinking: []llm.Thinking{{Text: "a", Signature: "s1"}}, ToolCalls: []llm.ToolCall{{ID: "t1", Name: "look", Arguments: `{"x":1}`}}},
		{Role: llm.RoleAssistant, Thinking: []llm.Thinking{{Text: "b", Signature: "s2"}, {Redacted: []byte("sealed")}}, ToolCalls: []llm.ToolCall{{ID: "t2", Name: "look", Arguments: `{}`}}},
		{Role: llm.RoleAssistant, Content: "done"},
		{Role: llm.RoleTool, Content: "boom", ToolCallID: "t1", Name: "look", IsError: true},
		{Role: llm.RoleTool, Content: "shot", Images: []llm.Image{{Mime: "image/jpeg", Data: img.Data}}, ToolCallID: "t2", Name: "look"},
		{Role: llm.RoleUser, Content: "go on", Cache: true},
	}
	if !reflect.DeepEqual(in.Request.Messages, want) {
		got, _ := json.MarshalIndent(in.Request.Messages, "", " ")
		t.Fatalf("messages:\n%s", got)
	}
	if len(in.Lossy) != 2 || len(in.Native) != 0 {
		t.Errorf("lossy %q native %q", in.Lossy, in.Native)
	}
}

func TestDecodeNativeOnly(t *testing.T) {
	in := mustDecode(t, `{"model":"m","container":"container_011","messages":[{"role":"user","content":[
		{"type":"document","source":{"type":"file","file_id":"file_01"}},{"type":"text","text":"summarise"}]}]}`)
	if len(in.Native) != 2 {
		t.Errorf("native %q", in.Native)
	}
	if !strings.Contains(in.Request.Messages[0].Content, "[attached document left out") {
		t.Errorf("no placeholder: %q", in.Request.Messages[0].Content)
	}
}

func TestDecodeToolsAndSettings(t *testing.T) {
	in := mustDecode(t, `{"model":"m","max_tokens":4000,"temperature":0.3,"top_p":0.9,"top_k":40,"stop_sequences":["END"],
		"service_tier":"auto","some_new_field":{"a":1},
		"tools":[{"name":"get","description":"d","input_schema":{"type":"object","properties":{"q":{"type":"string"}}}},
			{"type":"web_search_20250305","name":"web_search","max_uses":5},
			{"type":"custom","name":"other","input_schema":{"type":"object"},"defer_loading":true}],
		"tool_choice":{"type":"any","disable_parallel_tool_use":true},
		"thinking":{"type":"enabled","budget_tokens":10000},
		"output_config":{"format":{"type":"json_schema","schema":{"type":"object"}}},
		"messages":[{"role":"user","content":"hi"}]}`)
	req := in.Request
	if len(req.Tools) != 2 || req.Tools[0].Name != "get" || req.Tools[1].Name != "other" || req.Tools[0].Kind != llm.ToolFunction {
		t.Errorf("tools %+v", req.Tools)
	}
	if len(in.Lossy) != 1 || !strings.Contains(in.Lossy[0], "web_search") {
		t.Errorf("lossy %q", in.Lossy)
	}
	if req.ToolChoice != llm.ToolChoiceRequired || req.ParallelToolCalls == nil || *req.ParallelToolCalls {
		t.Errorf("tool choice %q parallel %v", req.ToolChoice, req.ParallelToolCalls)
	}
	if req.Reasoning != llm.EffortMedium || *req.Temperature != 0.3 || *req.TopP != 0.9 || req.MaxTokens != 4000 || req.Stop[0] != "END" {
		t.Errorf("settings %+v", req)
	}
	if string(req.ResponseFormat) != `{"json_schema":{"name":"response","schema":{"type":"object"},"strict":true},"type":"json_schema"}` {
		t.Errorf("response format %s", req.ResponseFormat)
	}
	for _, k := range []string{"anthropic.top_k", "anthropic.service_tier", "anthropic.some_new_field"} {
		if _, ok := req.Extra[k]; !ok {
			t.Errorf("Extra lacks %s", k)
		}
	}
}

func TestDecodeReasoning(t *testing.T) {
	cases := map[string]string{
		`"thinking":{"type":"disabled"}`:                                                         llm.EffortOff,
		`"thinking":{"type":"enabled","budget_tokens":1024}`:                                     llm.EffortLow,
		`"thinking":{"type":"enabled","budget_tokens":32000}`:                                    llm.EffortHigh,
		`"thinking":{"type":"adaptive"}`:                                                         "",
		`"thinking":{"type":"adaptive"},"output_config":{"effort":"max"}`:                        llm.EffortHigh,
		`"output_config":{"effort":"low"}`:                                                       llm.EffortLow,
		`"thinking":{"type":"adaptive","display":"omitted"},"output_config":{"effort":"medium"}`: llm.EffortMedium,
	}
	for fields, want := range cases {
		in := mustDecode(t, `{"model":"m",`+fields+`,"messages":[{"role":"user","content":"x"}]}`)
		if in.Request.Reasoning != want {
			t.Errorf("%s: reasoning %q, want %q", fields, in.Request.Reasoning, want)
		}
	}
	choices := map[string]string{`{"type":"auto"}`: llm.ToolChoiceAuto, `{"type":"none"}`: llm.ToolChoiceNone, `{"type":"tool","name":"get"}`: "get"}
	for tc, want := range choices {
		in := mustDecode(t, `{"model":"m","tool_choice":`+tc+`,"messages":[{"role":"user","content":"x"}]}`)
		if in.Request.ToolChoice != want || in.Request.ParallelToolCalls != nil {
			t.Errorf("%s: %q", tc, in.Request.ToolChoice)
		}
	}
}

func TestDecodeCountRequest(t *testing.T) {
	in, p := Codec{}.Decode(http.Header{}, fixture(t, "claude-count.json"))
	if p != nil {
		t.Fatal(p.Message)
	}
	if in.Request.MaxTokens != 0 || len(in.Request.Messages) != 1 {
		t.Errorf("count request %+v", in.Request)
	}
}

func TestDecodeMalformed(t *testing.T) {
	cases := map[string]string{
		"truncated":           `{"model":"m","messages":[{"role":"user","content":"x"}`,
		"not an object":       `[1,2]`,
		"null":                `null`,
		"no model":            `{"messages":[{"role":"user","content":"x"}]}`,
		"model number":        `{"model":5,"messages":[]}`,
		"no messages":         `{"model":"m"}`,
		"messages object":     `{"model":"m","messages":{}}`,
		"unknown role":        `{"model":"m","messages":[{"role":"robot","content":"x"}]}`,
		"no content":          `{"model":"m","messages":[{"role":"user"}]}`,
		"content number":      `{"model":"m","messages":[{"role":"user","content":7}]}`,
		"block without type":  `{"model":"m","messages":[{"role":"user","content":[{"text":"x"}]}]}`,
		"bad base64":          `{"model":"m","messages":[{"role":"user","content":[{"type":"image","source":{"type":"base64","media_type":"image/png","data":"!!"}}]}]}`,
		"tool_use no id":      `{"model":"m","messages":[{"role":"assistant","content":[{"type":"tool_use","name":"x","input":{}}]}]}`,
		"result no id":        `{"model":"m","messages":[{"role":"user","content":[{"type":"tool_result","content":"x"}]}]}`,
		"max_tokens text":     `{"model":"m","max_tokens":"9","messages":[{"role":"user","content":"x"}]}`,
		"max_tokens negative": `{"model":"m","max_tokens":-1,"messages":[{"role":"user","content":"x"}]}`,
		"tool choice kind":    `{"model":"m","tool_choice":{"type":"maybe"},"messages":[{"role":"user","content":"x"}]}`,
		"tool schema string":  `{"model":"m","tools":[{"name":"t","input_schema":"x"}],"messages":[{"role":"user","content":"x"}]}`,
		"system number":       `{"model":"m","system":3,"messages":[{"role":"user","content":"x"}]}`,
		"system image":        `{"model":"m","system":[{"type":"image"}],"messages":[{"role":"user","content":"x"}]}`,
		"long model":          `{"model":"` + strings.Repeat("m", 300) + `","messages":[{"role":"user","content":"x"}]}`,
		"long user id":        `{"model":"m","metadata":{"user_id":"` + strings.Repeat("u", 600) + `"},"messages":[{"role":"user","content":"x"}]}`,
		"invalid utf8":        "{\"model\":\"m\xff\",\"messages\":[{\"role\":\"user\",\"content\":\"x\"}]}",
		"trailing garbage":    `{"model":"m","messages":[{"role":"user","content":"x"}]} {}`,
	}
	for name, body := range cases {
		in, p := Codec{}.Decode(http.Header{}, []byte(body))
		if p == nil {
			t.Errorf("%s: decoded %+v", name, in)
			continue
		}
		if p.Status != http.StatusBadRequest || p.Code != proto.CodeInvalid || p.Message == "" {
			t.Errorf("%s: problem %+v", name, p)
		}
	}
}

func FuzzDecode(f *testing.F) {
	for _, name := range []string{"claude-count.json", "claude-tool-result.json"} {
		f.Add(fixture(f, name))
	}
	f.Add([]byte(`{"model":"m","messages":[{"role":"assistant","content":[{"type":"tool_use","id":"a","name":"b","input":{}}]},{"role":"user","content":[{"type":"tool_result","tool_use_id":"a","content":[{"type":"image","source":{"type":"base64","media_type":"image/png","data":"AA=="}}]}]}]}`))
	f.Fuzz(func(t *testing.T, body []byte) {
		in, p := Codec{}.Decode(http.Header{}, body)
		if (in == nil) == (p == nil) {
			t.Fatalf("want exactly one of inbound and problem")
		}
		if in != nil {
			if _, err := render(in.Request, proto.Target{Model: "x", Abilities: proto.Abilities{Tools: true, Vision: true, Reasoning: true, ReplayReasoning: true}}); err != nil {
				t.Fatalf("render of a decoded request failed: %v", err)
			}
		}
	})
}

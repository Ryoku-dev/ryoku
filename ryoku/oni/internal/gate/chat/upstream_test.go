package chat

import (
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/gate/textcalls"
	"ryoku/oni/internal/llm"
)

var fullAbilities = proto.Abilities{Tools: true, Vision: true, Reasoning: true, ReplayReasoning: true}

func upstreamBody(t *testing.T, req llm.Request, target proto.Target) (*http.Request, []byte) {
	t.Helper()
	httpReq, err := testCodec().Upstream(req, target)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(httpReq.Body)
	if err != nil {
		t.Fatal(err)
	}
	return httpReq, body
}

func keys(t *testing.T, body []byte) []string {
	t.Helper()
	fields, err := members(body)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range fields {
		names = append(names, f.key)
	}
	return names
}

func TestUpstreamSendsTheClientsOwnBody(t *testing.T) {
	const body = `{"model":"oni/smart","x_vendor":{"keep":[1,2]},"messages":[{"role":"user","content":"hi","x_part":true}],"logit_bias":{"50256":-100},"stream":false}`
	header := http.Header{
		"Authorization": {"Bearer oni-AAAA"},
		"Cookie":        {"session=1"},
		"Openai-Beta":   {"assistants=v2"},
		"Connection":    {"keep-alive"},
	}
	in := decodeOK(t, header, body)
	target := proto.Target{BaseURL: "http://127.0.0.1:9/v1/", Model: "real-model", Headers: http.Header{"X-Provider": {"yes"}}, Abilities: fullAbilities}
	httpReq, sent := upstreamBody(t, in.Request, target)
	if httpReq.Method != http.MethodPost || httpReq.URL.String() != "http://127.0.0.1:9/v1/chat/completions" {
		t.Fatalf("request line = %s %s", httpReq.Method, httpReq.URL)
	}
	want := `{"model":"real-model","x_vendor":{"keep":[1,2]},"messages":[{"role":"user","content":"hi","x_part":true}],"logit_bias":{"50256":-100},"stream":true,"stream_options":{"include_usage":true}}`
	if string(sent) != want {
		t.Fatalf("body =\n%s\nwant\n%s", sent, want)
	}
	if httpReq.Header.Get("OpenAI-Beta") != "assistants=v2" || httpReq.Header.Get("X-Provider") != "yes" || httpReq.Header.Get("Accept") != "text/event-stream" {
		t.Fatalf("headers = %v", httpReq.Header)
	}
	for _, name := range []string{"Authorization", "Cookie", "Connection"} {
		if httpReq.Header.Get(name) != "" {
			t.Fatalf("the client's %s reached the provider", name)
		}
	}

	kept := decodeOK(t, nil, `{"model":"m","stream":true,"stream_options":{"include_obfuscation":false},"messages":[{"role":"user","content":"hi"}]}`)
	_, sent = upstreamBody(t, kept.Request, target)
	if !strings.Contains(string(sent), `"stream_options":{"include_obfuscation":false,"include_usage":true}`) {
		t.Fatalf("stream options = %s", sent)
	}
}

func TestUpstreamCapturedRequestsKeepEveryField(t *testing.T) {
	for _, name := range []string{"pi-tool-turn.json", "omp-tool-turn.json"} {
		body := fixture(t, name)
		in := decodeOK(t, nil, string(body))
		_, sent := upstreamBody(t, in.Request, proto.Target{BaseURL: "http://h/v1", Model: "real", Abilities: fullAbilities})
		if got, want := keys(t, sent), keys(t, body); !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: keys %v, want %v", name, got, want)
		}
		var original, passed map[string]json.RawMessage
		_ = json.Unmarshal(body, &original)
		_ = json.Unmarshal(sent, &passed)
		if string(passed["messages"]) != string(original["messages"]) || string(passed["tools"]) != string(original["tools"]) || string(passed["model"]) != `"real"` {
			t.Fatalf("%s changed more than the model", name)
		}
	}
}

func TestUpstreamRendersTheNeutralForm(t *testing.T) {
	read := llm.Tool{Name: "read", Description: "Read a file", Parameters: json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"}}}`)}
	patch := llm.Tool{Kind: llm.ToolCustom, Name: "apply_patch", Description: "Patch files"}
	parallel := false
	temperature := 0.3
	cases := map[string]struct {
		req    llm.Request
		target proto.Target
	}{
		"text": {
			llm.Request{Messages: []llm.Message{{Role: llm.RoleSystem, Content: "Be brief."}, {Role: llm.RoleUser, Content: "Hello"}}, MaxTokens: 50, Temperature: &temperature, Stop: []string{"END"}},
			proto.Target{BaseURL: "http://127.0.0.1:8080/v1", Model: "qwen3", Abilities: fullAbilities},
		},
		"reasoning-and-tool-pictures": {
			llm.Request{Reasoning: llm.EffortHigh, Tools: []llm.Tool{read}, ToolChoice: "read", ParallelToolCalls: &parallel, Messages: []llm.Message{
				{Role: llm.RoleUser, Content: "Look", Images: []llm.Image{{Mime: "image/png", Data: []byte("png")}}},
				{Role: llm.RoleAssistant, Thinking: []llm.Thinking{{Text: "compute", Signature: "sealed"}}, ToolCalls: []llm.ToolCall{{ID: "call1", Name: "read", Arguments: `{"path":"photo"}`}}},
				{Role: llm.RoleTool, Name: "read", ToolCallID: "call1", Content: "a screenshot", IsError: true, Images: []llm.Image{{Mime: "image/png", Data: []byte("png")}}},
			}},
			proto.Target{BaseURL: "https://api.deepseek.com/v1", Model: "deepseek-reasoner", Abilities: fullAbilities},
		},
		"blind-model": {
			llm.Request{Reasoning: llm.EffortOff, Tools: []llm.Tool{read}, MaxTokens: 9000, Messages: []llm.Message{
				{Role: llm.RoleUser, Content: "Look", Images: []llm.Image{{Mime: "image/png", Data: []byte("png")}}},
				{Role: llm.RoleAssistant, Thinking: []llm.Thinking{{Text: "compute"}}, ToolCalls: []llm.ToolCall{{ID: "call1", Name: "read", Arguments: `{}`}}},
				{Role: llm.RoleTool, Name: "read", ToolCallID: "call1", Content: "a screenshot", Images: []llm.Image{{Mime: "image/png", Data: []byte("png")}}},
			}},
			proto.Target{BaseURL: "https://api.openai.com/v1", Model: "gpt-small", Abilities: proto.Abilities{Tools: true, Reasoning: true, MaxOutput: 4096}},
		},
		"text-dialect": {
			llm.Request{Tools: []llm.Tool{read}, Stop: []string{"STOP"}, Messages: []llm.Message{
				{Role: llm.RoleSystem, Content: "You assist."},
				{Role: llm.RoleUser, Content: "read it"},
				{Role: llm.RoleAssistant, ToolCalls: []llm.ToolCall{{ID: "c1", Name: "read", Arguments: `{"path":"a"}`}}},
				{Role: llm.RoleTool, Name: "read", ToolCallID: "c1", Content: "text"},
			}},
			proto.Target{BaseURL: "http://127.0.0.1:8080/v1", Model: "lfm", Abilities: proto.Abilities{ToolDialect: textcalls.XMLFn}},
		},
		"custom-tool": {
			llm.Request{Tools: []llm.Tool{read, patch}, ToolChoice: llm.ToolChoiceRequired, Messages: []llm.Message{
				{Role: llm.RoleUser, Content: "fix it"},
				{Role: llm.RoleAssistant, ToolCalls: []llm.ToolCall{{ID: "c1", Name: "apply_patch", Arguments: "*** Begin Patch"}}},
				{Role: llm.RoleTool, Name: "apply_patch", ToolCallID: "c1", Content: "done"},
			}},
			proto.Target{BaseURL: "http://127.0.0.1:8080/v1", Model: "coder", Abilities: proto.Abilities{Tools: true}},
		},
		"no-tool-model": {
			llm.Request{Tools: []llm.Tool{read}, ToolChoice: "read", Messages: []llm.Message{{Role: llm.RoleUser, Content: "hi"}}},
			proto.Target{BaseURL: "http://127.0.0.1:8080/v1", Model: "tiny"},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			httpReq, body := upstreamBody(t, tc.req, tc.target)
			if !strings.HasSuffix(httpReq.URL.Path, "/chat/completions") || !json.Valid(body) {
				t.Fatalf("request %s: %s", httpReq.URL, body)
			}
			golden(t, "upstream-"+name+".json", indent(t, json.RawMessage(body)))
		})
	}
}

func TestUpstreamRendersOnlyItsOwnSettings(t *testing.T) {
	req := llm.Request{
		Messages: []llm.Message{{Role: llm.RoleUser, Content: "hi"}},
		Origin:   &llm.Origin{Protocol: "anthropic", Raw: []byte(`{"model":"claude","top_k":5,"messages":[{"role":"user","content":"hi"}]}`), Header: map[string][]string{"Anthropic-Beta": {"x"}}},
		Extra: map[string]json.RawMessage{
			"anthropic.top_k":       json.RawMessage(`5`),
			"responses.truncation":  json.RawMessage(`"auto"`),
			"chat.seed":             json.RawMessage(`7`),
			"chat.reasoning_effort": json.RawMessage(`"xhigh"`),
		},
	}
	httpReq, body := upstreamBody(t, req, proto.Target{BaseURL: "http://h/v1", Model: "m", Abilities: proto.Abilities{}})
	var sent map[string]json.RawMessage
	if err := json.Unmarshal(body, &sent); err != nil {
		t.Fatal(err)
	}
	if string(sent["seed"]) != "7" || sent["top_k"] != nil || sent["truncation"] != nil || sent["claude"] != nil || httpReq.Header.Get("Anthropic-Beta") != "" {
		t.Fatalf("body %s, headers %v", body, httpReq.Header)
	}
	if sent["reasoning_effort"] != nil {
		t.Fatalf("reasoning effort went to a model without reasoning: %s", body)
	}
}

// TestRoundTripKeepsTheMeaning decodes a client request, renders it for a
// provider of the same protocol from the neutral form, and decodes that
// again: the conversation, tools and settings must survive.
func TestRoundTripKeepsTheMeaning(t *testing.T) {
	for _, name := range []string{"pi-tool-turn.json", "omp-tool-turn.json"} {
		first := decodeOK(t, nil, string(fixture(t, name)))
		neutral := first.Request
		neutral.Origin = nil
		_, body := upstreamBody(t, neutral, proto.Target{BaseURL: "http://h/v1", Model: first.Model, Abilities: fullAbilities})
		second := decodeOK(t, nil, string(body))
		if got, want := meaning(t, second.Request), meaning(t, first.Request); got != want {
			t.Fatalf("%s lost meaning:\n%s\nwant\n%s", name, got, want)
		}
	}
	every := decodeOK(t, nil, `{"model":"m","temperature":0.5,"top_p":0.8,"stop":["x","y"],"max_tokens":77,"reasoning_effort":"low","parallel_tool_calls":true,
		"tool_choice":"required","response_format":{"type":"json_object"},"tools":[{"type":"function","function":{"name":"f","parameters":{"type":"object"}}}],
		"messages":[{"role":"system","content":"s"},{"role":"user","content":[{"type":"text","text":"u"},{"type":"image_url","image_url":{"url":"data:image/png;base64,aGk="}}]},
		{"role":"assistant","content":"a","reasoning_content":"r","tool_calls":[{"id":"1","type":"function","function":{"name":"f","arguments":"{}"}}]},{"role":"tool","tool_call_id":"1","content":"t"}]}`)
	neutral := every.Request
	neutral.Origin = nil
	_, body := upstreamBody(t, neutral, proto.Target{BaseURL: "http://h/v1", Model: "m", Abilities: fullAbilities})
	again := decodeOK(t, nil, string(body))
	if got, want := meaning(t, again.Request), meaning(t, every.Request); got != want {
		t.Fatalf("settings lost:\n%s\nwant\n%s", got, want)
	}
}

// meaning is a request without what only identifies its copy, with JSON
// values compacted.
func meaning(t *testing.T, req llm.Request) string {
	t.Helper()
	req.Origin = nil
	for i := range req.Tools {
		req.Tools[i].Parameters = compact(t, req.Tools[i].Parameters)
	}
	req.ResponseFormat = compact(t, req.ResponseFormat)
	return string(indent(t, req))
}

func compact(t *testing.T, raw json.RawMessage) json.RawMessage {
	t.Helper()
	if len(raw) == 0 {
		return nil
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	return marshal(value)
}

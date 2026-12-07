package anthropic

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
)

var full = proto.Abilities{Tools: true, Vision: true, Reasoning: true, ReplayReasoning: true}

func upstreamBody(t *testing.T, req llm.Request, target proto.Target) (*http.Request, []byte) {
	t.Helper()
	hr, err := Codec{}.Upstream(req, target)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(hr.Body)
	if err != nil {
		t.Fatal(err)
	}
	return hr, body
}

func TestUpstreamSameProtocolKeepsTheClientBody(t *testing.T) {
	raw := fixture(t, "claude-tool-result.json")
	header := http.Header{
		"Anthropic-Version": {"2023-06-01"},
		"Anthropic-Beta":    {"claude-code-20250219,context-management-2025-06-27"},
		"Authorization":     {"Bearer oni-AAAA"},
		"X-Api-Key":         {"sk-ant-secret"},
		"Cookie":            {"a=b"},
		"Connection":        {"keep-alive"},
	}
	in, p := Codec{}.Decode(header, raw)
	if p != nil {
		t.Fatal(p.Message)
	}
	target := proto.Target{BaseURL: "https://api.example.com/anthropic/", Model: "kimi-k3", Headers: http.Header{"X-Route": {"1"}}, Abilities: full}
	hr, body := upstreamBody(t, in.Request, target)

	want := bytes.Replace(raw, []byte(`"model": "claude-opus-5-5"`), []byte(`"model": "kimi-k3"`), 1)
	if !bytes.Equal(body, want) {
		t.Fatalf("body changed beyond the model")
	}
	if hr.URL.String() != "https://api.example.com/anthropic/v1/messages" || hr.Method != http.MethodPost {
		t.Errorf("url %s", hr.URL)
	}
	if hr.Header.Get("Anthropic-Beta") != header.Get("Anthropic-Beta") || hr.Header.Get("Anthropic-Version") != "2023-06-01" || hr.Header.Get("X-Route") != "1" {
		t.Errorf("protocol headers not carried: %v", hr.Header)
	}
	for _, h := range []string{"Authorization", "X-Api-Key", "Cookie", "Connection"} {
		if hr.Header.Get(h) != "" {
			t.Errorf("%s carried to the provider", h)
		}
	}
}

func TestUpstreamSameProtocolSwitchesStreamingOn(t *testing.T) {
	raw := []byte(`{"stream":false,"max_tokens":128000,"model":"claude-opus-5-5","messages":[{"role":"user","content":"x"}],"future_field":{"k":[1,2]}}`)
	req := llm.Request{Origin: &llm.Origin{Protocol: "anthropic", Raw: raw}}
	_, body := upstreamBody(t, req, proto.Target{BaseURL: "https://api.anthropic.com", Model: "claude-sonnet-5", Abilities: proto.Abilities{MaxOutput: 64000}})
	want := `{"stream":true,"max_tokens":64000,"model":"claude-sonnet-5","messages":[{"role":"user","content":"x"}],"future_field":{"k":[1,2]}}`
	if string(body) != want {
		t.Fatalf("body\n%s\nwant\n%s", body, want)
	}
	req.Origin.Raw = []byte(`{"model":"a","messages":[]}`)
	_, body = upstreamBody(t, req, proto.Target{BaseURL: "https://api.anthropic.com/v1", Model: "b"})
	if string(body) != `{"stream":true,"model":"b","messages":[]}` {
		t.Fatalf("stream not added: %s", body)
	}
}

func TestUpstreamOtherProtocolRendersNeutral(t *testing.T) {
	req := llm.Request{
		Messages: []llm.Message{{Role: llm.RoleUser, Content: "hi"}},
		Extra: map[string]json.RawMessage{
			"chat.logit_bias":         json.RawMessage(`{"1":2}`),
			"chat.service_tier":       json.RawMessage(`"flex"`),
			"anthropic.top_k":         json.RawMessage(`5`),
			"anthropic.model":         json.RawMessage(`"smuggled"`),
			"responses.store":         json.RawMessage(`true`),
			"anthropic.inference_geo": json.RawMessage(`"us"`),
		},
		Origin: &llm.Origin{Protocol: "chat", Raw: []byte(`{"model":"x","logit_bias":{"1":2},"messages":[]}`)},
	}
	_, body := upstreamBody(t, req, proto.Target{BaseURL: "http://127.0.0.1:8080", Model: "claude-haiku-5", Abilities: full})
	var got map[string]json.RawMessage
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("invalid body %s", body)
	}
	for _, k := range []string{"logit_bias", "service_tier", "store"} {
		if _, ok := got[k]; ok {
			t.Errorf("another protocol's %s leaked into the body", k)
		}
	}
	if string(got["top_k"]) != "5" || string(got["inference_geo"]) != `"us"` || string(got["model"]) != `"claude-haiku-5"` {
		t.Errorf("own settings: %s", body)
	}
}

// conversation is one neutral request with every kind of content.
func conversation() llm.Request {
	png := []byte{0x89, 'P', 'N', 'G'}
	return llm.Request{
		Model: "oni/auto", MaxTokens: 2000, Temperature: new(0.2), Stop: []string{"STOP"}, User: "session-1",
		ParallelToolCalls: new(false), Reasoning: llm.EffortHigh,
		Tools: []llm.Tool{
			{Kind: llm.ToolFunction, Name: "read", Description: "Read a file.", Parameters: json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"}}}`)},
			{Kind: llm.ToolCustom, Name: "patch", Description: "Apply a patch."},
		},
		Messages: []llm.Message{
			{Role: llm.RoleSystem, Content: "You are terse.", Cache: true},
			{Role: llm.RoleUser, Content: "Look at this.", Images: []llm.Image{{Mime: "image/png", Data: png}}, Cache: true},
			{Role: llm.RoleAssistant, Content: "Reading.", Thinking: []llm.Thinking{{Text: "plan", Signature: "sig-a"}, {Text: "unsigned"}, {Redacted: []byte("sealed")}},
				ToolCalls: []llm.ToolCall{{ID: "functions.read:0", Name: "read", Arguments: `{"path":"a"}`}, {ID: "c2", Name: "patch", Arguments: "*** Begin Patch"}}},
			{Role: llm.RoleTool, ToolCallID: "functions.read:0", Name: "read", Content: "contents", Images: []llm.Image{{Mime: "image/png", Data: png}}, Cache: true},
			{Role: llm.RoleTool, ToolCallID: "c2", Name: "patch", Content: "failed", IsError: true, Cache: true},
			{Role: llm.RoleSystem, Content: "Be careful.", Cache: true},
			{Role: llm.RoleUser, Content: "Continue."},
		},
	}
}

func TestUpstreamRender(t *testing.T) {
	cases := map[string]proto.Target{
		"upstream-claude-old.json": {Model: "claude-sonnet-4-5-20250929", Abilities: full},
		"upstream-claude-new.json": {Model: "claude-opus-5-5", Abilities: full},
		"upstream-plain.json":      {Model: "minimax-m3", Abilities: proto.Abilities{MaxOutput: 1000}},
	}
	for name, target := range cases {
		target.BaseURL = "https://api.example.com"
		_, body := upstreamBody(t, conversation(), target)
		var pretty bytes.Buffer
		json.Indent(&pretty, body, "", " ")
		golden(t, name, pretty.String()+"\n")
	}
}

func TestUpstreamThinkingChoice(t *testing.T) {
	type want struct{ thinking, effort string }
	cases := []struct {
		model, effort, choice string
		want                  want
	}{
		{"claude-opus-5-5", llm.EffortMedium, "", want{`{"type":"adaptive"}`, "medium"}},
		{"anthropic/claude-sonnet-4-6", llm.EffortLow, "", want{`{"type":"adaptive"}`, "low"}},
		{"claude-opus-4-5-20251101", llm.EffortLow, "", want{`{"type":"enabled","budget_tokens":2048}`, ""}},
		{"claude-3-7-sonnet-latest", llm.EffortMedium, "", want{`{"type":"enabled","budget_tokens":8192}`, ""}},
		{"kimi-k3", llm.EffortHigh, "", want{`{"type":"enabled","budget_tokens":24576}`, ""}},
		{"claude-opus-5-5", llm.EffortOff, "", want{`{"type":"disabled"}`, ""}},
		{"kimi-k3", llm.EffortOff, "", want{"", ""}},
		{"claude-opus-5-5", llm.EffortHigh, "read", want{"", ""}},
		{"claude-opus-5-5", "", "", want{"", ""}},
	}
	for _, c := range cases {
		req := llm.Request{Reasoning: c.effort, ToolChoice: c.choice, MaxTokens: 4000,
			Tools:    []llm.Tool{{Name: "read", Parameters: json.RawMessage(`{"type":"object"}`)}},
			Messages: []llm.Message{{Role: llm.RoleUser, Content: "x"}}}
		_, body := upstreamBody(t, req, proto.Target{Model: c.model, Abilities: full})
		var got struct {
			Thinking     json.RawMessage `json:"thinking"`
			MaxTokens    int             `json:"max_tokens"`
			OutputConfig struct {
				Effort string `json:"effort"`
			} `json:"output_config"`
		}
		json.Unmarshal(body, &got)
		if string(got.Thinking) != c.want.thinking || got.OutputConfig.Effort != c.want.effort {
			t.Errorf("%s %s %q: thinking %s effort %q", c.model, c.effort, c.choice, got.Thinking, got.OutputConfig.Effort)
		}
		var budget struct {
			Thinking struct {
				BudgetTokens int `json:"budget_tokens"`
			} `json:"thinking"`
		}
		json.Unmarshal(body, &budget)
		if budget.Thinking.BudgetTokens >= got.MaxTokens && budget.Thinking.BudgetTokens > 0 {
			t.Errorf("%s: budget %d not below max_tokens %d", c.model, budget.Thinking.BudgetTokens, got.MaxTokens)
		}
	}
}

func TestUpstreamManualThinkingNeedsALeadingThinkingBlock(t *testing.T) {
	req := llm.Request{Reasoning: llm.EffortHigh, Tools: []llm.Tool{{Name: "read"}},
		Messages: []llm.Message{
			{Role: llm.RoleUser, Content: "x"},
			{Role: llm.RoleAssistant, ToolCalls: []llm.ToolCall{{ID: "a", Name: "read", Arguments: "{}"}}},
			{Role: llm.RoleTool, ToolCallID: "a", Content: "y"},
		}}
	_, body := upstreamBody(t, req, proto.Target{Model: "claude-opus-4-1", Abilities: full})
	if strings.Contains(string(body), `"thinking"`) {
		t.Errorf("manual thinking sent for a tool loop whose turn has no thinking block: %s", body)
	}
	req.Messages[1].Thinking = []llm.Thinking{{Text: "t", Signature: "s"}}
	_, body = upstreamBody(t, req, proto.Target{Model: "claude-opus-4-1", Abilities: full})
	if !strings.Contains(string(body), `"thinking":{"type":"enabled"`) {
		t.Errorf("manual thinking left off although the turn leads with a signed block: %s", body)
	}
}

func TestUpstreamCacheMarksAreCapped(t *testing.T) {
	var msgs []llm.Message
	for range 7 {
		msgs = append(msgs, llm.Message{Role: llm.RoleUser, Content: "u", Cache: true}, llm.Message{Role: llm.RoleAssistant, Content: "a"})
	}
	_, body := upstreamBody(t, llm.Request{Messages: msgs}, proto.Target{Model: "m", Abilities: full})
	if n := strings.Count(string(body), "cache_control"); n != maxCacheMarks {
		t.Fatalf("%d cache marks", n)
	}
	if !strings.HasSuffix(strings.SplitN(string(body), `"cache_control"`, 2)[0], `{"type":"text","text":"u",`) {
		t.Errorf("unexpected body %s", body)
	}
}

// TestRoundTrip decodes Claude Code's requests, renders them for an
// Anthropic provider from the neutral form, and decodes the result: the
// meaning must survive.
func TestRoundTrip(t *testing.T) {
	for _, name := range []string{"claude-text.json", "claude-tool-result.json", "claude-thinking-replay.json"} {
		first, p := Codec{}.Decode(http.Header{}, fixture(t, name))
		if p != nil {
			t.Fatal(p.Message)
		}
		req := first.Request
		req.Origin = nil
		req.Reasoning = llm.EffortMedium
		_, body := upstreamBody(t, req, proto.Target{Model: first.Model, Abilities: full})
		second, p := Codec{}.Decode(http.Header{}, body)
		if p != nil {
			t.Fatalf("%s: rendered body does not decode: %s", name, p.Message)
		}
		a, b := first.Request, second.Request
		if !reflect.DeepEqual(systemLast(a.Messages), systemLast(b.Messages)) {
			ga, _ := json.Marshal(systemLast(a.Messages))
			gb, _ := json.Marshal(systemLast(b.Messages))
			t.Errorf("%s: messages differ\n%s\n%s", name, ga, gb)
		}
		if !reflect.DeepEqual(a.Tools, b.Tools) {
			t.Errorf("%s: tools differ", name)
		}
		if a.MaxTokens != b.MaxTokens || a.Reasoning != b.Reasoning || a.User != b.User || !reflect.DeepEqual(a.Stop, b.Stop) {
			t.Errorf("%s: settings differ: %d %q %q, %d %q %q", name, a.MaxTokens, a.Reasoning, a.User, b.MaxTokens, b.Reasoning, b.User)
		}
	}
}

// systemLast lists system messages first, as the rendered request carries
// every system message in the top-level system prompt.
func systemLast(msgs []llm.Message) []llm.Message {
	var sys, rest []llm.Message
	for _, m := range msgs {
		if m.Role == llm.RoleSystem {
			sys = append(sys, m)
		} else {
			rest = append(rest, m)
		}
	}
	return append(sys, rest...)
}

func TestEndpoint(t *testing.T) {
	cases := map[string]string{
		"https://api.anthropic.com":         "https://api.anthropic.com/v1/messages",
		"https://api.anthropic.com/":        "https://api.anthropic.com/v1/messages",
		"https://api.anthropic.com/v1":      "https://api.anthropic.com/v1/messages",
		"https://api.moonshot.ai/anthropic": "https://api.moonshot.ai/anthropic/v1/messages",
	}
	for base, want := range cases {
		if got := endpoint(base); got != want {
			t.Errorf("%s: %s", base, got)
		}
	}
}

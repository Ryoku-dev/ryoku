package responses

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
)

var fullTarget = proto.Target{
	BaseURL: "https://api.openai.test/v1/",
	Model:   "gpt-5.5",
	Abilities: proto.Abilities{
		Tools: true, Vision: true, Reasoning: true, ReplayReasoning: true,
	},
}

func renderedBody(t *testing.T, req llm.Request, target proto.Target) (*http.Request, []byte) {
	t.Helper()
	hr, err := New().Upstream(req, target)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(hr.Body)
	if err != nil {
		t.Fatal(err)
	}
	return hr, body
}

func TestUpstreamSameProtocolKeepsTheClientsBody(t *testing.T) {
	raw := []byte(`{"model":"oni/smart","input":[{"type":"web_search_call","id":"ws_1","status":"completed"},{"role":"user","content":"hi"}],"tools":[{"type":"web_search"}],"future_field":{"x":[1,2]},"store":false}`)
	header := http.Header{
		"Authorization":      {"Bearer sk-client-secret"},
		"Cookie":             {"session=abc"},
		"X-Api-Key":          {"oni-xyz"},
		"Connection":         {"keep-alive"},
		"Openai-Beta":        {"responses=v1"},
		"X-Codex-Window-Id":  {"w1"},
		"Session-Id":         {"s1"},
		"Chatgpt-Account-Id": {"acct"},
	}
	req := llm.Request{Model: "oni/smart", Origin: &llm.Origin{Protocol: "responses", Raw: raw, Header: header}}
	hr, body := renderedBody(t, req, proto.Target{BaseURL: "http://127.0.0.1:9/v1", Model: "gpt-5.5", Headers: http.Header{"X-Target": {"t"}}})
	want := `{"model":"gpt-5.5","input":[{"type":"web_search_call","id":"ws_1","status":"completed"},{"role":"user","content":"hi"}],"tools":[{"type":"web_search"}],"future_field":{"x":[1,2]},"store":false,"stream":true}`
	if string(body) != want {
		t.Fatalf("body\n got %s\nwant %s", body, want)
	}
	if hr.URL.String() != "http://127.0.0.1:9/v1/responses" || hr.Method != http.MethodPost {
		t.Fatalf("request %s %s", hr.Method, hr.URL)
	}
	for _, h := range []string{"Openai-Beta", "X-Codex-Window-Id", "Session-Id", "X-Target"} {
		if hr.Header.Get(h) == "" {
			t.Errorf("header %s was not carried", h)
		}
	}
	for _, h := range []string{"Authorization", "Cookie", "X-Api-Key", "Connection", "Chatgpt-Account-Id"} {
		if hr.Header.Get(h) != "" {
			t.Errorf("header %s must not be carried", h)
		}
	}
}

func TestUpstreamOtherProtocolRendersNeutralOnly(t *testing.T) {
	req := llm.Request{
		Model:    "oni/auto",
		Messages: []llm.Message{{Role: llm.RoleSystem, Content: "Be brief."}, {Role: llm.RoleUser, Content: "hi"}},
		Stop:     []string{"END"},
		Extra: map[string]json.RawMessage{
			"chat.logit_bias":        json.RawMessage(`{"50256":-100}`),
			"anthropic.top_k":        json.RawMessage(`5`),
			"responses.service_tier": json.RawMessage(`"flex"`),
		},
		Origin: &llm.Origin{Protocol: "anthropic", Raw: []byte(`{"model":"claude","top_k":5,"messages":[]}`), Header: map[string][]string{"Anthropic-Beta": {"x"}}},
	}
	hr, body := renderedBody(t, req, fullTarget)
	for _, leak := range []string{"logit_bias", "top_k", "claude", "END"} {
		if bytes.Contains(body, []byte(leak)) {
			t.Errorf("body carries %q from another protocol: %s", leak, body)
		}
	}
	if hr.Header.Get("Anthropic-Beta") != "" {
		t.Error("another protocol's headers must not be carried")
	}
	var got map[string]any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	if got["instructions"] != "Be brief." || got["service_tier"] != "flex" || got["stream"] != true || got["store"] != false {
		t.Fatalf("rendered %s", body)
	}
}

// conversation is a neutral request with every kind of content a turn holds.
func conversation() llm.Request {
	temp := 0.3
	parallel := true
	return llm.Request{
		Model: "oni/smart",
		Messages: []llm.Message{
			{Role: llm.RoleSystem, Content: "You are terse."},
			{Role: llm.RoleUser, Content: "What is in the picture?", Images: []llm.Image{{Mime: "image/png", Data: []byte("\x89PNG\r\n")}}},
			{Role: llm.RoleAssistant, Content: "Let me look.",
				Thinking:  []llm.Thinking{{Text: "Need to inspect.", Signature: "rs_9@gAAAAsealed"}, {Text: "unsigned", Signature: ""}},
				ToolCalls: []llm.ToolCall{{ID: "call_1", Name: "view_image", Arguments: `{"path":"a.png"}`}, {ID: "call_2", Name: "apply_patch", Arguments: "*** Begin Patch\n"}}},
			{Role: llm.RoleTool, ToolCallID: "call_1", Name: "view_image", Content: "an image", Images: []llm.Image{{Mime: "image/jpeg", Data: []byte{0xff, 0xd8}}}},
			{Role: llm.RoleTool, ToolCallID: "call_2", Name: "apply_patch", Content: "Success."},
			{Role: llm.RoleSystem, Content: "Mid-conversation note."},
		},
		Tools: []llm.Tool{
			{Kind: llm.ToolFunction, Name: "view_image", Description: "View an image.", Parameters: json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"}}}`)},
			{Kind: llm.ToolCustom, Name: "apply_patch", Description: "Patch files.", Format: json.RawMessage(`{"type":"grammar","syntax":"lark","definition":"start: x"}`)},
		},
		Temperature:       &temp,
		MaxTokens:         800,
		Reasoning:         llm.EffortMedium,
		ToolChoice:        "apply_patch",
		ParallelToolCalls: &parallel,
		ResponseFormat:    json.RawMessage(`{"type":"json_schema","json_schema":{"name":"out","schema":{"type":"object"}}}`),
		User:              strings.Repeat("u", 80),
		Metadata:          map[string]string{"run": "1"},
	}
}

func TestUpstreamRenderGolden(t *testing.T) {
	cases := map[string]proto.Abilities{
		"full":    fullTarget.Abilities,
		"limited": {},
	}
	for name, ab := range cases {
		t.Run(name, func(t *testing.T) {
			target := fullTarget
			target.Abilities = ab
			_, body := renderedBody(t, conversation(), target)
			var v any
			if err := json.Unmarshal(body, &v); err != nil {
				t.Fatal(err)
			}
			golden(t, "upstream-"+name+".json", indentJSON(t, v))
		})
	}
}

func TestUpstreamHonoursAbilities(t *testing.T) {
	_, body := renderedBody(t, conversation(), proto.Target{BaseURL: "http://x/v1", Model: "small"})
	for _, absent := range []string{`"tools"`, `"tool_choice"`, `"reasoning"`, `"input_image"`, `"encrypted_content"`, `"include"`} {
		if bytes.Contains(body, []byte(absent)) {
			t.Errorf("a model without the ability still got %s", absent)
		}
	}
	if !bytes.Contains(body, []byte("cannot see images")) {
		t.Error("a left-out image needs a note")
	}
}

// TestRoundTrip decodes what Codex sent, renders it for a Responses provider
// from the neutral form, decodes that again, and expects the same meaning.
func TestRoundTrip(t *testing.T) {
	for _, name := range codexFixtures {
		t.Run(name, func(t *testing.T) {
			first := decodeFixture(t, name).Request
			first.Origin = nil
			target := fullTarget
			target.Model = first.Model
			_, body := renderedBody(t, first, target)
			again, p := New().Decode(http.Header{}, body)
			if p != nil {
				t.Fatalf("rendered body does not decode: %s", p.Message)
			}
			second := again.Request
			second.Origin = nil
			second.Extra = first.Extra // Extra stays a Responses provider's own; compared below
			canonicalTools(t, first.Tools)
			canonicalTools(t, second.Tools)
			if !reflect.DeepEqual(first, second) {
				t.Fatalf("meaning changed: %s", firstDifference(first, second))
			}
			for k, v := range first.Extra {
				if string(again.Request.Extra[k]) != string(v) {
					t.Errorf("extra %s: %s became %s", k, v, again.Request.Extra[k])
				}
			}
		})
	}
}

// canonicalTools re-encodes tool schemas so that equal JSON compares equal
// whatever its spacing.
func canonicalTools(t *testing.T, tools []llm.Tool) {
	t.Helper()
	canon := func(raw json.RawMessage) json.RawMessage {
		if len(raw) == 0 {
			return raw
		}
		var v any
		if err := json.Unmarshal(raw, &v); err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(v)
		return b
	}
	for i := range tools {
		tools[i].Parameters = canon(tools[i].Parameters)
		tools[i].Format = canon(tools[i].Format)
	}
}

// firstDifference names the first field or message where two requests part.
func firstDifference(a, b llm.Request) string {
	if len(a.Messages) != len(b.Messages) {
		return fmt.Sprintf("%d messages became %d", len(a.Messages), len(b.Messages))
	}
	for i := range a.Messages {
		if !reflect.DeepEqual(a.Messages[i], b.Messages[i]) {
			x, _ := json.Marshal(a.Messages[i])
			y, _ := json.Marshal(b.Messages[i])
			return fmt.Sprintf("message %d\nwas %s\nnow %s", i, clip(x), clip(y))
		}
	}
	a.Messages, b.Messages = nil, nil
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return fmt.Sprintf("settings\nwas %s\nnow %s", clip(x), clip(y))
}

func TestRoundTripConversation(t *testing.T) {
	first := conversation()
	_, body := renderedBody(t, first, fullTarget)
	again, p := New().Decode(http.Header{}, body)
	if p != nil {
		t.Fatal(p.Message)
	}
	got := again.Request.Messages
	// The unsigned reasoning block cannot be replayed with store off; the
	// rest must come back as it went.
	want := first.Messages
	want[2].Thinking = want[2].Thinking[:1]
	if !reflect.DeepEqual(got, want) {
		a, _ := json.Marshal(want)
		b, _ := json.Marshal(got)
		t.Fatalf("messages changed.\nwant %s\n got %s", a, b)
	}
	if !reflect.DeepEqual(again.Request.Tools, first.Tools) {
		t.Fatalf("tools changed: %+v", again.Request.Tools)
	}
	if again.Request.ToolChoice != "apply_patch" || again.Request.Reasoning != llm.EffortMedium || again.Request.MaxTokens != 800 ||
		string(again.Request.ResponseFormat) != `{"json_schema":{"name":"out","schema":{"type":"object"}},"type":"json_schema"}` {
		t.Fatalf("settings changed: %+v", again.Request)
	}
	if len(again.Request.User) != 64 {
		t.Fatalf("a long conversation key must be hashed to 64 characters, got %q", again.Request.User)
	}
}

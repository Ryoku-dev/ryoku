package gate

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// answer is what a client got: its text and tool calls, read from its own
// protocol, streamed or whole.
type answer struct {
	text  string
	calls []string
}

func readAnswer(t *testing.T, kind string, stream bool, body string) answer {
	t.Helper()
	var a answer
	if !stream {
		var whole struct {
			Choices []struct {
				Message struct {
					Content   string `json:"content"`
					ToolCalls []struct {
						Function struct {
							Name      string `json:"name"`
							Arguments string `json:"arguments"`
						} `json:"function"`
					} `json:"tool_calls"`
				} `json:"message"`
			} `json:"choices"`
			Content []struct {
				Type  string          `json:"type"`
				Text  string          `json:"text"`
				Name  string          `json:"name"`
				Input json.RawMessage `json:"input"`
			} `json:"content"`
			Output []struct {
				Type      string `json:"type"`
				Name      string `json:"name"`
				Arguments string `json:"arguments"`
				Content   []struct {
					Text string `json:"text"`
				} `json:"content"`
			} `json:"output"`
		}
		if err := json.Unmarshal([]byte(body), &whole); err != nil {
			t.Fatalf("%s whole answer is not JSON: %s", kind, body)
		}
		for _, c := range whole.Choices {
			a.text += c.Message.Content
			for _, call := range c.Message.ToolCalls {
				a.calls = append(a.calls, call.Function.Name+" "+call.Function.Arguments)
			}
		}
		for _, c := range whole.Content {
			a.text += c.Text
			if c.Type == "tool_use" {
				a.calls = append(a.calls, c.Name+" "+compactJSON(t, c.Input))
			}
		}
		for _, o := range whole.Output {
			for _, c := range o.Content {
				a.text += c.Text
			}
			if o.Type == "function_call" {
				a.calls = append(a.calls, o.Name+" "+o.Arguments)
			}
		}
		return a
	}
	args := map[string]string{}
	names := map[string]string{}
	var order []string
	for _, line := range strings.Split(body, "\n") {
		data, ok := strings.CutPrefix(line, "data: ")
		if !ok || data == "[DONE]" {
			continue
		}
		var ev map[string]any
		if json.Unmarshal([]byte(data), &ev) != nil {
			t.Fatalf("%s stream line is not JSON: %s", kind, line)
		}
		switch kind {
		case "chat":
			for _, c := range list(ev["choices"]) {
				delta := obj(obj(c)["delta"])
				a.text += str(delta["content"])
				for _, tc := range list(delta["tool_calls"]) {
					call := obj(tc)
					key := fmt.Sprint(call["index"])
					if name := str(obj(call["function"])["name"]); name != "" {
						names[key] = name
						order = append(order, key)
					}
					args[key] += str(obj(call["function"])["arguments"])
				}
			}
		case "anthropic":
			key := fmt.Sprint(ev["index"])
			switch ev["type"] {
			case "content_block_start":
				if block := obj(ev["content_block"]); block["type"] == "tool_use" {
					names[key] = str(block["name"])
					order = append(order, key)
				}
			case "content_block_delta":
				delta := obj(ev["delta"])
				a.text += str(delta["text"])
				args[key] += str(delta["partial_json"])
			}
		case "responses":
			switch ev["type"] {
			case "response.output_text.delta":
				a.text += str(ev["delta"])
			case "response.output_item.done":
				if item := obj(ev["item"]); item["type"] == "function_call" {
					a.calls = append(a.calls, str(item["name"])+" "+str(item["arguments"]))
				}
			}
		}
	}
	for _, key := range order {
		a.calls = append(a.calls, names[key]+" "+compactJSON(t, []byte(args[key])))
	}
	return a
}

func list(v any) []any         { l, _ := v.([]any); return l }
func obj(v any) map[string]any { m, _ := v.(map[string]any); return m }
func str(v any) string         { s, _ := v.(string); return s }

// TestEveryProtocolAgainstEveryUpstream sends each client protocol to a
// Chat Completions upstream and to an upstream speaking its own protocol,
// streamed and whole, for text and for a tool call, and checks the client
// reads the provider's answer and the headers name who answered.
func TestEveryProtocolAgainstEveryUpstream(t *testing.T) {
	e := newEnv(t, nil)
	token := e.token("generic", false, nil)
	upstreamOf := map[string]string{"chat": "up-chat/m1", "anthropic": "up-anth/a1", "responses": "up-resp/r1"}
	for _, kind := range []string{"chat", "anthropic", "responses"} {
		models := []string{"up-chat/m1"}
		if kind != "chat" {
			models = append(models, upstreamOf[kind])
		}
		for _, model := range models {
			for _, stream := range []bool{true, false} {
				for _, tools := range []bool{false, true} {
					name := fmt.Sprintf("%s to %s stream=%v tools=%v", kind, model, stream, tools)
					t.Run(name, func(t *testing.T) {
						resp := e.post(protocolPath[kind], map[string]string{"Authorization": "Bearer " + token, "Anthropic-Version": "2023-06-01"}, requestBody(kind, model, stream, tools))
						body := readBody(t, resp)
						if resp.StatusCode != http.StatusOK {
							t.Fatalf("status %d: %s", resp.StatusCode, body)
						}
						got := readAnswer(t, kind, stream, body)
						if tools {
							want := toolName + " " + toolArgs
							if len(got.calls) != 1 || got.calls[0] != want {
								t.Fatalf("calls %q, want %q in %s", got.calls, want, body)
							}
						} else if got.text != upstreamText {
							t.Fatalf("text %q in %s", got.text, body)
						}
						provider, _, _ := strings.Cut(model, "/")
						if resp.Header.Get("X-Oni-Model") != model || resp.Header.Get("X-Oni-Provider") != provider || resp.Header.Get("X-Oni-Attempts") != "1" {
							t.Fatalf("headers %v", resp.Header)
						}
					})
				}
			}
		}
	}
}

// TestSameProtocolKeepsTheClientsBody: an upstream speaking the client's
// protocol gets the client's own body with only the model changed, and a
// streaming client gets the upstream's own events.
func TestSameProtocolKeepsTheClientsBody(t *testing.T) {
	e := newEnv(t, nil)
	token := e.token("claude", false, nil)
	resp := e.post(pathMessages, map[string]string{"X-Api-Key": token, "Anthropic-Version": "2023-06-01"}, requestBody("anthropic", "up-anth/a1", true, false))
	body := readBody(t, resp)
	if !strings.Contains(body, "msg_upstream1") {
		t.Fatalf("the upstream's own events were not relayed: %s", body)
	}
	var sent *seen
	for _, s := range e.up.seen() {
		if s.Path == "/v1/messages" {
			sent = &s
		}
	}
	if sent == nil {
		t.Fatal("the upstream got no Messages request")
	}
	var got map[string]any
	if err := json.Unmarshal(sent.Body, &got); err != nil {
		t.Fatal(err)
	}
	if got["model"] != "a1" || obj(got["metadata"])["user_id"] != "user-7" {
		t.Fatalf("the upstream got %s", sent.Body)
	}
	if sent.Header.Get("X-Api-Key") != "" || strings.Contains(sent.Header.Get("Authorization"), token) {
		t.Fatalf("the Oni token travelled to the provider: %v", sent.Header)
	}
}

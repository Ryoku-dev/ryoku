package anthropic

import (
	"bufio"
	"encoding/json"
	"flag"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
)

var update = flag.Bool("update", false, "rewrite golden files")

// golden compares got with testdata/golden/name, or rewrites it.
func golden(t *testing.T, name, got string) {
	t.Helper()
	path := "testdata/golden/" + name
	if *update {
		os.MkdirAll("testdata/golden", 0o755)
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("%s differs:\n--- got\n%s\n--- want\n%s", name, got, want)
	}
}

// answer is one scripted provider answer.
type answer struct {
	deltas []llm.Delta
	final  llm.Final
	fail   *proto.Problem
}

func usageFinal(finish string) llm.Final {
	return llm.Final{Finish: finish, Usage: llm.Usage{Input: 1200, Output: 85, CacheRead: 1000, CacheWrite: 150}}
}

var answers = map[string]answer{
	"text": {deltas: []llm.Delta{{Text: "Hello"}, {Text: ", world."}}, final: usageFinal(llm.FinishStop)},
	"reasoning": {deltas: []llm.Delta{
		{Reasoning: "Six times seven"}, {Reasoning: " is 42."}, {Signature: "c2ln"},
		{Signature: redactedPrefix + "EmwKAhgB"},
		{Text: "It is 42."},
	}, final: usageFinal(llm.FinishStop)},
	"unsigned-reasoning": {deltas: []llm.Delta{{Reasoning: "local model musing"}, {Text: "Answer."}}, final: usageFinal(llm.FinishStop)},
	"tool": {deltas: []llm.Delta{
		{Text: "Checking."},
		{ToolStart: &llm.ToolCall{ID: "call_9", Name: "get_weather"}},
		{ToolArgs: &llm.ToolArgDelta{Index: 0, ID: "call_9", Fragment: `{"city":`}},
		{ToolArgs: &llm.ToolArgDelta{Index: 0, ID: "call_9", Fragment: ` "Oslo"}`}},
		{ToolCalls: []llm.ToolCall{{ID: "call_9", Name: "get_weather", Arguments: `{"city": "Oslo"}`}}},
	}, final: usageFinal(llm.FinishToolCalls)},
	"parallel-tools": {deltas: []llm.Delta{
		{ToolStart: &llm.ToolCall{ID: "a1", Name: "read"}},
		{ToolStart: &llm.ToolCall{ID: "a2", Name: "read"}},
		{ToolArgs: &llm.ToolArgDelta{Index: 1, ID: "a2", Fragment: `{"path":"b"}`}},
		{ToolCalls: []llm.ToolCall{{ID: "a1", Name: "read", Arguments: `{"path":"a"}`}, {ID: "a2", Name: "read", Arguments: `{"path":"b"}`}}},
	}, final: usageFinal(llm.FinishToolCalls)},
	"length":   {deltas: []llm.Delta{{Text: "Once upon a"}}, final: usageFinal(llm.FinishLength)},
	"fail-mid": {deltas: []llm.Delta{{Text: "Partial"}}, fail: &proto.Problem{Code: proto.CodeUnavailable, Message: "The provider stopped answering."}},
}

func respond(t *testing.T, name string, stream bool) *httptest.ResponseRecorder {
	t.Helper()
	a := answers[name]
	in := &proto.Inbound{Kind: proto.Anthropic, Model: "claude-opus-5-5", Stream: stream,
		Request: llm.Request{Messages: []llm.Message{{Role: llm.RoleUser, Content: "What is six times seven?"}}}}
	w := httptest.NewRecorder()
	r := Codec{}.Responder(w, in).(*responder)
	r.id = "msg_test"
	for _, d := range a.deltas {
		if err := r.Delta(d); err != nil {
			t.Fatal(err)
		}
	}
	if a.fail != nil {
		if err := r.Fail(*a.fail); err != nil {
			t.Fatal(err)
		}
	} else if err := r.Finish(a.final); err != nil {
		t.Fatal(err)
	}
	return w
}

func TestRespondStreamed(t *testing.T) {
	for name := range answers {
		t.Run(name, func(t *testing.T) {
			w := respond(t, name, true)
			if ct := w.Header().Get("Content-Type"); ct != "text/event-stream" {
				t.Errorf("content type %q", ct)
			}
			checkEventOrder(t, w.Body.String())
			golden(t, "respond-"+name+".sse", w.Body.String())
		})
	}
}

func TestRespondWhole(t *testing.T) {
	for name := range answers {
		t.Run(name, func(t *testing.T) {
			w := respond(t, name, false)
			golden(t, "respond-"+name+".json", w.Body.String())
			if answers[name].fail != nil {
				if w.Code != 529 {
					t.Errorf("status %d", w.Code)
				}
				return
			}
			var m message
			if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil || m.Type != "message" {
				t.Fatalf("not a message: %v", err)
			}
		})
	}
}

// checkEventOrder checks a stream against the protocol's event flow: one
// message_start, blocks with consecutive indexes that start, take deltas
// and stop one at a time, then message_delta and message_stop, or an error
// event that ends it.
func checkEventOrder(t *testing.T, body string) {
	t.Helper()
	sc := bufio.NewScanner(strings.NewReader(body))
	var events []map[string]any
	var names []string
	for sc.Scan() {
		line := sc.Text()
		if name, ok := strings.CutPrefix(line, "event: "); ok {
			names = append(names, name)
		}
		if data, ok := strings.CutPrefix(line, "data: "); ok {
			var ev map[string]any
			if err := json.Unmarshal([]byte(data), &ev); err != nil {
				t.Fatalf("bad data %q", data)
			}
			if ev["type"] != names[len(names)-1] {
				t.Fatalf("event %s carries type %v", names[len(names)-1], ev["type"])
			}
			events = append(events, ev)
		}
	}
	if len(events) == 0 || events[0]["type"] != "message_start" {
		t.Fatalf("stream does not open with message_start")
	}
	open, next := -1, 0
	for i, ev := range events[1:] {
		idx := -1
		if v, ok := ev["index"].(float64); ok {
			idx = int(v)
		}
		switch ev["type"] {
		case "content_block_start":
			if open != -1 || idx != next {
				t.Fatalf("event %d: block %d starts while %d is open, next is %d", i+1, idx, open, next)
			}
			open = idx
			next++
		case "content_block_delta":
			if idx != open {
				t.Fatalf("event %d: delta for %d while %d is open", i+1, idx, open)
			}
		case "content_block_stop":
			if idx != open {
				t.Fatalf("event %d: stop for %d while %d is open", i+1, idx, open)
			}
			open = -1
		case "message_delta":
			if open != -1 {
				t.Fatalf("message_delta while block %d is open", open)
			}
		case "error":
			if i+2 != len(events) {
				t.Fatalf("error event is not last")
			}
			return
		}
	}
	last := len(events) - 1
	if events[last]["type"] != "message_stop" || events[last-1]["type"] != "message_delta" {
		t.Fatalf("stream does not end with message_delta, message_stop")
	}
}

func TestRespondFailBeforeAnything(t *testing.T) {
	in := &proto.Inbound{Kind: proto.Anthropic, Model: "m", Stream: true}
	w := httptest.NewRecorder()
	r := Codec{}.Responder(w, in)
	if err := r.Fail(proto.Problem{Code: proto.CodeRateLimit, Message: "Slow down.", RetryAfter: 7}); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") != "7" {
		t.Fatalf("status %d retry %q", w.Code, w.Header().Get("Retry-After"))
	}
	var e errorBody
	if json.Unmarshal(w.Body.Bytes(), &e) != nil || e.Type != "error" || e.Error.Type != "rate_limit_error" || e.Error.Message != "Slow down." {
		t.Fatalf("body %s", w.Body)
	}
	if r.Delta(llm.Delta{Text: "late"}) == nil {
		t.Errorf("a failed answer took another delta")
	}
}

func TestRespondWholeCallWithoutFragments(t *testing.T) {
	in := &proto.Inbound{Kind: proto.Anthropic, Model: "m", Stream: true}
	w := httptest.NewRecorder()
	r := Codec{}.Responder(w, in)
	r.Delta(llm.Delta{ToolCalls: []llm.ToolCall{{Name: "now", Arguments: `{"tz":"UTC"}`}}})
	r.Finish(llm.Final{Finish: llm.FinishStop})
	body := w.Body.String()
	checkEventOrder(t, body)
	if !strings.Contains(body, `"partial_json":"{\"tz\":\"UTC\"}"`) || !strings.Contains(body, `"id":"toolu_`) || !strings.Contains(body, `"stop_reason":"tool_use"`) {
		t.Fatalf("call not written whole with an id and tool_use stop:\n%s", body)
	}
}

func TestWriteModelsAndCount(t *testing.T) {
	w := httptest.NewRecorder()
	Codec{}.WriteModels(w, []proto.ModelInfo{{ID: "oni/auto", Name: "Auto", Context: 200000, Created: 1764979200}, {ID: "anthropic/claude-opus-5-5"}})
	golden(t, "models.json", w.Body.String())
	w = httptest.NewRecorder()
	Codec{}.WriteCount(w, &proto.Inbound{}, 1234)
	if strings.TrimSpace(w.Body.String()) != `{"input_tokens":1234}` {
		t.Errorf("count %s", w.Body)
	}
}

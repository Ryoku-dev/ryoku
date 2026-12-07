package responses

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
)

// scenario is an answer as a provider stream would give it.
type scenario struct {
	name   string
	deltas []llm.Delta
	final  llm.Final
	fail   *proto.Problem
}

var usage42 = llm.Usage{Input: 1200, Output: 42, CacheRead: 1000, Reasoning: 12}

var scenarios = []scenario{
	{
		name:   "text",
		deltas: []llm.Delta{{Text: "Hello"}, {Text: ", world."}},
		final:  llm.Final{Finish: llm.FinishStop, Usage: usage42},
	},
	{
		name: "reasoning-text",
		deltas: []llm.Delta{
			{Reasoning: "The user greets me."},
			{Reasoning: " I greet back."},
			{Signature: "EqQBCkYIBxgCKkB"},
			{Text: "Hi!"},
		},
		final: llm.Final{Finish: llm.FinishStop, Usage: usage42},
	},
	{
		name: "tool-call",
		deltas: []llm.Delta{
			{ToolStart: &llm.ToolCall{ID: "toolu_01", Name: "exec_command"}},
			{ToolArgs: &llm.ToolArgDelta{Index: 0, ID: "toolu_01", Name: "exec_command", Fragment: `{"cmd":`}},
			{ToolArgs: &llm.ToolArgDelta{Index: 0, Fragment: `"ls"}`}},
			{ToolCalls: []llm.ToolCall{{ID: "toolu_01", Name: "exec_command", Arguments: `{"cmd":"ls"}`}}},
		},
		final: llm.Final{Finish: llm.FinishToolCalls, Usage: usage42},
	},
	{
		name: "parallel-calls",
		deltas: []llm.Delta{
			{Text: "Checking both."},
			{ToolStart: &llm.ToolCall{ID: "call_a", Name: "get_weather"}},
			{ToolStart: &llm.ToolCall{ID: "call_b", Name: "get_weather"}},
			{ToolCalls: []llm.ToolCall{
				{ID: "call_a", Name: "get_weather", Arguments: `{"city":"Paris"}`},
				{ID: "call_b", Name: "get_weather", Arguments: `{"city":"Oslo"}`},
			}},
		},
		final: llm.Final{Finish: llm.FinishToolCalls, Usage: usage42},
	},
	{
		name: "custom-call",
		deltas: []llm.Delta{
			{ToolStart: &llm.ToolCall{ID: "toolu_p", Name: "apply_patch"}},
			{ToolCalls: []llm.ToolCall{{ID: "toolu_p", Name: "apply_patch", Arguments: "*** Begin Patch\n*** End Patch\n"}}},
		},
		final: llm.Final{Finish: llm.FinishToolCalls, Usage: usage42},
	},
	{
		name:   "length",
		deltas: []llm.Delta{{Text: "The answer is lon"}},
		final:  llm.Final{Finish: llm.FinishLength, Usage: usage42},
	},
	{
		name:   "failure",
		deltas: []llm.Delta{{Text: "Partial"}},
		fail:   &proto.Problem{Status: 429, Code: proto.CodeRateLimit, Message: "Rate limit reached. Please try again in 2s."},
	},
}

// respondTo plays a scenario through the Responder for a client request
// offering a function tool, a custom tool and a namespaced tool.
func respondTo(t *testing.T, sc scenario, stream bool) *httptest.ResponseRecorder {
	t.Helper()
	body := `{"model":"oni/auto","input":"hi","stream":` + map[bool]string{true: "true", false: "false"}[stream] + `,
		"tools":[{"type":"function","name":"exec_command","parameters":{"type":"object"}},
		{"type":"custom","name":"apply_patch","format":{"type":"text"}},
		{"type":"namespace","name":"agents","tools":[{"type":"function","name":"spawn","parameters":{"type":"object"}}]}]}`
	in, p := New().Decode(http.Header{}, []byte(body))
	if p != nil {
		t.Fatal(p.Message)
	}
	rec := httptest.NewRecorder()
	r := New().Responder(rec, in)
	for _, d := range sc.deltas {
		if err := r.Delta(d); err != nil {
			t.Fatal(err)
		}
	}
	if sc.fail != nil {
		r.Fail(*sc.fail)
	} else if err := r.Finish(sc.final); err != nil {
		t.Fatal(err)
	}
	return rec
}

func TestResponderGolden(t *testing.T) {
	for _, sc := range scenarios {
		for _, stream := range []bool{true, false} {
			mode := "whole"
			if stream {
				mode = "stream"
			}
			t.Run(sc.name+"-"+mode, func(t *testing.T) {
				stableIDs(t)
				rec := respondTo(t, sc, stream)
				got := rec.Body.Bytes()
				if !stream {
					var v any
					if err := json.Unmarshal(got, &v); err != nil {
						t.Fatalf("whole answer is not JSON: %s", got)
					}
					got = indentJSON(t, v)
				}
				header := rec.Result().Status + " " + rec.Header().Get("Content-Type") + "\n"
				golden(t, "respond-"+sc.name+"-"+mode+".txt", append([]byte(header), got...))
			})
		}
	}
}

// TestResponderStreamIsWellFormed checks what every official client relies
// on: rising sequence numbers, every item added is done once with the same
// id, deltas add up to the done values, and the closing response lists every
// done item.
func TestResponderStreamIsWellFormed(t *testing.T) {
	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			events := parseEvents(t, respondTo(t, sc, true).Body.String())
			if events[0].name != "response.created" || events[1].name != "response.in_progress" {
				t.Fatalf("stream starts with %s, %s", events[0].name, events[1].name)
			}
			added := map[float64]string{}
			done := map[float64]bool{}
			text := map[string]string{}
			var doneItems int
			for i, e := range events {
				if e.data["type"] != e.name {
					t.Errorf("event %d is named %s but typed %v", i, e.name, e.data["type"])
				}
				if seq, _ := e.data["sequence_number"].(float64); int(seq) != i {
					t.Errorf("event %d has sequence number %v", i, e.data["sequence_number"])
				}
				switch e.name {
				case "response.output_item.added":
					idx := e.data["output_index"].(float64)
					if _, dup := added[idx]; dup {
						t.Errorf("output index %v added twice", idx)
					}
					added[idx] = e.data["item"].(map[string]any)["id"].(string)
				case "response.output_text.delta", "response.function_call_arguments.delta", "response.custom_tool_call_input.delta", "response.reasoning_summary_text.delta":
					id := e.data["item_id"].(string)
					if done[e.data["output_index"].(float64)] {
						t.Errorf("delta for %s after its item was done", id)
					}
					text[id] += e.data["delta"].(string)
				case "response.output_text.done", "response.reasoning_summary_text.done":
					if id := e.data["item_id"].(string); text[id] != e.data["text"] {
						t.Errorf("%s text %q does not match its deltas %q", e.name, e.data["text"], text[id])
					}
				case "response.function_call_arguments.done":
					if id := e.data["item_id"].(string); text[id] != e.data["arguments"] {
						t.Errorf("arguments %q do not match their deltas %q", e.data["arguments"], text[id])
					}
				case "response.custom_tool_call_input.done":
					if id := e.data["item_id"].(string); text[id] != e.data["input"] {
						t.Errorf("input %q does not match its deltas %q", e.data["input"], text[id])
					}
				case "response.output_item.done":
					idx := e.data["output_index"].(float64)
					item := e.data["item"].(map[string]any)
					if added[idx] != item["id"] {
						t.Errorf("item done at %v has id %v, added as %v", idx, item["id"], added[idx])
					}
					if done[idx] {
						t.Errorf("output index %v done twice", idx)
					}
					done[idx] = true
					doneItems++
				}
			}
			last := events[len(events)-1]
			want := "response.completed"
			switch {
			case sc.fail != nil:
				want = "response.failed"
			case sc.final.Finish == llm.FinishLength:
				want = "response.incomplete"
			}
			if last.name != want {
				t.Fatalf("stream ends with %s, want %s", last.name, want)
			}
			output := last.data["response"].(map[string]any)["output"].([]any)
			if len(output) != doneItems {
				t.Errorf("closing response lists %d items, %d were done", len(output), doneItems)
			}
			if sc.fail == nil && len(added) != len(done) {
				t.Errorf("%d items added but %d done", len(added), len(done))
			}
		})
	}
}

func TestResponderNamesCallsTheClientsWay(t *testing.T) {
	stableIDs(t)
	sc := scenario{
		deltas: []llm.Delta{
			{ToolCalls: []llm.ToolCall{{ID: "c1", Name: "agents__spawn", Arguments: `{}`}}},
			{ToolCalls: []llm.ToolCall{{ID: "c2", Name: "apply_patch", Arguments: "patch text"}}},
		},
		final: llm.Final{Finish: llm.FinishToolCalls},
	}
	var resp struct {
		Output []map[string]any `json:"output"`
	}
	if err := json.Unmarshal(respondTo(t, sc, false).Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Output) != 2 {
		t.Fatalf("got %d items", len(resp.Output))
	}
	if fc := resp.Output[0]; fc["type"] != "function_call" || fc["name"] != "spawn" || fc["namespace"] != "agents" {
		t.Errorf("namespaced call came back as %v", fc)
	}
	if ct := resp.Output[1]; ct["type"] != "custom_tool_call" || ct["input"] != "patch text" || ct["call_id"] != "c2" {
		t.Errorf("custom call came back as %v", ct)
	}
}

func TestResponderFailBeforeAnythingIsAnHTTPError(t *testing.T) {
	in, _ := New().Decode(http.Header{}, []byte(`{"model":"m","input":"hi","stream":true}`))
	rec := httptest.NewRecorder()
	New().Responder(rec, in).Fail(proto.Problem{Code: proto.CodeRateLimit, Message: "Slow down.", RetryAfter: 3})
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "3" {
		t.Fatalf("status %d, Retry-After %q", rec.Code, rec.Header().Get("Retry-After"))
	}
	var body struct {
		Error struct {
			Message, Type, Code string
		}
	}
	if json.Unmarshal(rec.Body.Bytes(), &body) != nil || body.Error.Message != "Slow down." || body.Error.Code != "rate_limit_exceeded" {
		t.Fatalf("error body %s", rec.Body)
	}
	if strings.Contains(rec.Header().Get("Content-Type"), "event-stream") {
		t.Fatal("an error before any answer must not open a stream")
	}
}

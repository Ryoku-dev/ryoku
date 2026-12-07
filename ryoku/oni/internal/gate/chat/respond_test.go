package chat

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
)

// answer is what a responder is told: deltas, then a finish or a failure.
type answer struct {
	deltas []llm.Delta
	final  llm.Final
	fail   *proto.Problem
}

var usage = llm.Usage{Input: 120, Output: 30, CacheRead: 100, CacheWrite: 8, Reasoning: 5}

var answers = map[string]answer{
	"text": {
		deltas: []llm.Delta{{Text: "Hel"}, {Text: "lo <b>"}},
		final:  llm.Final{Model: "local/qwen", Finish: llm.FinishStop, Usage: usage},
	},
	"reasoning-then-text": {
		deltas: []llm.Delta{{Reasoning: "Think "}, {Reasoning: "first.", Signature: "sig"}, {Text: "Answer."}},
		final:  llm.Final{Model: "local/qwen", Finish: llm.FinishStop, Usage: usage},
	},
	"tool-call": {
		deltas: []llm.Delta{
			{Text: "Reading."},
			{ToolStart: &llm.ToolCall{ID: "call_1", Name: "read"}},
			{ToolArgs: &llm.ToolArgDelta{Index: 0, ID: "call_1", Name: "read", Fragment: `{"path":`}},
			{ToolArgs: &llm.ToolArgDelta{Index: 0, ID: "call_1", Name: "read", Fragment: `"a.txt"}`}},
			{ToolCalls: []llm.ToolCall{{ID: "call_1", Name: "read", Arguments: `{"path":"a.txt"}`}}},
		},
		final: llm.Final{Model: "local/qwen", Finish: llm.FinishToolCalls, Usage: usage},
	},
	"parallel-tool-calls": {
		deltas: []llm.Delta{
			{ToolStart: &llm.ToolCall{ID: "call_a", Name: "read"}},
			{ToolStart: &llm.ToolCall{ID: "call_b", Name: "list"}},
			{ToolCalls: []llm.ToolCall{{ID: "call_a", Name: "read", Arguments: `{"path":"a"}`}, {ID: "call_b", Name: "list", Arguments: `{"dir":"."}`}}},
		},
		final: llm.Final{Model: "local/qwen", Finish: llm.FinishStop, Usage: usage},
	},
	"custom-tool-call": {
		deltas: []llm.Delta{
			{ToolStart: &llm.ToolCall{ID: "call_p", Name: "apply_patch"}},
			{ToolCalls: []llm.ToolCall{{ID: "call_p", Name: "apply_patch", Arguments: "*** Begin Patch\n*** End Patch"}}},
		},
		final: llm.Final{Model: "local/qwen", Finish: llm.FinishToolCalls, Usage: usage},
	},
	"length-stop": {
		deltas: []llm.Delta{{Text: "Cut off"}},
		final:  llm.Final{Model: "local/qwen", Finish: llm.FinishLength, Usage: usage},
	},
	"failure-in-stream": {
		deltas: []llm.Delta{{Text: "Partial"}},
		fail:   &proto.Problem{Code: proto.CodeRateLimit, Message: "The provider is rate limited.", RetryAfter: 30},
	},
	"failure-before-answer": {
		fail: &proto.Problem{Code: proto.CodeUnavailable, Message: "No model can take this request now."},
	},
}

func respond(t *testing.T, a answer, stream bool) *httptest.ResponseRecorder {
	t.Helper()
	in := decodeOK(t, nil, fmt.Sprintf(`{"model":"oni/auto","stream":%v,"stream_options":{"include_usage":true},"messages":[{"role":"user","content":"hi"}],"tools":[{"type":"custom","custom":{"name":"apply_patch"}}]}`, stream))
	recorder := httptest.NewRecorder()
	responder := testCodec().Responder(recorder, in)
	for _, delta := range a.deltas {
		if err := responder.Delta(delta); err != nil {
			t.Fatal(err)
		}
	}
	if a.fail != nil {
		if err := responder.Fail(*a.fail); err != nil {
			t.Fatal(err)
		}
	} else if err := responder.Finish(a.final); err != nil {
		t.Fatal(err)
	}
	return recorder
}

func TestResponderGolden(t *testing.T) {
	for name, a := range answers {
		for _, stream := range []bool{true, false} {
			mode := "whole"
			if stream {
				mode = "stream"
			}
			t.Run(name+"/"+mode, func(t *testing.T) {
				recorder := respond(t, a, stream)
				got := fmt.Sprintf("%d %s\n%s", recorder.Code, recorder.Header().Get("Content-Type"), recorder.Body.String())
				golden(t, "respond-"+name+"-"+mode+".txt", []byte(got))
			})
		}
	}
}

// assembled is a streamed answer put together the way OpenAI's SDKs do:
// content and reasoning appended, tool calls gathered by index.
type assembled struct {
	Content   string
	Reasoning string
	Calls     []assembledCall
	Finish    string
	Usage     *usageOut
	Done      bool
	Error     string
}

type assembledCall struct {
	ID, Type, Name, Arguments string
}

func assemble(t *testing.T, body string) assembled {
	t.Helper()
	var out assembled
	for _, line := range strings.Split(body, "\n") {
		data, ok := strings.CutPrefix(line, "data: ")
		if !ok {
			continue
		}
		if data == "[DONE]" {
			out.Done = true
			continue
		}
		var chunk struct {
			Object  string `json:"object"`
			Choices []struct {
				Delta struct {
					Content          *string `json:"content"`
					ReasoningContent string  `json:"reasoning_content"`
					ToolCalls        []struct {
						Index    int    `json:"index"`
						ID       string `json:"id"`
						Type     string `json:"type"`
						Function *struct {
							Name      string `json:"name"`
							Arguments string `json:"arguments"`
						} `json:"function"`
						Custom *struct {
							Name  string `json:"name"`
							Input string `json:"input"`
						} `json:"custom"`
					} `json:"tool_calls"`
				} `json:"delta"`
				FinishReason *string `json:"finish_reason"`
			} `json:"choices"`
			Usage *usageOut `json:"usage"`
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			t.Fatalf("a chunk is not JSON: %s", data)
		}
		if chunk.Error != nil {
			out.Error = chunk.Error.Message
			continue
		}
		if chunk.Object != "chat.completion.chunk" {
			t.Fatalf("a chunk has the object %q", chunk.Object)
		}
		if chunk.Usage != nil {
			out.Usage = chunk.Usage
		}
		for _, choice := range chunk.Choices {
			if choice.Delta.Content != nil {
				out.Content += *choice.Delta.Content
			}
			out.Reasoning += choice.Delta.ReasoningContent
			for _, call := range choice.Delta.ToolCalls {
				for len(out.Calls) <= call.Index {
					out.Calls = append(out.Calls, assembledCall{})
				}
				target := &out.Calls[call.Index]
				if call.ID != "" {
					target.ID = call.ID
				}
				if call.Type != "" {
					target.Type = call.Type
				}
				if call.Function != nil {
					target.Name += call.Function.Name
					target.Arguments += call.Function.Arguments
				}
				if call.Custom != nil {
					target.Name += call.Custom.Name
					target.Arguments += call.Custom.Input
				}
			}
			if choice.FinishReason != nil {
				out.Finish = *choice.FinishReason
			}
		}
	}
	return out
}

func TestStreamedAndWholeAnswersAgree(t *testing.T) {
	for name, a := range answers {
		if a.fail != nil {
			continue
		}
		t.Run(name, func(t *testing.T) {
			streamed := assemble(t, respond(t, a, true).Body.String())
			var whole struct {
				Choices []struct {
					Message struct {
						Content          *string `json:"content"`
						ReasoningContent string  `json:"reasoning_content"`
						ToolCalls        []struct {
							ID       string `json:"id"`
							Type     string `json:"type"`
							Function *struct {
								Name      string `json:"name"`
								Arguments string `json:"arguments"`
							} `json:"function"`
							Custom *struct {
								Name  string `json:"name"`
								Input string `json:"input"`
							} `json:"custom"`
						} `json:"tool_calls"`
					} `json:"message"`
					FinishReason string `json:"finish_reason"`
				} `json:"choices"`
				Usage *usageOut `json:"usage"`
			}
			if err := json.Unmarshal(respond(t, a, false).Body.Bytes(), &whole); err != nil {
				t.Fatal(err)
			}
			message := whole.Choices[0].Message
			content := ""
			if message.Content != nil {
				content = *message.Content
			}
			var calls []assembledCall
			for _, call := range message.ToolCalls {
				if call.Function != nil {
					calls = append(calls, assembledCall{call.ID, call.Type, call.Function.Name, call.Function.Arguments})
				} else {
					calls = append(calls, assembledCall{call.ID, call.Type, call.Custom.Name, call.Custom.Input})
				}
			}
			if !streamed.Done || streamed.Content != content || streamed.Reasoning != message.ReasoningContent || streamed.Finish != whole.Choices[0].FinishReason {
				t.Fatalf("streamed %#v, whole %#v", streamed, whole)
			}
			if fmt.Sprint(streamed.Calls) != fmt.Sprint(calls) {
				t.Fatalf("streamed calls %#v, whole calls %#v", streamed.Calls, calls)
			}
			if *streamed.Usage != *whole.Usage || streamed.Usage.PromptTokensDetails.CachedTokens != 100 || streamed.Usage.CompletionTokensDetails.ReasoningTokens != 5 || streamed.Usage.TotalTokens != 150 {
				t.Fatalf("usage streamed %#v, whole %#v", streamed.Usage, whole.Usage)
			}
		})
	}
}

func TestToolCallsReportToolCallsEvenWhenTheProviderSaidStop(t *testing.T) {
	streamed := assemble(t, respond(t, answers["parallel-tool-calls"], true).Body.String())
	if streamed.Finish != "tool_calls" || len(streamed.Calls) != 2 || streamed.Calls[1].Arguments != `{"dir":"."}` {
		t.Fatalf("answer = %#v", streamed)
	}
}

func TestUsageChunkOnlyWhenAsked(t *testing.T) {
	in := decodeOK(t, nil, `{"model":"m","stream":true,"messages":[{"role":"user","content":"hi"}]}`)
	recorder := httptest.NewRecorder()
	responder := testCodec().Responder(recorder, in)
	_ = responder.Delta(llm.Delta{Text: "ok"})
	_ = responder.Finish(llm.Final{Finish: llm.FinishStop, Usage: usage})
	if streamed := assemble(t, recorder.Body.String()); streamed.Usage != nil || !streamed.Done {
		t.Fatalf("usage was sent unasked: %s", recorder.Body.String())
	}
}

func TestFailuresUseOpenAIShapes(t *testing.T) {
	before := respond(t, answers["failure-before-answer"], true)
	if before.Code != http.StatusServiceUnavailable || strings.Contains(before.Body.String(), "data:") || !strings.Contains(before.Body.String(), `"type":"service_unavailable_error"`) {
		t.Fatalf("failure before the answer = %d %s", before.Code, before.Body.String())
	}
	during := respond(t, answers["failure-in-stream"], true)
	streamed := assemble(t, during.Body.String())
	if during.Code != http.StatusOK || streamed.Error != "The provider is rate limited." || streamed.Done || streamed.Content != "Partial" {
		t.Fatalf("failure in the stream = %#v", streamed)
	}
	whole := respond(t, answers["failure-in-stream"], false)
	if whole.Code != http.StatusTooManyRequests || whole.Header().Get("Retry-After") != "30" || !strings.Contains(whole.Body.String(), `"code":"rate_limit_exceeded"`) {
		t.Fatalf("failure of a whole answer = %d %v %s", whole.Code, whole.Header(), whole.Body.String())
	}
}

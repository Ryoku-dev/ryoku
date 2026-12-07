package chat

import (
	"encoding/json"
	"strings"
	"testing"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/gate/textcalls"
	"ryoku/oni/internal/llm"
)

var nativeTarget = proto.Target{BaseURL: "http://127.0.0.1:1/v1", Model: "m", Abilities: proto.Abilities{Tools: true}}

func TestStreamParsesReasoningUsageAndSplitToolArguments(t *testing.T) {
	body := sse(
		`{"choices":[{"delta":{"role":"assistant","reasoning_content":"think "}}]}`,
		`{"choices":[{"delta":{"content":"done"}}]}`,
		`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_1","function":{"name":"search","arguments":"{\"q\":"}}]}}]}`,
		`{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\"ryoku\"}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":11,"completion_tokens":7}}`,
		`[DONE]`,
	)
	req := llm.Request{Tools: []llm.Tool{{Name: "search", Parameters: json.RawMessage(`{"type":"object"}`)}}}
	stream := testCodec().Stream(response(body), req, nativeTarget)
	deltas, err := collect(t, stream)
	if err != nil {
		t.Fatal(err)
	}
	if len(deltas) != 6 {
		t.Fatalf("deltas = %#v", deltas)
	}
	if deltas[0].Reasoning != "think " || deltas[1].Text != "done" || deltas[2].ToolStart == nil || deltas[2].ToolStart.Name != "search" || deltas[2].ToolStart.ID != "call_1" {
		t.Fatalf("unexpected text and start deltas: %#v", deltas)
	}
	if deltas[3].ToolArgs == nil || deltas[3].ToolArgs.Fragment != `{"q":` || deltas[4].ToolArgs == nil || deltas[4].ToolArgs.Fragment != `"ryoku"}` || deltas[4].ToolArgs.ID != "call_1" {
		t.Fatalf("argument fragments = %#v %#v", deltas[3], deltas[4])
	}
	if got := deltas[5].ToolCalls; len(got) != 1 || got[0].ID != "call_1" || got[0].Name != "search" || got[0].Arguments != `{"q":"ryoku"}` {
		t.Fatalf("tool calls = %#v", got)
	}
	final := stream.Final()
	if final.Finish != llm.FinishToolCalls || final.Usage.Input != 11 || final.Usage.Output != 7 || final.Usage.Estimated {
		t.Fatalf("final = %#v", final)
	}
}

func TestStreamRecordedProviders(t *testing.T) {
	for _, name := range []string{"openai-parallel", "deepseek-reasoning", "llamacpp-timings"} {
		t.Run(name, func(t *testing.T) {
			stream := testCodec().Stream(response(string(fixture(t, name+".sse"))), llm.Request{}, nativeTarget)
			deltas, err := collect(t, stream)
			if err != nil {
				t.Fatal(err)
			}
			golden(t, "stream-"+name+".json", indent(t, map[string]any{"deltas": deltas, "final": stream.Final()}))
		})
	}
}

func TestStreamKeepsParallelCallsApartAndCountsTheCache(t *testing.T) {
	stream := testCodec().Stream(response(string(fixture(t, "openai-parallel.sse"))), llm.Request{}, nativeTarget)
	deltas, err := collect(t, stream)
	if err != nil {
		t.Fatal(err)
	}
	pieces := map[string]string{}
	var whole []llm.ToolCall
	for _, delta := range deltas {
		if delta.ToolArgs != nil {
			pieces[delta.ToolArgs.ID] += delta.ToolArgs.Fragment
		}
		whole = append(whole, delta.ToolCalls...)
	}
	if pieces["call_read"] != `{"path":"a.txt"}` || pieces["call_list"] != `{"dir":"src"}` {
		t.Fatalf("fragments were mixed up between calls: %#v", pieces)
	}
	if len(whole) != 2 || whole[0].Name != "read" || whole[1].Name != "list" || whole[1].Arguments != `{"dir":"src"}` {
		t.Fatalf("whole calls = %#v", whole)
	}
	final := stream.Final()
	if final.Usage.Input != 1200 || final.Usage.CacheRead != 1024 || final.Usage.Reasoning != 12 || final.Model != "gpt-6.2-astra" {
		t.Fatalf("final = %#v", final)
	}
}

func TestStreamCacheAccounting(t *testing.T) {
	for name, tc := range map[string]struct {
		usage              string
		input, read, wrote int
	}{
		"OpenAI details":  {`{"prompt_tokens":240,"completion_tokens":16,"prompt_tokens_details":{"cached_tokens":150}}`, 240, 150, 0},
		"DeepSeek hits":   {`{"prompt_tokens":240,"completion_tokens":16,"prompt_cache_hit_tokens":150}`, 240, 150, 0},
		"OpenRouter":      {`{"prompt_tokens":240,"completion_tokens":16,"prompt_tokens_details":{"cached_tokens":100,"cache_write_tokens":40}}`, 240, 100, 40},
		"Anthropic names": {`{"input_tokens":90,"output_tokens":16,"cache_read_input_tokens":100,"cache_creation_input_tokens":50}`, 240, 100, 50},
	} {
		var in usageIn
		if err := json.Unmarshal([]byte(tc.usage), &in); err != nil {
			t.Fatal(err)
		}
		if got := in.usage(); got.Input != tc.input || got.Output != 16 || got.CacheRead != tc.read || got.CacheWrite != tc.wrote {
			t.Errorf("%s: usage = %#v", name, got)
		}
	}
}

func TestStreamCountsLlamaCacheAndEndsWithoutTerminator(t *testing.T) {
	stream := testCodec().Stream(response(string(fixture(t, "llamacpp-timings.sse"))), llm.Request{}, nativeTarget)
	deltas, err := collect(t, stream)
	if err != nil {
		t.Fatal(err)
	}
	var text, reasoning string
	for _, delta := range deltas {
		text += delta.Text
		reasoning += delta.Reasoning
	}
	final := stream.Final()
	if text != "Hello" || reasoning != "short" || final.Finish != llm.FinishLength || final.Usage.CacheRead != 100 || final.Usage.Input != 120 {
		t.Fatalf("text %q, reasoning %q, final %#v", text, reasoning, final)
	}
}

func TestStreamReadsTheThreeReasoningSpellings(t *testing.T) {
	body := sse(`{"choices":[{"delta":{"reasoning_content":"a"}}]}`, `{"choices":[{"delta":{"reasoning":"b"}}]}`, `{"choices":[{"delta":{"thinking":"c"}}]}`, `[DONE]`)
	deltas, err := collect(t, testCodec().Stream(response(body), llm.Request{}, nativeTarget))
	if err != nil {
		t.Fatal(err)
	}
	var reasoning string
	for _, delta := range deltas {
		reasoning += delta.Reasoning
	}
	if reasoning != "abc" {
		t.Fatalf("reasoning = %q", reasoning)
	}
}

func TestStreamFailsOnAProviderError(t *testing.T) {
	deltas, err := collect(t, testCodec().Stream(response(string(fixture(t, "error-midstream.sse"))), llm.Request{}, nativeTarget))
	if err == nil || !strings.Contains(err.Error(), "Rate limit reached") {
		t.Fatalf("error = %v", err)
	}
	if len(deltas) != 1 || deltas[0].Text != "Partial" {
		t.Fatalf("deltas before the error = %#v", deltas)
	}
}

func TestStreamReadsAWholeCompletionFromAServerThatIgnoredStream(t *testing.T) {
	body := `{"id":"x","object":"chat.completion","model":"m1","choices":[{"index":0,"message":{"role":"assistant","content":"hi","tool_calls":[{"id":"c1","type":"function","function":{"name":"read","arguments":"{}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":5,"completion_tokens":2}}`
	stream := testCodec().Stream(response(body), llm.Request{}, nativeTarget)
	deltas, err := collect(t, stream)
	if err != nil {
		t.Fatal(err)
	}
	if len(deltas) != 4 || deltas[0].Text != "hi" || deltas[1].ToolStart == nil || deltas[2].ToolArgs == nil || len(deltas[3].ToolCalls) != 1 || deltas[3].ToolCalls[0].Arguments != "{}" {
		t.Fatalf("deltas = %#v", deltas)
	}
	if final := stream.Final(); final.Model != "m1" || final.Usage.Input != 5 || final.Finish != llm.FinishToolCalls {
		t.Fatalf("final = %#v", final)
	}
}

func TestStreamWithoutUsageEstimatesTheOutput(t *testing.T) {
	stream := testCodec().Stream(response(sse(`{"choices":[{"delta":{"content":"12345678"},"finish_reason":"stop"}]}`)), llm.Request{}, nativeTarget)
	if _, err := collect(t, stream); err != nil {
		t.Fatal(err)
	}
	if final := stream.Final(); !final.Usage.Estimated || final.Usage.Output != 2 || final.Finish != llm.FinishStop {
		t.Fatalf("final = %#v", final)
	}
}

func TestStreamGivesCustomToolCallsAsFreeText(t *testing.T) {
	req := llm.Request{Tools: []llm.Tool{{Kind: llm.ToolCustom, Name: "apply_patch"}}}
	wrapped := sse(
		`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c1","function":{"name":"apply_patch","arguments":"{\"input\":"}}]}}]}`,
		`{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\"*** Begin Patch\"}"}}]},"finish_reason":"tool_calls"}]}`,
		`[DONE]`,
	)
	deltas, err := collect(t, testCodec().Stream(response(wrapped), req, nativeTarget))
	if err != nil {
		t.Fatal(err)
	}
	if len(deltas) != 2 || deltas[0].ToolStart == nil || deltas[1].ToolCalls[0].Arguments != "*** Begin Patch" {
		t.Fatalf("a wrapped custom call = %#v", deltas)
	}

	req.Origin = &llm.Origin{Protocol: protocolName, Raw: []byte(`{}`)}
	native := sse(
		`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c1","type":"custom","custom":{"name":"apply_patch","input":"*** Begin"}}]}}]}`,
		`{"choices":[{"delta":{"tool_calls":[{"index":0,"type":"custom","custom":{"input":" Patch"}}]},"finish_reason":"tool_calls"}]}`,
		`[DONE]`,
	)
	deltas, err = collect(t, testCodec().Stream(response(native), req, nativeTarget))
	if err != nil {
		t.Fatal(err)
	}
	var whole []llm.ToolCall
	for _, delta := range deltas {
		whole = append(whole, delta.ToolCalls...)
	}
	if len(whole) != 1 || whole[0].Arguments != "*** Begin Patch" {
		t.Fatalf("a native custom call = %#v", deltas)
	}
}

func TestTextDialectReadsCallsOutOfTheText(t *testing.T) {
	tools := []llm.Tool{{Name: "read", Parameters: json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"}}}`)}}
	body := sse(
		`{"choices":[{"delta":{"content":"Let me look. <tool_call>{\"name\":\"read\","}}]}`,
		`{"choices":[{"delta":{"content":"\"arguments\":{\"path\":\"a.txt\"}}</tool_call>"}}]}`,
		`{"choices":[{"delta":{},"finish_reason":"stop"}]}`,
		`[DONE]`,
	)
	dialect := nativeTarget
	dialect.Abilities.ToolDialect = textcalls.Hermes
	for name, tc := range map[string]struct {
		req    llm.Request
		target proto.Target
		scans  bool
	}{
		"text dialect":                   {llm.Request{Tools: tools}, dialect, true},
		"text dialect for a chat client": {llm.Request{Tools: tools, Origin: &llm.Origin{Protocol: protocolName, Raw: []byte(`{}`)}}, dialect, true},
		"native model":                   {llm.Request{Tools: tools}, nativeTarget, false},
		"native named":                   {llm.Request{Tools: tools}, proto.Target{Abilities: proto.Abilities{ToolDialect: textcalls.Native}}, false},
		"no tools offered":               {llm.Request{}, dialect, false},
	} {
		t.Run(name, func(t *testing.T) {
			stream := testCodec().Stream(response(body), tc.req, tc.target)
			deltas, err := collect(t, stream)
			if err != nil {
				t.Fatal(err)
			}
			var text string
			var calls []llm.ToolCall
			for _, delta := range deltas {
				text += delta.Text
				calls = append(calls, delta.ToolCalls...)
			}
			if !tc.scans {
				if len(calls) != 0 || !strings.Contains(text, "<tool_call>") {
					t.Fatalf("a native answer was scanned: text %q, calls %#v", text, calls)
				}
				return
			}
			if strings.TrimSpace(text) != "Let me look." || len(calls) != 1 || calls[0].Name != "read" || calls[0].Arguments != `{"path":"a.txt"}` {
				t.Fatalf("text %q, calls %#v", text, calls)
			}
			if final := stream.Final(); final.Finish != llm.FinishToolCalls {
				t.Fatalf("finish = %q", final.Finish)
			}
		})
	}
}

func TestObserveReportsWhatStreamReports(t *testing.T) {
	for _, name := range []string{"openai-parallel", "deepseek-reasoning", "llamacpp-timings"} {
		body := fixture(t, name+".sse")
		stream := testCodec().Stream(response(string(body)), llm.Request{}, nativeTarget)
		if _, err := collect(t, stream); err != nil {
			t.Fatal(err)
		}
		observer := testCodec().Observe(true)
		for i := 0; i < len(body); i += 7 {
			_, _ = observer.Write(body[i:min(i+7, len(body))])
		}
		if got, want := observer.Final(), stream.Final(); got != want {
			t.Errorf("%s: observed %#v, streamed %#v", name, got, want)
		}
	}
	whole := testCodec().Observe(false)
	_, _ = whole.Write([]byte(`{"model":"m1","choices":[{"index":0,"message":{"content":"hi"},"finish_reason":"length"}],"usage":{"prompt_tokens":5,"completion_tokens":2,"prompt_tokens_details":{"cached_tokens":3}}}`))
	if final := whole.Final(); final.Model != "m1" || final.Finish != llm.FinishLength || final.Usage.CacheRead != 3 || final.Usage.Input != 5 {
		t.Fatalf("whole answer observed as %#v", final)
	}
}

func FuzzStream(f *testing.F) {
	f.Add(sse(`{"choices":[{"delta":{"content":"hi"}}]}`, `[DONE]`))
	f.Add(sse(`{"choices":[{"delta":{"tool_calls":[{"index":3,"function":{"arguments":"{"}}]}}]}`))
	f.Add(`{"choices":[{"message":{"content":"x"}}]}`)
	f.Add("data: {\"error\":\"nope\"}\n\n")
	f.Fuzz(func(t *testing.T, body string) {
		req := llm.Request{Tools: []llm.Tool{{Name: "read"}, {Kind: llm.ToolCustom, Name: "patch"}}}
		own := req
		own.Origin = &llm.Origin{Protocol: protocolName, Raw: []byte(`{}`)}
		for _, run := range []struct {
			req    llm.Request
			target proto.Target
		}{{req, nativeTarget}, {req, proto.Target{Abilities: proto.Abilities{ToolDialect: textcalls.XMLFn}}}, {own, nativeTarget}} {
			stream := testCodec().Stream(response(body), run.req, run.target)
			var joined []byte
			for range 10000 {
				delta, err := stream.Next()
				if err != nil {
					break
				}
				joined = append(joined, delta.Raw...)
			}
			if !strings.HasPrefix(body, string(joined)) {
				t.Fatalf("the deltas carry bytes the provider did not send in that order: %q", joined)
			}
			_ = stream.Final()
			_ = stream.Close()
		}
	})
}

package responses

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
)

var providerStreams = []string{
	"openai-reasoning-text.sse",
	"openai-parallel-calls.sse",
	"openai-custom-call.sse",
	"openai-incomplete.sse",
	"openai-failed.sse",
	"openai-truncated.sse",
}

func TestStreamGolden(t *testing.T) {
	for _, name := range providerStreams {
		t.Run(name, func(t *testing.T) {
			deltas, final, err := drain(t, New().Stream(sseResponse(fixture(t, name)), llm.Request{}, fullTarget))
			result := map[string]any{"deltas": deltas, "final": final}
			if err != nil {
				result["error"] = err.Error()
				var p *proto.Problem
				if errors.As(err, &p) {
					result["code"] = p.Code
				}
			}
			golden(t, "stream-"+strings.TrimSuffix(name, ".sse")+".json", indentJSON(t, result))
		})
	}
}

func TestStreamReadsWhatMatters(t *testing.T) {
	deltas, final, err := drain(t, New().Stream(sseResponse(fixture(t, "openai-reasoning-text.sse")), llm.Request{}, fullTarget))
	if err != nil {
		t.Fatal(err)
	}
	var text, reasoning, sig string
	for _, d := range deltas {
		text += d.Text
		reasoning += d.Reasoning
		sig += d.Signature
	}
	if text != "Hello there!" || reasoning != "**Planning**\n\nThe user wants a greeting.\n\nKeep it short." || sig != "rs_68af01@gAAAAABo_sealed_blob_1" {
		t.Fatalf("text %q reasoning %q signature %q", text, reasoning, sig)
	}
	want := llm.Usage{Input: 1520, Output: 96, CacheRead: 1280, Reasoning: 64}
	if final.Usage != want || final.Finish != llm.FinishStop || final.Model != "gpt-5.5-2026-04-01" {
		t.Fatalf("final %+v", final)
	}

	deltas, final, _ = drain(t, New().Stream(sseResponse(fixture(t, "openai-parallel-calls.sse")), llm.Request{}, fullTarget))
	var calls []llm.ToolCall
	args := map[int]string{}
	for _, d := range deltas {
		calls = append(calls, d.ToolCalls...)
		if d.ToolArgs != nil {
			args[d.ToolArgs.Index] += d.ToolArgs.Fragment
		}
	}
	if len(calls) != 2 || calls[1].ID != "call_B2" || calls[1].Arguments != `{"city":"Oslo"}` || args[1] != `{"city":"Oslo"}` || final.Finish != llm.FinishToolCalls {
		t.Fatalf("calls %+v args %v finish %s", calls, args, final.Finish)
	}
}

func TestStreamFailureAndCutoff(t *testing.T) {
	_, _, err := drain(t, New().Stream(sseResponse(fixture(t, "openai-failed.sse")), llm.Request{}, fullTarget))
	var p *proto.Problem
	if !errors.As(err, &p) || p.Code != proto.CodeRateLimit || !strings.Contains(p.Message, "try again in 2s") {
		t.Fatalf("failed stream gave %v", err)
	}
	deltas, final, err := drain(t, New().Stream(sseResponse(fixture(t, "openai-truncated.sse")), llm.Request{}, fullTarget))
	var text string
	for _, d := range deltas {
		text += d.Text
	}
	if err != nil || text != "Cut short here" || final.Finish != llm.FinishStop || !final.Usage.Estimated {
		t.Fatalf("cut-off stream: err %v text %q final %+v", err, text, final)
	}
}

func TestStreamWholeObject(t *testing.T) {
	resp := &http.Response{Header: http.Header{"Content-Type": {"application/json; charset=utf-8"}}, Body: io.NopCloser(bytes.NewReader(fixture(t, "openai-whole.json")))}
	deltas, final, err := drain(t, New().Stream(resp, llm.Request{}, fullTarget))
	if err != nil {
		t.Fatal(err)
	}
	var text string
	var calls int
	for _, d := range deltas {
		text += d.Text
		calls += len(d.ToolCalls)
	}
	if text != "Hello there!" || calls != 1 || final.Finish != llm.FinishToolCalls || final.Usage.Input != 1520 {
		t.Fatalf("text %q calls %d final %+v", text, calls, final)
	}
}

// TestObserveMatchesStream feeds each recorded stream to an observer in odd
// slices, the way relayed bytes arrive, and expects what Stream reports.
func TestObserveMatchesStream(t *testing.T) {
	for _, name := range providerStreams {
		t.Run(name, func(t *testing.T) {
			body := fixture(t, name)
			_, want, _ := drain(t, New().Stream(sseResponse(body), llm.Request{}, fullTarget))
			o := New().Observe(true)
			for i := 0; i < len(body); i += 37 {
				chunk := body[i:min(i+37, len(body))]
				if n, err := o.Write(chunk); err != nil || n != len(chunk) {
					t.Fatalf("write %d, %v", n, err)
				}
			}
			if got := o.Final(); got != want {
				t.Fatalf("observer %+v, stream %+v", got, want)
			}
		})
	}
	o := New().Observe(false)
	o.Write(fixture(t, "openai-whole.json"))
	if f := o.Final(); f.Usage.CacheRead != 1280 || f.Finish != llm.FinishToolCalls || f.Model != "gpt-5.5-2026-04-01" {
		t.Fatalf("whole answer observed as %+v", f)
	}
}

func TestErrorText(t *testing.T) {
	cases := map[string]string{
		`{"error":{"message":"Invalid API key.","type":"invalid_request_error","code":"invalid_api_key"}}`: "Invalid API key.",
		`{"error":"model not found"}`:       "model not found",
		`{"message":"Bad upstream answer"}`: "Bad upstream answer",
		"upstream connect error\n":          "upstream connect error",
	}
	for body, want := range cases {
		if got := New().ErrorText([]byte(body)); got != want {
			t.Errorf("ErrorText(%s) = %q, want %q", body, got, want)
		}
	}
}

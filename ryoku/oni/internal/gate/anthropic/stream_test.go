package anthropic

import (
	"bytes"
	"errors"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
)

func providerResponse(status int, body []byte) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(bytes.NewReader(body)), Header: http.Header{}}
}

// readAll drains a stream into its deltas, its final and the error that
// ended it (nil for a clean end).
func readAll(t testing.TB, s llm.Stream) ([]llm.Delta, llm.Final, error) {
	t.Helper()
	defer s.Close()
	var out []llm.Delta
	for range 10000 {
		d, err := s.Next()
		if errors.Is(err, io.EOF) {
			return out, s.Final(), nil
		}
		if err != nil {
			return out, s.Final(), err
		}
		out = append(out, d)
	}
	t.Fatal("stream never ended")
	return nil, llm.Final{}, nil
}

func streamFixture(t *testing.T, name string, req llm.Request) ([]llm.Delta, llm.Final, error) {
	return readAll(t, Codec{}.Stream(providerResponse(200, fixture(t, name)), req, proto.Target{}))
}

func TestStreamToolUse(t *testing.T) {
	deltas, final, err := streamFixture(t, "provider-tool.sse", llm.Request{})
	if err != nil {
		t.Fatal(err)
	}
	id := "toolu_01T1x1fJ34qAmk2tNTrN7Up6"
	frag := func(s string) llm.Delta {
		return llm.Delta{ToolArgs: &llm.ToolArgDelta{Index: 0, ID: id, Name: "get_weather", Fragment: s}}
	}
	want := []llm.Delta{
		{Text: "Okay"}, {Text: ", let's check the weather for San Francisco, CA:"},
		{ToolStart: &llm.ToolCall{ID: id, Name: "get_weather"}},
		frag(`{"location":`), frag(` "San`), frag(` Francisc`), frag(`o,`), frag(` CA"}`),
		{ToolCalls: []llm.ToolCall{{ID: id, Name: "get_weather", Arguments: `{"location":"San Francisco, CA"}`}}},
	}
	if !reflect.DeepEqual(deltas, want) {
		t.Fatalf("deltas %+v", deltas)
	}
	wantFinal := llm.Final{Model: "claude-opus-5", Finish: llm.FinishToolCalls, Usage: llm.Usage{Input: 472, Output: 89}}
	if final != wantFinal {
		t.Errorf("final %+v", final)
	}
}

func TestStreamThinking(t *testing.T) {
	deltas, final, err := streamFixture(t, "provider-thinking.sse", llm.Request{})
	if err != nil {
		t.Fatal(err)
	}
	want := []llm.Delta{
		{Reasoning: "I need to find the GCD of 1071 and 462."},
		{Reasoning: "\nThe remainder is 0, so GCD(1071, 462) = 21."},
		{Signature: "EqQBCgIYAhIM1gbcDa9GJwZA2b3hGgxBdjrkzLoky3dl1pkiMOYds"},
		{Signature: redactedPrefix + "EmwKAhgBEgy3va3pzix/LafPsn4a"},
		{Text: "The greatest common divisor of 1071 and 462 is **21**."},
	}
	if !reflect.DeepEqual(deltas, want) {
		t.Fatalf("deltas %+v", deltas)
	}
	wantFinal := llm.Final{Model: "claude-opus-5-5", Finish: llm.FinishStop, Usage: llm.Usage{Input: 2150, Output: 310, CacheRead: 2000, CacheWrite: 30}}
	if final != wantFinal {
		t.Errorf("final %+v", final)
	}
}

func TestStreamLeavesOutServerTools(t *testing.T) {
	deltas, final, err := streamFixture(t, "provider-websearch.sse", llm.Request{})
	if err != nil {
		t.Fatal(err)
	}
	want := []llm.Delta{{Text: "I'll check the current weather in New York City for you."}, {Text: "It is sunny."}}
	if !reflect.DeepEqual(deltas, want) {
		t.Fatalf("deltas %+v", deltas)
	}
	if final.Usage.Input != 10682 || final.Usage.Output != 510 || final.Finish != llm.FinishStop {
		t.Errorf("final %+v", final)
	}
}

func TestStreamErrors(t *testing.T) {
	deltas, _, err := streamFixture(t, "provider-error.sse", llm.Request{})
	var p *proto.Problem
	if !errors.As(err, &p) || p.Code != proto.CodeUnavailable || p.Message != "Overloaded" || len(deltas) != 1 {
		t.Fatalf("in-stream error: %v after %d deltas", err, len(deltas))
	}
	body := []byte(`{"type":"error","error":{"type":"rate_limit_error","message":"Number of request tokens has exceeded your per-minute rate limit"},"request_id":"req_1"}`)
	_, _, err = readAll(t, Codec{}.Stream(providerResponse(429, body), llm.Request{}, proto.Target{}))
	if !errors.As(err, &p) || p.Code != proto.CodeRateLimit || p.Status != 429 || !strings.HasPrefix(p.Message, "Number of request tokens") {
		t.Fatalf("status error: %+v", err)
	}
	_, _, err = readAll(t, Codec{}.Stream(providerResponse(502, []byte("<html>Upstream down</html>")), llm.Request{}, proto.Target{}))
	if !errors.As(err, &p) || p.Code != proto.CodeUpstream || p.Message != "<html>Upstream down</html>" {
		t.Fatalf("plain error: %+v", err)
	}
}

func TestStreamTruncatedEndsWhereItStops(t *testing.T) {
	deltas, final, err := streamFixture(t, "provider-truncated.sse", llm.Request{})
	if err != nil || len(deltas) != 1 || deltas[0].Text != "cut short" {
		t.Fatalf("deltas %+v err %v", deltas, err)
	}
	if final.Finish != llm.FinishStop || final.Model != "kimi-k3" || final.Usage.Input != 9 {
		t.Errorf("final %+v", final)
	}
}

func TestStreamWholeMessage(t *testing.T) {
	deltas, final, err := streamFixture(t, "provider-whole.json", llm.Request{})
	if err != nil {
		t.Fatal(err)
	}
	want := []llm.Delta{
		{Signature: "Sig1"},
		{Text: "Let me look."},
		{ToolStart: &llm.ToolCall{ID: "toolu_01", Name: "Read"}},
		{ToolCalls: []llm.ToolCall{{ID: "toolu_01", Name: "Read", Arguments: `{"file_path":"/tmp/a.txt"}`}}},
	}
	if !reflect.DeepEqual(deltas, want) {
		t.Fatalf("deltas %+v", deltas)
	}
	if final.Finish != llm.FinishToolCalls || final.Usage != (llm.Usage{Input: 2107, Output: 503, CacheRead: 7, CacheWrite: 5}) {
		t.Errorf("final %+v", final)
	}
}

func TestStreamUnwrapsCustomTools(t *testing.T) {
	sse := "event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"tool_use\",\"id\":\"t\",\"name\":\"patch\",\"input\":{}}}\n\n" +
		"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"input_json_delta\",\"partial_json\":\"{\\\"input\\\": \\\"*** Begin\"}}\n\n" +
		"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"input_json_delta\",\"partial_json\":\" Patch\\\"}\"}}\n\n" +
		"event: content_block_stop\ndata: {\"type\":\"content_block_stop\",\"index\":0}\n\n" +
		"event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"tool_use\"},\"usage\":{\"output_tokens\":4}}\n\n"
	req := llm.Request{Tools: []llm.Tool{{Kind: llm.ToolCustom, Name: "patch"}}}
	deltas, _, err := readAll(t, Codec{}.Stream(providerResponse(200, []byte(sse)), req, proto.Target{}))
	want := []llm.Delta{{ToolStart: &llm.ToolCall{ID: "t", Name: "patch"}}, {ToolCalls: []llm.ToolCall{{ID: "t", Name: "patch", Arguments: "*** Begin Patch"}}}}
	if err != nil || !reflect.DeepEqual(deltas, want) {
		t.Fatalf("deltas %+v err %v", deltas, err)
	}
}

// TestStreamThroughResponder relays a provider stream to a client the way
// the Gate does for a routed Anthropic request: the answer must keep its
// signed thinking, redacted thinking, text, tool calls and usage.
func TestStreamThroughResponder(t *testing.T) {
	for _, name := range []string{"provider-thinking.sse", "provider-tool.sse"} {
		s := Codec{}.Stream(providerResponse(200, fixture(t, name)), llm.Request{}, proto.Target{})
		deltas, final, err := readAll(t, s)
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		r := Codec{}.Responder(w, &proto.Inbound{Model: "m", Stream: true}).(*responder)
		r.id = "msg_test"
		for _, d := range deltas {
			if err := r.Delta(d); err != nil {
				t.Fatal(err)
			}
		}
		r.Finish(final)
		checkEventOrder(t, w.Body.String())
		golden(t, "relay-"+strings.TrimSuffix(name, ".sse")+".sse", w.Body.String())
	}
}

// TestObserveMatchesStream feeds the same answers to Observe in random
// pieces: it must report what Stream reports.
func TestObserveMatchesStream(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	for _, name := range []string{"provider-tool.sse", "provider-thinking.sse", "provider-websearch.sse", "provider-truncated.sse", "provider-whole.json"} {
		body := fixture(t, name)
		_, want, _ := readAll(t, Codec{}.Stream(providerResponse(200, body), llm.Request{}, proto.Target{}))
		o := Codec{}.Observe(strings.HasSuffix(name, ".sse"))
		for rest := body; len(rest) > 0; {
			n := min(1+rng.IntN(40), len(rest))
			if k, err := o.Write(rest[:n]); k != n || err != nil {
				t.Fatalf("write %d %v", k, err)
			}
			rest = rest[n:]
		}
		if got := o.Final(); got != want {
			t.Errorf("%s: observed %+v, streamed %+v", name, got, want)
		}
	}
}

func FuzzStream(f *testing.F) {
	for _, name := range []string{"provider-tool.sse", "provider-thinking.sse", "provider-error.sse", "provider-whole.json", "provider-truncated.sse"} {
		f.Add(fixture(f, name))
	}
	f.Fuzz(func(t *testing.T, body []byte) {
		req := llm.Request{Tools: []llm.Tool{{Kind: llm.ToolCustom, Name: "patch"}}, Origin: &llm.Origin{Protocol: "anthropic"}}
		deltas, final, _ := readAll(t, Codec{}.Stream(providerResponse(200, body), req, proto.Target{}))
		var joined []byte
		for _, d := range deltas {
			joined = append(joined, d.Raw...)
		}
		if joined != nil && !bytes.HasPrefix(body, joined) {
			t.Fatalf("raw bytes are not the stream's own")
		}
		req.Origin = nil
		deltas, final, _ = readAll(t, Codec{}.Stream(providerResponse(200, body), req, proto.Target{}))
		w := httptest.NewRecorder()
		r := Codec{}.Responder(w, &proto.Inbound{Model: "m", Stream: true})
		for _, d := range deltas {
			if err := r.Delta(d); err != nil {
				t.Fatal(err)
			}
		}
		if err := r.Finish(final); err != nil {
			t.Fatal(err)
		}
		checkEventOrder(t, w.Body.String())
	})
}

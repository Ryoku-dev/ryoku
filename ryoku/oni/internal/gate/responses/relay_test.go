package responses

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
)

// relayRun sends a Codex request through Upstream as its own body, reads the
// recorded provider answer through Stream and answers the client with what
// it yields, as the Gate does for a same-protocol provider.
func relayRun(t *testing.T, provider []byte, stream bool) (*httptest.ResponseRecorder, []llm.Delta, llm.Final, error) {
	t.Helper()
	raw := fixture(t, "codex-tool-output.json")
	if !stream {
		var err error
		raw, err = New().Rewrite(raw, "test-model", nil)
		if err != nil {
			t.Fatal(err)
		}
		ms, _ := members(raw)
		raw = joinMembers(setMember(ms, "stream", json.RawMessage("false")))
	}
	in, p := New().Decode(http.Header{"Openai-Beta": {"responses=v1"}}, raw)
	if p != nil {
		t.Fatal(p.Message)
	}
	target := proto.Target{BaseURL: "http://127.0.0.1:1/v1", Model: "gpt-5.5"}
	hr, err := New().Upstream(in.Request, target)
	if err != nil {
		t.Fatal(err)
	}
	if body, _ := io.ReadAll(hr.Body); !bytes.Contains(body, []byte(`"stream":true`)) {
		t.Fatal("the provider request must stream")
	}
	deltas, final, streamErr := drain(t, New().Stream(sseResponse(provider), in.Request, target))
	rec := httptest.NewRecorder()
	r := New().Responder(rec, in)
	for _, d := range deltas {
		if err := r.Delta(d); err != nil {
			t.Fatal(err)
		}
	}
	if streamErr != nil {
		var prob *proto.Problem
		if !errors.As(streamErr, &prob) {
			t.Fatalf("stream error %v is not a problem", streamErr)
		}
		r.Fail(*prob)
	} else {
		r.Finish(final)
	}
	return rec, deltas, final, streamErr
}

func TestRelayReproducesTheProviderStream(t *testing.T) {
	for _, name := range providerStreams {
		t.Run(name, func(t *testing.T) {
			provider := fixture(t, name)
			rec, deltas, _, _ := relayRun(t, provider, true)
			var joined []byte
			for _, d := range deltas {
				if len(d.Raw) == 0 {
					t.Fatalf("a relayed delta has no bytes: %+v", d)
				}
				joined = append(joined, d.Raw...)
			}
			if !bytes.Equal(joined, provider) {
				t.Fatalf("the deltas' bytes are not the provider's stream:\n%s", joined)
			}
			got := rec.Body.Bytes()
			if name == "openai-truncated.sse" {
				// The provider never closed its answer, so the client is told
				// it ended, after everything the provider sent.
				if !bytes.HasPrefix(got, provider) {
					t.Fatal("relayed bytes were changed")
				}
				return
			}
			if !bytes.Equal(got, provider) {
				t.Fatalf("client got\n%s\nprovider sent\n%s", got, provider)
			}
		})
	}
}

func TestRelayKeepsTheNeutralFinal(t *testing.T) {
	provider := fixture(t, "openai-reasoning-text.sse")
	if !bytes.Contains(provider, []byte("response.some_future_event")) || !bytes.Contains(provider, []byte(": keep-alive")) {
		t.Fatal("the recording must hold an unknown event and a keep-alive")
	}
	_, deltas, final, err := relayRun(t, provider, true)
	if err != nil {
		t.Fatal(err)
	}
	want := llm.Usage{Input: 1520, Output: 96, CacheRead: 1280, Reasoning: 64}
	if final.Usage != want || final.Finish != llm.FinishStop || final.Model != "gpt-5.5-2026-04-01" {
		t.Fatalf("final %+v", final)
	}
	var text string
	var unknown, keepAlive bool
	for _, d := range deltas {
		text += d.Text
		unknown = unknown || (bytes.Contains(d.Raw, []byte("some_future_event")) && d.Text == "" && d.Reasoning == "")
		keepAlive = keepAlive || bytes.Equal(d.Raw, []byte(": keep-alive\n\n"))
	}
	if text != "Hello there!" || !unknown || !keepAlive {
		t.Fatalf("text %q, unknown event alone %v, keep-alive alone %v", text, unknown, keepAlive)
	}
}

func TestRelayCutOffEndsWithAnError(t *testing.T) {
	provider := fixture(t, "openai-truncated.sse")
	_, deltas, _, _ := relayRun(t, provider, true)
	rec := httptest.NewRecorder()
	in, _ := New().Decode(http.Header{}, []byte(`{"model":"m","input":"hi","stream":true}`))
	r := New().Responder(rec, in)
	for _, d := range deltas {
		r.Delta(d)
	}
	r.Fail(proto.Problem{Code: proto.CodeUpstream, Message: "The provider stopped answering."})
	tail := strings.TrimPrefix(rec.Body.String(), string(provider))
	events := parseEvents(t, tail)
	last := events[len(events)-1]
	if last.name != "response.failed" || last.data["sequence_number"] != float64(3) {
		t.Fatalf("closing event %s %v after %q", last.name, last.data["sequence_number"], tail)
	}
}

func TestRelayWholeClientGetsTheNeutralAnswer(t *testing.T) {
	stableIDs(t)
	rec, deltas, _, err := relayRun(t, fixture(t, "openai-reasoning-text.sse"), false)
	if err != nil {
		t.Fatal(err)
	}
	if len(deltas[0].Raw) == 0 {
		t.Fatal("Stream must keep the bytes whatever the client wants")
	}
	var resp struct {
		Status string
		Output []map[string]any
		Usage  map[string]any
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("whole answer %s", rec.Body)
	}
	if resp.Status != "completed" || len(resp.Output) != 2 || resp.Usage["input_tokens"] != float64(1520) {
		t.Fatalf("whole answer %s", rec.Body)
	}
	if rs := resp.Output[0]; rs["type"] != "reasoning" || rs["id"] != "rs_68af01" || rs["encrypted_content"] != "gAAAAABo_sealed_blob_1" {
		t.Fatalf("reasoning item %v", rs)
	}
	msg := resp.Output[1]["content"].([]any)[0].(map[string]any)
	if msg["text"] != "Hello there!" {
		t.Fatalf("message %v", msg)
	}
}

func TestTranslatedStreamHasNoRaw(t *testing.T) {
	for _, origin := range []*llm.Origin{nil, {Protocol: "anthropic", Raw: []byte(`{}`)}} {
		req := llm.Request{Origin: origin}
		deltas, _, _ := drain(t, New().Stream(sseResponse(fixture(t, "openai-reasoning-text.sse")), req, fullTarget))
		for _, d := range deltas {
			if d.Raw != nil {
				t.Fatalf("a translated answer carried raw bytes: %q", d.Raw)
			}
		}
	}
}

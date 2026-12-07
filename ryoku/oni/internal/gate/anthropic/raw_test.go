package anthropic

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
)

// relayRaw sends a Claude Code request the way the Gate routes it to a
// provider of this same protocol, the provider answering with the recorded
// stream, and relays the answer to a client.
func relayRaw(t *testing.T, recorded string, stream bool) (*httptest.ResponseRecorder, []llm.Delta, llm.Final, error) {
	t.Helper()
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Write(fixture(t, recorded))
	}))
	defer provider.Close()
	in, p := Codec{}.Decode(http.Header{}, fixture(t, "claude-tool-result.json"))
	if p != nil {
		t.Fatal(p.Message)
	}
	in.Stream = stream
	target := proto.Target{BaseURL: provider.URL, Model: "claude-opus-5-5", Abilities: full}
	hr, err := Codec{}.Upstream(in.Request, target)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := provider.Client().Do(hr)
	if err != nil {
		t.Fatal(err)
	}
	deltas, final, streamErr := readAll(t, Codec{}.Stream(resp, in.Request, target))
	w := httptest.NewRecorder()
	r := Codec{}.Responder(w, in)
	for _, d := range deltas {
		if err := r.Delta(d); err != nil {
			t.Fatal(err)
		}
	}
	if streamErr != nil {
		var pr *proto.Problem
		if !errors.As(streamErr, &pr) {
			t.Fatal(streamErr)
		}
		r.Fail(*pr)
	} else if err := r.Finish(final); err != nil {
		t.Fatal(err)
	}
	return w, deltas, final, streamErr
}

func TestRawRelayIsByteForByte(t *testing.T) {
	for _, name := range []string{"provider-thinking.sse", "provider-websearch.sse", "provider-tool.sse", "provider-error.sse", "provider-truncated.sse"} {
		w, deltas, _, _ := relayRaw(t, name, true)
		if !bytes.Equal(w.Body.Bytes(), fixture(t, name)) {
			t.Errorf("%s: relayed answer differs:\n%s", name, w.Body)
		}
		if w.Header().Get("Content-Type") != "text/event-stream" {
			t.Errorf("%s: content type %q", name, w.Header().Get("Content-Type"))
		}
		var joined []byte
		for _, d := range deltas {
			joined = append(joined, d.Raw...)
		}
		if !bytes.Equal(joined, fixture(t, name)) {
			t.Errorf("%s: the deltas' raw bytes do not add up to the stream", name)
		}
	}
}

func TestRawRelayKeepsTheNeutralAnswer(t *testing.T) {
	_, deltas, final, err := relayRaw(t, "provider-thinking.sse", true)
	if err != nil {
		t.Fatal(err)
	}
	want := llm.Final{Model: "claude-opus-5-5", Finish: llm.FinishStop, Usage: llm.Usage{Input: 2150, Output: 310, CacheRead: 2000, CacheWrite: 30}}
	if final != want {
		t.Errorf("final %+v", final)
	}
	var text, reasoning string
	for _, d := range deltas {
		text += d.Text
		reasoning += d.Reasoning
	}
	if text != "The greatest common divisor of 1071 and 462 is **21**." || reasoning == "" {
		t.Errorf("neutral fields lost: %q %q", text, reasoning)
	}
}

func TestRawStreamToWholeClient(t *testing.T) {
	w, _, _, _ := relayRaw(t, "provider-thinking.sse", false)
	var m struct {
		Content []struct {
			Type, Text, Thinking, Signature, Data string
		}
		StopReason string `json:"stop_reason"`
		Usage      usage
	}
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
		t.Fatalf("not a message: %s", w.Body)
	}
	if len(m.Content) != 3 || m.Content[0].Signature == "" || m.Content[1].Data != "EmwKAhgBEgy3va3pzix/LafPsn4a" || m.Content[2].Text == "" || m.StopReason != "end_turn" {
		t.Errorf("message %+v", m)
	}
	if m.Usage != (usage{InputTokens: 120, CacheCreationInputTokens: 30, CacheReadInputTokens: 2000, OutputTokens: 310}) {
		t.Errorf("usage %+v", m.Usage)
	}
}

func TestRawFailAddsAnErrorOnlyWhenTheProviderSentNone(t *testing.T) {
	in := &proto.Inbound{Model: "m", Stream: true}
	w := httptest.NewRecorder()
	r := Codec{}.Responder(w, in)
	head := []byte("event: message_start\ndata: {\"type\":\"message_start\"}\n\n")
	r.Delta(llm.Delta{Raw: head})
	r.Fail(proto.Problem{Code: proto.CodeUpstream, Message: "The provider closed the connection."})
	want := string(head) + "event: error\ndata: {\"type\":\"error\",\"error\":{\"type\":\"api_error\",\"message\":\"The provider closed the connection.\"}}\n\n"
	if w.Body.String() != want {
		t.Errorf("got %q", w.Body)
	}
}

func TestRawAndRenderedDoNotMix(t *testing.T) {
	r := Codec{}.Responder(httptest.NewRecorder(), &proto.Inbound{Model: "m", Stream: true})
	r.Delta(llm.Delta{Raw: []byte("event: ping\ndata: {\"type\":\"ping\"}\n\n")})
	if err := r.Delta(llm.Delta{Text: "x"}); !errors.Is(err, errMixed) {
		t.Errorf("rendered delta after raw: %v", err)
	}
	r = Codec{}.Responder(httptest.NewRecorder(), &proto.Inbound{Model: "m", Stream: true})
	r.Delta(llm.Delta{Text: "x"})
	if err := r.Delta(llm.Delta{Raw: []byte("event: ping\n\n")}); !errors.Is(err, errMixed) {
		t.Errorf("raw delta after rendered: %v", err)
	}
}

func TestTranslatedStreamHasNoRaw(t *testing.T) {
	for _, origin := range []*llm.Origin{nil, {Protocol: "chat", Raw: []byte(`{}`)}} {
		deltas, _, _ := readAll(t, Codec{}.Stream(providerResponse(200, fixture(t, "provider-thinking.sse")), llm.Request{Origin: origin}, proto.Target{}))
		for _, d := range deltas {
			if d.Raw != nil {
				t.Fatalf("origin %v: delta carries raw bytes", origin)
			}
		}
	}
}

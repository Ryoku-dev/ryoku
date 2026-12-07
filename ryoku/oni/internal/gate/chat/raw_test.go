package chat

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
)

var passTarget = proto.Target{BaseURL: "https://openrouter.ai/api/v1", Model: "openai/gpt-6.2-astra", Abilities: fullAbilities}

// relay runs one answer the way the Gate does: decode the client request,
// build the provider request, read the provider's stream and answer the
// client.
func relay(t *testing.T, clientBody string, provider []byte, target proto.Target) (*httptest.ResponseRecorder, []llm.Delta, llm.Final) {
	t.Helper()
	in := decodeOK(t, nil, clientBody)
	if _, err := testCodec().Upstream(in.Request, target); err != nil {
		t.Fatal(err)
	}
	stream := testCodec().Stream(response(string(provider)), in.Request, target)
	recorder := httptest.NewRecorder()
	responder := testCodec().Responder(recorder, in)
	deltas, err := collect(t, stream)
	if err != nil {
		t.Fatal(err)
	}
	for _, delta := range deltas {
		if err := responder.Delta(delta); err != nil {
			t.Fatal(err)
		}
	}
	final := stream.Final()
	if err := responder.Finish(final); err != nil {
		t.Fatal(err)
	}
	return recorder, deltas, final
}

const streamingClient = `{"model":"oni/smart","stream":true,"stream_options":{"include_usage":true},"messages":[{"role":"user","content":"What is Ryoku?"}]}`

func TestSameProtocolAnswerPassesThroughByteForByte(t *testing.T) {
	for _, name := range []string{"openrouter-annotations.sse", "openai-parallel.sse", "llamacpp-timings.sse"} {
		t.Run(name, func(t *testing.T) {
			provider := fixture(t, name)
			recorder, deltas, _ := relay(t, streamingClient, provider, passTarget)
			if !bytes.Equal(recorder.Body.Bytes(), provider) {
				t.Fatalf("the client got\n%q\nwant\n%q", recorder.Body.String(), provider)
			}
			var joined []byte
			for _, delta := range deltas {
				joined = append(joined, delta.Raw...)
			}
			if !bytes.Equal(joined, provider) {
				t.Fatalf("the deltas carry\n%q\nwant\n%q", joined, provider)
			}
		})
	}
}

func TestSameProtocolAnswerStillFillsTheNeutralFields(t *testing.T) {
	_, deltas, final := relay(t, streamingClient, fixture(t, "openrouter-annotations.sse"), passTarget)
	var text string
	for _, delta := range deltas {
		text += delta.Text
	}
	if text != "Ryoku is a desktop." {
		t.Fatalf("text = %q", text)
	}
	if final.Finish != llm.FinishStop || final.Model != "openai/gpt-6.2-astra" || final.Usage.Input != 42 || final.Usage.Output != 9 || final.Usage.CacheRead != 32 || final.Usage.Reasoning != 4 || final.Usage.Estimated {
		t.Fatalf("final = %#v", final)
	}
}

func TestUsageTheClientDidNotAskForIsHeldBack(t *testing.T) {
	provider := fixture(t, "openrouter-annotations.sse")
	recorder, _, _ := relay(t, `{"model":"oni/smart","stream":true,"messages":[{"role":"user","content":"What is Ryoku?"}]}`, provider, passTarget)
	got := recorder.Body.String()
	if strings.Contains(got, `"usage"`) || !strings.HasSuffix(got, "data: [DONE]\n\n") || !strings.Contains(got, "url_citation") || !strings.Contains(got, "event: ping") {
		t.Fatalf("the client got %q", got)
	}
}

func TestTranslatedAnswerCarriesNoBytes(t *testing.T) {
	in := decodeOK(t, nil, streamingClient)
	for name, req := range map[string]llm.Request{
		"neutral":        {Messages: in.Request.Messages},
		"other protocol": {Messages: in.Request.Messages, Origin: &llm.Origin{Protocol: "anthropic", Raw: []byte(`{}`)}},
	} {
		deltas, err := collect(t, testCodec().Stream(response(string(fixture(t, "openrouter-annotations.sse"))), req, passTarget))
		if err != nil {
			t.Fatal(err)
		}
		for _, delta := range deltas {
			if delta.Raw != nil {
				t.Fatalf("%s: a translated answer carried provider bytes: %q", name, delta.Raw)
			}
		}
	}
}

func TestWholeClientGetsTheAnswerFromARawStream(t *testing.T) {
	recorder, _, _ := relay(t, `{"model":"oni/smart","messages":[{"role":"user","content":"What is Ryoku?"}]}`, fixture(t, "openrouter-annotations.sse"), passTarget)
	var whole struct {
		Object  string `json:"object"`
		Model   string `json:"model"`
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
		Usage usageOut `json:"usage"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &whole); err != nil {
		t.Fatalf("%v: %s", err, recorder.Body.String())
	}
	if whole.Object != "chat.completion" || whole.Choices[0].Message.Content != "Ryoku is a desktop." || whole.Choices[0].FinishReason != "stop" || whole.Usage.PromptTokensDetails.CachedTokens != 32 {
		t.Fatalf("whole answer = %s", recorder.Body.String())
	}
}

func TestFailureAfterRawBytesClosesTheCutEvent(t *testing.T) {
	in := decodeOK(t, nil, streamingClient)
	recorder := httptest.NewRecorder()
	responder := testCodec().Responder(recorder, in)
	_ = responder.Delta(llm.Delta{Text: "Ry", Raw: []byte(`data: {"object":"chat.completion.chunk","choices":[{"index":0,"delta":{"content":"Ry"}}]}`)})
	_ = responder.Fail(proto.Problem{Code: proto.CodeUpstream, Message: "The provider stopped answering."})
	streamed := assemble(t, recorder.Body.String())
	if streamed.Content != "Ry" || streamed.Error != "The provider stopped answering." || streamed.Done {
		t.Fatalf("answer = %q", recorder.Body.String())
	}
}

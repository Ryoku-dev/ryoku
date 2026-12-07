package ask

import (
	"testing"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"

	"ryoku/oni/app/internal/protocol"
)

func installed(runtime string, loaded ...string) protocol.LocalResult {
	return protocol.LocalResult{
		Models:  []protocol.LocalModel{{ID: "lfm3", Name: "LFM3 Omni 2B", Context: 32768, State: protocol.LocalInstalled}},
		Runtime: protocol.LocalRuntime{State: runtime, Loaded: loaded},
	}
}

// a new ask stays quiet while something will answer, and says so only when the question would go unanswered
func TestANewAskSpeaksOnlyWhenNothingWillAnswer(t *testing.T) {
	free := protocol.ProviderInfo{ID: "groq", Name: "Groq", Enabled: true, Available: 3}
	ollama := protocol.ProviderInfo{ID: protocol.ProviderOllamaLocal, Name: "Ollama", Enabled: true, Local: true, Running: true, Available: 2}
	own := protocol.ProviderInfo{ID: protocol.ProviderRashinModels, Name: "Rashin models", Enabled: true, Local: true, OnDemand: true}
	cases := []struct {
		name        string
		local       protocol.LocalResult
		providers   []protocol.ProviderInfo
		remoteFirst bool
		model       string
		word        string
		tone        palette.Tone
	}{
		{"a loaded local model answers", installed(protocol.RuntimeReady, "lfm3"), []protocol.ProviderInfo{free}, false, protocol.RouteAuto, "", 0},
		{"a resting one starts with the question", installed(protocol.RuntimeStopped), nil, false, "", "", 0},
		{"the reader's own server answers", protocol.LocalResult{}, []protocol.ProviderInfo{ollama}, false, protocol.RouteAuto, "", 0},
		{"free providers answer when nothing is local", protocol.LocalResult{}, []protocol.ProviderInfo{free}, false, protocol.RouteAuto, "", 0},
		{"a failed local model is said even when a provider covers", installed(protocol.RuntimeFailed), []protocol.ProviderInfo{free}, false, protocol.RouteAuto, "The local model failed", palette.Failed},
		{"remote first leaves a failed local model unsaid", installed(protocol.RuntimeFailed), []protocol.ProviderInfo{free}, true, protocol.RouteAuto, "", 0},
		{"nothing at all asks for a model or a key", protocol.LocalResult{}, nil, false, protocol.RouteAuto, "Nothing can answer", palette.Attention},
		{"a picked model that is offered", protocol.LocalResult{}, []protocol.ProviderInfo{free}, false, "groq/llama", "", 0},
		{"a picked local model rests until asked", installed(protocol.RuntimeStopped), []protocol.ProviderInfo{own}, false, protocol.ProviderRashinModels + "/lfm3", "", 0},
		{"a picked local model without llama.cpp cannot answer", installed(protocol.RuntimeMissing), []protocol.ProviderInfo{own}, false, protocol.ProviderRashinModels + "/lfm3", "Cannot answer now", palette.Attention},
		{"a local model that is not downloaded cannot answer", protocol.LocalResult{}, []protocol.ProviderInfo{own}, false, protocol.ProviderRashinModels + "/missing", "Cannot answer now", palette.Attention},
		{"a stopped external local server cannot answer", protocol.LocalResult{}, []protocol.ProviderInfo{{ID: protocol.ProviderOllamaLocal, Enabled: true, Local: true, Available: 1}}, false, protocol.ProviderOllamaLocal + "/model", "Cannot answer now", palette.Attention},
		{"a picked model nothing offers", installed(protocol.RuntimeReady, "lfm3"), []protocol.ProviderInfo{free}, false, "openai/gpt", "Cannot answer now", palette.Attention},
	}
	for _, c := range cases {
		got, speaks := whatFails(c.local, c.providers, c.remoteFirst, c.model, "the picked model")
		if speaks != (c.word != "") || got.word != c.word || (speaks && got.tone != c.tone) {
			t.Errorf("%s: got %q tone %v (speaks %v), want %q tone %v", c.name, got.word, got.tone, speaks, c.word, c.tone)
		}
		if speaks && got.detail == "" {
			t.Errorf("%s: the line needs its caption", c.name)
		}
	}
}

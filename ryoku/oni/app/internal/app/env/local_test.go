package env

import (
	"testing"

	"ryoku/oni/app/internal/protocol"
)

// a stopped server with a model is rest, not a fault; a page offers the missing model or runtime first
func TestLocalStandNamesTheStepThatIsMissing(t *testing.T) {
	installed := protocol.LocalModel{ID: "lfm3", Name: "LFM3 Omni 2B", State: protocol.LocalInstalled}
	other := protocol.LocalModel{ID: "qwen", Name: "Qwen3 Coder 7B", State: protocol.LocalInstalled}
	partial := protocol.LocalModel{ID: "gemma", State: protocol.LocalPaused}
	cases := []struct {
		name  string
		local protocol.LocalResult
		want  LocalStanding
		model string
	}{
		{"nothing installed", protocol.LocalResult{Models: []protocol.LocalModel{partial}, Runtime: protocol.LocalRuntime{State: protocol.RuntimeStopped}}, LocalNothing, ""},
		{"no llama.cpp", protocol.LocalResult{Models: []protocol.LocalModel{installed}, Runtime: protocol.LocalRuntime{State: protocol.RuntimeMissing}}, LocalNoEngine, "lfm3"},
		{"too old", protocol.LocalResult{Models: []protocol.LocalModel{installed}, Runtime: protocol.LocalRuntime{State: protocol.RuntimeTooOld}}, LocalNoEngine, "lfm3"},
		{"resting", protocol.LocalResult{Models: []protocol.LocalModel{partial, installed}, Runtime: protocol.LocalRuntime{State: protocol.RuntimeStopped}}, LocalResting, "lfm3"},
		{"starting", protocol.LocalResult{Models: []protocol.LocalModel{installed}, Runtime: protocol.LocalRuntime{State: protocol.RuntimeStarting}}, LocalStarting, "lfm3"},
		{"the one in memory", protocol.LocalResult{Models: []protocol.LocalModel{installed, other}, Runtime: protocol.LocalRuntime{State: protocol.RuntimeReady, Loaded: []string{"qwen"}}}, LocalReady, "qwen"},
		{"failed", protocol.LocalResult{Models: []protocol.LocalModel{installed}, Runtime: protocol.LocalRuntime{State: protocol.RuntimeFailed}}, LocalFailed, "lfm3"},
	}
	for _, test := range cases {
		standing, model := LocalStand(test.local)
		if standing != test.want || model.ID != test.model {
			t.Errorf("%s: LocalStand = %d on %q, want %d on %q", test.name, standing, model.ID, test.want, test.model)
		}
	}
}

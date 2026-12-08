package catalog

import "testing"

// The name table knows the common families that read pictures, and leaves
// text-only models and look-alikes out.
func TestVisionOfName(t *testing.T) {
	for id, want := range map[string]bool{
		"qwen/qwen2.5-vl-72b-instruct":             true,
		"Qwen3-VL-30B-A3B-Instruct":                true,
		"meta-llama/llama-3.2-11b-vision-instruct": true,
		"llava-v1.6-34b":                           true,
		"pixtral-12b-2409":                         true,
		"gpt-4o-mini":                              true,
		"gpt-5.1-codex":                            true,
		"claude-sonnet-4-5":                        true,
		"gemini-2.5-flash":                         true,
		"google/gemma-3-27b-it":                    true,
		"gemma3:12b":                               true,
		"meta-llama/llama-4-scout":                 true,
		"mistral-small-3.1-24b-instruct":           true,
		"glm-4.5v":                                 true,
		"qwen-coder":                               false,
		"qwen7b":                                   false,
		"gemma-3-1b-it":                            false,
		"o3-mini":                                  false,
		"gpt-50":                                   false,
		"deepseek-r1":                              false,
		"llama-3.3-70b-instruct":                   false,
	} {
		if got := VisionOfName(id); got != want {
			t.Errorf("VisionOfName(%q) = %v, want %v", id, got, want)
		}
	}
}

// The person's setting stands over the listing and the name; the listing
// over the name; and a listing that says a model is blind is not
// overruled by its name.
func TestSettleVisionOrder(t *testing.T) {
	p := Settle(Provider{ID: "p", Custom: true, Models: []Model{
		{ID: "qwen2.5-vl-7b", Name: "qwen2.5-vl-7b"},
		{ID: "listed-blind-vl", Name: "listed-blind-vl", VisionBy: VisionByListing},
		{ID: "plain", Name: "plain", Vision: true},
		{ID: "said-no-vl", Name: "said-no-vl", Vision: true},
		{ID: "text", Name: "text"},
	}, Settings: map[string]ModelSetting{"said-no-vl": {Vision: VisionNo}, "text": {Vision: VisionYes}}})
	want := map[string][2]any{
		"qwen2.5-vl-7b":   {true, VisionByName},
		"listed-blind-vl": {false, VisionByListing},
		"plain":           {true, VisionByListing},
		"said-no-vl":      {false, VisionBySetting},
		"text":            {true, VisionBySetting},
	}
	for _, m := range p.Models {
		if w := want[m.ID]; m.Vision != w[0] || m.VisionBy != w[1] {
			t.Errorf("%s: vision %v by %q, want %v by %q", m.ID, m.Vision, m.VisionBy, w[0], w[1])
		}
	}
	if err := CheckSettings("p", map[string]ModelSetting{"m": {Vision: "maybe"}}); err == nil {
		t.Error("a vision setting other than yes or no was taken")
	}
}

// A model without a listing name reads as its id tidied.
func TestDisplayName(t *testing.T) {
	for id, want := range map[string]string{
		"qwen7b":                         "Qwen 7B",
		"qwen-coder":                     "Qwen Coder",
		"claude-sonnet-4-5":              "Claude Sonnet 4.5",
		"gpt-5.1-codex-mini":             "GPT-5.1 Codex Mini",
		"gpt-4o":                         "GPT-4o",
		"qwen/qwen3-30b-a3b":             "Qwen3 30B A3B",
		"gemma-3-27b-it":                 "Gemma 3 27B IT",
		"Qwen2.5-VL-7B-Instruct":         "Qwen2.5 VL 7B Instruct",
		"meta-llama/llama-3.3-70b":       "Llama 3.3 70B",
		"deepseek-r1:latest":             "Deepseek R1",
		"mistral-small-3.1-24b-instruct": "Mistral Small 3.1 24B Instruct",
	} {
		if got := DisplayName(&Model{ID: id, Name: id}); got != want {
			t.Errorf("DisplayName(%q) = %q, want %q", id, got, want)
		}
	}
	if got := DisplayName(&Model{ID: "x1", Name: "Fancy X One"}); got != "Fancy X One" {
		t.Errorf("a listing's own name became %q", got)
	}
}

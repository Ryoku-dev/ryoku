package catalog

import (
	"slices"
	"strings"
)

// What decided whether a model reads pictures.
const (
	// VisionBySetting is the person's setting.
	VisionBySetting = "setting"
	// VisionByListing is the provider's own listing, or the facts the
	// provider was saved with.
	VisionByListing = "listing"
	// VisionByServer is a local server, which knows whether it loaded a
	// projector for pictures.
	VisionByServer = "server"
	// VisionByName is a family of models known to read pictures.
	VisionByName = "name"
)

// Vision settings.
const (
	VisionYes = "yes"
	VisionNo  = "no"
)

// visionWords are tokens of a model id that name a model reading
// pictures: vl (Qwen2.5-VL, Qwen3-VL, Kimi-VL), vision, the LLaVA and
// Pixtral families and the like.
var visionWords = []string{
	"vl", "vision", "llava", "bakllava", "pixtral", "multimodal", "omni", "qvq", "internvl", "minicpmv",
	"moondream", "4o", "gemini", "4v", "5v", "vlm", "smolvlm", "idefics", "molmo", "paligemma",
}

// visionFamilies are prefixes of a model id, its words joined by dashes,
// whose every model reads pictures. A prefix ends at a word: gpt-5
// matches gpt-5-mini but not gpt-50.
var visionFamilies = []string{
	"gpt-4-1", "gpt-4-turbo", "gpt-5", "o1", "o3", "o4",
	"claude-3", "claude-opus-4", "claude-sonnet-4", "claude-haiku-4", "claude-opus", "claude-sonnet", "claude-haiku",
	"gemma-3", "gemma3", "gemma-3n", "gemma3n", "llama-4", "llama4", "grok-4", "grok-2-vision",
	"mistral-small-3-1", "mistral-small-3-2", "mistral-medium", "magistral-medium", "mistral-large-3",
	"glm-4-5v", "glm-4-6v", "glm-4-1v", "step-3", "qwen-vl", "qwen3-omni", "phi-4-multimodal", "phi-3-5-vision",
	"kimi-k2-5", "nova-pro", "nova-lite",
}

// textOnly are families whose name above would say pictures but which read
// none.
var textOnly = []string{"gemma-3-1b", "gemma3-1b", "gemma-3-270m", "o1-mini", "o1-preview", "o3-mini"}

// VisionOfName says the words of a model id name a family known to read
// pictures. It is the last word on vision: a listing or the person's
// setting comes first.
func VisionOfName(id string) bool {
	// "qwen/qwen2.5-vl-72b" reads as qwen2-5-vl-72b
	if i := strings.LastIndex(id, "/"); i >= 0 {
		id = id[i+1:]
	}
	words := strings.FieldsFunc(strings.ToLower(id), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	})
	if len(words) == 0 {
		return false
	}
	joined := strings.Join(words, "-")
	for _, t := range textOnly {
		if joined == t || strings.HasPrefix(joined, t+"-") {
			return false
		}
	}
	for _, w := range words {
		if slices.Contains(visionWords, w) {
			return true
		}
	}
	for _, f := range visionFamilies {
		if joined == f || strings.HasPrefix(joined, f+"-") {
			return true
		}
	}
	return false
}

// settleVision decides m's vision: the person's setting, else what the
// listing or server said, else the name table.
func settleVision(m *Model, setting string) {
	switch setting {
	case VisionYes:
		m.Vision, m.VisionBy = true, VisionBySetting
		return
	case VisionNo:
		m.Vision, m.VisionBy = false, VisionBySetting
		return
	}
	switch {
	case m.VisionBy != "":
	case m.Vision:
		m.VisionBy = VisionByListing
	case VisionOfName(m.ID) || (m.Name != m.ID && VisionOfName(m.Name)):
		m.Vision, m.VisionBy = true, VisionByName
	}
}

package logos

import (
	"image"
	"image/color"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"ryoku/oni/app/internal/protocol"
)

// gateID is the id the Gate makes from the name a person gives an
// endpoint (internal/gate's freeIDLocked): lower case letters, digits, dots
// and underscores kept, anything else a dash, trimmed of dashes, dots and
// underscores at either end.
func gateID(name string) string {
	return strings.Trim(strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '.', r == '_':
			return r
		case r >= 'A' && r <= 'Z':
			return r + ('a' - 'A')
		}
		return '-'
	}, strings.TrimSpace(name)), "-._")
}

// The names people give the OpenAI-compatible endpoints they add most, and
// the mark each one's id draws. The catalogue is gone, so this is the list
// the marks are for.
var addedEndpoints = map[string]string{
	"OpenAI": "openai", "Anthropic": "anthropic", "OpenRouter": "openrouter", "Groq": "groq", "Cerebras": "cerebras",
	"Mistral": "mistral", "Mistral AI": "mistral", "DeepSeek": "deepseek", "Google AI Studio": "gemini", "Gemini": "gemini",
	"GitHub Models": "github", "Cloudflare Workers AI": "cloudflare", "NVIDIA NIM": "nvidia", "Hugging Face": "huggingface",
	"xAI": "xai", "Z.ai": "zai", "Zhipu": "zhipu", "SambaNova": "sambanova", "SiliconFlow": "siliconcloud", "Chutes": "chutes",
	"Cohere": "cohere", "Nebius": "nebius", "Alibaba Cloud": "alibabacloud", "ModelScope": "modelscope", "Kilo Code": "kilocode",
	"Ollama": "ollama", "AIHubMix": "aihubmix", "Gitee AI": "giteeai", "Vercel": "vercel", "Pollinations": "pollinations",
	"Aion Labs": "aionlabs", "Agnes AI": "agnesai", "OpenCode": "opencode",
}

func TestEndpointsPeopleAddGetTheirMark(t *testing.T) {
	for name, mark := range addedEndpoints {
		id := gateID(name)
		if got := markFor(id); got != mark {
			t.Errorf("%s makes the id %s, which draws %q, want %q", name, id, got, mark)
		}
		// a second endpoint of the same name is made unique with a number
		if got := markFor(id + "-2"); got != mark {
			t.Errorf("%s-2 draws %q, want %q", id, got, mark)
		}
	}
	// the harnesses' own sign-ins, passed through
	for id, mark := range map[string]string{"claude": "anthropic", "codex": "openai"} {
		if got := markFor(id); got != mark {
			t.Errorf("%s draws %q, want %q", id, got, mark)
		}
	}
}

func TestLocalServersAreListedAndKeepNoMark(t *testing.T) {
	for _, id := range append(slices.Clone(protocol.LocalProviders), "llamacpp-9931", "llamacpp-8080-2") {
		base := id
		for strings.Contains(base, "-") && strings.Trim(base[strings.LastIndexByte(base, '-')+1:], "0123456789") == "" {
			base = base[:strings.LastIndexByte(base, '-')]
		}
		if _, ok := table()[base]; !ok {
			t.Errorf("%s is not in list.txt: give it a mark or -", id)
		}
	}
	if markFor("llamacpp-9931") != "" || markFor("not-a-provider") != "" || markFor("x-") != "" {
		t.Error("an id with no mark drew one")
	}
}

func TestEveryMarkHasItsMaskAndNoMaskIsLeftOver(t *testing.T) {
	named := map[string]bool{}
	for id, mark := range table() {
		if mark == "" {
			continue
		}
		named[mark] = true
		if mask := decode(mark); mask == nil || mask.Rect.Dx() != 96 {
			t.Errorf("%s (%s) has no 96 px grey mask", id, mark)
		}
	}
	entries, err := fs.ReadDir(files, "masks")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if !named[strings.TrimSuffix(entry.Name(), ".png")] {
			t.Errorf("masks/%s is named by no id", entry.Name())
		}
	}
	for _, id := range []string{"openai", "anthropic", "google"} {
		if markFor(id) == "" {
			t.Errorf("%s has no mark", id)
		}
	}
}

func TestScalingKeepsCoverageAndTintKeepsInk(t *testing.T) {
	mask := image.NewGray(image.Rect(0, 0, 96, 96))
	// the left half covered: any size keeps half its area covered
	for y := range 96 {
		for x := range 48 {
			mask.Pix[y*mask.Stride+x] = 255
		}
	}
	for _, px := range []int{13, 18, 24, 37, 96, 120} {
		var sum float32
		for _, value := range scale(mask, px) {
			sum += value
		}
		if area := sum / float32(px*px); area < 0.49 || area > 0.51 {
			t.Errorf("%d px covers %.3f, want 0.5", px, area)
		}
	}
	ink := color.NRGBA{R: 10, G: 20, B: 30, A: 200}
	tinted := tint([]float32{0, 0.5, 1, 1}, 2, ink)
	if got := tinted.NRGBAAt(1, 1); got != ink {
		t.Fatalf("a covered pixel is %v, want %v", got, ink)
	}
	if got := tinted.NRGBAAt(0, 0).A; got != 0 {
		t.Fatalf("an empty pixel has alpha %d", got)
	}
	if got := tinted.NRGBAAt(1, 0).A; got != 100 {
		t.Fatalf("a half pixel has alpha %d, want 100", got)
	}
}

func TestImageIsCachedPerInkAndSize(t *testing.T) {
	if _, ok := Image("llamacpp", 18, color.NRGBA{A: 255}); ok {
		t.Fatal("an id without a mark drew one")
	}
	if _, ok := Image("not-a-provider", 18, color.NRGBA{A: 255}); ok {
		t.Fatal("an unknown id drew a mark")
	}
	if _, ok := Image("openai", 0, color.NRGBA{A: 255}); ok {
		t.Fatal("a zero size drew a mark")
	}
	first, ok := Image("openai", 18, color.NRGBA{R: 200, A: 255})
	if !ok || first.Size() != image.Pt(18, 18) {
		t.Fatalf("openai at 18 px: %v %v", ok, first.Size())
	}
	again, _ := Image("openai", 18, color.NRGBA{R: 200, A: 255})
	other, _ := Image("openai", 18, color.NRGBA{G: 200, A: 255})
	if again != first || other == first {
		t.Fatal("the cache does not hold one image per mark, size and ink")
	}
}

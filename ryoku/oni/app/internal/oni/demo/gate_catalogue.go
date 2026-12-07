package demo

import (
	"hash/fnv"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"ryoku/oni/wire"
)

// The demo's providers: the llama.cpp servers listed on this computer and
// the endpoints the person added. Key state, health, classes and what Oni
// sent are worked out when a reply is made.
const (
	localMain  = "llamacpp"
	localNew   = "llamacpp-9931"
	localDesk  = "llamacpp-8080"
	openRouter = "openrouter"
	groqID     = "groq"
	cerebrasID = "cerebras"
	labID      = "lab-box"
	mistralID  = "mistral"
)

// localName is how the Gate names a llama.cpp server at an address.
func localName(address string) string {
	if host := hostPort(address); host != "" {
		return "llama.cpp at " + host
	}
	return "llama.cpp"
}

// seedProviders are the providers as the daemon lists them: the local
// servers first, then the endpoints in the order they were added.
func seedProviders(now time.Time) []wire.Provider {
	midnight := time.Date(now.UTC().Year(), now.UTC().Month(), now.UTC().Day()+1, 0, 0, 0, 0, time.UTC)
	minute := now.Add(40 * time.Second)
	local := func(id, address string, on bool) wire.Provider {
		return wire.Provider{ID: id, Name: localName(address), Kind: wire.ProviderLocal, Tier: "local", BaseURL: address, Protocol: "chat", Auth: "none", Enabled: on, Keyless: true}
	}
	return []wire.Provider{
		local(localMain, "http://127.0.0.1:8080/v1", true),
		local(localNew, "http://127.0.0.1:9931/v1", false),
		local(localDesk, "http://192.168.1.40:8080/v1", true),
		{ID: openRouter, Name: "OpenRouter", Kind: wire.ProviderCustom, Tier: "paid", BaseURL: "https://openrouter.ai/api/v1", Protocol: "chat", Auth: "bearer", Key: "OPENROUTER_API_KEY", Enabled: true,
			ExtraHeaders: map[string]string{"X-Title": "Ryoku Oni"},
			Limits:       []wire.Limit{{Span: "day", Unit: "requests", Limit: 1000, Remaining: new(int64(884)), Reset: ms(midnight), Source: "headers"}},
			Settings:     map[string]wire.ModelSetting{"moonshotai/kimi-k2": {Class: wire.ClassStrong}}},
		{ID: cerebrasID, Name: "Cerebras", Kind: wire.ProviderCustom, Tier: "free", BaseURL: "https://api.cerebras.ai/v1", Protocol: "chat", Auth: "bearer", Key: "CEREBRAS_API_KEY", Enabled: true,
			Limits: []wire.Limit{
				{Span: "day", Unit: "tokens", Limit: 1000000, Remaining: new(int64(612400)), Reset: ms(midnight), Source: "headers"},
				{Span: "minute", Unit: "requests", Limit: 30, Remaining: new(int64(27)), Reset: ms(minute), Source: "headers"},
			}},
		{ID: groqID, Name: "Groq", Kind: wire.ProviderCustom, Tier: "free", BaseURL: "https://api.groq.com/openai/v1", Protocol: "chat", Auth: "bearer", Key: "GROQ_API_KEY", Enabled: true, CoolUntil: ms(now.Add(4 * time.Minute)),
			Limits: []wire.Limit{{Span: "day", Unit: "requests", Limit: 1000, Remaining: new(int64(0)), Reset: ms(midnight), Source: "headers"}}},
		{ID: labID, Name: "Lab box", Kind: wire.ProviderCustom, Tier: "free", BaseURL: "http://192.168.1.20:8000/v1", Protocol: "chat", Auth: "none", Keyless: true, AllowPrivate: true, Enabled: true,
			Settings: map[string]wire.ModelSetting{"devstral-small-24b": {Tools: "yes"}}},
		{ID: mistralID, Name: "Mistral", Kind: wire.ProviderCustom, Tier: "paid", BaseURL: "https://api.mistral.ai/v1", Protocol: "chat", Auth: "bearer", Key: "MISTRAL_API_KEY"},
	}
}

// listing is one model as its provider lists it.
type listing struct {
	id, name, params string
	context          int
	// tools is what the listing or server says of tool calls: "yes", "no"
	// or "" when it says nothing
	tools         string
	vision, think bool
	favourite     bool
}

var listings = map[string][]listing{
	localMain: {
		{"qwen2.5-coder-7b-instruct-q4_k_m", "Qwen2.5 Coder 7B Instruct", "7.6B", 32768, "yes", false, false, true},
		{"gemma-3-4b-it-q4_0", "Gemma 3 4B", "3.9B", 131072, "", true, false, false},
	},
	localNew: {
		{"qwen3-30b-a3b-q4_k_m", "Qwen3 30B A3B", "30.5B", 40960, "yes", false, true, false},
	},
	localDesk: {
		{"gpt-oss-20b-mxfp4", "GPT OSS 20B", "20.9B", 131072, "yes", false, true, false},
	},
	openRouter: {
		{"anthropic/claude-sonnet-4.5", "Claude Sonnet 4.5", "", 1000000, "yes", true, true, true},
		{"openai/gpt-5-mini", "GPT-5 mini", "", 400000, "yes", true, true, false},
		{"qwen/qwen3-coder", "Qwen3 Coder", "480B", 262144, "yes", false, false, false},
		{"deepseek/deepseek-r1", "DeepSeek R1", "671B", 163840, "no", false, true, false},
		{"moonshotai/kimi-k2", "Kimi K2", "", 262144, "", false, false, false},
		{"z-ai/glm-4.6", "GLM 4.6", "", 202752, "yes", false, true, false},
	},
	cerebrasID: {
		{"qwen-3-coder-480b", "Qwen 3 Coder 480B", "", 131072, "yes", false, false, true},
		{"gpt-oss-120b", "GPT OSS 120B", "", 131072, "yes", false, true, false},
		{"llama3.1-8b", "Llama 3.1 8B", "", 8192, "yes", false, false, false},
	},
	groqID: {
		{"llama-3.3-70b-versatile", "Llama 3.3 70B Versatile", "", 131072, "yes", false, false, false},
		{"llama-3.1-8b-instant", "Llama 3.1 8B Instant", "", 131072, "yes", false, false, false},
		{"qwen/qwen3-32b", "Qwen 3 32B", "", 131072, "yes", false, true, false},
	},
	labID: {
		{"devstral-small-24b", "Devstral Small 24B", "", 131072, "", false, false, false},
		{"gemma-3-27b", "Gemma 3 27B", "", 131072, "", true, false, false},
		{"lfm3-omni-2b", "LFM3 Omni 2B", "", 32768, "", true, false, false},
	},
	mistralID: {
		{"mistral-large-latest", "Mistral Large", "", 131072, "yes", false, false, false},
		{"ministral-8b-latest", "Ministral 8B", "", 131072, "yes", false, false, false},
		{"codestral-latest", "Codestral", "", 262144, "yes", false, false, false},
	},
}

// bulkFamilies is the rest of OpenRouter's listing, which is what makes a
// model list need a search: families in several sizes and variants.
var bulkFamilies = []struct {
	org      string
	families []string
}{
	{"meta-llama", []string{"llama-3.1", "llama-3.3", "llama-4-scout", "llama-4-maverick"}},
	{"mistralai", []string{"mistral-small", "mistral-large", "codestral", "devstral", "ministral"}},
	{"qwen", []string{"qwen3", "qwen3-coder", "qwen2.5-coder", "qwq"}},
	{"deepseek", []string{"deepseek-chat", "deepseek-r1", "deepseek-v3.1"}},
	{"google", []string{"gemma-3", "gemini-2.5-flash", "gemini-2.5-pro"}},
	{"microsoft", []string{"phi-4", "phi-4-mini", "phi-4-reasoning"}},
	{"nvidia", []string{"nemotron-nano", "nemotron-super"}},
	{"x-ai", []string{"grok-3-mini", "grok-4", "grok-code-fast"}},
	{"z-ai", []string{"glm-4.5", "glm-4.5-air"}},
	{"nousresearch", []string{"hermes-4"}},
	{"liquid", []string{"lfm-2", "lfm-3"}},
}

var (
	bulkSizes    = []string{"1b", "3b", "8b", "14b", "24b", "32b", "70b", "120b", "235b"}
	bulkVariants = []string{"", "-instruct", "-thinking"}
)

// bulkTarget is how many of OpenRouter's models past the hand-listed ones
// the demo lists.
const bulkTarget = 300

func hashOf(text string) uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(text))
	return h.Sum32()
}

// seedModels lists every provider's models, the servers' and endpoints'
// own listings and OpenRouter's long tail; classes and tools are worked
// out in modelView.
func seedModels(providers []wire.Provider) []wire.Model {
	var models []wire.Model
	for _, p := range providers {
		for _, l := range listings[p.ID] {
			models = append(models, wire.Model{
				ID: p.ID + "/" + l.id, Provider: p.ID, Name: l.name, Tier: p.Tier, Params: l.params, Context: l.context,
				Tools: l.tools == "yes", ToolsKnown: l.tools != "", ToolsBy: toolsSource(p, l.tools),
				Vision: l.vision, Reasoning: l.think, Local: p.Kind == wire.ProviderLocal, Favourite: l.favourite,
			})
		}
		if p.ID != openRouter {
			continue
		}
		var candidates []string
		for _, group := range bulkFamilies {
			for _, family := range group.families {
				for _, size := range bulkSizes {
					for _, variant := range bulkVariants {
						candidates = append(candidates, group.org+"/"+family+"-"+size+variant)
					}
				}
			}
		}
		// every k-th candidate keeps each family present while landing near the target
		stride := max(1, len(candidates)/bulkTarget)
		contexts := []int{8192, 32768, 65536, 131072, 131072, 200000, 262144, 1048576}
		for i := 0; i < len(candidates); i += stride {
			id := candidates[i]
			h := hashOf(id)
			_, rest, _ := strings.Cut(id, "/")
			tools := []string{"yes", "yes", "no", ""}[h%4]
			models = append(models, wire.Model{
				ID: p.ID + "/" + id, Provider: p.ID, Name: prettyName(rest), Tier: p.Tier,
				Context: contexts[h>>3%uint32(len(contexts))], Tools: tools == "yes", ToolsKnown: tools != "", ToolsBy: toolsSource(p, tools),
				Vision: h%5 == 0, Reasoning: strings.Contains(id, "thinking") || strings.Contains(id, "-r1"),
			})
		}
	}
	return models
}

// toolsSource is what said whether a model calls tools: a server's own
// listing or an endpoint's.
func toolsSource(p wire.Provider, said string) string {
	switch {
	case said == "":
		return ""
	case p.Kind == wire.ProviderLocal:
		return "server"
	}
	return "listing"
}

// prettyName turns "qwen3-coder-32b-instruct" into "Qwen3 Coder 32B Instruct".
func prettyName(id string) string {
	words := strings.Split(id, "-")
	for i, word := range words {
		if word == "" {
			continue
		}
		last := word[len(word)-1]
		if (last == 'b' || last == 'B') && len(word) > 1 && word[0] >= '0' && word[0] <= '9' {
			words[i] = strings.ToUpper(word)
			continue
		}
		words[i] = strings.ToUpper(word[:1]) + word[1:]
	}
	return strings.Join(words, " ")
}

// The Gate's class rules, as its catalogue applies them: the person's
// setting, then the parameter count, then the listing, then the words of
// the id, then standard.
var (
	lightWords  = []string{"mini", "nano", "lite", "haiku", "small", "tiny", "micro", "instant", "flash"}
	strongWords = []string{"opus", "pro", "max", "ultra", "sol", "large", "thinking", "reasoner", "r1", "o1", "o3"}
	sizeInID    = regexp.MustCompile(`(?i)(?:^|[^a-z0-9.])([0-9]+(?:\.[0-9]+)?)([bm])(?:$|[^a-z0-9])`)
	sizeSaid    = regexp.MustCompile(`^([0-9]+(?:\.[0-9]+)?)([BMT])$`)
)

const (
	lightParams    = 4.5e9
	standardParams = 14e9
)

// paramsOf is a model's parameter count: the one its listing says, else the
// one in its id, 0 when neither does.
func paramsOf(m wire.Model) float64 {
	if said := sizeSaid.FindStringSubmatch(m.Params); said != nil {
		n, _ := strconv.ParseFloat(said[1], 64)
		return n * map[string]float64{"M": 1e6, "B": 1e9, "T": 1e12}[said[2]]
	}
	_, model, _ := strings.Cut(m.ID, "/")
	found := sizeInID.FindStringSubmatch(model)
	if found == nil {
		return 0
	}
	n, _ := strconv.ParseFloat(found[1], 64)
	if strings.EqualFold(found[2], "m") {
		return n * 1e6
	}
	return n * 1e9
}

// classOf is a model's class and what decided it.
func classOf(m wire.Model, setting string) (string, string) {
	if slices.Contains([]string{wire.ClassLight, wire.ClassStandard, wire.ClassStrong}, setting) {
		return setting, "setting"
	}
	if n := paramsOf(m); n > 0 {
		switch {
		case n <= lightParams:
			return wire.ClassLight, "size"
		case n <= standardParams:
			return wire.ClassStandard, "size"
		}
		return wire.ClassStrong, "size"
	}
	switch {
	case m.Reasoning:
		return wire.ClassStrong, "listing"
	case m.Context > 0 && m.Context <= 8192:
		return wire.ClassLight, "listing"
	}
	_, model, _ := strings.Cut(m.ID, "/")
	strong := false
	for _, token := range strings.FieldsFunc(strings.ToLower(model), func(r rune) bool { return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9') }) {
		if slices.Contains(lightWords, token) {
			return wire.ClassLight, "name"
		}
		strong = strong || slices.Contains(strongWords, token)
	}
	if strong {
		return wire.ClassStrong, "name"
	}
	return wire.ClassStandard, "default"
}

package demo

import (
	"hash/fnv"
	"strings"
	"time"

	"ryoku/oni/wire"
)

// seedProviders are the providers as the daemon lists them: the servers on
// this machine first, then the catalogue, then the user's own. Key state,
// health and what Oni sent are worked out when a reply is made.
func seedProviders(now time.Time) []wire.Provider {
	midnight := time.Date(now.UTC().Year(), now.UTC().Month(), now.UTC().Day()+1, 0, 0, 0, 0, time.UTC)
	minute := now.Add(40 * time.Second)
	return []wire.Provider{
		{ID: "ollama-local", Name: "Ollama", Kind: "local", Tier: "local", BaseURL: "http://127.0.0.1:11434/v1", Protocol: "chat", Auth: "none", Enabled: true, Keyless: true},
		{ID: "llamacpp", Name: "llama.cpp", Kind: "local", Tier: "local", BaseURL: "http://127.0.0.1:8080/v1", Protocol: "chat", Auth: "none", Enabled: true, Keyless: true},
		{ID: "anthropic", Name: "Anthropic", Kind: "builtin", Tier: "paid", BaseURL: "https://api.anthropic.com", Protocol: "anthropic", Auth: "header:x-api-key", Key: "ANTHROPIC_API_KEY", SignupURL: "https://console.anthropic.com/settings/keys", Enabled: true,
			ExtraHeaders: map[string]string{"anthropic-version": "2023-06-01"},
			Limits: []wire.Limit{
				{Span: "minute", Unit: "requests", Limit: 50, Remaining: new(int64(47)), Reset: ms(minute), Source: "headers"},
				{Span: "minute", Unit: "tokens", Limit: 40000, Remaining: new(int64(31200)), Reset: ms(minute), Source: "headers"},
			}},
		{ID: "openai", Name: "OpenAI", Kind: "builtin", Tier: "paid", BaseURL: "https://api.openai.com/v1", Protocol: "responses", Auth: "bearer", Key: "OPENAI_API_KEY", SignupURL: "https://platform.openai.com/api-keys"},
		{ID: "openrouter", Name: "OpenRouter", Kind: "builtin", Tier: "credits", BaseURL: "https://openrouter.ai/api/v1", Protocol: "chat", Auth: "bearer", Key: "OPENROUTER_API_KEY", SignupURL: "https://openrouter.ai/keys", Enabled: true,
			Note:         "Models tagged free answer without credit, a limited number of times a day.",
			ExtraHeaders: map[string]string{"X-Title": "Ryoku Oni"},
			Limits:       []wire.Limit{{Span: "day", Unit: "requests", Limit: 1000, Remaining: new(int64(884)), Reset: ms(midnight), Source: "headers"}},
			Credits:      &wire.Credits{Limit: new(10.0), Remaining: new(6.42), Used: 3.58, Currency: "USD", Seen: ms(now.Add(-3 * time.Minute))}},
		{ID: "cerebras", Name: "Cerebras", Kind: "builtin", Tier: "free", BaseURL: "https://api.cerebras.ai/v1", Protocol: "chat", Auth: "bearer", Key: "CEREBRAS_API_KEY", SignupURL: "https://cloud.cerebras.ai", Enabled: true,
			Limits: []wire.Limit{
				{Span: "day", Unit: "tokens", Limit: 1000000, Remaining: new(int64(612400)), Reset: ms(midnight), Source: "headers"},
				{Span: "minute", Unit: "requests", Limit: 30, Remaining: new(int64(27)), Reset: ms(minute), Source: "headers"},
			}},
		{ID: "groq", Name: "Groq", Kind: "builtin", Tier: "free", BaseURL: "https://api.groq.com/openai/v1", Protocol: "chat", Auth: "bearer", Key: "GROQ_API_KEY", SignupURL: "https://console.groq.com/keys", Enabled: true, CoolUntil: ms(now.Add(4 * time.Minute)),
			Limits: []wire.Limit{
				{Span: "day", Unit: "requests", Limit: 1000, Remaining: new(int64(0)), Reset: ms(midnight), Source: "headers"},
				{Span: "minute", Unit: "requests", Limit: 30, Source: "documented"},
			}},
		{ID: "google", Name: "Google AI Studio", Kind: "builtin", Tier: "free", BaseURL: "https://generativelanguage.googleapis.com/v1beta/openai", Protocol: "chat", Auth: "bearer", Key: "GEMINI_API_KEY", SignupURL: "https://aistudio.google.com/apikey", Enabled: true,
			Limits: []wire.Limit{{Span: "minute", Unit: "requests", Limit: 15, Source: "documented"}, {Span: "day", Unit: "tokens", Limit: 20000, Source: "documented"}}},
		{ID: "mistral", Name: "Mistral", Kind: "builtin", Tier: "free", BaseURL: "https://api.mistral.ai/v1", Protocol: "chat", Auth: "bearer", Key: "MISTRAL_API_KEY", SignupURL: "https://console.mistral.ai/api-keys", Enabled: true,
			Limits: []wire.Limit{{Span: "minute", Unit: "tokens", Limit: 500000, Source: "documented"}}},
		{ID: "github", Name: "GitHub Models", Kind: "builtin", Tier: "free", BaseURL: "https://models.github.ai/inference", Protocol: "chat", Auth: "bearer", Key: "GITHUB_TOKEN", SignupURL: "https://github.com/settings/tokens", Enabled: true,
			Limits: []wire.Limit{{Span: "minute", Unit: "requests", Limit: 15, Source: "documented"}, {Span: "day", Unit: "requests", Limit: 150, Source: "documented"}}},
		{ID: "ovh", Name: "OVHcloud AI Endpoints", Kind: "builtin", Tier: "free", BaseURL: "https://oai.endpoints.kepler.ai.cloud.ovh.net/v1", Protocol: "chat", Auth: "none", Note: "It needs no key and allows a few requests a minute.", Enabled: true, Keyless: true,
			Limits: []wire.Limit{{Span: "minute", Unit: "requests", Limit: 2, Source: "documented"}}},
		{ID: "custom-lab", Name: "Lab server", Kind: "custom", Tier: "paid", BaseURL: "https://llm.lab.example/v1", Protocol: "chat", Auth: "bearer", Key: "LAB_LLM_KEY", Enabled: true},
	}
}

// head is one hand-listed model: the ones a reader knows by name.
type head struct {
	id, name, params       string
	context, quality, pace int
	tools, vision, reason  bool
	favourite              bool
}

var heads = map[string][]head{
	"anthropic": {
		{"claude-opus-4-5", "Claude Opus 4.5", "", 200000, 1, 620, true, true, true, false},
		{"claude-sonnet-4-5", "Claude Sonnet 4.5", "", 200000, 2, 340, true, true, true, true},
		{"claude-haiku-4-5", "Claude Haiku 4.5", "", 200000, 14, 90, true, true, true, false},
		{"claude-opus-4-1", "Claude Opus 4.1", "", 200000, 5, 700, true, true, true, false},
		{"claude-sonnet-4", "Claude Sonnet 4", "", 200000, 8, 360, true, true, true, false},
		{"claude-3-7-sonnet", "Claude 3.7 Sonnet", "", 200000, 16, 380, true, true, true, false},
		{"claude-3-5-haiku", "Claude 3.5 Haiku", "", 200000, 44, 110, true, true, false, false},
	},
	"openai": {
		{"gpt-5.1", "GPT-5.1", "", 400000, 3, 420, true, true, true, false},
		{"gpt-5.1-codex", "GPT-5.1 Codex", "", 400000, 4, 400, true, true, true, false},
		{"gpt-5", "GPT-5", "", 400000, 6, 460, true, true, true, false},
		{"gpt-5-mini", "GPT-5 mini", "", 400000, 22, 160, true, true, true, false},
		{"gpt-5-nano", "GPT-5 nano", "", 400000, 60, 70, true, true, true, false},
		{"gpt-4.1", "GPT-4.1", "", 1047576, 18, 300, true, true, false, false},
		{"gpt-4.1-mini", "GPT-4.1 mini", "", 1047576, 40, 150, true, true, false, false},
		{"o4-mini", "o4-mini", "", 200000, 20, 380, true, true, true, false},
	},
	"openrouter": {
		{"qwen/qwen3-coder", "Qwen3 Coder", "480B", 262144, 10, 280, true, false, false, true},
		{"deepseek/deepseek-r1", "DeepSeek R1", "671B", 163840, 12, 520, false, false, true, false},
		{"moonshotai/kimi-k2", "Kimi K2", "1T", 262144, 11, 300, true, false, false, false},
		{"z-ai/glm-4.6", "GLM 4.6", "", 202752, 13, 310, true, false, true, false},
	},
	"cerebras": {
		{"qwen-3-coder-480b", "Qwen 3 Coder", "480B", 131072, 10, 12, true, false, false, true},
		{"gpt-oss-120b", "GPT OSS", "120B", 131072, 24, 9, true, false, true, false},
		{"llama-3.3-70b", "Llama 3.3", "70B", 65536, 48, 8, true, false, false, false},
		{"qwen-3-32b", "Qwen 3", "32B", 65536, 70, 7, true, false, true, false},
		{"llama3.1-8b", "Llama 3.1", "8B", 8192, 240, 4, true, false, false, false},
	},
	"groq": {
		{"llama-3.3-70b-versatile", "Llama 3.3 Versatile", "70B", 131072, 48, 20, true, false, false, false},
		{"llama-3.1-8b-instant", "Llama 3.1 Instant", "8B", 131072, 240, 6, true, false, false, false},
		{"openai/gpt-oss-120b", "GPT OSS", "120B", 131072, 24, 18, true, false, true, false},
		{"openai/gpt-oss-20b", "GPT OSS", "20B", 131072, 130, 10, true, false, true, false},
		{"qwen/qwen3-32b", "Qwen 3", "32B", 131072, 70, 16, true, false, true, false},
		{"moonshotai/kimi-k2-instruct", "Kimi K2 Instruct", "1T", 262144, 11, 40, true, false, false, false},
		{"meta-llama/llama-4-maverick-17b", "Llama 4 Maverick", "17B", 131072, 56, 22, true, true, false, false},
		{"meta-llama/llama-4-scout-17b", "Llama 4 Scout", "17B", 131072, 80, 14, true, true, false, false},
	},
	"google": {
		{"gemini-2.5-pro", "Gemini 2.5 Pro", "", 1048576, 7, 480, true, true, true, false},
		{"gemini-2.5-flash", "Gemini 2.5 Flash", "", 1048576, 26, 120, true, true, true, false},
		{"gemini-2.5-flash-lite", "Gemini 2.5 Flash Lite", "", 1048576, 66, 60, true, true, false, false},
		{"gemini-2.0-flash", "Gemini 2.0 Flash", "", 1048576, 52, 100, true, true, false, false},
		{"gemma-3-27b-it", "Gemma 3", "27B", 131072, 92, 180, false, true, false, false},
		{"gemma-3-12b-it", "Gemma 3", "12B", 131072, 150, 120, false, true, false, false},
		{"gemma-3n-e4b-it", "Gemma 3n", "4B", 32768, 300, 70, false, true, false, false},
	},
	"mistral": {
		{"mistral-large-latest", "Mistral Large", "123B", 131072, 34, 260, true, false, false, false},
		{"mistral-medium-latest", "Mistral Medium", "", 131072, 38, 200, true, true, false, false},
		{"mistral-small-latest", "Mistral Small", "24B", 131072, 96, 110, true, true, false, false},
		{"codestral-latest", "Codestral", "22B", 262144, 58, 90, true, false, false, false},
		{"devstral-medium-latest", "Devstral Medium", "", 131072, 36, 210, true, false, false, false},
		{"magistral-medium-latest", "Magistral Medium", "", 131072, 42, 300, true, false, true, false},
		{"pixtral-large-latest", "Pixtral Large", "124B", 131072, 46, 280, true, true, false, false},
	},
	"github": {
		{"openai/gpt-4.1", "GPT-4.1", "", 1047576, 18, 320, true, true, false, false},
		{"openai/gpt-4.1-mini", "GPT-4.1 mini", "", 1047576, 40, 170, true, true, false, false},
		{"meta/llama-4-maverick-17b-128e-instruct", "Llama 4 Maverick", "17B", 131072, 56, 200, true, true, false, false},
		{"deepseek/deepseek-v3", "DeepSeek V3", "685B", 131072, 28, 300, true, false, false, false},
		{"microsoft/phi-4", "Phi-4", "14B", 16384, 170, 120, false, false, false, false},
		{"mistral-ai/codestral-2501", "Codestral 25.01", "22B", 262144, 58, 140, true, false, false, false},
		{"xai/grok-3-mini", "Grok 3 mini", "", 131072, 62, 150, true, false, true, false},
	},
	"ovh": {
		{"Meta-Llama-3_3-70B-Instruct", "Llama 3.3 Instruct", "70B", 131072, 48, 190, true, false, false, false},
		{"Qwen2.5-Coder-32B-Instruct", "Qwen2.5 Coder Instruct", "32B", 32768, 84, 160, true, false, false, false},
		{"DeepSeek-R1-Distill-Llama-70B", "DeepSeek R1 Distill", "70B", 131072, 76, 240, false, false, true, false},
		{"Mistral-Nemo-Instruct-2407", "Mistral Nemo Instruct", "12B", 118000, 180, 100, true, false, false, false},
		{"Mistral-Small-3.2-24B-Instruct-2506", "Mistral Small 3.2", "24B", 131072, 96, 130, true, true, false, false},
	},
	"ollama-local": {
		{"qwen2.5-coder:14b", "Qwen2.5 Coder", "14B", 32768, 140, 520, true, false, false, true},
		{"gemma3:12b", "Gemma 3", "12B", 131072, 150, 480, false, true, false, false},
		{"qwen3:8b", "Qwen 3", "8B", 40960, 210, 300, true, false, true, false},
		{"deepseek-r1:14b", "DeepSeek R1", "14B", 131072, 160, 640, false, false, true, false},
		{"llama3.2:3b", "Llama 3.2", "3B", 131072, 420, 140, true, false, false, false},
		{"phi4:14b", "Phi-4", "14B", 16384, 170, 500, false, false, false, false},
		{"mistral-nemo:12b", "Mistral Nemo", "12B", 1024000, 180, 440, true, false, false, false},
		{"granite3.3:8b", "Granite 3.3", "8B", 131072, 260, 320, true, false, false, false},
		{"lfm3-omni:2b", "LFM3 Omni", "2B", 32768, 520, 90, true, true, false, false},
	},
	"custom-lab": {
		{"qwen3-coder-30b", "Qwen3 Coder", "30B", 262144, 88, 210, true, false, false, false},
		{"gpt-oss-120b", "GPT OSS", "120B", 131072, 24, 380, true, false, true, false},
		{"gemma-3-27b", "Gemma 3", "27B", 131072, 92, 260, false, true, false, false},
		{"devstral-small-24b", "Devstral Small", "24B", 131072, 100, 230, true, false, false, false},
		{"nomic-embed-code", "Nomic Embed Code", "7B", 8192, 900, 40, false, false, false, false},
		{"lfm3-omni-2b", "LFM3 Omni", "2B", 32768, 520, 60, true, true, false, false},
	},
}

// bulk is OpenRouter's long tail, which is what makes a model list need a
// search: every family in several sizes, variants and price tags.
var bulkFamilies = []struct {
	org      string
	families []string
}{
	{"meta-llama", []string{"llama-3.1", "llama-3.2", "llama-3.3", "llama-4-scout", "llama-4-maverick", "llama-guard-4"}},
	{"mistralai", []string{"mistral-small", "mistral-medium", "mistral-large", "codestral", "devstral", "ministral", "pixtral", "magistral", "mistral-nemo"}},
	{"qwen", []string{"qwen3", "qwen3-coder", "qwen3-max", "qwen2.5", "qwen2.5-coder", "qwq", "qvq"}},
	{"deepseek", []string{"deepseek-chat", "deepseek-r1", "deepseek-v3", "deepseek-v3.1", "deepseek-r1-distill"}},
	{"google", []string{"gemma-3", "gemma-3n", "gemini-2.5-flash", "gemini-2.0-flash", "gemini-2.5-pro"}},
	{"microsoft", []string{"phi-4", "phi-4-mini", "phi-4-reasoning", "wizardlm-2", "mai-ds-r1"}},
	{"nvidia", []string{"nemotron-nano", "nemotron-super", "nemotron-ultra", "llama-3.1-nemotron"}},
	{"cohere", []string{"command-r", "command-r-plus", "command-a"}},
	{"x-ai", []string{"grok-3", "grok-3-mini", "grok-4", "grok-code-fast"}},
	{"moonshotai", []string{"kimi-k2", "kimi-dev"}},
	{"z-ai", []string{"glm-4.5", "glm-4.5-air", "glm-4.5v", "glm-4.6"}},
	{"minimax", []string{"minimax-m1", "minimax-m2"}},
	{"amazon", []string{"nova-lite", "nova-micro", "nova-pro", "nova-premier"}},
	{"nousresearch", []string{"hermes-3", "hermes-4", "deephermes-3"}},
	{"liquid", []string{"lfm-2", "lfm-3", "lfm-7b"}},
	{"openai", []string{"gpt-oss", "gpt-5", "gpt-5-mini", "gpt-4.1", "o4-mini"}},
	{"anthropic", []string{"claude-sonnet", "claude-haiku", "claude-opus"}},
	{"perplexity", []string{"sonar", "sonar-pro", "sonar-reasoning", "sonar-deep-research"}},
	{"ai21", []string{"jamba-mini", "jamba-large"}},
	{"inception", []string{"mercury", "mercury-coder"}},
	{"baidu", []string{"ernie-4.5", "ernie-4.5-vl"}},
	{"tencent", []string{"hunyuan-a13b", "hunyuan-t1"}},
	{"alibaba", []string{"tongyi-deepresearch", "wan-2.5"}},
	{"thudm", []string{"glm-z1", "glm-4-32b"}},
	{"cognitivecomputations", []string{"dolphin-mistral", "dolphin3.0", "dolphin3.0-r1"}},
	{"sao10k", []string{"l3-lunaris", "l3.1-euryale", "l3.3-euryale"}},
	{"thedrummer", []string{"rocinante", "unslopnemo", "anubis", "skyfall", "cydonia"}},
	{"neversleep", []string{"llama-3-lumimaid", "noromaid"}},
	{"arcee-ai", []string{"virtuoso", "maestro-reasoning", "coder", "spotlight"}},
	{"inflection", []string{"inflection-3-pi", "inflection-3-productivity"}},
	{"aion-labs", []string{"aion-1.0", "aion-1.0-mini", "aion-rp"}},
	{"shisa-ai", []string{"shisa-v2"}},
	{"opengvlab", []string{"internvl3"}},
	{"bytedance", []string{"ui-tars", "seed-oss"}},
	{"stepfun-ai", []string{"step3"}},
	{"morph", []string{"morph-v3-fast", "morph-v3-large"}},
}

var (
	bulkSizes    = []string{"1b", "3b", "4b", "7b", "8b", "12b", "14b", "20b", "24b", "27b", "32b", "70b", "72b", "90b", "120b", "235b", "405b", "480b"}
	bulkVariants = []string{"", "-instruct", "-preview", "-thinking", "-turbo", "-0905", "-2512"}
	bulkTags     = []string{"", ":free", ":nitro", ":floor", ":extended"}
)

const bulkTarget = 2360

func hashOf(text string) uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(text))
	return h.Sum32()
}

// seedModels builds the catalogue: the hand-listed heads, then OpenRouter's
// tail. Availability follows the providers as seeded; ops keep it current.
func seedModels(providers []wire.Provider) []wire.Model {
	tier := map[string]string{}
	local := map[string]bool{}
	for _, p := range providers {
		tier[p.ID], local[p.ID] = p.Tier, p.Kind == "local"
	}
	var models []wire.Model
	for _, p := range providers {
		for _, h := range heads[p.ID] {
			models = append(models, wire.Model{
				ID: p.ID + "/" + h.id, Provider: p.ID, Name: h.name, Tier: tier[p.ID], Params: h.params,
				Context: h.context, QualityRank: h.quality, SpeedRank: h.pace,
				Tools: h.tools, Vision: h.vision, Reasoning: h.reason, Local: local[p.ID], Favourite: h.favourite,
			})
		}
	}
	var candidates []string
	for _, group := range bulkFamilies {
		for _, family := range group.families {
			for _, size := range bulkSizes {
				for _, variant := range bulkVariants {
					for _, tag := range bulkTags {
						candidates = append(candidates, group.org+"/"+family+"-"+size+variant+tag)
					}
				}
			}
		}
	}
	// every k-th candidate keeps each family present while landing on the target count
	stride := max(1, len(candidates)/bulkTarget)
	contexts := []int{8192, 16384, 32768, 65536, 131072, 131072, 200000, 262144, 1048576}
	for i := 0; i < len(candidates); i += stride {
		id := candidates[i]
		h := hashOf(id)
		modelTier := tier["openrouter"]
		if strings.HasSuffix(id, ":free") {
			modelTier = "free"
		}
		_, rest, _ := strings.Cut(id, "/")
		name, _, _ := strings.Cut(rest, ":")
		size := ""
		for _, s := range bulkSizes {
			if strings.Contains(name, "-"+s) {
				size = strings.ToUpper(s)
			}
		}
		models = append(models, wire.Model{
			ID: "openrouter/" + id, Provider: "openrouter", Name: prettyName(name), Tier: modelTier, Params: size,
			Context: contexts[h%uint32(len(contexts))], QualityRank: 30 + int(h>>4%940), SpeedRank: 20 + int(h>>9%900),
			Tools: h%3 != 0, Vision: h%5 == 0, Reasoning: strings.Contains(id, "thinking") || strings.Contains(id, "r1") || h%7 == 0,
		})
	}
	sortModels(models)
	return models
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

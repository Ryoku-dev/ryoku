package catalog

import (
	"regexp"
	"strings"
	"unicode"
)

// DisplayName is m as a person reads it: its listing's own name when that
// says more than the id, else the id tidied, so qwen7b reads Qwen 7B and
// claude-sonnet-4-5 reads Claude Sonnet 4.5.
func DisplayName(m *Model) string {
	if name := strings.TrimSpace(m.Name); name != "" && name != m.ID {
		return name
	}
	return TidyID(m.ID)
}

// acronyms are id words written in capitals.
var acronyms = map[string]string{
	"gpt": "GPT", "glm": "GLM", "vl": "VL", "oss": "OSS", "moe": "MoE", "it": "IT", "ai": "AI", "llm": "LLM",
	"r1": "R1", "v2": "V2", "v3": "V3", "qwq": "QwQ", "qvq": "QVQ", "gguf": "GGUF", "awq": "AWQ", "fp8": "FP8",
	"bf16": "BF16", "fp16": "FP16", "api": "API", "acp": "ACP", "o1": "o1", "o3": "o3", "o4": "o4",
}

// sizeWord is a word that is a parameter count: 7b, 1.5b, 270m, a3b.
var sizeWord = regexp.MustCompile(`^(a?)([0-9]+(?:\.[0-9]+)?)([bm])$`)

// nameAndSize is a word that runs a name into a size: qwen7b.
var nameAndSize = regexp.MustCompile(`^([a-z]{2,})([0-9]+(?:\.[0-9]+)?[bm])$`)

// TidyID is a model id made readable: the part after the last slash, its
// words spaced and capitalised, sizes in capitals, version numbers joined
// with dots. An id with capitals of its own keeps them.
func TidyID(id string) string {
	if i := strings.LastIndex(id, "/"); i >= 0 && i < len(id)-1 {
		id = id[i+1:]
	}
	id = strings.TrimSuffix(id, ":latest")
	raw := strings.FieldsFunc(id, func(r rune) bool { return r == '-' || r == '_' || r == ' ' || r == ':' })
	var words []string
	for _, w := range raw {
		if m := nameAndSize.FindStringSubmatch(strings.ToLower(w)); m != nil && w == strings.ToLower(w) {
			words = append(words, m[1], m[2])
			continue
		}
		words = append(words, w)
	}
	out := make([]string, 0, len(words))
	for i := 0; i < len(words); i++ {
		w := words[i]
		// claude-sonnet-4-5: single-digit words in a row are one version
		if isDigits(w) && len(w) <= 2 {
			version := w
			for i+1 < len(words) && isDigits(words[i+1]) && len(words[i+1]) == 1 {
				version += "." + words[i+1]
				i++
			}
			out = appendVersion(out, version)
			continue
		}
		out = appendWord(out, w)
	}
	if len(out) == 0 {
		return id
	}
	return strings.Join(out, " ")
}

// appendVersion puts a version after GPT with a dash, as GPT-5.1 is
// written, and as a word of its own after anything else.
func appendVersion(out []string, version string) []string {
	if n := len(out); n > 0 && out[n-1] == "GPT" {
		out[n-1] += "-" + version
		return out
	}
	return append(out, version)
}

func appendWord(out []string, w string) []string {
	lower := strings.ToLower(w)
	switch {
	case w != lower:
		// the id's own capitals stand
		return append(out, w)
	case acronyms[lower] != "":
		return append(out, acronyms[lower])
	case sizeWord.MatchString(lower):
		m := sizeWord.FindStringSubmatch(lower)
		return append(out, strings.ToUpper(m[1])+m[2]+strings.ToUpper(m[3]))
	}
	// gpt-4o, gpt-5.1: a version run into letters after GPT
	if n := len(out); n > 0 && out[n-1] == "GPT" && lower != "" && unicode.IsDigit(rune(lower[0])) {
		out[n-1] += "-" + lower
		return out
	}
	runes := []rune(lower)
	runes[0] = unicode.ToUpper(runes[0])
	return append(out, string(runes))
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

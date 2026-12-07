package responses

import (
	"strings"

	"ryoku/oni/internal/llm"
)

// ownReasoningPrefix starts the id of every reasoning item the Responder
// makes for reasoning another provider wrote. Such an item's
// encrypted_content is that provider's own seal, so it goes back into the
// neutral form untouched.
const ownReasoningPrefix = "rs_oni"

// sealReasoning is the neutral signature of a reasoning item. A provider's
// own item keeps its id beside its encrypted content, because replaying it
// with store off needs both; the id is never part of a provider's seal.
func sealReasoning(id, encrypted string) string {
	if encrypted == "" || id == "" || strings.HasPrefix(id, ownReasoningPrefix) {
		return encrypted
	}
	return id + "@" + encrypted
}

// openReasoning splits a neutral signature back into an item id (empty when
// it carries none) and the encrypted content. OpenAI's encrypted content is
// URL-safe base64 and never holds an at sign.
func openReasoning(sig string) (id, encrypted string) {
	if strings.HasPrefix(sig, "rs_") {
		if i := strings.IndexByte(sig, '@'); i > 3 {
			return sig[:i], sig[i+1:]
		}
	}
	return "", sig
}

// effortIn maps a Responses reasoning effort to the neutral one. The levels
// above high that newer models accept all mean "think as hard as you can".
func effortIn(effort string) string {
	switch effort {
	case "none":
		return llm.EffortOff
	case "minimal", "low":
		return llm.EffortLow
	case "medium":
		return llm.EffortMedium
	case "high", "xhigh", "max", "ultra":
		return llm.EffortHigh
	}
	return ""
}

// effortOut maps a neutral effort to the Responses one.
func effortOut(effort string) string {
	switch effort {
	case llm.EffortOff:
		return "none"
	case llm.EffortLow, llm.EffortMedium, llm.EffortHigh:
		return effort
	}
	return ""
}

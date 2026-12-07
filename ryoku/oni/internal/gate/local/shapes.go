package local

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"ryoku/oni/internal/gate/catalog"
)

// ollamaContext is the window Ollama gives a model it was not told otherwise,
// whatever the model was trained for: it cuts a longer prompt without a word,
// so routing must plan for it.
const ollamaContext = 4096

// llamaListing is GET /v1/models as llama-server and Ollama answer it.
// llama-server adds what the model reads (architecture, from the projector,
// even for a model not loaded) and its size and window (meta, null while it
// loads); a router adds each model's status.
type llamaListing struct {
	Data []llamaEntry `json:"data"`
}

type llamaEntry struct {
	ID           string `json:"id"`
	Architecture *struct {
		InputModalities []string `json:"input_modalities"`
	} `json:"architecture"`
	Meta *struct {
		NCtx      int   `json:"n_ctx"`
		NCtxTrain int   `json:"n_ctx_train"`
		NParams   int64 `json:"n_params"`
	} `json:"meta"`
	Status *struct {
		Value string `json:"value"`
	} `json:"status"`
}

// llamaProps is GET /props: the window the server actually runs, and what
// the model's chat template can do.
type llamaProps struct {
	DefaultGenerationSettings struct {
		NCtx int `json:"n_ctx"`
	} `json:"default_generation_settings"`
	NCtx      int `json:"n_ctx"`
	ModelInfo struct {
		NCtx int `json:"n_ctx"`
	} `json:"model_info"`
	ChatTemplateCaps map[string]json.RawMessage `json:"chat_template_caps"`
	Modalities       struct {
		Vision bool `json:"vision"`
	} `json:"modalities"`
}

func (props llamaProps) contextWindow() int {
	switch {
	case props.DefaultGenerationSettings.NCtx > 0:
		return props.DefaultGenerationSettings.NCtx
	case props.NCtx > 0:
		return props.NCtx
	}
	return props.ModelInfo.NCtx
}

// llamaModel reads one listed model. Tools are assumed until the server's
// props say otherwise: llama-server renders tools with --jinja, on by
// default.
func llamaModel(entry llamaEntry) catalog.Model {
	m := catalog.Model{ID: entry.ID, Name: modelName(entry.ID), Tools: true}
	if entry.Architecture != nil {
		m.Vision = slices.Contains(entry.Architecture.InputModalities, "image")
	}
	if entry.Meta != nil {
		m.Params = entry.Meta.NParams
		m.Context = entry.Meta.NCtx
		if m.Context == 0 {
			m.Context = entry.Meta.NCtxTrain
		}
	}
	return m
}

// applyProps takes the window the server runs, which may be smaller than the
// model's, and whether its template calls tools. A build too old to say
// keeps tools on; vision comes from props only when the listing had no
// architecture.
func applyProps(m *catalog.Model, props llamaProps, listed bool) {
	if n := props.contextWindow(); n > 0 {
		m.Context = n
	}
	if len(props.ChatTemplateCaps) > 0 {
		var tools bool
		if raw, ok := props.ChatTemplateCaps["supports_tool_calls"]; ok && json.Unmarshal(raw, &tools) == nil {
			m.Tools = tools
		}
		var levels []string
		if raw, ok := props.ChatTemplateCaps["reasoning_effort_levels"]; ok && json.Unmarshal(raw, &levels) == nil && len(levels) > 0 {
			m.Reasoning = true
		}
	}
	if !listed {
		m.Vision = m.Vision || props.Modalities.Vision
	}
}

// ollamaShow is POST /api/show.
type ollamaShow struct {
	Capabilities []string       `json:"capabilities"`
	ModelInfo    map[string]any `json:"model_info"`
	Details      struct {
		ParameterSize string `json:"parameter_size"`
	} `json:"details"`
	Parameters string `json:"parameters"`
}

// applyOllama takes what Ollama says of a model. Its window is the one the
// loaded model runs with, else num_ctx from the model file, else Ollama's
// default; never more than the model was trained for.
func applyOllama(m *catalog.Model, show ollamaShow, loaded int) {
	m.Vision = slices.Contains(show.Capabilities, "vision")
	m.Tools = slices.Contains(show.Capabilities, "tools")
	m.Reasoning = slices.Contains(show.Capabilities, "thinking")
	arch, _ := show.ModelInfo["general.architecture"].(string)
	trained := int(number(show.ModelInfo[arch+".context_length"]))
	m.Params = int64(number(show.ModelInfo["general.parameter_count"]))
	if m.Params == 0 {
		m.Params = parameterSize(show.Details.ParameterSize)
	}
	window := loaded
	if window == 0 {
		window = numCtx(show.Parameters)
	}
	if window == 0 {
		window = ollamaContext
	}
	if trained > 0 && trained < window {
		window = trained
	}
	m.Context = window
}

func number(value any) float64 {
	if n, ok := value.(float64); ok {
		return n
	}
	return 0
}

// numCtx reads num_ctx from Ollama's parameters, one "name value" a line.
func numCtx(parameters string) int {
	for line := range strings.SplitSeq(parameters, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[0] == "num_ctx" {
			if n, err := strconv.Atoi(fields[1]); err == nil && n > 0 {
				return n
			}
		}
	}
	return 0
}

// parameterSize reads Ollama's "2B", "7.6B" or "270M".
func parameterSize(size string) int64 {
	size = strings.ToUpper(strings.TrimSpace(size))
	scale := 1.0
	switch {
	case strings.HasSuffix(size, "B"):
		scale = 1e9
	case strings.HasSuffix(size, "M"):
		scale = 1e6
	case strings.HasSuffix(size, "K"):
		scale = 1e3
	default:
		return 0
	}
	n, err := strconv.ParseFloat(size[:len(size)-1], 64)
	if err != nil || n <= 0 {
		return 0
	}
	return int64(n * scale)
}

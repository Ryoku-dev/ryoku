package local

import (
	"encoding/json"
	"slices"

	"ryoku/oni/internal/gate/catalog"
)

// llamaListing is GET /v1/models as llama-server answers it: what the model
// reads and produces (architecture, from the model file and projector, even
// for a model not loaded), its size and window (meta, null while it loads);
// a router adds each model's status.
type llamaListing struct {
	Data []llamaEntry `json:"data"`
}

type llamaEntry struct {
	ID           string `json:"id"`
	Architecture *struct {
		InputModalities  []string `json:"input_modalities"`
		OutputModalities []string `json:"output_modalities"`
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

// text says the model writes text: a listing without output modalities is
// an older server's, whose models all do; a native decision model lists
// only decisions and a speech model only audio.
func (e llamaEntry) text() bool {
	if e.Architecture == nil || len(e.Architecture.OutputModalities) == 0 {
		return true
	}
	return slices.Contains(e.Architecture.OutputModalities, "text")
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
	// the server knows whether it loaded a projector for pictures, so its
	// word on vision stands over a model's name
	m := catalog.Model{ID: entry.ID, Name: modelName(entry.ID), Tools: true, ToolsBy: catalog.ToolsByServer, VisionBy: catalog.VisionByServer}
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

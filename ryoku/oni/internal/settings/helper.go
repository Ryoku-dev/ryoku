package settings

import (
	"encoding/json"
	"strings"
)

// Helper is oni.helper: Oni Helper's switch and choices. The read-aloud
// object oni.helper.tts is read by the speak package itself.
type Helper struct {
	On bool `json:"on"`
	// ModelQuick and ModelAsk are Gate model ids; "" is Auto.
	ModelQuick    string   `json:"modelQuick"`
	ModelAsk      string   `json:"modelAsk"`
	BrowserAuto   bool     `json:"browserAuto"`
	PinsRead      []string `json:"pinsRead"`
	PinsWrite     []string `json:"pinsWrite"`
	Languages     []string `json:"languages"`
	DisabledSites []string `json:"disabledSites"`
	DisabledApps  []string `json:"disabledApps"`
	// Rules are the person's own rules for every helper prompt; "" is none.
	Rules string `json:"rules"`
	// Prompts are the built-in prompt templates the person rewrote, by
	// action id; never nil.
	Prompts map[string]string `json:"prompts"`
}

// helperDefaults are oni.helper's defaults: off, Auto models, the browser
// extension added by itself, and the pins the window starts with.
func helperDefaults() Helper {
	return Helper{
		BrowserAuto: true,
		PinsRead:    []string{"translate", "explain", "summarize"},
		PinsWrite:   []string{"improve", "grammar", "translate"},
		Languages:   []string{},
		Prompts:     map[string]string{},
	}
}

// decodeHelper reads oni.helper over the defaults, keeping each default
// whose stored value has the wrong type.
func decodeHelper(raw json.RawMessage, out *Helper) {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		return
	}
	field(fields, "on", &out.On)
	field(fields, "browserAuto", &out.BrowserAuto)
	var model map[string]json.RawMessage
	if json.Unmarshal(fields["model"], &model) == nil {
		field(model, "quick", &out.ModelQuick)
		field(model, "ask", &out.ModelAsk)
	}
	var pins map[string]json.RawMessage
	if json.Unmarshal(fields["pins"], &pins) == nil {
		field(pins, "read", &out.PinsRead)
		field(pins, "write", &out.PinsWrite)
	}
	field(fields, "languages", &out.Languages)
	field(fields, "disabledSites", &out.DisabledSites)
	field(fields, "disabledApps", &out.DisabledApps)
	field(fields, "rules", &out.Rules)
	var prompts map[string]json.RawMessage
	if json.Unmarshal(fields["prompts"], &prompts) == nil {
		out.Prompts = map[string]string{}
		for id, raw := range prompts {
			var p string
			if json.Unmarshal(raw, &p) == nil && strings.TrimSpace(p) != "" {
				out.Prompts[id] = p
			}
		}
	}
	out.ModelQuick = strings.TrimSpace(out.ModelQuick)
	out.ModelAsk = strings.TrimSpace(out.ModelAsk)
	for _, list := range []*[]string{&out.PinsRead, &out.PinsWrite, &out.Languages, &out.DisabledSites, &out.DisabledApps} {
		if *list == nil {
			*list = []string{}
		}
	}
	if out.Prompts == nil {
		out.Prompts = map[string]string{}
	}
}

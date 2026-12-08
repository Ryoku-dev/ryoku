package discover

import (
	"strings"

	"ryoku/oni/internal/gate/catalog"
)

// merge is p with the models its listing adds after the ones it was saved
// with, every model settled. A saved model the listing names keeps its
// saved facts, and takes the listing's context when it had none; a model
// only the person's settings named takes what the listing says of it.
func merge(p catalog.Provider, r record) catalog.Provider {
	if len(r.Models) == 0 {
		return p
	}
	merged := p
	merged.Models = make([]catalog.Model, 0, len(p.Models)+len(r.Models))
	saved := make(map[string]int, len(p.Models))
	for _, m := range p.Models {
		if m.Named {
			continue
		}
		saved[strings.ToLower(m.ID)] = len(merged.Models)
		merged.Models = append(merged.Models, m)
	}
	for _, m := range r.Models {
		if i, ok := saved[strings.ToLower(m.ID)]; ok {
			if merged.Models[i].Context == 0 {
				merged.Models[i].Context = m.Context
			}
			continue
		}
		model := catalog.Model{
			ID: m.ID, Name: firstText(m.Name, m.ID), Tier: listedTier(p, m), Context: m.Context,
			Tools: m.ToolsKnown && m.Tools, Reasoning: m.Reasoning, Vision: m.Vision,
			Listed: true, ToolsUnknown: !m.ToolsKnown,
		}
		if m.ToolsKnown {
			model.ToolsBy = catalog.ToolsByListing
		}
		if m.VisionKnown {
			model.VisionBy = catalog.VisionByListing
		}
		merged.Models = append(merged.Models, model)
	}
	return catalog.Settle(merged)
}

// listedTier is the tier a listed model is routed by. Free stays honest: a
// model of a free provider that the listing prices is paid, and a paid
// provider's model is paid whatever the listing says.
func listedTier(p catalog.Provider, m listedModel) string {
	switch {
	case p.Tier == catalog.TierPaid:
		return catalog.TierPaid
	case m.Free, p.Keyless:
		// with no key there is no account to bill: the prices are a keyed plan's
		return ""
	case m.Priced && p.Tier == catalog.TierFree:
		return catalog.TierPaid
	}
	return ""
}

func firstText(values ...string) string {
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return ""
}

func firstNonZero(values ...int) int {
	for _, v := range values {
		if v != 0 {
			return v
		}
	}
	return 0
}

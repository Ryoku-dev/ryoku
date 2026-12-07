package discover

import (
	"strings"

	"ryoku/oni/internal/gate/catalog"
)

// merge is p with the models its listing adds after the curated ones. A
// curated model the listing names keeps its curated facts, and takes the
// listing's context when it had none.
func merge(p catalog.Provider, r record) catalog.Provider {
	if len(r.Models) == 0 {
		return p
	}
	merged := p
	merged.Models = make([]catalog.Model, len(p.Models), len(p.Models)+len(r.Models))
	copy(merged.Models, p.Models)
	curated := make(map[string]int, len(p.Models))
	for i := range p.Models {
		curated[strings.ToLower(p.Models[i].ID)] = i
	}
	for _, m := range r.Models {
		if i, ok := curated[strings.ToLower(m.ID)]; ok {
			if merged.Models[i].Context == 0 {
				merged.Models[i].Context = m.Context
			}
			continue
		}
		tier, offered := listedTier(p, m)
		if !offered {
			continue
		}
		merged.Models = append(merged.Models, catalog.Model{
			ID: m.ID, Name: firstText(m.Name, m.ID), Tier: tier, Context: m.Context,
			Tools: m.ToolsKnown && m.Tools, Reasoning: m.Reasoning, Vision: m.Vision,
			Listed: true, ToolsUnknown: !m.ToolsKnown,
		})
	}
	return merged
}

// listedTier is the tier a listed model is routed by, and whether Oni
// offers it at all. Free stays honest: a mixed provider's model is free only
// when its listing says so, and a free provider's model the listing prices
// is paid. A provider of renewed credits spends them on what it prices.
func listedTier(p catalog.Provider, m listedModel) (string, bool) {
	switch {
	case p.Tier == catalog.TierPaid:
		return catalog.TierPaid, true
	case m.Free:
		return p.Tier, true
	case p.Keyless && p.Listing.Mixed:
		// without a key only the free models answer
		return "", false
	case p.Keyless:
		// with no key there is no account to bill: the prices are a keyed plan's
		return p.Tier, true
	case p.Listing.Mixed, m.Priced && p.Tier == catalog.TierFree:
		return catalog.TierPaid, true
	}
	return p.Tier, true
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

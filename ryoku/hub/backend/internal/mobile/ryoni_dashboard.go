package mobile

import (
	"net/http"
	"slices"
)

type mobileHarness struct {
	ID                 string
	Enabled, Installed bool
	SignedIn           *bool
	Models             []struct{ Provider, ID, Name string }
}

type engineOption struct {
	ID        string `json:"id"`
	Engine    string `json:"engine"`
	Model     string `json:"model"`
	Default   bool   `json:"default"`
	selection map[string]any
}

func (data *ryoniSnapshot) engineOptions(owner string) []engineOption {
	result := []engineOption{}
	labels := map[string]string{"omp": "OMP", "codex": "Codex", "ryoni": "Ryoni", "pi": "Pi", "claude": "Claude Code", "opencode": "OpenCode", "little-coder": "little-coder"}
	for _, h := range data.Harnesses {
		label := labels[h.ID]
		if label == "" || !h.Enabled || !h.Installed || h.SignedIn != nil && !*h.SignedIn {
			continue
		}
		add := func(provider, id, name string) {
			selection := map[string]any{"harness": h.ID}
			if id != "" {
				selection["model"] = map[string]string{"provider": provider, "id": id, "harness": h.ID}
			}
			key := kitID(owner, "new-thread", h.ID+"\x00"+provider+"\x00"+id)
			result = append(result, engineOption{key, label, musicLabel(name, id), h.ID == data.DefaultHarness, selection})
		}
		if len(h.Models) == 0 && h.ID != "ryoni" {
			add("", "", "Default model")
		}
		for _, m := range h.Models[:min(200, len(h.Models))] {
			if m.ID != "" && m.Provider != "" {
				add(m.Provider, m.ID, m.Name)
			}
		}
	}
	return result
}

func (data *ryoniSnapshot) chooseEngine(owner, key string, op map[string]any) bool {
	for _, option := range data.engineOptions(owner) {
		if option.ID == key {
			for k, v := range option.selection {
				op[k] = v
			}
			return true
		}
	}
	return false
}

func (s Service) ryoniEngines(w http.ResponseWriter, r *http.Request, st state, id string) {
	data, err := ryoniRPC(r.Context(), map[string]any{"op": "harnesses"})
	if err != nil {
		fail(w, 503, ryoniUnavailable)
		return
	}
	s.kitResult(w, r, ryoniAccess, map[string]any{"options": data.engineOptions(st.Keys[id])})
}

type usageTotals struct {
	Tokens     int64   `json:"tokens"`
	Input      int64   `json:"input"`
	Output     int64   `json:"output"`
	CacheRead  int64   `json:"cacheRead"`
	CacheWrite int64   `json:"cacheWrite"`
	Calls      int64   `json:"calls"`
	Cost       float64 `json:"cost"`
}
type usageOverview struct {
	Days          int         `json:"days"`
	Conversations int         `json:"conversations"`
	Limited       bool        `json:"limited"`
	Totals        usageTotals `json:"totals"`
	Daily         []struct {
		Date   string  `json:"date"`
		Tokens int64   `json:"tokens"`
		Cost   float64 `json:"cost"`
	} `json:"daily"`
	Providers []struct {
		Provider string      `json:"provider"`
		Totals   usageTotals `json:"totals"`
	} `json:"providers"`
}
type usageAllowance struct {
	Provider    string   `json:"provider"`
	Label       string   `json:"label"`
	UsedPercent *float64 `json:"usedPercent,omitempty"`
	ResetsAt    float64  `json:"resetsAt,omitempty"`
}

func (s Service) ryoniUsage(w http.ResponseWriter, r *http.Request, _ state, _ string) {
	data, err := ryoniRPC(r.Context(), map[string]any{"op": "usage-overview"})
	if err != nil || data.UsageOverview == nil {
		fail(w, 503, "Usage hasn’t loaded from Ryoni yet.")
		return
	}
	if !s.stillAllowed(r, ryoniAccess) {
		fail(w, 403, "Sharing paused")
		return
	}
	if quotas, err := ryoniRPC(r.Context(), map[string]any{"op": "usage-allowance"}); err == nil {
		data.UsageAllowances = slices.DeleteFunc(quotas.UsageAllowances, func(q usageAllowance) bool { return q.UsedPercent == nil })
	}
	s.kitResult(w, r, ryoniAccess, map[string]any{"usage": data.UsageOverview, "limits": data.UsageAllowances})
}

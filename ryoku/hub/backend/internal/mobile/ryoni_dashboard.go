package mobile

import (
	"cmp"
	"net/http"
	"slices"
	"sync"
)

type mobileHarness struct {
	ID                 string
	Enabled, Installed bool
	SignedIn           *bool
	Models             []struct {
		Provider, ID, Name string
		Efforts            []string
		Effort             string
		Default            bool
	}
}

func (h mobileHarness) usable() bool {
	return h.Enabled && h.Installed && (h.SignedIn == nil || *h.SignedIn)
}

type engineOption struct {
	ID      string   `json:"id"`
	Engine  string   `json:"engine"`
	Model   string   `json:"model"`
	Default bool     `json:"default"`
	Efforts []string `json:"efforts"`
	Effort  string   `json:"effort"`

	connected bool
	selection map[string]any
}

// effortLevels keeps the list a phone may choose from short enough to render.
func effortLevels(list []string) []string {
	out := []string{}
	for _, level := range list[:min(12, len(list))] {
		if level != "" && len(level) <= 40 {
			out = append(out, level)
		}
	}
	return out
}

func (data *ryoniSnapshot) engineOptions(owner string) []engineOption {
	result := []engineOption{}
	labels := map[string]string{"omp": "OMP", "codex": "Codex", "ryoni": "Ryoni", "pi": "Pi", "claude": "Claude Code", "opencode": "OpenCode", "little-coder": "little-coder"}
	for _, h := range data.Harnesses {
		label := labels[h.ID]
		if label == "" || !h.usable() {
			continue
		}
		add := func(provider, id, name string, efforts []string, effort string) {
			selection := map[string]any{"harness": h.ID}
			if id != "" {
				selection["model"] = map[string]string{"provider": provider, "id": id, "harness": h.ID}
			}
			key := kitID(owner, "new-thread", h.ID+"\x00"+provider+"\x00"+id)
			connected := h.ID != "omp" && id != "" && (h.ID == "ryoni" || h.SignedIn != nil && *h.SignedIn)
			result = append(result, engineOption{key, label, musicLabel(name, id), h.ID == data.DefaultHarness, efforts, effort, connected, selection})
		}
		if len(h.Models) == 0 && h.ID != "ryoni" {
			add("", "", "Default model", []string{}, "")
		}
		for _, m := range h.Models[:min(200, len(h.Models))] {
			if m.ID != "" && m.Provider != "" {
				add(m.Provider, m.ID, m.Name, effortLevels(m.Efforts), m.Effort)
			}
		}
	}
	return result
}

// threadDefault is what a new thread gets when the phone names nothing.
type threadDefault struct {
	Model  string `json:"model"`
	Effort string `json:"effort"`
	Access string `json:"access"`
}

// The engine opens such a thread with full access, on its default harness, with that
// harness's marked model or else its first, at the model's own effort. OMP picks from
// its own settings, so its model stays unknown.
func (data *ryoniSnapshot) threadDefault() threadDefault {
	result := threadDefault{Access: "full"}
	for _, h := range data.Harnesses {
		if h.ID != data.DefaultHarness || h.ID == "omp" || !h.usable() || len(h.Models) == 0 {
			continue
		}
		model := h.Models[0]
		for _, m := range h.Models {
			if m.Default {
				model = m
				break
			}
		}
		result.Model, result.Effort = musicLabel(model.Name, musicLabel(model.ID, "")), musicLabel(model.Effort, "")
	}
	return result
}

// pickEngine is the model a new thread would use: the chosen key, or the first
// connected model when the phone did not name one.
func (data *ryoniSnapshot) pickEngine(owner, key string) *engineOption {
	for _, option := range data.engineOptions(owner) {
		if option.ID == key || key == "" && option.connected {
			return &option
		}
	}
	return nil
}

func (data *ryoniSnapshot) chooseEngine(owner, key string, op map[string]any) bool {
	option := data.pickEngine(owner, key)
	if option == nil {
		return false
	}
	for k, v := range option.selection {
		op[k] = v
	}
	return true
}

func (s Service) ryoniEngines(w http.ResponseWriter, r *http.Request, st state, id string) {
	data, err := ryoniRPC(r.Context(), map[string]any{"op": "harnesses"})
	if err != nil {
		ryoniOffline(w, ryoniUnavailable)
		return
	}
	s.ryoniResult(w, r, ryoniRight, map[string]any{"options": data.engineOptions(st.Keys[id]), "default": data.threadDefault()})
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
	Used        *float64 `json:"used,omitempty"`
	Limit       *float64 `json:"limit,omitempty"`
	Remaining   *float64 `json:"remaining,omitempty"`
	Unit        string   `json:"unit,omitempty"`
	Provider    string   `json:"provider"`
	Label       string   `json:"label"`
	UsedPercent *float64 `json:"usedPercent,omitempty"`
	ResetsAt    float64  `json:"resetsAt,omitempty"`
}

type dashboardTask struct {
	Title string `json:"title"`
	Bot   string `json:"bot"`
	At    int64  `json:"at"`
	State string `json:"state"`
	// A failed run is told as "held", like a paused task.
	Failed bool `json:"failed,omitempty"`
}

func (data *ryoniSnapshot) dashboardWork() ([]dashboardTask, []dashboardTask) {
	timeByTask := map[string]int64{}
	for _, run := range data.Workspace.Runs {
		timeByTask[run.TaskID] = max(timeByTask[run.TaskID], run.At)
	}
	names := map[string]string{}
	for _, bot := range data.Workspace.Bots {
		names[bot.ID] = musicLabel(bot.Name, "Ryoni")
	}
	recent := []dashboardTask{}
	lookup := map[string]dashboardTask{}
	for _, task := range data.Workspace.Tasks {
		row := dashboardTask{titleLabel(task.Title, "Task"), names[task.BotID], timeByTask[task.ID], musicLabel(task.Status, ""), task.failed()}
		if task.Flow != nil {
			row.State = musicLabel(task.stage(), "")
			if n := len(task.Flow.Log); n > 0 {
				row.At = max(row.At, task.Flow.Log[n-1].At)
			}
		}
		lookup[task.ID] = row
		recent = append(recent, row)
	}
	slices.Reverse(recent)
	slices.SortStableFunc(recent, func(a, b dashboardTask) int { return cmp.Compare(b.At, a.At) })
	upcoming := []dashboardTask{}
	for _, routine := range data.Workspace.Routines {
		row, ok := lookup[routine.TaskID]
		if !ok || routine.Paused || routine.Completed {
			continue
		}
		row.At, row.Failed = routine.NextAt, false
		row.State = musicLabel(routine.Cadence, "Scheduled")
		upcoming = append(upcoming, row)
	}
	slices.SortStableFunc(upcoming, func(a, b dashboardTask) int {
		if a.At == 0 || b.At == 0 {
			return cmp.Compare(b.At, a.At)
		}
		return cmp.Compare(a.At, b.At)
	})
	return recent[:min(5, len(recent))], upcoming[:min(5, len(upcoming))]
}

func (s Service) ryoniUsage(w http.ResponseWriter, r *http.Request, _ state, _ string) {
	var data, quotas, stats *ryoniSnapshot
	var calls sync.WaitGroup
	fetch := func(op string) *ryoniSnapshot {
		result, _ := ryoniRPC(r.Context(), map[string]any{"op": op})
		return result
	}
	calls.Go(func() { data = fetch("usage-overview") })
	calls.Go(func() { quotas = fetch("usage-allowance") })
	calls.Go(func() { stats = fetch("prowl-overview") })
	calls.Wait()
	if data == nil || data.UsageOverview == nil {
		fail(w, 503, "Usage hasn’t loaded from Ryoni yet.")
		return
	}
	recent, upcoming := data.dashboardWork()
	result := map[string]any{"usage": data.UsageOverview, "recent": recent, "upcoming": upcoming}
	if quotas != nil {
		result["limits"] = slices.DeleteFunc(quotas.UsageAllowances, func(q usageAllowance) bool {
			return q.UsedPercent == nil && q.Remaining == nil && q.Used == nil && q.Limit == nil
		})
	}
	if stats != nil && stats.ProwlOverview != nil {
		var indexed, queries, saved, answers int64
		for _, project := range stats.ProwlOverview.Projects {
			if project.Indexed {
				indexed++
			}
			queries += project.Queries
			saved += project.SavedTokens
			answers += project.AnswerTokens
		}
		result["prowl"] = map[string]any{"indexed": indexed, "queries": queries, "saved": saved, "answers": answers, "incomplete": stats.ProwlOverview.Incomplete}
	}
	s.ryoniResult(w, r, ryoniRight, result)
}

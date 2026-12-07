package bot

import (
	"cmp"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"ryoku/oni/wire"
)

// stepsShown bounds a bot's next steps to the most blocking few.
const stepsShown = 4

// spend is this calendar month of rec's tokens by schedule and by task;
// tasks are rec's, to name its runs' tasks with.
func (b *Bots) spend(rec wire.Bot, tasks []wire.BotTask) wire.BotSpend {
	now := b.now()
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	limit, used, _ := b.monthUse(rec)
	s := wire.BotSpend{
		Month: start.Format("2006-01"), Tokens: used, Cap: limit,
		WarnPercent: cmp.Or(b.limitHolder(rec).Budget.WarnPercent, wire.BotWarnPercent),
		Schedules:   []wire.BotNamedSpend{}, Tasks: []wire.BotNamedSpend{},
	}
	schedules := map[string]string{}
	for _, sch := range b.schedules(rec.ID) {
		schedules[sch.ID] = sch.Title
	}
	titles := map[string]string{}
	for _, t := range tasks {
		titles[t.ID] = t.Title
	}
	bySchedule, byTask := map[string]*wire.BotNamedSpend{}, map[string]*wire.BotNamedSpend{}
	add := func(m map[string]*wire.BotNamedSpend, id, name string, tokens int64) {
		n := m[id]
		if n == nil {
			n = &wire.BotNamedSpend{ID: id, Name: name}
			m[id] = n
		}
		n.Tokens += tokens
		n.Runs++
	}
	for _, r := range b.runsOf(rec.ID, 0, "") {
		if r.Started.Before(start) || r.Status == wire.BotRunQueued {
			continue
		}
		name := "Without a schedule"
		if r.Schedule != "" {
			name = cmp.Or(schedules[r.Schedule], "A removed schedule")
		}
		add(bySchedule, r.Schedule, name, r.Tokens)
		if r.Task != "" {
			add(byTask, r.Task, cmp.Or(titles[r.Task], "A cleared task"), r.Tokens)
		}
	}
	s.Schedules, s.Tasks = heaviest(bySchedule), heaviest(byTask)
	return s
}

func heaviest(m map[string]*wire.BotNamedSpend) []wire.BotNamedSpend {
	list := make([]wire.BotNamedSpend, 0, len(m))
	for _, n := range m {
		list = append(list, *n)
	}
	slices.SortFunc(list, func(x, y wire.BotNamedSpend) int {
		return cmp.Or(cmp.Compare(y.Tokens, x.Tokens), strings.Compare(x.Name, y.Name), strings.Compare(x.ID, y.ID))
	})
	return list
}

// steps is what rec lacks to work, most blocking first: a harness that
// cannot run, a locked Kura it needs, a missing folder, being paused, a
// month near or at its limit, never having run, then schedules that are
// off. d is the detail being built, its spend and tasks filled.
func (b *Bots) steps(rec wire.Bot, d wire.BotDetail) []wire.BotStep {
	steps := []wire.BotStep{}
	add := func(s wire.BotStep) {
		if len(steps) < stepsShown {
			steps = append(steps, s)
		}
	}
	if reason := harnessReason(rec); reason != "" {
		add(wire.BotStep{Key: "harness:" + rec.Harness, Kind: wire.BotStepHarness, Line: reason, Action: "Change harness"})
	}
	if len(rec.Kura) > 0 && b.o.KuraLocked() {
		add(wire.BotStep{Key: "kura", Kind: wire.BotStepKura, Line: "Kura is locked, and the bot uses items stored in it.", Action: "Unlock Kura"})
	}
	for _, f := range rec.Folders {
		if info, err := os.Stat(f.Path); err != nil || !info.IsDir() {
			add(wire.BotStep{Key: "folder:" + f.Path, Kind: wire.BotStepFolder, Line: f.Path + ", a folder it was given, is missing.", Action: "Change folders", Subject: f.Path})
		}
	}
	if rec.Paused {
		add(wire.BotStep{Key: "paused", Kind: wire.BotStepPaused, Line: rec.Name + " is paused.", Action: "Resume"})
	}
	if sp := d.Spend; sp.Cap > 0 && sp.Tokens*100 >= sp.Cap*int64(sp.WarnPercent) {
		line := fmt.Sprintf("It used %d%% of its tokens for this month.", sp.Tokens*100/sp.Cap)
		if sp.Tokens >= sp.Cap {
			line = "It used all its tokens for this month; its runs wait."
		}
		add(wire.BotStep{Key: "budget:" + sp.Month, Kind: wire.BotStepBudget, Line: line, Action: "Raise the limit"})
	}
	if len(d.Tasks) == 0 && len(d.Runs) == 0 {
		add(wire.BotStep{Key: "first", Kind: wire.BotStepFirst, Line: rec.Name + " has never run.", Action: "Give it a task"})
	}
	for _, s := range d.Schedules {
		if !s.Enabled {
			add(wire.BotStep{Key: "schedule:" + s.ID, Kind: wire.BotStepSchedule, Line: s.Title + " is off.", Action: "Turn it on", Subject: s.ID})
		}
	}
	return steps
}

// ClearTasks removes bot id's finished tasks, done or stopped; their runs
// stay, and a task a live run holds stays.
func (b *Bots) ClearTasks(id string) (wire.BotTaskClearResult, error) {
	b.mu.Lock()
	if _, err := b.load(id); err != nil {
		b.mu.Unlock()
		return wire.BotTaskClearResult{}, err
	}
	held := map[string]bool{}
	for _, l := range b.live {
		if l.file.Bot == id {
			held[l.file.Task] = true
			if l.file.Queue != nil {
				held[l.file.Queue.Task] = true
			}
		}
	}
	list := b.tasks(id)
	kept := slices.DeleteFunc(slices.Clone(list), func(t wire.BotTask) bool {
		return finished(t.Status) == 1 && !held[t.ID]
	})
	removed := len(list) - len(kept)
	if removed > 0 {
		if err := b.saveTasks(id, kept); err != nil {
			b.mu.Unlock()
			return wire.BotTaskClearResult{}, err
		}
	}
	b.mu.Unlock()
	if removed > 0 {
		b.changed(id)
	}
	return wire.BotTaskClearResult{Removed: removed}, nil
}

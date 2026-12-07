package bot

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"ryoku/oni/wire"
)

// A bot works as many tasks at once as it says: a run over that waits as
// queued, on disk, and starts when a run ends or the bot is given room;
// pausing the bot stops what waits.
func TestRunningQueuesRuns(t *testing.T) {
	f := newFixture(t)
	rec := f.bot("One at a time")
	if rec.Running != 1 || rec.Budget.WarnPercent != wire.BotWarnPercent {
		t.Fatalf("defaults = running %d, warn %d", rec.Running, rec.Budget.WarnPercent)
	}
	ctx := context.Background()
	first, err := f.bots.Run(ctx, wire.BotRunArgs{ID: rec.ID, Text: "slow one"})
	if err != nil || first.Status != wire.BotRunRunning {
		t.Fatalf("first = %+v, %v", first, err)
	}
	second, err := f.bots.Run(ctx, wire.BotRunArgs{ID: rec.ID, Text: "slow two"})
	if err != nil || second.Status != wire.BotRunQueued || second.Chat != "" {
		t.Fatalf("second = %+v, %v", second, err)
	}
	third, _ := f.bots.Run(ctx, wire.BotRunArgs{ID: rec.ID, Text: "slow three"})
	if third.Status != wire.BotRunQueued {
		t.Fatalf("third = %+v", third)
	}

	// what waits outlives onid, and still waits behind nothing once it is back
	f.bots.Close()
	f.open()
	f.waitRun(rec.ID, func(r wire.BotRun) bool { return r.ID == first.ID && r.Status == wire.BotRunStopped })
	two := f.waitRun(rec.ID, func(r wire.BotRun) bool { return r.ID == second.ID && r.Status == wire.BotRunRunning })
	f.waitSession(two.Chat)
	if r, _ := f.bots.RunGet(wire.BotRunRef{ID: rec.ID, Run: third.ID}); r.Status != wire.BotRunQueued {
		t.Fatalf("third after a restart = %+v", r)
	}

	// room for two lets the third start beside it
	two2 := 2
	if _, err := f.bots.Update(wire.BotUpdateArgs{ID: rec.ID, Running: &two2}); err != nil {
		t.Fatal(err)
	}
	f.waitRun(rec.ID, func(r wire.BotRun) bool { return r.ID == third.ID && r.Status == wire.BotRunRunning && r.Chat != "" })

	fourth, _ := f.bots.Run(ctx, wire.BotRunArgs{ID: rec.ID, Text: "slow four"})
	if fourth.Status != wire.BotRunQueued {
		t.Fatalf("fourth = %+v", fourth)
	}
	if _, err := f.bots.SetPaused(rec.ID, true); err != nil {
		t.Fatal(err)
	}
	if r, _ := f.bots.RunGet(wire.BotRunRef{ID: rec.ID, Run: fourth.ID}); r.Status != wire.BotRunStopped {
		t.Fatalf("a queued run of a paused bot = %+v", r)
	}
	five := 5
	if _, err := f.bots.Update(wire.BotUpdateArgs{ID: rec.ID, Running: &five}); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("running 5 = %v", err)
	}
}

// The month's spend is told by schedule and by task; the Inbox says once
// when the month crosses the bot's warning level and once when it reaches
// its limit.
func TestSpendAndLimitCards(t *testing.T) {
	f := newFixture(t)
	rec := f.bot("Spender")
	ctx := context.Background()
	d, _ := f.bots.Get(rec.ID)
	if len(d.Steps) != 1 || d.Steps[0].Kind != wire.BotStepFirst {
		t.Fatalf("steps of a new bot = %+v", d.Steps)
	}
	done := func(text string) wire.BotRun {
		t.Helper()
		run, err := f.bots.Run(ctx, wire.BotRunArgs{ID: rec.ID, Text: text})
		if err != nil {
			t.Fatal(err)
		}
		return f.waitRun(rec.ID, func(r wire.BotRun) bool { return r.ID == run.ID && r.Status != wire.BotRunRunning })
	}
	one := done("Say hello.")
	if one.Tokens <= 0 {
		t.Fatalf("a run used no tokens: %+v", one)
	}
	budget := wire.BotBudget{MonthTokens: one.Tokens * 4, WarnPercent: 40}
	if _, err := f.bots.Update(wire.BotUpdateArgs{ID: rec.ID, Budget: &budget}); err != nil {
		t.Fatal(err)
	}
	if len(f.cards(wire.BotCardLimit)) != 0 {
		t.Fatalf("a card under the warning level: %+v", f.cards(wire.BotCardLimit))
	}
	two := done("Say hello again.")
	cards := f.cards(wire.BotCardLimit)
	if len(cards) != 1 || cards[0].Bot != rec.ID {
		t.Fatalf("cards past the warning level = %+v", cards)
	}
	d, _ = f.bots.Get(rec.ID)
	sp := d.Spend
	if sp.Cap != budget.MonthTokens || sp.WarnPercent != 40 || sp.Tokens != one.Tokens+two.Tokens || sp.Month != f.clock.Now().Format("2006-01") {
		t.Fatalf("spend = %+v", sp)
	}
	if len(sp.Schedules) != 1 || sp.Schedules[0].ID != "" || sp.Schedules[0].Runs != 2 || sp.Schedules[0].Tokens != sp.Tokens {
		t.Fatalf("spend by schedule = %+v", sp.Schedules)
	}
	if len(sp.Tasks) != 2 || sp.Tasks[0].Tokens < sp.Tasks[1].Tokens || sp.Tasks[0].Name == "" {
		t.Fatalf("spend by task = %+v", sp.Tasks)
	}
	if !hasStep(d.Steps, wire.BotStepBudget) || hasStep(d.Steps, wire.BotStepFirst) {
		t.Fatalf("steps past the warning level = %+v", d.Steps)
	}

	budget.MonthTokens = sp.Tokens + 1
	if _, err := f.bots.Update(wire.BotUpdateArgs{ID: rec.ID, Budget: &budget}); err != nil {
		t.Fatal(err)
	}
	done("Say hello once more.")
	if cards := f.cards(wire.BotCardLimit); len(cards) != 2 {
		t.Fatalf("cards at the limit = %+v", cards)
	}
	run, _ := f.bots.Run(ctx, wire.BotRunArgs{ID: rec.ID, Text: "Over."})
	if run.Status != wire.BotRunBlocked || len(f.cards(wire.BotCardLimit)) != 2 {
		t.Fatalf("a run over the limit = %+v, cards %d", run, len(f.cards(wire.BotCardLimit)))
	}

	// what else it lacks: a schedule that is off, a missing folder, a pause
	dir := filepath.Join(f.home, "gone")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	folders := []wire.BotFolder{{Path: dir}}
	if _, err := f.bots.Update(wire.BotUpdateArgs{ID: rec.ID, Folders: &folders}); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(dir)
	f.daily(rec.ID, "Look.", func(s *wire.BotSchedule) { s.Enabled = false })
	if _, err := f.bots.SetPaused(rec.ID, true); err != nil {
		t.Fatal(err)
	}
	d, _ = f.bots.Get(rec.ID)
	kinds := []string{}
	for _, s := range d.Steps {
		kinds = append(kinds, s.Kind)
	}
	if len(kinds) != 4 || kinds[0] != wire.BotStepFolder || kinds[1] != wire.BotStepPaused || kinds[2] != wire.BotStepBudget || kinds[3] != wire.BotStepSchedule {
		t.Fatalf("steps = %v", kinds)
	}
}

func hasStep(steps []wire.BotStep, kind string) bool {
	for _, s := range steps {
		if s.Kind == kind {
			return true
		}
	}
	return false
}

// Clearing tasks takes the finished ones and keeps their runs.
func TestClearTasks(t *testing.T) {
	f := newFixture(t)
	rec := f.bot("Tidy")
	ctx := context.Background()
	run, err := f.bots.Run(ctx, wire.BotRunArgs{ID: rec.ID, Text: "Say hello."})
	if err != nil {
		t.Fatal(err)
	}
	f.waitRun(rec.ID, func(r wire.BotRun) bool { return r.ID == run.ID && r.Status != wire.BotRunRunning })
	open, err := f.bots.AddTask(wire.BotTaskAddArgs{ID: rec.ID, Title: "Later"})
	if err != nil {
		t.Fatal(err)
	}
	stopped, _ := f.bots.AddTask(wire.BotTaskAddArgs{ID: rec.ID, Title: "Never mind"})
	st := wire.BotTaskStopped
	if _, err := f.bots.SetTask(wire.BotTaskSetArgs{ID: rec.ID, Task: stopped.ID, Status: &st}, "you"); err != nil {
		t.Fatal(err)
	}
	res, err := f.bots.ClearTasks(rec.ID)
	if err != nil || res.Removed != 2 {
		t.Fatalf("clear = %+v, %v", res, err)
	}
	d, _ := f.bots.Get(rec.ID)
	if len(d.Tasks) != 1 || d.Tasks[0].ID != open.ID {
		t.Fatalf("tasks after a clear = %+v", d.Tasks)
	}
	if r, err := f.bots.RunGet(wire.BotRunRef{ID: rec.ID, Run: run.ID}); err != nil || r.Task != run.Task {
		t.Fatalf("the run after a clear = %+v, %v", r, err)
	}
	if res, _ := f.bots.ClearTasks(rec.ID); res.Removed != 0 {
		t.Fatalf("a second clear = %+v", res)
	}
}

package bot

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"ryoku/oni/wire"
)

// What every bot shares: its defaults, what a new bot takes from it, the
// paths every Shield hides, and the values it refuses.
func TestSettingsDefaultsAndHidden(t *testing.T) {
	f := newFixture(t)
	s := f.bots.Settings()
	if s.Paused || s.MaxRunning != 2 || s.KeepDays != 30 || !s.Wake || s.Defaults.Mode != wire.ChatModeAsk ||
		s.Defaults.Notify != wire.BotNotifyNeeds || s.Defaults.WarnPercent != 80 || s.Defaults.ApprovalHours != 24 {
		t.Fatalf("defaults = %+v", s)
	}
	for _, bad := range []func(*wire.BotSettings){
		func(s *wire.BotSettings) { s.MaxRunning = 0 },
		func(s *wire.BotSettings) { s.MaxRunning = 17 },
		func(s *wire.BotSettings) { s.KeepDays = -1 },
		func(s *wire.BotSettings) { s.Hidden = []string{"/"} },
		func(s *wire.BotSettings) { s.Hidden = []string{"relative"} },
		func(s *wire.BotSettings) { s.Defaults.Mode = "yolo" },
		func(s *wire.BotSettings) { s.Defaults.WarnPercent = 0 },
		func(s *wire.BotSettings) { s.Defaults.ApprovalHours = 200 },
	} {
		c := f.bots.Settings()
		bad(&c)
		if _, err := f.bots.SetSettings(c); wire.CodeOf(err) != wire.CodeInvalid {
			t.Fatalf("settings %+v = %v", c, err)
		}
	}
	s.Hidden = []string{"~/Private"}
	s.Defaults = wire.BotDefaults{Mode: wire.ChatModeAuto, Notify: wire.BotNotifyNone, MonthTokens: 5000, WarnPercent: 60, ApprovalHours: 3}
	got, err := f.bots.SetSettings(s)
	home, _ := os.UserHomeDir()
	private := filepath.Join(home, "Private")
	if err != nil || len(got.Hidden) != 1 || got.Hidden[0] != private {
		t.Fatalf("set = %+v, %v", got, err)
	}
	rec := f.bot("Defaulted")
	if rec.Mode != wire.ChatModeAuto || rec.Notify != wire.BotNotifyNone || rec.Budget.MonthTokens != 5000 ||
		rec.Budget.WarnPercent != 60 || rec.ApprovalHours != 3 {
		t.Fatalf("a new bot = %+v", rec)
	}
	if p := f.bots.Profile(rec); !slices.Contains(p.Hide, private) {
		t.Fatalf("hidden from the bot = %v", p.Hide)
	}

	// a later onid reads them back
	f.bots.Close()
	f.open()
	if again := f.bots.Settings(); again.Defaults.Mode != wire.ChatModeAuto || again.Hidden[0] != private {
		t.Fatalf("after a restart = %+v", again)
	}
}

// MaxRunning holds runs across bots; pausing every bot stops what runs
// and waits, refuses new runs and quiets the timer; resuming arms it
// again.
func TestSettingsRunningAndPause(t *testing.T) {
	f := newFixture(t)
	s := f.bots.Settings()
	s.MaxRunning = 1
	if _, err := f.bots.SetSettings(s); err != nil {
		t.Fatal(err)
	}
	a, b := f.bot("Ann"), f.bot("Ben")
	ctx := context.Background()
	ra, _ := f.bots.Run(ctx, wire.BotRunArgs{ID: a.ID, Text: "slow a"})
	rb, _ := f.bots.Run(ctx, wire.BotRunArgs{ID: b.ID, Text: "slow b"})
	if ra.Status != wire.BotRunRunning || rb.Status != wire.BotRunQueued {
		t.Fatalf("runs = %s, %s", ra.Status, rb.Status)
	}
	s.MaxRunning = 2
	if _, err := f.bots.SetSettings(s); err != nil {
		t.Fatal(err)
	}
	f.waitRun(b.ID, func(r wire.BotRun) bool { return r.ID == rb.ID && r.Status == wire.BotRunRunning && r.Chat != "" })

	rc, _ := f.bots.Run(ctx, wire.BotRunArgs{ID: a.ID, Text: "slow c"})
	if rc.Status != wire.BotRunQueued {
		t.Fatalf("a third run = %+v", rc)
	}
	f.daily(a.ID, "Look.")
	if f.lastWake().IsZero() {
		t.Fatal("no wake for a daily schedule")
	}
	s.Paused = true
	if _, err := f.bots.SetSettings(s); err != nil {
		t.Fatal(err)
	}
	for _, r := range []wire.BotRunRef{{ID: a.ID, Run: ra.ID}, {ID: b.ID, Run: rb.ID}, {ID: a.ID, Run: rc.ID}} {
		if got, _ := f.bots.RunGet(r); got.Status != wire.BotRunStopped {
			t.Fatalf("run %s after pausing every bot = %+v", r.Run, got)
		}
	}
	if _, err := f.bots.Run(ctx, wire.BotRunArgs{ID: a.ID, Text: "x"}); wire.CodeOf(err) != wire.CodeBusy {
		t.Fatalf("a run while every bot is paused = %v", err)
	}
	if !f.lastWake().IsZero() {
		t.Fatalf("wake while every bot is paused = %v", f.lastWake())
	}
	if l := f.bots.List(); l.Bots[0].State != wire.BotStatePaused {
		t.Fatalf("state while every bot is paused = %+v", l.Bots[0])
	}
	s.Paused = false
	if _, err := f.bots.SetSettings(s); err != nil {
		t.Fatal(err)
	}
	if f.lastWake().IsZero() {
		t.Fatal("no wake after resuming")
	}
}

// With wake off the shell holds no timer and watches nothing; on, both
// come back.
func TestSettingsWakeOff(t *testing.T) {
	f := newFixture(t)
	rec := f.bot("Watcher")
	f.daily(rec.ID, "Look.")
	ev := wire.BotSchedule{Title: "Plugged", Brief: "x", Enabled: true,
		When: wire.BotWhen{Kind: wire.BotWhenEvent, Event: &wire.BotEvent{Source: wire.BotEventBattery, On: wire.BotOnPlugged}}}
	if _, err := f.bots.PutSchedule(rec.ID, ev, true); err != nil {
		t.Fatal(err)
	}
	if f.lastWake().IsZero() || len(f.lastTriggers().Events) != 1 {
		t.Fatalf("armed = %v, %+v", f.lastWake(), f.lastTriggers())
	}
	s := f.bots.Settings()
	s.Wake = false
	if _, err := f.bots.SetSettings(s); err != nil {
		t.Fatal(err)
	}
	if !f.lastWake().IsZero() || len(f.lastTriggers().Events) != 0 {
		t.Fatalf("with wake off = %v, %+v", f.lastWake(), f.lastTriggers())
	}
	s.Wake = true
	if _, err := f.bots.SetSettings(s); err != nil {
		t.Fatal(err)
	}
	if f.lastWake().IsZero() || len(f.lastTriggers().Events) != 1 {
		t.Fatalf("with wake back on = %v, %+v", f.lastWake(), f.lastTriggers())
	}
}

// Runs older than the keep time go, except those of this month, whose
// tokens count against its limit.
func TestSettingsKeepDays(t *testing.T) {
	f := newFixture(t)
	rec := f.bot("Keeper")
	ended := func(when time.Time) wire.BotRun {
		t.Helper()
		f.clock.set(when)
		run, err := f.bots.Run(context.Background(), wire.BotRunArgs{ID: rec.ID, Text: "Say hello."})
		if err != nil {
			t.Fatal(err)
		}
		return f.waitRun(rec.ID, func(r wire.BotRun) bool { return r.ID == run.ID && r.Status != wire.BotRunRunning })
	}
	old := ended(time.Date(2026, 10, 20, 9, 0, 0, 0, time.Local))
	early := ended(time.Date(2026, 12, 1, 9, 0, 0, 0, time.Local))
	f.clock.set(time.Date(2026, 12, 7, 9, 0, 0, 0, time.Local))
	s := f.bots.Settings()
	s.KeepDays = 1
	if _, err := f.bots.SetSettings(s); err != nil {
		t.Fatal(err)
	}
	if _, err := f.bots.RunGet(wire.BotRunRef{ID: rec.ID, Run: old.ID}); wire.CodeOf(err) != wire.CodeNotFound {
		t.Fatalf("a run past the keep time = %v", err)
	}
	if _, err := f.bots.RunGet(wire.BotRunRef{ID: rec.ID, Run: early.ID}); err != nil {
		t.Fatalf("a run of this month went: %v", err)
	}
}

package bot

import (
	"cmp"
	"fmt"
	"os"
	"slices"
	"time"

	"ryoku/oni/internal/settings"
	"ryoku/oni/wire"
)

// fileSettings holds what every bot shares, under the bots folder.
const fileSettings = "settings.json"

func defaultSettings() wire.BotSettings {
	return wire.BotSettings{
		MaxRunning: wire.BotMaxRunningDefault, KeepDays: wire.BotKeepDaysDefault, Wake: true, Hidden: []string{},
		Defaults: wire.BotDefaults{
			Mode: wire.ChatModeAsk, Notify: wire.BotNotifyNeeds,
			WarnPercent: wire.BotWarnPercent, ApprovalHours: wire.BotApprovalHours,
		},
	}
}

// loadSettings reads the settings file, or the defaults where it is
// missing; a field it lacks keeps its default.
func (b *Bots) loadSettings() wire.BotSettings {
	s := defaultSettings()
	if err := settings.ReadFile(b.file("", fileSettings), &s); err != nil && !os.IsNotExist(err) {
		b.logf("could not read the bot settings, so the defaults hold: %v", err)
		return defaultSettings()
	}
	if s.Hidden == nil {
		s.Hidden = []string{}
	}
	if err := checkSettings(&s); err != nil {
		b.logf("the bot settings are not valid, so the defaults hold: %v", err)
		return defaultSettings()
	}
	return s
}

// settings is what every bot shares now.
func (b *Bots) settings() wire.BotSettings {
	b.setMu.Lock()
	defer b.setMu.Unlock()
	return b.set
}

// Settings is what every bot shares, for the person.
func (b *Bots) Settings() wire.BotSettings {
	s := b.settings()
	s.Hidden = slices.Clone(s.Hidden)
	return s
}

// stilled reports that rec may not run now: it, or every bot, is paused.
func (b *Bots) stilled(rec wire.Bot) bool {
	return rec.Paused || b.settings().Paused
}

func checkSettings(s *wire.BotSettings) error {
	if s.MaxRunning < 1 || s.MaxRunning > wire.BotMaxRunningMax {
		return invalid(fmt.Sprintf("Bots run 1 to %d at once.", wire.BotMaxRunningMax))
	}
	if s.KeepDays < 0 || s.KeepDays > wire.BotKeepDaysMax {
		return invalid(fmt.Sprintf("Runs are kept 1 to %d days, or 0 for the newest 500 of each bot.", wire.BotKeepDaysMax))
	}
	if len(s.Hidden) > wire.BotHiddenMax {
		return invalid("Bots hide at most 64 paths.")
	}
	home, _ := os.UserHomeDir()
	for i, h := range s.Hidden {
		p, err := absolute(h, home)
		if err != nil {
			return err
		}
		if p == "/" {
			return invalid("Bots cannot hide the whole disk.")
		}
		s.Hidden[i] = p
	}
	d := s.Defaults
	switch d.Mode {
	case wire.ChatModeReadOnly, wire.ChatModeAsk, wire.ChatModeAuto:
	default:
		return invalid("A new bot starts read-only, ask or auto.")
	}
	switch d.Notify {
	case wire.BotNotifyAll, wire.BotNotifyNeeds, wire.BotNotifyNone:
	default:
		return invalid("A new bot notifies all, needs or none.")
	}
	if d.MonthTokens < 0 {
		return invalid("A new bot's month of tokens is 0, for no limit, or more.")
	}
	if d.WarnPercent < 1 || d.WarnPercent > 100 {
		return invalid("A new bot is told of its spend at 1 to 100 percent of its month.")
	}
	if d.ApprovalHours < 1 || d.ApprovalHours > 24*7 {
		return invalid("A new bot's questions wait between one hour and a week.")
	}
	return nil
}

// SetSettings replaces what every bot shares. Pausing every bot stops the
// runs going and queued; more room or a resume starts what waits; a new
// keep time prunes the runs past it.
func (b *Bots) SetSettings(s wire.BotSettings) (wire.BotSettings, error) {
	s.Hidden = slices.Clone(s.Hidden)
	if s.Hidden == nil {
		s.Hidden = []string{}
	}
	if err := checkSettings(&s); err != nil {
		return wire.BotSettings{}, err
	}
	b.mu.Lock()
	if err := settings.WriteFile(b.file("", fileSettings), s); err != nil {
		b.mu.Unlock()
		return wire.BotSettings{}, wire.NewError(wire.CodeUnavailable, "Oni could not save the bot settings.")
	}
	b.setMu.Lock()
	was := b.set
	b.set = s
	b.setMu.Unlock()
	var stop []string
	var after []func()
	if s.Paused {
		for id, l := range b.live {
			if l.file.Status == wire.BotRunRunning || l.file.Status == wire.BotRunQueued {
				stop = append(stop, id)
			}
		}
	} else {
		after = b.drainLocked()
	}
	if s.KeepDays != was.KeepDays {
		for _, id := range b.ids() {
			b.pruneRuns(id)
		}
	}
	b.mu.Unlock()
	for _, id := range stop {
		b.stopRun(id, wire.BotRunStopped, "Every bot was paused.")
	}
	for _, fn := range after {
		fn()
	}
	b.changed("")
	return b.Settings(), nil
}

// withDefaults gives a new bot what the settings say where it says
// nothing.
func (b *Bots) withDefaults(rec *wire.Bot) {
	d := b.settings().Defaults
	rec.Mode = cmp.Or(rec.Mode, d.Mode)
	rec.Notify = cmp.Or(rec.Notify, d.Notify)
	if rec.Budget.MonthTokens == 0 {
		rec.Budget.MonthTokens = d.MonthTokens
	}
	rec.Budget.WarnPercent = cmp.Or(rec.Budget.WarnPercent, d.WarnPercent)
	rec.ApprovalHours = cmp.Or(rec.ApprovalHours, d.ApprovalHours)
}

// keepCutoff is when an ended run became old enough to go: KeepDays ago,
// never within this calendar month, or zero when the days keep nothing
// out.
func (b *Bots) keepCutoff() time.Time {
	days := b.settings().KeepDays
	if days == 0 {
		return time.Time{}
	}
	now := b.now()
	cut := now.AddDate(0, 0, -days)
	month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	if cut.After(month) {
		cut = month
	}
	return cut
}

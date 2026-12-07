package bot

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"ryoku/oni/internal/settings"
	"ryoku/oni/wire"
)

// Quiet hours hold a bot's desktop notifications, never its runs: a run
// goes on and its Inbox card appears as always, and what the desktop would
// have shown waits in held.json until the hours end. onid asks the shell
// to wake it then, so the held notices come out on time without anything
// polling.

const fileHeld = "held.json"

// heldNotice is one notice quiet hours held.
type heldNotice struct {
	Bot   string    `json:"bot"`
	Level string    `json:"level"`
	Title string    `json:"title"`
	Body  string    `json:"body"`
	Time  time.Time `json:"time"`
}

// heldKeep bounds the held notices; the Inbox keeps everything anyway.
const heldKeep = 100

// clockMinutes reads HH:MM as minutes after midnight.
func clockMinutes(s string) (int, bool) {
	t, err := time.Parse("15:04", strings.TrimSpace(s))
	if err != nil {
		return 0, false
	}
	return t.Hour()*60 + t.Minute(), true
}

// checkQuiet refuses quiet hours Oni cannot read; empty ones clear them.
func checkQuiet(q *wire.BotQuiet) (*wire.BotQuiet, error) {
	if q == nil || (strings.TrimSpace(q.From) == "" && strings.TrimSpace(q.To) == "") {
		return nil, nil
	}
	from, ok1 := clockMinutes(q.From)
	to, ok2 := clockMinutes(q.To)
	if !ok1 || !ok2 {
		return nil, invalid("Quiet hours run from one time to another, as HH:MM.")
	}
	if from == to {
		return nil, invalid("Quiet hours start and end at different times.")
	}
	return &wire.BotQuiet{From: fmt.Sprintf("%02d:%02d", from/60, from%60), To: fmt.Sprintf("%02d:%02d", to/60, to%60)}, nil
}

// inQuiet reports whether t falls in quiet hours q.
func inQuiet(q *wire.BotQuiet, t time.Time) bool {
	if q == nil {
		return false
	}
	from, ok1 := clockMinutes(q.From)
	to, ok2 := clockMinutes(q.To)
	if !ok1 || !ok2 || from == to {
		return false
	}
	t = t.In(time.Local)
	m := t.Hour()*60 + t.Minute()
	if from < to {
		return m >= from && m < to
	}
	return m >= from || m < to
}

// quietEnd is the first moment after t that quiet hours q end.
func quietEnd(q *wire.BotQuiet, t time.Time) time.Time {
	to, ok := clockMinutes(q.To)
	if !ok {
		return time.Time{}
	}
	t = t.In(time.Local)
	end := time.Date(t.Year(), t.Month(), t.Day(), to/60, to%60, 0, 0, time.Local)
	if !end.After(t) {
		end = time.Date(t.Year(), t.Month(), t.Day()+1, to/60, to%60, 0, 0, time.Local)
	}
	return end
}

// notify shows a notice of bot rec on the desktop, or holds it while the
// bot's quiet hours last. The caller does not hold b.mu.
func (b *Bots) notify(rec wire.Bot, level, title, body string) {
	if !inQuiet(rec.Quiet, b.now()) {
		b.o.Notice(level, title, body)
		return
	}
	b.heldMu.Lock()
	list := b.held()
	list = append(list, heldNotice{Bot: rec.ID, Level: level, Title: title, Body: body, Time: b.now().UTC()})
	if len(list) > heldKeep {
		list = list[len(list)-heldKeep:]
	}
	b.saveHeld(list)
	b.heldMu.Unlock()
	b.rewake()
}

func (b *Bots) held() []heldNotice {
	var list []heldNotice
	if err := settings.ReadFile(b.file("", fileHeld), &list); err != nil {
		return nil
	}
	return list
}

func (b *Bots) saveHeld(list []heldNotice) {
	if list == nil {
		list = []heldNotice{}
	}
	if err := settings.WriteFile(b.file("", fileHeld), list); err != nil {
		b.logf("could not save the held notices: %v", err)
	}
}

// heldWake is the earliest end of quiet hours a held notice waits for.
func (b *Bots) heldWake() time.Time {
	b.heldMu.Lock()
	list := b.held()
	b.heldMu.Unlock()
	var at time.Time
	seen := map[string]bool{}
	now := b.now()
	for _, n := range list {
		if seen[n.Bot] {
			continue
		}
		seen[n.Bot] = true
		end := now
		if rec, err := b.load(n.Bot); err == nil && inQuiet(rec.Quiet, now) {
			end = quietEnd(rec.Quiet, now)
		}
		if at.IsZero() || end.Before(at) {
			at = end
		}
	}
	return at
}

// releaseHeld shows what quiet hours held for every bot whose hours have
// ended: one notice as it was, several as one notice that counts them.
// A bot deleted meanwhile drops its held notices.
func (b *Bots) releaseHeld() {
	b.heldMu.Lock()
	list := b.held()
	if len(list) == 0 {
		b.heldMu.Unlock()
		return
	}
	now := b.now()
	out := map[string][]heldNotice{}
	var order []string
	var keep []heldNotice
	for _, n := range list {
		rec, err := b.load(n.Bot)
		if err != nil {
			continue
		}
		if inQuiet(rec.Quiet, now) {
			keep = append(keep, n)
			continue
		}
		if _, ok := out[n.Bot]; !ok {
			order = append(order, n.Bot)
		}
		out[n.Bot] = append(out[n.Bot], n)
	}
	b.saveHeld(keep)
	b.heldMu.Unlock()
	for _, id := range order {
		ns := out[id]
		if len(ns) == 1 {
			b.o.Notice(ns[0].Level, ns[0].Title, ns[0].Body)
			continue
		}
		level := "info"
		if slices.ContainsFunc(ns, func(n heldNotice) bool { return n.Level == "warn" }) {
			level = "warn"
		}
		name := id
		if rec, err := b.load(id); err == nil {
			name = rec.Name
		}
		var titles []string
		for _, n := range ns[:min(len(ns), 3)] {
			titles = append(titles, n.Title)
		}
		body := strings.Join(titles, "\n")
		if len(ns) > 3 {
			body += fmt.Sprintf("\nand %d more in the Inbox", len(ns)-3)
		}
		b.o.Notice(level, fmt.Sprintf("%s: %d notices during quiet hours", name, len(ns)), body)
	}
}

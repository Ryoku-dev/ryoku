package bot

import (
	"errors"
	"os"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"ryoku/oni/internal/settings"
	"ryoku/oni/wire"
)

// Timing of fires. A fire up to onTime late runs as on time: the shell's
// timer, a start of onid and a wall-clock step take that long at most. A
// missed fire with policy once still runs up to its grace, by default half
// its period clamped to two minutes and two hours.
const (
	onTime       = 2 * time.Minute
	graceMin     = 2 * time.Minute
	graceMax     = 2 * time.Hour
	dueScanLimit = 2000
	briefBytes   = 16 << 10
	ledgerKeep   = 500
)

// schedules reads bot id's schedules.
func (b *Bots) schedules(id string) []wire.BotSchedule {
	var list []wire.BotSchedule
	if err := settings.ReadFile(b.file(id, fileSchedules), &list); err != nil {
		return []wire.BotSchedule{}
	}
	return list
}

func (b *Bots) saveSchedules(id string, list []wire.BotSchedule) error {
	if list == nil {
		list = []wire.BotSchedule{}
	}
	if err := settings.WriteFile(b.file(id, fileSchedules), list); err != nil {
		return wire.NewError(wire.CodeUnavailable, "Oni could not save the bot's schedules.")
	}
	return nil
}

// sentenceOf says when a schedule fires.
func sentenceOf(w wire.BotWhen) string {
	switch w.Kind {
	case wire.BotWhenCron:
		if c, err := parseCron(w.Cron); err == nil {
			return c.Sentence()
		}
	case wire.BotWhenOnce:
		return "Once at " + w.At.In(time.Local).Format("Mon 2 Jan 2006 15:04")
	case wire.BotWhenManual:
		return "Only when you run it"
	}
	return ""
}

// checkSchedule fills a schedule's defaults and refuses what a schedule
// cannot do: a cron that fires more often than every 15 minutes, a time in
// the past, an unknown policy. It never moves a time to the nearest one
// allowed.
func checkSchedule(s *wire.BotSchedule) error {
	s.Title = strings.Join(strings.Fields(s.Title), " ")
	if s.Title == "" || utf8.RuneCountInString(s.Title) > 120 {
		return invalid("A schedule's title is one line of at most 120 characters.")
	}
	if strings.TrimSpace(s.Brief) == "" {
		return invalid("Say what the bot should do on this schedule.")
	}
	if len(s.Brief) > briefBytes {
		return invalid("A schedule's brief is longer than 16 KiB.")
	}
	switch s.When.Kind {
	case wire.BotWhenCron:
		c, err := parseCron(s.When.Cron)
		if err != nil {
			return invalid(err.Error())
		}
		if c.MinInterval() < wire.BotScheduleMin {
			return invalid("A schedule fires at most every 15 minutes.")
		}
		s.When.At = time.Time{}
	case wire.BotWhenOnce:
		if s.When.At.IsZero() {
			return invalid("Say when the schedule runs.")
		}
		s.When.Cron = ""
	case wire.BotWhenManual:
		s.When.Cron, s.When.At = "", time.Time{}
	default:
		return invalid("A schedule repeats (cron), runs once, or runs only when you start it.")
	}
	def := func(v *string, d string, ok ...string) error {
		if *v == "" {
			*v = d
		}
		if !slices.Contains(ok, *v) {
			return invalid("A schedule's " + strings.Join(ok, ", ") + " setting has an unknown value.")
		}
		return nil
	}
	if err := def(&s.Missed, wire.BotMissedSkip, wire.BotMissedSkip, wire.BotMissedOnce); err != nil {
		return err
	}
	if err := def(&s.Overlap, wire.BotOverlapSkip, wire.BotOverlapSkip, wire.BotOverlapQueue); err != nil {
		return err
	}
	if err := def(&s.RunsIn, wire.BotRunsInNew, wire.BotRunsInNew, wire.BotRunsInChat); err != nil {
		return err
	}
	if err := def(&s.Report, wire.BotReportInbox, wire.BotReportInbox, wire.BotReportChanged, wire.BotReportFiles); err != nil {
		return err
	}
	if s.GraceMinutes < 0 || s.GraceMinutes > 24*60 {
		return invalid("A schedule's grace is at most a day.")
	}
	if p := s.Precheck; p != nil {
		if strings.TrimSpace(p.Command) == "" {
			s.Precheck = nil
		} else if p.TimeoutS < 0 || p.TimeoutS > 600 || len(p.Command) > 4096 {
			return invalid("A precheck is a command of at most 4 KiB that takes at most ten minutes.")
		}
	}
	s.Sentence = sentenceOf(s.When)
	return nil
}

// enabledCount counts the switched-on schedules of every bot but skip's
// schedule.
func (b *Bots) enabledCount(skipBot, skipID string) int {
	n := 0
	for _, id := range b.ids() {
		for _, s := range b.schedules(id) {
			if s.Enabled && !(id == skipBot && s.ID == skipID) {
				n++
			}
		}
	}
	return n
}

// PutSchedule creates or replaces one of bot id's schedules. The person's
// change starts the schedule's clock afresh: fires before now are not
// missed ones.
func (b *Bots) PutSchedule(id string, s wire.BotSchedule, create bool) (wire.BotSchedule, error) {
	if err := checkSchedule(&s); err != nil {
		return wire.BotSchedule{}, err
	}
	b.mu.Lock()
	if _, err := b.load(id); err != nil {
		b.mu.Unlock()
		return wire.BotSchedule{}, err
	}
	list := b.schedules(id)
	now := b.now().UTC()
	i := slices.IndexFunc(list, func(x wire.BotSchedule) bool { return x.ID == s.ID })
	if create {
		s.ID, s.Created = "s-"+randomHex(4), now
		s.Failures, s.QuietStreak, s.LastRun, s.LastStatus, s.Queued, s.ReportHash = 0, 0, "", "", nil, ""
		i = -1
	} else if i < 0 {
		b.mu.Unlock()
		return wire.BotSchedule{}, wire.NewError(wire.CodeNotFound, "That bot has no such schedule.")
	} else {
		old := list[i]
		s.Created, s.Failures, s.QuietStreak, s.LastRun, s.LastStatus, s.Queued, s.ReportHash = old.Created, old.Failures, old.QuietStreak, old.LastRun, old.LastStatus, old.Queued, old.ReportHash
		if s.Enabled && !old.Enabled {
			s.Failures = 0
		}
	}
	if s.When.Kind == wire.BotWhenOnce && s.Enabled && !s.When.At.After(now) {
		b.mu.Unlock()
		return wire.BotSchedule{}, invalid("That time has passed; choose a time to come.")
	}
	if s.Enabled && b.enabledCount(id, s.ID) >= wire.BotSchedulesOnMax {
		b.mu.Unlock()
		return wire.BotSchedule{}, invalid("At most 20 schedules can be on at once; switch another off first.")
	}
	s.Checked = now
	s.NextRun = nil
	if i < 0 {
		list = append(list, s)
	} else {
		list[i] = s
	}
	err := b.saveSchedules(id, list)
	b.mu.Unlock()
	if err != nil {
		return wire.BotSchedule{}, err
	}
	b.changed(id)
	if t := nextFire(s, b.now()); !t.IsZero() {
		s.NextRun = &t
	}
	return s, nil
}

// DeleteSchedule removes one of bot id's schedules.
func (b *Bots) DeleteSchedule(id, sid string) error {
	b.mu.Lock()
	list := b.schedules(id)
	i := slices.IndexFunc(list, func(x wire.BotSchedule) bool { return x.ID == sid })
	if i < 0 {
		b.mu.Unlock()
		return wire.NewError(wire.CodeNotFound, "That bot has no such schedule.")
	}
	err := b.saveSchedules(id, slices.Delete(list, i, i+1))
	b.mu.Unlock()
	if err == nil {
		b.changed(id)
	}
	return err
}

// ListSchedules lists one bot's schedules, or every bot's.
func (b *Bots) ListSchedules(id string) (wire.BotScheduleListResult, error) {
	ids := b.ids()
	if id != "" {
		if _, err := b.load(id); err != nil {
			return wire.BotScheduleListResult{}, err
		}
		ids = []string{id}
	}
	out := wire.BotScheduleListResult{Schedules: []wire.BotScheduleOf{}}
	now := b.now()
	for _, bid := range ids {
		for _, s := range b.schedules(bid) {
			s.Sentence = sentenceOf(s.When)
			if t := nextFire(s, now); !t.IsZero() {
				s.NextRun = &t
			}
			out.Schedules = append(out.Schedules, wire.BotScheduleOf{Bot: bid, BotSchedule: s})
		}
	}
	return out, nil
}

// Preview says when w fires, with its next five fires.
func Preview(w wire.BotWhen, from time.Time) wire.BotPreview {
	s := wire.BotSchedule{Title: "preview", Brief: "preview", When: w}
	if err := checkSchedule(&s); err != nil {
		var we *wire.Error
		msg := err.Error()
		if errors.As(err, &we) {
			msg = we.Message
		}
		return wire.BotPreview{Error: msg, Next: []time.Time{}}
	}
	p := wire.BotPreview{Sentence: s.Sentence, Next: []time.Time{}}
	switch w.Kind {
	case wire.BotWhenCron:
		c, _ := parseCron(w.Cron)
		at := from
		for range previewCount {
			if at = c.Next(at); at.IsZero() {
				break
			}
			p.Next = append(p.Next, at)
		}
	case wire.BotWhenOnce:
		if w.At.After(from) {
			p.Next = append(p.Next, w.At)
		}
	}
	return p
}

// nextFire is when a switched-on schedule next fires, zero for none; a
// fire not yet handled is in the past.
func nextFire(s wire.BotSchedule, now time.Time) time.Time {
	if !s.Enabled {
		return time.Time{}
	}
	from := s.Checked
	if from.IsZero() {
		from = s.Created
	}
	switch s.When.Kind {
	case wire.BotWhenCron:
		c, err := parseCron(s.When.Cron)
		if err != nil {
			return time.Time{}
		}
		// a fire not yet handled is due now, however long ago it was
		return c.Next(from)
	case wire.BotWhenOnce:
		if s.When.At.After(from) {
			return s.When.At
		}
	}
	return time.Time{}
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// grace is how late a missed fire may still run once.
func grace(s wire.BotSchedule) time.Duration {
	if s.GraceMinutes > 0 {
		return time.Duration(s.GraceMinutes) * time.Minute
	}
	g := graceMax
	if s.When.Kind == wire.BotWhenCron {
		if c, err := parseCron(s.When.Cron); err == nil {
			g = c.MinInterval() / 2
		}
	}
	return min(max(g, graceMin), graceMax)
}

// due is what a fire at now does for a schedule last checked at its
// Checked: the occurrence to run (zero for none) and the occurrences it
// skips. The latest due occurrence runs when it is on time; a late one
// runs only under missed once and inside the grace; every earlier one is
// skipped, never replayed.
func due(s wire.BotSchedule, now time.Time) (run time.Time, skipped []time.Time) {
	if !s.Enabled {
		return time.Time{}, nil
	}
	from := s.Checked
	if from.IsZero() {
		from = s.Created
	}
	var list []time.Time
	switch s.When.Kind {
	case wire.BotWhenCron:
		c, err := parseCron(s.When.Cron)
		if err != nil {
			return time.Time{}, nil
		}
		for at := c.Next(from); !at.IsZero() && !at.After(now) && len(list) < dueScanLimit; at = c.Next(at) {
			list = append(list, at)
		}
	case wire.BotWhenOnce:
		if s.When.At.After(from) && !s.When.At.After(now) {
			list = append(list, s.When.At)
		}
	}
	if len(list) == 0 {
		return time.Time{}, nil
	}
	latest := list[len(list)-1]
	skipped = list[:len(list)-1]
	late := now.Sub(latest)
	if late <= onTime || (s.Missed == wire.BotMissedOnce && late <= grace(s)) {
		return latest, skipped
	}
	return time.Time{}, list
}

// ledger is the occurrences a bot's schedules already used, fired or
// skipped, so none runs twice.
type ledgerEntry struct {
	Schedule string    `json:"schedule"`
	Instant  time.Time `json:"instant"`
	Run      string    `json:"run,omitempty"`
}

func (b *Bots) ledger(id string) []ledgerEntry {
	var list []ledgerEntry
	_ = settings.ReadFile(b.file(id, dirRuns+"/"+fileLedger), &list)
	return list
}

// claim records an occurrence and reports false when it was already used.
func (b *Bots) claim(id, sid string, at time.Time, run string) bool {
	list := b.ledger(id)
	for _, e := range list {
		if e.Schedule == sid && e.Instant.Equal(at) {
			return false
		}
	}
	list = append(list, ledgerEntry{Schedule: sid, Instant: at.UTC(), Run: run})
	if len(list) > ledgerKeep {
		list = list[len(list)-ledgerKeep:]
	}
	if err := os.MkdirAll(b.file(id, dirRuns), 0o700); err == nil {
		_ = settings.WriteFile(b.file(id, dirRuns+"/"+fileLedger), list)
	}
	return true
}

// nextFires are bot id's next n fires across its schedules.
func (b *Bots) nextFires(id string, n int) []time.Time {
	var all []time.Time
	now := b.now()
	for _, s := range b.schedules(id) {
		if !s.Enabled {
			continue
		}
		at := later(now, s.Checked)
		switch s.When.Kind {
		case wire.BotWhenCron:
			c, err := parseCron(s.When.Cron)
			if err != nil {
				continue
			}
			for range n {
				if at = c.Next(at); at.IsZero() {
					break
				}
				all = append(all, at)
			}
		case wire.BotWhenOnce:
			if t := nextFire(s, now); !t.IsZero() {
				all = append(all, t)
			}
		}
	}
	slices.SortFunc(all, func(x, y time.Time) int { return x.Compare(y) })
	if len(all) > n {
		all = all[:n]
	}
	if all == nil {
		all = []time.Time{}
	}
	return all
}

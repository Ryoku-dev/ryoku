// Package bot keeps Oni's bots: persistent, named agents, each a folder of
// its own with a harness, a personality and memory in plain Markdown, a
// Shield profile, tasks, schedules and the Kura items it may use. A run is
// one of the chat host's chats; nothing of a bot runs while it is idle. The
// shell holds the only clock: onid tells it the earliest next fire and the
// shell starts onid and sends the fire when it comes.
package bot

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"ryoku/oni/internal/approve"
	"ryoku/oni/internal/chat"
	"ryoku/oni/internal/harness"
	"ryoku/oni/internal/redact"
	"ryoku/oni/internal/settings"
	"ryoku/oni/internal/system/assist"
	"ryoku/oni/wire"
)

// Chats is what bots need of the chat host.
type Chats interface {
	NewBot(chat.BotChat) (wire.ChatInfo, error)
	Prompt(wire.ChatPromptArgs) (wire.ChatPromptResult, error)
	Cancel(id string) (wire.ChatInfo, error)
	Stop(id string) (wire.ChatInfo, error)
	Info(id string) (wire.ChatInfo, error)
	ChatOfSession(session string) (chat, bot string)
}

// Precheck runs a schedule's command inside the bot's Shield and returns
// nil when it exits 0.
type Precheck func(ctx context.Context, rec wire.Bot, profile chat.BotProfile, command string) error

// Options build Bots. Chats and Broker are required.
type Options struct {
	// Dir is the bots folder; empty means DefaultDir().
	Dir    string
	Chats  Chats
	Broker *approve.Broker
	// Sessions run prechecks inside the bot's Shield when Precheck is nil.
	Sessions *assist.Sessions
	Precheck Precheck
	Now      func() time.Time
	// Changed is told what changed, for subscribers.
	Changed func(wire.BotsEvent)
	// Wake is told the earliest moment a bot needs onid again, zero for
	// none, whenever it changes.
	Wake func(at time.Time)
	// Notice shows the person something on the desktop.
	Notice func(level, title, body string)
	// DreamsHome is where a new dream's folder goes unless the person
	// names one; empty is ~/Dreams.
	DreamsHome string
	// Forgotten is told a bot's id once the bot is gone for good, its
	// undo window passed, so what is kept for it elsewhere (its browser
	// profile) goes too.
	Forgotten func(id string)
	// Grants reads and takes back the Kura grants that name a bot as
	// their requester; nil leaves bot.grants unavailable.
	Grants Grants
	// Triggers is told what the shell watches for the bots' event
	// schedules, whenever it changes.
	Triggers func(Triggers)
	// KuraLocked reports whether Kura is locked, so a run that needs it
	// is blocked before its harness starts.
	KuraLocked func() bool
	Log        io.Writer
}

// Bots is every bot and every live run.
type Bots struct {
	o    Options
	root string

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	mu sync.Mutex
	// live are the runs running or parked, by run id.
	live map[string]*live
	// starting counts runs being validated or prechecked.
	starting int
	// reserved counts, by bot, the runs past its Running check that are
	// not in live yet.
	reserved map[string]int
	closed   bool

	// wakeMu orders working out the next wake with telling it, so the
	// shell never hears an older moment after a newer one.
	wakeMu sync.Mutex
	wake   time.Time
	woke   bool

	// setMu guards set, what every bot shares.
	setMu sync.Mutex
	set   wire.BotSettings
	// heldMu guards held.json, the notices quiet hours hold.
	heldMu sync.Mutex

	// trigMu orders working out what the shell watches with telling it.
	trigMu   sync.Mutex
	trig     Triggers
	trigSent bool
}

// Open reads the bots in o.Dir. Parked runs are parked again under new
// approvals; a run that was running when onid last ended is stopped.
func Open(o Options) *Bots {
	if o.Dir == "" {
		o.Dir = DefaultDir()
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Changed == nil {
		o.Changed = func(wire.BotsEvent) {}
	}
	if o.Wake == nil {
		o.Wake = func(time.Time) {}
	}
	if o.Forgotten == nil {
		o.Forgotten = func(string) {}
	}
	if o.Triggers == nil {
		o.Triggers = func(Triggers) {}
	}
	if o.Notice == nil {
		o.Notice = func(string, string, string) {}
	}
	if o.KuraLocked == nil {
		o.KuraLocked = func() bool { return false }
	}
	if o.Log == nil {
		o.Log = os.Stderr
	}
	b := &Bots{o: o, root: o.Dir, live: map[string]*live{}, reserved: map[string]int{}}
	b.ctx, b.cancel = context.WithCancel(context.Background())
	if o.Precheck == nil {
		b.o.Precheck = b.shieldedPrecheck
	}
	_ = os.MkdirAll(b.root, 0o700)
	b.set = b.loadSettings()
	b.purge(b.now())
	b.restore()
	b.mu.Lock()
	for _, id := range b.ids() {
		b.pruneRuns(id)
	}
	b.mu.Unlock()
	b.rewake()
	b.retrigger()
	return b
}

// Close stops waiting on prechecks and tells the shell the next wake one
// last time.
func (b *Bots) Close() {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return
	}
	b.closed = true
	b.mu.Unlock()
	b.cancel()
	b.wg.Wait()
	b.wakeMu.Lock()
	b.woke = false
	b.wakeMu.Unlock()
	b.rewake()
}

func (b *Bots) now() time.Time { return b.o.Now() }

func (b *Bots) logf(format string, args ...any) {
	fmt.Fprintf(b.o.Log, "onid: bots: "+format+"\n", args...)
}

// Busy reports a run being validated or prechecked, which ending onid
// would lose; a run's harness keeps onid busy through its session.
func (b *Bots) Busy() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.starting > 0
}

// spawn runs fn unless Bots is closing.
func (b *Bots) spawn(fn func(ctx context.Context)) bool {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return false
	}
	b.wg.Add(1)
	b.mu.Unlock()
	go func() {
		defer b.wg.Done()
		fn(b.ctx)
	}()
	return true
}

// changed tells subscribers and the shell's clock.
func (b *Bots) changed(id string) {
	b.o.Changed(wire.BotsEvent{Bot: id, Unread: b.unread()})
	b.rewake()
	b.retrigger()
}

// NextWake is the earliest moment a bot needs onid: a schedule's next
// fire or a parked question's expiry.
func (b *Bots) NextWake() time.Time {
	var at time.Time
	if !b.settings().Wake {
		return at
	}
	earlier := func(t time.Time) {
		if !t.IsZero() && (at.IsZero() || t.Before(at)) {
			at = t
		}
	}
	now := b.now()
	for _, id := range b.ids() {
		rec, err := b.load(id)
		if err != nil {
			continue
		}
		if !b.stilled(rec) {
			for _, s := range b.schedules(id) {
				earlier(nextFire(s, now))
			}
		}
	}
	b.mu.Lock()
	for _, l := range b.live {
		if l.file.Expires != nil {
			earlier(*l.file.Expires)
		}
	}
	b.mu.Unlock()
	earlier(b.heldWake())
	return at
}

// rewake tells Wake the next wake when it changed.
func (b *Bots) rewake() {
	b.wakeMu.Lock()
	defer b.wakeMu.Unlock()
	at := b.NextWake()
	if b.woke && at.Equal(b.wake) {
		return
	}
	b.wake, b.woke = at, true
	b.o.Wake(at)
}

// Record is bot id's record.
func (b *Bots) Record(id string) (wire.Bot, error) { return b.load(id) }

// List returns every bot, then the deleted ones still restorable.
func (b *Bots) List() wire.BotListResult {
	b.purge(b.now())
	out := wire.BotListResult{Bots: []wire.BotSummary{}}
	for _, id := range b.ids() {
		if rec, err := b.load(id); err == nil {
			out.Bots = append(out.Bots, b.summary(rec))
		}
	}
	slices.SortFunc(out.Bots, func(x, y wire.BotSummary) int { return strings.Compare(x.Name, y.Name) })
	entries, _ := os.ReadDir(filepath.Join(b.root, dirTrash))
	for _, e := range entries {
		dir := filepath.Join(b.root, dirTrash, e.Name())
		at, ok := deletedAt(dir)
		if !ok {
			continue
		}
		var rec wire.Bot
		if settings.ReadFile(filepath.Join(dir, fileBot), &rec) != nil {
			continue
		}
		normalize(&rec)
		purge := at.Add(UndoWindow)
		out.Bots = append(out.Bots, wire.BotSummary{Bot: rec, State: wire.BotStateDeleted, Deleted: &at, Purge: &purge})
	}
	return out
}

// summary is a bot as a list shows it.
func (b *Bots) summary(rec wire.Bot) wire.BotSummary {
	s := wire.BotSummary{Bot: rec, About: about(readText(b.file(rec.ID, fileSoul))), State: wire.BotStateIdle}
	b.mu.Lock()
	for _, l := range b.live {
		if l.file.Bot != rec.ID {
			continue
		}
		if l.file.Status == wire.BotRunParked {
			s.State = wire.BotStateNeedsYou
		} else if s.State != wire.BotStateNeedsYou {
			s.State = wire.BotStateWorking
		}
	}
	b.mu.Unlock()
	if b.stilled(rec) {
		s.State = wire.BotStatePaused
	}
	now := b.now()
	var next time.Time
	for _, sch := range b.schedules(rec.ID) {
		if t := nextFire(sch, now); !t.IsZero() && (next.IsZero() || t.Before(next)) {
			next = t
		}
	}
	if !next.IsZero() && !b.stilled(rec) {
		s.NextRun = &next
	}
	return s
}

// Get returns bot id in full.
func (b *Bots) Get(id string) (wire.BotDetail, error) {
	rec, err := b.load(id)
	if err != nil {
		return wire.BotDetail{}, err
	}
	d := wire.BotDetail{
		BotSummary: b.summary(rec),
		Soul:       readText(b.file(id, fileSoul)),
		Memory:     readText(b.file(id, fileMemory)),
		History:    b.history(id),
		Tasks:      b.tasks(id),
		Next:       []time.Time{},
		Runs:       b.runsOf(id, 5, ""),
	}
	now := b.now()
	for _, s := range b.schedules(id) {
		d.Schedules = append(d.Schedules, shown(s, now))
	}
	if d.Schedules == nil {
		d.Schedules = []wire.BotSchedule{}
	}
	d.Next = b.nextFires(id, 3)
	d.MonthTokens = b.monthTokens(id)
	d.Spend = b.spend(rec, d.Tasks)
	d.Steps = b.steps(rec, d)
	return d, nil
}

// Create makes a bot. Nothing of it exists before this.
func (b *Bots) Create(args wire.BotCreateArgs) (wire.Bot, error) {
	h := strings.TrimSpace(args.Harness)
	if h == "" {
		rec, err := harness.Selected()
		if err != nil {
			return wire.Bot{}, harness.AsWire(err)
		}
		h = rec.ID
	}
	now := b.now().UTC()
	rec := wire.Bot{Name: args.Name, Harness: h, Model: strings.TrimSpace(args.Model), Mode: args.Mode, Avatar: args.Avatar, Created: now, Updated: now}
	soul := args.Soul
	var schedules []wire.BotSchedule
	if args.Template != "" {
		t, ok := template(args.Template)
		if !ok {
			return wire.Bot{}, wire.NewError(wire.CodeNotFound, "Oni has no template called "+args.Template+".")
		}
		rec.Template, rec.Tools = t.ID, toolsOf(t)
		if rec.Mode == "" {
			rec.Mode = t.Mode
		}
		if strings.TrimSpace(soul) == "" {
			soul = t.Soul
		}
		if strings.TrimSpace(rec.Name) == "" {
			rec.Name = t.Name
		}
		schedules = offCopies(t.Schedules, now)
	}
	b.withDefaults(&rec)
	b.mu.Lock()
	defer b.mu.Unlock()
	rec, err := b.createLocked(rec, soul, schedules)
	if err != nil {
		return wire.Bot{}, err
	}
	go b.changed(rec.ID)
	return rec, nil
}

// createLocked makes bot rec with its soul and schedules; nothing of it
// exists before. The caller holds b.mu.
func (b *Bots) createLocked(rec wire.Bot, soul string, schedules []wire.BotSchedule) (wire.Bot, error) {
	normalize(&rec)
	rec.ID = b.slug(rec.Name)
	if err := b.check(&rec); err != nil {
		return wire.Bot{}, err
	}
	if strings.TrimSpace(soul) == "" {
		soul = "Describe " + rec.Name + " here: what it is for, how it talks, and what it must never do.\n"
	}
	if len(soul) > soulBytes {
		return wire.Bot{}, invalid("SOUL.md is longer than 64 KiB.")
	}
	valid := make([]wire.BotSchedule, 0, len(schedules))
	for _, s := range schedules {
		if err := checkSchedule(&s); err != nil {
			return wire.Bot{}, err
		}
		valid = append(valid, s)
	}
	for _, d := range []string{dirMemory, dirSkills, dirRuns, dirWork} {
		if err := os.MkdirAll(b.file(rec.ID, d), 0o700); err != nil {
			_ = os.RemoveAll(b.dir(rec.ID))
			return wire.Bot{}, wire.NewError(wire.CodeUnavailable, "Oni could not make the bot's folder.")
		}
	}
	if err := writeText(b.file(rec.ID, fileSoul), soul); err != nil {
		_ = os.RemoveAll(b.dir(rec.ID))
		return wire.Bot{}, err
	}
	if err := writeText(b.file(rec.ID, fileMemory), ""); err != nil {
		_ = os.RemoveAll(b.dir(rec.ID))
		return wire.Bot{}, err
	}
	if err := b.saveSchedules(rec.ID, valid); err != nil {
		_ = os.RemoveAll(b.dir(rec.ID))
		return wire.Bot{}, err
	}
	if err := b.save(rec); err != nil {
		_ = os.RemoveAll(b.dir(rec.ID))
		return wire.Bot{}, err
	}
	return rec, nil
}

// Update changes what args set. Soul and memory are written as given; a
// memory edit is listed in the history.
func (b *Bots) Update(args wire.BotUpdateArgs) (wire.Bot, error) {
	b.mu.Lock()
	rec, err := b.load(args.ID)
	if err != nil {
		b.mu.Unlock()
		return wire.Bot{}, err
	}
	set := func(dst *string, src *string) {
		if src != nil {
			*dst = strings.TrimSpace(*src)
		}
	}
	set(&rec.Name, args.Name)
	set(&rec.Harness, args.Harness)
	set(&rec.Model, args.Model)
	set(&rec.Mode, args.Mode)
	set(&rec.Avatar, args.Avatar)
	set(&rec.Notify, args.Notify)
	if args.Options != nil {
		rec.Options = *args.Options
	}
	if args.Folders != nil {
		rec.Folders = slices.Clone(*args.Folders)
	}
	if args.Hidden != nil {
		rec.Hidden = slices.Clone(*args.Hidden)
	}
	if args.Tools != nil {
		for k, v := range *args.Tools {
			rec.Tools[k] = v
		}
	}
	if args.Kura != nil {
		rec.Kura = slices.Clone(*args.Kura)
	}
	if args.Budget != nil {
		rec.Budget = *args.Budget
	}
	if args.Helpers != nil {
		rec.Helpers = slices.Clone(*args.Helpers)
	}
	if args.ApprovalHours != nil {
		rec.ApprovalHours = *args.ApprovalHours
	}
	if args.Running != nil {
		rec.Running = *args.Running
	}
	if args.Quiet != nil {
		q := *args.Quiet
		rec.Quiet = &q
	}
	normalize(&rec)
	if err := b.check(&rec); err != nil {
		b.mu.Unlock()
		return wire.Bot{}, err
	}
	if args.Soul != nil {
		if len(*args.Soul) > soulBytes {
			b.mu.Unlock()
			return wire.Bot{}, invalid("SOUL.md is longer than 64 KiB.")
		}
		if err := writeText(b.file(rec.ID, fileSoul), *args.Soul); err != nil {
			b.mu.Unlock()
			return wire.Bot{}, err
		}
	}
	if args.Memory != nil {
		if len(*args.Memory) > memoryBytes {
			b.mu.Unlock()
			return wire.Bot{}, invalid("MEMORY.md is longer than 64 KiB.")
		}
		if err := b.writeMemoryLocked(rec.ID, *args.Memory); err != nil {
			b.mu.Unlock()
			return wire.Bot{}, err
		}
		b.logMemory(rec.ID, wire.BotMemoryLog{Kind: memEdited, By: byYou})
	}
	rec.Updated = b.now().UTC()
	err = b.save(rec)
	var after []func()
	if err == nil && args.Running != nil {
		after = b.drainLocked()
	}
	b.mu.Unlock()
	if err != nil {
		return wire.Bot{}, err
	}
	for _, fn := range after {
		fn()
	}
	b.changed(rec.ID)
	if args.Quiet != nil {
		b.releaseHeld()
	}
	return rec, nil
}

// SetPaused pauses or resumes bot id; pausing stops its running run.
func (b *Bots) SetPaused(id string, paused bool) (wire.Bot, error) {
	b.mu.Lock()
	rec, err := b.load(id)
	if err != nil {
		b.mu.Unlock()
		return wire.Bot{}, err
	}
	rec.Paused = paused
	rec.Updated = b.now().UTC()
	if err := b.save(rec); err != nil {
		b.mu.Unlock()
		return wire.Bot{}, err
	}
	var stop []string
	if paused {
		for runID, l := range b.live {
			if l.file.Bot == id && (l.file.Status == wire.BotRunRunning || l.file.Status == wire.BotRunQueued) {
				stop = append(stop, runID)
			}
		}
	}
	var after []func()
	if !paused {
		after = b.drainLocked()
	}
	b.mu.Unlock()
	for _, runID := range stop {
		b.stopRun(runID, wire.BotRunStopped, "The bot was paused.")
	}
	for _, fn := range after {
		fn()
	}
	b.changed(id)
	return rec, nil
}

// Duplicate copies bot id's record, soul, memory, notes, skills and
// schedules (switched off) into a new bot; tasks, runs and work stay.
func (b *Bots) Duplicate(args wire.BotDuplicateArgs) (wire.Bot, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	src, err := b.load(args.ID)
	if err != nil {
		return wire.Bot{}, err
	}
	name := strings.TrimSpace(args.Name)
	if name == "" {
		name = src.Name + " copy"
	}
	rec := src
	rec.Name, rec.Home = name, ""
	rec.Created, rec.Updated = b.now().UTC(), b.now().UTC()
	rec.ID = b.slug(name)
	rec.Folders, rec.Hidden, rec.Kura, rec.Helpers = slices.Clone(src.Folders), slices.Clone(src.Hidden), slices.Clone(src.Kura), slices.Clone(src.Helpers)
	if err := b.check(&rec); err != nil {
		return wire.Bot{}, err
	}
	dst := b.dir(rec.ID)
	for _, part := range []string{fileSoul, fileMemory, dirMemory, dirSkills} {
		info, err := os.Stat(b.file(src.ID, part))
		if err != nil {
			continue
		}
		if info.IsDir() {
			if _, err := copyTree(b.file(src.ID, part), filepath.Join(dst, part), nil, nil); err != nil {
				_ = os.RemoveAll(dst)
				return wire.Bot{}, wire.NewError(wire.CodeUnavailable, "Oni could not copy the bot.")
			}
		} else if err := writeText(filepath.Join(dst, part), readText(b.file(src.ID, part))); err != nil {
			_ = os.RemoveAll(dst)
			return wire.Bot{}, err
		}
	}
	for _, d := range []string{dirMemory, dirSkills, dirRuns, dirWork} {
		_ = os.MkdirAll(filepath.Join(dst, d), 0o700)
	}
	if err := b.saveSchedules(rec.ID, offCopies(b.schedules(src.ID), b.now())); err != nil {
		_ = os.RemoveAll(dst)
		return wire.Bot{}, err
	}
	if err := b.save(rec); err != nil {
		_ = os.RemoveAll(dst)
		return wire.Bot{}, err
	}
	go b.changed(rec.ID)
	return rec, nil
}

// offCopies are schedules as a copy or an import gets them: new ids, off,
// with no history.
func offCopies(list []wire.BotSchedule, now time.Time) []wire.BotSchedule {
	out := make([]wire.BotSchedule, 0, len(list))
	for _, s := range list {
		when := s.When
		if e := when.Event; e != nil {
			// a copy gets a hook and secret of its own when switched on
			when.Event = &wire.BotEvent{Source: e.Source, On: e.On, Below: e.Below, Match: e.Match}
		}
		out = append(out, wire.BotSchedule{
			ID: "s-" + randomHex(4), Title: s.Title, Brief: s.Brief, When: when, Precheck: s.Precheck,
			Missed: s.Missed, GraceMinutes: s.GraceMinutes, Overlap: s.Overlap, RunsIn: s.RunsIn, Report: s.Report,
			Created: now.UTC(),
		})
	}
	return out
}

// Delete stops bot id's runs and moves it to the trash, where it stays
// for the undo window.
func (b *Bots) Delete(id string) (wire.BotDeleted, error) {
	b.mu.Lock()
	if _, err := b.load(id); err != nil {
		b.mu.Unlock()
		return wire.BotDeleted{}, err
	}
	var runs []string
	for runID, l := range b.live {
		if l.file.Bot == id {
			runs = append(runs, runID)
		}
	}
	b.mu.Unlock()
	for _, runID := range runs {
		b.stopRun(runID, wire.BotRunStopped, "The bot was deleted.")
	}
	b.mu.Lock()
	now := b.now()
	trash := filepath.Join(b.root, dirTrash)
	_ = os.MkdirAll(trash, 0o700)
	err := os.Rename(b.dir(id), filepath.Join(trash, id+"@"+fmt.Sprint(now.UnixMilli())))
	b.mu.Unlock()
	if err != nil {
		return wire.BotDeleted{}, wire.NewError(wire.CodeUnavailable, "Oni could not delete the bot.")
	}
	b.changed(id)
	// the helpers a manager hired for its dreams go with it
	for _, h := range b.ids() {
		if r, err := b.load(h); err == nil && r.HiredBy == id {
			b.trash(h)
		}
	}
	return wire.BotDeleted{ID: id, Purge: now.Add(UndoWindow)}, nil
}

// Restore undoes deleting bot id inside the window.
func (b *Bots) Restore(id string) (wire.Bot, error) {
	b.mu.Lock()
	b.purge(b.now())
	dir := b.trashed(id)
	if dir == "" || !validID(id) {
		b.mu.Unlock()
		return wire.Bot{}, wire.NewError(wire.CodeNotFound, "That bot can no longer be restored.")
	}
	if _, err := os.Lstat(b.dir(id)); err == nil {
		b.mu.Unlock()
		return wire.Bot{}, wire.NewError(wire.CodeBusy, "Another bot has that name now.")
	}
	err := os.Rename(dir, b.dir(id))
	b.mu.Unlock()
	if err != nil {
		return wire.Bot{}, wire.NewError(wire.CodeUnavailable, "Oni could not restore the bot.")
	}
	b.changed(id)
	return b.load(id)
}

// secretFile names files an export or import never copies.
func secretFile(rel string) bool {
	name := strings.ToLower(filepath.Base(rel))
	switch {
	case name == ".env" || strings.HasPrefix(name, ".env.") || name == ".envrc" || name == ".netrc" || name == ".npmrc":
		return true
	case strings.HasPrefix(name, "id_rsa") || strings.HasPrefix(name, "id_ed25519") || strings.HasPrefix(name, "id_ecdsa"):
		return true
	}
	for _, ext := range []string{".pem", ".key", ".p12", ".pfx", ".kdbx", ".gpg"} {
		if strings.HasSuffix(name, ext) {
			return true
		}
	}
	for _, word := range []string{"secret", "token", "credential", "password"} {
		if strings.Contains(name, word) {
			return true
		}
	}
	return false
}

// Export copies bot id into a new folder: its record without its own chat
// or history, paused; its soul, memory, notes and skills with
// secret-looking lines taken out; its schedules off. Runs, tasks, work and
// secret-looking files stay behind; Kura items go by name only.
func (b *Bots) Export(args wire.BotExportArgs) (wire.BotExported, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	rec, err := b.load(args.ID)
	if err != nil {
		return wire.BotExported{}, err
	}
	if !filepath.IsAbs(args.Dir) {
		return wire.BotExported{}, invalid("Name the full path of the folder to export to.")
	}
	dst := filepath.Clean(args.Dir)
	if _, err := os.Lstat(dst); err == nil {
		return wire.BotExported{}, invalid(dst + " already exists; name a new folder.")
	}
	if within(dst, b.root) {
		return wire.BotExported{}, invalid("Export the bot outside Oni's bots folder.")
	}
	out := wire.BotExported{Dir: dst, Skipped: []string{}}
	clean := func(rel string, data []byte) []byte { return []byte(redact.Text(string(data))) }
	if err := os.MkdirAll(dst, 0o700); err != nil {
		return wire.BotExported{}, wire.NewError(wire.CodeUnavailable, "Oni could not make "+dst+".")
	}
	for _, part := range []string{fileSoul, fileMemory, dirMemory, dirSkills} {
		src := b.file(rec.ID, part)
		info, err := os.Stat(src)
		if err != nil {
			continue
		}
		if !info.IsDir() {
			if err := writeText(filepath.Join(dst, part), redact.Text(readText(src))); err != nil {
				return out, err
			}
			continue
		}
		skipped, err := copyTree(src, filepath.Join(dst, part), func(rel string, _ os.FileInfo) bool { return secretFile(rel) }, clean)
		if err != nil {
			return out, wire.NewError(wire.CodeUnavailable, "Oni could not copy "+part+".")
		}
		for _, s := range skipped {
			out.Skipped = append(out.Skipped, filepath.Join(part, s))
		}
	}
	rec.Home, rec.Paused = "", true
	if err := settings.WriteFile(filepath.Join(dst, fileBot), rec); err != nil {
		return out, wire.NewError(wire.CodeUnavailable, "Oni could not write the bot's record.")
	}
	if err := settings.WriteFile(filepath.Join(dst, fileSchedules), offCopies(b.schedules(rec.ID), b.now())); err != nil {
		return out, wire.NewError(wire.CodeUnavailable, "Oni could not write the bot's schedules.")
	}
	out.Skipped = append(out.Skipped, dirRuns, fileTasks, dirWork)
	return out, nil
}

// Import makes a paused bot from an exported folder. Folders that do not
// exist here are dropped, helpers that do not exist are dropped, and its
// schedules arrive off.
func (b *Bots) Import(args wire.BotImportArgs) (wire.Bot, error) {
	if !filepath.IsAbs(args.Dir) {
		return wire.Bot{}, invalid("Name the full path of the exported bot's folder.")
	}
	src := filepath.Clean(args.Dir)
	var rec wire.Bot
	if err := settings.ReadFile(filepath.Join(src, fileBot), &rec); err != nil {
		return wire.Bot{}, invalid(src + " holds no exported bot.")
	}
	if n := strings.TrimSpace(args.Name); n != "" {
		rec.Name = n
	}
	normalize(&rec)
	rec.Paused, rec.Home = true, ""
	rec.Created, rec.Updated = b.now().UTC(), b.now().UTC()
	rec.Folders = slices.DeleteFunc(rec.Folders, func(f wire.BotFolder) bool {
		info, err := os.Stat(f.Path)
		return err != nil || !info.IsDir()
	})
	rec.Helpers = slices.DeleteFunc(rec.Helpers, func(h string) bool { _, err := b.load(h); return err != nil })
	if _, err := harness.Lookup(rec.Harness); err != nil {
		if sel, serr := harness.Selected(); serr == nil {
			rec.Harness = sel.ID
		}
	}
	var schedules []wire.BotSchedule
	_ = settings.ReadFile(filepath.Join(src, fileSchedules), &schedules)
	b.mu.Lock()
	defer b.mu.Unlock()
	rec.ID = b.slug(rec.Name)
	if err := b.check(&rec); err != nil {
		return wire.Bot{}, err
	}
	dst := b.dir(rec.ID)
	for _, part := range []string{fileSoul, fileMemory, dirMemory, dirSkills} {
		p := filepath.Join(src, part)
		info, err := os.Lstat(p)
		if err != nil {
			continue
		}
		switch {
		case info.IsDir():
			if _, err := copyTree(p, filepath.Join(dst, part), func(rel string, _ os.FileInfo) bool { return secretFile(rel) }, nil); err != nil {
				_ = os.RemoveAll(dst)
				return wire.Bot{}, wire.NewError(wire.CodeUnavailable, "Oni could not copy "+part+".")
			}
		case info.Mode().IsRegular():
			if err := writeText(filepath.Join(dst, part), readText(p)); err != nil {
				_ = os.RemoveAll(dst)
				return wire.Bot{}, err
			}
		}
	}
	for _, d := range []string{dirMemory, dirSkills, dirRuns, dirWork} {
		_ = os.MkdirAll(filepath.Join(dst, d), 0o700)
	}
	valid := make([]wire.BotSchedule, 0, len(schedules))
	for _, s := range offCopies(schedules, b.now()) {
		if checkSchedule(&s) == nil {
			valid = append(valid, s)
		}
	}
	if err := b.saveSchedules(rec.ID, valid); err != nil {
		_ = os.RemoveAll(dst)
		return wire.Bot{}, err
	}
	if err := b.save(rec); err != nil {
		_ = os.RemoveAll(dst)
		return wire.Bot{}, err
	}
	go b.changed(rec.ID)
	return rec, nil
}

package bot

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"ryoku/oni/internal/approve"
	"ryoku/oni/internal/chat"
	"ryoku/oni/internal/harness"
	"ryoku/oni/internal/redact"
	"ryoku/oni/internal/settings"
	"ryoku/oni/internal/system/assist"
	"ryoku/oni/wire"
)

// Bounds of runs.
const (
	runsKeep        = 500
	precheckDefault = 60 * time.Second
	fileLive        = "live.json"
)

// Kinds of what a parked run waits on.
const (
	parkQuestion   = "question"
	parkPermission = "permission"
	parkTool       = "tool"
)

// runFile is run.json: the run as listed, and what a parked run waits on.
type runFile struct {
	wire.BotRun
	Park *parked `json:"park,omitempty"`
	// Waiting is a dream run that waits, its harness stopped, for its
	// hires; Pending is what they reported that it has not heard yet.
	Waiting bool     `json:"waiting,omitempty"`
	Pending []string `json:"pending,omitempty"`
	// TaskWas is the status the run's task had before the run took it,
	// which a stop by the person puts back.
	TaskWas string `json:"taskWas,omitempty"`
	// Queue is what a queued run starts with once its bot has room.
	Queue *queuedSpec `json:"queue,omitempty"`
}

// queuedSpec is a startSpec kept on disk while its run waits its turn.
type queuedSpec struct {
	Schedule *wire.BotSchedule `json:"schedule,omitempty"`
	Title    string            `json:"title,omitempty"`
	Brief    string            `json:"brief,omitempty"`
	Task     string            `json:"task,omitempty"`
	Origin   string            `json:"origin,omitempty"`
	Parent   string            `json:"parent,omitempty"`
	Hops     int               `json:"hops,omitempty"`
	Precheck bool              `json:"precheck,omitempty"`
	Payload  string            `json:"payload,omitempty"`
	// Seq orders the bot's queued runs; the first queued starts first.
	Seq int `json:"seq"`
}

func (s startSpec) queued() *queuedSpec {
	return &queuedSpec{Schedule: s.schedule, Title: s.title, Brief: s.brief, Task: s.task, Origin: s.origin,
		Parent: s.parent, Hops: s.hops, Precheck: s.precheck, Payload: s.payload}
}

// spec is the queued run's startSpec again.
func (f runFile) spec() startSpec {
	q := f.Queue
	if q == nil {
		q = &queuedSpec{}
	}
	return startSpec{bot: f.Bot, schedule: q.Schedule, instant: f.Instant, trigger: f.Trigger, title: q.Title,
		brief: q.Brief, task: q.Task, origin: q.Origin, parent: q.Parent, hops: q.Hops, precheck: q.Precheck,
		event: f.Event, payload: q.Payload}
}

// parked is the question or permission a parked run waits on, kept so a
// later onid can ask it again.
type parked struct {
	Kind    string   `json:"kind"`
	Title   string   `json:"title"`
	Subject string   `json:"subject,omitempty"`
	Detail  []string `json:"detail,omitempty"`
	Class   string   `json:"class,omitempty"`
	Risk    string   `json:"risk,omitempty"`
	Choices []string `json:"choices,omitempty"`
	// Recommended is the option the bot recommends, from 1.
	Recommended int `json:"recommended,omitempty"`
	// Allow is the allowance an answer that allows leaves for the retry.
	Allow string `json:"allow,omitempty"`
}

// live is a run that is running or parked.
type live struct {
	file runFile
	// parking is set from the moment the run asks the person until its
	// turn ends; resume is an answer that came before that.
	parking bool
	resume  string
	// report is what the run reported; stopping the status and reason it
	// ends with when its turn ends.
	report   *wire.BotReport
	stopping string
	reason   string
	limit    *time.Timer
	// allow are one-shot allowances the person gave this run's retries.
	allow []string
	// memory is MEMORY.md as onid last knew it while this run lived; a
	// run's own writes to the file are checked against it.
	memory    string
	memorySet bool
	// dream marks a dream's run; nudges counts its turns in a row that
	// ended without a dream verb. parent is the task a handed-off run
	// works for, as bot/task.
	dream  bool
	nudges int
	parent string
	// keepTask leaves the task as it was when the run ends: the person
	// stopped the run to retry it.
	keepTask bool
}

func (b *Bots) runDir(bot, run string) string { return filepath.Join(b.root, bot, dirRuns, run) }

func newRunID(now time.Time) string {
	return "r-" + now.UTC().Format("20060102-150405") + "-" + randomHex(2)
}

func (b *Bots) saveRun(f runFile) {
	dir := b.runDir(f.Bot, f.ID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		b.logf("could not save run %s: %v", f.ID, err)
		return
	}
	if err := settings.WriteFile(filepath.Join(dir, fileRun), f); err != nil {
		b.logf("could not save run %s: %v", f.ID, err)
	}
	if f.Report != nil {
		body := "# " + f.Report.Title + "\n\n" + f.Report.Body + "\n"
		if err := writeText(filepath.Join(dir, fileReport), body); err != nil {
			b.logf("could not save the report of %s: %v", f.ID, err)
		}
	}
}

func (b *Bots) readRun(bot, run string) (runFile, bool) {
	var f runFile
	if strings.ContainsAny(run, "/\\") || !strings.HasPrefix(run, "r-") {
		return f, false
	}
	if err := settings.ReadFile(filepath.Join(b.runDir(bot, run), fileRun), &f); err != nil {
		return f, false
	}
	return f, true
}

// runsOf lists bot id's runs, newest first, with status when set.
func (b *Bots) runsOf(id string, limit int, status string) []wire.BotRun {
	entries, _ := os.ReadDir(filepath.Join(b.root, id, dirRuns))
	out := []wire.BotRun{}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if f, ok := b.readRun(id, e.Name()); ok && (status == "" || f.Status == status) {
			out = append(out, f.BotRun)
		}
	}
	slices.SortFunc(out, func(x, y wire.BotRun) int { return cmp.Or(y.Started.Compare(x.Started), strings.Compare(y.ID, x.ID)) })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

// Runs lists runs, newest first.
func (b *Bots) Runs(args wire.BotRunsArgs) (wire.BotRunsResult, error) {
	limit := args.Limit
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	ids := b.ids()
	if args.ID != "" {
		if _, err := b.load(args.ID); err != nil {
			return wire.BotRunsResult{}, err
		}
		ids = []string{args.ID}
	}
	out := []wire.BotRun{}
	for _, id := range ids {
		out = append(out, b.runsOf(id, limit, args.Status)...)
	}
	slices.SortFunc(out, func(x, y wire.BotRun) int { return cmp.Or(y.Started.Compare(x.Started), strings.Compare(y.ID, x.ID)) })
	if len(out) > limit {
		out = out[:limit]
	}
	return wire.BotRunsResult{Runs: out}, nil
}

// RunGet returns one run with its report.
func (b *Bots) RunGet(ref wire.BotRunRef) (wire.BotRun, error) {
	f, ok := b.readRun(ref.ID, ref.Run)
	if !ok || !validID(ref.ID) {
		return wire.BotRun{}, wire.NewError(wire.CodeNotFound, "That bot has no such run.")
	}
	return f.BotRun, nil
}

// monthTokens is what bot id's runs used this calendar month.
func (b *Bots) monthTokens(id string) int64 {
	now := b.now()
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	var n int64
	for _, r := range b.runsOf(id, 0, "") {
		if !r.Started.Before(start) {
			n += r.Tokens
		}
	}
	return n
}

// pruneRuns keeps a bot's newest runs; the caller holds b.mu.
func (b *Bots) pruneRuns(id string) {
	runs := b.runsOf(id, 0, "")
	cut := b.keepCutoff()
	for i, r := range runs {
		if r.Status == wire.BotRunRunning || r.Status == wire.BotRunParked || r.Status == wire.BotRunQueued {
			continue
		}
		if i >= runsKeep || (!cut.IsZero() && cmp.Or(r.Ended, r.Started).Before(cut)) {
			_ = os.RemoveAll(b.runDir(id, r.ID))
		}
	}
}

// saveLive lists the live runs, so a later onid finds them without reading
// every run; the caller holds b.mu.
func (b *Bots) saveLiveLocked() {
	refs := []wire.BotRunRef{}
	for _, l := range b.live {
		refs = append(refs, wire.BotRunRef{ID: l.file.Bot, Run: l.file.ID})
	}
	slices.SortFunc(refs, func(x, y wire.BotRunRef) int { return strings.Compare(x.Run, y.Run) })
	if err := settings.WriteFile(b.file("", fileLive), refs); err != nil {
		b.logf("could not save the live runs: %v", err)
	}
}

// restore parks again the runs a previous onid left parked, under new
// approvals with what is left of their wait; one past its wait, and one
// left running, ends.
func (b *Bots) restore() {
	var refs []wire.BotRunRef
	_ = settings.ReadFile(b.file("", fileLive), &refs)
	now := b.now()
	var expired, stopped []*live
	for _, ref := range refs {
		f, ok := b.readRun(ref.ID, ref.Run)
		if !ok {
			continue
		}
		l := &live{file: f}
		switch {
		case f.Status == wire.BotRunParked && f.Park != nil && f.Expires != nil && f.Expires.After(now):
			b.mu.Lock()
			b.live[f.ID] = l
			l.memory, l.memorySet = readText(b.file(f.Bot, fileMemory)), true
			b.mu.Unlock()
			if err := b.raise(l, *f.Expires); err != nil {
				b.logf("could not ask again for run %s: %v", f.ID, err)
			}
		case f.Status == wire.BotRunParked:
			expired = append(expired, l)
		case f.Status == wire.BotRunRunning && f.Waiting:
			// a dream run waiting for its hires waits on
			b.mu.Lock()
			l.dream = true
			b.live[f.ID] = l
			l.memory, l.memorySet = readText(b.file(f.Bot, fileMemory)), true
			b.mu.Unlock()
		case f.Status == wire.BotRunRunning:
			stopped = append(stopped, l)
		case f.Status == wire.BotRunQueued && f.Queue != nil:
			b.mu.Lock()
			b.live[f.ID] = l
			b.mu.Unlock()
		}
	}
	b.mu.Lock()
	var after []func()
	for _, l := range expired {
		b.live[l.file.ID] = l
		after = append(after, b.finishLocked(l, wire.BotRunBlocked, "Nobody answered in time.", nil)...)
	}
	for _, l := range stopped {
		b.live[l.file.ID] = l
		after = append(after, b.finishLocked(l, wire.BotRunStopped, "Oni stopped while it ran.", nil)...)
	}
	after = append(after, b.drainLocked()...)
	b.saveLiveLocked()
	b.mu.Unlock()
	for _, fn := range after {
		fn()
	}
}

// startSpec is one run to start.
type startSpec struct {
	bot      string
	schedule *wire.BotSchedule
	instant  time.Time
	trigger  string
	title    string
	brief    string
	task     string
	origin   string
	parent   string
	hops     int
	precheck bool
	// event names what started an event run and payload is what came
	// with it, given to the run as untrusted data.
	event   string
	payload string
}

// validate is pre-dispatch validation: everything a run needs that can be
// known without starting a harness or calling a model. It says why the run
// cannot start, or "".
func (b *Bots) validate(rec wire.Bot) string {
	if rec.Paused {
		return "The bot is paused."
	}
	if b.settings().Paused {
		return "Every bot is paused."
	}
	if reason := harnessReason(rec); reason != "" {
		return reason
	}
	for _, f := range rec.Folders {
		if info, err := os.Stat(f.Path); err != nil || !info.IsDir() {
			return f.Path + ", a folder it was given, is missing."
		}
	}
	if info, err := os.Stat(b.work(rec.ID)); err != nil || !info.IsDir() {
		return "Its work folder is missing."
	}
	if len(rec.Kura) > 0 && b.o.KuraLocked() {
		return "Kura is locked; unlock it so the bot can use its stored items."
	}
	if limit, used, dream := b.monthUse(rec); limit > 0 && used >= limit {
		if dream {
			return fmt.Sprintf("The dream used its %d tokens for this month.", limit)
		}
		return fmt.Sprintf("It used its %d tokens for this month.", limit)
	}
	return ""
}

// Profile is how bot rec's harness runs: the preamble, the folders it may
// change, and every bot folder hidden but its own work folder.
func (b *Bots) Profile(rec wire.Bot) chat.BotProfile {
	p := chat.BotProfile{Instructions: b.preamble(rec), Hide: slices.Concat(rec.Hidden, b.settings().Hidden, []string{b.root})}
	for _, f := range rec.Folders {
		if f.Write {
			p.ReadWrite = append(p.ReadWrite, f.Path)
		}
	}
	return p
}

// shieldedPrecheck runs command in a session of the bot's harness record,
// so the Shield wraps it exactly as it wraps the bot's runs.
func (b *Bots) shieldedPrecheck(ctx context.Context, rec wire.Bot, p chat.BotProfile, command string) error {
	if b.o.Sessions == nil {
		return errors.New("Oni has no Shield to run it in")
	}
	s, err := b.o.Sessions.Open(rec.Harness, assist.OpenOptions{
		Argv: []string{"/bin/sh", "-c", command}, Workspace: b.work(rec.ID), ReadWrite: p.ReadWrite, Hide: p.Hide,
	})
	if err != nil {
		return err
	}
	defer func() { _ = b.o.Sessions.Close(s.ID) }()
	cmd := exec.CommandContext(ctx, s.Argv[0], s.Argv[1:]...)
	cmd.Env, cmd.Dir = s.Env, b.work(rec.ID)
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return errors.New("it took too long")
		}
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return fmt.Errorf("it exited with %d", exit.ExitCode())
		}
		return err
	}
	return nil
}

// start runs one occurrence through validation, the precheck and into a
// chat. It returns the run as it stands once the harness was asked.
func (b *Bots) start(ctx context.Context, spec startSpec) (wire.BotRun, error) {
	b.mu.Lock()
	b.starting++
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		b.starting--
		b.mu.Unlock()
	}()
	rec, err := b.load(spec.bot)
	if err != nil {
		return wire.BotRun{}, err
	}
	now := b.now().UTC()
	l := &live{file: runFile{BotRun: wire.BotRun{
		ID: newRunID(now), Bot: rec.ID, Instant: spec.instant, Trigger: spec.trigger,
		Status: wire.BotRunRunning, Started: now, Event: spec.event,
	}}}
	if spec.schedule != nil {
		l.file.Schedule = spec.schedule.ID
	}
	return b.proceed(ctx, rec, l, spec, false)
}

// workingLocked counts the runs bot works now, or every bot's when bot
// is "": running and not waiting on hires with its harness stopped, or
// past the Running check and on their way; the caller holds b.mu.
func (b *Bots) workingLocked(bot string) int {
	n := 0
	for id, r := range b.reserved {
		if bot == "" || id == bot {
			n += r
		}
	}
	for _, l := range b.live {
		if (bot == "" || l.file.Bot == bot) && l.file.Status == wire.BotRunRunning && !l.file.Waiting {
			n++
		}
	}
	return n
}

// roomLocked reports that bot rec may start one more run now, under its
// Running and the settings' MaxRunning; the caller holds b.mu.
func (b *Bots) roomLocked(rec wire.Bot) bool {
	return b.workingLocked(rec.ID) < max(rec.Running, 1) && b.workingLocked("") < b.settings().MaxRunning
}

// drainLocked starts the queued runs that fit under their bots' Running
// and the settings' MaxRunning, first queued first; the caller holds b.mu
// and runs what it returns.
func (b *Bots) drainLocked() []func() {
	var queued []*live
	for _, l := range b.live {
		if l.file.Status == wire.BotRunQueued {
			queued = append(queued, l)
		}
	}
	slices.SortFunc(queued, func(x, y *live) int { return cmp.Compare(x.file.Queue.Seq, y.file.Queue.Seq) })
	var after []func()
	for _, l := range queued {
		bot := l.file.Bot
		rec, err := b.load(bot)
		if err != nil || b.stilled(rec) || !b.roomLocked(rec) {
			continue
		}
		delete(b.live, l.file.ID)
		spec, seq := l.file.spec(), l.file.Queue.Seq
		l.file.Status, l.file.Queue, l.file.Started = wire.BotRunRunning, nil, b.now().UTC()
		b.reserved[bot]++
		b.starting++
		after = append(after, func() {
			ok := b.spawn(func(ctx context.Context) {
				defer func() {
					b.mu.Lock()
					b.starting--
					b.mu.Unlock()
				}()
				r, err := b.load(bot)
				if err != nil {
					b.mu.Lock()
					b.reserved[bot]--
					b.mu.Unlock()
					b.end(l, wire.BotRunFailed, sentence(err), nil)
					return
				}
				_, _ = b.proceed(ctx, r, l, spec, true)
			})
			if !ok {
				b.mu.Lock()
				b.starting--
				b.reserved[bot]--
				b.live[l.file.ID] = l
				l.file.Status = wire.BotRunQueued
				l.file.Queue = spec.queued()
				l.file.Queue.Seq = seq
				b.saveLiveLocked()
				b.mu.Unlock()
			}
		})
	}
	if len(after) > 0 {
		b.saveLiveLocked()
	}
	return after
}

// proceed takes run l on from validation; held says it already counts
// among the bot's working runs (a queued run let through).
func (b *Bots) proceed(ctx context.Context, rec wire.Bot, l *live, spec startSpec, held bool) (wire.BotRun, error) {
	release := func() {
		if held {
			b.mu.Lock()
			b.reserved[rec.ID]--
			b.mu.Unlock()
			held = false
		}
	}
	defer release()
	if reason := b.validate(rec); reason != "" {
		release()
		return b.end(l, wire.BotRunBlocked, reason, nil), nil
	}
	if !held {
		b.mu.Lock()
		if !b.roomLocked(rec) {
			l.file.Status, l.file.Queue = wire.BotRunQueued, spec.queued()
			for _, o := range b.live {
				if o.file.Queue != nil {
					l.file.Queue.Seq = max(l.file.Queue.Seq, o.file.Queue.Seq+1)
				}
			}
			b.live[l.file.ID] = l
			b.saveRun(l.file)
			b.saveLiveLocked()
			if spec.schedule != nil {
				b.editSchedule(rec.ID, spec.schedule.ID, func(s *wire.BotSchedule) { s.LastRun, s.LastStatus = l.file.ID, wire.BotRunQueued })
			}
			run := l.file.BotRun
			b.mu.Unlock()
			b.changed(rec.ID)
			return run, nil
		}
		b.reserved[rec.ID]++
		held = true
		b.mu.Unlock()
	}
	if spec.precheck && spec.schedule != nil && spec.schedule.Precheck != nil {
		timeout := precheckDefault
		if s := spec.schedule.Precheck.TimeoutS; s > 0 {
			timeout = time.Duration(s) * time.Second
		}
		pctx, cancel := context.WithTimeout(ctx, timeout)
		err := b.o.Precheck(pctx, rec, b.Profile(rec), spec.schedule.Precheck.Command)
		cancel()
		if err != nil {
			release()
			return b.end(l, wire.BotRunSkipped, "Its precheck found nothing to do: "+err.Error()+".", nil), nil
		}
	}
	chatID, err := b.chatFor(rec, spec)
	if err != nil {
		release()
		return b.end(l, wire.BotRunFailed, "Oni could not open its chat: "+sentence(err), nil), nil
	}
	b.mu.Lock()
	tid := spec.task
	if tid == "" {
		t, err := b.newTask(rec.ID, wire.BotTask{Title: spec.title, Brief: spec.brief, Origin: spec.origin, Parent: spec.parent, Hops: spec.hops})
		if err != nil {
			if held {
				b.reserved[rec.ID]--
				held = false
			}
			b.mu.Unlock()
			return b.end(l, wire.BotRunFailed, sentence(err), nil), nil
		}
		tid = t.ID
	}
	l.file.Task, l.file.Chat = tid, chatID
	if was, ok := b.task(rec.ID, tid); ok {
		l.file.TaskWas = was.Status
	}
	b.setTaskLocked(rec.ID, tid, func(t *wire.BotTask) {
		t.Status, t.Question, t.Waiting = wire.BotTaskWorking, nil, nil
		t.Runs = append(t.Runs, l.file.ID)
	})
	task, _ := b.task(rec.ID, tid)
	b.live[l.file.ID] = l
	if held {
		b.reserved[rec.ID]--
		held = false
	}
	l.memory, l.memorySet = readText(b.file(rec.ID, fileMemory)), true
	l.dream, l.parent = task.Kind == "dream" && task.Dream != nil, spec.parent
	b.saveRun(l.file)
	b.saveLiveLocked()
	if spec.schedule != nil {
		b.editSchedule(rec.ID, spec.schedule.ID, func(s *wire.BotSchedule) { s.LastRun, s.LastStatus = l.file.ID, wire.BotRunRunning })
	}
	if m := rec.Budget.TaskMinutes; m > 0 {
		id := l.file.ID
		l.limit = time.AfterFunc(time.Duration(m)*time.Minute, func() {
			b.stopRun(id, wire.BotRunStopped, fmt.Sprintf("It reached its limit of %d minutes.", m))
		})
	}
	run := l.file.BotRun
	b.mu.Unlock()
	if _, err := b.o.Chats.Prompt(wire.ChatPromptArgs{ID: chatID, Text: runPrompt(rec, spec, task, run)}); err != nil {
		b.mu.Lock()
		after := b.finishLocked(l, wire.BotRunFailed, "Its chat did not take the task: "+sentence(err), nil)
		run = l.file.BotRun
		b.mu.Unlock()
		for _, fn := range after {
			fn()
		}
		return run, nil
	}
	b.changed(rec.ID)
	return run, nil
}

// end records a run that never reached a chat.
func (b *Bots) end(l *live, status, reason string, report *wire.BotReport) wire.BotRun {
	b.mu.Lock()
	b.live[l.file.ID] = l
	after := b.finishLocked(l, status, reason, report)
	run := l.file.BotRun
	b.mu.Unlock()
	for _, fn := range after {
		fn()
	}
	return run
}

// chatFor is the chat a run goes in: the bot's own chat, or a new one.
func (b *Bots) chatFor(rec wire.Bot, spec startSpec) (string, error) {
	mode := rec.Mode
	if spec.schedule != nil && spec.schedule.RunsIn == wire.BotRunsInChat {
		if rec.Home != "" {
			if _, err := b.o.Chats.Info(rec.Home); err == nil {
				return rec.Home, nil
			}
		}
		info, err := b.o.Chats.NewBot(chat.BotChat{Bot: rec.ID, Harness: rec.Harness, Model: rec.Model, Mode: mode, Title: rec.Name, Workspace: b.work(rec.ID)})
		if err != nil {
			return "", err
		}
		b.mu.Lock()
		if cur, err := b.load(rec.ID); err == nil {
			cur.Home = info.ID
			_ = b.save(cur)
		}
		b.mu.Unlock()
		return info.ID, nil
	}
	title := cmp.Or(spec.title, rec.Name) + " · " + b.now().Format("Mon 2 Jan 15:04")
	info, err := b.o.Chats.NewBot(chat.BotChat{Bot: rec.ID, Harness: rec.Harness, Model: rec.Model, Mode: mode, Title: title, Workspace: b.work(rec.ID)})
	if err != nil {
		return "", err
	}
	return info.ID, nil
}

// runPrompt is the first message of a run.
func runPrompt(rec wire.Bot, spec startSpec, task wire.BotTask, run wire.BotRun) string {
	var sb strings.Builder
	switch spec.trigger {
	case wire.BotTriggerSchedule:
		fmt.Fprintf(&sb, "Your schedule %q fired (run %s).\n\n", spec.schedule.Title, run.ID)
	case wire.BotTriggerHandoff:
		fmt.Fprintf(&sb, "Another bot handed you a task (run %s).\n\n", run.ID)
	case wire.BotTriggerEvent:
		fmt.Fprintf(&sb, "Your schedule %q started on an event: %s (run %s).\n\n", spec.schedule.Title, spec.event, run.ID)
	case wire.BotTriggerDream:
		return dreamPrompt(task, run, spec.payload)
	default:
		fmt.Fprintf(&sb, "The person started a run (%s).\n\n", run.ID)
	}
	fmt.Fprintf(&sb, "Task %s: %s\n", task.ID, task.Title)
	if task.DoneMeans != "" {
		fmt.Fprintf(&sb, "Done means: %s\n", task.DoneMeans)
	}
	if b := strings.TrimSpace(task.Brief); b != "" {
		sb.WriteString("\n" + b + "\n")
	}
	if spec.trigger == wire.BotTriggerEvent {
		sb.WriteString("\n" + fencePayload(spec.event, spec.payload))
	}
	sb.WriteString("\nWhen you have finished, run `ryoni bot report -- <what you did>` (with --quiet when nothing changed). If you need the person, run `ryoni bot ask` and end your turn.")
	return sb.String()
}

// stopRun ends a live run: a running one's turn is cancelled and its
// harness stopped, a parked one's question withdrawn.
func (b *Bots) stopRun(id, status, reason string) {
	b.mu.Lock()
	l := b.live[id]
	if l == nil {
		b.mu.Unlock()
		return
	}
	approval := l.file.Approval
	after := b.finishLocked(l, status, reason, nil)
	b.mu.Unlock()
	if approval != "" {
		b.o.Broker.Withdraw(approval)
	}
	for _, fn := range after {
		fn()
	}
}

// finishLocked ends a live run with status and returns what must happen
// once b.mu is released: its harness stopped, its card's notice, a queued
// fire, its parent told. The caller holds b.mu.
func (b *Bots) finishLocked(l *live, status, reason string, report *wire.BotReport) []func() {
	f := &l.file
	if l.memorySet {
		b.reconcileMemoryLocked(l)
	}
	delete(b.live, f.ID)
	if l.limit != nil {
		l.limit.Stop()
	}
	now := b.now().UTC()
	f.Status, f.Reason = status, reason
	f.Ended = now
	f.Duration = now.Sub(f.Started).Milliseconds()
	f.Approval, f.Expires, f.Park, f.Queue = "", nil, nil, nil
	if report != nil {
		r := *report
		r.Title, r.Body = oneLine(redact.Text(r.Title), 200), redact.Text(r.Body)
		f.Report = &r
	}
	if status == wire.BotRunDone && f.Report != nil && f.Report.Quiet {
		f.Status = wire.BotRunQuiet
	}
	b.saveRun(*f)
	b.saveLiveLocked()
	b.pruneRuns(f.Bot)
	rec, _ := b.load(f.Bot)

	var after []func()
	if f.Chat != "" {
		// a bot's own chat may already carry its next run by the time
		// this runs, off the lock; that run keeps its harness
		chatID := f.Chat
		after = append(after, func() {
			taken := false
			b.mu.Lock()
			for _, l := range b.live {
				taken = taken || l.file.Chat == chatID
			}
			b.mu.Unlock()
			if !taken {
				_, _ = b.o.Chats.Stop(chatID)
			}
		})
	}
	b.setTaskLocked(f.Bot, f.Task, func(t *wire.BotTask) {
		if l.keepTask {
			t.Status = cmp.Or(f.TaskWas, wire.BotTaskReady)
			t.Waiting = nil
			note(t, "you", "Stopped run "+f.ID+".", now)
			t.Question = nil
			return
		}
		switch f.Status {
		case wire.BotRunDone, wire.BotRunQuiet:
			t.Status = wire.BotTaskDone
			if f.Report != nil {
				note(t, "bot", f.Report.Title, now)
			}
		case wire.BotRunBlocked, wire.BotRunFailed:
			t.Status = wire.BotTaskBlocked
			note(t, "oni", reason, now)
		case wire.BotRunStopped:
			t.Status = wire.BotTaskStopped
			note(t, "oni", reason, now)
		}
		t.Question = nil
	})
	task, _ := b.task(f.Bot, f.Task)

	card := wire.BotCard{Bot: f.Bot, Name: rec.Name, Run: f.ID, Task: f.Task}
	makeCard := false
	failed := f.Status == wire.BotRunBlocked || f.Status == wire.BotRunFailed
	var sch *wire.BotSchedule
	if f.Schedule != "" {
		b.editSchedule(f.Bot, f.Schedule, func(s *wire.BotSchedule) {
			s.LastRun, s.LastStatus = f.ID, f.Status
			switch {
			case failed:
				s.Failures++
				s.QuietStreak = 0
			case f.Status == wire.BotRunDone || f.Status == wire.BotRunQuiet:
				s.Failures = 0
				if f.Status == wire.BotRunQuiet {
					s.QuietStreak++
				} else {
					s.QuietStreak = 0
				}
			}
			if s.Failures >= wire.BotFailuresMax && s.Enabled {
				s.Enabled = false
			}
			cp := *s
			sch = &cp
			if f.Status == wire.BotRunDone && f.Report != nil {
				sum := sha256.Sum256([]byte(f.Report.Body))
				hash := hex.EncodeToString(sum[:])
				changed := hash != s.ReportHash
				s.ReportHash = hash
				switch s.Report {
				case wire.BotReportInbox:
					makeCard = true
				case wire.BotReportChanged:
					makeCard = changed
				}
			}
		})
	}
	switch {
	case f.Status == wire.BotRunDone && f.Report != nil && sch == nil:
		makeCard = true
	case failed && sch == nil:
		makeCard = true
	case failed && sch != nil && (sch.Failures == 1 || sch.Failures == wire.BotFailuresMax):
		// one line for the first failure after a success, and one when
		// the schedule turns itself off; never one per failure
		makeCard = true
	}
	if makeCard {
		switch {
		case f.Status == wire.BotRunDone:
			card.Kind, card.Title, card.Body = wire.BotCardReport, f.Report.Title, f.Report.Body
		default:
			card.Kind, card.Body = wire.BotCardBlocked, reason
			card.Title = cmp.Or(task.Title, "A run") + " could not finish"
			if sch != nil && sch.Failures >= wire.BotFailuresMax {
				card.Title = fmt.Sprintf("%s failed %d times in a row and was turned off", sch.Title, sch.Failures)
			}
		}
		card = b.cardLocked(card)
		notify := rec.Notify == wire.BotNotifyAll || (rec.Notify == wire.BotNotifyNeeds && card.Kind != wire.BotCardReport)
		if notify {
			level := "info"
			if card.Kind != wire.BotCardReport {
				level = "warn"
			}
			title, body := rec.Name+": "+card.Title, firstLine(card.Body)
			after = append(after, func() { b.notify(rec, level, title, body) })
		}
	}
	if parent, ptask, ok := strings.Cut(task.Parent, "/"); ok && (f.Status != wire.BotRunRunning) {
		b.setTaskLocked(parent, ptask, func(t *wire.BotTask) {
			text := rec.Name + " finished " + task.Title + ": " + f.Status
			if f.Report != nil {
				text += ". " + f.Report.Title
			}
			note(t, rec.ID, text, now)
			if t.Status == wire.BotTaskWaiting && t.Waiting != nil && t.Waiting.On == rec.ID {
				t.Status, t.Waiting = wire.BotTaskReady, nil
			}
		})
		after = append(after, b.helperDoneLocked(parent, ptask, f.BotRun, rec.Name, task.Title)...)
	}
	if sch != nil && sch.Queued != nil && sch.Enabled && !b.stilled(rec) {
		at := *sch.Queued
		b.editSchedule(f.Bot, sch.ID, func(s *wire.BotSchedule) { s.Queued = nil })
		spec := startSpec{bot: f.Bot, schedule: sch, instant: at, trigger: wire.BotTriggerSchedule, title: sch.Title, brief: sch.Brief, origin: wire.BotOriginSchedule, precheck: true}
		if sch.When.Kind == wire.BotWhenEvent {
			q, _ := b.takeQueued(f.Bot, sch.ID)
			spec.instant, spec.trigger, spec.origin = time.Time{}, wire.BotTriggerEvent, wire.BotOriginTrigger
			spec.event, spec.payload = q.Event, q.Payload
		}
		after = append(after, func() {
			b.spawn(func(ctx context.Context) { _, _ = b.start(ctx, spec) })
		})
	}
	after = append(after, b.limitCardLocked(rec, f.Tokens)...)
	after = append(after, b.drainLocked()...)
	bot := f.Bot
	after = append(after, func() { b.changed(bot) })
	return after
}

// limitCardLocked tells the person, once a month each, when the runs of
// the limit that holds rec cross its warning level or reach it; tokens
// is what the run that just ended used. The caller holds b.mu.
func (b *Bots) limitCardLocked(rec wire.Bot, tokens int64) []func() {
	limit, used, _ := b.monthUse(rec)
	if limit <= 0 || tokens <= 0 {
		return nil
	}
	holder := b.limitHolder(rec)
	warn := limit * int64(cmp.Or(holder.Budget.WarnPercent, wire.BotWarnPercent)) / 100
	before := used - tokens
	card := wire.BotCard{Bot: holder.ID, Name: holder.Name, Kind: wire.BotCardLimit}
	switch {
	case before < limit && used >= limit:
		card.Title = fmt.Sprintf("%s used its %d tokens for this month", holder.Name, limit)
		card.Body = "Its runs wait until next month or a higher limit."
	case before < warn && used >= warn:
		card.Title = fmt.Sprintf("%s used %d%% of its tokens for this month", holder.Name, used*100/limit)
		card.Body = fmt.Sprintf("It used %d of %d tokens. At the limit its runs wait until next month.", used, limit)
	default:
		return nil
	}
	card = b.cardLocked(card)
	if holder.Notify == wire.BotNotifyNone {
		return nil
	}
	title, body := holder.Name+": "+card.Title, card.Body
	return []func(){func() { b.notify(holder, "warn", title, body) }}
}

// limitHolder is the bot whose month limit holds rec: a dream's manager
// for its hires, else rec.
func (b *Bots) limitHolder(rec wire.Bot) wire.Bot {
	if rec.HiredBy != "" {
		if m, err := b.load(rec.HiredBy); err == nil && m.Manager {
			return m
		}
	}
	return rec
}

// editSchedule changes one schedule on disk; the caller holds b.mu.
func (b *Bots) editSchedule(bot, sid string, fn func(*wire.BotSchedule)) {
	list := b.schedules(bot)
	i := slices.IndexFunc(list, func(s wire.BotSchedule) bool { return s.ID == sid })
	if i < 0 {
		return
	}
	fn(&list[i])
	if err := b.saveSchedules(bot, list); err != nil {
		b.logf("could not save schedule %s of %s: %v", sid, bot, err)
	}
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return oneLine(line, 200)
}

func sentence(err error) string {
	var we *wire.Error
	if errors.As(err, &we) {
		return we.Message
	}
	return err.Error()
}

// raise asks the person what parked run l waits on, as a bot approval that
// ends at expires; the caller does not hold b.mu.
func (b *Bots) raise(l *live, expires time.Time) error {
	b.mu.Lock()
	p := l.file.Park
	bot := l.file.Bot
	b.mu.Unlock()
	if p == nil {
		return nil
	}
	rec, err := b.load(bot)
	if err != nil {
		return err
	}
	title := p.Title
	if p.Kind == parkPermission || p.Kind == parkTool {
		title = rec.Name + " wants to: " + p.Title
	}
	ended := false
	a, err := b.o.Broker.Park(approve.Request{
		Kind: approve.KindBot, Class: p.Class, Title: oneLine(title, 300), Subject: p.Subject, Detail: p.Detail,
		Risk: p.Risk, Choices: p.Choices, Requester: wire.Requester{Bot: bot, Harness: rec.Harness},
		// the run knows its question before anyone can answer it
		Opened: func(a wire.Approval) {
			b.mu.Lock()
			defer b.mu.Unlock()
			if b.live[l.file.ID] != l {
				ended = true
				return
			}
			l.file.Approval, l.file.Expires = a.ID, &expires
			b.saveRun(l.file)
		},
	}, expires)
	if err != nil {
		return err
	}
	if ended {
		// the run ended while it was asked
		b.o.Broker.Withdraw(a.ID)
	}
	return nil
}

// park asks the person what l waits on and tells them it waits; the run's
// turn ends separately.
func (b *Bots) park(l *live) {
	rec, err := b.load(l.file.Bot)
	if err != nil {
		return
	}
	expires := b.now().Add(time.Duration(rec.ApprovalHours) * time.Hour)
	if err := b.raise(l, expires); err != nil {
		b.logf("could not ask for run %s: %v", l.file.ID, err)
		b.stopRun(l.file.ID, wire.BotRunFailed, "Oni could not ask you: "+sentence(err))
		return
	}
	b.mu.Lock()
	p := l.file.Park
	b.setTaskLocked(l.file.Bot, l.file.Task, func(t *wire.BotTask) {
		t.Status = wire.BotTaskNeedsYou
		if p != nil {
			t.Question = &wire.BotQuestion{Ask: p.Title, Options: p.Choices, Recommended: p.Recommended}
		}
	})
	b.mu.Unlock()
	if rec.Notify != wire.BotNotifyNone && p != nil {
		b.notify(rec, "info", rec.Name+" needs you", oneLine(p.Title, 200))
	}
	b.changed(rec.ID)
}

// liveByChat finds the running run in chat id; the caller holds b.mu.
func (b *Bots) liveByChat(id string) *live {
	for _, l := range b.live {
		if l.file.Chat == id && l.file.Status == wire.BotRunRunning {
			return l
		}
	}
	return nil
}

// allowOnceLocked takes one of a run's one-shot allowances; the caller
// holds b.mu.
func (l *live) allowOnceLocked(key string) bool {
	i := slices.Index(l.allow, key)
	if i < 0 {
		return false
	}
	l.allow = slices.Delete(l.allow, i, i+1)
	return true
}

// BotProfile is the chat host asking how a bot chat's harness starts.
func (b *Bots) BotProfile(_, bot string) (chat.BotProfile, error) {
	rec, err := b.load(bot)
	if err != nil {
		return chat.BotProfile{}, err
	}
	return b.Profile(rec), nil
}

// BotPermission decides a harness's permission request in a bot chat that
// the chat's mode would ask about. In a running run it parks the run,
// unless the person already allowed this very request; in the bot's chat
// with the person there it asks the person as any chat does.
func (b *Bots) BotPermission(chatID, _ string, ask chat.BotAsk) chat.BotDecision {
	b.mu.Lock()
	l := b.liveByChat(chatID)
	if l == nil {
		b.mu.Unlock()
		return chat.BotAskPerson
	}
	key := "permission\x00" + ask.Kind + "\x00" + ask.Title + "\x00" + ask.Input
	if l.allowOnceLocked(key) {
		b.mu.Unlock()
		return chat.BotAllow
	}
	if l.parking {
		b.mu.Unlock()
		return chat.BotPark
	}
	l.parking = true
	l.file.Park = &parked{Kind: parkPermission, Title: ask.Title, Subject: ask.Input, Detail: []string{"Kind: " + ask.Kind}, Allow: key}
	b.mu.Unlock()
	b.spawn(func(context.Context) { b.park(l) })
	return chat.BotPark
}

// Tool decides a tool approval asked from a bot's session: off refuses,
// allow goes ahead (a high-risk one still asks), and asking parks a
// running run. handled is false when the broker should ask as for any
// harness: the session is no bot's, or the person is in the bot's chat.
func (b *Bots) Tool(who wire.Requester, class, title, subject string, detail []string, risk, key string) (handled bool, err error) {
	if who.Bot == "" {
		return false, nil
	}
	rec, lerr := b.load(who.Bot)
	if lerr != nil {
		return true, wire.NewError(wire.CodeDenied, "This bot no longer exists.")
	}
	switch rec.Tools[class] {
	case wire.BotToolOff:
		return true, wire.NewError(wire.CodeDenied, rec.Name+" may not use "+class+" tools; the person turned them off for it.")
	case wire.BotToolAllow:
		if risk != approve.RiskHigh {
			return true, nil
		}
	}
	chatID, _ := b.o.Chats.ChatOfSession(who.Session)
	b.mu.Lock()
	l := b.liveByChat(chatID)
	if l == nil {
		b.mu.Unlock()
		return false, nil
	}
	allow := "tool\x00" + class + "\x00" + cmp.Or(key, subject)
	if l.allowOnceLocked(allow) {
		b.mu.Unlock()
		return true, nil
	}
	parking := l.parking
	if !parking {
		l.parking = true
		l.file.Park = &parked{Kind: parkTool, Title: title, Subject: subject, Detail: detail, Class: class, Risk: risk, Allow: allow}
	}
	b.mu.Unlock()
	if !parking {
		b.spawn(func(context.Context) { b.park(l) })
		b.spawn(func(context.Context) { _, _ = b.o.Chats.Cancel(chatID) })
	}
	return true, wire.NewError(wire.CodeDenied, "This needs the person, so Oni parked the run until they answer in the Inbox. End your turn now; the run goes on here with their answer.")
}

// BotTurnEnded is the chat host telling that a bot chat's turn ended. A
// run that asked the person parks; one that reported, failed or was
// stopped ends; one that just stopped talking ends with its last message
// as its report.
func (b *Bots) BotTurnEnded(chatID, _ string, turn chat.BotTurn) {
	b.mu.Lock()
	l := b.liveByChat(chatID)
	if l == nil {
		b.mu.Unlock()
		return
	}
	l.file.Turns++
	if l.memorySet {
		b.reconcileMemoryLocked(l)
	}
	if turn.Usage != nil {
		l.file.Tokens += int64(turn.Usage.Input + turn.Usage.Output)
	}
	var after []func()
	switch {
	case l.stopping != "":
		after = b.finishLocked(l, l.stopping, l.reason, l.report)
	case l.parking && l.resume != "":
		text := l.resume
		l.parking, l.resume = false, ""
		b.saveRun(l.file)
		b.mu.Unlock()
		b.prompt(l, text)
		return
	case l.parking:
		// the harness stops before the run counts as parked, so an answer
		// that comes meanwhile waits for the stop and then resumes
		b.saveRun(l.file)
		b.mu.Unlock()
		b.parked(l)
		return
	case l.dream && turn.Error == "" && turn.Stop != wire.ChatStopError && turn.Stop != wire.ChatStopCancelled:
		rec, _ := b.load(l.file.Bot)
		next, fns := b.dreamTurnLocked(l, rec)
		if next != "" {
			b.mu.Unlock()
			b.prompt(l, next)
			return
		}
		after = fns
	case l.report != nil:
		after = b.finishLocked(l, wire.BotRunDone, "", l.report)
	case turn.Error != "" || turn.Stop == wire.ChatStopError:
		after = b.finishLocked(l, wire.BotRunFailed, cmp.Or(turn.Error, "The harness stopped."), nil)
	case turn.Stop == wire.ChatStopCancelled:
		after = b.finishLocked(l, wire.BotRunStopped, "The turn was cancelled.", nil)
	default:
		title := "Finished"
		if t, ok := b.task(l.file.Bot, l.file.Task); ok {
			title = t.Title
		}
		after = b.finishLocked(l, wire.BotRunDone, "", &wire.BotReport{Title: title, Body: strings.TrimSpace(turn.Text)})
	}
	b.mu.Unlock()
	for _, fn := range after {
		fn()
	}
}

// parked stops a parking run's harness, then parks the run, or resumes it
// at once with an answer that came while the harness stopped.
func (b *Bots) parked(l *live) {
	_, _ = b.o.Chats.Stop(l.file.Chat)
	b.mu.Lock()
	if b.live[l.file.ID] != l {
		b.mu.Unlock()
		return
	}
	l.parking = false
	if text := l.resume; text != "" {
		l.resume = ""
		b.saveRun(l.file)
		b.mu.Unlock()
		b.prompt(l, text)
		return
	}
	l.file.Status = wire.BotRunParked
	b.saveRun(l.file)
	b.saveLiveLocked()
	bot := l.file.Bot
	b.mu.Unlock()
	b.changed(bot)
}

// prompt sends text as a live run's next turn, ending the run when the
// chat does not take it.
func (b *Bots) prompt(l *live, text string) {
	if _, err := b.o.Chats.Prompt(wire.ChatPromptArgs{ID: l.file.Chat, Text: text}); err != nil {
		b.mu.Lock()
		var after []func()
		if b.live[l.file.ID] == l {
			after = b.finishLocked(l, wire.BotRunFailed, "Its chat did not take the answer: "+sentence(err), nil)
		}
		b.mu.Unlock()
		for _, fn := range after {
			fn()
		}
		return
	}
	b.changed(l.file.Bot)
}

// ApprovalResolved is the broker telling how a bot approval ended. An
// answer resumes the parked run in the same chat; no answer in time is no
// and ends it blocked, never as a yes.
func (b *Bots) ApprovalResolved(a wire.Approval, verdict string, answered bool) {
	if a.Kind != approve.KindBot {
		return
	}
	b.mu.Lock()
	var l *live
	for _, x := range b.live {
		if x.file.Approval == a.ID {
			l = x
		}
	}
	if l == nil {
		b.mu.Unlock()
		return
	}
	rec, _ := b.load(l.file.Bot)
	p := l.file.Park
	if !answered || p == nil {
		after := b.finishLocked(l, wire.BotRunBlocked, fmt.Sprintf("Nobody answered within %d hours.", rec.ApprovalHours), nil)
		b.mu.Unlock()
		for _, fn := range after {
			fn()
		}
		return
	}
	if p.Kind == parkPresent {
		// the run's presentation answered from the card: accept, or notes
		// without words
		text, after, err := b.dreamAnswerLocked(l, rec, l.file.Task, presentAnswer(verdict), "")
		b.mu.Unlock()
		if err != nil {
			b.logf("could not record the answer to a presentation of %s: %v", rec.ID, err)
		}
		for _, fn := range after {
			fn()
		}
		if text != "" {
			b.prompt(l, text)
		}
		b.changed(rec.ID)
		return
	}
	var text, answer string
	switch p.Kind {
	case parkQuestion:
		if n, ok := approve.ChoiceOf(verdict); ok && n <= len(p.Choices) {
			answer = p.Choices[n-1]
			text = "The person chose: " + answer + "."
		} else {
			answer = "(declined)"
			text = "The person declined to choose. Finish without it, or report that you cannot go on without an answer."
		}
	default:
		if verdict == wire.VerdictDeny {
			text = "The person refused: " + p.Title + ". Do not try it again; finish the task without it, or report why you cannot."
		} else {
			l.allow = append(l.allow, p.Allow)
			text = "The person allowed: " + p.Title + ". Go ahead and do it now."
		}
	}
	if stop := b.budgetStop(rec, l.file.Turns); stop != "" {
		after := b.finishLocked(l, wire.BotRunBlocked, stop, nil)
		b.mu.Unlock()
		for _, fn := range after {
			fn()
		}
		return
	}
	b.setTaskLocked(l.file.Bot, l.file.Task, func(t *wire.BotTask) {
		t.Status = wire.BotTaskWorking
		if t.Question != nil && answer != "" {
			t.Question = nil
		}
		note(t, "you", strings.TrimSpace(answer+" "+strings.TrimPrefix(text, "The person ")), b.now())
	})
	l.file.Approval, l.file.Expires, l.file.Park = "", nil, nil
	l.file.Status = wire.BotRunRunning
	if l.parking {
		// the run's turn has not ended yet; the answer waits for it
		l.resume = text
		b.saveRun(l.file)
		b.mu.Unlock()
		return
	}
	b.saveRun(l.file)
	b.saveLiveLocked()
	b.mu.Unlock()
	b.prompt(l, text)
}

// expire ends the parked runs whose wait has passed; the broker's own
// timers do this while onid runs, and this catches a fire that comes
// first.
func (b *Bots) expire(now time.Time) {
	b.mu.Lock()
	var ids []string
	for _, l := range b.live {
		if l.file.Expires != nil && !l.file.Expires.After(now) && l.file.Approval != "" {
			ids = append(ids, l.file.Approval)
		}
	}
	b.mu.Unlock()
	for _, id := range ids {
		b.o.Broker.Withdraw(id)
	}
}

// Fire is the shell's timer firing: every schedule's due occurrence
// starts, missed ones are skipped or run once by their policy, overlaps
// are skipped or queued, parked questions past their wait end and the
// notices quiet hours held come out.
func (b *Bots) Fire() {
	now := b.now()
	b.expire(now)
	b.releaseHeld()
	var starts []startSpec
	var skips []*live
	b.mu.Lock()
	for _, id := range b.ids() {
		rec, err := b.load(id)
		if err != nil {
			continue
		}
		list := b.schedules(id)
		dirty := false
		for i := range list {
			st, sk, ok := b.dueLocked(rec, list, i, now)
			starts, skips, dirty = append(starts, st...), append(skips, sk...), dirty || ok
		}
		if dirty {
			if err := b.saveSchedules(id, list); err != nil {
				b.logf("could not save the schedules of %s: %v", id, err)
			}
		}
	}
	b.mu.Unlock()
	b.dispatch(starts, skips)
	b.rewake()
}

// dueLocked is what a fire at now does for schedule list[i] of bot rec:
// the occurrences it uses are claimed in the ledger, list[i] is marked
// checked (switched off when it ran once, or holding a queued occurrence),
// and the runs to start and the skipped ones are returned. ok reports
// that list[i] changed. The caller holds b.mu and saves list.
func (b *Bots) dueLocked(rec wire.Bot, list []wire.BotSchedule, i int, now time.Time) (starts []startSpec, skips []*live, ok bool) {
	s := list[i]
	if !s.Enabled || s.When.Kind == wire.BotWhenManual || s.When.Kind == wire.BotWhenEvent {
		return nil, nil, false
	}
	run, skipped := due(s, now)
	if run.IsZero() && len(skipped) == 0 {
		return nil, nil, false
	}
	list[i].Checked = now.UTC()
	if b.stilled(rec) {
		return nil, nil, true
	}
	if s.When.Kind == wire.BotWhenOnce {
		list[i].Enabled = false
	}
	for _, at := range skipped {
		b.claim(rec.ID, s.ID, at, "")
	}
	if run.IsZero() {
		last := skipped[len(skipped)-1]
		return nil, []*live{b.skipped(rec, s, last, "Missed while Oni could not run it.")}, true
	}
	if !b.claim(rec.ID, s.ID, run, "") {
		return nil, nil, true
	}
	if b.activeLocked(rec.ID, s.ID) {
		if s.Overlap == wire.BotOverlapQueue {
			at := run.UTC()
			list[i].Queued = &at
			return nil, nil, true
		}
		return nil, []*live{b.skipped(rec, s, run, "The last run was still going.")}, true
	}
	sch := list[i]
	return []startSpec{{bot: rec.ID, schedule: &sch, instant: run.UTC(), trigger: wire.BotTriggerSchedule,
		title: s.Title, brief: s.Brief, origin: wire.BotOriginSchedule, precheck: true}}, nil, true
}

// dispatch ends the skipped runs and starts the others, each on its own
// goroutine; the caller does not hold b.mu.
func (b *Bots) dispatch(starts []startSpec, skips []*live) {
	for _, l := range skips {
		b.end(l, wire.BotRunSkipped, l.reason, nil)
	}
	for _, spec := range starts {
		b.mu.Lock()
		b.starting++
		b.mu.Unlock()
		ok := b.spawn(func(ctx context.Context) {
			defer func() {
				b.mu.Lock()
				b.starting--
				b.mu.Unlock()
			}()
			if _, err := b.start(ctx, spec); err != nil {
				b.logf("could not start a run of %s: %v", spec.bot, err)
			}
		})
		if !ok {
			b.mu.Lock()
			b.starting--
			b.mu.Unlock()
		}
	}
}

// skipped is a run that a fire skips; the caller holds b.mu.
func (b *Bots) skipped(rec wire.Bot, s wire.BotSchedule, at time.Time, reason string) *live {
	now := b.now().UTC()
	return &live{reason: reason, file: runFile{BotRun: wire.BotRun{
		ID: newRunID(now), Bot: rec.ID, Schedule: s.ID, Instant: at.UTC(), Trigger: wire.BotTriggerSchedule,
		Status: wire.BotRunRunning, Started: now,
	}}}
}

// activeLocked reports a run of schedule sid that is still going.
func (b *Bots) activeLocked(bot, sid string) bool {
	for _, l := range b.live {
		if l.file.Bot == bot && l.file.Schedule == sid {
			return true
		}
	}
	return false
}

// Run starts a run now: a schedule's, skipping its precheck, or one with
// a text of its own.
func (b *Bots) Run(ctx context.Context, args wire.BotRunArgs) (wire.BotRun, error) {
	rec, err := b.load(args.ID)
	if err != nil {
		return wire.BotRun{}, err
	}
	if rec.Paused {
		return wire.BotRun{}, wire.NewError(wire.CodeBusy, rec.Name+" is paused; resume it first.")
	}
	if b.settings().Paused {
		return wire.BotRun{}, wire.NewError(wire.CodeBusy, "Every bot is paused; resume them first.")
	}
	spec := startSpec{bot: rec.ID, trigger: wire.BotTriggerManual, origin: wire.BotOriginYou}
	if args.Schedule != "" {
		i := slices.IndexFunc(b.schedules(rec.ID), func(s wire.BotSchedule) bool { return s.ID == args.Schedule })
		if i < 0 {
			return wire.BotRun{}, wire.NewError(wire.CodeNotFound, "That bot has no such schedule.")
		}
		s := b.schedules(rec.ID)[i]
		b.mu.Lock()
		busy := b.activeLocked(rec.ID, s.ID)
		b.mu.Unlock()
		if busy {
			return wire.BotRun{}, wire.NewError(wire.CodeBusy, "The last run of "+s.Title+" is still going.")
		}
		spec.schedule, spec.title, spec.brief, spec.origin = &s, s.Title, s.Brief, wire.BotOriginSchedule
		if t := strings.TrimSpace(args.Text); t != "" {
			spec.brief += "\n\n" + t
		}
	} else {
		text := strings.TrimSpace(args.Text)
		if text == "" {
			return wire.BotRun{}, invalid("Say what the bot should do, or name one of its schedules.")
		}
		if len(text) > briefBytes {
			return wire.BotRun{}, invalid("The text is longer than 16 KiB.")
		}
		spec.title, spec.brief = oneLine(text, 80), text
	}
	return b.start(ctx, spec)
}

// RunStop is the person stopping a running or parked run: its turn is
// cancelled and its harness stopped, a waiting question withdrawn, and the
// run ends stopped. Its task goes back to how it was before the run, so
// it can be run again.
func (b *Bots) RunStop(ref wire.BotRunRef) (wire.BotRun, error) {
	f, ok := b.readRun(ref.ID, ref.Run)
	if !ok || !validID(ref.ID) {
		return wire.BotRun{}, wire.NewError(wire.CodeNotFound, "That bot has no such run.")
	}
	b.mu.Lock()
	l := b.live[ref.Run]
	if l == nil || l.file.Bot != ref.ID {
		b.mu.Unlock()
		return f.BotRun, wire.NewError(wire.CodeBusy, "That run is not going; it ended "+f.Status+".")
	}
	l.keepTask = true
	b.mu.Unlock()
	b.stopRun(ref.Run, wire.BotRunStopped, "You stopped it.")
	f, _ = b.readRun(ref.ID, ref.Run)
	return f.BotRun, nil
}

// harnessReason says why rec's harness cannot run it, or "".
func harnessReason(rec wire.Bot) string {
	h, err := harness.Lookup(rec.Harness)
	if err != nil {
		return "Its harness " + rec.Harness + " is not registered."
	}
	if _, err := harness.ACPCommand(h); err != nil {
		return h.Name + " cannot run a bot: " + strings.TrimSpace(err.Error())
	}
	return ""
}

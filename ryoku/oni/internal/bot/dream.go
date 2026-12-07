package bot

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"ryoku/oni/internal/approve"
	"ryoku/oni/internal/harness"
	"ryoku/oni/wire"
)

// A dream is a task of kind dream on a bot flagged manager: a standing
// objective the person gave, which the manager works through the phases
// interviewing, designing, planning, building, testing and presenting. It
// hires the helpers it needs without asking, inside the dream's folder and
// budget (the dream's budget is the consent): a bot the person listed as
// its helper, or a new bot made for the dream that can change files only
// in the dream's folder and is removed when released. It asks the person
// only about the design and the task. Its run does not end when a turn
// does: it waits while its hires work, goes on with their reports, and
// ends when the person accepts what it presented, when its budget runs
// out, or when it stops making progress.

// Bounds of a dream.
const (
	// dreamNudges is how many turns in a row a manager may end without a
	// verb before its run ends blocked.
	dreamNudges = 3
	// helperReportBytes bounds the part of a helper's report the manager
	// is told.
	helperReportBytes = 4 << 10
	parkPresent       = "present"
)

var dreamPhases = []string{
	wire.BotDreamInterviewing, wire.BotDreamDesigning, wire.BotDreamPlanning,
	wire.BotDreamBuilding, wire.BotDreamTesting, wire.BotDreamPresenting, wire.BotDreamDone,
}

// presentChoices are the answers to a presentation, in order.
var presentChoices = []string{"Accept", "Send notes"}

// DreamCreate starts a dream: its manager (args.Bot, or a new bot), its
// folder, its task, and the manager's first run.
func (b *Bots) DreamCreate(ctx context.Context, args wire.BotDreamCreateArgs) (wire.BotDreamResult, error) {
	statement := strings.TrimSpace(args.Statement)
	if statement == "" {
		return wire.BotDreamResult{}, invalid("Say what you dream of first.")
	}
	if len(statement) > briefBytes {
		return wire.BotDreamResult{}, invalid("A dream is at most 16 KiB of words.")
	}
	if args.MonthTokens < 0 {
		return wire.BotDreamResult{}, invalid("A dream's budget is not negative.")
	}
	name := oneLine(cmp.Or(strings.TrimSpace(args.Name), statement), 40)
	home, _ := os.UserHomeDir()
	folder := strings.TrimSpace(args.Folder)
	if folder == "" {
		dir := b.o.DreamsHome
		if dir == "" {
			dir = filepath.Join(home, "Dreams")
		}
		folder = filepath.Join(dir, folderName(name))
	}
	folder, err := absolute(folder, home)
	if err != nil {
		return wire.BotDreamResult{}, err
	}
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return wire.BotDreamResult{}, wire.NewError(wire.CodeUnavailable, "Oni could not make the dream's folder "+folder+".")
	}
	h := strings.TrimSpace(args.Harness)
	if h == "" && args.Bot == "" {
		sel, err := harness.Selected()
		if err != nil {
			return wire.BotDreamResult{}, harness.AsWire(err)
		}
		h = sel.ID
	}
	now := b.now().UTC()
	b.mu.Lock()
	var rec wire.Bot
	if args.Bot != "" {
		if rec, err = b.load(args.Bot); err != nil {
			b.mu.Unlock()
			return wire.BotDreamResult{}, err
		}
		if rec.HiredBy != "" {
			b.mu.Unlock()
			return wire.BotDreamResult{}, invalid(rec.Name + " was hired for a dream; a hired bot does not run one.")
		}
		rec.Manager = true
		if !slices.ContainsFunc(rec.Folders, func(f wire.BotFolder) bool { return f.Path == folder && f.Write }) {
			rec.Folders = append(slices.DeleteFunc(rec.Folders, func(f wire.BotFolder) bool { return f.Path == folder }), wire.BotFolder{Path: folder, Write: true})
		}
		if args.MonthTokens > 0 {
			rec.Budget.MonthTokens = args.MonthTokens
		}
		rec.Updated = now
		if err := b.check(&rec); err == nil {
			err = b.save(rec)
		}
		if err != nil {
			b.mu.Unlock()
			return wire.BotDreamResult{}, err
		}
	} else {
		rec = wire.Bot{
			Name: name, Harness: h, Model: strings.TrimSpace(args.Model), Mode: wire.ChatModeAuto, Manager: true,
			Folders: []wire.BotFolder{{Path: folder, Write: true}},
			Tools: map[string]string{
				wire.ClassExec: wire.BotToolAllow, wire.ClassBrowser: wire.BotToolAllow, wire.ClassChat: wire.BotToolAsk,
				wire.ClassApps: wire.BotToolOff, wire.ClassInput: wire.BotToolOff, wire.ClassScreenshot: wire.BotToolOff,
			},
			Notify: wire.BotNotifyAll, Budget: wire.BotBudget{MonthTokens: args.MonthTokens}, Created: now, Updated: now,
		}
		b.withDefaults(&rec)
		soul := "Runs the dream: " + oneLine(statement, 300) + "\n\n" +
			"You are the manager. You hire the helpers the work needs, hand them tasks, check what they did, test it, and present it. " +
			"You run without asking for confirmation; you ask the person only about the design and the task.\n"
		if rec, err = b.createLocked(rec, soul, nil); err != nil {
			b.mu.Unlock()
			return wire.BotDreamResult{}, err
		}
	}
	task, err := b.newTask(rec.ID, wire.BotTask{
		Title: name, Brief: statement, Origin: wire.BotOriginDream, Kind: "dream",
		Dream: &wire.BotDream{Statement: statement, Phase: wire.BotDreamInterviewing, Folder: folder, Hires: []wire.BotHire{}, Started: now},
	})
	b.mu.Unlock()
	if err != nil {
		return wire.BotDreamResult{}, err
	}
	b.changed(rec.ID)
	run, err := b.start(ctx, startSpec{bot: rec.ID, trigger: wire.BotTriggerDream, task: task.ID, title: task.Title, origin: wire.BotOriginDream})
	if err != nil {
		return wire.BotDreamResult{}, err
	}
	task, _ = b.task(rec.ID, task.ID)
	rec, _ = b.load(rec.ID)
	return wire.BotDreamResult{Bot: rec, Task: task, Run: run}, nil
}

// folderName is a dream's folder name from its name.
func folderName(name string) string {
	var sb strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			sb.WriteRune(r)
			dash = false
		default:
			if !dash && sb.Len() > 0 {
				sb.WriteByte('-')
				dash = true
			}
		}
	}
	return cmp.Or(strings.Trim(sb.String(), "-"), "dream")
}

// dreamOf is the dream task of a live run, when it is one; the caller
// holds b.mu.
func (b *Bots) dreamOf(l *live) (wire.BotTask, bool) {
	t, ok := b.task(l.file.Bot, l.file.Task)
	return t, ok && t.Kind == "dream" && t.Dream != nil
}

// editDreamLocked changes the dream of task tid; the caller holds b.mu.
func (b *Bots) editDreamLocked(bot, tid string, fn func(t *wire.BotTask, d *wire.BotDream) error) (wire.BotTask, error) {
	return b.editTask(bot, tid, 0, func(t *wire.BotTask) error {
		if t.Kind != "dream" || t.Dream == nil {
			return invalid("That task is not a dream.")
		}
		return fn(t, t.Dream)
	})
}

// dreamPrompt is the first message of a dream run.
func dreamPrompt(task wire.BotTask, run wire.BotRun, note string) string {
	d := task.Dream
	var sb strings.Builder
	fmt.Fprintf(&sb, "You manage the dream %q (task %s, run %s).\n\n", task.Title, task.ID, run.ID)
	fmt.Fprintf(&sb, "The person's dream, in their words:\n\n%s\n\n", d.Statement)
	if strings.TrimSpace(d.Brief) != "" {
		fmt.Fprintf(&sb, "What the interview settled:\n\n%s\n\n", d.Brief)
	}
	fmt.Fprintf(&sb, "Its folder is %s; you and your hires change files there. It is in phase %s", d.Folder, d.Phase)
	if d.Summary != "" {
		fmt.Fprintf(&sb, ": %s", d.Summary)
	}
	sb.WriteString(".\n")
	var hired []string
	for _, h := range d.Hires {
		if h.Released == nil {
			hired = append(hired, h.Bot+" ("+cmp.Or(h.Title, h.Name)+")")
		}
	}
	if len(hired) > 0 {
		fmt.Fprintf(&sb, "Your hires: %s.\n", strings.Join(hired, ", "))
	}
	if note = strings.TrimSpace(note); note != "" {
		sb.WriteString("\n" + note + "\n")
	}
	sb.WriteString("\nWork the dream through its phases and say each with `ryoni bot dream --phase P --summary S`. " +
		"Hire the helpers you need with `ryoni bot hire`, hand them tasks with `ryoni bot handoff`, release them when their part is done, " +
		"and when it is built and tested, present it with `ryoni bot present` and end your turn. " +
		"Ask the person only about the design and the task, with `ryoni bot ask`.")
	return sb.String()
}

// agentDream serves the dream verbs of a manager's dream run: dream (the
// phase and a summary), hire, release and present.
func (b *Bots) agentDream(ctx context.Context, rec wire.Bot, l *live, args wire.BotAgentArgs) (wire.BotAgentResult, error) {
	if !rec.Manager {
		return wire.BotAgentResult{}, wire.NewError(wire.CodeDenied, "Only a bot that manages a dream can "+args.Verb+".")
	}
	if l == nil {
		return wire.BotAgentResult{}, wire.NewError(wire.CodeDenied, "Only your dream's run can do this.")
	}
	b.mu.Lock()
	task, ok := b.dreamOf(l)
	b.mu.Unlock()
	if !ok {
		return wire.BotAgentResult{}, wire.NewError(wire.CodeDenied, "This run is not a dream's, so it cannot "+args.Verb+".")
	}
	if task.Dream.Done != nil {
		return wire.BotAgentResult{}, invalid("This dream is done.")
	}
	var res wire.BotAgentResult
	var err error
	switch args.Verb {
	case "dream":
		res, err = b.agentPhase(rec, l, task, args)
	case "hire":
		res, err = b.agentHire(rec, task, args)
	case "release":
		res, err = b.agentRelease(rec, task, args)
	case "present":
		res, err = b.agentPresent(rec, l, task, args)
	}
	if err == nil {
		b.mu.Lock()
		l.nudges = 0
		b.mu.Unlock()
		b.changed(rec.ID)
	}
	return res, err
}

func (b *Bots) agentPhase(rec wire.Bot, l *live, task wire.BotTask, args wire.BotAgentArgs) (wire.BotAgentResult, error) {
	a, err := parseAgent(args.Args, args.Text, []string{"phase", "summary"}, nil)
	if err != nil {
		return wire.BotAgentResult{}, err
	}
	phase := a.one("phase")
	if phase != "" && !slices.Contains(dreamPhases[:5], phase) {
		return wire.BotAgentResult{}, invalid("A dream's phase is interviewing, designing, planning, building or testing; present it with `ryoni bot present`, and only the person ends it.")
	}
	summary := oneLine(a.one("summary"), 300)
	if phase == "" && summary == "" && a.text == "" {
		return wire.BotAgentResult{}, agentUsage("Give --phase, --summary or a brief after --.")
	}
	if len(a.text) > briefBytes {
		return wire.BotAgentResult{}, invalid("A dream's brief is at most 16 KiB.")
	}
	b.mu.Lock()
	t, err := b.editDreamLocked(rec.ID, task.ID, func(t *wire.BotTask, d *wire.BotDream) error {
		if phase != "" {
			d.Phase = phase
		}
		if summary != "" {
			d.Summary = summary
		}
		if a.text != "" {
			d.Brief = a.text
		}
		note(t, "bot", strings.TrimSpace(cmp.Or(phase, d.Phase)+": "+summary), b.now())
		return nil
	})
	b.mu.Unlock()
	if err != nil {
		return wire.BotAgentResult{}, err
	}
	return wire.BotAgentResult{OK: true, Task: &t}, nil
}

// agentHire hires a helper for the dream: one of the bots the person
// listed as the manager's helpers, or a new bot that works only in the
// dream's folder, on the manager's harness, under the dream's budget.
func (b *Bots) agentHire(rec wire.Bot, task wire.BotTask, args wire.BotAgentArgs) (wire.BotAgentResult, error) {
	a, err := parseAgent(args.Args, args.Text, []string{"why", "title"}, nil)
	if err != nil {
		return wire.BotAgentResult{}, err
	}
	if len(a.words) == 0 {
		return wire.BotAgentResult{}, agentUsage("Name the helper to hire.")
	}
	name := oneLine(strings.Join(a.words, " "), nameRunes)
	why := oneLine(a.one("why"), 300)
	if why == "" {
		return wire.BotAgentResult{}, agentUsage("Say why with --why; the person reads it on the dream's page.")
	}
	title := oneLine(a.one("title"), 120)
	if len(a.text) > soulBytes {
		return wire.BotAgentResult{}, invalid("A helper's instructions are at most 64 KiB.")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	d := task.Dream
	active := 0
	for _, h := range d.Hires {
		if h.Released == nil {
			active++
			if h.Bot == name {
				return wire.BotAgentResult{}, wire.NewError(wire.CodeBusy, name+" is already hired.")
			}
		}
	}
	if active >= wire.BotHiresMax {
		return wire.BotAgentResult{}, invalid("A dream has at most 8 hires at once; release one first.")
	}
	now := b.now().UTC()
	hire := wire.BotHire{Name: name, Title: title, Why: why, Hired: now}
	if listed, err := b.load(name); err == nil && slices.Contains(rec.Helpers, listed.ID) && listed.HiredBy == "" {
		hire.Bot, hire.Name = listed.ID, listed.Name
	} else {
		if strings.TrimSpace(a.text) == "" {
			return wire.BotAgentResult{}, agentUsage("A new helper needs its instructions after --: what it does and how.")
		}
		if len(rec.Helpers) >= wire.BotHelpersMax {
			return wire.BotAgentResult{}, invalid("You have 16 helpers already; release one first.")
		}
		soul := cmp.Or(title, name) + ". Hired by " + rec.Name + " for the dream: " + oneLine(d.Statement, 300) + "\n\n" + strings.TrimSpace(a.text) + "\n"
		h := wire.Bot{
			Name: name, Harness: rec.Harness, Model: rec.Model, Options: rec.Options, Mode: rec.Mode, HiredBy: rec.ID,
			Folders: []wire.BotFolder{{Path: d.Folder, Write: true}}, Hidden: slices.Clone(rec.Hidden), Tools: maps(rec.Tools),
			Notify: wire.BotNotifyNone, ApprovalHours: rec.ApprovalHours,
			Budget: wire.BotBudget{TaskTurns: rec.Budget.TaskTurns, TaskMinutes: rec.Budget.TaskMinutes}, Created: now, Updated: now,
		}
		made, err := b.createLocked(h, soul, nil)
		if err != nil {
			return wire.BotAgentResult{}, err
		}
		cur, err := b.load(rec.ID)
		if err != nil {
			return wire.BotAgentResult{}, err
		}
		cur.Helpers = append(cur.Helpers, made.ID)
		cur.Updated = now
		if err := b.save(cur); err != nil {
			_ = os.RemoveAll(b.dir(made.ID))
			return wire.BotAgentResult{}, err
		}
		hire.Bot, hire.Name, hire.New = made.ID, made.Name, true
	}
	t, err := b.editDreamLocked(rec.ID, task.ID, func(t *wire.BotTask, d *wire.BotDream) error {
		d.Hires = append(d.Hires, hire)
		note(t, "bot", "Hired "+hire.Name+": "+why, now)
		return nil
	})
	if err != nil {
		return wire.BotAgentResult{}, err
	}
	return wire.BotAgentResult{OK: true, Task: &t, Next: "Hired " + hire.Bot + ". Hand it work with `ryoni bot handoff " + hire.Bot + " -- <task>`."}, nil
}

func maps(m map[string]string) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// agentRelease lets a hire go: a new bot made for the dream is removed, a
// listed helper stays the person's. A hire with a run still going stays.
func (b *Bots) agentRelease(rec wire.Bot, task wire.BotTask, args wire.BotAgentArgs) (wire.BotAgentResult, error) {
	a, err := parseAgent(args.Args, args.Text, []string{"why"}, nil)
	if err != nil {
		return wire.BotAgentResult{}, err
	}
	if len(a.words) != 1 {
		return wire.BotAgentResult{}, agentUsage("Name one hire to release.")
	}
	why := oneLine(cmp.Or(a.one("why"), a.text), 300)
	b.mu.Lock()
	t, gone, err := b.releaseLocked(rec, task.ID, a.words[0], why)
	b.mu.Unlock()
	if err != nil {
		return wire.BotAgentResult{}, err
	}
	if gone != "" {
		b.trash(gone)
	}
	return wire.BotAgentResult{OK: true, Task: &t}, nil
}

// releaseLocked marks hire id of a dream released and takes a new hire
// off the manager's helpers; gone names the bot to remove. The caller
// holds b.mu.
func (b *Bots) releaseLocked(rec wire.Bot, tid, id, why string) (t wire.BotTask, gone string, err error) {
	for _, l := range b.live {
		if l.file.Bot == id {
			return wire.BotTask{}, "", wire.NewError(wire.CodeBusy, id+" still has a run going; wait for its report.")
		}
	}
	now := b.now().UTC()
	t, err = b.editDreamLocked(rec.ID, tid, func(t *wire.BotTask, d *wire.BotDream) error {
		i := slices.IndexFunc(d.Hires, func(h wire.BotHire) bool { return h.Bot == id && h.Released == nil })
		if i < 0 {
			return wire.NewError(wire.CodeNotFound, id+" is not hired for this dream.")
		}
		d.Hires[i].Released = &now
		if d.Hires[i].New {
			gone = id
		}
		note(t, "bot", strings.TrimSpace("Released "+d.Hires[i].Name+". "+why), now)
		return nil
	})
	if err != nil || gone == "" {
		return t, "", err
	}
	if cur, err := b.load(rec.ID); err == nil {
		cur.Helpers = slices.DeleteFunc(cur.Helpers, func(h string) bool { return h == gone })
		cur.Updated = now
		_ = b.save(cur)
	}
	return t, gone, nil
}

// trash removes a released hire: it goes to the trash like any deleted
// bot, so its work can still be looked at inside the undo window.
func (b *Bots) trash(id string) {
	if _, err := b.Delete(id); err != nil {
		b.logf("could not remove the released hire %s: %v", id, err)
	}
}

// agentPresent is the manager presenting what it built: the dream waits in
// presenting, and the run parks on the person's answer, accept or notes.
func (b *Bots) agentPresent(rec wire.Bot, l *live, task wire.BotTask, args wire.BotAgentArgs) (wire.BotAgentResult, error) {
	a, err := parseAgent(args.Args, args.Text, []string{"title", "tests", "file", "source"}, nil)
	if err != nil {
		return wire.BotAgentResult{}, err
	}
	title := oneLine(a.one("title"), 200)
	if title == "" || a.text == "" || len(a.words) != 0 {
		return wire.BotAgentResult{}, agentUsage("Present with --title and what was built, how to use it, after --.")
	}
	if len(a.text) > briefBytes || len(a.one("tests")) > briefBytes || len(a.flags["file"]) > 50 || len(a.flags["source"]) > 50 {
		return wire.BotAgentResult{}, invalid("A presentation is at most 16 KiB with 50 files and 50 sources.")
	}
	b.mu.Lock()
	if l.parking {
		b.mu.Unlock()
		return wire.BotAgentResult{}, wire.NewError(wire.CodeBusy, "This run already waits for the person; end your turn.")
	}
	now := b.now().UTC()
	t, err := b.editDreamLocked(rec.ID, task.ID, func(t *wire.BotTask, d *wire.BotDream) error {
		d.Presentation = &wire.BotPresentation{Title: title, Body: a.text, Tests: a.one("tests"), Files: a.flags["file"], Sources: a.flags["source"], At: now}
		d.Phase = wire.BotDreamPresenting
		d.Rounds++
		note(t, "bot", "Presented: "+title, now)
		return nil
	})
	if err != nil {
		b.mu.Unlock()
		return wire.BotAgentResult{}, err
	}
	l.parking = true
	l.file.Park = &parked{Kind: parkPresent, Title: "Accept " + title + "?", Subject: firstLine(a.text), Choices: presentChoices, Recommended: 1,
		Detail: []string{"Accept ends the dream; Send notes sends " + rec.Name + " back to work. Notes can be written on the dream's page."}}
	chatID := l.file.Chat
	b.mu.Unlock()
	b.spawn(func(context.Context) { b.park(l) })
	b.spawn(func(context.Context) { _, _ = b.o.Chats.Cancel(chatID) })
	return wire.BotAgentResult{OK: true, Task: &t, Next: "Presented. End your turn now; the dream goes on here with the person's answer."}, nil
}

// dreamTurnLocked is how a dream run goes on when its manager's turn
// ends: what its hires reported comes next; while a hire works the run
// waits with its harness stopped; otherwise the manager is told to go on,
// up to dreamNudges turns in a row without a dream verb. A report is kept
// as a note, since a dream ends only when the person accepts it. It
// returns the text of the next turn, or what must happen once b.mu is
// released. The caller holds b.mu.
func (b *Bots) dreamTurnLocked(l *live, rec wire.Bot) (string, []func()) {
	if r := l.report; r != nil {
		l.report = nil
		b.setTaskLocked(l.file.Bot, l.file.Task, func(t *wire.BotTask) { note(t, "bot", r.Title, b.now()) })
	}
	// the month's use counts this turn
	b.saveRun(l.file)
	if stop := b.budgetStop(rec, l.file.Turns); stop != "" {
		return "", b.finishLocked(l, wire.BotRunBlocked, stop, nil)
	}
	if len(l.file.Pending) > 0 {
		text := strings.Join(l.file.Pending, "\n\n")
		l.file.Pending, l.nudges = nil, 0
		b.saveRun(l.file)
		return text, nil
	}
	if b.hiresBusyLocked(l) {
		l.file.Waiting = true
		b.saveRun(l.file)
		chatID := l.file.Chat
		return "", []func(){func() { _, _ = b.o.Chats.Stop(chatID) }}
	}
	l.nudges++
	if l.nudges > dreamNudges {
		return "", b.finishLocked(l, wire.BotRunBlocked, "The manager stopped making progress. Resume the dream when you are ready.", nil)
	}
	b.saveRun(l.file)
	phase := wire.BotDreamInterviewing
	if t, ok := b.dreamOf(l); ok {
		phase = t.Dream.Phase
	}
	return fmt.Sprintf("Go on with the dream; it is in phase %s. Do the next step yourself or hand it to a hire. "+
		"When it is built and tested, present it with `ryoni bot present`. If you need the person's choice on the design or the task, use `ryoni bot ask`.", phase), nil
}

// hiresBusyLocked reports a run of a hire on a task this run handed out;
// the caller holds b.mu.
func (b *Bots) hiresBusyLocked(l *live) bool {
	parent := l.file.Bot + "/" + l.file.Task
	for _, x := range b.live {
		if x.parent == parent {
			return true
		}
	}
	return false
}

// liveByTaskLocked is the live run of task tid of bot; the caller holds
// b.mu.
func (b *Bots) liveByTaskLocked(bot, tid string) *live {
	for _, l := range b.live {
		if l.file.Bot == bot && l.file.Task == tid {
			return l
		}
	}
	return nil
}

// helperDoneLocked tells a dream run that a hire's run ended: at once when
// the run waits, after its turn otherwise. The caller holds b.mu.
func (b *Bots) helperDoneLocked(parent, ptask string, f wire.BotRun, name, title string) []func() {
	ml := b.liveByTaskLocked(parent, ptask)
	if ml == nil || !ml.dream {
		return nil
	}
	text := fmt.Sprintf("%s finished %q: %s.", name, title, f.Status)
	if f.Reason != "" {
		text += " " + f.Reason
	}
	if f.Report != nil {
		body := f.Report.Body
		if len(body) > helperReportBytes {
			body = body[:helperReportBytes] + "…"
		}
		text += "\n\n" + f.Report.Title + "\n\n" + body
	}
	if ml.file.Waiting && !ml.parking && ml.file.Status == wire.BotRunRunning {
		ml.file.Waiting = false
		b.saveRun(ml.file)
		return []func(){func() { b.prompt(ml, text) }}
	}
	ml.file.Pending = append(ml.file.Pending, text)
	b.saveRun(ml.file)
	return nil
}

// budgetStop says why a run may not take another turn, or "": its bot is
// paused, or reached its turns or its month's tokens. A dream's manager
// and its hires share the dream's month.
func (b *Bots) budgetStop(rec wire.Bot, turns int) string {
	switch {
	case rec.Paused:
		return "The bot was paused."
	case rec.Budget.TaskTurns > 0 && turns >= rec.Budget.TaskTurns:
		return fmt.Sprintf("It reached its limit of %d turns.", rec.Budget.TaskTurns)
	}
	if limit, used, dream := b.monthUse(rec); limit > 0 && used >= limit {
		if dream {
			return fmt.Sprintf("The dream used its %d tokens for this month.", limit)
		}
		return fmt.Sprintf("It used its %d tokens for this month.", limit)
	}
	return ""
}

// monthUse is the month's token limit that holds bot rec and what was
// used of it: a dream's for a manager and its hires, else the bot's own.
func (b *Bots) monthUse(rec wire.Bot) (limit, used int64, dream bool) {
	mgr := rec
	if rec.HiredBy != "" {
		m, err := b.load(rec.HiredBy)
		if err != nil {
			return rec.Budget.MonthTokens, b.monthTokens(rec.ID), false
		}
		mgr = m
	}
	if !mgr.Manager {
		return rec.Budget.MonthTokens, b.monthTokens(rec.ID), false
	}
	used = b.monthTokens(mgr.ID)
	for _, id := range b.ids() {
		if h, err := b.load(id); err == nil && h.HiredBy == mgr.ID {
			used += b.monthTokens(id)
		}
	}
	return mgr.Budget.MonthTokens, used, true
}

// DreamAnswer is the person answering a dream's presentation: accepted
// ends the dream and releases its new hires; notes send the manager back
// to work with them, in the same chat when its run waits on the answer.
func (b *Bots) DreamAnswer(ctx context.Context, args wire.BotDreamAnswerArgs) (wire.BotTask, error) {
	if args.Verdict != wire.BotDreamAccepted && args.Verdict != wire.BotDreamNotes {
		return wire.BotTask{}, invalid("Accept the dream or send notes.")
	}
	notes := strings.TrimSpace(args.Note)
	if len(notes) > briefBytes {
		return wire.BotTask{}, invalid("Notes are at most 16 KiB.")
	}
	b.mu.Lock()
	rec, err := b.load(args.ID)
	if err != nil {
		b.mu.Unlock()
		return wire.BotTask{}, err
	}
	l := b.liveByTaskLocked(rec.ID, args.Task)
	approval := ""
	if l != nil && l.file.Park != nil && l.file.Park.Kind == parkPresent {
		// the card is answered here, so its withdrawal is not a no
		approval, l.file.Approval = l.file.Approval, ""
	}
	text, after, err := b.dreamAnswerLocked(l, rec, args.Task, args.Verdict, notes)
	b.mu.Unlock()
	if err != nil {
		if approval != "" {
			b.mu.Lock()
			l.file.Approval = approval
			b.mu.Unlock()
		}
		return wire.BotTask{}, err
	}
	if approval != "" {
		b.o.Broker.Withdraw(approval)
	}
	for _, fn := range after {
		fn()
	}
	if text != "" {
		if _, err := b.start(ctx, startSpec{bot: rec.ID, trigger: wire.BotTriggerDream, task: args.Task, origin: wire.BotOriginDream, payload: text}); err != nil {
			return wire.BotTask{}, err
		}
	}
	b.changed(rec.ID)
	t, _ := b.task(rec.ID, args.Task)
	return t, nil
}

// dreamAnswerLocked records the answer to a dream's presentation. A live
// run l of the dream ends with an acceptance or goes on with the notes;
// without one, notes come back as text for a new run. The caller holds
// b.mu.
func (b *Bots) dreamAnswerLocked(l *live, rec wire.Bot, tid, verdict, notes string) (string, []func(), error) {
	t, ok := b.task(rec.ID, tid)
	if !ok || t.Kind != "dream" || t.Dream == nil {
		return "", nil, wire.NewError(wire.CodeNotFound, "That bot has no such dream.")
	}
	if p := t.Dream.Presentation; p == nil || p.Verdict != "" || t.Dream.Done != nil {
		return "", nil, invalid("This dream has nothing waiting for your answer.")
	}
	now := b.now().UTC()
	var gone []string
	if _, err := b.editDreamLocked(rec.ID, tid, func(t *wire.BotTask, d *wire.BotDream) error {
		d.Presentation.Verdict, d.Presentation.Note = verdict, notes
		if verdict == wire.BotDreamAccepted {
			d.Phase, d.Done = wire.BotDreamDone, &now
			note(t, "you", "Accepted "+d.Presentation.Title, now)
		} else {
			d.Phase = wire.BotDreamBuilding
			note(t, "you", strings.TrimSpace("Sent notes. "+notes), now)
		}
		return nil
	}); err != nil {
		return "", nil, err
	}
	if verdict == wire.BotDreamAccepted {
		var after []func()
		for _, h := range t.Dream.Hires {
			if h.Released == nil {
				if _, g, err := b.releaseLocked(rec, tid, h.Bot, "The dream is done."); err == nil && g != "" {
					gone = append(gone, g)
				}
			}
		}
		if l != nil {
			p := t.Dream.Presentation
			body := p.Body
			if p.Tests != "" {
				body += "\n\nTests:\n\n" + p.Tests
			}
			after = b.finishLocked(l, wire.BotRunDone, "", &wire.BotReport{Title: p.Title, Body: body, Files: p.Files})
		} else {
			b.setTaskLocked(rec.ID, tid, func(t *wire.BotTask) { t.Status, t.Question = wire.BotTaskDone, nil })
		}
		for _, g := range gone {
			after = append(after, func() { b.trash(g) })
		}
		return "", after, nil
	}
	text := "The person sent notes on your presentation. Work them in, test again and present again."
	if notes != "" {
		text += "\n\nTheir notes:\n\n" + notes
	}
	if l == nil {
		return text, nil, nil
	}
	b.setTaskLocked(rec.ID, tid, func(t *wire.BotTask) { t.Status, t.Question = wire.BotTaskWorking, nil })
	l.file.Approval, l.file.Expires, l.file.Park = "", nil, nil
	if l.file.Status == wire.BotRunParked {
		l.file.Status = wire.BotRunRunning
		b.saveRun(l.file)
		b.saveLiveLocked()
		return "", []func(){func() { b.prompt(l, text) }}, nil
	}
	if l.parking {
		l.resume = text
		b.saveRun(l.file)
		return "", nil, nil
	}
	l.file.Pending = append(l.file.Pending, text)
	b.saveRun(l.file)
	return "", nil, nil
}

// presentAnswer is a presentation answered from the Inbox card: the first
// choice accepts, any other answer sends notes without words.
func presentAnswer(verdict string) string {
	if n, ok := approve.ChoiceOf(verdict); ok && n == 1 {
		return wire.BotDreamAccepted
	}
	return wire.BotDreamNotes
}

// DreamResume starts the manager again on a dream whose run ended.
func (b *Bots) DreamResume(ctx context.Context, ref wire.BotTaskRef) (wire.BotRun, error) {
	rec, err := b.load(ref.ID)
	if err != nil {
		return wire.BotRun{}, err
	}
	t, ok := b.task(rec.ID, ref.Task)
	if !ok || t.Kind != "dream" || t.Dream == nil {
		return wire.BotRun{}, wire.NewError(wire.CodeNotFound, "That bot has no such dream.")
	}
	if t.Dream.Done != nil {
		return wire.BotRun{}, invalid("This dream is done.")
	}
	if rec.Paused {
		return wire.BotRun{}, wire.NewError(wire.CodeBusy, rec.Name+" is paused; resume it first.")
	}
	b.mu.Lock()
	busy := b.liveByTaskLocked(rec.ID, ref.Task) != nil
	b.mu.Unlock()
	if busy {
		return wire.BotRun{}, wire.NewError(wire.CodeBusy, "The dream's run is still going.")
	}
	text := ""
	if t.Dream.Phase == wire.BotDreamPresenting {
		text = "Your presentation was not answered in time. Present it again when you are ready."
	}
	return b.start(ctx, startSpec{bot: rec.ID, trigger: wire.BotTriggerDream, task: t.ID, origin: wire.BotOriginDream, payload: text})
}

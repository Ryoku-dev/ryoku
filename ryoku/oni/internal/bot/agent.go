package bot

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"ryoku/oni/internal/approve"
	"ryoku/oni/wire"
)

// AgentUsage is every `ryoni bot` verb a bot's run uses.
const AgentUsage = "bot report [--title T] [--quiet] [--file PATH]... -- <text> | ask --option A --option B [--recommended N] [--task ID] -- <question> | task list | task add --title T [--done-means D] [-- brief] | task set <id> --expected-version N [--status S] [--waiting-on X --wakes Y] [-- note] | remember -- <fact> | forget -- <words> | propose schedule|bot -- <JSON> | handoff <helper> [--title T] -- <task> | dream [--phase P] [--summary S] [-- brief] | hire <name|helper> --why W [--title T] [-- instructions] | release <hire> [--why W] | present --title T [--tests T] [--file F]... [--source S]... -- <what was built>"

// questionRunes bounds a question.
const questionRunes = 300

// agentArgs are a verb's flags (repeatable ones in order), words and text.
type agentArgs struct {
	flags map[string][]string
	words []string
	text  string
}

func (a agentArgs) one(name string) string {
	if v := a.flags[name]; len(v) > 0 {
		return v[len(v)-1]
	}
	return ""
}

func agentUsage(problem string) error {
	return wire.NewError(wire.CodeInvalid, problem+" Usage: ryoni "+AgentUsage)
}

// parseAgent reads --name value, --name=value and the bare switches named
// in bools.
func parseAgent(args []string, text string, names, bools []string) (agentArgs, error) {
	a := agentArgs{flags: map[string][]string{}, text: strings.TrimSpace(text)}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "--") {
			a.words = append(a.words, arg)
			continue
		}
		name, value, has := strings.Cut(arg[2:], "=")
		switch {
		case slices.Contains(bools, name):
			if has {
				return a, agentUsage(fmt.Sprintf("--%s takes no value.", name))
			}
			a.flags[name] = append(a.flags[name], "true")
		case slices.Contains(names, name):
			if !has {
				if i+1 >= len(args) {
					return a, agentUsage(fmt.Sprintf("--%s needs a value.", name))
				}
				i++
				value = args[i]
			}
			a.flags[name] = append(a.flags[name], value)
		default:
			return a, agentUsage(fmt.Sprintf("%q is not an option of this verb.", arg))
		}
	}
	return a, nil
}

// Agent serves `ryoni bot <verb>` from a bot's harness: only a chat of
// that bot reaches it, and only its running run may report, ask or hand
// off. Nothing here widens what the bot may reach.
func (b *Bots) Agent(ctx context.Context, who wire.Requester, args wire.BotAgentArgs) (wire.BotAgentResult, error) {
	chatID, bot := b.o.Chats.ChatOfSession(who.Session)
	if bot == "" || (who.Bot != "" && who.Bot != bot) {
		return wire.BotAgentResult{}, wire.NewError(wire.CodeDenied, "Only a bot's own harness can use `ryoni bot`.")
	}
	rec, err := b.load(bot)
	if err != nil {
		return wire.BotAgentResult{}, err
	}
	b.mu.Lock()
	l := b.liveByChat(chatID)
	b.mu.Unlock()
	run := ""
	if l != nil {
		run = l.file.ID
	}
	needRun := func() error {
		if l == nil {
			return wire.NewError(wire.CodeDenied, "Only a run can do this; here the person is in the chat, so answer them here.")
		}
		return nil
	}
	switch args.Verb {
	case "report":
		a, err := parseAgent(args.Args, args.Text, []string{"title", "file"}, []string{"quiet"})
		if err != nil {
			return wire.BotAgentResult{}, err
		}
		if err := needRun(); err != nil {
			return wire.BotAgentResult{}, err
		}
		quiet := a.one("quiet") != ""
		if a.text == "" && !quiet {
			return wire.BotAgentResult{}, agentUsage("Say what you did after --.")
		}
		if len(a.words) != 0 {
			return wire.BotAgentResult{}, agentUsage("report takes its text after --.")
		}
		title := oneLine(a.one("title"), 200)
		if title == "" {
			title = firstLine(a.text)
		}
		if title == "" {
			title = "Nothing changed"
		}
		r := &wire.BotReport{Title: title, Body: a.text, Files: a.flags["file"], Quiet: quiet}
		b.mu.Lock()
		l.report = r
		b.mu.Unlock()
		return wire.BotAgentResult{OK: true, Next: "Reported. End your turn now."}, nil
	case "ask":
		return b.agentAsk(rec, l, args, needRun)
	case "task":
		return b.agentTask(rec, run, args)
	case "remember", "forget":
		a, err := parseAgent(args.Args, args.Text, nil, nil)
		if err != nil {
			return wire.BotAgentResult{}, err
		}
		text := strings.TrimSpace(strings.Join(append(a.words, a.text), " "))
		if args.Verb == "remember" {
			err = b.remember(rec.ID, run, text, byBot)
		} else {
			err = b.forget(rec.ID, run, text, byBot)
		}
		if err != nil {
			return wire.BotAgentResult{}, err
		}
		b.changed(rec.ID)
		return wire.BotAgentResult{OK: true}, nil
	case "propose":
		return b.agentPropose(rec, run, args)
	case "handoff":
		if err := needRun(); err != nil {
			return wire.BotAgentResult{}, err
		}
		res, err := b.agentHandoff(ctx, rec, l, args)
		if err == nil {
			b.mu.Lock()
			l.nudges = 0
			b.mu.Unlock()
		}
		return res, err
	case "dream", "hire", "release", "present":
		return b.agentDream(ctx, rec, l, args)
	}
	return wire.BotAgentResult{}, agentUsage(fmt.Sprintf("%q is not a bot verb.", args.Verb))
}

// agentAsk parks the run on a question with two to six options and ends
// its turn.
func (b *Bots) agentAsk(rec wire.Bot, l *live, args wire.BotAgentArgs, needRun func() error) (wire.BotAgentResult, error) {
	a, err := parseAgent(args.Args, args.Text, []string{"option", "recommended", "task"}, nil)
	if err != nil {
		return wire.BotAgentResult{}, err
	}
	if err := needRun(); err != nil {
		return wire.BotAgentResult{}, err
	}
	question := oneLine(a.text, questionRunes+1)
	if question == "" || len(a.words) != 0 {
		return wire.BotAgentResult{}, agentUsage("Ask one question after --.")
	}
	if utf8.RuneCountInString(question) > questionRunes {
		return wire.BotAgentResult{}, invalid("A question is one line of at most 300 characters.")
	}
	options := a.flags["option"]
	if err := approve.ValidChoices(options); err != nil {
		return wire.BotAgentResult{}, err
	}
	recommended := 0
	if r := a.one("recommended"); r != "" {
		n, err := strconv.Atoi(r)
		if err != nil || n < 1 || n > len(options) {
			return wire.BotAgentResult{}, invalid("--recommended is the number of one of the options, from 1.")
		}
		recommended = n
	}
	b.mu.Lock()
	if l.parking {
		b.mu.Unlock()
		return wire.BotAgentResult{}, wire.NewError(wire.CodeBusy, "This run already waits for the person; end your turn.")
	}
	if t := a.one("task"); t != "" {
		if _, ok := b.task(rec.ID, t); !ok {
			b.mu.Unlock()
			return wire.BotAgentResult{}, wire.NewError(wire.CodeNotFound, "You have no task "+t+".")
		}
		l.file.Task = t
	}
	var detail []string
	if recommended > 0 {
		detail = []string{"Recommended: " + options[recommended-1]}
	}
	l.parking = true
	l.file.Park = &parked{Kind: parkQuestion, Title: question, Choices: options, Detail: detail, Recommended: recommended}
	chatID := l.file.Chat
	b.mu.Unlock()
	b.spawn(func(context.Context) { b.park(l) })
	b.spawn(func(context.Context) { _, _ = b.o.Chats.Cancel(chatID) })
	return wire.BotAgentResult{OK: true, Next: "Asked. End your turn now; the run goes on here with their answer."}, nil
}

// agentTask lists, adds and changes the bot's own tasks. A bot asks the
// person with `bot ask`, never by setting needs-you itself.
func (b *Bots) agentTask(rec wire.Bot, run string, args wire.BotAgentArgs) (wire.BotAgentResult, error) {
	if len(args.Args) == 0 {
		return wire.BotAgentResult{}, agentUsage("Name a task verb: list, add or set.")
	}
	sub := args.Args[0]
	a, err := parseAgent(args.Args[1:], args.Text, []string{"title", "done-means", "status", "expected-version", "waiting-on", "wakes"}, nil)
	if err != nil {
		return wire.BotAgentResult{}, err
	}
	switch sub {
	case "list":
		return wire.BotAgentResult{OK: true, Tasks: b.tasks(rec.ID)}, nil
	case "add":
		b.mu.Lock()
		t, err := b.newTask(rec.ID, wire.BotTask{Title: a.one("title"), DoneMeans: a.one("done-means"), Brief: a.text, Origin: wire.BotOriginBot})
		b.mu.Unlock()
		if err != nil {
			return wire.BotAgentResult{}, err
		}
		b.changed(rec.ID)
		return wire.BotAgentResult{OK: true, Task: &t}, nil
	case "set":
		if len(a.words) != 1 {
			return wire.BotAgentResult{}, agentUsage("Name one task.")
		}
		version, err := strconv.Atoi(a.one("expected-version"))
		if err != nil || version < 1 {
			return wire.BotAgentResult{}, agentUsage("Give the --expected-version you read.")
		}
		status := a.one("status")
		if status == wire.BotTaskNeedsYou {
			return wire.BotAgentResult{}, invalid("To wait on the person, use `ryoni bot ask` and end your turn.")
		}
		if status != "" && !slices.Contains(taskStatuses, status) {
			return wire.BotAgentResult{}, invalid("A task is ready, working, waiting, done, blocked or stopped.")
		}
		on, wakes := a.one("waiting-on"), a.one("wakes")
		if status == wire.BotTaskWaiting && (strings.TrimSpace(on) == "" || strings.TrimSpace(wakes) == "") {
			return wire.BotAgentResult{}, invalid("A waiting task names what it waits on (--waiting-on) and what will wake it (--wakes).")
		}
		b.mu.Lock()
		t, err := b.editTask(rec.ID, a.words[0], version, func(t *wire.BotTask) error {
			if status != "" {
				t.Status = status
				t.Waiting = nil
				if status == wire.BotTaskWaiting {
					t.Waiting = &wire.BotWaiting{On: oneLine(on, 200), Wakes: oneLine(wakes, 200)}
				}
			}
			if title := a.one("title"); title != "" {
				t.Title = oneLine(title, titleRunes)
			}
			note(t, "bot", a.text, b.now())
			return nil
		})
		b.mu.Unlock()
		if err != nil {
			return wire.BotAgentResult{}, err
		}
		b.changed(rec.ID)
		return wire.BotAgentResult{OK: true, Task: &t}, nil
	}
	return wire.BotAgentResult{}, agentUsage(fmt.Sprintf("%q is not a task verb.", sub))
}

// decodeStrict reads one JSON object with no unknown fields.
func decodeStrict(text string, v any) error {
	dec := json.NewDecoder(bytes.NewReader([]byte(text)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if dec.Decode(new(any)) != io.EOF {
		return fmt.Errorf("more than one object")
	}
	return nil
}

// agentPropose makes a proposal card: the person decides; nothing is made.
func (b *Bots) agentPropose(rec wire.Bot, run string, args wire.BotAgentArgs) (wire.BotAgentResult, error) {
	a, err := parseAgent(args.Args, args.Text, nil, nil)
	if err != nil {
		return wire.BotAgentResult{}, err
	}
	if len(a.words) != 1 || a.text == "" {
		return wire.BotAgentResult{}, agentUsage("Propose a schedule or a bot, as JSON after --.")
	}
	card := wire.BotCard{Bot: rec.ID, Name: rec.Name, Kind: wire.BotCardProposal, Run: run}
	switch a.words[0] {
	case "schedule":
		var s wire.BotSchedule
		if err := decodeStrict(a.text, &s); err != nil {
			return wire.BotAgentResult{}, invalid("The schedule is not one JSON object Oni reads: " + err.Error())
		}
		s.ID, s.Enabled, s.Failures, s.QuietStreak, s.LastRun, s.LastStatus, s.Queued, s.ReportHash = "", false, 0, 0, "", "", nil, ""
		if err := checkSchedule(&s); err != nil {
			return wire.BotAgentResult{}, err
		}
		card.Title = rec.Name + " proposes a schedule: " + s.Title
		card.Body = s.Sentence + "\n\n" + s.Brief
		card.Proposal = &wire.BotProposal{Kind: "schedule", Schedule: &s}
	case "bot":
		var nb wire.BotCreateArgs
		if err := decodeStrict(a.text, &nb); err != nil {
			return wire.BotAgentResult{}, invalid("The bot is not one JSON object Oni reads: " + err.Error())
		}
		if nb.Name = oneLine(nb.Name, nameRunes); nb.Name == "" {
			return wire.BotAgentResult{}, invalid("Name the bot you propose.")
		}
		if len(nb.Soul) > soulBytes {
			return wire.BotAgentResult{}, invalid("SOUL.md is longer than 64 KiB.")
		}
		card.Title = rec.Name + " proposes a bot: " + nb.Name
		card.Body = nb.Soul
		card.Proposal = &wire.BotProposal{Kind: "bot", Bot: &nb}
	default:
		return wire.BotAgentResult{}, agentUsage("A bot proposes a schedule or a bot.")
	}
	b.mu.Lock()
	card = b.cardLocked(card)
	b.mu.Unlock()
	if rec.Notify != wire.BotNotifyNone {
		b.notify(rec, "info", card.Title, "Open it in the Inbox to review.")
	}
	b.changed(rec.ID)
	return wire.BotAgentResult{OK: true, Card: &card, Next: "Proposed. The person decides; nothing is made until they accept it."}, nil
}

// agentHandoff hands a task to one of the bot's helpers and starts the
// helper's run; the bot's own task waits on it. Hand-offs carry a hop
// count, so bots cannot pass work back and forth without end.
func (b *Bots) agentHandoff(ctx context.Context, rec wire.Bot, l *live, args wire.BotAgentArgs) (wire.BotAgentResult, error) {
	a, err := parseAgent(args.Args, args.Text, []string{"title"}, nil)
	if err != nil {
		return wire.BotAgentResult{}, err
	}
	if len(a.words) != 1 || a.text == "" {
		return wire.BotAgentResult{}, agentUsage("Name one helper and give the task after --.")
	}
	helper := a.words[0]
	if !slices.Contains(rec.Helpers, helper) {
		return wire.BotAgentResult{}, wire.NewError(wire.CodeDenied, helper+" is not one of your helpers.")
	}
	hrec, err := b.load(helper)
	if err != nil {
		return wire.BotAgentResult{}, wire.NewError(wire.CodeNotFound, "Your helper "+helper+" no longer exists.")
	}
	if hrec.Paused {
		return wire.BotAgentResult{}, wire.NewError(wire.CodeBusy, hrec.Name+" is paused.")
	}
	b.mu.Lock()
	task := l.file.Task
	b.mu.Unlock()
	parent, _ := b.task(rec.ID, task)
	if parent.Hops+1 >= wire.BotHandoffHops {
		return wire.BotAgentResult{}, wire.NewError(wire.CodeDenied, "This task was already handed on too many times; finish it or report.")
	}
	if len(a.text) > briefBytes {
		return wire.BotAgentResult{}, invalid("The task is longer than 16 KiB.")
	}
	title := oneLine(a.one("title"), titleRunes)
	if title == "" {
		title = oneLine(a.text, 80)
	}
	// the task waits before the helper starts, so a quick report finds it
	// waiting; a dream stays working, its run waiting for every hire
	b.mu.Lock()
	b.setTaskLocked(rec.ID, task, func(t *wire.BotTask) {
		if t.Kind != "dream" {
			t.Status, t.Waiting = wire.BotTaskWaiting, &wire.BotWaiting{On: helper, Wakes: hrec.Name + "'s report"}
		}
		note(t, "bot", "Handed to "+hrec.Name+": "+title, b.now())
	})
	b.mu.Unlock()
	run, err := b.start(ctx, startSpec{
		bot: helper, trigger: wire.BotTriggerHandoff, title: title, brief: a.text,
		origin: wire.BotOriginHelper, parent: rec.ID + "/" + task, hops: parent.Hops + 1,
	})
	if err == nil && run.Status != wire.BotRunRunning && run.Status != wire.BotRunQueued && run.Status != wire.BotRunDone {
		err = wire.NewError(wire.CodeUnavailable, hrec.Name+" could not start: "+run.Reason)
	}
	if err != nil {
		b.mu.Lock()
		b.setTaskLocked(rec.ID, task, func(t *wire.BotTask) {
			if t.Status == wire.BotTaskWaiting && t.Waiting != nil && t.Waiting.On == helper {
				t.Status, t.Waiting = wire.BotTaskWorking, nil
			}
		})
		b.mu.Unlock()
		return wire.BotAgentResult{}, err
	}
	b.changed(rec.ID)
	return wire.BotAgentResult{OK: true, Run: &run, Next: hrec.Name + " is on it; its report comes to this task."}, nil
}

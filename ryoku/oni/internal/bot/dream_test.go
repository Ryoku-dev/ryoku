package bot

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"ryoku/oni/wire"
)

// dreamAgent calls one of the manager's verbs from its run's session.
func (f *fixture) dreamAgent(sess, verb string, args []string, text string) (wire.BotAgentResult, error) {
	return f.bots.Agent(context.Background(), wire.Requester{Session: sess}, wire.BotAgentArgs{Verb: verb, Args: args, Text: text})
}

func (f *fixture) startDream(statement string, tokens int64) wire.BotDreamResult {
	f.t.Helper()
	res, err := f.bots.DreamCreate(context.Background(), wire.BotDreamCreateArgs{Statement: statement, Harness: "stub", MonthTokens: tokens})
	if err != nil {
		f.t.Fatal(err)
	}
	return res
}

// A dream's manager hires a new helper that works only in the dream's
// folder, hands it work, waits with its harness stopped while the helper
// works, and goes on with the helper's report; a manager that stops making
// progress ends blocked.
func TestDreamHiresWaitsAndGoesOn(t *testing.T) {
	f := newFixture(t)
	d := f.startDream("hold till go: a small site for the bakery", 0)
	mgr, task, run := d.Bot, d.Task, d.Run
	folder := task.Dream.Folder
	if !mgr.Manager || mgr.Mode != wire.ChatModeAuto || len(mgr.Folders) != 1 || mgr.Folders[0] != (wire.BotFolder{Path: folder, Write: true}) {
		t.Fatalf("manager = %+v", mgr)
	}
	if info, err := os.Stat(folder); err != nil || !info.IsDir() || !strings.HasPrefix(folder, f.home) {
		t.Fatalf("dream folder %s: %v", folder, err)
	}
	if task.Kind != "dream" || task.Dream.Phase != wire.BotDreamInterviewing || run.Trigger != wire.BotTriggerDream || run.Status != wire.BotRunRunning {
		t.Fatalf("task %+v, run %+v", task, run)
	}
	sess := f.waitSession(run.Chat)
	if res, err := f.dreamAgent(sess, "dream", []string{"--phase", "designing", "--summary", "Sketching the pages"}, ""); err != nil || res.Task.Dream.Phase != wire.BotDreamDesigning {
		t.Fatalf("phase = %+v, %v", res, err)
	}
	if _, err := f.dreamAgent(sess, "dream", []string{"--phase", "done"}, ""); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("a manager ending its own dream = %v", err)
	}
	if _, err := f.dreamAgent(sess, "hire", []string{"Painter", "--title", "Illustrator"}, "Draw what you are handed."); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("a hire without a reason = %v", err)
	}
	res, err := f.dreamAgent(sess, "hire", []string{"Painter", "--why", "the pages need drawings", "--title", "Illustrator"}, "Draw what you are handed.")
	if err != nil {
		t.Fatal(err)
	}
	hires := res.Task.Dream.Hires
	if len(hires) != 1 || !hires[0].New || hires[0].Why != "the pages need drawings" {
		t.Fatalf("hires = %+v", hires)
	}
	painter, err := f.bots.load(hires[0].Bot)
	if err != nil || painter.HiredBy != mgr.ID || len(painter.Folders) != 1 || painter.Folders[0] != (wire.BotFolder{Path: folder, Write: true}) || painter.Harness != "stub" {
		t.Fatalf("hired bot = %+v, %v", painter, err)
	}
	if cur, _ := f.bots.load(mgr.ID); !slices.Contains(cur.Helpers, painter.ID) {
		t.Fatalf("the hire is not the manager's helper: %v", cur.Helpers)
	}
	if !strings.Contains(f.bots.preamble(painter), "hired for a dream") {
		t.Fatal("the hire's preamble does not say it was hired")
	}
	if _, err := f.dreamAgent(sess, "handoff", []string{painter.ID, "--title", "Paint the front page"}, "slow: paint the front page."); err != nil {
		t.Fatal(err)
	}
	prun := f.waitRun(painter.ID, status(wire.BotRunRunning))
	if _, err := f.dreamAgent(sess, "release", []string{painter.ID, "--why", "done"}, ""); wire.CodeOf(err) != wire.CodeBusy {
		t.Fatalf("release of a hire at work = %v", err)
	}
	if tk, _ := f.bots.task(mgr.ID, task.ID); tk.Status != wire.BotTaskWorking {
		t.Fatalf("the dream after a handoff = %+v", tk)
	}
	f.waitSession(prun.Chat)
	f.release()
	f.waitFor("the manager to wait for its hire", func() bool {
		rf, ok := f.bots.readRun(mgr.ID, run.ID)
		return ok && rf.Waiting && rf.Status == wire.BotRunRunning && f.host.SessionOf(run.Chat) == ""
	})
	if _, err := f.host.Cancel(prun.Chat); err != nil {
		t.Fatal(err)
	}
	f.waitFor("the manager to hear its hire", func() bool { return strings.Contains(f.prompts(), `Painter finished "Paint the front page": stopped.`) })
	ended := f.waitRun(mgr.ID, status(wire.BotRunBlocked))
	if ended.ID != run.ID || !strings.Contains(ended.Reason, "stopped making progress") {
		t.Fatalf("manager's run = %+v", ended)
	}
	if strings.Count(f.prompts(), "Go on with the dream") != dreamNudges {
		t.Fatalf("nudges in the prompts: %q", f.prompts())
	}
}

// A presentation parks the run on Accept or Send notes; notes resume the
// same chat with them, resuming a run that ended starts the manager
// again, and accepting ends the dream and removes its new hires.
func TestDreamPresentNotesAndAccept(t *testing.T) {
	f := newFixture(t)
	d := f.startDream("hold till go: a poem for the door", 0)
	mgr, task, run := d.Bot, d.Task, d.Run
	sess := f.waitSession(run.Chat)
	res, err := f.dreamAgent(sess, "hire", []string{"Rhymer", "--why", "finds rhymes"}, "Find rhymes.")
	if err != nil {
		t.Fatal(err)
	}
	rhymer := res.Task.Dream.Hires[0].Bot
	if res, err := f.dreamAgent(sess, "release", []string{rhymer, "--why", "no rhymes needed"}, ""); err != nil || res.Task.Dream.Hires[0].Released == nil {
		t.Fatalf("release = %+v, %v", res, err)
	}
	f.waitFor("the released hire to go", func() bool { _, err := f.bots.load(rhymer); return err != nil })
	if cur, _ := f.bots.load(mgr.ID); slices.Contains(cur.Helpers, rhymer) {
		t.Fatal("a released hire is still a helper")
	}
	if _, err := f.dreamAgent(sess, "present", []string{"--title", "The poem", "--file", "poem.md"}, "Four lines on the door."); err != nil {
		t.Fatal(err)
	}
	f.waitRun(mgr.ID, status(wire.BotRunParked))
	a := f.waitApproval()
	if !slices.Equal(a.Choices, presentChoices) || !strings.Contains(a.Title, "The poem") {
		t.Fatalf("approval = %+v", a)
	}
	if tk, _ := f.bots.task(mgr.ID, task.ID); tk.Dream.Phase != wire.BotDreamPresenting || tk.Dream.Rounds != 1 || tk.Status != wire.BotTaskNeedsYou {
		t.Fatalf("dream while presenting = %+v", tk)
	}
	if _, err := f.bots.DreamAnswer(context.Background(), wire.BotDreamAnswerArgs{ID: mgr.ID, Task: task.ID, Verdict: "maybe"}); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("an answer that is neither = %v", err)
	}
	tk, err := f.bots.DreamAnswer(context.Background(), wire.BotDreamAnswerArgs{ID: mgr.ID, Task: task.ID, Verdict: wire.BotDreamNotes, Note: "Make it rhyme."})
	if err != nil || tk.Dream.Phase != wire.BotDreamBuilding || tk.Dream.Presentation.Verdict != wire.BotDreamNotes {
		t.Fatalf("notes = %+v, %v", tk, err)
	}
	f.waitFor("the notes in the same chat", func() bool { return strings.Contains(f.prompts(), "Their notes:\n\nMake it rhyme.") })
	if len(f.broker.Pending()) != 0 {
		t.Fatalf("the presentation card is still open: %+v", f.broker.Pending())
	}
	blocked := f.waitRun(mgr.ID, status(wire.BotRunBlocked))
	if blocked.ID != run.ID {
		t.Fatalf("the notes started another run: %+v", blocked)
	}

	again, err := f.bots.DreamResume(context.Background(), wire.BotTaskRef{ID: mgr.ID, Task: task.ID})
	if err != nil || again.ID == run.ID {
		t.Fatalf("resume = %+v, %v", again, err)
	}
	sess = f.waitSession(again.Chat)
	res, err = f.dreamAgent(sess, "hire", []string{"Reader", "--why", "reads it aloud"}, "Read the poem aloud.")
	if err != nil {
		t.Fatal(err)
	}
	reader := res.Task.Dream.Hires[1].Bot
	if _, err := f.dreamAgent(sess, "present", []string{"--title", "The rhyming poem"}, "Four lines that rhyme."); err != nil {
		t.Fatal(err)
	}
	a = f.waitApproval()
	if err := f.broker.Answer(a.ID, wire.VerdictChoice+"1"); err != nil {
		t.Fatal(err)
	}
	done := f.waitRun(mgr.ID, status(wire.BotRunDone))
	if done.ID != again.ID || done.Report == nil || done.Report.Title != "The rhyming poem" {
		t.Fatalf("accepted run = %+v", done)
	}
	tk, _ = f.bots.task(mgr.ID, task.ID)
	if tk.Status != wire.BotTaskDone || tk.Dream.Phase != wire.BotDreamDone || tk.Dream.Done == nil || tk.Dream.Presentation.Verdict != wire.BotDreamAccepted {
		t.Fatalf("accepted dream = %+v", tk)
	}
	f.waitFor("the dream's hires to go", func() bool { _, err := f.bots.load(reader); return err != nil })
	if _, err := f.bots.DreamResume(context.Background(), wire.BotTaskRef{ID: mgr.ID, Task: task.ID}); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("resume of a done dream = %v", err)
	}
	if cards := f.cards(wire.BotCardReport); len(cards) != 1 || cards[0].Run != again.ID {
		t.Fatalf("report cards = %+v", cards)
	}
}

// The dream's budget holds its manager and its hires together; only a
// manager uses the dream verbs.
func TestDreamBudgetAndVerbs(t *testing.T) {
	f := newFixture(t)
	d := f.startDream("a quick wish", 10)
	ended := f.waitRun(d.Bot.ID, status(wire.BotRunBlocked))
	if ended.Reason != "The dream used its 10 tokens for this month." {
		t.Fatalf("over budget = %+v", ended)
	}
	again, err := f.bots.DreamResume(context.Background(), wire.BotTaskRef{ID: d.Bot.ID, Task: d.Task.ID})
	if err != nil || again.Status != wire.BotRunBlocked || again.Reason != ended.Reason {
		t.Fatalf("resume over budget = %+v, %v", again, err)
	}
	plain := f.bot("Plain")
	run, err := f.bots.Run(context.Background(), wire.BotRunArgs{ID: plain.ID, Text: "slow chores"})
	if err != nil {
		t.Fatal(err)
	}
	sess := f.waitSession(run.Chat)
	if _, err := f.dreamAgent(sess, "hire", []string{"X", "--why", "y"}, "z"); wire.CodeOf(err) != wire.CodeDenied {
		t.Fatalf("a bot that manages nothing hiring = %v", err)
	}
	_, _ = f.host.Cancel(run.Chat)
	if _, err := f.bots.DreamCreate(context.Background(), wire.BotDreamCreateArgs{Statement: " ", Harness: "stub"}); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("an empty dream = %v", err)
	}
}

package bot

import (
	"context"
	"strings"
	"testing"

	"ryoku/oni/wire"
)

// agentIn starts a slow run of a new bot and returns the bot, the run and
// who its harness is.
func agentIn(t *testing.T, f *fixture, name string) (wire.Bot, wire.BotRun, wire.Requester) {
	t.Helper()
	rec := f.bot(name)
	run, err := f.bots.Run(context.Background(), wire.BotRunArgs{ID: rec.ID, Text: "slow chores"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = f.host.Cancel(run.Chat) })
	return rec, run, wire.Requester{Session: f.waitSession(run.Chat)}
}

func call(t *testing.T, f *fixture, who wire.Requester, verb, text string, args ...string) (wire.BotAgentResult, error) {
	t.Helper()
	return f.bots.Agent(context.Background(), who, wire.BotAgentArgs{Verb: verb, Args: args, Text: text})
}

// Only a bot's own harness reaches its verbs.
func TestAgentVerbsNeedTheBotsSession(t *testing.T) {
	f := newFixture(t)
	if _, err := call(t, f, wire.Requester{Session: "nope"}, "task", "", "list"); wire.CodeOf(err) != wire.CodeDenied {
		t.Fatalf("a session of no bot: %v", err)
	}
	rec, _, who := agentIn(t, f, "Own")
	other := f.bot("Other")
	if _, err := call(t, f, wire.Requester{Session: who.Session, Bot: other.ID}, "task", "", "list"); wire.CodeOf(err) != wire.CodeDenied {
		t.Fatalf("another bot's name on the session: %v", err)
	}
	if _, err := call(t, f, who, "fly", ""); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("an unknown verb: %v", err)
	}
	if res, err := call(t, f, who, "task", "", "list"); err != nil || len(res.Tasks) != 1 {
		t.Fatalf("task list = %+v, %v", res, err)
	}
	_ = rec
}

// A bot keeps its tasks with an optimistic version; it waits on the
// person only by asking.
func TestAgentTasks(t *testing.T) {
	f := newFixture(t)
	rec, _, who := agentIn(t, f, "Tasker")
	res, err := call(t, f, who, "task", "Two pages, figures checked.", "add", "--title", "Write the summary", "--done-means", "Sent")
	if err != nil || res.Task == nil || res.Task.Origin != wire.BotOriginBot || res.Task.Version != 1 {
		t.Fatalf("add = %+v, %v", res, err)
	}
	id := res.Task.ID
	if _, err := call(t, f, who, "task", "", "set", id, "--expected-version", "1", "--status", wire.BotTaskNeedsYou); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("needs-you set by the bot: %v", err)
	}
	if _, err := call(t, f, who, "task", "", "set", id, "--expected-version", "1", "--status", wire.BotTaskWaiting); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("waiting without what wakes it: %v", err)
	}
	res, err = call(t, f, who, "task", "CI runs", "set", id, "--expected-version", "1", "--status", wire.BotTaskWaiting, "--waiting-on", "CI", "--wakes", "the next schedule")
	if err != nil || res.Task.Status != wire.BotTaskWaiting || res.Task.Version != 2 || res.Task.Waiting.Wakes != "the next schedule" {
		t.Fatalf("set = %+v, %v", res, err)
	}
	if _, err := call(t, f, who, "task", "", "set", id, "--expected-version", "1", "--status", wire.BotTaskDone); wire.CodeOf(err) != wire.CodeBusy {
		t.Fatalf("a stale version: %v", err)
	}
	if _, err := f.bots.SetTask(wire.BotTaskSetArgs{ID: rec.ID, Task: id, Version: 2, Status: new(wire.BotTaskDone), Note: "Done by hand"}, "you"); err != nil {
		t.Fatal(err)
	}
}

// Memory takes dated facts, never secrets, and forgets by the fact's
// words, with every change listed.
func TestAgentMemory(t *testing.T) {
	f := newFixture(t)
	rec, _, who := agentIn(t, f, "Memo")
	if _, err := call(t, f, who, "remember", "The backup disk is called Atlas."); err != nil {
		t.Fatal(err)
	}
	if _, err := call(t, f, who, "remember", "The deploy uses Atlas too."); err != nil {
		t.Fatal(err)
	}
	if _, err := call(t, f, who, "remember", "api_key=sk-abcdefghijklmnop1234"); wire.CodeOf(err) != wire.CodeDenied {
		t.Fatalf("a secret remembered: %v", err)
	}
	mem := readText(f.bots.file(rec.ID, fileMemory))
	lines := strings.Split(strings.TrimSpace(mem), "\n")
	if len(lines) != 2 || !strings.HasPrefix(lines[0], "- 2026-12-07 The deploy") {
		t.Fatalf("memory = %q", mem)
	}
	if _, err := call(t, f, who, "forget", "Atlas"); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("an ambiguous forget: %v", err)
	}
	if _, err := call(t, f, who, "forget", "The backup disk is called Atlas."); err != nil {
		t.Fatal(err)
	}
	d, _ := f.bots.Get(rec.ID)
	if strings.Contains(d.Memory, "backup disk") || len(d.History) != 3 || d.History[0].Kind != "forgot" {
		t.Fatalf("memory after forget = %q, history %+v", d.Memory, d.History)
	}
	if !strings.Contains(f.bots.preamble(d.Bot), "The deploy uses Atlas too.") {
		t.Fatal("the preamble lacks the memory")
	}
}

// A run cannot make schedules or bots; it proposes them, and only the
// person's accept makes them, switched off or paused.
func TestAgentProposals(t *testing.T) {
	f := newFixture(t)
	rec, _, who := agentIn(t, f, "Proposer")
	if _, err := call(t, f, who, "propose", `{"title":"Fast","brief":"x","when":{"kind":"cron","cron":"* * * * *"}}`, "schedule"); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("a schedule under the floor: %v", err)
	}
	res, err := call(t, f, who, "propose", `{"title":"Weekly tidy","brief":"Tidy the downloads.","when":{"kind":"cron","cron":"0 10 * * 1"},"enabled":true}`, "schedule")
	if err != nil || res.Card == nil || res.Card.Proposal.Schedule.Enabled {
		t.Fatalf("propose = %+v, %v", res, err)
	}
	if d, _ := f.bots.Get(rec.ID); len(d.Schedules) != 0 {
		t.Fatalf("a proposal made a schedule: %+v", d.Schedules)
	}
	card, err := f.bots.Accept(res.Card.ID)
	if err != nil || card.Proposal.Accepted == "" {
		t.Fatalf("accept = %+v, %v", card, err)
	}
	d, _ := f.bots.Get(rec.ID)
	if len(d.Schedules) != 1 || d.Schedules[0].Enabled || d.Schedules[0].Sentence != "Every Monday at 10:00" {
		t.Fatalf("accepted schedule = %+v", d.Schedules)
	}
	if _, err := f.bots.Accept(res.Card.ID); wire.CodeOf(err) != wire.CodeBusy {
		t.Fatalf("a second accept: %v", err)
	}
	res, err = call(t, f, who, "propose", `{"name":"Mail sorter","harness":"stub","soul":"Sorts mail."}`, "bot")
	if err != nil {
		t.Fatal(err)
	}
	card, err = f.bots.Accept(res.Card.ID)
	if err != nil {
		t.Fatal(err)
	}
	made, err := f.bots.Get(card.Proposal.Accepted)
	if err != nil || !made.Paused || made.Soul != "Sorts mail." {
		t.Fatalf("accepted bot = %+v, %v", made, err)
	}
}

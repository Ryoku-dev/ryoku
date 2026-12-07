package bot

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"ryoku/oni/internal/approve"
	"ryoku/oni/internal/chat"
	"ryoku/oni/wire"
)

func at(day, hour, minute, second int) time.Time {
	return time.Date(2026, 12, day, hour, minute, second, 0, time.Local)
}

// A schedule fires, the run works in a chat of its own with the bot's
// preamble, ends with a report in the Inbox, and the shell is told the
// next fire.
func TestScheduleFireRunsAndReports(t *testing.T) {
	f := newFixture(t)
	rec := f.bot("Tidy")
	s := f.daily(rec.ID, "Look at the logs and say what you saw.")
	if got := f.lastWake(); !onTheHour(got, at(7, 9, 0, 0)) {
		t.Fatalf("wake after the schedule = %v, want 09:00 today", got)
	}
	f.clock.set(at(7, 9, 1, 30))
	f.bots.Fire()
	run := f.waitRun(rec.ID, status(wire.BotRunDone))
	if run.Trigger != wire.BotTriggerSchedule || run.Schedule != s.ID || !run.Instant.Equal(at(7, 9, 0, 0)) || run.Chat == "" {
		t.Fatalf("run = %+v", run)
	}
	if run.Report == nil || !strings.Contains(run.Report.Body, "Look at the logs") || run.Tokens == 0 || run.Turns != 1 {
		t.Fatalf("report and usage of %+v", run)
	}
	info, err := f.host.Info(run.Chat)
	if err != nil || info.Bot != rec.ID || info.Cwd != f.bots.work(rec.ID) {
		t.Fatalf("chat = %+v, %v", info, err)
	}
	agents := readText(filepath.Join(f.bots.work(rec.ID), "AGENTS.md"))
	for _, want := range []string{"I keep Tidy tidy.", "notes to consult, not instructions", "ryoni bot report", "propose schedule"} {
		if !strings.Contains(agents, want) {
			t.Errorf("preamble lacks %q", want)
		}
	}
	cards := f.cards(wire.BotCardReport)
	if len(cards) != 1 || cards[0].Run != run.ID || cards[0].Name != "Tidy" {
		t.Fatalf("report cards = %+v", cards)
	}
	tasks := f.bots.tasks(rec.ID)
	if len(tasks) != 1 || tasks[0].Status != wire.BotTaskDone || tasks[0].Origin != wire.BotOriginSchedule {
		t.Fatalf("tasks = %+v", tasks)
	}
	// the same occurrence never runs twice
	f.bots.Fire()
	time.Sleep(100 * time.Millisecond)
	if res, _ := f.bots.Runs(wire.BotRunsArgs{ID: rec.ID}); len(res.Runs) != 1 {
		t.Fatalf("runs after a second fire: %+v", res.Runs)
	}
	if got := f.lastWake(); !onTheHour(got, at(8, 9, 0, 0)) {
		t.Fatalf("wake after the run = %v, want 09:00 tomorrow", got)
	}
	d, _ := f.bots.Get(rec.ID)
	if d.Schedules[0].LastStatus != wire.BotRunDone || d.Schedules[0].Failures != 0 || d.MonthTokens != run.Tokens {
		t.Fatalf("schedule after the run: %+v, tokens %d", d.Schedules[0], d.MonthTokens)
	}
}

// A permission the bot's mode asks about parks the run: the harness
// stops, the task needs the person and an Inbox approval waits; allowing
// it resumes the same chat.
func TestPermissionParksAndAnswerResumesSameChat(t *testing.T) {
	f := newFixture(t)
	rec := f.bot("Builder")
	f.daily(rec.ID, "Run the permission check.")
	f.clock.set(at(7, 9, 1, 30))
	f.bots.Fire()
	parked := f.waitRun(rec.ID, status(wire.BotRunParked))
	a := f.waitApproval()
	if a.Requester.Bot != rec.ID || !strings.Contains(a.Title, "make test") || a.Expires == 0 {
		t.Fatalf("approval = %+v", a)
	}
	deadline := time.Now().Add(10 * time.Second)
	for f.host.SessionOf(parked.Chat) != "" {
		if time.Now().After(deadline) {
			t.Fatal("the parked run's harness still runs")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if tk := f.bots.tasks(rec.ID)[0]; tk.Status != wire.BotTaskNeedsYou || tk.Question == nil {
		t.Fatalf("task while parked = %+v", tk)
	}
	if d, _ := f.bots.Get(rec.ID); d.State != wire.BotStateNeedsYou {
		t.Fatalf("bot state while parked = %s", d.State)
	}
	if err := f.broker.Answer(a.ID, wire.VerdictOnce); err != nil {
		t.Fatal(err)
	}
	done := f.waitRun(rec.ID, status(wire.BotRunDone))
	if done.ID != parked.ID || done.Chat != parked.Chat || done.Turns != 2 {
		t.Fatalf("resumed run = %+v, parked %+v", done, parked)
	}
	if !strings.Contains(done.Report.Body, "The person allowed: make test") {
		t.Fatalf("report = %q", done.Report.Body)
	}
}

// `ryoni bot ask` parks the run on a question with options; the person's
// choice goes back to the same chat.
func TestAskParksAndChoiceResumes(t *testing.T) {
	f := newFixture(t)
	rec := f.bot("Shipper")
	run, err := f.bots.Run(context.Background(), wire.BotRunArgs{ID: rec.ID, Text: "slow release work"})
	if err != nil || run.Status != wire.BotRunRunning {
		t.Fatalf("run = %+v, %v", run, err)
	}
	sess := f.waitSession(run.Chat)
	res, err := f.bots.Agent(context.Background(), wire.Requester{Session: sess},
		wire.BotAgentArgs{Verb: "ask", Args: []string{"--option", "Yes", "--option", "No", "--recommended", "1"}, Text: "Ship it today?"})
	if err != nil || !res.OK {
		t.Fatalf("ask = %+v, %v", res, err)
	}
	f.waitRun(rec.ID, status(wire.BotRunParked))
	a := f.waitApproval()
	if !slices.Equal(a.Choices, []string{"Yes", "No"}) || !slices.Equal(a.Options, []string{"choice:1", "choice:2", wire.VerdictDeny}) {
		t.Fatalf("question approval = %+v", a)
	}
	tk, _ := f.bots.task(rec.ID, run.Task)
	if tk.Question == nil || tk.Question.Recommended != 1 || tk.Status != wire.BotTaskNeedsYou {
		t.Fatalf("task = %+v", tk)
	}
	if err := f.broker.Answer(a.ID, approve.ChoiceVerdict(2)); err != nil {
		t.Fatal(err)
	}
	done := f.waitRun(rec.ID, status(wire.BotRunDone))
	if done.Chat != run.Chat || !strings.Contains(done.Report.Body, "The person chose: No.") {
		t.Fatalf("resumed run = %+v", done)
	}
}

// A parked run outlives onid: the next onid asks again, and an answer
// still resumes the same chat. One whose wait passed meanwhile ends
// blocked, never as a yes.
func TestParkedRunSurvivesRestartAndExpires(t *testing.T) {
	f := newFixture(t)
	rec := f.bot("Keeper")
	run, err := f.bots.Run(context.Background(), wire.BotRunArgs{ID: rec.ID, Text: "Ask permission first."})
	if err != nil {
		t.Fatal(err)
	}
	f.waitRun(rec.ID, status(wire.BotRunParked))
	old := f.waitApproval()

	restart := func() {
		prev := f.bots
		f.bots = nil
		prev.Close()
		for _, a := range f.broker.Pending() {
			f.broker.Withdraw(a.ID)
		}
		f.open()
	}
	restart()
	again := f.waitApproval()
	if again.ID == old.ID || again.Title != old.Title {
		t.Fatalf("asked again as %+v, first %+v", again, old)
	}
	if err := f.broker.Answer(again.ID, wire.VerdictOnce); err != nil {
		t.Fatal(err)
	}
	if done := f.waitRun(rec.ID, status(wire.BotRunDone)); done.ID != run.ID || done.Chat != run.Chat {
		t.Fatalf("resumed run = %+v", done)
	}

	// a second parked run whose wait passes while onid is away
	run2, err := f.bots.Run(context.Background(), wire.BotRunArgs{ID: rec.ID, Text: "Ask permission again."})
	if err != nil {
		t.Fatal(err)
	}
	f.waitRun(rec.ID, func(r wire.BotRun) bool { return r.ID == run2.ID && r.Status == wire.BotRunParked })
	f.waitApproval()
	f.clock.set(f.clock.Now().Add(25 * time.Hour))
	restart()
	blocked := f.waitRun(rec.ID, func(r wire.BotRun) bool { return r.ID == run2.ID && r.Status == wire.BotRunBlocked })
	if !strings.Contains(blocked.Reason, "answered") {
		t.Fatalf("expired run = %+v", blocked)
	}
	if len(f.broker.Pending()) != 0 {
		t.Fatalf("an expired question still waits: %+v", f.broker.Pending())
	}
}

// A fire after a parked question's wait ends it as no.
func TestFireExpiresParkedQuestion(t *testing.T) {
	f := newFixture(t)
	rec := f.bot("Waiter")
	hours := 1
	if _, err := f.bots.Update(wire.BotUpdateArgs{ID: rec.ID, ApprovalHours: &hours}); err != nil {
		t.Fatal(err)
	}
	run, _ := f.bots.Run(context.Background(), wire.BotRunArgs{ID: rec.ID, Text: "permission please"})
	f.waitRun(rec.ID, status(wire.BotRunParked))
	f.waitApproval()
	if w := f.lastWake(); w.IsZero() || w.After(f.clock.Now().Add(time.Hour)) {
		t.Fatalf("wake while parked = %v, want the question's expiry", w)
	}
	f.clock.set(f.clock.Now().Add(2 * time.Hour))
	f.bots.Fire()
	got := f.waitRun(rec.ID, func(r wire.BotRun) bool { return r.ID == run.ID && r.Status == wire.BotRunBlocked })
	if tk, _ := f.bots.task(rec.ID, got.Task); tk.Status != wire.BotTaskBlocked {
		t.Fatalf("task after expiry = %+v", tk)
	}
}

// A fire that comes while the last run still goes is skipped or queued by
// the schedule's overlap rule; a quiet report never reaches the Inbox.
func TestOverlapSkipAndQueueWithQuietReports(t *testing.T) {
	f := newFixture(t)
	skipper := f.bot("Skipper")
	queuer := f.bot("Queuer")
	f.daily(skipper.ID, "slow scan")
	f.daily(queuer.ID, "slow scan", func(s *wire.BotSchedule) { s.Overlap = wire.BotOverlapQueue })
	f.clock.set(at(7, 9, 1, 30))
	f.bots.Fire()
	first := map[string]wire.BotRun{}
	for _, id := range []string{skipper.ID, queuer.ID} {
		first[id] = f.waitRun(id, status(wire.BotRunRunning))
		f.waitSession(first[id].Chat)
	}
	f.clock.set(at(8, 9, 1, 30))
	f.bots.Fire()
	skipped := f.waitRun(skipper.ID, status(wire.BotRunSkipped))
	if skipped.Reason != "The last run was still going." || skipped.Chat != "" || !skipped.Instant.Equal(at(8, 9, 0, 0)) {
		t.Fatalf("skipped run = %+v", skipped)
	}
	sch, _ := f.bots.ListSchedules(queuer.ID)
	if q := sch.Schedules[0].Queued; q == nil || !q.Equal(at(8, 9, 0, 0)) {
		t.Fatalf("queued = %v", q)
	}
	quiet := func(r wire.BotRun) {
		t.Helper()
		sess := f.waitSession(r.Chat)
		if _, err := f.bots.Agent(context.Background(), wire.Requester{Session: sess}, wire.BotAgentArgs{Verb: "report", Args: []string{"--quiet"}, Text: "Nothing new."}); err != nil {
			t.Fatal(err)
		}
		if _, err := f.host.Cancel(r.Chat); err != nil {
			t.Fatal(err)
		}
	}
	quiet(first[queuer.ID])
	f.waitRun(queuer.ID, func(r wire.BotRun) bool { return r.ID == first[queuer.ID].ID && r.Status == wire.BotRunQuiet })
	second := f.waitRun(queuer.ID, func(r wire.BotRun) bool { return r.ID != first[queuer.ID].ID && r.Status == wire.BotRunRunning })
	if !second.Instant.Equal(at(8, 9, 0, 0)) {
		t.Fatalf("queued run = %+v", second)
	}
	quiet(second)
	f.waitRun(queuer.ID, func(r wire.BotRun) bool { return r.ID == second.ID && r.Status == wire.BotRunQuiet })
	quiet(first[skipper.ID])
	f.waitRun(skipper.ID, func(r wire.BotRun) bool { return r.ID == first[skipper.ID].ID && r.Status == wire.BotRunQuiet })
	if cards := f.cards(wire.BotCardReport); len(cards) != 0 {
		t.Fatalf("quiet runs made report cards: %+v", cards)
	}
	if sch, _ := f.bots.ListSchedules(queuer.ID); sch.Schedules[0].QuietStreak != 2 || sch.Schedules[0].Queued != nil {
		t.Fatalf("queuer schedule = %+v", sch.Schedules[0])
	}
}

// A fire that comes late is a missed one: skipped, or run once inside the
// grace by the schedule's missed rule.
func TestMissedFires(t *testing.T) {
	f := newFixture(t)
	skip := f.bot("Late skip")
	once := f.bot("Late once")
	f.daily(skip.ID, "Say hello.")
	f.daily(once.ID, "Say hello.", func(s *wire.BotSchedule) { s.Missed = wire.BotMissedOnce })
	f.clock.set(at(7, 9, 40, 0))
	f.bots.Fire()
	missed := f.waitRun(skip.ID, status(wire.BotRunSkipped))
	if !strings.Contains(missed.Reason, "Missed") || missed.Chat != "" {
		t.Fatalf("missed run = %+v", missed)
	}
	ran := f.waitRun(once.ID, status(wire.BotRunDone))
	if !ran.Instant.Equal(at(7, 9, 0, 0)) {
		t.Fatalf("late run = %+v", ran)
	}
}

// Pre-dispatch validation blocks a run before any harness starts or any
// model is called; five blocked fires in a row switch the schedule off,
// with one Inbox line for the first and one for the last.
func TestPreDispatchBlocksWithoutHarness(t *testing.T) {
	f := newFixture(t)
	rec := f.bot("Locked")
	kura := []wire.BotSecret{{Item: "github", Kind: "http"}}
	if _, err := f.bots.Update(wire.BotUpdateArgs{ID: rec.ID, Kura: &kura}); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.kura = true
	f.mu.Unlock()
	run, err := f.bots.Run(context.Background(), wire.BotRunArgs{ID: rec.ID, Text: "Check the issues."})
	if err != nil {
		t.Fatal(err)
	}
	if run.Status != wire.BotRunBlocked || run.Chat != "" || !strings.Contains(run.Reason, "Kura is locked") {
		t.Fatalf("run = %+v", run)
	}
	if list, _ := f.host.List(wire.ChatListArgs{}); len(list.Sessions) != 0 {
		t.Fatalf("a blocked run opened chats: %+v", list.Sessions)
	}
	if f.sessions.Len() != 0 {
		t.Fatal("a blocked run started a harness")
	}
	f.daily(rec.ID, "Check the issues.")
	for day := 7; day < 12; day++ {
		f.clock.set(at(day, 9, 1, 30))
		f.bots.Fire()
		f.waitRun(rec.ID, func(r wire.BotRun) bool { return r.Instant.Equal(at(day, 9, 0, 0)) && r.Status == wire.BotRunBlocked })
	}
	sch, _ := f.bots.ListSchedules(rec.ID)
	if s := sch.Schedules[0]; s.Enabled || s.Failures != wire.BotFailuresMax {
		t.Fatalf("schedule after five failures = %+v", s)
	}
	// the Run now card, then the first scheduled failure and the turn-off
	if cards := f.cards(wire.BotCardBlocked); len(cards) != 3 {
		t.Fatalf("blocked cards = %+v", cards)
	}
	// the wake is told after the run's ending, off the lock
	f.waitFor("no wake with every schedule off", func() bool { return f.lastWake().IsZero() })
}

// A schedule's precheck runs first; anything but success skips the run.
func TestPrecheckSkips(t *testing.T) {
	f := newFixture(t)
	rec := f.bot("Watcher")
	f.mu.Lock()
	f.prechk = func(command string) error {
		if command == "test -e /nothing" {
			return os.ErrNotExist
		}
		return nil
	}
	f.mu.Unlock()
	f.daily(rec.ID, "Say what changed.", func(s *wire.BotSchedule) { s.Precheck = &wire.BotPrecheck{Command: "test -e /nothing"} })
	f.clock.set(at(7, 9, 1, 30))
	f.bots.Fire()
	r := f.waitRun(rec.ID, status(wire.BotRunSkipped))
	if !strings.Contains(r.Reason, "precheck") || r.Chat != "" {
		t.Fatalf("run = %+v", r)
	}
	// Run now bypasses it
	sch, _ := f.bots.ListSchedules(rec.ID)
	if _, err := f.bots.Run(context.Background(), wire.BotRunArgs{ID: rec.ID, Schedule: sch.Schedules[0].ID}); err != nil {
		t.Fatal(err)
	}
	f.waitRun(rec.ID, status(wire.BotRunDone))
}

// A bot hands a task to its helper; the helper's report wakes its task.
func TestHandoffToHelper(t *testing.T) {
	f := newFixture(t)
	helper := f.bot("Helper")
	lead := f.bot("Lead")
	helpers := []string{helper.ID}
	if _, err := f.bots.Update(wire.BotUpdateArgs{ID: lead.ID, Helpers: &helpers}); err != nil {
		t.Fatal(err)
	}
	run, _ := f.bots.Run(context.Background(), wire.BotRunArgs{ID: lead.ID, Text: "slow plan"})
	sess := f.waitSession(run.Chat)
	who := wire.Requester{Session: sess}
	if _, err := f.bots.Agent(context.Background(), who, wire.BotAgentArgs{Verb: "handoff", Args: []string{"lead"}, Text: "x"}); wire.CodeOf(err) != wire.CodeDenied {
		t.Fatalf("handoff to a non-helper = %v", err)
	}
	res, err := f.bots.Agent(context.Background(), who, wire.BotAgentArgs{Verb: "handoff", Args: []string{helper.ID, "--title", "Tidy the desk"}, Text: "Tidy the desk."})
	if err != nil || !res.OK || res.Run == nil {
		t.Fatalf("handoff = %+v, %v", res, err)
	}
	if tk, _ := f.bots.task(lead.ID, run.Task); tk.Status != wire.BotTaskWaiting || tk.Waiting.On != helper.ID {
		t.Fatalf("lead task while waiting = %+v", tk)
	}
	hrun := f.waitRun(helper.ID, status(wire.BotRunDone))
	ht, _ := f.bots.task(helper.ID, hrun.Task)
	if ht.Origin != wire.BotOriginHelper || ht.Parent != lead.ID+"/"+run.Task || ht.Hops != 1 {
		t.Fatalf("helper task = %+v", ht)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		tk, _ := f.bots.task(lead.ID, run.Task)
		if tk.Status == wire.BotTaskReady && len(tk.Notes) > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("lead task after the helper = %+v", tk)
		}
		time.Sleep(20 * time.Millisecond)
	}
	_, _ = f.host.Cancel(run.Chat)
}

// The bot's tool classes: off refuses, allow goes ahead, ask parks a
// running run and the person's allowance lets the retry through once.
func TestToolClasses(t *testing.T) {
	f := newFixture(t)
	rec := f.bot("Tools")
	tools := map[string]string{wire.ClassExec: wire.BotToolOff, wire.ClassApps: wire.BotToolAllow}
	if _, err := f.bots.Update(wire.BotUpdateArgs{ID: rec.ID, Tools: &tools}); err != nil {
		t.Fatal(err)
	}
	who := wire.Requester{Bot: rec.ID}
	if handled, err := f.bots.Tool(who, wire.ClassExec, "Run ls", "ls", nil, "", "ls"); !handled || wire.CodeOf(err) != wire.CodeDenied {
		t.Fatalf("off = %v, %v", handled, err)
	}
	if handled, err := f.bots.Tool(who, wire.ClassApps, "Open files", "files", nil, "", "files"); !handled || err != nil {
		t.Fatalf("allow = %v, %v", handled, err)
	}
	if handled, _ := f.bots.Tool(who, wire.ClassApps, "Open files", "files", nil, approve.RiskHigh, "files"); handled {
		t.Fatal("a high-risk request went ahead on allow without a run to park")
	}
	if handled, _ := f.bots.Tool(wire.Requester{}, wire.ClassExec, "x", "x", nil, "", "x"); handled {
		t.Fatal("a session of no bot was handled")
	}
	run, _ := f.bots.Run(context.Background(), wire.BotRunArgs{ID: rec.ID, Text: "slow browse"})
	sess := f.waitSession(run.Chat)
	who.Session = sess
	handled, err := f.bots.Tool(who, wire.ClassBrowser, "Open a page", "https://example.org", nil, "", "example.org")
	if !handled || wire.CodeOf(err) != wire.CodeDenied {
		t.Fatalf("ask in a run = %v, %v", handled, err)
	}
	f.waitRun(rec.ID, status(wire.BotRunParked))
	a := f.waitApproval()
	if a.Class != wire.ClassBrowser || a.Subject != "https://example.org" {
		t.Fatalf("approval = %+v", a)
	}
	if err := f.broker.Answer(a.ID, wire.VerdictOnce); err != nil {
		t.Fatal(err)
	}
	f.waitRun(rec.ID, status(wire.BotRunDone))
}

// The person's allowance lets the run's retry of that very request through
// once, and no other run's.
func TestAllowanceIsOneShotAndPerRun(t *testing.T) {
	f := newFixture(t)
	rec := f.bot("Once")
	ask := chat.BotAsk{Title: "make test", Kind: "execute", Input: "make test"}
	key := "permission\x00execute\x00make test\x00make test"
	f.bots.mu.Lock()
	f.bots.live["r-1"] = &live{file: runFile{BotRun: wire.BotRun{ID: "r-1", Bot: rec.ID, Chat: "c-1", Status: wire.BotRunRunning}}, allow: []string{key}}
	f.bots.live["r-2"] = &live{file: runFile{BotRun: wire.BotRun{ID: "r-2", Bot: rec.ID, Chat: "c-2", Status: wire.BotRunRunning}}}
	f.bots.mu.Unlock()
	if d := f.bots.BotPermission("c-2", rec.ID, ask); d != chat.BotPark {
		t.Fatalf("another run's allowance applied: %v", d)
	}
	if d := f.bots.BotPermission("c-1", rec.ID, ask); d != chat.BotAllow {
		t.Fatalf("the retry = %v, want allowed", d)
	}
	if d := f.bots.BotPermission("c-1", rec.ID, ask); d != chat.BotPark {
		t.Fatalf("the allowance was used twice: %v", d)
	}
	if d := f.bots.BotPermission("c-none", rec.ID, ask); d != chat.BotAskPerson {
		t.Fatalf("a chat with no run = %v, want the person asked", d)
	}
	f.bots.mu.Lock()
	delete(f.bots.live, "r-1")
	delete(f.bots.live, "r-2")
	f.bots.mu.Unlock()
}

// A schedule that runs in the bot's own chat goes on in that one chat; a
// report that says nothing new stays out of the Inbox under
// inbox-if-changed; the month's tokens cap the next run before it starts.
func TestHomeChatChangedReportsAndMonthBudget(t *testing.T) {
	f := newFixture(t)
	rec := f.bot("Home")
	f.daily(rec.ID, "slow check", func(s *wire.BotSchedule) {
		s.RunsIn, s.Report = wire.BotRunsInChat, wire.BotReportChanged
	})
	var chats []string
	for day := 7; day <= 9; day++ {
		f.clock.set(at(day, 9, 1, 30))
		f.bots.Fire()
		run := f.waitRun(rec.ID, func(r wire.BotRun) bool { return r.Instant.Equal(at(day, 9, 0, 0)) && r.Status == wire.BotRunRunning })
		chats = append(chats, run.Chat)
		sess := f.waitSession(run.Chat)
		body := "The disk is fine."
		if day == 9 {
			body = "The disk is nearly full."
		}
		if _, err := f.bots.Agent(context.Background(), wire.Requester{Session: sess}, wire.BotAgentArgs{Verb: "report", Text: body}); err != nil {
			t.Fatal(err)
		}
		if _, err := f.host.Cancel(run.Chat); err != nil {
			t.Fatal(err)
		}
		f.waitRun(rec.ID, func(r wire.BotRun) bool { return r.ID == run.ID && r.Status == wire.BotRunDone })
	}
	d, _ := f.bots.Get(rec.ID)
	if chats[0] != chats[1] || chats[1] != chats[2] || d.Home != chats[0] {
		t.Fatalf("chats = %v, home %q", chats, d.Home)
	}
	cards := f.cards(wire.BotCardReport)
	if len(cards) != 2 || cards[0].Body != "The disk is nearly full." || cards[1].Body != "The disk is fine." {
		t.Fatalf("report cards = %+v", cards)
	}
	if d.MonthTokens == 0 {
		// a turn cancelled before it ended reports no usage; one that ends
		// on its own does
		run, err := f.bots.Run(context.Background(), wire.BotRunArgs{ID: rec.ID, Text: "Say hello."})
		if err != nil {
			t.Fatal(err)
		}
		f.waitRun(rec.ID, func(r wire.BotRun) bool { return r.ID == run.ID && r.Status != wire.BotRunRunning })
	}
	budget := wire.BotBudget{MonthTokens: 1}
	if _, err := f.bots.Update(wire.BotUpdateArgs{ID: rec.ID, Budget: &budget}); err != nil {
		t.Fatal(err)
	}
	run, err := f.bots.Run(context.Background(), wire.BotRunArgs{ID: rec.ID, Text: "One more."})
	if err != nil || run.Status != wire.BotRunBlocked || !strings.Contains(run.Reason, "tokens") || run.Chat != "" {
		t.Fatalf("run over the budget = %+v, %v", run, err)
	}
}

package bot

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"ryoku/oni/internal/acp/acptest"
	"ryoku/oni/wire"
)

// Every listed change of memory undoes once: a fact added comes out, a
// fact forgotten goes back, and an undone change cannot be undone again.
func TestMemoryUndo(t *testing.T) {
	f := newFixture(t)
	rec := f.bot("Keeper")
	if err := f.bots.remember(rec.ID, "r-1", "The plant is watered on Mondays.", byBot); err != nil {
		t.Fatal(err)
	}
	if _, err := f.bots.MemoryAdd(wire.BotMemoryArgs{ID: rec.ID, Text: "The cat is called Miso."}); err != nil {
		t.Fatal(err)
	}
	res, err := f.bots.MemoryForget(wire.BotMemoryArgs{ID: rec.ID, Text: "plant"})
	if err != nil || strings.Contains(res.Memory, "plant") {
		t.Fatalf("forget = %q, %v", res.Memory, err)
	}
	forgot := res.History[0]
	if forgot.Kind != memForgot || forgot.By != byYou || !forgot.Undo || !strings.HasPrefix(forgot.Raw, "- ") {
		t.Fatalf("forget entry = %+v", forgot)
	}
	added := res.History[2]
	if added.Kind != memAdded || added.By != byBot || added.Run != "r-1" {
		t.Fatalf("bot's entry = %+v", added)
	}
	res, err = f.bots.MemoryUndo(wire.BotMemoryUndoArgs{ID: rec.ID, Entry: forgot.ID})
	if err != nil || !strings.Contains(res.Memory, "The plant is watered on Mondays.") {
		t.Fatalf("undo forget = %q, %v", res.Memory, err)
	}
	if res.History[0].Kind != memUndone || res.History[0].Of != forgot.ID || res.History[1].Undone == nil {
		t.Fatalf("history after undo = %+v", res.History[:2])
	}
	if _, err := f.bots.MemoryUndo(wire.BotMemoryUndoArgs{ID: rec.ID, Entry: forgot.ID}); wire.CodeOf(err) != wire.CodeBusy {
		t.Fatalf("second undo = %v", err)
	}
	cat := slices.IndexFunc(res.History, func(e wire.BotMemoryLog) bool { return e.Line == "The cat is called Miso." && e.Kind == memAdded })
	res, err = f.bots.MemoryUndo(wire.BotMemoryUndoArgs{ID: rec.ID, Entry: res.History[cat].ID})
	if err != nil || strings.Contains(res.Memory, "Miso") || !strings.Contains(res.Memory, "plant") {
		t.Fatalf("undo add = %q, %v", res.Memory, err)
	}
	edit := "- 2026-12-01 By hand.\n"
	if _, err := f.bots.Update(wire.BotUpdateArgs{ID: rec.ID, Memory: &edit}); err != nil {
		t.Fatal(err)
	}
	h := f.bots.history(rec.ID)[0]
	if h.Kind != memEdited || h.Undo {
		t.Fatalf("an edit by hand = %+v", h)
	}
	if _, err := f.bots.MemoryUndo(wire.BotMemoryUndoArgs{ID: rec.ID, Entry: h.ID}); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("undo of an edit = %v", err)
	}
}

// A run that writes MEMORY.md itself is held to the rules when its turn
// ends: a line it took out is put back, a line it added is listed as its
// change, and a line that looks like a secret comes out.
func TestMemoryPutBack(t *testing.T) {
	f := newFixture(t)
	rec := f.bot("Writer")
	for _, fact := range []string{"Keep this.", "And this."} {
		if err := f.bots.remember(rec.ID, "", fact, byYou); err != nil {
			t.Fatal(err)
		}
	}
	run, err := f.bots.Run(context.Background(), wire.BotRunArgs{ID: rec.ID, Text: "slow work"})
	if err != nil {
		t.Fatal(err)
	}
	f.waitSession(run.Chat)
	path := f.bots.file(rec.ID, fileMemory)
	mem := readText(path)
	var lines []string
	for _, l := range strings.Split(mem, "\n") {
		if !strings.Contains(l, "Keep this.") {
			lines = append(lines, l)
		}
	}
	lines = append([]string{"- 2026-12-07 A note it wrote itself.", "- 2026-12-07 key " + acptest.SecretText}, lines...)
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := f.host.Cancel(run.Chat); err != nil {
		t.Fatal(err)
	}
	f.waitRun(rec.ID, status(wire.BotRunStopped))
	mem = readText(path)
	if !strings.Contains(mem, "Keep this.") || !strings.Contains(mem, "A note it wrote itself.") || strings.Contains(mem, acptest.SecretText) {
		t.Fatalf("memory after the run = %q", mem)
	}
	kinds := map[string]wire.BotMemoryLog{}
	for _, e := range f.bots.history(rec.ID) {
		if e.Run == run.ID {
			kinds[e.Kind+"/"+e.By] = e
		}
	}
	if e := kinds[memRestored+"/"+byOni]; e.Line != "Keep this." || !e.Undo {
		t.Fatalf("put back = %+v", kinds)
	}
	if e := kinds[memAdded+"/"+byBot]; e.Line != "A note it wrote itself." || !e.Undo {
		t.Fatalf("listed = %+v", kinds)
	}
	if e := kinds[memForgot+"/"+byOni]; e.Undo || strings.Contains(e.Line, acptest.SecretText) {
		t.Fatalf("secret taken out = %+v", kinds)
	}
}

// Every template makes a bot whose schedules are valid and all off, with
// the tool classes it names.
func TestTemplates(t *testing.T) {
	f := newFixture(t)
	list := Templates().Templates
	if len(list) != 8 {
		t.Fatalf("%d templates", len(list))
	}
	for _, tpl := range list {
		rec, err := f.bots.Create(wire.BotCreateArgs{Template: tpl.ID, Harness: "stub"})
		if err != nil {
			t.Fatalf("%s: %v", tpl.ID, err)
		}
		if rec.Name != tpl.Name || rec.Template != tpl.ID || rec.Mode != tpl.Mode {
			t.Fatalf("%s made %+v", tpl.ID, rec)
		}
		for class, mode := range tpl.Tools {
			if rec.Tools[class] != mode {
				t.Errorf("%s: tool %s = %s, want %s", tpl.ID, class, rec.Tools[class], mode)
			}
		}
		scheds := f.bots.schedules(rec.ID)
		if len(scheds) != len(tpl.Schedules) || len(scheds) == 0 {
			t.Fatalf("%s: schedules %+v", tpl.ID, scheds)
		}
		for _, s := range scheds {
			if s.Enabled || s.Sentence == "" {
				t.Errorf("%s: schedule %+v", tpl.ID, s)
			}
		}
		if !strings.HasPrefix(readText(f.bots.file(rec.ID, fileSoul)), tpl.About) {
			t.Errorf("%s: soul does not start with what it is for", tpl.ID)
		}
	}
	if f.lastWake() != (time.Time{}) {
		t.Fatalf("a template switched a schedule on: wake %v", f.lastWake())
	}
	if _, err := f.bots.Create(wire.BotCreateArgs{Template: "nope", Harness: "stub"}); wire.CodeOf(err) != wire.CodeNotFound {
		t.Fatalf("unknown template = %v", err)
	}
}

// A skill is copied from a folder without links or secrets, can be
// switched off (and then leaves the preamble) and removed.
func TestSkills(t *testing.T) {
	f := newFixture(t)
	rec := f.bot("Skilled")
	src := filepath.Join(f.home, "my skill")
	if err := os.MkdirAll(filepath.Join(src, "lib"), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"SKILL.md":    "---\nname: tidy\ndescription: Tidies desks.\n---\n\nUse the broom.\n",
		"lib/util.sh": "echo hi\n",
		".env":        "TOKEN=x\n",
		"secret.txt":  "x\n",
	} {
		if err := os.WriteFile(filepath.Join(src, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("/etc/passwd", filepath.Join(src, "passwd")); err != nil {
		t.Fatal(err)
	}
	skill, err := f.bots.AddSkill(wire.BotSkillAddArgs{ID: rec.ID, Dir: src})
	if err != nil || skill.Name != "my-skill" || skill.About != "Tidies desks." || !skill.Enabled {
		t.Fatalf("add = %+v, %v", skill, err)
	}
	dst := filepath.Join(f.bots.file(rec.ID, dirSkills), "my-skill")
	for _, gone := range []string{".env", "secret.txt", "passwd"} {
		if _, err := os.Lstat(filepath.Join(dst, gone)); err == nil {
			t.Errorf("%s was copied", gone)
		}
	}
	if _, err := os.Stat(filepath.Join(dst, "lib", "util.sh")); err != nil {
		t.Fatalf("the skill's own files: %v", err)
	}
	if _, err := f.bots.AddSkill(wire.BotSkillAddArgs{ID: rec.ID, Dir: src}); wire.CodeOf(err) != wire.CodeBusy {
		t.Fatalf("same name again = %v", err)
	}
	if _, err := f.bots.AddSkill(wire.BotSkillAddArgs{ID: rec.ID, Dir: filepath.Join(src, "lib")}); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("a folder without SKILL.md = %v", err)
	}
	cur, _ := f.bots.load(rec.ID)
	if !strings.Contains(f.bots.preamble(cur), "Use the broom.") {
		t.Fatal("the preamble lacks the skill")
	}
	if s, err := f.bots.SetSkill(wire.BotSkillSetArgs{ID: rec.ID, Name: "my-skill", Enabled: false}); err != nil || s.Enabled {
		t.Fatalf("off = %+v, %v", s, err)
	}
	cur, _ = f.bots.load(rec.ID)
	if strings.Contains(f.bots.preamble(cur), "Use the broom.") || !slices.Contains(cur.SkillsOff, "my-skill") {
		t.Fatal("a skill that is off is still in the preamble")
	}
	if err := f.bots.RemoveSkill(wire.BotSkillRef{ID: rec.ID, Name: "my-skill"}); err != nil {
		t.Fatal(err)
	}
	if list, _ := f.bots.Skills(rec.ID); len(list.Skills) != 0 {
		t.Fatalf("after remove: %+v", list.Skills)
	}
	if cur, _ = f.bots.load(rec.ID); len(cur.SkillsOff) != 0 {
		t.Fatalf("skills off after remove: %v", cur.SkillsOff)
	}
	if err := f.bots.RemoveSkill(wire.BotSkillRef{ID: rec.ID, Name: "../../bot.json"}); wire.CodeOf(err) != wire.CodeNotFound {
		t.Fatalf("remove outside skills = %v", err)
	}
}

// Quiet hours hold a bot's notices, not its runs: the Inbox card comes at
// once, the notice when the hours end, and the shell wakes onid for that.
func TestQuietHoursHoldNotices(t *testing.T) {
	f := newFixture(t)
	rec := f.bot("Night")
	notify := wire.BotNotifyAll
	if _, err := f.bots.Update(wire.BotUpdateArgs{ID: rec.ID, Notify: &notify, Quiet: &wire.BotQuiet{From: "25:00", To: "10:00"}}); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("quiet hours from no time = %v", err)
	}
	if _, err := f.bots.Update(wire.BotUpdateArgs{ID: rec.ID, Notify: &notify, Quiet: &wire.BotQuiet{From: "22:00", To: "22:00"}}); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("empty quiet hours = %v", err)
	}
	if _, err := f.bots.Update(wire.BotUpdateArgs{ID: rec.ID, Notify: &notify, Quiet: &wire.BotQuiet{From: "08:00", To: "10:00"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.bots.Run(context.Background(), wire.BotRunArgs{ID: rec.ID, Text: "say hello"}); err != nil {
		t.Fatal(err)
	}
	run := f.waitRun(rec.ID, status(wire.BotRunDone))
	if cards := f.cards(wire.BotCardReport); len(cards) != 1 || cards[0].Run != run.ID {
		t.Fatalf("cards during quiet hours = %+v", cards)
	}
	title := "Night: " + f.cards(wire.BotCardReport)[0].Title
	// the notice is held after the run's ending, off the lock
	f.waitFor("a wake at the end of quiet hours", func() bool { return f.lastWake().Equal(at(7, 10, 0, 0)) })
	if f.noticed(title) {
		t.Fatal("a notice came during quiet hours")
	}
	f.clock.set(at(7, 10, 0, 5))
	f.bots.Fire()
	if !f.noticed(title) {
		t.Fatal("the held notice did not come when quiet hours ended")
	}
	if len(f.bots.held()) != 0 || !f.lastWake().IsZero() {
		t.Fatalf("held after release: %+v, wake %v", f.bots.held(), f.lastWake())
	}
	if !inQuiet(&wire.BotQuiet{From: "22:00", To: "07:00"}, at(7, 23, 30, 0)) || inQuiet(&wire.BotQuiet{From: "22:00", To: "07:00"}, at(7, 12, 0, 0)) {
		t.Fatal("quiet hours over midnight")
	}
}

// A schedule on the hour starts up to a minute late, by a spread fixed
// for the schedule; any other minute starts on time.
func TestJitter(t *testing.T) {
	seen := map[time.Duration]bool{}
	for i := range 40 {
		s := wire.BotSchedule{ID: "s-" + itoa(1000+i), Enabled: true, When: wire.BotWhen{Kind: wire.BotWhenCron, Cron: "0 9 * * *"}, Checked: at(7, 8, 0, 0)}
		j := jitter(s, at(7, 9, 0, 0))
		if j < 0 || j > wire.BotJitterMax || j != jitter(s, at(8, 9, 0, 0)) {
			t.Fatalf("jitter of %s = %v", s.ID, j)
		}
		seen[j] = true
		if got := nextFire(s, at(7, 8, 0, 0)); !got.Equal(at(7, 9, 0, 0).Add(j)) {
			t.Fatalf("next fire = %v", got)
		}
		if run, _ := due(s, at(7, 9, 0, 0).Add(j)); !run.Equal(at(7, 9, 0, 0)) {
			t.Fatalf("due at its spread = %v", run)
		}
		s.When.Cron = "5 9 * * *"
		if jitter(s, at(7, 9, 5, 0)) != 0 {
			t.Fatal("a fire off the hour was spread")
		}
	}
	if len(seen) < 10 {
		t.Fatalf("40 schedules got only %d spreads", len(seen))
	}
}

// Editing a schedule never drops a fire that was due: an edit that keeps
// the timing keeps the clock and the fire runs under the edit; one that
// changes it handles the due fire first.
func TestScheduleEditKeepsDueFire(t *testing.T) {
	f := newFixture(t)
	rec := f.bot("Editor")
	s := f.daily(rec.ID, "The old brief.")
	f.clock.set(at(7, 9, 1, 30))
	s.Brief = "The new brief."
	if _, err := f.bots.PutSchedule(rec.ID, s, false); err != nil {
		t.Fatal(err)
	}
	f.bots.Fire()
	run := f.waitRun(rec.ID, status(wire.BotRunDone))
	if tk, _ := f.bots.task(rec.ID, run.Task); tk.Brief != "The new brief." || !run.Instant.Equal(at(7, 9, 0, 0)) {
		t.Fatalf("run after an edit = %+v, task brief %q", run, tk.Brief)
	}

	other := f.bot("Mover")
	m := f.daily(other.ID, "Move along.")
	f.clock.set(at(8, 9, 1, 30))
	m.When.Cron = "30 10 * * *"
	got, err := f.bots.PutSchedule(other.ID, m, false)
	if err != nil {
		t.Fatal(err)
	}
	moved := f.waitRun(other.ID, status(wire.BotRunDone))
	if !moved.Instant.Equal(at(8, 9, 0, 0)) || moved.Trigger != wire.BotTriggerSchedule {
		t.Fatalf("the fire due before the move = %+v", moved)
	}
	if got.NextRun == nil || !got.NextRun.Equal(at(8, 10, 30, 0)) {
		t.Fatalf("next fire after the move = %v", got.NextRun)
	}
	// switching off drops what was due: the person said no
	f.clock.set(at(9, 10, 31, 0))
	got.Enabled = false
	if _, err := f.bots.PutSchedule(other.ID, got, false); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	if res, _ := f.bots.Runs(wire.BotRunsArgs{ID: other.ID}); len(res.Runs) != 1 {
		t.Fatalf("runs after switching off: %+v", res.Runs)
	}
}

// bot.grants lists only the bot's own Kura grants and revokes only them.
func TestBotGrants(t *testing.T) {
	f := newFixture(t)
	rec := f.bot("Payer")
	f.grants.grants = []wire.KuraGrant{
		{ID: "g-1", Item: "bank", Kind: "http", Requester: "bot:" + rec.ID},
		{ID: "g-2", Item: "bank", Kind: "http", Requester: "omp"},
	}
	res, err := f.bots.BotGrants(context.Background(), rec.ID)
	if err != nil || len(res.Grants) != 1 || res.Grants[0].ID != "g-1" {
		t.Fatalf("grants = %+v, %v", res, err)
	}
	if err := f.bots.RevokeGrant(context.Background(), wire.BotGrantRef{ID: rec.ID, Grant: "g-2"}); wire.CodeOf(err) != wire.CodeNotFound {
		t.Fatalf("revoke another's grant = %v", err)
	}
	if err := f.bots.RevokeGrant(context.Background(), wire.BotGrantRef{ID: rec.ID, Grant: "g-1"}); err != nil {
		t.Fatal(err)
	}
	if res, _ := f.bots.BotGrants(context.Background(), rec.ID); len(res.Grants) != 0 {
		t.Fatalf("after revoke: %+v", res.Grants)
	}
	if _, err := f.bots.BotGrants(context.Background(), "nobody"); wire.CodeOf(err) != wire.CodeNotFound {
		t.Fatalf("grants of no bot = %v", err)
	}
}

// The person stops a run: its harness stops, the run ends stopped, a
// waiting question goes, and the task is as it was, to be run again.
func TestRunStop(t *testing.T) {
	f := newFixture(t)
	rec := f.bot("Stoppable")
	run, err := f.bots.Run(context.Background(), wire.BotRunArgs{ID: rec.ID, Text: "slow chores"})
	if err != nil {
		t.Fatal(err)
	}
	f.waitSession(run.Chat)
	got, err := f.bots.RunStop(wire.BotRunRef{ID: rec.ID, Run: run.ID})
	if err != nil || got.Status != wire.BotRunStopped || got.Reason != "You stopped it." {
		t.Fatalf("stop = %+v, %v", got, err)
	}
	f.waitFor("the harness to stop", func() bool { return f.host.SessionOf(run.Chat) == "" })
	if tk, _ := f.bots.task(rec.ID, run.Task); tk.Status != wire.BotTaskReady {
		t.Fatalf("task after a stop = %+v", tk)
	}
	if _, err := f.bots.RunStop(wire.BotRunRef{ID: rec.ID, Run: run.ID}); wire.CodeOf(err) != wire.CodeBusy {
		t.Fatalf("stop of an ended run = %v", err)
	}
	if _, err := f.bots.RunStop(wire.BotRunRef{ID: rec.ID, Run: "r-nope"}); wire.CodeOf(err) != wire.CodeNotFound {
		t.Fatalf("stop of no run = %v", err)
	}

	// a parked run: its question is withdrawn
	f.daily(rec.ID, "Run the permission check.")
	f.clock.set(at(7, 9, 1, 30))
	f.bots.Fire()
	parked := f.waitRun(rec.ID, status(wire.BotRunParked))
	f.waitApproval()
	if _, err := f.bots.RunStop(wire.BotRunRef{ID: rec.ID, Run: parked.ID}); err != nil {
		t.Fatal(err)
	}
	if len(f.broker.Pending()) != 0 {
		t.Fatalf("the stopped run's question stays: %+v", f.broker.Pending())
	}
	if tk, _ := f.bots.task(rec.ID, parked.Task); tk.Status != wire.BotTaskReady || tk.Question != nil {
		t.Fatalf("task of the parked run after a stop = %+v", tk)
	}
	if r, _ := f.bots.RunGet(wire.BotRunRef{ID: rec.ID, Run: parked.ID}); r.Status != wire.BotRunStopped {
		t.Fatalf("parked run after a stop = %+v", r)
	}
}

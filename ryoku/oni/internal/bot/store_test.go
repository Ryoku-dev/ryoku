package bot

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"ryoku/oni/internal/paths"
	"ryoku/oni/wire"
)

// A bot is a folder of plain files that exists only once it is created.
func TestCreateMakesTheFolder(t *testing.T) {
	f := newFixture(t)
	if got := f.bots.List().Bots; len(got) != 0 {
		t.Fatalf("bots before any create: %+v", got)
	}
	rec := f.bot("Morning Brief")
	if rec.ID != "morning-brief" || rec.Mode != wire.ChatModeAsk || rec.Notify != wire.BotNotifyNeeds || rec.ApprovalHours != 24 {
		t.Fatalf("record = %+v", rec)
	}
	for _, part := range []string{fileBot, fileSoul, fileMemory, dirMemory, dirSkills, dirRuns, dirWork} {
		if _, err := os.Stat(f.bots.file(rec.ID, part)); err != nil {
			t.Errorf("%s: %v", part, err)
		}
	}
	if again := f.bot("Morning Brief"); again.ID != "morning-brief-2" {
		t.Fatalf("second bot of the same name = %s", again.ID)
	}
	list := f.bots.List().Bots
	if len(list) != 2 || list[0].About != "I keep Morning Brief tidy." || list[0].State != wire.BotStateIdle {
		t.Fatalf("list = %+v", list)
	}
	if _, err := f.bots.Create(wire.BotCreateArgs{Name: " ", Harness: "stub"}); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("a nameless bot: %v", err)
	}
	if _, err := f.bots.Create(wire.BotCreateArgs{Name: "x", Harness: "nope"}); err == nil {
		t.Fatal("a bot on an unknown harness")
	}
}

// What a bot may reach: never the whole disk, the home folder, Oni's own
// folders or a bot's; at most 16 folders it changes.
func TestFolderRules(t *testing.T) {
	f := newFixture(t)
	rec := f.bot("Reach")
	ok := filepath.Join(f.home, "projects")
	if err := os.MkdirAll(ok, 0o700); err != nil {
		t.Fatal(err)
	}
	refused := [][]wire.BotFolder{
		{{Path: "/", Write: true}},
		{{Path: f.home}},
		{{Path: "relative"}},
		{{Path: paths.Config()}},
		{{Path: filepath.Dir(paths.Data())}},
		{{Path: f.bots.work(rec.ID), Write: true}},
		{{Path: ok}, {Path: ok}},
	}
	for _, folders := range refused {
		if _, err := f.bots.Update(wire.BotUpdateArgs{ID: rec.ID, Folders: &folders}); wire.CodeOf(err) != wire.CodeInvalid {
			t.Errorf("folders %+v: %v", folders, err)
		}
	}
	var many []wire.BotFolder
	for i := range wire.BotWritableMax + 1 {
		many = append(many, wire.BotFolder{Path: filepath.Join(ok, string(rune('a'+i))), Write: true})
	}
	if _, err := f.bots.Update(wire.BotUpdateArgs{ID: rec.ID, Folders: &many}); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("seventeen writable folders: %v", err)
	}
	good := []wire.BotFolder{{Path: "~/projects", Write: true}}
	hidden := []string{"~/projects/.env"}
	got, err := f.bots.Update(wire.BotUpdateArgs{ID: rec.ID, Folders: &good, Hidden: &hidden})
	if err != nil || got.Folders[0].Path != ok || got.Hidden[0] != filepath.Join(ok, ".env") {
		t.Fatalf("update = %+v, %v", got, err)
	}
	p := f.bots.Profile(got)
	if !slices.Equal(p.ReadWrite, []string{ok}) || !slices.Contains(p.Hide, f.bots.root) || !slices.Contains(p.Hide, filepath.Join(ok, ".env")) {
		t.Fatalf("profile = %+v", p)
	}
	tools := map[string]string{"teleport": wire.BotToolAllow}
	if _, err := f.bots.Update(wire.BotUpdateArgs{ID: rec.ID, Tools: &tools}); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("an unknown tool class: %v", err)
	}
	self := []string{rec.ID}
	if _, err := f.bots.Update(wire.BotUpdateArgs{ID: rec.ID, Helpers: &self}); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("a bot as its own helper: %v", err)
	}
}

// Delete keeps the bot until the undo window passes; restore inside it
// brings everything back.
func TestDeleteRestoreAndPurge(t *testing.T) {
	f := newFixture(t)
	rec := f.bot("Gone")
	if _, err := f.bots.Delete(rec.ID); err != nil {
		t.Fatal(err)
	}
	list := f.bots.List().Bots
	if len(list) != 1 || list[0].State != wire.BotStateDeleted || list[0].Purge == nil {
		t.Fatalf("list after delete = %+v", list)
	}
	if _, err := f.bots.Get(rec.ID); wire.CodeOf(err) != wire.CodeNotFound {
		t.Fatalf("get after delete: %v", err)
	}
	if got, err := f.bots.Restore(rec.ID); err != nil || got.Name != "Gone" {
		t.Fatalf("restore = %+v, %v", got, err)
	}
	if _, err := f.bots.Delete(rec.ID); err != nil {
		t.Fatal(err)
	}
	f.clock.set(f.clock.Now().Add(UndoWindow + time.Minute))
	if list := f.bots.List().Bots; len(list) != 0 {
		t.Fatalf("list after the window = %+v", list)
	}
	if _, err := f.bots.Restore(rec.ID); wire.CodeOf(err) != wire.CodeNotFound {
		t.Fatalf("restore after the window: %v", err)
	}
}

// Pause stops a bot's runs and schedules; a paused bot cannot be run.
func TestPauseResume(t *testing.T) {
	f := newFixture(t)
	rec := f.bot("Sleepy")
	f.daily(rec.ID, "Say hello.")
	if _, err := f.bots.SetPaused(rec.ID, true); err != nil {
		t.Fatal(err)
	}
	if !f.lastWake().IsZero() {
		t.Fatalf("wake while paused = %v", f.lastWake())
	}
	if _, err := f.bots.Run(context.Background(), wire.BotRunArgs{ID: rec.ID, Text: "hi"}); wire.CodeOf(err) != wire.CodeBusy {
		t.Fatalf("run while paused: %v", err)
	}
	f.clock.set(at(7, 9, 1, 30))
	f.bots.Fire()
	if res, _ := f.bots.Runs(wire.BotRunsArgs{ID: rec.ID}); len(res.Runs) != 0 {
		t.Fatalf("a paused bot ran: %+v", res.Runs)
	}
	if _, err := f.bots.SetPaused(rec.ID, false); err != nil {
		t.Fatal(err)
	}
	// the fire it slept through is not replayed
	if got := f.lastWake(); !onTheHour(got, at(8, 9, 0, 0)) {
		t.Fatalf("wake after resume = %v", got)
	}
}

// Duplicate and import bring schedules switched off; export leaves runs,
// tasks, work and secret-looking files behind and redacts secret lines.
func TestDuplicateExportImport(t *testing.T) {
	f := newFixture(t)
	rec := f.bot("Original")
	f.daily(rec.ID, "Say hello.")
	if err := f.bots.remember(rec.ID, "", "The printer is on the second floor.", byYou); err != nil {
		t.Fatal(err)
	}
	skill := filepath.Join(f.bots.file(rec.ID, dirSkills), "deploy")
	if err := os.MkdirAll(skill, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skill, "SKILL.md"), []byte("Deploy with care.\napi_key=abcd1234efgh5678\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skill, ".env"), []byte("TOKEN=x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	dup, err := f.bots.Duplicate(wire.BotDuplicateArgs{ID: rec.ID})
	if err != nil {
		t.Fatal(err)
	}
	d, _ := f.bots.Get(dup.ID)
	if dup.Name != "Original copy" || len(d.Schedules) != 1 || d.Schedules[0].Enabled || !strings.Contains(d.Memory, "second floor") {
		t.Fatalf("duplicate = %+v, %+v", dup, d)
	}
	dir := filepath.Join(f.home, "export")
	out, err := f.bots.Export(wire.BotExportArgs{ID: rec.ID, Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(out.Skipped, filepath.Join(dirSkills, "deploy", ".env")) {
		t.Fatalf("skipped = %+v", out.Skipped)
	}
	text := readText(filepath.Join(dir, dirSkills, "deploy", "SKILL.md"))
	if strings.Contains(text, "abcd1234efgh5678") || !strings.Contains(text, "Deploy with care.") {
		t.Fatalf("exported skill = %q", text)
	}
	for _, gone := range []string{dirRuns, dirWork, fileTasks} {
		if _, err := os.Stat(filepath.Join(dir, gone)); err == nil {
			t.Errorf("export holds %s", gone)
		}
	}
	if _, err := f.bots.Export(wire.BotExportArgs{ID: rec.ID, Dir: dir}); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("export over a folder: %v", err)
	}
	imp, err := f.bots.Import(wire.BotImportArgs{Dir: dir, Name: "Imported"})
	if err != nil {
		t.Fatal(err)
	}
	d, _ = f.bots.Get(imp.ID)
	if !imp.Paused || len(d.Schedules) != 1 || d.Schedules[0].Enabled || !strings.Contains(d.Soul, "I keep Original tidy.") {
		t.Fatalf("import = %+v, %+v", imp, d)
	}
}

// Schedules: the 15-minute floor, the 20-on cap, no time in the past, and
// a preview in words with the next five fires.
func TestScheduleRules(t *testing.T) {
	f := newFixture(t)
	rec := f.bot("Rules")
	put := func(s wire.BotSchedule) error {
		_, err := f.bots.PutSchedule(rec.ID, s, true)
		return err
	}
	base := wire.BotSchedule{Title: "x", Brief: "y", Enabled: true}
	fast := base
	fast.When = wire.BotWhen{Kind: wire.BotWhenCron, Cron: "*/5 * * * *"}
	if err := put(fast); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("every five minutes: %v", err)
	}
	past := base
	past.When = wire.BotWhen{Kind: wire.BotWhenOnce, At: f.clock.Now().Add(-time.Hour)}
	if err := put(past); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("a time gone: %v", err)
	}
	quarter := base
	quarter.When = wire.BotWhen{Kind: wire.BotWhenCron, Cron: "*/15 * * * *"}
	for range wire.BotSchedulesOnMax {
		if err := put(quarter); err != nil {
			t.Fatal(err)
		}
	}
	if err := put(quarter); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("the twenty-first switched on: %v", err)
	}
	quarter.Enabled = false
	if err := put(quarter); err != nil {
		t.Fatalf("one more switched off: %v", err)
	}
	p := Preview(wire.BotWhen{Kind: wire.BotWhenCron, Cron: "0 9 * * 1-5"}, at(7, 8, 0, 0))
	if p.Sentence != "Every weekday at 09:00" || len(p.Next) != 5 || !p.Next[0].Equal(at(7, 9, 0, 0)) || !p.Next[4].Equal(at(11, 9, 0, 0)) {
		t.Fatalf("preview = %+v", p)
	}
	if p := Preview(wire.BotWhen{Kind: wire.BotWhenCron, Cron: "61 * * * *"}, at(7, 8, 0, 0)); p.Error == "" {
		t.Fatal("a bad cron previewed")
	}
}

// due runs the latest occurrence when it is on time, a late one only under
// missed once and inside the grace, and never replays earlier ones.
func TestDue(t *testing.T) {
	s := wire.BotSchedule{Enabled: true, When: wire.BotWhen{Kind: wire.BotWhenCron, Cron: "0 * * * *"}, Missed: wire.BotMissedSkip, Checked: at(7, 8, 30, 0)}
	if run, skipped := due(s, at(7, 8, 59, 0)); !run.IsZero() || skipped != nil {
		t.Fatalf("nothing due: %v %v", run, skipped)
	}
	if run, skipped := due(s, at(7, 9, 1, 0)); !run.Equal(at(7, 9, 0, 0)) || len(skipped) != 0 {
		t.Fatalf("on time: %v %v", run, skipped)
	}
	run, skipped := due(s, at(7, 12, 1, 0))
	if !run.Equal(at(7, 12, 0, 0)) || len(skipped) != 3 {
		t.Fatalf("on time after missed ones: %v %v", run, skipped)
	}
	if run, skipped := due(s, at(7, 12, 20, 0)); !run.IsZero() || len(skipped) != 4 {
		t.Fatalf("late under skip: %v %v", run, skipped)
	}
	s.Missed = wire.BotMissedOnce
	if run, _ := due(s, at(7, 12, 20, 0)); !run.Equal(at(7, 12, 0, 0)) {
		t.Fatalf("late under once, inside the half-hour grace: %v", run)
	}
	if run, _ := due(s, at(7, 12, 45, 0)); !run.IsZero() {
		t.Fatalf("late under once, past the grace: %v", run)
	}
	s.GraceMinutes = 60
	if run, _ := due(s, at(7, 12, 45, 0)); !run.Equal(at(7, 12, 0, 0)) {
		t.Fatalf("late under once with an hour's grace: %v", run)
	}
	once := wire.BotSchedule{Enabled: true, When: wire.BotWhen{Kind: wire.BotWhenOnce, At: at(7, 10, 0, 0)}, Checked: at(7, 9, 0, 0)}
	if run, _ := due(once, at(7, 10, 0, 30)); !run.Equal(at(7, 10, 0, 0)) {
		t.Fatalf("once: %v", run)
	}
	if t2 := nextFire(once, at(7, 9, 30, 0)); !t2.Equal(at(7, 10, 0, 0)) {
		t.Fatalf("next fire of once = %v", t2)
	}
}

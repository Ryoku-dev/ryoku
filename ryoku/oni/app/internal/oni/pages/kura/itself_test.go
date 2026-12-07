package kura

import (
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/semantic"

	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/demo"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

const demoRecovery = "KURA-DEMO-7Q2M-XH4B-9RTV-C6NP-W3ZK-LD5F"

// itself unlocks and opens Kura's own settings.
func (s *stage) itself() {
	s.t.Helper()
	s.unlock()
	s.button("Kura itself")
}

// relock locks Kura and waits for the lock pane.
func (s *stage) relock() {
	s.t.Helper()
	s.button("Lock Kura now")
	s.await("Kura locks", func() bool { return s.store.Snapshot().Kura.Locked && !s.page.d.loaded })
}

func TestTheLockingOptionsAreSetAndAFailureIsSaidAndUndone(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.itself()
	state := func() wire.KuraState { return s.store.Snapshot().Kura }
	if !state().LockOnScreen || state().IdleMinutes != 30 {
		t.Fatalf("the demo starts with %+v", state())
	}
	s.button("Lock with the screen")
	s.await("the option is stored", func() bool { return !state().LockOnScreen })
	s.button("Increase")
	s.await("the idle time is stored", func() bool { return state().IdleMinutes == 35 })

	s.daemon.KuraFail(wire.OpKuraOptionsSet, true)
	s.button("Lock when the computer sleeps")
	s.await("the keeper fails", func() bool { return s.page.own.pending == 0 && s.page.own.lockProblem != "" })
	s.want("Kura could not finish the request.")
	if !state().LockOnSuspend || !s.page.own.suspend.Value {
		t.Fatal("a failed change stayed on the switch")
	}
}

func TestUnlockAtLoginSaysWhatItMeansAndNeedsThePassphrase(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.itself()
	honest := "Any program you run can then read every Kura value while you are logged in."
	s.want(honest)
	s.button("Unlock when I log in")
	if len(s.nodes(honest, semantic.ClassOp(0))) == 0 {
		t.Fatal("the sentence is not on screen where the choice is made")
	}
	if s.store.Snapshot().Kura.AutoUnlock || s.page.own.login.Value {
		t.Fatal("the switch moved before the keeper did it")
	}
	s.typeText("not the passphrase")
	s.press(key.NameReturn)
	s.await("the keeper answers", func() bool { return !s.page.ask.busy })
	s.want("The passphrase is not right.")
	s.prove()
	s.await("the keyring holds it", func() bool { return s.store.Snapshot().Kura.AutoUnlock })
	if s.page.ask.dialog.Open {
		t.Fatal("the dialog stayed open")
	}
	s.button("Unlock when I log in")
	s.want("Stop unlocking when I log in")
	s.prove()
	s.await("the keyring lets go", func() bool { return !s.store.Snapshot().Kura.AutoUnlock })
}

func TestThePassphraseIsChangedAndTheRecoveryCodeStays(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.itself()
	s.button("Change")
	s.want("Changing the passphrase does not change the recovery code. The code you saved still opens Kura.")
	s.button("Change it")
	s.want("Type the passphrase you use now first.")
	s.into("The passphrase you use now")
	s.typeText(demo.Passphrase)
	s.into("New passphrase")
	s.typeText("seven pale lanterns")
	s.into("Type it again")
	s.typeText("seven pale lanterns")
	s.press(key.NameReturn)
	s.await("the passphrase is changed", func() bool { return s.toasted("The passphrase is changed.") })
	if s.page.change.dialog.Open || s.page.change.current.Text() != "" {
		t.Fatal("the dialog stayed open or kept what was typed")
	}

	s.relock()
	s.typeText(demo.Passphrase)
	s.press(key.NameReturn)
	s.await("the keeper answers", func() bool { return !s.page.lock.busy })
	s.want("The passphrase is not right.")
	s.typeText("seven pale lanterns")
	s.press(key.NameReturn)
	s.await("the new passphrase opens Kura", func() bool { return s.store.Snapshot().KuraOpen && s.page.d.loaded })

	s.relock()
	s.button("Use the recovery code")
	s.typeText(demoRecovery)
	s.press(key.NameReturn)
	s.await("the old recovery code still opens Kura", func() bool { return s.store.Snapshot().KuraOpen && s.page.d.loaded })
}

func TestANewRecoveryCodeIsShownOnceAndEndsTheOldOne(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.itself()
	s.button("Make a new code")
	s.want("The code you saved stops working the moment the new one is made.")
	s.prove()
	s.await("the new code is shown", func() bool { return s.page.fresh.dialog.Open && s.page.fresh.card.code != "" })
	code := s.page.fresh.card.code
	if code == demoRecovery || len(strings.Split(code, "-")) < 4 {
		t.Fatalf("the new code is %q", code)
	}
	s.want("Your new recovery code")
	s.button("Done")
	if !s.page.fresh.dialog.Open {
		t.Fatal("Done closed the dialog before the code was said to be saved")
	}
	s.click("I saved it somewhere safe", semantic.Switch)
	s.button("Done")
	if s.page.fresh.dialog.Open || s.page.fresh.card.code != "" {
		t.Fatal("the dialog stayed open or the page kept the code")
	}

	s.relock()
	s.button("Use the recovery code")
	s.typeText(demoRecovery)
	s.press(key.NameReturn)
	s.await("the keeper answers", func() bool { return !s.page.lock.busy })
	if s.store.Snapshot().KuraOpen {
		t.Fatal("the old recovery code still opens Kura")
	}
	s.typeText(code)
	s.press(key.NameReturn)
	s.await("the new code opens Kura", func() bool { return s.store.Snapshot().KuraOpen && s.page.d.loaded })
}

func TestSetsAreAddedAndOnlyAnEmptyOneIsRemoved(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.itself()
	s.scrollTo("Sets")
	has := func(name string) bool {
		return slices.ContainsFunc(s.page.d.sets, func(set wire.Set) bool { return set.Name == name })
	}
	s.into("New set")
	s.typeText("blog")
	s.into("Its folder")
	s.typeText("Work/blog")
	s.press(key.NameReturn)
	s.await("the keeper refuses", func() bool { return !s.page.own.setBusy && s.page.own.setProblem != "" })
	s.want(s.page.own.setProblem)
	if has("blog") {
		t.Fatal("a set with a folder that is not a full path was stored")
	}
	s.typeText("/home/ana/")
	s.press(key.NameReturn)
	s.await("the set is stored", func() bool { return has("blog") })
	if got := s.page.own.setName.Text(); got != "" {
		t.Fatalf("the field kept %q", got)
	}

	s.button("Remove the set site")
	s.button("Remove the set")
	s.await("the keeper refuses", func() bool { return !s.page.own.setBusy && s.page.own.setProblem != "" })
	s.want("The set site still holds variables. Remove them or move them to another set first.")
	if !has("site") {
		t.Fatal("a set that holds variables was removed")
	}
	s.button("Remove the set blog")
	s.button("Remove the set")
	s.await("the empty set is gone", func() bool { return !has("blog") })

	s.button("Copy references")
	s.await("the references are copied", func() bool { return s.toasted("References to the variables of hyperion are copied.") })
}

func TestAnEnvFileIsPreviewedByNameAndThenImported(t *testing.T) {
	s := newStage(t, stageOptions{})
	writeEnvFile(t)
	s.itself()
	s.scrollTo("Import a .env file")

	s.into("File")
	s.typeText("~/Work/site/missing.env")
	s.press(key.NameReturn)
	if !s.has("There is no file at ") {
		t.Fatalf("a missing file was not said: %q", s.page.own.fileNote)
	}
	bad := filepath.Join(os.Getenv("HOME"), "Work", "site", "bad.env")
	if err := os.WriteFile(bad, []byte("FIRST=1\nnot a line\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s.page.own.file.SetText("~/Work/site/bad.env")
	s.button("Read the names")
	s.want("Line 2 is not NAME=value.")

	s.page.own.file.SetText("~/Work/site/.env")
	s.button("Read the names")
	s.want("6 names in the file: 6 new, 0 already in Kura.")
	for _, secret := range []string{"sk_test_one", "two words", "three", "four"} {
		if s.has(secret) {
			t.Fatalf("the preview shows the value %q", secret)
		}
	}
	if got := s.described("STRIPE_SECRET_KEY"); got != "new" && !s.shows("new") {
		t.Fatalf("a new name is marked %q", got)
	}
	s.button("site")
	s.want("6 names in the file: 4 new, 2 already in Kura. Those already in Kura keep their values.")
	s.click("Replace values that are already in Kura", semantic.Switch)
	s.want("6 names in the file: 4 new, 2 already in Kura. Those already in Kura get the file's values.")
	s.button("Import 6 variables")
	s.await("the import is done", func() bool { return !s.page.own.importing && s.page.own.fileNote != "" })
	s.want("Added 4, updated 2, left 0 as they were.")
	if s.page.own.text != "" || len(s.page.own.names) != 0 {
		t.Fatal("the page kept the file after the import")
	}
	s.await("the lists show them", func() bool { _, ok := s.page.d.named(kindVariable, "TURNSTILE_SECRET"); return ok })
	if got := s.item(kindVariable, "TURNSTILE_SECRET").Set; got != "site" {
		t.Fatalf("an imported variable is in the set %q", got)
	}
}

func TestAFileThatWasReadIsForgottenOnRequestAndOnLock(t *testing.T) {
	s := newStage(t, stageOptions{})
	writeEnvFile(t)
	s.itself()
	s.scrollTo("Import a .env file")
	s.page.own.file.SetText("~/Work/site/.env")
	s.button("Read the names")
	s.button("Forget the file")
	if s.page.own.text != "" {
		t.Fatal("Forget kept the file")
	}
	s.button("Read the names")
	if s.page.own.text == "" {
		t.Fatal("the file was not read again")
	}
	s.button("Lock Kura now")
	s.await("Kura locks", func() bool { return s.store.Snapshot().Kura.Locked })
	if s.page.own.text != "" || len(s.page.own.names) != 0 {
		t.Fatal("the page kept the file past the lock")
	}
}

func TestSetupByKeyboardMakesTheStoreAndShowsTheCodeOnce(t *testing.T) {
	s := newStage(t, stageOptions{fresh: true})
	s.want("Choose a passphrase")
	s.want("Step 1 of 3")
	// the first thing typed lands in the first field without a press on it
	s.typeText("short")
	s.press(key.NameReturn)
	s.settle()
	if s.store.Snapshot().Kura.Exists {
		t.Fatal("a five-letter passphrase made a store")
	}
	s.typeText("a long walk by the river ")
	s.into("Type it again")
	s.typeText("something else")
	s.want("The two are not the same yet.")
	s.page.setup.entry.again.SetText("")
	s.typeText("a long walk by the river short")
	s.press(key.NameReturn)
	s.await("the store is made", func() bool { return s.page.setup.step == stepCode })
	code := s.page.setup.card.code
	if len(strings.Split(code, "-")) < 4 {
		t.Fatalf("the recovery code is %q", code)
	}
	for _, group := range strings.Split(code, "-") {
		if !s.has(group) {
			t.Fatalf("the group %s of the code is not on screen", group)
		}
	}
	s.want("Step 2 of 3")
	s.button("Continue")
	if s.page.setup.step != stepCode {
		t.Fatal("Continue went on before the code was said to be saved")
	}
	s.click("I saved it somewhere safe", semantic.Switch)
	s.button("Continue")
	if s.page.setup.step != stepDone || s.page.setup.card.code != "" {
		t.Fatal("the flow did not finish, or kept the code")
	}
	s.want("Kura is ready")
	s.button("Add a key")
	s.await("the draft opens", func() bool { return s.page.view == viewDraft && s.page.draft.kind == kindKey })
	s.want("Add a key")
}

func TestSetupEndsInAnOpenEmptyKura(t *testing.T) {
	s := newStage(t, stageOptions{fresh: true})
	s.into("Passphrase")
	s.typeText("a long walk by the river")
	s.into("Type it again")
	s.typeText("a long walk by the river")
	s.button("Create Kura")
	s.await("the store is made", func() bool { return s.page.setup.step == stepCode })
	s.button("Copy the code")
	if !s.toasted("Recovery code copied.") {
		t.Fatalf("nothing said the code was copied: %v", s.toasts)
	}
	s.click("I saved it somewhere safe", semantic.Switch)
	s.button("Continue")
	s.button("Open Kura")
	s.await("the lists are read", func() bool { return s.page.d.loaded })
	s.want("No variables yet")
	s.button("Add a variable")
	s.await("the draft opens", func() bool { return s.page.view == viewDraft && s.page.draft.kind == kindVariable })
	s.want("Kura itself")
}

func TestSetupLeadsStraightToTheImport(t *testing.T) {
	s := newStage(t, stageOptions{fresh: true})
	writeEnvFile(t)
	s.typeText("a long walk by the river")
	s.into("Type it again")
	s.typeText("a long walk by the river")
	s.press(key.NameReturn)
	s.await("the store is made", func() bool { return s.page.setup.step == stepCode })
	s.click("I saved it somewhere safe", semantic.Switch)
	s.button("Continue")
	s.button("Import a .env file")
	s.await("the lists are read", func() bool { return s.page.d.loaded })
	// the import is the first thing on the pane, with no scrolling to find it
	s.into("File")
	s.typeText("~/Work/site/.env")
	s.press(key.NameReturn)
	s.want("6 names in the file: 6 new, 0 already in Kura.")
	s.button("Import 6 variables")
	s.await("the import is done", func() bool { return !s.page.own.importing && s.page.own.fileNote != "" })
	s.want("Added 6, updated 0, left 0 as they were.")
}

func TestTurningOniOffForgetsWhatThePageHeld(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.unlock()
	s.button("Keys")
	s.button("GITHUB_TOKEN")
	s.button("Reveal")
	s.prove()
	s.await("the value is shown", func() bool { return s.page.reveal.value() != "" })
	if err := s.daemon.TurnOff(t.Context()); err != nil {
		t.Fatal(err)
	}
	s.await("Oni is off", func() bool { return s.store.Snapshot().Phase != conn.Ready })
	if err := s.daemon.TurnOn(t.Context()); err != nil {
		t.Fatal(err)
	}
	s.await("Oni is back", func() bool { snap := s.store.Snapshot(); return snap.Phase == conn.Ready && snap.Loaded })
	s.settle()
	if s.store.Snapshot().KuraOpen {
		t.Fatal("the proof outlived the link")
	}
	if s.page.reveal.value() != "" || s.page.d.open {
		t.Fatal("the page kept a value or its lists after Oni went off")
	}
	s.wantNot("GITHUB_TOKEN")
	if _, ok := s.control("Passphrase", semantic.Editor); !ok {
		t.Fatal("the page does not ask for the passphrase again")
	}
}

func TestANarrowStageTakesTurnsBetweenTheListAndTheWork(t *testing.T) {
	s := newStage(t, stageOptions{size: image.Pt(700, 560)})
	s.unlock()
	s.want("DATABASE_URL")
	s.wantNot("Where it may be used")
	s.button("Keys")
	s.button("CEREBRAS_API_KEY")
	s.want("Where it may be used")
	if _, ok := s.control("Find in keys", semantic.Editor); ok {
		t.Fatal("the list is still drawn beside the work pane")
	}
	s.button("Keys")
	s.want("ANTHROPIC_API_KEY")
	s.wantNot("Where it may be used")

	// Escape is the way back from the work pane too
	s.button("CEREBRAS_API_KEY")
	s.want("Where it may be used")
	s.press(key.NameEscape)
	s.wantNot("Where it may be used")
	s.want("ANTHROPIC_API_KEY")
	s.button("Kura itself")
	s.want("Locking")
	s.press(key.NameEscape)
	s.wantNot("Locking")
	s.want("ANTHROPIC_API_KEY")
}

func TestAnItemSaysWhoHoldsItsStandingPermission(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.unlock()
	s.button("Keys")
	s.button("GITHUB_TOKEN")
	s.scrollInto("May be sent to api.github.com")
	s.want("Given to omp for its session, 25 min ago")
}

// the window calls Leave on a page that says it has something to drop
var _ pages.Leaver = (*Page)(nil)

func TestLeavingThePageDropsWhatWasRevealedAndKeepsANewRecoveryCode(t *testing.T) {
	s := newStage(t, stageOptions{})
	writeEnvFile(t)
	s.unlock()
	s.button("Logins")
	s.button("GitHub")
	s.button("Show the code")
	s.prove()
	s.await("the code is shown", func() bool { return s.page.reveal.value() != "" })
	if s.page.reveal.passphrase() == "" {
		t.Fatal("the passphrase for the next code is not remembered while the code is shown")
	}
	s.page.Leave()
	if s.page.reveal.value() != "" || s.page.reveal.passphrase() != "" {
		t.Fatal("the code or the passphrase outlived the page being shown")
	}
	s.frame()
	s.settle()
	if got := s.described("One-time code"); got != "six digits, new every 30 s" {
		t.Fatalf("back on the page the plate reads %q", got)
	}

	s.button("Kura itself")
	s.scrollTo("Import a .env file")
	s.page.own.file.SetText("~/Work/site/.env")
	s.button("Read the names")
	if s.page.own.text == "" {
		t.Fatal("the file was not read")
	}
	s.page.Leave()
	if s.page.own.text != "" || len(s.page.own.names) != 0 {
		t.Fatal("the file's text outlived the page being shown")
	}

	s.page.own.sheet = widgets.Sheet{Max: sheetMax}
	s.frame()
	s.settle()
	s.button("Make a new code")
	s.prove()
	s.await("the new code is shown", func() bool { return s.page.fresh.dialog.Open && s.page.fresh.card.code != "" })
	s.page.Leave()
	if !s.page.fresh.dialog.Open || s.page.fresh.card.code == "" {
		t.Fatal("a recovery code that is shown only once was dropped by leaving the page")
	}
}

func TestARevealCountsDownAndThenThePageIsStill(t *testing.T) {
	s := newStage(t, stageOptions{motion: true})
	s.unlock()
	s.button("Keys")
	s.button("GITHUB_TOKEN")
	s.button("Reveal")
	s.prove()
	s.await("the value is shown", func() bool { return s.page.reveal.value() != "" })
	// the countdown draws while the value is out, and nothing after it is sealed
	if frames := s.idleFrames(0, 19*time.Second); frames < 19 || frames > 200 {
		t.Errorf("the countdown asked for %d frames in nineteen seconds", frames)
	}
	if frames := s.idleFrames(3*time.Second, 30*time.Second); frames != 0 {
		t.Errorf("the page asked for %d frames in thirty seconds after sealing", frames)
	}
	if s.page.reveal.value() != "" {
		t.Fatal("the value outlived its twenty seconds")
	}
}

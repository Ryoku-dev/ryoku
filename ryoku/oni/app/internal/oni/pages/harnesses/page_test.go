package harnesses

import (
	"errors"
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/semantic"

	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/wire"
)

func TestTheListShowsEveryHarnessAndThePaneTheOneOniUses(t *testing.T) {
	s := newStage(t, stageOptions{})
	for _, name := range []string{"Oh My Pi", "Claude Code", "Codex", "Pi", "Hermes"} {
		if _, ok := s.control(name, semantic.Button); !ok {
			t.Fatalf("%s has no row; there is: %s", name, strings.Join(s.names(), " | "))
		}
	}
	s.want("omp   driver omp   version 0.31.2")
	s.want("Oni's asks run here")
	s.want("Wired to the Gate")
}

func TestARowIsOpenedByPointerAndByTheArrowKeys(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.click("Claude Code", semantic.Button)
	s.want("claude   driver claude   version 2.4.11")
	// the pressed row holds the keyboard, and the arrows carry it along the list
	s.press(key.NameDownArrow, 0)
	s.want("codex   driver codex   version 0.58.0")
	s.want("Gate entry changed by hand")
	s.press(key.NameEnd, 0)
	s.want("hermes   driver hermes   not installed")
	s.press(key.NameUpArrow, 0)
	s.want("pi   driver pi   version 0.19.4")
	s.press(key.NameHome, 0)
	s.want("Oni's asks run here")
}

func TestConnectingWiresAndDisconnectingUndoesIt(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.click("Pi", semantic.Button)
	s.want("An older Oni integration is installed; refresh Pi to update it.")
	s.use("Connect again", semantic.Button)
	s.await("Pi is connected", func() bool { return s.asked("pi").Connected == wire.ConnectedYes })
	if h := s.asked("pi"); !h.Wired || h.WireState != wire.WireOn {
		t.Fatalf("connecting with the Gate on left Pi wired %v, %s", h.Wired, h.WireState)
	}
	s.want("Wired to the Gate")
	s.use("Disconnect", semantic.Button)
	s.await("Pi is disconnected", func() bool { return s.asked("pi").Connected == wire.ConnectedNo })
	s.want("Not connected")
	s.want("Not written yet.")
}

func TestAFirstRunFindsTheAgentsAndHasTouchedNone(t *testing.T) {
	s := newStage(t, stageOptions{fresh: true})
	if got := s.status().Harness.ID; got != "" {
		t.Fatalf("a first run already runs its asks on %q", got)
	}
	// no harness is Oni's yet, so the pane opens on the first of the list
	s.want("omp   driver omp   version 0.31.2")
	s.want("Not connected")
	s.want("Not written yet.")
	if s.shows("Oni's asks run here") {
		t.Fatal("a first run marks a harness as the one Oni uses")
	}
	s.reach("Use this harness for Oni", semantic.Button)
	s.want("Oni has no harness to run its asks on. Choose Oh My Pi and it answers them.")
	s.use("Connect", semantic.Button)
	s.await("Oh My Pi is connected", func() bool { return s.asked("omp").Connected == wire.ConnectedYes })
	s.use("Use this harness for Oni", semantic.Button)
	s.await("Oh My Pi answers", func() bool { return s.status().Harness.ID == "omp" })
	s.want("Oni's asks run here")
}

func TestAConnectWithTheGateOffConnectsWithoutWiring(t *testing.T) {
	s := newStage(t, stageOptions{})
	off := false
	done := false
	s.store.GateSet(wire.GateSetArgs{On: &off}, func(err error) {
		if err != nil {
			t.Error(err)
		}
		done = true
	})
	s.await("the Gate is off", func() bool { return done && !s.store.Snapshot().Gate.On })
	s.click("Pi", semantic.Button)
	s.use("Connect again", semantic.Button)
	s.await("Pi is connected", func() bool { return s.asked("pi").Connected == wire.ConnectedYes })
	if _, ok := s.control("Connect again", semantic.Button); ok {
		t.Fatal("the page still offers Connect again after the daemon connected Pi")
	}
	s.want("~/.pi/agent/extensions/ryoku-oni.ts")
	s.want("Everything here is as Oni wrote it.")
	s.reach("Open Models", semantic.Button)
	s.want("The Gate is off, so nothing is written into this harness's settings.")
	s.click("Open Models", semantic.Button)
	if !slices.Contains(s.went, "models") {
		t.Fatalf("Open Models went to %v", s.went)
	}
}

func TestAFailingOpSaysWhyNextToItsControl(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.click("Codex", semantic.Button)
	s.use("Disconnect", semantic.Button)
	s.await("the refusal shows", func() bool { return s.shows("was edited by hand, so Oni leaves it alone.") })
	if h := s.asked("codex"); h.Connected != wire.ConnectedYes {
		t.Fatalf("a refused disconnect left Codex %s", h.Connected)
	}
	// the control is still there to press again
	if _, ok := s.control("Disconnect", semantic.Button); !ok {
		t.Fatal("the Disconnect plaque is gone after a refusal")
	}
}

func TestAHarnessThatIsNotInstalledSaysSoAndComesAliveAfterACheck(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.click("Hermes", semantic.Button)
	s.want("Not found on this machine")
	s.want("Install Hermes so that the command above is on PATH, then check again.")
	// a plaque that cannot work does nothing when pressed
	s.click("Connect", semantic.Button)
	s.settle()
	if h := s.asked("hermes"); h.Connected != wire.ConnectedNo {
		t.Fatalf("Connect on a harness that is not installed left it %s", h.Connected)
	}

	s.daemon.SetHarness("hermes", func(h *wire.Harness) { h.Installed, h.Version, h.Note = true, "0.9.2", "" })
	s.click("Check again", semantic.Button)
	s.await("the check found Hermes", func() bool { return s.shows("Version 0.9.2") })
	s.click("Connect", semantic.Button)
	s.await("Hermes holds Oni's files", func() bool { return s.asked("hermes").Connected == wire.ConnectedPartial })
	// the step only the reader can take is spelled out
	s.want("run `hermes plugins enable ryoku-oni`")
	s.daemon.SetHarness("hermes", func(h *wire.Harness) { h.Connected, h.Note = wire.ConnectedYes, "" })
	s.click("Check again", semantic.Button)
	s.await("the plugin counts as enabled", func() bool { return !s.shows("run `hermes plugins enable ryoku-oni`") })
	s.want("~/.hermes/skills/ryoku-oni/SKILL.md")
}

func TestUseThisHarnessHandsOnisAsksOver(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.click("Claude Code", semantic.Button)
	s.want("Oni runs its asks on Oh My Pi.")
	s.use("Use this harness for Oni", semantic.Button)
	s.await("Claude Code answers", func() bool { return s.status().Harness.ID == "claude" })
	// both are wired, so the Gate route in use is one Claude Code offers too and is kept
	if h := s.asked("claude"); h.Model != "oni/smart" {
		t.Fatalf("the switch left the model %q", h.Model)
	}
	if got := s.status().Thinking; got != "medium" {
		t.Fatalf("the switch changed the thinking level to %q", got)
	}
	s.want("Oni's asks run here")
	s.reach("Model: Smart", semantic.Button)

	// Codex offers no model of that name: the daemon starts it on its own default, and the level goes with the model
	s.click("Codex", semantic.Button)
	s.use("Use this harness for Oni", semantic.Button)
	s.await("Codex answers", func() bool { return s.status().Harness.ID == "codex" })
	if h := s.asked("codex"); h.Model != "" {
		t.Fatalf("Codex was handed the model %q of another harness", h.Model)
	}
	if got := s.status().Thinking; got != "" {
		t.Fatalf("the thinking level %q of another harness's model stayed", got)
	}
	s.want("Codex lists no models to choose from, so it answers on its own default.")
}

func TestUseIsHeldBackUntilTheHarnessIsConnected(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.click("Pi", semantic.Button)
	s.reach("Use this harness for Oni", semantic.Button)
	s.want("Connect Pi first: without Oni's skill it does not know Oni's tools.")
	s.click("Use this harness for Oni", semantic.Button)
	s.settle()
	if got := s.status().Harness.ID; got != "omp" {
		t.Fatalf("a held-back plaque switched Oni to %q", got)
	}
}

func TestTheModelIsChosenByTypingAndByPointer(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.use("Model: Smart", semantic.Button)
	s.want("Model for Oh My Pi")
	// the search field holds the keyboard from the start
	s.typeText("haiku")
	if _, ok := s.control("Claude Haiku 4.5", semantic.Button); !ok {
		t.Fatalf("typing did not find the model; there is: %s", strings.Join(s.names(), " | "))
	}
	if _, ok := s.control("Fast", semantic.Button); ok {
		t.Fatal("typing left a model in the list that does not match")
	}
	s.press(key.NameReturn, 0)
	s.await("the model is set", func() bool { return s.asked("omp").Model == "anthropic/claude-haiku-4-5" })
	if s.page.picker.dialog.Open {
		t.Fatal("the picker stayed open after a choice")
	}
	if got := s.status().Thinking; got != "medium" {
		t.Fatalf("choosing a model changed the thinking level to %q", got)
	}

	s.use("Model: Claude Haiku 4.5", semantic.Button)
	s.typeText("fast")
	s.click("Fast", semantic.Button)
	s.await("the model is set", func() bool { return s.asked("omp").Model == "oni/fast" })

	// Escape leaves without a choice
	s.use("Model: Fast", semantic.Button)
	s.typeText("opus")
	s.press(key.NameEscape, 0)
	s.press(key.NameEscape, 0)
	s.settle()
	if s.page.picker.dialog.Open {
		t.Fatal("Escape did not close the picker")
	}
	if got := s.asked("omp").Model; got != "oni/fast" {
		t.Fatalf("leaving the picker chose %q", got)
	}
}

func TestTheArrowKeysMoveThroughThePickerAndReturnChooses(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.use("Model: Smart", semantic.Button)
	// from Smart, down to Local, down again past the group's name to the first of the harness's own
	s.press(key.NameDownArrow, 0)
	s.press(key.NameDownArrow, 0)
	s.press(key.NameReturn, 0)
	s.await("the model is set", func() bool { return s.asked("omp").Model == "anthropic/claude-sonnet-4-5" })
}

func TestTheThinkingLevelIsSetFromItsSegments(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.use("High", semantic.Button)
	s.await("thinking is high", func() bool { return s.status().Thinking == "high" })
	if got := s.asked("omp").Model; got != "oni/smart" {
		t.Fatalf("setting the thinking level changed the model to %q", got)
	}
}

func TestTheShieldSwitchAndWhatItLetsThrough(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.use("Run Oh My Pi in the shield", semantic.Button)
	s.await("the shield is off for omp", func() bool { h := s.asked("omp"); return h.Shield != nil && !*h.Shield })
	s.want("Runs unconfined")

	s.use("Add a variable", semantic.Button)
	s.typeText("1BAD")
	s.press(key.NameReturn, 0)
	s.settle()
	if env := s.asked("omp").Env; slices.Contains(env, "1BAD") {
		t.Fatalf("a name the daemon refuses was sent: %v", env)
	}
	s.press(key.NameEscape, 0)
	s.use("Add a variable", semantic.Button)
	s.typeText("HTTPS_PROXY")
	s.press(key.NameReturn, 0)
	s.await("the variable is passed in", func() bool { return slices.Contains(s.asked("omp").Env, "HTTPS_PROXY") })

	s.use("Stop passing PI_CODING_AGENT_DIR in", semantic.Button)
	s.await("the variable is gone", func() bool { return !slices.Contains(s.asked("omp").Env, "PI_CODING_AGENT_DIR") })

	s.use("Add a folder", semantic.Button)
	s.typeText("~/.local/share/omp")
	s.press(key.NameReturn, 0)
	s.await("the folder may be written", func() bool { return slices.Contains(s.asked("omp").StateDirs, "~/.local/share/omp") })
}

func TestEachInstalledFileShowsItsOwnState(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.want("~/.omp/agent/skills/ryoku-oni/SKILL.md")
	if s.shows("Changed by hand") || s.shows("Missing") {
		t.Fatal("a file as Oni wrote it is shown as needing a look")
	}
	s.want("Everything here is as Oni wrote it.")
	s.daemon.SetHarness("omp", func(h *wire.Harness) {
		h.Connected = wire.ConnectedConflict
		h.Files = []wire.HarnessFile{
			{Path: "~/.omp/agent/skills/ryoku-oni", State: wire.FileIntact},
			{Path: "~/.omp/agent/skills/ryoku-oni/SKILL.md", State: wire.FileChanged},
			{Path: "~/.omp/agent/extensions/ryoku-oni.ts", State: wire.FileMissing},
		}
	})
	s.click("Check every harness again", semantic.Button)
	s.await("the hook is shown as gone", func() bool { return s.shows("Missing") })
	s.want("Changed by hand")
	// the files that are intact say nothing of themselves, and no line claims all of them are
	if s.shows("as Oni wrote it") {
		t.Fatal("an intact file is labelled beside the two that differ")
	}
}

func TestTheHarnesssOwnFoldersAreGivenAndTheProviderIsTheDaemons(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.want("The Gate")
	s.reach("Add a folder", semantic.Button)
	s.want("~/.omp, which Oh My Pi keeps its own state in")
	if _, ok := s.control("Stop letting it write ~/.omp", semantic.Button); ok {
		t.Fatal("a folder the driver gives can be taken away")
	}
	if _, ok := s.control("Stop letting it write ~/.cache/omp", semantic.Button); !ok {
		t.Fatal("a folder the reader added cannot be taken away")
	}
	// naming a given folder again adds nothing
	s.click("Add a folder", semantic.Button)
	s.typeText("~/.omp")
	s.press(key.NameReturn, 0)
	s.settle()
	s.want("That one is already in the list.")
	if dirs := s.asked("omp").StateDirs; slices.Contains(dirs, "~/.omp") {
		t.Fatalf("a given folder was sent as an added one: %v", dirs)
	}
}

func TestAHandEditedGateEntryIsShownAndClearsAfterACheck(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.click("Codex", semantic.Button)
	// the picture of the path says it where the wire is cut
	s.want("Changed by hand")
	s.reach("Show file", semantic.Button)
	s.want("was changed by hand, so Oni leaves the file alone.")
	s.click("Show file", semantic.Button)
	if len(s.revealed) != 1 || !strings.HasSuffix(s.revealed[0], ".codex/oni.config.toml") {
		t.Fatalf("Show file asked for %v", s.revealed)
	}
	// the file manager not starting is said under the plaque
	s.page.reveal = func(string) error { return errors.New("No file manager could be started for that folder.") }
	s.click("Show file", semantic.Button)
	s.want("No file manager could be started for that folder.")

	// the reader takes the entry out by hand; the page hears of it when it checks
	s.daemon.SetHarness("codex", func(h *wire.Harness) { h.WireState, h.Note = wire.WireOff, "" })
	s.click("Check again", semantic.Button)
	s.await("the conflict is gone", func() bool { return s.shows("Not wired yet.") })
	s.use("Wire it now", semantic.Button)
	s.await("Codex is wired", func() bool { return s.asked("codex").WireState == wire.WireOn })
	s.reach("Show file", semantic.Button)
	s.want("Wired. What Codex sends to a model goes through the Gate.")
	s.want("~/.codex/oni.config.toml.oni-backup")
}

func TestATestShowsItsStepsThenItsAnswerAndTime(t *testing.T) {
	s := newStage(t, stageOptions{pace: 60 * time.Millisecond})
	s.use("Send a test ask", semantic.Button)
	s.await("the second step shows while the harness is asked", func() bool {
		return s.shows("Waiting for Oh My Pi to answer.") && s.page.work.test.runs["omp"].running
	})
	if _, ok := s.control("Stop the test", semantic.Button); !ok {
		t.Fatal("a running test offers no way to stop it")
	}
	s.await("the answer shows", func() bool { return s.shows("1.84 s") })
	s.want("OK")
	s.want("Asking Oh My Pi for a one-word answer.")
	if _, ok := s.control("Test again", semantic.Button); !ok {
		t.Fatal("a finished test cannot be run again")
	}
}

func TestATestCanBeStoppedAndAFailedOneSaysWhy(t *testing.T) {
	s := newStage(t, stageOptions{pace: 400 * time.Millisecond})
	s.use("Send a test ask", semantic.Button)
	s.await("the test runs", func() bool { return s.shows("Asking Oh My Pi for a one-word answer.") })
	s.use("Stop the test", semantic.Button)
	s.want("Stopped before an answer came.")

	s.click("Hermes", semantic.Button)
	s.use("Send a test ask", semantic.Button)
	s.await("the failure shows", func() bool { return s.shows("No answer") })
	s.want("Hermes is not installed or not on PATH.")
}

func TestTheSetupPromptIsCopied(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.use("Copy the setup prompt", semantic.Button)
	s.settle()
	_, content, ok := s.router.WriteClipboard()
	if !ok || !strings.Contains(string(content), "ryoni harness register") || !strings.Contains(string(content), "the omp harness") {
		t.Fatalf("the clipboard holds %q", content)
	}
	if !slices.Contains(s.toasts, "The setup prompt is on the clipboard.") {
		t.Fatalf("copying said %v", s.toasts)
	}
}

func TestAddingAHarnessByPointerAndKeys(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.click("Add a harness", semantic.Button)
	s.want("Behaves like")
	// the name field holds the keyboard, and the id follows the name
	s.typeText("Aider Chat")
	if got := s.page.add.id.Text(); got != "aider-chat" {
		t.Fatalf("the id did not follow the name: %q", got)
	}
	s.click("Command", semantic.Editor)
	s.typeText("aider")
	s.press(key.NameReturn, 0)
	s.await("the harness is registered", func() bool { return s.asked("aider-chat").ID != "" })
	if h := s.asked("aider-chat"); h.Name != "Aider Chat" || h.Command != "aider" || h.Driver != "generic" {
		t.Fatalf("registered %+v", h.HarnessRecord)
	}
	if s.page.add.dialog.Open {
		t.Fatal("the dialog stayed open after the harness was added")
	}
	// the new one is in the list and in the work pane, and an agent Oni does not know is never wired
	if _, ok := s.control("Aider Chat", semantic.Button); !ok {
		t.Fatal("the new harness has no row")
	}
	s.want("aider-chat   driver generic   version 1.0.0")
	s.want("Never wired")
}

func TestTheAddDialogRefusesWhatTheDaemonWould(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.click("Add a harness", semantic.Button)
	s.typeText("omp")
	s.click("Command", semantic.Editor)
	s.typeText("omp")
	s.want("A harness with the id omp is already registered.")
	s.click("Add the harness", semantic.Button)
	s.settle()
	if !s.page.add.dialog.Open {
		t.Fatal("the dialog closed on a record it had marked as wrong")
	}
	if h := s.asked("omp"); h.Name != "Oh My Pi" {
		t.Fatalf("the registered harness was replaced: %+v", h.HarnessRecord)
	}

	// the advanced fields are behind the disclosure and are sent with the record
	s.click("Cancel", semantic.Button)
	s.click("Add a harness", semantic.Button)
	s.typeText("Goose")
	s.click("Command", semantic.Editor)
	s.typeText("goose")
	s.click("Codex", semantic.Button)
	s.click("Advanced", semantic.Button)
	// the Agent Client Protocol fields come first, so the recipe is below them in the dialog
	s.wheel(image.Pt(s.size.X/2, s.size.Y/2), 400)
	s.click("Arguments of a one-shot run", semantic.Editor)
	s.typeText("run --json -")
	s.click("Add the harness", semantic.Button)
	s.await("the harness is registered", func() bool { return s.asked("goose").ID != "" })
	if h := s.asked("goose"); h.Driver != "codex" || !slices.Equal(h.RunArgs, []string{"run", "--json", "-"}) {
		t.Fatalf("registered %+v", h.HarnessRecord)
	}
}

func TestALostDaemonFailsTheAddInTheDialog(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.click("Add a harness", semantic.Button)
	s.typeText("Aider")
	s.click("Command", semantic.Editor)
	s.typeText("aider")
	s.daemon.Crash()
	s.await("the link is lost", func() bool { return s.store.Snapshot().Phase == conn.Lost })
	s.click("Add the harness", semantic.Button)
	s.await("the failure shows in the dialog", func() bool { return s.page.add.failure != "" })
	s.want(s.page.add.failure)
	if !s.page.add.dialog.Open {
		t.Fatal("the dialog closed although nothing was added")
	}
}

func TestRemovingAsksFirstAndARefusalKeepsTheHarness(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.click("Pi", semantic.Button)
	s.use("Remove Pi", semantic.Button)
	s.want("Remove Pi?")
	if h := s.asked("pi"); h.ID == "" {
		t.Fatal("Pi was removed before the reader confirmed")
	}
	s.click("Remove", semantic.Button)
	s.await("Pi is gone", func() bool { return s.asked("pi").ID == "" })
	if _, ok := s.control("Pi", semantic.Button); ok {
		t.Fatal("the removed harness still has a row")
	}
	if !slices.Contains(s.toasts, "Pi was removed.") {
		t.Fatalf("removing said %v", s.toasts)
	}

	s.click("Codex", semantic.Button)
	s.use("Remove Codex", semantic.Button)
	s.click("Remove", semantic.Button)
	s.await("the refusal shows", func() bool { return s.shows("was edited by hand, so Oni leaves it alone.") })
	if _, ok := s.control("Codex", semantic.Button); !ok {
		t.Fatal("a refused removal took the row away")
	}
}

func TestOniSwitchedOffAndOnAgainBringsThePageBack(t *testing.T) {
	s := newStage(t, stageOptions{pace: 300 * time.Millisecond})
	s.use("Send a test ask", semantic.Button)
	s.await("the test runs", func() bool { return s.shows("Asking Oh My Pi for a one-word answer.") })
	s.store.SetOn(false, nil)
	s.await("Oni is off", func() bool { return s.store.Snapshot().Phase == conn.Off })
	if _, ok := s.control("Oh My Pi", semantic.Button); ok {
		t.Fatal("the page is drawn while Oni is off")
	}
	s.store.SetOn(true, nil)
	s.await("Oni is on again", func() bool { return s.store.Snapshot().Phase == conn.Ready })
	s.await("the list is back", func() bool { _, ok := s.control("Claude Code", semantic.Button); return ok })
	// the test that was cut off does not stay running forever
	s.await("the cut-off test ended", func() bool { return !s.page.work.test.runs["omp"].running })
	s.click("Claude Code", semantic.Button)
	s.want("claude   driver claude   version 2.4.11")
}

func TestANarrowWindowShowsOnePaneAtATime(t *testing.T) {
	s := newStage(t, stageOptions{size: image.Pt(760, 560)})
	if s.shows("driver omp") {
		t.Fatal("a narrow window shows the work pane beside the list")
	}
	s.click("Codex", semantic.Button)
	s.want("codex   driver codex   version 0.58.0")
	if _, ok := s.control("Claude Code", semantic.Button); ok {
		t.Fatal("the list is still drawn under the work pane")
	}
	s.click("All harnesses", semantic.Button)
	if _, ok := s.control("Claude Code", semantic.Button); !ok {
		t.Fatal("the way back did not return to the list")
	}
}

func TestARouteOpensAHarnessASectionThePickerAndTheDialog(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.page.Route("codex/gate")
	s.draw()
	s.settle()
	if s.page.current != "codex" {
		t.Fatalf("the route opened %q", s.page.current)
	}
	if _, ok := s.control("Show file", semantic.Button); !ok {
		t.Fatal("the route did not bring the Gate section into view")
	}
	s.page.Route("omp/models")
	s.draw()
	s.settle()
	s.want("Model for Oh My Pi")
	s.page.Route("")
	s.draw()
	s.settle()
	if s.page.picker.dialog.Open {
		t.Fatal("the empty route left the picker open")
	}
	s.page.Route("add")
	s.draw()
	s.settle()
	s.want("Behaves like")
	// a harness that is not registered leaves the page where it was
	s.page.Route("nobody")
	s.draw()
	s.settle()
	if s.page.current != "omp" {
		t.Fatalf("an unknown route moved the pane to %q", s.page.current)
	}
}

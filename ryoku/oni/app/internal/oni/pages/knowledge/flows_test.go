package knowledge

import (
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/semantic"

	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/demo"
	"ryoku/oni/wire"
)

// roots are the folders the daemon says Prowl has indexed.
func roots(s *stage) []string {
	s.t.Helper()
	read, ok := parseReport(ask[wire.ProwlResult](s, wire.OpProwlStatus, wire.Empty{}).Report)
	if !ok {
		s.t.Fatal("the daemon's Prowl report could not be read")
	}
	var out []string
	for _, p := range read.Projects {
		out = append(out, p.Root)
	}
	return out
}

func has(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

func TestThePageShowsWhatProwlReports(t *testing.T) {
	s := newStage(t, stageOptions{before: func(d *demo.Daemon) { d.LoseProwlFolder("/home/ana/Work/old-dotfiles") }})
	s.await("the projects are listed", func() bool { return s.shows("hyperion") })
	// the figures are Prowl's own sums, not the page's guess
	for label, value := range map[string]string{
		"Tokens spared": "1.9M", "Questions answered": "3,412", "Per answer": "553",
	} {
		if said := s.says(label); !strings.HasPrefix(said, value+" ") {
			t.Errorf("%s reads %q, want it to start with %q", label, said, value)
		}
	}
	if said := s.says("hyperion"); said != "6,841 files, 91,207 symbols, indexed 18 min ago" {
		t.Errorf("hyperion's row reads %q", said)
	}
	if said := s.says("ryoku-site"); !strings.HasSuffix(said, "indexed yesterday") {
		t.Errorf("ryoku-site's row reads %q", said)
	}
	// a root Prowl can no longer read stays on the list and says why, in words
	if said := s.says("old-dotfiles"); said != "This folder is no longer there." {
		t.Errorf("the lost project's row reads %q", said)
	}
	if said := s.says("Prowl at"); said != "/usr/bin/prowl" {
		t.Errorf("where Prowl is reads %q", said)
	}
}

func TestIndexingAFolderAddsItsRow(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.click("Index a folder", semantic.Editor)
	s.typeText("/home/ana/Work/notes")
	s.click("Index", semantic.Button)
	s.await("the new project is listed", func() bool { return s.shows("Prowl indexed /home/ana/Work/notes.") })
	if _, ok := s.control("notes", semantic.ClassOp(0)); !ok {
		t.Fatalf("the table has no row for the new project: %s", strings.Join(s.names(), " | "))
	}
	if !has(roots(s), "/home/ana/Work/notes") {
		t.Fatal("the daemon does not list the folder the page said it indexed")
	}
	if text := s.page.prowl.field.Text(); text != "" {
		t.Errorf("the field still holds %q after its folder was indexed", text)
	}

	// the same folder again: nothing new, and the page says so instead of pretending
	s.click("Index a folder", semantic.Editor)
	s.typeText("/home/ana/Work/notes")
	s.press(key.NameReturn, 0)
	s.await("the page says the folder is known", func() bool { return s.shows("Prowl already keeps /home/ana/Work/notes indexed.") })
	if got := roots(s); len(got) != 4 {
		t.Errorf("the daemon lists %d projects after the same folder was indexed twice, want 4", len(got))
	}
}

func TestIndexingByKeyboardAlone(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.focusOn("folder")
	// a path under the home folder may be typed the short way
	s.typeText("~/Work/site")
	s.press(key.NameReturn, 0)
	home := s.page.prowl.folder()
	s.await("the folder is indexed", func() bool { return has(roots(s), home+"/Work/site") })
	s.want("Prowl indexed ~/Work/site.")
}

func TestARefusedIndexSaysWhyBesideTheField(t *testing.T) {
	s := newStage(t, stageOptions{})
	before := roots(s)

	s.click("Index", semantic.Button)
	s.want("Type the folder's path first.")

	s.click("Index a folder", semantic.Editor)
	s.typeText("Work/notes")
	s.click("Index", semantic.Button)
	s.want("Indexing needs the folder's full path, such as /home/you/project.")

	// typing again takes back what was said about the last path
	s.click("Index a folder", semantic.Editor)
	s.typeText("x")
	s.wantNot("Indexing needs the folder's full path")

	s.page.prowl.field.SetText("/home/ana/Work/notes.txt")
	s.click("Index", semantic.Button)
	s.await("the daemon's refusal shows", func() bool { return s.shows("/home/ana/Work/notes.txt is not a directory.") })
	if text := s.page.prowl.field.Text(); text != "/home/ana/Work/notes.txt" {
		t.Errorf("a refused path was taken out of the field: it holds %q", text)
	}

	s.daemon.FailSystem(wire.OpProwlIndex, "Prowl could not index /home/ana/Work/notes: exit status 1")
	s.page.prowl.field.SetText("/home/ana/Work/notes")
	s.click("Index", semantic.Button)
	s.await("the failure shows", func() bool { return s.shows("Prowl could not index /home/ana/Work/notes: exit status 1") })
	if after := roots(s); len(after) != len(before) {
		t.Errorf("a refused index changed the list: %v", after)
	}
	// and it works again once the cause is gone
	s.daemon.FailSystem(wire.OpProwlIndex, "")
	s.click("Index", semantic.Button)
	s.await("the folder is indexed", func() bool { return has(roots(s), "/home/ana/Work/notes") })
}

func TestIndexIsHeldWhileProwlWorks(t *testing.T) {
	s := newStage(t, stageOptions{pace: 150 * time.Millisecond})
	s.click("Index a folder", semantic.Editor)
	s.typeText("/home/ana/Work/notes")
	s.click("Index", semantic.Button)
	s.want("Prowl is reading the folder. A first index can take half a minute.")
	if node, ok := s.control("Index", semantic.Button); !ok || !node.Desc.Disabled {
		t.Error("the Index plaque can be pressed again while Prowl works")
	}
	s.await("Prowl finishes", func() bool { return s.shows("Prowl indexed /home/ana/Work/notes.") })
	if got := roots(s); len(got) != 4 {
		t.Errorf("the daemon lists %d projects, want 4", len(got))
	}
}

func TestAMachineWithoutProwl(t *testing.T) {
	s := newStage(t, stageOptions{before: func(d *demo.Daemon) { d.SetProwlInstalled(false) }})
	s.await("the page says Prowl is missing", func() bool { return s.shows("Prowl is not on this machine") })
	// nothing that needs Prowl is offered
	if _, ok := s.control("Index", semantic.Button); ok {
		t.Error("the page offers to index a folder on a machine without Prowl")
	}
	if _, ok := s.control("Index a folder", semantic.Editor); ok {
		t.Error("the page shows the folder field on a machine without Prowl")
	}
	// the rest of the page does not depend on Prowl
	s.want("Why is the fan loud right now?")

	s.daemon.SetProwlInstalled(true)
	s.click("Check again", semantic.Button)
	s.await("the projects are listed", func() bool { return s.shows("hyperion") })
	s.wantNot("Prowl is not on this machine")
}

func TestTheSkillSheetOpensCopiesAndCloses(t *testing.T) {
	s := newStage(t, stageOptions{})
	text := ask[wire.Text](s, wire.OpHarnessSkill, wire.Empty{}).Text
	s.await("the skill is read", func() bool { return s.shows("ryoku-oni/SKILL.md") })
	s.want("Use for Ryoku desktop, system, browser and application questions or actions with Oni.")
	s.want("3 of 5 have it now.")

	s.click("Copy", semantic.Button)
	if _, copied, ok := s.router.WriteClipboard(); !ok || string(copied) != text {
		t.Fatalf("Copy put %d bytes on the clipboard, want the %d the daemon hands a harness", len(copied), len(text))
	}
	if len(s.toasts) != 1 {
		t.Errorf("Copy said %v, want one notice", s.toasts)
	}

	s.click("Read it", semantic.Button)
	if s.sub != SheetRoute {
		t.Fatalf("Read it opened %q, want the sheet", s.sub)
	}
	s.want(" Ryoku Oni")
	s.wantNot("Recent asks")
	if s.holder != "back" {
		t.Errorf("the keyboard is on %q after the sheet opened, want the way back", s.holder)
	}
	s.click("Copy", semantic.Button)
	if _, copied, ok := s.router.WriteClipboard(); !ok || string(copied) != text {
		t.Fatal("the sheet's Copy did not put the text on the clipboard")
	}

	s.click("Back to Knowledge", semantic.Button)
	if s.sub != "" {
		t.Fatalf("Back left the window on %q", s.sub)
	}
	s.want("Recent asks")
	if s.holder != "read" {
		t.Errorf("the keyboard is on %q after the sheet closed, want the plaque that opened it", s.holder)
	}
}

func TestTheSkillSheetByKeyboardAlone(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.await("the skill is read", func() bool { return s.shows("ryoku-oni/SKILL.md") })
	s.focusOn("read")
	s.press(key.NameReturn, 0)
	if s.sub != SheetRoute {
		t.Fatalf("Return on Read it opened %q, want the sheet", s.sub)
	}
	s.want(" Ryoku Oni")
	// the last paragraph is under the fold until End is pressed
	last := "requested."
	if s.shows(last) {
		t.Fatal("the whole text fits the sheet: the scroll keys have nothing to prove")
	}
	s.press(key.NameEnd, 0)
	s.want(last)
	s.press(key.NameHome, 0)
	s.wantNot(last)
	s.press(key.NamePageDown, 0)
	s.wantNot(" Ryoku Oni")

	s.press(key.NameEscape, 0)
	if s.sub != "" {
		t.Fatalf("Escape left the window on %q", s.sub)
	}
	s.want("Recent asks")
	if s.holder != "read" {
		t.Errorf("the keyboard is on %q after Escape, want the plaque that opened the sheet", s.holder)
	}
}

func TestTheSheetShowsEveryCharacterOfTheText(t *testing.T) {
	s := newStage(t, stageOptions{route: SheetRoute})
	text := ask[wire.Text](s, wire.OpHarnessSkill, wire.Empty{}).Text
	s.await("the sheet is set", func() bool { return len(s.page.reader.rows) > 0 })
	var shown strings.Builder
	for index, set := range s.page.reader.rows {
		if set.number > 0 && index > 0 {
			shown.WriteByte('\n')
		}
		for _, part := range set.runs {
			shown.WriteString(part.text)
		}
	}
	if got, want := shown.String(), strings.TrimRight(text, "\n"); got != want {
		t.Fatalf("the sheet's rows do not add up to the text: %d characters shown, %d in the text", len(got), len(want))
	}
	for _, set := range s.page.reader.rows {
		length := 0
		for _, part := range set.runs {
			length += len([]rune(strings.TrimRight(part.text, " ")))
		}
		if length > s.page.reader.measure+1 {
			t.Fatalf("a row is %d characters long, past the measure of %d", length, s.page.reader.measure)
		}
	}
}

func TestASkillThatCannotBeRead(t *testing.T) {
	s := newStage(t, stageOptions{before: func(d *demo.Daemon) {
		d.FailSystem(wire.OpHarnessSkill, "Oni could not read its skill text.")
	}})
	s.await("the failure shows", func() bool { return s.shows("Oni could not read its skill text.") })
	if _, ok := s.control("Read it", semantic.Button); ok {
		t.Error("the page offers to read a text it does not have")
	}
	s.daemon.FailSystem(wire.OpHarnessSkill, "")
	s.click("Try again", semantic.Button)
	s.await("the skill is read", func() bool { return s.shows("ryoku-oni/SKILL.md") })
}

func TestTheVoiceSwitchFollowsTheDaemon(t *testing.T) {
	s := newStage(t, stageOptions{})
	status := func() wire.Status { return ask[wire.Status](s, wire.OpStatus, wire.Empty{}) }
	on := func() bool {
		node, ok := s.control("Voice command", semantic.Switch)
		if !ok {
			t.Fatal("the page has no voice switch")
		}
		return node.Desc.Selected
	}
	if !on() || !status().VoiceCommand {
		t.Fatal("the voice command does not start on")
	}
	s.click("Voice command", semantic.Switch)
	s.await("the daemon switches it off", func() bool { return !status().VoiceCommand })
	if on() {
		t.Error("the switch still reads on after the daemon switched the command off")
	}
	s.want("While this is off, holding Alt and Ctrl does nothing for Oni.")

	// back on from the keyboard
	s.focusOn("voice")
	s.press(key.NameSpace, 0)
	s.await("the daemon switches it on", func() bool { return status().VoiceCommand })
	if !on() {
		t.Error("the switch reads off after the daemon switched the command on")
	}

	// a change made elsewhere reaches the switch without a press
	ask[wire.SettingsGetResult](s, wire.OpSettingsPatch, wire.SettingsPatchArgs{Key: wire.SettingVoiceCommand, Value: []byte("false")})
	s.await("the switch follows", func() bool { return !on() })
}

func TestAVoiceSwitchTheDaemonRefuses(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.daemon.FailSystem(wire.OpSettingsPatch, "The desktop settings file could not be written.")
	s.click("Voice command", semantic.Switch)
	s.await("the refusal shows", func() bool { return s.shows("The desktop settings file could not be written.") })
	if node, _ := s.control("Voice command", semantic.Switch); !node.Desc.Selected {
		t.Error("the switch reads off though the daemon refused to switch the command off")
	}
	if !ask[wire.Status](s, wire.OpStatus, wire.Empty{}).VoiceCommand {
		t.Error("the daemon switched the command off though it said it would not")
	}
	// the next press that works takes the sentence away
	s.daemon.FailSystem(wire.OpSettingsPatch, "")
	s.click("Voice command", semantic.Switch)
	s.await("the command is off", func() bool { return !ask[wire.Status](s, wire.OpStatus, wire.Empty{}).VoiceCommand })
	s.wantNot("The desktop settings file could not be written.")
}

func TestClearingTheRecentAsks(t *testing.T) {
	s := newStage(t, stageOptions{})
	history := func() []string { return ask[wire.HistoryListResult](s, wire.OpHistoryList, wire.Empty{}).Entries }
	s.await("the asks are listed", func() bool { return s.shows("Why is the fan loud right now?") })
	s.want("What does this error in the terminal mean?")

	// Cancel keeps them
	s.click("Clear", semantic.Button)
	s.want("Clear the recent asks?")
	s.click("Cancel", semantic.Button)
	if got := history(); len(got) != 7 {
		t.Fatalf("Cancel left %d asks, want 7", len(got))
	}

	// a refusal keeps them and says why
	s.daemon.FailSystem(wire.OpHistoryClear, "Oni could not clear the ask history.")
	s.click("Clear", semantic.Button)
	s.click("Clear the asks", semantic.Button)
	s.await("the refusal shows", func() bool { return s.shows("Oni could not clear the ask history.") })
	s.want("Why is the fan loud right now?")
	if got := history(); len(got) != 7 {
		t.Fatalf("a refused clear left %d asks, want 7", len(got))
	}

	s.daemon.FailSystem(wire.OpHistoryClear, "")
	s.click("Clear", semantic.Button)
	s.click("Clear the asks", semantic.Button)
	s.await("the daemon forgets them", func() bool { return len(history()) == 0 })
	s.want("Nothing was asked yet. Press Alt and Space and ask Oni something.")
	s.wantNot("Why is the fan loud right now?")
	s.wantNot("Oni could not clear the ask history.")
	if _, ok := s.control("Clear", semantic.Button); ok {
		t.Error("Clear is still offered with nothing to clear")
	}
}

func TestClearingByKeyboardAlone(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.await("the asks are listed", func() bool { return s.shows("Why is the fan loud right now?") })
	s.focusOn("clear")
	s.press(key.NameReturn, 0)
	s.want("Clear the recent asks?")
	// Escape is the dialog's, and the asks stay
	s.press(key.NameEscape, 0)
	s.wantNot("Clear the recent asks?")
	s.want("Why is the fan loud right now?")
	if got := ask[wire.HistoryListResult](s, wire.OpHistoryList, wire.Empty{}).Entries; len(got) != 7 {
		t.Fatalf("Escape left %d asks, want 7", len(got))
	}
}

func TestAnAskMadeElsewhereJoinsTheList(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.await("the asks are listed", func() bool { return s.shows("Why is the fan loud right now?") })
	ask[wire.Text](s, wire.OpAsk, wire.Text{Text: "Is the laptop on battery?"})
	s.await("the new ask shows", func() bool { return s.shows("Is the laptop on battery?") })
}

func TestALostLinkKeepsThePageAndSaysSo(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.await("the projects are listed", func() bool { return s.shows("hyperion") })
	s.daemon.Crash()
	s.await("the link is lost", func() bool { return s.store.Snapshot().Phase == conn.Lost })
	// what was read stays up
	s.want("hyperion")
	s.click("Read Prowl again", semantic.Button)
	s.await("the failed reading is named", func() bool {
		return s.shows("This is the last reading. A newer one failed: Oni is not connected right now.")
	})
	s.click("Index a folder", semantic.Editor)
	s.typeText("/home/ana/Work/notes")
	s.click("Index", semantic.Button)
	s.await("the index says why it could not run", func() bool { return s.page.prowl.failed != "" })

	// the daemon comes back with one project more: the page reads again by itself
	if err := s.daemon.TurnOn(t.Context()); err != nil {
		t.Fatal(err)
	}
	s.daemon.LoseProwlFolder("/home/ana/Work/old-dotfiles")
	s.await("the page reads again", func() bool { return s.shows("old-dotfiles") })
	s.wantNot("This is the last reading.")
}

func TestOniOffAndOnAgainReadsThePageAnew(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.await("the projects are listed", func() bool { return s.shows("hyperion") })
	if err := s.daemon.TurnOff(t.Context()); err != nil {
		t.Fatal(err)
	}
	s.await("Oni is off", func() bool { return s.store.Snapshot().Phase == conn.Off })
	// the window shows its own off state: nothing of the page is on screen
	s.wantNot("Code index")
	s.daemon.SetProwlInstalled(false)
	if err := s.daemon.TurnOn(t.Context()); err != nil {
		t.Fatal(err)
	}
	s.await("the page is back with what is true now", func() bool { return s.shows("Prowl is not on this machine") })
}

func TestEveryControlStaysInsideANarrowWindow(t *testing.T) {
	s := newStage(t, stageOptions{size: image.Pt(760, 560)})
	s.await("the page is read", func() bool { return s.shows("hyperion") && s.shows("ryoku-oni/SKILL.md") })
	for _, name := range []string{"Index", "Copy", "Read it", "Clear"} {
		bounds := s.reach(name, semantic.Button).Desc.Bounds
		if bounds.Min.X < 0 || bounds.Max.X > s.size.X {
			t.Errorf("%q is drawn at %v, outside a window %d wide", name, bounds, s.size.X)
		}
	}
	if bounds := s.reach("Voice command", semantic.Switch).Desc.Bounds; bounds.Max.X > s.size.X {
		t.Errorf("the voice switch is drawn at %v, outside the window", bounds)
	}
}

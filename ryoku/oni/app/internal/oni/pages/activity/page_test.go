package activity

import (
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"

	"ryoku/oni/wire"
)

// read waits until the daemon answered for the filter and search on screen.
func (s *stage) read(what string) {
	s.t.Helper()
	s.await(what, func() bool { return s.page.feed.answered && !s.page.feed.loading })
}

// row finds the row whose line under the title is the given words.
func (s *stage) row(line string) (input.SemanticNode, bool) {
	for _, node := range s.rows() {
		if node.Desc.Description == line {
			return node, true
		}
	}
	return input.SemanticNode{}, false
}

func (s *stage) kindsShown() []string {
	var kinds []string
	for _, e := range s.page.feed.entries {
		if !slices.Contains(kinds, e.Kind) {
			kinds = append(kinds, e.Kind)
		}
	}
	return kinds
}

func TestTheTimelineTellsEachEntryNewestFirstUnderItsDay(t *testing.T) {
	s := newStage(t, stageOptions{})
	if !s.shows("Today") {
		t.Fatalf("no day heads the list; there is: %v", s.titles())
	}
	titles := s.titles()
	read, asked, ran := slices.Index(titles, "Read the desktop"), slices.Index(titles, "Asked Oh My Pi"), slices.Index(titles, "Ran a command")
	if read < 0 || asked < read || ran < asked {
		t.Fatalf("the newest entries are not in order of time: %v", titles)
	}
	// time, who asked, outcome in words and duration of the ask from the bar
	node, ok := s.row("Why is the fan loud right now?")
	if !ok {
		t.Fatalf("the ask does not show its question; rows: %v", titles)
	}
	in := func(words string) bool {
		for _, n := range s.router.AppendSemantics(nil) {
			if n.Desc.Label == words && n.Desc.Bounds.Min.Y >= node.Desc.Bounds.Min.Y && n.Desc.Bounds.Min.Y < node.Desc.Bounds.Max.Y {
				return true
			}
		}
		return false
	}
	for _, words := range []string{"14:28", "The desktop", "Done", "2.1 s"} {
		if !in(words) {
			t.Errorf("the ask's row does not say %q", words)
		}
	}
	// the days before today have heads of their own
	s.click("Asks", semantic.Button)
	s.read("the asks are read")
	for _, day := range []string{"Today", "Yesterday", "Monday 30 November"} {
		if !s.shows(day) {
			t.Errorf("the asks are not grouped under %q", day)
		}
	}
}

func TestAnHoursPlainModelRequestsAreOneRowAndEachIsOnePressAway(t *testing.T) {
	s := newStage(t, stageOptions{})
	bundle := -1
	for index, r := range s.page.timeline.rows {
		switch {
		case r.kind == rowBundle && bundle < 0:
			bundle = index
		case r.kind == rowEntry && plain(r.entry):
			// a plain request stands alone only when its hour holds no other
			for _, other := range s.page.feed.entries {
				if other.ID != r.entry.ID && plain(other) && other.Time/3600000 == r.entry.Time/3600000 {
					t.Fatalf("a plain model request has a row of its own beside others of its hour: %s", r.entry.Detail)
				}
			}
		}
	}
	if bundle < 0 {
		t.Fatal("no hour of model requests is told as one row")
	}
	title := s.page.timeline.rows[bundle].key
	node := s.rows()[0]
	if !strings.HasSuffix(node.Desc.Label, "model requests") {
		t.Fatalf("the newest row is %q (%s), want the hour's model requests", node.Desc.Label, title)
	}
	s.clickAt(centre(node))
	s.click("Show each request", semantic.Button)
	s.read("the model requests are read")
	if s.page.feed.filter != filterModels || !slices.Equal(s.kindsShown(), []string{kindModel}) {
		t.Fatalf("the list shows %v under filter %d, want every model request", s.kindsShown(), s.page.feed.filter)
	}
	if node, ok := s.control("Model requests", semantic.Button); !ok || !node.Desc.Selected {
		t.Fatal("the Model requests chip is not the chosen one")
	}
}

func TestAChipKeepsOnlyItsKindByPointerAndByKeys(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.click("Tools", semantic.Button)
	s.read("the tool calls are read")
	if kinds := s.kindsShown(); len(kinds) == 0 || slices.ContainsFunc(kinds, func(kind string) bool { return kind != kindTool && kind != kindContext }) {
		t.Fatalf("the Tools chip shows %v", kinds)
	}
	if slices.Contains(s.titles(), "Asked Oh My Pi") {
		t.Fatal("an ask is still listed under Tools")
	}
	// Tab reaches the search first, then the chips in order; Return chooses
	s.press(key.NameTab, 0)
	s.press(key.NameTab, 0)
	s.press(key.NameTab, 0)
	s.press(key.NameReturn, 0)
	s.read("the asks are read")
	if kinds := s.kindsShown(); !slices.Equal(kinds, []string{kindAsk}) {
		t.Fatalf("Return on the second chip shows %v, want asks only", kinds)
	}
}

func TestARefusedToolCallIsTitledAsRefusedAndSaysDenied(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.click("Search", semantic.Editor)
	s.typeText("cache/ryoku")
	s.await("the search is read", func() bool { return s.page.feed.query == "cache/ryoku" && s.page.feed.answered })
	node, ok := s.row("exec rm -rf ~/.cache/ryoku")
	if !ok || node.Desc.Label != "Was not allowed to run a command" {
		t.Fatalf("the refused command is titled %q (found %v)", node.Desc.Label, ok)
	}
	if !s.shows("Denied") || s.shows("Done") {
		t.Fatalf("the refused command's outcome is not Denied; there is: %v", s.names())
	}
	if slices.Contains(s.titles(), "Ran a command") {
		t.Fatal("a command that never ran is listed as run")
	}
}

func TestADeniedApprovalJoinsTheTimelineAsTheCallThatWasRefused(t *testing.T) {
	s := newStage(t, stageOptions{})
	want := map[string]string{
		"Oni wants to run a program.":                 "Was not allowed to run a command",
		"omp wants to use CLOUDFLARE_API_TOKEN":       "Asked to use CLOUDFLARE_API_TOKEN for api.cloudflare.com",
		"Oni wants to read what is on screen in zen.": "Was not allowed to read the desktop",
	}
	for _, a := range s.store.Snapshot().Pending {
		if a.Kind == "bot" {
			// a bot's question resumes its task; it is no refused call
			continue
		}
		title, known := want[a.Title]
		if !known {
			t.Fatalf("the demo waits on an approval this test does not know: %q", a.Title)
		}
		s.store.ApprovalsAnswer(a.ID, wire.VerdictDeny, func(error) {})
		s.await("the refused call shows", func() bool { return len(s.titles()) > 0 && s.titles()[0] == title })
		e := s.page.feed.entries[0]
		if verdict := outcome(e); verdict.text != "Denied" || e.Fields["code"] != wire.CodeDenied {
			t.Errorf("%q was refused as %q with code %q", title, verdict.text, e.Fields["code"])
		}
		delete(want, a.Title)
	}
	if len(want) != 0 {
		t.Fatalf("the demo never asked for: %v", want)
	}
}

func TestTheSearchNarrowsAsTheReaderTypesAndEscapeClearsIt(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.press("F", key.ModShortcut)
	s.typeText("sensors")
	s.await("the search is read", func() bool { return s.page.feed.query == "sensors" && s.page.feed.answered })
	titles := s.titles()
	if len(titles) != 1 || titles[0] != "Ran a command" {
		t.Fatalf("a search for sensors lists %v", titles)
	}
	if _, ok := s.row("exec sensors"); !ok {
		t.Fatal("the match does not show the command it matched")
	}
	s.press(key.NameEscape, 0)
	s.await("everything is read again", func() bool { return s.page.feed.query == "" && s.page.feed.answered })
	if len(s.titles()) < 5 {
		t.Fatalf("clearing the search lists only %v", s.titles())
	}

	s.click("Search", semantic.Editor)
	s.typeText("zeppelin")
	s.await("the search is read", func() bool { return s.page.feed.query == "zeppelin" && s.page.feed.answered })
	if !s.shows("Nothing matches") {
		t.Fatalf("a search with no match does not say so; there is: %v", s.names())
	}
	s.click("Show everything", semantic.Button)
	s.read("everything is read again")
	if s.page.head.search.Text() != "" || len(s.titles()) < 5 {
		t.Fatalf("Show everything left the search at %q with rows %v", s.page.head.search.Text(), s.titles())
	}
}

func TestAModelRequestOpensInPlaceToItsFacts(t *testing.T) {
	s := newStage(t, stageOptions{route: "models"})
	s.read("the model requests are read")
	node := s.rows()[1]
	e := s.page.feed.entries[1]
	s.clickAt(centre(node))
	said := func(label string) string {
		for _, n := range s.router.AppendSemantics(nil) {
			if n.Desc.Label == label && n.Desc.Class == 0 && n.Desc.Description != "" {
				return n.Desc.Description
			}
		}
		return ""
	}
	want := map[string]string{
		"Asked for": e.Fields["requested"], "Answered by": e.Fields["provider"] + "/" + e.Fields["model"],
		"Attempts": e.Fields["attempts"], "Why this model": e.Fields["reason"], "Client": e.Fields["client"],
	}
	for label, value := range want {
		if got := said(label); got != value {
			t.Errorf("the open request says %q for %s, want %q", got, label, value)
		}
	}
	if said("Tokens in") == "" || said("Tokens out") == "" {
		t.Error("the open request does not say its tokens")
	}
	if again, _ := s.control(node.Desc.Label, semantic.Button); !s.rows()[1].Desc.Selected || again.Desc.Label == "" {
		t.Fatal("the pressed row does not stand open")
	}
	s.clickAt(centre(s.rows()[1]))
	if said("Why this model") != "" || s.rows()[1].Desc.Selected {
		t.Fatal("a second press did not shut the row")
	}
}

func TestTheKeysWalkTheListAndOpenARow(t *testing.T) {
	s := newStage(t, stageOptions{route: "tools"})
	s.read("the tool calls are read")
	// the search, seven chips, then the list as one stop
	for range 9 {
		s.press(key.NameTab, 0)
	}
	if !s.router.Source().Focused(&s.page.timeline) {
		t.Fatal("the ninth Tab does not reach the list")
	}
	first := s.page.timeline.cursor
	s.press(key.NameDownArrow, 0)
	s.press(key.NameDownArrow, 0)
	s.press(key.NameUpArrow, 0)
	at := s.page.timeline.cursor
	if first < 0 || at <= first || s.page.timeline.rows[at].kind == rowDay {
		t.Fatalf("the arrows moved the cursor from row %d to row %d", first, at)
	}
	title := s.page.timeline.rows[at].entry.Title
	s.press(key.NameReturn, 0)
	open := func() bool {
		for _, node := range s.rows() {
			if node.Desc.Selected {
				return node.Desc.Label == title
			}
		}
		return false
	}
	if !open() || !s.shows("Asked by") {
		t.Fatalf("Return did not open %q; there is: %v", title, s.titles())
	}
	s.press(key.NameEscape, 0)
	if open() {
		t.Fatal("Escape did not shut the open row")
	}
	// End walks to the oldest entry and brings it into view
	s.press(key.NameEnd, 0)
	last := s.page.timeline.rows[s.page.timeline.cursor]
	if _, ok := s.row(last.entry.Detail); !ok {
		t.Fatalf("End did not bring the oldest row into view; there is: %v", s.titles())
	}
}

func TestANewEntryJoinsTheTopWhileThePageIsOpen(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.demo.Happen(1)
	s.await("the new entry shows", func() bool { _, ok := s.row("exec git status --short"); return ok })
	if titles := s.titles(); titles[0] != "Ran a command" {
		t.Fatalf("the new entry is not at the top: %v", titles)
	}
	if _, ok := s.control("1 new", semantic.Button); ok {
		t.Fatal("the marker shows though the reader is at the top")
	}
}

func TestEntriesThatArriveBelowTheReaderWaitBehindAMarker(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.wheel(image.Pt(s.size.X/2, s.size.Y/2), 700)
	before := s.titles()
	s.demo.Happen(3)
	s.await("three entries wait", func() bool { return len(s.page.feed.held) == 3 })
	if _, ok := s.control("3 new", semantic.Button); !ok {
		t.Fatalf("no marker says three entries arrived; there is: %v", s.names())
	}
	if after := s.titles(); !slices.Equal(after[len(after)-3:], before[len(before)-3:]) {
		t.Fatalf("the rows moved under the reader: %v became %v", before, after)
	}
	s.click("3 new", semantic.Button)
	if !s.page.timeline.atTop() || len(s.page.feed.held) != 0 {
		t.Fatal("the marker did not go to the top and let the entries in")
	}
	if _, ok := s.row("exec df -h /"); !ok {
		t.Fatalf("the entries that waited are not listed; there is: %v", s.titles())
	}
	if _, ok := s.control("3 new", semantic.Button); ok {
		t.Fatal("the marker stays after it was pressed")
	}
}

func TestOlderEntriesAreReadAsTheReaderNearsTheEnd(t *testing.T) {
	s := newStage(t, stageOptions{route: "models"})
	s.read("the model requests are read")
	first := len(s.page.feed.entries)
	if !s.page.feed.more {
		t.Fatalf("the first page of %d holds every model request", first)
	}
	for turn := 0; s.page.feed.more; turn++ {
		if turn > 400 {
			t.Fatal("the end of the model requests was never reached")
		}
		s.wheel(image.Pt(s.size.X/2, s.size.Y/2), 4000)
		s.await("the older page is read", func() bool { return !s.page.feed.older })
	}
	if len(s.page.feed.entries) <= first {
		t.Fatalf("nearing the end read nothing older: still %d entries", len(s.page.feed.entries))
	}
	seen := map[string]bool{}
	for index, e := range s.page.feed.entries {
		if seen[e.ID] {
			t.Fatalf("%s is listed twice", e.ID)
		}
		seen[e.ID] = true
		if index > 0 && e.Time > s.page.feed.entries[index-1].Time {
			t.Fatalf("entry %d is newer than the one above it", index)
		}
	}
	s.wheel(image.Pt(s.size.X/2, s.size.Y/2), 1<<20)
	if !s.shows("This is the oldest entry Oni still keeps.") {
		t.Fatalf("the end of the list does not say it is the end; there is: %v", s.names()[len(s.names())-6:])
	}
}

func TestTheSwitchTurnsTextOffAndNewLinesKeepFactsOnly(t *testing.T) {
	s := newStage(t, stageOptions{})
	const name = "Keep text of tool calls and asks in the log"
	if node, ok := s.control(name, semantic.Switch); !ok || !node.Desc.Selected {
		t.Fatalf("the switch does not stand at on while the log keeps text (found %v)", ok)
	}
	s.click(name, semantic.Switch)
	s.await("the daemon turns text off", func() bool { return !s.store.Snapshot().Status.LogText && !s.page.foot.sending })
	if node, _ := s.control(name, semantic.Switch); node.Desc.Selected {
		t.Fatal("the switch still stands at on")
	}
	if !s.showing("New lines keep facts only") {
		t.Fatal("the foot does not say what an off log keeps")
	}
	s.demo.Happen(1)
	s.await("the new line shows", func() bool { return s.page.feed.entries[0].Kind == kindTool })
	e := s.page.feed.entries[0]
	if e.Detail != "" || e.Fields["program"] != "git" {
		t.Fatalf("the demo kept text with text off: %+v", e)
	}
	node, ok := s.row("exec  ·  git")
	if !ok {
		t.Fatalf("a line with no text does not show its facts; rows: %v", s.titles())
	}
	s.clickAt(centre(node))
	if !s.shows("Text was off when this was written, so the line holds facts only.") {
		t.Fatal("the open row does not say why it has no text")
	}
	if !s.shows("Program") {
		t.Fatal("the open row does not list the facts it kept")
	}
}

func TestASwitchTheDaemonDoesNotTakeSaysSoAndStaysWhereItWas(t *testing.T) {
	s := newStage(t, stageOptions{})
	const name = "Keep text of tool calls and asks in the log"
	s.demo.FailSystem(wire.OpSettingsPatch, "The settings file could not be written.")
	s.click(name, semantic.Switch)
	s.await("the change is refused", func() bool { return s.page.foot.problem != "" })
	if !s.showing("The log setting did not change. The settings file could not be written.") {
		t.Fatalf("the failure is not said beside the switch; there is: %v", s.names())
	}
	if !s.store.Snapshot().Status.LogText {
		t.Fatal("the demo turned text off though it refused the change")
	}
	if node, _ := s.control(name, semantic.Switch); !node.Desc.Selected {
		t.Fatal("the switch moved though the daemon never took the change")
	}
}

func TestTheRawLogOpensOnASheetAndSaysWhenItCannotBeRead(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.demo.FailActivity(wire.OpLogTail, "The log file could not be opened.")
	s.click("Open the raw log", semantic.Button)
	s.await("the read fails", func() bool { return s.page.tail.problem != "" })
	if !s.showing("The log file could not be opened.") {
		t.Fatalf("the sheet does not say the log could not be read; there is: %v", s.names())
	}
	s.demo.FailActivity(wire.OpLogTail, "")
	s.click("Read again", semantic.Button)
	s.await("the log is read", func() bool { return s.page.tail.answered })
	// the newest line is in view: the sheet opens at its end
	if !s.shows("tool desktop state --app zen --window 1") {
		t.Fatalf("the sheet does not show the newest line; there is: %v", s.names())
	}
	s.click("Copy", semantic.Button)
	if len(s.toasts) != 1 || !strings.HasPrefix(s.toasts[0], "Copied ") {
		t.Fatalf("Copy said %v", s.toasts)
	}
	s.press(key.NameEscape, 0)
	if s.page.tail.dialog.Open {
		t.Fatal("Escape did not close the sheet")
	}
}

func TestAReadThatFailsSaysSoAndTryAgainRecovers(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.demo.FailActivity(wire.OpActivityList, "The log file could not be opened.")
	s.click("Changes", semantic.Button)
	s.await("the read fails", func() bool { return s.page.feed.problem != "" })
	if !s.showing("The timeline could not be read. The log file could not be opened.") {
		t.Fatalf("the failure is not said; there is: %v", s.names())
	}
	s.demo.FailActivity(wire.OpActivityList, "")
	s.click("Try again", semantic.Button)
	s.read("the changes are read")
	if s.page.feed.problem != "" || s.showing("could not be read") {
		t.Fatal("the failure is still said after the read went through")
	}
	if kinds := s.kindsShown(); !slices.Equal(kinds, []string{kindControl}) {
		t.Fatalf("after the retry the list shows %v", kinds)
	}
}

func TestALockedKuraSaysItsRecordIsSealedAndShowsItOnceOpen(t *testing.T) {
	s := newStage(t, stageOptions{route: "kura"})
	s.read("Kura's entries are read")
	const sealed = "Kura is locked, so its own record of what was used is sealed with it. What programs asked of it still shows."
	if !s.shows(sealed) {
		t.Fatalf("a locked Kura is not explained; there is: %v", s.names())
	}
	if slices.Contains(s.kindsShown(), kindKura) {
		t.Fatal("Kura's own events show while it is locked")
	}
	s.click("Open Kura", semantic.Button)
	if !slices.Equal(s.went, []string{"kura"}) {
		t.Fatalf("Open Kura went to %v", s.went)
	}
	s.demo.KuraUnlockElsewhere()
	s.await("Kura's record is read", func() bool { return slices.Contains(s.kindsShown(), kindKura) && s.page.feed.answered })
	if s.shows(sealed) {
		t.Fatal("the sealed note stays after Kura opened")
	}
	if !slices.Contains(s.titles(), "Unlocked Kura") {
		t.Fatalf("the unlock is not on the timeline: %v", s.titles())
	}
}

func TestAFirstRunHasAnEmptyTimelineAndLogAndPointsAtTheHarnesses(t *testing.T) {
	s := newStage(t, stageOptions{quiet: true})
	s.read("the empty timeline is read")
	if !s.shows("Nothing happened yet") || len(s.titles()) != 0 {
		t.Fatalf("a first run's timeline is not empty; there is: %v", s.names())
	}
	s.click("Open the raw log", semantic.Button)
	s.await("the log is read", func() bool { return s.page.tail.answered })
	if !s.shows("The log is empty. A line is written each time Oni is asked to do something.") {
		t.Fatalf("a first run's log is not empty; there is: %v", s.names())
	}
	s.press(key.NameEscape, 0)
	s.click("Open Harnesses", semantic.Button)
	if !slices.Equal(s.went, []string{"harnesses"}) {
		t.Fatalf("the empty timeline's plaque went to %v", s.went)
	}
	s.demo.Happen(1)
	s.await("the first entry shows", func() bool { return len(s.titles()) == 1 })
	if s.shows("Nothing happened yet") {
		t.Fatal("the empty state stays beside the first entry")
	}
}

func TestRoutesOpenAFilterAndTheRawLog(t *testing.T) {
	s := newStage(t, stageOptions{route: "gate"})
	s.read("the model requests are read")
	if s.page.feed.filter != filterModels {
		t.Fatalf("the overview's link opens filter %d, want the model requests", s.page.feed.filter)
	}
	s.page.Route("log")
	s.frame()
	s.await("the log is read", func() bool { return s.page.tail.answered })
	if !s.page.tail.dialog.Open {
		t.Fatal("the log route did not open the raw log")
	}
	// the window calls Leave when another page is chosen; the sheet must not stand open on the way back
	s.page.Leave()
	s.settle()
	if s.shows("The raw log") || s.showing("desktop state --app zen --window 1") {
		t.Fatalf("the raw log still stands after the page was left; there is: %v", s.names())
	}
	s.click("Open the raw log", semantic.Button)
	s.await("the log is read again", func() bool { return s.page.tail.answered })
	if !s.shows("tool desktop state --app zen --window 1") {
		t.Fatal("the raw log was not read again after the page was left")
	}
}

// idleFrames follows the frames the page asks for through a settling
// stretch and then counts the ones it asks for in the stretch after it.
func (s *stage) idleFrames(settle, duration time.Duration) int {
	s.t.Helper()
	start := s.now.Add(settle)
	end := start.Add(duration)
	frames := 0
	for s.now.Before(end) {
		at, wake := s.router.WakeupTime()
		if !wake || at.After(end) {
			break
		}
		if at.After(s.now) {
			s.now = at
		}
		s.frame()
		if !at.Before(start) {
			frames++
		}
		if frames > 10000 {
			s.t.Fatal("the page never stopped asking for frames")
		}
	}
	return frames
}

// spell draws every frame the page asks for from now on and says how many
// there were and how long, on the stage's clock, they went on.
func (s *stage) spell() (frames int, length time.Duration) {
	s.t.Helper()
	start, last := s.now, s.now
	for {
		at, wake := s.router.WakeupTime()
		if !s.dirty.Swap(false) && (!wake || at.After(s.now.Add(30*time.Second))) {
			return frames, last.Sub(start)
		}
		if wake && at.After(s.now) {
			s.now = at
		}
		s.frame()
		frames, last = frames+1, s.now
		if frames > 10000 {
			s.t.Fatal("the page never stopped asking for frames")
		}
	}
}

// arrive plays n events in the demo and waits, without drawing, until the
// store holds them, so the frames that follow are the page's alone.
func (s *stage) arrive(n int) {
	s.t.Helper()
	seen := map[string]bool{}
	for _, e := range s.store.Snapshot().Activity {
		seen[e.ID] = true
	}
	s.demo.Happen(n)
	deadline := time.Now().Add(8 * time.Second)
	for {
		fresh := 0
		for _, e := range s.store.Snapshot().Activity {
			if !seen[e.ID] {
				fresh++
			}
		}
		if fresh >= n {
			return
		}
		if time.Now().After(deadline) {
			s.t.Fatalf("the store never held %d new entries", n)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func TestThePageAsksForNoFrameAtRestAndStopsAfterEachChange(t *testing.T) {
	s := newStage(t, stageOptions{moving: true})
	if frames := s.idleFrames(3*time.Second, 30*time.Second); frames != 0 {
		t.Fatalf("the page asked for %d frames in thirty seconds at rest", frames)
	}
	// a change must move, and be over within its length; then the page is at rest again
	moves := func(what string, within time.Duration) {
		t.Helper()
		frames, length := s.spell()
		if frames < 4 {
			t.Errorf("%s drew %d frames, so it did not move", what, frames)
		}
		if length > within {
			t.Errorf("%s went on asking for frames for %s, longer than %s", what, length, within)
		}
		if frames := s.idleFrames(0, 30*time.Second); frames != 0 {
			t.Errorf("%s left the page asking for %d frames at rest", what, frames)
		}
	}
	press := func(at image.Point) {
		s.now = s.now.Add(300 * time.Millisecond)
		position := f32.Pt(float32(at.X), float32(at.Y))
		s.queue(
			pointer.Event{Kind: pointer.Move, Position: position},
			pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: position},
			pointer.Event{Kind: pointer.Release, Position: position},
		)
	}
	// an entry slides in and stays lit for four moves' length
	s.arrive(1)
	moves("an arrival", 4*s.theme.Theme.Motion.Move+200*time.Millisecond)
	if s.page.feed.entries[0].Detail != "exec git status --short" {
		t.Fatalf("the arrival is not at the top: %+v", s.page.feed.entries[0])
	}
	row := centre(s.rows()[0])
	press(row)
	moves("an opening row", s.theme.Theme.Motion.HubUnfold+200*time.Millisecond)
	press(row)
	moves("a shutting row", s.theme.Theme.Motion.HubUnfold+200*time.Millisecond)
	// the marker comes down over a reader who scrolled
	s.wheel(image.Pt(s.size.X/2, s.size.Y/2), 700)
	s.arrive(2)
	moves("the marker", s.theme.Theme.Motion.Move+200*time.Millisecond)
	if _, ok := s.control("2 new", semantic.Button); !ok {
		t.Fatalf("the marker does not show; there is: %v", s.names())
	}
}

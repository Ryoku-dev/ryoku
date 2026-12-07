package overview

import (
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/semantic"

	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/demo"
	"ryoku/oni/wire"
)

func (s *stage) unlock() {
	s.t.Helper()
	s.store.KuraUnlock(demo.Passphrase, "", nil)
	s.await("Kura unlocks", func() bool { return !s.store.Snapshot().Kura.Locked })
}

func (s *stage) pending() []string {
	var ids []string
	for _, approval := range s.store.Snapshot().Pending {
		ids = append(ids, approval.ID)
	}
	return ids
}

// tabTo moves the focus on until the control behind tag has it.
func (s *stage) tabTo(what string, tag func() any) {
	s.t.Helper()
	for range 80 {
		s.press(key.NameTab)
		if s.router.Source().Focused(tag()) {
			return
		}
	}
	s.t.Fatalf("Tab never reached %s", what)
}

func (s *stage) plot() input.SemanticNode {
	s.t.Helper()
	node, ok := s.control("Tokens over time", semantic.Unknown)
	if !ok {
		s.t.Fatalf("the chart is not on screen; there is: %s", strings.Join(s.names(), ", "))
	}
	return node
}

func (s *stage) wentTo(place string) {
	s.t.Helper()
	if len(s.went) == 0 || s.went[len(s.went)-1] != place {
		s.t.Fatalf("the page asked for %v, want it to end at %q", s.went, place)
	}
}

func TestEachPlaqueOpensThePageThatOwnsItsState(t *testing.T) {
	s := newStage(t, stageOptions{})
	for name, place := range map[string]string{"Oni": "harnesses", "Gate": "models", "Kura": "kura"} {
		s.click(name, semantic.Button)
		s.wentTo(place)
	}
	// by keyboard: the first Tab lands on the first plaque, and Enter presses it
	s.went = nil
	s.tabTo("the Oni plaque", func() any { return &s.page.tiles[0].click.Clickable })
	s.press(key.NameReturn)
	s.wentTo("harnesses")
	s.tabTo("the Kura plaque", func() any { return &s.page.tiles[2].click.Clickable })
	s.press(key.NameSpace)
	s.wentTo("kura")
}

func TestThePlaquesSayHowOniStands(t *testing.T) {
	s := newStage(t, stageOptions{})
	if said := s.said("Kura"); !strings.Contains(said, "locked") {
		t.Fatalf("a locked Kura's plaque says %q", said)
	}
	if !s.shows("Locked") || !s.shows("Kura is locked, so providers that need a key wait.") {
		t.Fatalf("a locked Kura is not told on the Kura and Gate plaques; there is: %s", strings.Join(s.names(), ", "))
	}
	s.unlock()
	if !s.shows("Unlocked") || s.shows("Kura is locked, so providers that need a key wait.") {
		t.Fatalf("an unlocked Kura still reads as locked; there is: %s", strings.Join(s.names(), ", "))
	}
	if said, items := s.said("Kura"), s.store.Snapshot().Kura.Items; items == 0 || !strings.Contains(said, grouped(int64(items))+" items") {
		t.Fatalf("the Kura plaque says %q for %d items", said, items)
	}
	if said := s.said("Oni"); !strings.Contains(said, "Oh My Pi") || !strings.Contains(said, "oni/smart") || !strings.Contains(said, "full") {
		t.Fatalf("the Oni plaque says %q", said)
	}
	s.demo.SetShield(wire.ShieldPartial, "This kernel has no Landlock.")
	s.await("the shield's level arrives", func() bool { return s.store.Snapshot().Status.Shield.Level == wire.ShieldPartial })
	if said := s.said("Oni"); !strings.Contains(said, "partial") {
		t.Fatalf("with a partial shield the Oni plaque says %q", said)
	}
	if said := s.said("Gate"); !strings.Contains(said, "127.0.0.1:4102") {
		t.Fatalf("the Gate plaque says %q", said)
	}
}

func TestTheRangeTabsReadTheLedgerAgain(t *testing.T) {
	s := newStage(t, stageOptions{})
	day := s.page.usage.now
	if n := len(day.buckets); n < 24 || n > 25 {
		t.Fatalf("a day is drawn as %d hourly columns", n)
	}
	s.click("7 days", semantic.Button)
	s.await("the week is read", func() bool { return s.page.usage.now.span == 1 })
	week := s.page.usage.now
	if n := len(week.buckets); n < 168 || n > 169 {
		t.Fatalf("a week is drawn as %d hourly columns", n)
	}
	if week.totals.Requests <= day.totals.Requests {
		t.Fatalf("a week counts %d requests and its last day %d", week.totals.Requests, day.totals.Requests)
	}
	if said := s.said("Requests"); said != grouped(week.totals.Requests) {
		t.Fatalf("the Requests figure says %q for %d", said, week.totals.Requests)
	}
	// by keyboard: the tabs follow the plaques, and End walks to the last of them
	s.tabTo("the Kura plaque", func() any { return &s.page.tiles[2].click.Clickable })
	s.press(key.NameTab)
	s.press(key.NameEnd)
	s.await("the month is read", func() bool { return s.page.usage.now.span == 2 })
	if n := len(s.page.usage.now.buckets); n < 30 || n > 31 {
		t.Fatalf("a month is drawn as %d daily columns", n)
	}
	// the ranking follows the range
	top := s.page.usage.now.models[0]
	if s.said(top.key) == "" {
		t.Fatalf("the month's first model %q is not ranked; there is: %s", top.key, strings.Join(s.names(), ", "))
	}
}

func TestARouteOpensTheBoardOnItsRange(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.page.Route("30d")
	// the window asks for a frame when it opens a route
	s.dirty.Store(true)
	s.await("the month is read", func() bool { return s.page.usage.now.span == 2 })
	if node, ok := s.control("30 days", semantic.Button); !ok || !node.Desc.Selected {
		t.Fatal("the 30 days tab is not the chosen one after the route asked for it")
	}
}

func TestTheChartReadsOutTheBucketUnderThePointerAndTheKeys(t *testing.T) {
	s := newStage(t, stageOptions{})
	buckets := s.page.usage.now.buckets
	plot := s.plot().Desc.Bounds
	exact := func(b bucket) []string {
		return []string{grouped(b.input) + " in", grouped(b.output) + " out", grouped(b.cached) + " read from cache", grouped(b.requests) + " requests"}
	}
	reads := func(what string, b bucket) {
		t.Helper()
		said := s.said("Tokens over time")
		for _, part := range exact(b) {
			if !strings.Contains(said, part) {
				t.Fatalf("%s: the read-out says %q, want it to hold %q", what, said, part)
			}
		}
	}
	if said := s.said("Tokens over time"); said != "" {
		t.Fatalf("with no pointer on it the chart reads out %q", said)
	}
	s.moveTo(image.Pt(plot.Max.X-2, plot.Min.Y+plot.Dy()/2))
	reads("pointer on the newest column", buckets[len(buckets)-1])
	s.moveTo(image.Pt(plot.Min.X+plot.Dx()/3, plot.Min.Y+plot.Dy()/2))
	third := s.page.chart.cursor
	if third <= 0 || third >= len(buckets)-1 {
		t.Fatalf("a pointer a third of the way along reads column %d of %d", third, len(buckets))
	}
	reads("pointer a third of the way along", buckets[third])

	// a press takes the focus; the keys then walk on from that column with the pointer gone
	s.clickAt(image.Pt(plot.Max.X-2, plot.Min.Y+plot.Dy()/2))
	s.moveTo(image.Pt(plot.Min.X, plot.Max.Y+60))
	reads("after the press", buckets[len(buckets)-1])
	s.press(key.NameLeftArrow)
	s.press(key.NameLeftArrow)
	reads("two columns back by the keys", buckets[len(buckets)-3])
	s.press(key.NameHome)
	reads("the first column by Home", buckets[0])
	s.press(key.NameEnd)
	reads("the last column by End", buckets[len(buckets)-1])
}

func TestTheChartIsReadByTheKeyboardAlone(t *testing.T) {
	s := newStage(t, stageOptions{})
	buckets := s.page.usage.now.buckets
	s.tabTo("the chart", func() any { return &s.page.chart })
	newest, earlier := buckets[len(buckets)-1], buckets[len(buckets)-2]
	if said := s.said("Tokens over time"); !strings.Contains(said, grouped(newest.input)+" in") {
		t.Fatalf("with the focus on it the chart reads out %q, want the newest column", said)
	}
	s.press(key.NameLeftArrow)
	if said := s.said("Tokens over time"); !strings.Contains(said, grouped(earlier.input)+" in") {
		t.Fatalf("one column back the chart reads out %q", said)
	}
}

func TestTheKeyboardReachesWhatStandsBelowTheFold(t *testing.T) {
	s := newStage(t, stageOptions{})
	before := s.pending()
	s.tabTo("the oldest approval's Deny", func() any { return &s.page.waiting.asks[0].deny.Clickable })
	node, ok := s.control("Deny", semantic.Button)
	if !ok || node.Desc.Bounds.Max.Y > s.size.Y || node.Desc.Bounds.Min.Y < 0 {
		t.Fatalf("the focused Deny is drawn at %v, outside the pane", node.Desc.Bounds)
	}
	s.press(key.NameReturn)
	s.await("the approval is denied", func() bool { return !slices.Contains(s.pending(), before[0]) })
}

func TestANewConnectionReadsTheLedgerAgain(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.demo.FailGate(wire.OpGateUsage, "The ledger is busy.")
	s.click("7 days", semantic.Button)
	told := "The Gate's ledger could not be read. The ledger is busy."
	s.await("the failure is told", func() bool { return s.shows(told) })
	s.demo.FailGate(wire.OpGateUsage, "")
	s.demo.Crash()
	s.await("the link is lost", func() bool { return s.store.Snapshot().Phase == conn.Lost })
	if err := s.demo.TurnOn(t.Context()); err != nil {
		t.Fatal(err)
	}
	// no Try again: the new connection is reason enough to ask once more
	s.await("the week is read over the new connection", func() bool { return s.page.usage.current() && s.page.usage.now.span == 1 })
	if s.shows(told) {
		t.Fatal("the failure of the last connection still stands after a read over the new one")
	}
}

func TestAnAnswerOverALostLinkSaysOniIsNotConnected(t *testing.T) {
	s := newStage(t, stageOptions{})
	before := s.pending()
	s.demo.Crash()
	s.await("the link is lost", func() bool { return s.store.Snapshot().Phase == conn.Lost })
	s.click("Deny", semantic.Button)
	s.await("the loss is told", func() bool { return s.shows("Oni is not connected right now.") })
	if err := s.demo.TurnOn(t.Context()); err != nil {
		t.Fatal(err)
	}
	s.await("the link returns", func() bool { return s.store.Snapshot().Phase == conn.Ready })
	s.click("Deny", semantic.Button)
	s.await("the answer arrives", func() bool { return !slices.Contains(s.pending(), before[0]) })
}

func TestTheFailuresLeadToActivityFilteredToTheGate(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.click("Show them in Activity", semantic.Button)
	s.wentTo("activity/gate")
}

func TestAnApprovalIsAnsweredOnTheBoard(t *testing.T) {
	s := newStage(t, stageOptions{})
	before := s.pending()
	if len(before) != 3 {
		t.Fatalf("the demo starts with %d approvals waiting", len(before))
	}
	// by pointer: Deny on the oldest
	s.click("Deny", semantic.Button)
	s.await("the oldest approval is answered", func() bool { return !slices.Contains(s.pending(), before[0]) })
	if got := s.pending(); !slices.Equal(got, before[1:]) {
		t.Fatalf("after a Deny on the oldest, %v wait, want %v", got, before[1:])
	}
	// by keyboard: Allow once on the next one
	s.await("the answered row has closed", func() bool { return len(s.page.waiting.asks) == 2 })
	s.tabTo("Allow once", func() any { return &s.page.waiting.asks[0].allow.Clickable })
	s.press(key.NameReturn)
	s.await("the second approval is answered", func() bool { return !slices.Contains(s.pending(), before[1]) })
	if len(s.pending()) != 1 {
		t.Fatalf("%d approvals wait after two answers", len(s.pending()))
	}
}

func TestAnAnswerThatFailsSaysSoBesideItAndCanBeGivenAgain(t *testing.T) {
	s := newStage(t, stageOptions{})
	before := s.pending()
	s.demo.FailApprovals(wire.OpApprovalsAnswer, "The answer could not be written down.")
	s.click("Allow once", semantic.Button)
	s.await("the failure is told", func() bool { return s.shows("The answer could not be written down.") })
	if got := s.pending(); !slices.Equal(got, before) {
		t.Fatalf("a failed answer changed what waits: %v", got)
	}
	s.demo.FailApprovals(wire.OpApprovalsAnswer, "")
	s.click("Allow once", semantic.Button)
	s.await("the answer arrives", func() bool { return !slices.Contains(s.pending(), before[0]) })
	if s.shows("The answer could not be written down.") {
		t.Fatal("the failure is still told after the answer went through")
	}
}

func TestMoreApprovalsThanFitLeadToTheirPage(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.demo.Arrive()
	s.demo.Arrive()
	s.await("two more arrive", func() bool { return len(s.pending()) == 5 })
	if len(s.page.waiting.asks) != waitingShown {
		t.Fatalf("the board lists %d approvals", len(s.page.waiting.asks))
	}
	s.click("2 more on the Approvals page", semantic.Button)
	s.wentTo("approvals")
}

func TestWithNothingWaitingTheBoardSaysSo(t *testing.T) {
	s := newStage(t, stageOptions{})
	for _, id := range s.pending() {
		s.store.ApprovalsAnswer(id, wire.VerdictDeny, nil)
	}
	s.await("everything is answered", func() bool { return len(s.pending()) == 0 && len(s.page.waiting.asks) == 0 })
	s.reach("Approvals", semantic.Button)
	if !s.shows("Nothing waits for an answer. When a harness asks before it acts, the question shows here.") {
		t.Fatalf("an empty list says nothing; there is: %s", strings.Join(s.names(), ", "))
	}
	// one that arrives later opens into the list
	s.demo.Arrive()
	s.await("one arrives", func() bool { return len(s.page.waiting.asks) == 1 })
	if _, ok := s.control("Allow once", semantic.Button); !ok {
		t.Fatal("the approval that arrived cannot be answered on the board")
	}
}

func TestWithTheGateOffTheBoardOffersItsSwitch(t *testing.T) {
	s := newStage(t, stageOptions{})
	off := false
	s.store.GateSet(wire.GateSetArgs{On: &off}, nil)
	s.await("the Gate switches off", func() bool { return !s.store.Snapshot().Gate.On })
	if _, ok := s.control("Tokens over time", semantic.Unknown); ok {
		t.Fatal("the chart is still drawn with the Gate off")
	}
	if !s.shows("Off") || !s.shows("The Gate is off. Switch it on and this chart counts every token your harnesses send through it, hour by hour.") {
		t.Fatalf("the Gate being off is not explained; there is: %s", strings.Join(s.names(), ", "))
	}
	if _, ok := s.control("7 days", semantic.Button); ok {
		t.Fatal("the range tabs are offered with nothing to range over")
	}

	// a refusal is told beside the switch, which goes back to off
	s.demo.FailGate(wire.OpGateSet, "Port 4102 is taken by another program.")
	s.click("Gate", semantic.Switch)
	s.await("the refusal is told", func() bool { return s.shows("Port 4102 is taken by another program.") })
	if node, _ := s.control("Gate", semantic.Switch); node.Desc.Selected || s.store.Snapshot().Gate.On {
		t.Fatal("the switch stands on after the Gate refused")
	}

	// by keyboard, once the Gate takes it
	s.demo.FailGate(wire.OpGateSet, "")
	s.tabTo("the Gate switch", func() any { return &s.page.off.power.Clickable })
	s.press(key.NameSpace)
	s.await("the Gate switches on", func() bool { return s.store.Snapshot().Gate.On })
	s.await("the ledger is read again", func() bool { return s.page.usage.have })
	s.plot()
	if s.shows("Port 4102 is taken by another program.") {
		t.Fatal("the old refusal is still told with the Gate on")
	}
}

func TestAFirstRunSaysWhatIsMissingInsteadOfDrawingZeros(t *testing.T) {
	s := newStage(t, stageOptions{fresh: true})
	for _, want := range []string{
		"No harness is chosen yet.",
		"No provider is added yet.",
		"No request went through the Gate in the last 24 hours.",
	} {
		if !s.shows(want) {
			t.Fatalf("a first run does not say %q; there is: %s", want, strings.Join(s.names(), ", "))
		}
	}
	if _, ok := s.control("Tokens over time", semantic.Unknown); ok {
		t.Fatal("a first run draws a chart of nothing")
	}
	for _, gone := range []string{"By harness", "By model", "Failures and failovers", "Requests"} {
		if s.shows(gone) {
			t.Fatalf("a first run still shows %q with nothing to put under it", gone)
		}
	}
	// nothing has gone through yet, so there is no range to switch between
	if _, ok := s.control("7 days", semantic.Button); ok {
		t.Fatal("a first run offers a range to switch with nothing to switch between")
	}
	// a route can still open a range, and the empty week is told as a week
	s.page.Route("7d")
	s.frame()
	s.await("the week is read", func() bool { return s.page.usage.current() && s.page.usage.now.span == 1 })
	if !s.shows("No request went through the Gate in the last 7 days.") {
		t.Fatal("the empty week is not told as a week")
	}
	s.click("Add a provider", semantic.Button)
	s.wentTo("models")
	// the first step is on Oni's plaque, under its sentence
	s.went = nil
	s.click("Connect a harness", semantic.Button)
	s.wentTo("harnesses")
}

func TestOnlyANewSetupOffersAHarnessStep(t *testing.T) {
	s := newStage(t, stageOptions{})
	if s.shows("Connect a harness") {
		t.Fatal("a connected harness is still offered to be connected")
	}
}

func TestALedgerThatCannotBeReadSaysSoAndCanBeTriedAgain(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.demo.FailGate(wire.OpGateUsage, "The ledger is being compacted.")
	s.click("7 days", semantic.Button)
	s.await("the failure is told", func() bool {
		return s.shows("The Gate's ledger could not be read. The ledger is being compacted.")
	})
	if _, ok := s.control("Tokens over time", semantic.Unknown); ok {
		t.Fatal("the last day's chart stands under the 7 days tab")
	}
	// it is not asked again by itself: the page rests
	asked := s.page.usage.gen
	s.settle()
	if s.page.usage.gen != asked {
		t.Fatal("a failed read was tried again without being asked")
	}
	s.demo.FailGate(wire.OpGateUsage, "")
	s.click("Try again", semantic.Button)
	s.await("the week is read", func() bool { return s.page.usage.current() && s.page.usage.now.span == 1 })
	s.plot()
}

func TestRequestsThatFinishShowOnTheBoard(t *testing.T) {
	s := newStage(t, stageOptions{tick: true})
	counted := s.page.usage.now.totals.Requests
	s.await("the Gate reads as active", func() bool { return s.shows("Active") })
	// the ledger is read again once the pause between two reads has passed
	s.now = s.now.Add(refreshEvery + time.Second)
	s.await("the new requests are counted", func() bool { return s.page.usage.now.totals.Requests > counted })
}

func TestTheLatestRowsFollowTheTimelineWithoutModelRequests(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.reach("Activity", semantic.Button)
	s.demo.Happen(1)
	var newest wire.Entry
	s.await("something happens", func() bool {
		acts := newestActs(s.store.Snapshot().Activity)
		if len(acts) == 0 {
			return false
		}
		newest = acts[0]
		return newest.Time > stageTime.Add(-time.Second).UnixMilli()
	})
	if !s.shows(newest.Title) {
		t.Fatalf("what just happened, %q, is not among the latest; there is: %s", newest.Title, strings.Join(s.names(), ", "))
	}
	s.click("Activity", semantic.Button)
	s.wentTo("activity")
}

func TestLatestSkipsModelRequests(t *testing.T) {
	entries := []wire.Entry{
		{ID: "1", Kind: "model"}, {ID: "2", Kind: "ask"}, {ID: "3", Kind: "model"}, {ID: "4", Kind: "tool"},
		{ID: "5", Kind: "use"}, {ID: "6", Kind: "model"}, {ID: "7", Kind: "context"}, {ID: "8", Kind: "action"},
		{ID: "9", Kind: "control"}, {ID: "10", Kind: "kura"}, {ID: "11", Kind: "ask"},
	}
	var got []string
	for _, entry := range newestActs(entries) {
		got = append(got, entry.ID)
	}
	// one more than the six shown is kept, for the row that is leaving
	if want := []string{"2", "4", "5", "7", "8", "9", "10"}; !slices.Equal(got, want) {
		t.Fatalf("the latest rows are %v, want %v", got, want)
	}
}

func TestLatestSaysARefusedCallWasDenied(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.reach("Activity", semantic.Button)
	if s.shows("Denied") {
		t.Fatal("the board says Denied before anything was refused")
	}
	// the demo's live script reaches its refused command on the sixth event
	s.demo.Happen(6)
	var refused wire.Entry
	s.await("a command is refused", func() bool {
		acts := newestActs(s.store.Snapshot().Activity)
		if len(acts) == 0 {
			return false
		}
		refused = acts[0]
		return refused.Fields["code"] == wire.CodeDenied
	})
	if refused.Outcome != "failed" {
		t.Fatalf("the log wrote the refused call as %q, want failed with the code beside it", refused.Outcome)
	}
	if !s.shows(refused.Title) || !s.shows("Denied") {
		t.Fatalf("the refused call %q does not read as denied; there is: %s", refused.Title, strings.Join(s.names(), ", "))
	}
}

func TestEveryEndInTheDemoTimelineIsPutInWords(t *testing.T) {
	s := newStage(t, stageOptions{})
	// on top of the seeded day: the live script with its refused command, and an approval answered no
	s.demo.Happen(8)
	pending := s.pending()
	s.store.ApprovalsAnswer(pending[0], wire.VerdictDeny, nil)
	s.await("the approval is denied", func() bool { return !slices.Contains(s.pending(), pending[0]) })
	s.await("the refused command is on the timeline", func() bool {
		return slices.ContainsFunc(s.store.Snapshot().Activity, func(e wire.Entry) bool { return e.Fields["code"] == wire.CodeDenied })
	})
	seen := map[string]bool{}
	for _, entry := range s.store.Snapshot().Activity {
		word, notable := outcome(entry)
		code := entry.Fields["code"]
		seen[entry.Outcome+" "+code] = true
		switch {
		case entry.Outcome == "ok":
			if notable {
				t.Errorf("%q went through and is told as %q", entry.Title, word)
			}
		case entry.Outcome == "failed" && code == wire.CodeDenied, entry.Outcome == "denied":
			if word != "Denied" {
				t.Errorf("%q was refused and is told as %q", entry.Title, word)
			}
		case entry.Outcome == "failed":
			if !notable || word == "" {
				t.Errorf("%q failed and the board does not say so", entry.Title)
			}
		case strings.HasPrefix(entry.Outcome, "status "), strings.HasPrefix(entry.Outcome, "exit "):
			// a use of a stored item: told only when it went badly, checked below
		default:
			t.Errorf("%q ended as %q, a word the log does not write", entry.Title, entry.Outcome)
		}
	}
	for _, want := range []string{"ok ", "failed denied"} {
		if !seen[want] {
			t.Errorf("the demo's timeline holds no entry that ended as %q, so this test proved nothing about it", want)
		}
	}
}

func TestOutcomeWords(t *testing.T) {
	failed := func(code string) wire.Entry {
		return wire.Entry{Outcome: "failed", DurationMs: 40, Fields: map[string]string{"code": code}}
	}
	for _, c := range []struct {
		entry   wire.Entry
		word    string
		notable bool
	}{
		{wire.Entry{Outcome: "ok", DurationMs: 64}, "64 ms", false},
		{wire.Entry{Outcome: "ok", DurationMs: 2140}, "2.1 s", false},
		{wire.Entry{Outcome: "ok"}, "", false},
		{failed(""), "Failed", true},
		{failed(wire.CodeInternal), "Failed", true},
		{failed(wire.CodeDenied), "Denied", true},
		{failed(wire.CodeCancelled), "Cancelled", true},
		{failed(wire.CodeTimeout), "Timed out", true},
		{failed(wire.CodeLocked), "Kura was locked", true},
		{wire.Entry{Outcome: "denied"}, "Denied", true},
		{wire.Entry{Outcome: "cancelled"}, "Cancelled", true},
		{wire.Entry{Outcome: "status 200", DurationMs: 212}, "212 ms", false},
		{wire.Entry{Outcome: "status 403"}, "Answered 403", true},
		{wire.Entry{Outcome: "exit 0", DurationMs: 380}, "380 ms", false},
		{wire.Entry{Outcome: "exit 2"}, "Exited 2", true},
	} {
		if word, notable := outcome(c.entry); word != c.word || notable != c.notable {
			t.Errorf("an entry that ended %q with code %q reads %q (notable %v), want %q (%v)",
				c.entry.Outcome, c.entry.Fields["code"], word, notable, c.word, c.notable)
		}
	}
}

func TestFiguresFromTheRequestRows(t *testing.T) {
	rows := []wire.RequestRow{
		{Time: 1000, Status: 200, TTFBMs: 900, Attempts: 1},
		{Time: 2000, Status: 200, TTFBMs: 300, Attempts: 2},
		{Time: 3000, Status: 502, TTFBMs: 50, Attempts: 3},
		{Time: 4000, Status: 200, TTFBMs: 500, Attempts: 1},
		{Time: 5000, Status: 200, TTFBMs: 700, Attempts: 1},
		{Time: 9000, Status: 200, TTFBMs: 10, Attempts: 2},
	}
	got := recentOf(rows, 1000, 5000)
	// the failed request and the one outside the range have no say in the median
	if got.rows != 4 || got.medianMs != 600 || got.failovers != 2 {
		t.Fatalf("recentOf = %+v, want 4 rows, a median of 600 ms and 2 failovers", got)
	}
	if odd := recentOf(rows[:4], 0, 9000); odd.medianMs != 500 {
		t.Fatalf("the median of 900, 300 and 500 is %d", odd.medianMs)
	}
	if none := recentOf(nil, 0, 9000); none.rows != 0 || none.medianMs != 0 {
		t.Fatalf("no rows give %+v", none)
	}
}

func TestAReadingFoldsTheLedgersSeries(t *testing.T) {
	result := wire.GateUsageResult{
		Buckets: []int64{0, 3600000},
		Series: []wire.Series{
			{Key: "a", Requests: []int64{2, 1}, Input: []int64{100, 10}, CacheWrite: []int64{20, 0}, CacheRead: []int64{300, 0}, Output: []int64{40, 5}, Saved: []int64{7, 0}},
			{Key: "b", Requests: []int64{1, 0}, Input: []int64{50, 0}, Output: []int64{10, 0}},
		},
	}
	cols := columns(result)
	// a cache write is input that was sent, so it stands with the fresh input
	if want := (bucket{start: 0, requests: 3, input: 170, output: 50, cached: 300, saved: 7}); cols[0] != want {
		t.Fatalf("the first column is %+v, want %+v", cols[0], want)
	}
	ranks := shares(result)
	if len(ranks) != 2 || ranks[0].key != "a" || ranks[0].tokens != 475 || ranks[1].tokens != 60 {
		t.Fatalf("the ranking is %+v", ranks)
	}
	if sum := ranks[0].part + ranks[1].part; sum < .999 || sum > 1.001 {
		t.Fatalf("the shares add up to %v", sum)
	}
}

func TestNumbersAreWrittenToBeRead(t *testing.T) {
	for n, want := range map[int64]string{0: "0", 7: "7", 999: "999", 1000: "1,000", 412208: "412,208", 16698123: "16,698,123", -1500: "-1,500"} {
		if got := grouped(n); got != want {
			t.Errorf("grouped(%d) = %q, want %q", n, got, want)
		}
	}
	for peak, want := range map[float64]float64{0: 1, 1: 1, 950: 1000, 1100: 1200, 1250000: 1500000, 7400000: 8000000, 9100000: 10000000} {
		if got := scaleTop(peak); got != want {
			t.Errorf("scaleTop(%v) = %v, want %v", peak, got, want)
		}
	}
}

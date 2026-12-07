package shell

import (
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/semantic"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	oniconn "ryoku/oni/app/internal/oni/conn"
	onidemo "ryoku/oni/app/internal/oni/demo"
	"ryoku/oni/app/internal/oni/launch"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/pages/registry"
	"ryoku/oni/app/internal/protocol"
)

// oniStage is the window open on the Oni area at a route, on the Oni demo.
func oniStage(t *testing.T, route string, options ...Options) *stage {
	t.Helper()
	size := image.Pt(1180, 760)
	var option Options
	if len(options) > 0 {
		option = options[0]
	}
	if option.Width > 0 {
		size = image.Pt(option.Width, option.Height)
	}
	if option.Look == (look.Choice{}) {
		option.Look = look.Choice{Mode: "dark", Design: "lithic", Colours: "ryoku"}
	}
	s := newStage(t, size, option)
	want := oniconn.Ready
	if option.DemoOff {
		want = oniconn.Off
	}
	s.awaitOni("the Oni demo answers", func() bool { return s.runtime.oni.Snapshot().Phase == want })
	s.open(route)
	return s
}

// control finds what a screen reader would call name and treat as class.
func (s *stage) control(name string, class semantic.ClassOp) (input.SemanticNode, bool) {
	for _, node := range s.nodes() {
		if node.Desc.Class == class && (node.Desc.Label == name || node.Desc.Description == name) {
			return node, true
		}
	}
	return input.SemanticNode{}, false
}

func (s *stage) clickControl(name string, class semantic.ClassOp) {
	s.t.Helper()
	node, ok := s.control(name, class)
	if !ok {
		s.t.Fatalf("no %v on screen is called %q; there is: %s", class, name, strings.Join(s.names(), ", "))
	}
	s.clickAt(centre(node.Desc.Bounds))
}

// awaitOni draws until Oni's demo has made something true; its link takes
// longer than Rashin's to notice a daemon gone.
func (s *stage) awaitOni(what string, ready func() bool) {
	s.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !ready() {
		if time.Now().After(deadline) {
			s.t.Fatalf("never happened: %s", what)
		}
		time.Sleep(2 * time.Millisecond)
		s.frame()
	}
	s.settle()
}

// shows reports whether the words are on screen.
func (s *stage) shows(words string) bool {
	for _, node := range s.nodes() {
		if node.Desc.Label == words {
			return true
		}
	}
	return false
}

// onOni asserts the window shows the Oni area at a place.
func (s *stage) onOni(route string) {
	s.t.Helper()
	if s.workspaceTab() != env.TabOni || s.shell.oni.Route() != route {
		s.t.Fatalf("the window shows %q at %q, want the Oni area at %q", s.workspaceTab(), s.shell.oni.Route(), route)
	}
}

func (s *stage) workspaceTab() string { return s.shell.workspacePlace().Tab }

func TestTheOniDestinationListsOnisPagesAndEachOpensWithAPress(t *testing.T) {
	s := oniStage(t, "ask")
	s.clickControl("Oni", semantic.Button)
	s.onOni(pages.Overview)
	list := registry.Rail()
	// last to first, so the overview the area opens on is reached by a press too
	for index := len(list) - 1; index >= 0; index-- {
		page := list[index]
		s.clickControl(page.Title(), semantic.Button)
		s.onOni(page.ID())
		if node, ok := s.control(page.Title(), semantic.Button); !ok || !node.Desc.Selected {
			t.Fatalf("the list does not mark %s as the page shown", page.Title())
		}
	}
}

func TestTheSampleMarkStandsOnlyOverRashinsDestinations(t *testing.T) {
	s := oniStage(t, "ask")
	if !s.shows("Example data") {
		t.Fatalf("Ask shows no sample mark; there is: %v", s.names())
	}
	s.open("oni/kura")
	if s.shows("Example data") {
		t.Fatal("the Oni area, on Oni itself, says it shows sample data")
	}
}

func TestTheDestinationCountsTheApprovalsOniWaitsOn(t *testing.T) {
	s := oniStage(t, "ask")
	waiting := len(s.runtime.oni.Snapshot().Pending)
	if waiting == 0 {
		t.Fatal("the demo has no approval waiting; the test needs one")
	}
	if s.shell.router.Waiting != waiting {
		t.Fatalf("the destination counts %d approvals, Oni waits on %d", s.shell.router.Waiting, waiting)
	}
}

func TestTheMasterSwitchTurnsOniOffAndTheOffStateTurnsItOn(t *testing.T) {
	s := oniStage(t, "oni/overview")
	if node, ok := s.control("Oni", semantic.Switch); !ok || !node.Desc.Selected {
		t.Fatalf("the master switch does not stand at on while Oni runs (found %v)", ok)
	}
	s.clickControl("Oni", semantic.Switch)
	s.awaitOni("Oni switches off", func() bool { return s.runtime.oni.Snapshot().Phase == oniconn.Off })
	if !s.shows("Oni is off") {
		t.Fatalf("the off state is not on the stage; there is: %v", s.names())
	}
	// off is a state of every page, and the list still moves between them
	s.clickControl("Kura", semantic.Button)
	s.onOni(pages.Kura)
	if !s.shows("Oni is off") {
		t.Fatal("a page shows its content while Oni is off")
	}
	s.clickControl("Turn Oni on", semantic.Button)
	s.awaitOni("Oni switches on", func() bool {
		snap := s.runtime.oni.Snapshot()
		return snap.Phase == oniconn.Ready && snap.Loaded
	})
	if s.shows("Oni is off") {
		t.Fatal("the off state stays on the stage after Oni came back")
	}
	s.onOni(pages.Kura)
}

func TestStartingWhileOniIsOffShowsTheOffState(t *testing.T) {
	s := oniStage(t, "oni", Options{DemoOff: true})
	if !s.shows("Oni is off") {
		t.Fatalf("the off state is not on the stage; there is: %v", s.names())
	}
	s.clickControl("Oni", semantic.Switch)
	s.awaitOni("Oni switches on", func() bool { return s.runtime.oni.Snapshot().Phase == oniconn.Ready })
	if s.shows("Oni is off") {
		t.Fatal("the off state stays on the stage after the switch turned Oni on")
	}
}

func TestALostDaemonKeepsThePageUnderABanner(t *testing.T) {
	s := oniStage(t, "oni/overview")
	s.runtime.oniDemo.Crash()
	s.awaitOni("the link is lost", func() bool { return s.runtime.oni.Snapshot().Phase == oniconn.Lost })
	if !s.shows(s.runtime.oni.Snapshot().Problem) {
		t.Fatalf("the banner does not say what is wrong; there is: %v", s.names())
	}
	if s.shows("Reaching Oni") {
		t.Fatal("the page gave way to a waiting state though its data is still here")
	}
	if err := s.runtime.oniDemo.TurnOn(t.Context()); err != nil {
		t.Fatal(err)
	}
	s.awaitOni("the link returns", func() bool { return s.runtime.oni.Snapshot().Phase == oniconn.Ready })
}

func TestARouteOpensItsOniPageAndPlace(t *testing.T) {
	s := oniStage(t, "ask")
	for _, check := range []struct{ route, want string }{
		{"oni/kura", "kura"},
		{"kura/logins", "kura/logins"},
		{"/models/usage/", "models/usage"},
		{"oni/widgets", "widgets"},
		{"oni/nowhere", pages.Overview},
		{"activity", "activity"},
		{"approvals/grants", "approvals/grants"},
	} {
		s.open(check.route)
		s.onOni(check.want)
	}
	// the area keeps its last page for a route that names none
	s.open("ask")
	s.open("oni")
	s.onOni("approvals/grants")
	// the ledger is Rashin's team record, not Oni's activity
	s.open("ledger")
	if s.workspaceTab() != protocol.TabActivity {
		t.Fatalf("ledger opened %q", s.workspaceTab())
	}
}

func TestTheGalleryIsOffTheListAndNeedsNoDaemon(t *testing.T) {
	s := oniStage(t, "oni/widgets", Options{DemoOff: true})
	if !s.shows("Widgets") || s.shows("Oni is off") {
		t.Fatalf("the gallery is not on the stage while Oni is off; there is: %v", s.names())
	}
	for _, page := range registry.Rail() {
		if node, ok := s.control(page.Title(), semantic.Button); !ok || node.Desc.Selected {
			t.Fatalf("the list marks %s though the gallery is on the stage", page.Title())
		}
	}
}

func TestEscapeLeavesAPlaceInsideAnOniPage(t *testing.T) {
	s := oniStage(t, "oni/kura/logins")
	s.press(key.NameEscape, 0)
	s.onOni(pages.Kura)
}

func TestASecondLaunchHandsItsRouteToTheRunningWindow(t *testing.T) {
	s := oniStage(t, "ask")
	first, primary, err := launch.Acquire("")
	if err != nil || !primary {
		t.Fatalf("the first launch is not the instance: primary %v, %v", primary, err)
	}
	defer first.Close()
	second, primary, err := launch.Acquire("oni/approvals/grants")
	if err != nil || primary || second != nil {
		t.Fatalf("a second launch became an instance of its own: primary %v, %v", primary, err)
	}
	s.awaitOni("the route arrives", func() bool { return s.shell.takeOpens(first.Routes()) })
	s.onOni("approvals/grants")
}

// TestOnlyTheOniPageInFrontOfTheReaderIsShown follows the page the area
// counts as shown, the one that hears Leave when it goes: another page,
// another destination, Oni off, a lost link, a hidden window.
func TestOnlyTheOniPageInFrontOfTheReaderIsShown(t *testing.T) {
	s := oniStage(t, "oni/kura")
	expect := func(want, when string) {
		t.Helper()
		if got := s.shell.oni.Showing(); got != want {
			t.Fatalf("%s: the area shows %q, want %q", when, got, want)
		}
	}
	expect(pages.Kura, "on the page")
	s.open("oni/kura/logins")
	expect(pages.Kura, "a place inside the same page")
	s.clickControl("Models", semantic.Button)
	expect(pages.Models, "another Oni page chosen")
	s.clickControl("Kura", semantic.Button)
	// search opens over the page, which is still there under it
	s.press("K", key.ModShortcut)
	expect(pages.Kura, "search open over the page")
	s.press(key.NameEscape, 0)
	s.clickControl("Ask", semantic.Button)
	expect("", "another destination chosen")
	s.open("oni")
	expect(pages.Kura, "back in the Oni area")
	s.open("settings")
	expect(pages.Kura, "Settings over the page")
	s.open("oni/kura")

	s.clickControl("Oni", semantic.Switch)
	s.awaitOni("Oni switches off", func() bool { return s.runtime.oni.Snapshot().Phase == oniconn.Off })
	expect("", "Oni switched off")
	s.clickControl("Turn Oni on", semantic.Button)
	s.awaitOni("Oni switches on", func() bool { return s.runtime.oni.Snapshot().Phase == oniconn.Ready })
	expect(pages.Kura, "Oni back on")

	s.runtime.oniDemo.Crash()
	s.awaitOni("the link is lost", func() bool { return s.runtime.oni.Snapshot().Phase == oniconn.Lost })
	expect("", "the link lost")
	if err := s.runtime.oniDemo.TurnOn(t.Context()); err != nil {
		t.Fatal(err)
	}
	s.awaitOni("the link returns", func() bool { return s.runtime.oni.Snapshot().Phase == oniconn.Ready })
	expect(pages.Kura, "the link back")

	// the window minimised or closed
	s.shell.oni.Hide()
	expect("", "the window hidden")
	s.frame()
	expect(pages.Kura, "the window shown again")
}

func TestAnOniQuestionStandsOverTheWindowAndGrowsOutOfItsButton(t *testing.T) {
	// tall enough that the Knowledge page's Clear stands in the window
	s := oniStage(t, "oni/knowledge", Options{Width: 1180, Height: 1500})
	node, ok := s.control("Clear", semantic.Button)
	if !ok {
		t.Fatalf("the Knowledge page has no Clear button; there is: %v", s.names())
	}
	s.clickControl("Clear", semantic.Button)
	dialog, open := s.shell.oni.Asking()
	if !open {
		t.Fatalf("the press at %v asked nothing; there is: %v", node.Desc.Bounds, s.names())
	}
	// the frame read the area's Overlay as a dialog open, so its shortcuts stand down
	if !s.shell.router.Modal {
		t.Fatal("the window does not know an Oni dialog is open")
	}
	if got := dialog.Origin.Bounds; got != node.Desc.Bounds {
		t.Fatalf("the question grows out of %v, the button is at %v", got, node.Desc.Bounds)
	}
	s.clickControl("Clear the asks", semantic.Button)
	if got := dialog.Origin.Bounds; !got.Empty() {
		t.Fatalf("the question closes into %v, where the button was", got)
	}
	if s.shell.router.Modal {
		t.Fatal("the window still holds its shortcuts back after the question closed")
	}
}

func TestLeavingTheAreaPutsAQuestionAway(t *testing.T) {
	s := oniStage(t, "oni/knowledge", Options{Width: 1180, Height: 1500})
	s.clickControl("Clear", semantic.Button)
	if _, open := s.shell.oni.Asking(); !open {
		t.Fatal("the press asked nothing")
	}
	// a later launch can take the window elsewhere while the question stands
	s.shell.openRoute("ask")
	s.settle()
	if _, open := s.shell.oni.Asking(); open {
		t.Fatal("a question asked on an Oni page stays open over Ask")
	}
}

func TestTheHeaderLeavesItsStateLineToTheOverview(t *testing.T) {
	s := oniStage(t, "oni/overview")
	line := func() bool {
		for _, node := range s.nodes() {
			if node.Desc.Label == "Gate" && node.Desc.Description == ":4102" {
				return true
			}
		}
		return false
	}
	if line() {
		t.Fatal("the header repeats the overview's own state")
	}
	if _, ok := s.control("Oni", semantic.Switch); !ok {
		t.Fatal("the master switch left the overview's header with the state line")
	}
	s.clickControl("Activity", semantic.Button)
	if !line() {
		t.Fatalf("the header shows no state line on another page; there is: %v", s.names())
	}
}

func TestTheStateLineLeavesANarrowPaneAlone(t *testing.T) {
	s := oniStage(t, "oni/activity", Options{Width: MinWidth, Height: MinHeight})
	for _, node := range s.nodes() {
		if node.Desc.Label == "Gate" && node.Desc.Description == ":4102" {
			t.Fatal("the narrow window repeats what the pages say in its header")
		}
	}
}

func TestTheDemosKuraCanStartOpenAndProvedInThisWindow(t *testing.T) {
	s := oniStage(t, "oni/kura", Options{DemoKura: onidemo.KuraOpen})
	s.awaitOni("Kura is open here", func() bool {
		snap := s.runtime.oni.Snapshot()
		return snap.KuraOpen && !snap.Kura.Locked
	})
}

// oniPlaces are every Oni page and the places inside each that a route opens.
var oniPlaces = []string{
	"overview", "overview/7d", "overview/30d",
	"harnesses", "harnesses/omp", "harnesses/codex", "harnesses/pi", "harnesses/hermes",
	"models", "models/providers", "models/models", "models/routes", "models/clients", "models/savers",
	"kura", "kura/itself",
	"approvals", "approvals/waiting", "approvals/rules", "approvals/grants", "approvals/shield",
	"activity", "activity/gate", "activity/log",
	"knowledge", "knowledge/skill",
	"widgets",
}

func TestNoOniPlaceAsksForAFrameAtRest(t *testing.T) {
	s := oniStage(t, "oni")
	anim.SetReduce(false)
	for _, route := range oniPlaces {
		s.open("oni/" + route)
		if frames := s.idleFrames(3*time.Second, 30*time.Second); frames != 0 {
			t.Errorf("oni/%s asked for %d frames in thirty seconds at rest", route, frames)
		}
	}
}

package shell

import (
	"image"
	"testing"

	"gioui.org/io/key"
	"gioui.org/io/semantic"

	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/demo"
	"ryoku/oni/app/internal/oni/pages"
)

// watched stands in for a page and counts the times it is told to go.
type watched struct {
	pages.Page
	left int
}

func (w *watched) Leave() { w.left++ }

// watch puts a counting page in a rail page's place.
func (s *stage) watch(id string) *watched {
	index := s.shell.index(id)
	w := &watched{Page: s.shell.pages[index]}
	s.shell.pages[index] = w
	return w
}

func TestAPageIsToldEachTimeItStopsBeingShown(t *testing.T) {
	s := newStage(t, Options{Route: "kura"})
	kura := s.watch(pages.Kura)
	s.frame()
	expect := func(want int, when string) {
		t.Helper()
		if kura.left != want {
			t.Fatalf("%s: the page was told to go %d times, want %d", when, kura.left, want)
		}
	}
	expect(0, "while it is shown")

	s.shell.open(Route{Page: pages.Kura, Sub: "logins"})
	s.settle()
	expect(0, "a place inside the same page")

	s.click("Models", semantic.Button)
	expect(1, "another page chosen")
	s.click("Kura", semantic.Button)
	s.settle()
	expect(1, "back on the page")

	s.click("Oni", semantic.Switch)
	s.await("Oni switches off", func() bool { return s.runtime.store.Snapshot().Phase == conn.Off })
	expect(2, "Oni switched off")
	s.click("Turn Oni on", semantic.Button)
	s.await("Oni switches on", func() bool { return s.runtime.store.Snapshot().Phase == conn.Ready })
	expect(2, "Oni back on")

	s.runtime.demo.Crash()
	s.await("the link is lost", func() bool { return s.runtime.store.Snapshot().Phase == conn.Lost })
	expect(3, "the link lost")
	if err := s.runtime.demo.TurnOn(t.Context()); err != nil {
		t.Fatal(err)
	}
	s.await("the link returns", func() bool { return s.runtime.store.Snapshot().Phase == conn.Ready })
	expect(3, "the link back")

	// the window minimised or closed
	s.shell.Hide()
	expect(4, "the window hidden")
	s.shell.Hide()
	expect(4, "hidden twice")
	s.frame()
	s.shell.Hide()
	expect(5, "shown and hidden again")
}

func TestTheHeaderLeavesItsStateLineToTheOverview(t *testing.T) {
	s := newStage(t, Options{})
	line := func() bool {
		for _, node := range s.router.AppendSemantics(nil) {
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
	s.click("Activity", semantic.Button)
	if !line() {
		t.Fatalf("the header shows no state line on another page; there is: %v", s.names())
	}
}

func TestTabReachesAControlBelowTheFoldAndBringsItIntoView(t *testing.T) {
	// the gallery's one action stands at the foot of a sheet several windows tall
	s := newStage(t, Options{Route: "widgets", Width: MinWidth, Height: MinHeight})
	action, ok := s.control("Add a provider", semantic.Button)
	if !ok {
		t.Fatalf("the action below the fold is not laid out, so nothing can focus it; there is: %v", s.names())
	}
	window := image.Rectangle{Max: s.size}
	if action.Desc.Bounds.Overlaps(window) {
		t.Fatalf("the action at %v is already in the window; the test needs it below the fold", action.Desc.Bounds)
	}
	// nothing but the focus moves the sheet here, so the action comes into the window only by being focused
	inView := func() bool {
		action, _ := s.control("Add a provider", semantic.Button)
		return action.Desc.Bounds.In(window)
	}
	for presses := 0; !inView(); presses++ {
		if presses > 40 {
			t.Fatal("Tab never brought the action below the fold into the window")
		}
		s.press(key.NameTab, 0)
	}
}

func TestAFirstRunDemoStartsWithNothingSetUp(t *testing.T) {
	s := newStage(t, Options{DemoFresh: true})
	snap := s.runtime.store.Snapshot()
	if snap.Kura.Exists {
		t.Fatal("a first run already has a Kura store")
	}
}

func TestTheDemosKuraCanStartOpenAndProvedInThisWindow(t *testing.T) {
	s := newStage(t, Options{Route: "kura", DemoKura: demo.KuraOpen})
	s.await("Kura is open here", func() bool {
		snap := s.runtime.store.Snapshot()
		return snap.KuraOpen && !snap.Kura.Locked
	})
}

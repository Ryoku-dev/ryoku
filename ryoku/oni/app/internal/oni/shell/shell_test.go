package shell

import (
	"testing"

	"gioui.org/io/key"
	"gioui.org/io/semantic"

	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/launch"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/pages/registry"
)

func TestEveryRailPageOpensWithAPress(t *testing.T) {
	s := newStage(t, Options{})
	list := registry.Rail()
	// last to first, so the overview the window opens on is reached by a press too
	for index := len(list) - 1; index >= 0; index-- {
		page := list[index]
		s.click(page.Title(), semantic.Button)
		s.on(page.ID(), "")
		if node, ok := s.control(page.Title(), semantic.Button); !ok || !node.Desc.Selected {
			t.Fatalf("the rail does not mark %s as the page on the stage", page.Title())
		}
	}
}

func TestTheMarkOpensTheOverview(t *testing.T) {
	s := newStage(t, Options{Route: "activity"})
	s.on(pages.Activity, "")
	s.click("Oni", semantic.Button)
	s.on(pages.Overview, "")
}

func TestControlAndADigitOpenEachPage(t *testing.T) {
	s := newStage(t, Options{})
	list := registry.Rail()
	for index := len(list) - 1; index >= 0; index-- {
		s.press(key.Name(rune('1'+index)), key.ModShortcut)
		s.on(list[index].ID(), "")
	}
	// a digit past the rail's end names no page
	s.press("9", key.ModShortcut)
	s.on(pages.Overview, "")
}

func TestArrowKeysWalkTheRailAndReturnOpens(t *testing.T) {
	s := newStage(t, Options{})
	// the name of the rail tile that holds the keyboard focus
	focused := func() string {
		source := s.router.Source()
		if source.Focused(&s.shell.rail.home.Clickable) {
			return "Oni"
		}
		for index := range s.shell.rail.items {
			if source.Focused(&s.shell.rail.items[index].Clickable) {
				return s.shell.pages[index].Title()
			}
		}
		return ""
	}
	// Tab enters the window at its first control, the mark
	for _, step := range []struct {
		key  key.Name
		want string
	}{
		{key.NameTab, "Oni"}, {key.NameDownArrow, "Overview"}, {key.NameDownArrow, "Harnesses"}, {key.NameUpArrow, "Overview"},
		{key.NameEnd, "Knowledge"}, {key.NameDownArrow, "Knowledge"}, {key.NameHome, "Overview"}, {key.NameUpArrow, "Oni"},
	} {
		s.press(step.key, 0)
		if got := focused(); got != step.want {
			t.Fatalf("after %s the rail's focus is on %q, want %q", step.key, got, step.want)
		}
	}
	// moving the focus opens nothing; Return on a tile does
	s.on(pages.Overview, "")
	s.press(key.NameDownArrow, 0)
	s.press(key.NameDownArrow, 0)
	s.press(key.NameReturn, 0)
	s.on(pages.Harnesses, "")
}

func TestTheMasterSwitchTurnsOniOffAndTheOffStateTurnsItOn(t *testing.T) {
	s := newStage(t, Options{})
	if node, ok := s.control("Oni", semantic.Switch); !ok || !node.Desc.Selected {
		t.Fatalf("the master switch does not stand at on while Oni runs (found %v)", ok)
	}
	s.click("Oni", semantic.Switch)
	s.await("Oni switches off", func() bool { return s.runtime.store.Snapshot().Phase == conn.Off })
	if !s.shows("Oni is off") {
		t.Fatalf("the off state is not on the stage; there is: %v", s.names())
	}
	if node, _ := s.control("Oni", semantic.Switch); node.Desc.Selected {
		t.Fatal("the master switch still stands at on after Oni went off")
	}
	// off is a state of every page, and the rail still moves between them
	s.click("Kura", semantic.Button)
	s.on(pages.Kura, "")
	if !s.shows("Oni is off") {
		t.Fatal("a page shows its content while Oni is off")
	}

	s.click("Turn Oni on", semantic.Button)
	s.await("Oni switches on", func() bool {
		snap := s.runtime.store.Snapshot()
		return snap.Phase == conn.Ready && snap.Loaded
	})
	if s.shows("Oni is off") {
		t.Fatal("the off state stays on the stage after Oni came back")
	}
	s.on(pages.Kura, "")
}

func TestStartingWhileOniIsOffShowsTheOffState(t *testing.T) {
	s := newStage(t, Options{DemoOff: true})
	if !s.shows("Oni is off") {
		t.Fatalf("the off state is not on the stage; there is: %v", s.names())
	}
	s.click("Oni", semantic.Switch)
	s.await("Oni switches on", func() bool { return s.runtime.store.Snapshot().Phase == conn.Ready })
	if s.shows("Oni is off") {
		t.Fatal("the off state stays on the stage after the switch turned Oni on")
	}
}

func TestALostDaemonKeepsThePageUnderABanner(t *testing.T) {
	s := newStage(t, Options{})
	s.runtime.demo.Crash()
	s.await("the link is lost", func() bool { return s.runtime.store.Snapshot().Phase == conn.Lost })
	if !s.shows(s.runtime.store.Snapshot().Problem) {
		t.Fatalf("the banner does not say what is wrong; there is: %v", s.names())
	}
	if _, ok := s.control("Overview", semantic.Button); !ok || s.shows("Reaching Oni") {
		t.Fatal("the page gave way to a waiting state though its data is still here")
	}
	if err := s.runtime.demo.TurnOn(t.Context()); err != nil {
		t.Fatal(err)
	}
	s.await("the link returns", func() bool { return s.runtime.store.Snapshot().Phase == conn.Ready })
	if s.shows("Oni is not answering. Trying again.") {
		t.Fatal("the banner stays after the daemon came back")
	}
}

func TestARouteOpensItsPageAndPlace(t *testing.T) {
	for route, want := range map[string]Route{
		"":               {Page: pages.Overview},
		"kura":           {Page: pages.Kura},
		"kura/logins":    {Page: pages.Kura, Sub: "logins"},
		"/models/usage/": {Page: pages.Models, Sub: "usage"},
		"widgets":        {Page: "widgets"},
		"nowhere":        {Page: pages.Overview},
	} {
		t.Run(route, func(t *testing.T) {
			s := newStage(t, Options{Route: route})
			s.on(want.Page, want.Sub)
		})
	}
}

func TestTheGalleryIsOffTheRailAndNeedsNoDaemon(t *testing.T) {
	s := newStage(t, Options{Route: "widgets", DemoOff: true})
	if !s.shows("Widgets") || s.shows("Oni is off") {
		t.Fatalf("the gallery is not on the stage while Oni is off; there is: %v", s.names())
	}
	for _, page := range registry.Rail() {
		if node, ok := s.control(page.Title(), semantic.Button); !ok || node.Desc.Selected {
			t.Fatalf("the rail marks %s though the gallery is on the stage", page.Title())
		}
	}
}

func TestEscapeLeavesAPlaceInsideAPage(t *testing.T) {
	s := newStage(t, Options{Route: "kura/logins"})
	s.press(key.NameEscape, 0)
	s.on(pages.Kura, "")
}

func TestASecondLaunchHandsItsRouteToTheRunningWindow(t *testing.T) {
	s := newStage(t, Options{})
	first, primary, err := launch.Acquire("")
	if err != nil || !primary {
		t.Fatalf("the first launch is not the instance: primary %v, %v", primary, err)
	}
	defer first.Close()
	second, primary, err := launch.Acquire("approvals/grants")
	if err != nil || primary || second != nil {
		t.Fatalf("a second launch became an instance of its own: primary %v, %v", primary, err)
	}
	s.await("the route arrives", func() bool { return s.shell.takeOpens(first.Routes()) })
	s.on(pages.Approvals, "grants")
}

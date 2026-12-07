package models

import (
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/semantic"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"

	"ryoku/oni/wire"
)

func TestTheGateIsSwitchedOffAndOnAndTheNoteFollows(t *testing.T) {
	s := newStage(t, stageOptions{})
	if !s.shows("While the Gate is on, connected harnesses send their model requests through it.") {
		t.Fatal("the head does not say what the Gate does while it is on")
	}
	if got := s.description("Endpoint"); got != "http://127.0.0.1:4102" {
		t.Errorf("the endpoint reads %q", got)
	}
	s.click("Gate", semantic.Switch)
	s.await("the Gate is off", func() bool { return !s.store.Snapshot().Gate.On })
	if !s.showsPart("The Gate is off, so every harness talks to its own provider.") {
		t.Error("the head does not say what an off Gate means")
	}
	if got := s.description("Endpoint"); got != "Not listening" {
		t.Errorf("with the Gate off the endpoint reads %q", got)
	}
	// by keyboard: Space on the switch
	s.tabTo("the Gate's switch", &s.page.head.power.Clickable)
	s.press(key.NameSpace, 0)
	s.await("the Gate is on", func() bool { return s.store.Snapshot().Gate.On })
}

func TestARefusedGateSwitchSaysWhyAndStaysAsItWas(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.daemon.FailGate(wire.OpGateSet, "The Gate's settings could not be saved.")
	s.click("Gate", semantic.Switch)
	s.await("the refusal is said", func() bool { return s.shows("The Gate's settings could not be saved.") })
	if !s.store.Snapshot().Gate.On {
		t.Fatal("a refused switch turned the Gate off")
	}
	if !s.must("Gate", semantic.Switch).Desc.Selected {
		t.Error("the switch shows off though the Gate is on")
	}
}

func TestThePortIsChangedAndABadOneIsRefusedInTheDialog(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.click("Change the port", semantic.Button)
	s.press("A", key.ModShortcut)
	s.press(key.NameDeleteBackward, 0)
	s.write("80")
	s.click("Save port", semantic.Button)
	if !s.shows("A port is a number from 1024 to 65535.") {
		t.Fatalf("a port below 1024 is not refused; there is: %s", strings.Join(s.names(), " | "))
	}
	s.click("Port", semantic.Editor)
	s.press("A", key.ModShortcut)
	s.press(key.NameDeleteBackward, 0)
	s.write("4310")
	s.press(key.NameReturn, 0)
	s.await("the Gate listens on the new port", func() bool { return s.store.Snapshot().Gate.Port == 4310 })
	if got := s.description("Endpoint"); got != "http://127.0.0.1:4310" {
		t.Errorf("the endpoint reads %q after the port changed", got)
	}
	if s.shows("Save port") {
		t.Error("the dialog stays open after the port was saved")
	}
}

func TestCopyingTheEndpointSaysSo(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.click("Copy the endpoint", semantic.Button)
	if len(s.toasts) != 1 || !strings.Contains(s.toasts[0], "clipboard") {
		t.Errorf("copying said %v", s.toasts)
	}
}

func TestEveryTabOpensByPointerByKeyboardAndByRoute(t *testing.T) {
	s := newStage(t, stageOptions{})
	marks := map[string]string{
		"Models": "Models shown", "Routing": "Auto", "Clients": "Claude Code", "Savers": "Estimated tokens saved each day", "Providers": "OpenRouter",
	}
	for _, name := range []string{"Models", "Routing", "Clients", "Savers", "Providers"} {
		s.click(name, semantic.Button)
		s.await(name+" is shown", func() bool { return s.shows(marks[name]) })
	}
	for index, id := range tabIDs {
		s.page.Route(id)
		s.settle()
		if s.page.tab != index {
			t.Errorf("the route %q opened tab %d", id, s.page.tab)
		}
	}
	// the page itself, with nothing after it, keeps the tab it is on
	s.page.Route("")
	if s.page.tab != tabSavers {
		t.Error("an empty route left the tab the reader was on")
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

func TestNoTabAsksForAFrameAtRest(t *testing.T) {
	s := newStage(t, stageOptions{})
	// motion on: a tab that keeps a clock running would hide behind reduced motion
	anim.SetReduce(false)
	for _, id := range tabIDs {
		s.page.Route(id)
		s.frame()
		s.settle()
		if frames := s.idleFrames(3*time.Second, 30*time.Second); frames != 0 {
			t.Errorf("the %s tab asked for %d frames in thirty seconds at rest", id, frames)
		}
	}
	// a dialog left open is at rest too, but for its caret
	s.page.Route("routes/smart")
	s.settle()
	if frames := s.idleFrames(3*time.Second, 30*time.Second); frames != 0 {
		t.Errorf("an open route asked for %d frames in thirty seconds at rest", frames)
	}
}

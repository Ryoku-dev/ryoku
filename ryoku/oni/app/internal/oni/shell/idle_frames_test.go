package shell

import (
	"testing"
	"time"

	"gioui.org/io/semantic"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"

	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/demo"
)

// idleFrames follows the frames the app asks for through a settling stretch
// and then counts the ones it asks for in the stretch after it.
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
			s.t.Fatal("the app never stopped asking for frames")
		}
	}
	return frames
}

// places are every page and the places inside each that a route opens.
var places = []string{
	"overview", "overview/7d", "overview/30d",
	"harnesses", "harnesses/omp", "harnesses/codex", "harnesses/pi", "harnesses/hermes",
	"models", "models/providers", "models/models", "models/routes", "models/clients", "models/savers",
	"kura", "kura/itself",
	"approvals", "approvals/waiting", "approvals/rules", "approvals/grants", "approvals/shield",
	"activity", "activity/gate", "activity/log",
	"knowledge", "knowledge/skill",
	"widgets",
}

// opened are the places of an unlocked Kura.
var opened = []string{"kura", "kura/keys/GITHUB_TOKEN", "kura/logins/GitHub", "kura/itself"}

// rest counts the frames each place asks for once it has come to rest, with
// motion on: a place that keeps a clock running would hide behind reduced motion.
func (s *stage) rest(t *testing.T, routes []string) {
	t.Helper()
	anim.SetReduce(false)
	for _, route := range routes {
		s.shell.open(ParseRoute(route))
		s.frame()
		// the page's own calls answer in real time; the stretch after them is counted on the stage's clock
		s.settle()
		if frames := s.idleFrames(3*time.Second, 30*time.Second); frames != 0 {
			t.Errorf("%s asked for %d frames in thirty seconds at rest", route, frames)
		}
	}
}

func TestNoPlaceAsksForAFrameAtRest(t *testing.T) {
	newStage(t, Options{}).rest(t, places)
}

func TestNoPlaceOfAnOpenKuraAsksForAFrameAtRest(t *testing.T) {
	s := newStage(t, Options{Route: "kura", DemoKura: demo.KuraOpen})
	s.await("Kura is open here", func() bool { return s.runtime.store.Snapshot().KuraOpen })
	s.rest(t, opened)
}

func TestNoPlaceOfAFirstRunAsksForAFrameAtRest(t *testing.T) {
	newStage(t, Options{DemoFresh: true}).rest(t, []string{"overview", "harnesses", "models", "kura", "approvals", "activity", "knowledge"})
}

func TestTheOffStateAndALostLinkAskForNoFrames(t *testing.T) {
	s := newStage(t, Options{})
	anim.SetReduce(false)
	s.runtime.demo.Crash()
	s.await("the link is lost", func() bool { return s.runtime.store.Snapshot().Phase == conn.Lost })
	if frames := s.idleFrames(3*time.Second, 30*time.Second); frames != 0 {
		t.Errorf("the banner asked for %d frames in thirty seconds", frames)
	}
	if err := s.runtime.demo.TurnOn(t.Context()); err != nil {
		t.Fatal(err)
	}
	s.await("the link returns", func() bool { return s.runtime.store.Snapshot().Phase == conn.Ready })
	s.click("Oni", semantic.Switch)
	s.await("Oni switches off", func() bool { return s.runtime.store.Snapshot().Phase == conn.Off })
	if frames := s.idleFrames(3*time.Second, 30*time.Second); frames != 0 {
		t.Errorf("the off state asked for %d frames in thirty seconds", frames)
	}
}

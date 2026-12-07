package harnesses

import (
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
)

// frames follows the frames the page asks for through a settling stretch
// and counts them: those inside the stretch and those after it.
func (s *stage) frames(settle, duration time.Duration) (during, after int) {
	s.t.Helper()
	start := s.now.Add(settle)
	end := start.Add(duration)
	for s.now.Before(end) {
		at, wake := s.router.WakeupTime()
		if !wake || at.After(end) {
			break
		}
		if at.After(s.now) {
			s.now = at
		}
		s.draw()
		if at.Before(start) {
			during++
		} else {
			after++
		}
		if during+after > 10000 {
			s.t.Fatal("the page never stopped asking for frames")
		}
	}
	return during, after
}

func TestThePageAsksForNoFrameAtRest(t *testing.T) {
	s := newStage(t, stageOptions{})
	// motion on: a page that keeps a clock running would hide behind reduced motion
	anim.SetReduce(false)
	s.settle()
	if _, after := s.frames(3*time.Second, 30*time.Second); after != 0 {
		t.Fatalf("the page asked for %d frames in thirty seconds at rest", after)
	}
	// the same with the dialog open. Its first field holds the keyboard, and Gio blinks a caret for ten seconds
	// before it lets it stand, so the count starts after that
	s.click("Add a harness", semantic.Button)
	if _, after := s.frames(15*time.Second, 30*time.Second); after != 0 {
		t.Fatalf("the open dialog asked for %d frames in thirty seconds at rest", after)
	}
}

func TestAChangeMovesAndThenStops(t *testing.T) {
	s := newStage(t, stageOptions{})
	anim.SetReduce(false)
	s.settle()
	node, ok := s.control("Codex", semantic.Button)
	if !ok {
		t.Fatal("Codex has no row")
	}
	// pressed without waiting for rest: the frames that follow are the motion itself
	at := f32.Pt(float32(node.Desc.Bounds.Min.X+40), float32(node.Desc.Bounds.Min.Y+20))
	s.now = s.now.Add(300 * time.Millisecond)
	s.queue(
		pointer.Event{Kind: pointer.Move, Position: at},
		pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: at},
		pointer.Event{Kind: pointer.Release, Position: at},
	)
	during, after := s.frames(time.Second, 30*time.Second)
	if during == 0 {
		t.Fatal("showing another harness moved nothing: the selection should glide and the pane rise")
	}
	if after != 0 {
		t.Fatalf("the page still asked for %d frames a second after the change", after)
	}
	if s.page.current != "codex" {
		t.Fatalf("the press opened %q", s.page.current)
	}
}

func TestARunningTestTicksItsClockAndStopsWithItsAnswer(t *testing.T) {
	s := newStage(t, stageOptions{pace: 150 * time.Millisecond})
	s.use("Send a test ask", semantic.Button)
	anim.SetReduce(false)
	s.await("the test runs", func() bool { return s.page.work.test.runs["omp"].running })
	during, _ := s.frames(time.Second, 0)
	// the kit's work mark turns on every frame while the test runs: frames, and never more than the display draws
	if during == 0 || during > 64 {
		t.Fatalf("a running test asked for %d frames in one second", during)
	}
	s.await("the answer shows", func() bool { return !s.page.work.test.runs["omp"].running })
	if _, after := s.frames(2*time.Second, 30*time.Second); after != 0 {
		t.Fatalf("a finished test asked for %d frames in thirty seconds", after)
	}
}

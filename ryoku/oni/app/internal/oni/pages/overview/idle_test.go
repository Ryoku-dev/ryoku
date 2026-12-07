package overview

import (
	"image"
	"testing"
	"time"

	"gioui.org/io/semantic"

	"ryoku/oni/app/internal/oni/demo"
	"ryoku/oni/wire"
)

// longest is more than any animation of the board lasts: the chart prints
// in over the kit's count-up, the longest of them.
const longest = time.Second

// rests follows the frames the page asks for after a change. It fails when
// the change set nothing moving, and when the page is still asking for
// frames past the longest any of its animations runs.
func (s *stage) rests(what string) {
	s.t.Helper()
	start := s.now
	limit := start.Add(longest)
	frames := 0
	for {
		at, wake := s.router.WakeupTime()
		if !wake {
			break
		}
		if at.After(limit) {
			s.t.Fatalf("%s: the page still wants a frame %v after the change", what, at.Sub(start))
		}
		if at.After(s.now) {
			s.now = at
		}
		s.frame()
		frames++
	}
	if frames < 3 {
		s.t.Fatalf("%s: the change landed in %d frames, so nothing showed it happening", what, frames)
	}
}

func TestTheBoardAsksForNoFrameAtRest(t *testing.T) {
	s := newStage(t, stageOptions{moving: true})
	if frames := s.idleFrames(3*time.Second, 30*time.Second); frames != 0 {
		t.Fatalf("the board asked for %d frames in thirty seconds at rest", frames)
	}
	// scrolled to its foot, with the approvals and the timeline drawn
	s.wheel(image.Pt(s.size.X/2, s.size.Y/2), 4000)
	if frames := s.idleFrames(3*time.Second, 30*time.Second); frames != 0 {
		t.Fatalf("the board's foot asked for %d frames in thirty seconds at rest", frames)
	}
}

func TestEveryChangeMovesOnceAndComesToRest(t *testing.T) {
	s := newStage(t, stageOptions{moving: true})

	s.store.KuraUnlock(demo.Passphrase, "", nil)
	s.until("Kura unlocks", func() bool { return s.page.tiles[2].word == "Unlocked" })
	s.rests("the Kura plaque turning over")

	tab, _ := s.control("7 days", semantic.Button)
	s.tap(centre(tab.Desc.Bounds))
	s.until("the week is read", func() bool { return s.page.chart.shown.span == 1 })
	s.rests("the chart printing a new range")

	plot := s.plot().Desc.Bounds
	s.moveTo(image.Pt(plot.Min.X+plot.Dx()/2, plot.Min.Y+plot.Dy()/2))
	s.queue(pointerMove(image.Pt(plot.Min.X+plot.Dx()/4, plot.Min.Y+plot.Dy()/2)))
	s.rests("the read-out following the pointer")

	// the foot, where the approvals and the timeline are
	s.wheel(image.Pt(s.size.X/2, s.size.Y/2), 4000)
	before := s.pending()
	deny, _ := s.control("Deny", semantic.Button)
	s.tap(centre(deny.Desc.Bounds))
	s.until("the approval is answered", func() bool { return s.page.waiting.asks[0].gone })
	s.rests("an answered approval closing")

	s.demo.Arrive()
	s.until("an approval arrives", func() bool { return len(s.page.waiting.asks) == len(before) })
	s.rests("an approval opening into the list")

	head := s.page.latest.head
	s.demo.Happen(1)
	s.until("something happens", func() bool { return s.page.latest.head != head })
	s.rests("a new entry pushing in")

	s.wheel(image.Pt(s.size.X/2, s.size.Y/2), -4000)
	off := false
	s.store.GateSet(wire.GateSetArgs{On: &off}, nil)
	s.until("the Gate switches off", func() bool { return s.page.tiles[1].word == "Off" })
	s.rests("the Gate plaque turning over")

	if frames := s.idleFrames(time.Second, 30*time.Second); frames != 0 {
		t.Fatalf("after all of it the board asked for %d frames in thirty seconds", frames)
	}
}

func TestReducedMotionLandsAChangeAtOnce(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.store.KuraUnlock(demo.Passphrase, "", nil)
	s.until("Kura unlocks", func() bool { return s.page.tiles[2].word == "Unlocked" })
	if at, wake := s.router.WakeupTime(); wake && !at.After(s.now) {
		t.Fatal("with motion reduced the Kura plaque still asks for frames after its change")
	}
	tab, _ := s.control("7 days", semantic.Button)
	s.tap(centre(tab.Desc.Bounds))
	s.until("the week is read", func() bool { return s.page.chart.shown.span == 1 })
	if at, wake := s.router.WakeupTime(); wake && !at.After(s.now) {
		t.Fatal("with motion reduced the chart still asks for frames after a new range")
	}
	// the end state is there without the travel
	if said := s.said("Requests"); said != grouped(s.page.usage.now.totals.Requests) {
		t.Fatalf("the Requests figure says %q", said)
	}
}

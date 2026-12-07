package knowledge

import (
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/semantic"

	"ryoku/oni/app/internal/oni/demo"
	"ryoku/oni/wire"
)

// rest is how long after a change the page may still move: its longest
// motion is the light on a new row, and a little is left for the frame it
// ends in.
func rest(s *stage) time.Duration {
	return s.look.Motion.Highlight + 200*time.Millisecond
}

func TestThePageAsksForNoFrameAtRest(t *testing.T) {
	s := newStage(t, stageOptions{moving: true})
	s.await("the page is read", func() bool { return s.shows("hyperion") && s.shows("ryoku-oni/SKILL.md") })
	if frames := s.idleFrames(3*time.Second, 30*time.Second); frames != 0 {
		t.Errorf("the page asked for %d frames in thirty seconds at rest", frames)
	}
	s.click("Read it", semantic.Button)
	if frames := s.idleFrames(s.look.Motion.Move+100*time.Millisecond, 30*time.Second); frames != 0 {
		t.Errorf("the open sheet asked for %d frames in thirty seconds, counted from the end of its opening", frames)
	}
	s.click("Back to Knowledge", semantic.Button)
	if frames := s.idleFrames(s.look.Motion.Move+100*time.Millisecond, 30*time.Second); frames != 0 {
		t.Errorf("the page asked for %d frames in thirty seconds after the sheet closed", frames)
	}
}

func TestAMachineWithoutProwlIsStillAtRest(t *testing.T) {
	s := newStage(t, stageOptions{moving: true, before: func(d *demo.Daemon) { d.SetProwlInstalled(false) }})
	s.await("the page says Prowl is missing", func() bool { return s.shows("Prowl is not on this machine") })
	if frames := s.idleFrames(3*time.Second, 30*time.Second); frames != 0 {
		t.Errorf("the page asked for %d frames in thirty seconds at rest", frames)
	}
}

func TestEveryChangeComesToRest(t *testing.T) {
	s := newStage(t, stageOptions{moving: true})
	s.await("the page is read", func() bool { return s.shows("hyperion") })

	// a row arrives and is lit for a moment
	s.click("Index a folder", semantic.Editor)
	s.typeText("/home/ana/Work/notes")
	s.click("Index", semantic.Button)
	s.await("the new project is listed", func() bool { return s.says("notes") != "" })
	// the keyboard stays in the field for the next path, where a caret blinks as carets do: it is moved on
	s.press(key.NameTab, 0)
	if frames := s.idleFrames(rest(s), 30*time.Second); frames != 0 {
		t.Errorf("the page asked for %d frames after a row arrived and its light should have gone", frames)
	}

	// the switch travels and holds its value until the daemon's status follows
	s.click("Voice command", semantic.Switch)
	s.await("the switch is off", func() bool {
		node, _ := s.control("Voice command", semantic.Switch)
		return !node.Desc.Selected
	})
	if frames := s.idleFrames(settleFor+200*time.Millisecond, 30*time.Second); frames != 0 {
		t.Errorf("the page asked for %d frames after the voice switch settled", frames)
	}

	// the list folds away
	s.click("Clear", semantic.Button)
	s.click("Clear the asks", semantic.Button)
	s.await("the asks are gone", func() bool { return s.shows("Nothing was asked yet.") })
	if frames := s.idleFrames(rest(s), 30*time.Second); frames != 0 {
		t.Errorf("the page asked for %d frames after the asks were cleared", frames)
	}
}

// An age is read off the clock each time the page is drawn, and the page
// never asks to be drawn for it: it moves on when something else draws.
func TestAnAgeMovesOnWithAnEventNeverOnATimer(t *testing.T) {
	s := newStage(t, stageOptions{moving: true})
	s.await("the page is read", func() bool { return s.shows("hyperion") && s.shows("Why is the fan loud right now?") })
	if said := s.says("hyperion"); !strings.HasSuffix(said, "indexed 18 min ago") {
		t.Fatalf("hyperion's row reads %q", said)
	}
	if frames := s.idleFrames(3*time.Second, 2*time.Hour); frames != 0 {
		t.Fatalf("the page asked for %d frames in two hours at rest", frames)
	}
	s.now = s.now.Add(2 * time.Hour)
	if said := s.says("hyperion"); !strings.HasSuffix(said, "indexed 18 min ago") {
		t.Fatalf("with nothing drawn hyperion's row reads %q", said)
	}
	ask[wire.Text](s, wire.OpAsk, wire.Text{Text: "Is the laptop on battery?"})
	s.await("the event drew the page and the age moved on", func() bool {
		return strings.HasSuffix(s.says("hyperion"), "indexed 2 h ago")
	})
}

// The skill text moves from under the code index to the foot of the page
// when Prowl turns up after the page read it missing. It plays a short
// entrance for that and then stands, asking for no frame.
func TestTheSkillTextSettlesWhenProwlTurnsUp(t *testing.T) {
	s := newStage(t, stageOptions{moving: true, before: func(d *demo.Daemon) { d.SetProwlInstalled(false) }})
	s.await("the page says Prowl is missing", func() bool { return s.shows("Prowl is not on this machine") })
	if s.page.banding {
		t.Fatal("the skill text played its change of place for the first reading")
	}
	s.daemon.SetProwlInstalled(true)
	// the rail brings the reader back to the page, which reads Prowl again
	s.open("")
	played := false
	for deadline := time.Now().Add(8 * time.Second); !s.shows("hyperion"); {
		if time.Now().After(deadline) {
			t.Fatal("the projects never came")
		}
		time.Sleep(2 * time.Millisecond)
		s.draw()
		played = played || s.page.banding
	}
	if !played {
		t.Error("the skill text jumped to its new place without a transition")
	}
	s.settle()
	if s.page.banding {
		t.Error("the skill text is still moving at rest")
	}
	if frames := s.idleFrames(s.look.Motion.Navigate+200*time.Millisecond, 30*time.Second); frames != 0 {
		t.Errorf("the page asked for %d frames in thirty seconds after the skill text settled", frames)
	}
}

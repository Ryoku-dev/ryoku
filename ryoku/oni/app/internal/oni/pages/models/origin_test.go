package models

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"

	"ryoku/oni/app/internal/oni/demo"
)

// opener is one control that opens a dialog: the head's primary action, a
// button inside a row of a scrolled list, an icon, and what the frame asks.
type opener struct {
	name string
	// stage brings the page to where the control is on screen
	stage func(t *testing.T) *stage
	// control is the opener as a screen reader finds it
	control func(s *stage) input.SemanticNode
	// tag is what the keyboard focuses to reach it
	tag func(s *stage) event.Tag
	// dialog is the dialog it opens
	dialog func(s *stage) *kit.Dialog
}

// inside finds the button called name that lies inside the row called within.
func (s *stage) inside(within, name string) input.SemanticNode {
	s.t.Helper()
	outer := s.must(within, semantic.Button).Desc.Bounds
	for _, node := range s.nodes() {
		if node.Desc.Label == name && node.Desc.Class == semantic.Button && centre(node).In(outer) && node.Desc.Bounds != outer {
			return node
		}
	}
	s.t.Fatalf("%q has no %q in it", within, name)
	return input.SemanticNode{}
}

// openers are the three kinds of control a dialog grows out of.
func openers() []opener {
	return []opener{
		{
			name:    "the head's primary action",
			stage:   func(t *testing.T) *stage { return newStage(t, stageOptions{route: "routes"}) },
			control: func(s *stage) input.SemanticNode { return s.must("New route", semantic.Button) },
			tag:     func(s *stage) event.Tag { return &s.page.routes.add.Clickable },
			dialog:  func(s *stage) *kit.Dialog { return &s.page.routes.form.dialog },
		},
		{
			name: "a button inside a row of a scrolled list",
			stage: func(t *testing.T) *stage {
				return newStage(t, stageOptions{Options: demo.Options{Fresh: true}})
			},
			control: func(s *stage) input.SemanticNode { return s.inside("Groq", "Add key") },
			tag:     func(s *stage) event.Tag { return &s.page.providers.quick["groq"].Clickable },
			dialog:  func(s *stage) *kit.Dialog { return &s.page.providers.key.dialog },
		},
		{
			name:    "an icon in the head",
			stage:   func(t *testing.T) *stage { return newStage(t, stageOptions{}) },
			control: func(s *stage) input.SemanticNode { return s.must("Change the port", semantic.Button) },
			tag:     func(s *stage) event.Tag { return &s.page.head.edit.Clickable },
			dialog:  func(s *stage) *kit.Dialog { return &s.page.head.port },
		},
		{
			name: "the frame's confirm",
			stage: func(t *testing.T) *stage {
				s := newStage(t, stageOptions{route: "routes"})
				// a route of one's own is the one that can be removed
				s.click("New route", semantic.Button)
				s.write("Night shift")
				s.press(key.NameReturn, 0)
				s.await("the route exists", func() bool { return s.route("night-shift").ID != "" })
				return s
			},
			control: func(s *stage) input.SemanticNode { return s.must("Remove route", semantic.Button) },
			tag:     func(s *stage) event.Tag { return &s.page.routes.removeAct.Clickable },
			dialog:  func(s *stage) *kit.Dialog { return &s.confirm.Dialog },
		},
	}
}

func openerNamed(t *testing.T, name string) opener {
	t.Helper()
	for _, o := range openers() {
		if o.name == name {
			return o
		}
	}
	t.Fatalf("no opener is called %q", name)
	return opener{}
}

func TestADialogOpenedByAPressGrowsOutOfTheControlThatWasPressed(t *testing.T) {
	for _, o := range openers() {
		t.Run(o.name, func(t *testing.T) {
			s := o.stage(t)
			node := o.control(s)
			s.clickAt(centre(node))
			dialog := o.dialog(s)
			if !dialog.Open {
				t.Fatal("the press did not open the dialog")
			}
			if dialog.Origin == nil {
				t.Fatal("the dialog has no origin")
			}
			if got, want := dialog.Origin.Bounds, node.Desc.Bounds; got != want {
				t.Fatalf("the dialog grows out of %v, the control is at %v", got, want)
			}
		})
	}
}

func TestADialogOpenedByAKeyRisesInPlace(t *testing.T) {
	for _, o := range openers() {
		t.Run(o.name, func(t *testing.T) {
			s := o.stage(t)
			o.control(s)
			s.router.Source().Execute(key.FocusCmd{Tag: o.tag(s)})
			s.frame()
			s.press(key.NameReturn, 0)
			dialog := o.dialog(s)
			if !dialog.Open {
				t.Fatal("the key did not open the dialog")
			}
			if dialog.Origin != nil && !dialog.Origin.Bounds.Empty() {
				t.Fatalf("a dialog opened by the keyboard grows out of %v", dialog.Origin.Bounds)
			}
		})
	}
}

func TestAConfirmThatRemovesItsOpenerClosesWithoutIt(t *testing.T) {
	s := openerNamed(t, "the frame's confirm").stage(t)
	node := s.must("Remove route", semantic.Button)
	s.clickAt(centre(node))
	if got := s.confirm.Dialog.Origin.Bounds; got != node.Desc.Bounds {
		t.Fatalf("the question grows out of %v, the control is at %v", got, node.Desc.Bounds)
	}
	s.accept("Remove route")
	s.await("the route is gone", func() bool { return s.route("night-shift").ID == "" })
	if got := s.confirm.Dialog.Origin.Bounds; !got.Empty() {
		t.Fatalf("the question closes into %v, where the control was", got)
	}
}

func TestAWindowResizedUnderAnOpenDialogLetsGoOfItsControl(t *testing.T) {
	s := openerNamed(t, "a button inside a row of a scrolled list").stage(t)
	node := s.inside("Groq", "Add key")
	s.clickAt(centre(node))
	dialog := &s.page.providers.key.dialog
	if got := dialog.Origin.Bounds; got != node.Desc.Bounds {
		t.Fatalf("the dialog grows out of %v, the control is at %v", got, node.Desc.Bounds)
	}
	s.size = s.size.Add(image.Pt(0, 60))
	s.frame()
	// it eases off the control rather than snapping, and is at the window's centre when it has
	s.now = s.now.Add(time.Second)
	s.frame()
	if got := dialog.Origin.Bounds; !got.Empty() {
		t.Fatalf("a moved control still stands for %v", got)
	}
}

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
		s.frame()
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

// press without waiting for rest: the frames that follow are the motion itself
func (s *stage) pressAt(at image.Point) {
	s.t.Helper()
	s.now = s.now.Add(300 * time.Millisecond)
	position := f32.Pt(float32(at.X), float32(at.Y))
	s.queue(
		pointer.Event{Kind: pointer.Move, Position: position},
		pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: position},
		pointer.Event{Kind: pointer.Release, Position: position},
	)
}

func TestAGrowingDialogAsksForNoFrameOnceItHasOpenedOrClosed(t *testing.T) {
	for _, o := range openers() {
		t.Run(o.name, func(t *testing.T) {
			s := o.stage(t)
			anim.SetReduce(false)
			s.settle()
			s.pressAt(centre(o.control(s)))
			during, _ := s.frames(time.Second, 30*time.Second)
			opened := during
			// a card that rises in place is done in 300 ms, about nineteen frames; growing takes 560
			if during < 30 {
				t.Fatalf("the dialog took %d frames to grow out of its control", during)
			}
			dialog := o.dialog(s)
			if !dialog.Open {
				t.Fatal("the press did not open the dialog")
			}
			// the first field keeps the keyboard, and Gio blinks a caret for ten seconds before it lets it stand
			if _, after := s.frames(15*time.Second, 30*time.Second); after != 0 {
				t.Fatalf("the open dialog asked for %d frames at rest", after)
			}
			s.pressAt(centre(s.must("Cancel", semantic.Button)))
			during, after := s.frames(time.Second, 30*time.Second)
			if during < 30 {
				t.Fatalf("the dialog took %d frames to close into its control", during)
			}
			if dialog.Open {
				t.Fatal("Cancel left the dialog open")
			}
			if after != 0 {
				t.Fatalf("the closed dialog asked for %d frames at rest", after)
			}
			// from the keyboard the same dialog rises in place, which is quicker
			s.router.Source().Execute(key.FocusCmd{Tag: o.tag(s)})
			s.frame()
			s.router.Queue(key.Event{Name: key.NameReturn, State: key.Press})
			s.frame()
			s.router.Queue(key.Event{Name: key.NameReturn, State: key.Release})
			s.frame()
			rise, _ := s.frames(time.Second, 0)
			t.Logf("grew in %d frames, closed in %d, rose in %d", opened, during, rise)
			if rise > 26 || !dialog.Open {
				t.Fatalf("the dialog took %d frames to rise in place, open: %v", rise, dialog.Open)
			}
		})
	}
}

func TestUnderReducedMotionADialogDoesNotGrow(t *testing.T) {
	for _, o := range openers() {
		t.Run(o.name, func(t *testing.T) {
			s := o.stage(t)
			anim.SetReduce(true)
			s.settle()
			node := o.control(s)
			s.pressAt(centre(node))
			during, _ := s.frames(time.Second, time.Second)
			dialog := o.dialog(s)
			if !dialog.Open {
				t.Fatal("the press did not open the dialog")
			}
			// the origin is known all the same: only the motion is left out
			if got := dialog.Origin.Bounds; got != node.Desc.Bounds {
				t.Fatalf("the dialog's origin is %v, the control is at %v", got, node.Desc.Bounds)
			}
			if during > 3 {
				t.Fatalf("the dialog took %d frames to appear under reduced motion", during)
			}
		})
	}
}

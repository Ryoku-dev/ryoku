package kit

import (
	"image"
	"math"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/design"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/spatial"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
)

// motionClock drives real frames at chosen times through a router, so the
// frames a part asks for are seen
type motionClock struct {
	router input.Router
	ops    op.Ops
	start  time.Time
}

func newMotionClock(t *testing.T) *motionClock {
	t.Helper()
	anim.SetReduce(false)
	return &motionClock{start: time.Unix(1000, 0)}
}

func (c *motionClock) frame(at time.Duration, size image.Point, lay func(gtx layout.Context)) {
	// a frame's wakeups are its own
	c.router.WakeupTime()
	c.ops.Reset()
	gtx := layout.Context{
		Ops: &c.ops, Now: c.start.Add(at), Source: c.router.Source(),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(size),
	}
	lay(gtx)
	c.router.Frame(&c.ops)
}

// woke reports whether the last frame asked for another
func (c *motionClock) woke() bool {
	_, wake := c.router.WakeupTime()
	return wake
}

func TestDialogGrowsOutOfItsOriginAndTurnsRoundFromWhereItIs(t *testing.T) {
	th := partsTh()
	clock := newMotionClock(t)
	origin := &DialogOrigin{Bounds: image.Rect(40, 500, 140, 532), Cut: 8, Fill: th.R.Gold}
	d := &Dialog{Origin: origin}
	body := func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: image.Pt(10, 40)} }
	window := image.Pt(1000, 800)
	progress := func(at time.Duration) float64 {
		var t float64
		clock.frame(at, window, func(gtx layout.Context) {
			d.Layout(gtx, th, "Remove scratch-arch?", body)
			t = d.morph.value(gtx)
		})
		return t
	}
	morph := tokens.MotionMorph
	if progress(0); d.visible {
		t.Fatal("a closed dialog drew")
	}
	d.Open = true
	if got := progress(time.Second); got != 0 || !d.anchored || !origin.hidden {
		t.Fatalf("opening: t %v, anchored %v, opener hidden %v", got, d.anchored, origin.hidden)
	}
	if !clock.woke() {
		t.Fatal("a growing dialog asked for no frame")
	}
	if mid := progress(time.Second + morph/2); mid <= 0.4 || mid >= 0.6 {
		t.Errorf("half way through the morph t is %v", mid)
	}
	// shut mid-flight, it turns round from where it stands
	d.Open = false
	turned := progress(time.Second + morph/2)
	later := progress(time.Second + morph/2 + morph/4)
	if math.Abs(turned-0.5) > 0.05 || later >= turned || later <= 0 {
		t.Errorf("a reversal jumped: %v then %v", turned, later)
	}
	d.Open = true
	again := progress(time.Second + morph/2 + morph/4)
	if math.Abs(again-later) > 1e-9 {
		t.Errorf("reopening jumped from %v to %v", later, again)
	}
	if done := progress(3 * time.Second); done != 1 {
		t.Fatalf("the card did not land: %v", done)
	}
	progress(3*time.Second + time.Millisecond)
	if clock.woke() {
		t.Error("an open dialog at rest asked for frames")
	}
	d.Open = false
	progress(4 * time.Second)
	progress(5 * time.Second)
	if d.visible || origin.hidden || !d.Closed() {
		t.Fatalf("closed back into its opener: visible %v, opener hidden %v", d.visible, origin.hidden)
	}
	progress(5*time.Second + time.Millisecond)
	if clock.woke() {
		t.Error("a closed dialog asked for frames")
	}
}

func TestDialogRisesInPlaceUnderReducedMotion(t *testing.T) {
	th := partsTh()
	clock := newMotionClock(t)
	anim.SetReduce(true)
	defer anim.SetReduce(false)
	origin := &DialogOrigin{Bounds: image.Rect(40, 500, 140, 532), Cut: 8}
	d := &Dialog{Open: true, Origin: origin}
	clock.frame(0, image.Pt(1000, 800), func(gtx layout.Context) {
		d.Layout(gtx, th, "Title", func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} })
	})
	if d.anchored || origin.hidden {
		t.Error("under reduced motion the dialog still grew out of its opener")
	}
}

func TestPopoverUnfoldsAndAReversalTurnsItsBowOver(t *testing.T) {
	clock := newMotionClock(t)
	p := &Popover{}
	anchor := func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: image.Pt(120, 32)} }
	content := func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: image.Pt(220, 160)} }
	at := func(at time.Duration) {
		clock.frame(at, image.Pt(800, 600), func(gtx layout.Context) { p.Layout(gtx, anchor, content) })
	}
	p.Open = true
	at(0)
	if p.fold.reveal != 0 || !clock.woke() {
		t.Fatalf("opening: reveal %v", p.fold.reveal)
	}
	half := tokens.MotionDropdownIn / 4
	at(half)
	opened := p.fold.reveal
	if opened <= 0 || opened >= 1 || p.fold.bend != 1 {
		t.Fatalf("unfolding: reveal %v, bend %v", opened, p.fold.bend)
	}
	p.Open = false
	at(half)
	at(half + 10*time.Millisecond)
	if p.fold.bend <= -1 || p.fold.bend >= 1 || p.fold.reveal >= opened {
		t.Errorf("a reversal did not keep its bow a moment: reveal %v, bend %v", p.fold.reveal, p.fold.bend)
	}
	at(half + tokens.MotionDropdownOut/2)
	if p.fold.bend != -1 {
		t.Errorf("folding back does not curl in: bend %v", p.fold.bend)
	}
	at(2 * time.Second)
	at(2*time.Second + time.Millisecond)
	if p.visible || clock.woke() {
		t.Error("a folded popover still drew or asked for frames")
	}
}

func TestMarkGlidesFrontFirstAndRestsAsThePlane(t *testing.T) {
	clock := newMotionClock(t)
	var mark liquidMark
	var span spatial.Span
	step := func(at time.Duration, key int, start, end float64) {
		clock.frame(at, image.Pt(400, 100), func(gtx layout.Context) { span = mark.step(gtx, designTheme(design.Lithic), key, start, end, true) })
	}
	step(0, 0, 0, 30)
	if mark.moving || clock.woke() {
		t.Fatal("a first place glided")
	}
	step(time.Second, 3, 120, 150)
	step(time.Second+60*time.Millisecond, 3, 120, 150)
	if !mark.moving || span.End <= 60 || span.Start > 60 {
		t.Errorf("the front does not pull loose first: %+v", span)
	}
	// the same key follows its place live
	step(2*time.Second, 3, 140, 170)
	if span != (spatial.Span{Start: 140, End: 170}) || mark.moving {
		t.Errorf("at rest the mark is not its plane: %+v", span)
	}
	step(2*time.Second+time.Millisecond, 3, 140, 170)
	if clock.woke() {
		t.Error("a mark at rest asked for frames")
	}
	anim.SetReduce(true)
	defer anim.SetReduce(false)
	step(3*time.Second, 0, 0, 30)
	if mark.moving || span.Start != 0 {
		t.Error("under reduced motion the mark glided")
	}
}

func TestSliderWakesOnlyForTheUser(t *testing.T) {
	th := partsTh()
	clock := newMotionClock(t)
	s := &Slider{Min: 0, Max: 100, Value: 20}
	lay := func(at time.Duration, extra func(gtx layout.Context)) {
		clock.frame(at, image.Pt(300, 40), func(gtx layout.Context) {
			gtx.Constraints.Min = image.Point{}
			s.Layout(gtx, th)
			if extra != nil {
				extra(gtx)
			}
		})
	}
	lay(0, func(gtx layout.Context) { gtx.Execute(key.FocusCmd{Tag: &s.Clickable}) })
	// the focus ring fades in first
	lay(500*time.Millisecond, nil)
	s.Value = 80
	lay(time.Second, nil)
	if s.wake.Energy != 0 || clock.woke() {
		t.Fatalf("a value the host set raised a wake: energy %v", s.wake.Energy)
	}
	clock.router.Queue(key.Event{Name: key.NameRightArrow, State: key.Press})
	lay(2*time.Second, nil)
	if s.Value != 85 || s.wake.Energy <= 0 || s.direction != 1 || !clock.woke() {
		t.Fatalf("a key move: value %v, energy %v, direction %d", s.Value, s.wake.Energy, s.direction)
	}
	for at := 2 * time.Second; at < 3*time.Second; at += 16 * time.Millisecond {
		lay(at, nil)
	}
	if s.wake.Energy != 0 || math.Abs(s.wake.X-0.85) > 1e-6 {
		t.Errorf("the wake did not settle on the value: %+v", s.wake)
	}
	lay(3*time.Second, nil)
	if clock.woke() {
		t.Error("a still slider asked for frames")
	}
}

func TestBladeProgressEasesToEachValueAndResetsAtOnce(t *testing.T) {
	th := partsTh()
	clock := newMotionClock(t)
	motion := &BladeMotion{}
	value := 0.0
	draw := func(at time.Duration, fraction float64) {
		clock.frame(at, image.Pt(300, 20), func(gtx layout.Context) {
			gtx.Constraints.Min = image.Point{}
			BladeProgress{Fraction: fraction, Motion: motion}.Layout(gtx, th)
			value, _ = motion.at(gtx)
		})
	}
	draw(0, 0.25)
	if value != 0.25 || clock.woke() {
		t.Fatalf("a first value did not land still: %v", value)
	}
	draw(time.Second, 0.5)
	last := 0.25
	for at := time.Second; at <= time.Second+tokens.MotionBladeFlex; at += 20 * time.Millisecond {
		draw(at, 0.5)
		if value < last || value > 0.5 {
			t.Fatalf("the blade went back or past its value: %v at %v", value, at)
		}
		last = value
	}
	draw(2*time.Second, 0.5)
	if value != 0.5 || clock.woke() {
		t.Errorf("the blade did not come to rest: %v", value)
	}
	draw(3*time.Second, 0)
	if value != 0 || clock.woke() {
		t.Errorf("a reset eased: %v", value)
	}
}

func TestWorkingTurnsOnlyWhileActive(t *testing.T) {
	th := partsTh()
	clock := newMotionClock(t)
	clock.frame(0, image.Pt(40, 40), func(gtx layout.Context) { Working{}.Layout(gtx, th) })
	if clock.woke() {
		t.Error("a still seal asked for frames")
	}
	clock.frame(0, image.Pt(40, 40), func(gtx layout.Context) { Working{Active: true}.Layout(gtx, th) })
	if !clock.woke() {
		t.Error("a working seal asked for no frame")
	}
}

func TestPlacardSwellsInAndCurlsOut(t *testing.T) {
	th := partsTh()
	clock := newMotionClock(t)
	p := &Placard{}
	lay := func(at time.Duration) {
		clock.frame(at, image.Pt(800, 600), func(gtx layout.Context) { p.Layout(gtx, th) })
	}
	id := p.Push(clock.start, "ubuntu-24.04 joined the fleet", "Undo")
	lay(0)
	if p.entries[0].swell.value(layout.Context{Now: clock.start}) != 0 {
		t.Fatal("the placard did not start at its foot")
	}
	lay(tokens.MotionPlacardIn)
	p.Dismiss(id)
	lay(tokens.MotionPlacardIn + time.Millisecond)
	if len(p.entries) != 0 || len(p.leaving) != 1 {
		t.Fatalf("a dismissed placard did not curl out in place: %d live, %d leaving", len(p.entries), len(p.leaving))
	}
	lay(time.Second)
	if len(p.leaving) != 0 {
		t.Fatal("the placard outlived its exit")
	}
	lay(time.Second + time.Millisecond)
	if clock.woke() {
		t.Error("an empty stack asked for frames")
	}
}

func TestSelectionsRestWithoutFrames(t *testing.T) {
	th := partsTh()
	clock := newMotionClock(t)
	segmented := &Segmented{Labels: []string{"Light", "Standard", "Heavy"}}
	tabs := &Tabs{Labels: []string{"Machines", "Images", "Keys"}}
	filters := &Filters{Labels: []string{"All", "Running", "Stopped"}}
	index := &SectionIndex{}
	labels := []string{"Appearance", "Updates", "About"}
	lay := func(at time.Duration) {
		clock.frame(at, image.Pt(800, 600), func(gtx layout.Context) {
			gtx.Constraints.Min = image.Point{}
			segmented.Layout(gtx, th)
			tabs.Layout(gtx, th)
			filters.Layout(gtx, th)
			index.Layout(gtx, th, labels, segmented.Selected, FrameExpanded)
		})
	}
	lay(0)
	lay(time.Millisecond)
	if clock.woke() {
		t.Fatal("selections at rest asked for frames")
	}
	segmented.Selected, tabs.Selected, filters.Selected = 2, 2, 2
	lay(time.Second)
	if !clock.woke() || !segmented.mark.moving || !tabs.blade.moving || !filters.mark.moving || !index.mark.moving {
		t.Fatal("a new choice did not glide")
	}
	lay(2 * time.Second)
	lay(2*time.Second + time.Millisecond)
	if clock.woke() {
		t.Error("selections that landed still ask for frames")
	}
}

// The last frame of the way out is the one that stays on screen, for nothing asks
// for another: it must hold no placard, in every style.
func TestPlacardIsGoneInItsLastFrame(t *testing.T) {
	for _, style := range []design.Style{design.Lithic, design.Material, design.Adwaita, design.Fluent} {
		th := designTheme(style)
		p := &Placard{}
		start := time.Unix(1000, 0)
		var ops op.Ops
		router := new(input.Router)
		lay := func(at time.Duration) (drawn bool) {
			ops.Reset()
			p.Layout(layout.Context{Ops: &ops, Now: start.Add(at), Source: router.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(800, 600))}, th)
			router.Frame(&ops)
			for _, node := range router.AppendSemantics(nil) {
				drawn = drawn || node.Desc.Label == "Undo"
			}
			return drawn
		}
		notice := p.Push(start, "ubuntu-24.04 joined the fleet", "Undo")
		lay(0)
		if !lay(time.Second) {
			t.Fatalf("%v: the standing placard is not drawn", style)
		}
		p.Dismiss(notice)
		lay(time.Second + time.Millisecond)
		if lay(3 * time.Second) {
			t.Errorf("%v: the placard was drawn whole in the last frame of its way out", style)
		}
	}
}

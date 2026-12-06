package spatial

import (
	"math"
	"testing"
	"time"
)

// the same cases as library/qml/tests/spatial.test.mjs, so the stacks agree on every outline

func near(a, b float64) bool { return nearBy(a, b, 0.02) }

func nearBy(a, b, eps float64) bool { return math.Abs(a-b) <= eps }

// onCut reports whether a point lies on the edge of the cut box
func onCut(point Point, box Box, cut float64) bool {
	x, y := point.X, point.Y
	onSegment := func(ax, ay, bx, by float64) bool {
		cross := (bx-ax)*(y-ay) - (by-ay)*(x-ax)
		length := math.Hypot(bx-ax, by-ay)
		within := x >= math.Min(ax, bx)-0.02 && x <= math.Max(ax, bx)+0.02 &&
			y >= math.Min(ay, by)-0.02 && y <= math.Max(ay, by)+0.02
		return within && math.Abs(cross)/math.Max(length, 1e-9) < 0.02
	}
	l, t, r, b := box.Left, box.Top, box.Right, box.Bottom
	corners := [8]Point{{l + cut, t}, {r - cut, t}, {r, t + cut}, {r, b - cut}, {r - cut, b}, {l + cut, b}, {l, b - cut}, {l, t + cut}}
	for i := range corners {
		a, c := corners[i], corners[(i+1)%len(corners)]
		if onSegment(a.X, a.Y, c.X, c.Y) {
			return true
		}
	}
	return false
}

func some(points []Point, match func(Point) bool) bool {
	for _, point := range points {
		if match(point) {
			return true
		}
	}
	return false
}

func every(points []Point, match func(Point) bool) bool {
	for _, point := range points {
		if !match(point) {
			return false
		}
	}
	return true
}

func TestEasingMatchesCSSCubicBezier(t *testing.T) {
	if ease := Bezier(0.25, 0.1, 0.25, 1); !nearBy(ease(0.5), 0.8024, 0.001) {
		t.Errorf("ease(.5) = %v", ease(0.5))
	}
	chiselled := Curve([4]float32{0.2, 0, 0, 1})
	if chiselled(0) != 0 || chiselled(1) != 1 {
		t.Error("the curve does not span 0 to 1")
	}
	last := 0.0
	for x := 0.05; x <= 1; x += 0.05 {
		if chiselled(x) < last {
			t.Fatalf("the curve turns back at %v", x)
		}
		last = chiselled(x)
	}
}

func TestOutlineAtRestIsThePlainCut(t *testing.T) {
	box := Box{10, 20, 210, 68}
	for _, point := range Outline(box, Even(8), Edges{}, 0, false).Points() {
		if !onCut(point, box, 8) {
			t.Errorf("off the cut: %v", point)
		}
	}
}

func TestBowedOutlineSwellsEachEdge(t *testing.T) {
	all := Outline(Box{0, 0, 200, 100}, Even(8), EvenEdges(10), 1, false).Points()
	for name, crest := range map[string]Point{"top": {100, -10}, "right": {210, 50}, "bottom": {100, 110}, "left": {-10, 50}} {
		if !some(all, func(p Point) bool { return near(p.X, crest.X) && near(p.Y, crest.Y) }) {
			t.Errorf("no %s crest", name)
		}
	}
}

func TestPillEndsNeverBow(t *testing.T) {
	all := Outline(Box{0, 0, 120, 32}, Even(16), EvenEdges(6), 0, true).Points()
	if !every(all, func(p Point) bool { return p.X <= 120.01 && p.X >= -0.01 }) {
		t.Error("a nub past the ends")
	}
}

func TestMorphStartsOnTheOpenerAndEndsAsTheCard(t *testing.T) {
	opener := Face{Box{40, 600, 140, 632}, 8}
	card := Face{Box{380, 200, 900, 480}, 8}
	start, end := Morph(opener, card, 0, 19), Morph(opener, card, 1, 19)
	if start.Box != opener.Box || start.Cut != 8 || start.Bow != 0 {
		t.Errorf("start %+v", start)
	}
	if end.Box != card.Box || end.Cut != 8 || end.Bow != 0 {
		t.Errorf("end %+v", end)
	}
	middle := Morph(opener, card, 0.5, 19)
	if !near(middle.Bow, 19) || !near(middle.Soften, 1) {
		t.Errorf("middle %+v", middle)
	}
	if middle.Cut >= 8 {
		t.Error("the cut does not shorten as the face swells")
	}
}

func TestCardPartsShowInOrderAndTheOpenerWipesFirst(t *testing.T) {
	if Revealed(0.5, 0.53) != 0 || Revealed(0.8, 0.53) != 1 {
		t.Error("the title shows out of its window")
	}
	if Revealed(0.6, 0.53) <= Revealed(0.6, 0.63) {
		t.Error("the body shows before the title")
	}
	if OpenerShown(0) != 1 || OpenerShown(0.25) != 0 {
		t.Error("the opener's label does not wipe away first")
	}
}

func TestDockedDrawerRestsOnItsCut(t *testing.T) {
	all := Drawer(300, 600, 1, 1, 8, 60, SideRight).Points()
	if !some(all, func(p Point) bool { return p.X == 300 && p.Y == 0 }) || !some(all, func(p Point) bool { return p.X == 300 && p.Y == 600 }) {
		t.Error("not square against the frame")
	}
	if !some(all, func(p Point) bool { return near(p.X, 8) && p.Y == 0 }) {
		t.Error("no cut corner facing the work")
	}
	if !every(all, func(p Point) bool { return p.X >= -0.01 }) {
		t.Error("a bow at rest")
	}
	left := Drawer(300, 600, 1, 1, 8, 60, SideLeft).Points()
	if !some(left, func(p Point) bool { return p.X == 0 && p.Y == 0 }) {
		t.Error("docked left does not mirror it")
	}
}

func TestDrawerSwellsOutOpeningAndCurlsInShutting(t *testing.T) {
	opening, shutting := DrawerShown(300, 0.5, 1, 60), DrawerShown(300, 0.5, -1, 60)
	if !near(opening, 150) {
		t.Errorf("content shows to %v, not the leading edge", opening)
	}
	if shutting >= opening {
		t.Error("the inward curl does not hide the content first")
	}
	if BendAt(0.1, 1, -1) <= -1 || BendAt(0.3, 1, -1) != -1 {
		t.Error("a reversed move does not turn its bow over")
	}
}

func TestDropdownOpensOnItsCutAndKeepsItsTriggerEdge(t *testing.T) {
	box := Box{0, 0, 240, 200}
	for _, point := range Dropdown(240, 200, 1, 1, 8, 29, EdgeBottom).Points() {
		if !onCut(point, box, 8) {
			t.Errorf("off the cut: %v", point)
		}
	}
	if !every(Dropdown(240, 200, 0.5, 1, 8, 29, EdgeBottom).Points(), func(p Point) bool { return p.Y >= -0.01 }) {
		t.Error("something above the trigger edge")
	}
	if DropdownShown(200, 0.5, -1, 29) >= DropdownShown(200, 0.5, 1, 29) {
		t.Error("shutting does not curl back first")
	}
	if !every(Dropdown(240, 200, 0.5, 1, 8, 29, EdgeTop).Points(), func(p Point) bool { return p.Y <= 200.01 }) {
		t.Error("above the trigger it does not unfurl upward")
	}
}

func TestPlacardSwellsInFromItsFootAndSettles(t *testing.T) {
	first, last := SwellIn(0, 8, 2), SwellIn(1, 8, 2)
	if first.Hidden != 1 || first.Rise != 8 {
		t.Errorf("first %+v", first)
	}
	if !near(last.Hidden, 0) || !near(last.Rise, 0) || !near(last.Bow, 0) {
		t.Errorf("last %+v", last)
	}
	if !near(SwellIn(0.45, 8, 2).Bow, 1) {
		t.Error("the swell does not peak before it lands")
	}
	if SwellIn(0.72, 8, 2).Rise >= 0 {
		t.Error("it does not rise past its place once")
	}
	if SwellOut(0.5, 8).Bow >= 0 {
		t.Error("it does not curl back in on the way down")
	}
	box := Box{0, 0, 400, 48}
	for _, point := range Swell(400, 48, 8, 0, 0).Points() {
		if !onCut(point, box, 8) {
			t.Errorf("off the cut: %v", point)
		}
	}
}

func TestGlidePullsTheFrontLooseThenTheTailCompressesOnce(t *testing.T) {
	from := Span{Start: 0, End: 30, Cross: 1}
	to := Span{Start: 120, End: 150}
	if begin := GlideAt(from, to, 0); begin.Start != 0 || begin.End != 30 {
		t.Errorf("begin %+v", begin)
	}
	if pulled := GlideAt(from, to, 0.28); pulled.End <= 60 || !near(pulled.Start, 2) {
		t.Errorf("the front does not lead while the tail holds: %+v", pulled)
	}
	if squeezed := GlideAt(from, to, 0.84); !near(squeezed.End, 150) || !near(squeezed.Start, 125) {
		t.Errorf("the tail does not overshoot once: %+v", squeezed)
	}
	if end := GlideAt(from, to, 1); end != (Span{Start: 120, End: 150, Cross: 1, Liquid: 0}) {
		t.Errorf("end %+v", end)
	}
	// a new choice mid-glide starts from what is painted
	painted := GlideAt(from, to, 0.4)
	if again := GlideAt(painted, Span{Start: 0, End: 30}, 0); !near(again.Start, painted.Start) || !near(again.End, painted.End) {
		t.Errorf("a retarget jumps: %+v from %+v", again, painted)
	}
	if got := GlideDuration(40, 320*time.Millisecond, 420*time.Millisecond); got != 348*time.Millisecond {
		t.Errorf("duration %v", got)
	}
	if got := GlideDuration(400, 320*time.Millisecond, 420*time.Millisecond); got != 420*time.Millisecond {
		t.Errorf("long duration %v", got)
	}
}

func TestLiquidLookIsThePlainMarkAtRest(t *testing.T) {
	if rest := LiquidLook(0, 220, 8, 10, 2); rest != (Look{0, 8, 0, 0}) {
		t.Errorf("rest %+v", rest)
	}
	if full := LiquidLook(1, 220, 8, 10, 2); full != (Look{10, 4, 2, 1}) {
		t.Errorf("full %+v", full)
	}
	if LiquidLook(1, 28, 8, 10, 2).Inset >= 4 {
		t.Error("a short cross loses its body")
	}
}

func TestWakeSwellsBehindTheValueAndSettlesAtAnyRate(t *testing.T) {
	if Wake(200, 32, 6, 0.5, 0, 1, 120, 7, false).Curved() {
		t.Error("a still track is not straight")
	}
	moving := Wake(200, 32, 6, 0.5, 1, 1, 120, 7, false).Points()
	if !some(moving, func(p Point) bool { return near(p.Y, 13-7) }) {
		t.Error("no crest above the track")
	}
	settle := func(hz float64) WakeState {
		state := WakeState{X: 0, Energy: 1}
		dt := time.Duration(float64(time.Second) / hz)
		for at := time.Duration(0); at < 300*time.Millisecond; at += dt {
			state = WakeStep(state, 1, dt, 75*time.Millisecond, 155*time.Millisecond)
		}
		return state
	}
	slow, fast := settle(60), settle(165)
	if !nearBy(slow.X, fast.X, 0.03) || !nearBy(slow.Energy, fast.Energy, 0.03) {
		t.Errorf("60 Hz %+v, 165 Hz %+v", slow, fast)
	}
	state := WakeState{X: 0, Energy: 1}
	for i := 0; i < 400 && !state.Resting; i++ {
		state = WakeStep(state, 0.7, 16*time.Millisecond, 75*time.Millisecond, 155*time.Millisecond)
	}
	if !state.Resting || state.X != 0.7 || state.Energy != 0 {
		t.Errorf("it does not come to rest: %+v", state)
	}
}

func TestBladeNeverPassesItsValueAndRestsFlat(t *testing.T) {
	last := 0.0
	for at := 0.0; at <= 1.0001; at += 0.05 {
		value, _ := BladeAt(0.25, 0.5, at)
		if value < last-1e-9 || value > 0.5+1e-9 {
			t.Fatalf("value %v at %v", value, at)
		}
		last = value
	}
	if _, flex := BladeAt(0.25, 0.5, 1); !near(flex, 0) {
		t.Errorf("flex %v at rest", flex)
	}
	if !every(Blade(120, 20, 0, false).Points(), func(p Point) bool { return p.X >= 0 && p.X <= 120 && p.Y >= 0 && p.Y <= 20 }) {
		t.Error("the blade leaves its box")
	}
}

func TestSealLoopsWithoutASeamAndItsLobeStaysInside(t *testing.T) {
	if first, last := SealAt(0, 40), SealAt(1, 40); !samePath(first.Outline, last.Outline) {
		t.Error("the loop has a seam")
	}
	for _, at := range []float64{0, 0.2, 0.36, 0.5, 0.7, 0.9} {
		shape := SealAt(at, 40)
		if len(shape.Lobe) == 0 {
			t.Fatalf("no lobe at %v", at)
		}
		if !every(shape.Lobe.Points(), func(p Point) bool { return p.X >= -0.05 && p.X <= 40.05 && p.Y >= -0.05 && p.Y <= 40.05 }) {
			t.Errorf("the lobe leaves the seal at %v", at)
		}
	}
	if StillSeal(40).Turn != 0 {
		t.Error("the still seal turns")
	}
}

func samePath(a, b Path) bool {
	pa, pb := a.Points(), b.Points()
	if len(pa) != len(pb) {
		return false
	}
	for i := range pa {
		if !nearBy(pa[i].X, pb[i].X, 1e-9) || !nearBy(pa[i].Y, pb[i].Y, 1e-9) {
			return false
		}
	}
	return true
}

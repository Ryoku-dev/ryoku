package widgets

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

// scrolled lays a list of 200 rows of 40 px out on a screen at scale, turns
// the wheel or strokes the touchpad by each delta over it, and says how far
// the list moved, in pixels.
func scrolled(t *testing.T, scale float32, own bool, deltas ...float32) int {
	t.Helper()
	var router input.Router
	var ops op.Ops
	var bare layout.List
	var list List
	bare.Axis, list.Axis = layout.Vertical, layout.Vertical
	size := image.Pt(400, 600)
	row := func(gtx layout.Context, _ int) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(size.X, 40)}
	}
	frame := func() {
		ops.Reset()
		gtx := layout.Context{
			Ops: &ops, Source: router.Source(), Constraints: layout.Exact(size),
			Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale},
		}
		if own {
			list.Layout(gtx, 200, row)
		} else {
			bare.Layout(gtx, 200, row)
		}
		router.Frame(&ops)
	}
	frame()
	for _, delta := range deltas {
		router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(200, 300), Scroll: f32.Pt(0, delta)})
		frame()
	}
	frame()
	position := bare.Position
	if own {
		position = list.Position
	}
	return position.First*40 + position.Offset
}

// On a screen at 4/3, as the laptop the page was reported slow on, the
// window reports a wheel notch as 150 and a touchpad stroke in dp. A bare
// list moved those as pixels, three quarters of what the app's other lists
// and the desktop's own apps move; a List moves them as dp.
func TestListScrollsInDp(t *testing.T) {
	const scale = 4.0 / 3
	for _, c := range []struct {
		what   string
		deltas []float32
		bare   int
		list   int
	}{
		{"one wheel notch", []float32{150}, 150, 200},
		{"a touchpad stroke", []float32{6, 9, 12, 9, 6}, 42, 56},
		{"a notch back up after two down", []float32{150, 150, -150}, 150, 200},
	} {
		if got := scrolled(t, scale, false, c.deltas...); got != c.bare {
			t.Errorf("%s: a bare list moved %d px, the measure says %d", c.what, got, c.bare)
		}
		if got := scrolled(t, scale, true, c.deltas...); got != c.list {
			t.Errorf("%s: the list moved %d px, want %d", c.what, got, c.list)
		}
	}
	// at 1x nothing changes: a dp is a pixel
	if bare, list := scrolled(t, 1, false, 150, 30), scrolled(t, 1, true, 150, 30); bare != list {
		t.Errorf("at 1x the list moved %d px and a bare one %d", list, bare)
	}
}

// What the list cannot take goes on to whatever holds it: at its top a turn
// upward is the page's, not swallowed.
func TestListPassesOnWhatItCannotTake(t *testing.T) {
	var router input.Router
	var ops op.Ops
	var inner List
	var outer layout.List
	inner.Axis, outer.Axis = layout.Vertical, layout.Vertical
	outer.Position.Offset = 300
	size := image.Pt(400, 600)
	frame := func() {
		ops.Reset()
		gtx := layout.Context{Ops: &ops, Source: router.Source(), Constraints: layout.Exact(size), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
		outer.Layout(gtx, 3, func(gtx layout.Context, index int) layout.Dimensions {
			if index != 1 {
				return layout.Dimensions{Size: image.Pt(size.X, 400)}
			}
			gtx.Constraints = layout.Exact(image.Pt(size.X, 400))
			return inner.Layout(gtx, 50, func(gtx layout.Context, _ int) layout.Dimensions {
				return layout.Dimensions{Size: image.Pt(size.X, 40)}
			})
		})
		router.Frame(&ops)
	}
	frame()
	frame()
	router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(200, 300), Scroll: f32.Pt(0, -60)})
	frame()
	frame()
	if inner.Position.First != 0 || inner.Position.Offset != 0 {
		t.Fatalf("the inner list at its top moved to %+v", inner.Position)
	}
	if outer.Position.Offset >= 300 {
		t.Fatalf("the page under the list did not take the turn: offset %d", outer.Position.Offset)
	}
}

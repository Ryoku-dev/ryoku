package kit

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"reflect"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/design"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

func shapeContext(ops *op.Ops, scale float32) layout.Context {
	return layout.Context{Ops: ops, Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale}}
}

// opBytes returns the encoded operations, so two painters can be compared
// byte for byte.
func opBytes(ops *op.Ops) []byte {
	return bytes.Clone(reflect.ValueOf(&ops.Internal).Elem().FieldByName("data").Bytes())
}

// In Lithic, the zero design, every style-aware painter must encode exactly what the cut
// primitive encodes at the cut fitted to the shape.
func TestLithicPaintersEncodeTheCutPrimitives(t *testing.T) {
	th := theme.New(palette.Signature(true))
	if th.Design != design.Lithic {
		t.Fatalf("zero design = %v, want lithic", th.Design)
	}
	ink := color.NRGBA{R: 0xd0, G: 0x60, B: 0x30, A: 0xff}
	cases := []image.Rectangle{
		image.Rect(0, 0, 40, 22), image.Rect(3, 5, 120, 45), image.Rect(0, 0, 8, 20), image.Rect(0, 0, 0, 10),
	}
	for _, scale := range []float32{1, 1.75} {
		for _, bounds := range cases {
			for _, cut := range []int{0, 2, 7, 16} {
				var want, got op.Ops
				fit := th.Corner(shapeContext(&got, scale), cut, bounds)
				FillCut(&want, bounds, fit, ink)
				Fill(shapeContext(&got, scale), th, bounds, cut, ink)
				if !bytes.Equal(opBytes(&want), opBytes(&got)) {
					t.Errorf("Fill %v cut %d at %v differs from FillCut", bounds, cut, scale)
				}
				want.Reset()
				got.Reset()
				StrokeCut(&want, bounds, fit, 2, ink)
				Stroke(shapeContext(&got, scale), th, bounds, cut, 2, ink)
				if !bytes.Equal(opBytes(&want), opBytes(&got)) {
					t.Errorf("Stroke %v cut %d at %v differs from StrokeCut", bounds, cut, scale)
				}
				want.Reset()
				got.Reset()
				FillCutCorners(&want, bounds, fit, 0, fit, 0, ink)
				StrokeCutCorners(&want, bounds, 0, fit, 0, fit, 1, ink)
				gtx := shapeContext(&got, scale)
				FillCorners(gtx, th, bounds, cut, 0, cut, 0, ink)
				StrokeCorners(gtx, th, bounds, 0, cut, 0, cut, 1, ink)
				if !bytes.Equal(opBytes(&want), opBytes(&got)) {
					t.Errorf("FillCorners/StrokeCorners %v cut %d at %v differ from the cut primitives", bounds, cut, scale)
				}
				want.Reset()
				got.Reset()
				paint.FillShape(&want, ink, clip.Outline{Path: CutPath(&want, bounds, fit, fit, 0, 0)}.Op())
				paint.FillShape(&got, ink, clip.Outline{Path: Shape(shapeContext(&got, scale), th, bounds, cut, cut, 0, 0)}.Op())
				if !bytes.Equal(opBytes(&want), opBytes(&got)) {
					t.Errorf("Shape %v cut %d at %v differs from CutPath", bounds, cut, scale)
				}
			}
		}
	}
}

// A cut an app hands the painters becomes the step of the style's scale it falls on, held to
// half the shorter side; a cut of 0 stays square. A part named by the kit takes the corner its
// style file gives it (Lithic.partCorner).
func TestRoundDesignRadii(t *testing.T) {
	cuts := []struct {
		name                      string
		w, h, cut                 int
		material, adwaita, fluent float32
	}{
		{"token cut", 200, 60, 3, 4, 6, 4},
		{"small cut", 200, 60, 5, 8, 9, 4},
		{"mid cut", 200, 60, 8, 12, 12, 8},
		{"large cut", 360, 240, 16, 28, 18, 8},
		{"a thin bar", 200, 6, 16, 3, 3, 3},
	}
	for _, c := range cuts {
		for style, want := range map[design.Style]float32{design.Material: c.material, design.Adwaita: c.adwaita, design.Fluent: c.fluent} {
			got := cutCorners(shapeContext(new(op.Ops), 1), designTheme(style), image.Rect(0, 0, c.w, c.h), c.cut, c.cut, 0, c.cut)
			if got != (corners{want, want, 0, want}) {
				t.Errorf("%s in %v: corners %v, want %v and one square", c.name, style, got, want)
			}
		}
	}
	parts := []struct {
		name                      string
		w, h                      int
		value                     func(*design.Corners) float32
		material, adwaita, fluent float32
	}{
		{"button", 120, 40, func(c *design.Corners) float32 { return c.Button }, 20, 9, 4},
		{"held button", 120, 40, func(c *design.Corners) float32 { return c.ButtonPress }, 8, 9, 4},
		{"field", 320, 44, func(c *design.Corners) float32 { return c.Field }, 4, 9, 4},
		{"dialog", 360, 240, func(c *design.Corners) float32 { return c.Dialog }, 28, 15, 8},
		{"segment track", 300, 36, func(c *design.Corners) float32 { return c.SegmentTrack }, 18, 9, 4},
	}
	for _, c := range parts {
		for style, want := range map[design.Style]float32{design.Material: c.material, design.Adwaita: c.adwaita, design.Fluent: c.fluent} {
			for _, scale := range []float32{1, 1.75} {
				th := designTheme(style)
				bounds := image.Rect(0, 0, int(float32(c.w)*scale), int(float32(c.h)*scale))
				got := partCorner(shapeContext(new(op.Ops), scale), th, c.value(&th.Spec().Corner), bounds)
				if math.Abs(float64(got-want*scale)) > 1e-3 {
					t.Errorf("%s in %v at %v: radius %v, want %v", c.name, style, scale, got, want*scale)
				}
			}
		}
	}
}

// A pill on its way to a corner moves at once and never passes half the shorter side.
func TestMorphCornerStartsFromTheShape(t *testing.T) {
	th, bounds := designTheme(design.Material), image.Rect(0, 0, 120, 40)
	gtx := shapeContext(new(op.Ops), 1)
	for amount, want := range map[float32]float32{0: 20, .5: 14, 1: 8, -.5: 20} {
		if got := morphCorner(gtx, th, th.Spec().Corner.Button, th.Spec().Corner.ButtonPress, amount, bounds); got != want {
			t.Errorf("%v of the way: %v, want %v", amount, got, want)
		}
	}
}

// A round painter encodes a curved outline, not the cut polygon, and draws
// nothing for an empty box or a clear ink.
func TestRoundPaintersDrawCurves(t *testing.T) {
	th := theme.New(palette.Signature(true))
	th.Design = design.Adwaita
	ink := color.NRGBA{A: 0xff}
	bounds := image.Rect(0, 0, 120, 40)
	var cut, round op.Ops
	FillCut(&cut, bounds, 7, ink)
	Fill(shapeContext(&round, 1), th, bounds, 7, ink)
	if bytes.Equal(opBytes(&cut), opBytes(&round)) {
		t.Fatal("Adwaita Fill encodes the cut polygon")
	}
	for _, paint := range []func(layout.Context){
		func(gtx layout.Context) { Fill(gtx, th, image.Rectangle{}, 7, ink) },
		func(gtx layout.Context) { Fill(gtx, th, bounds, 7, color.NRGBA{}) },
		func(gtx layout.Context) { Stroke(gtx, th, bounds, 7, 0, ink) },
		func(gtx layout.Context) { Stroke(gtx, th, image.Rectangle{}, 7, 1, ink) },
	} {
		var ops op.Ops
		paint(shapeContext(&ops, 1))
		if len(opBytes(&ops)) != 0 {
			t.Error("an empty paint encoded operations")
		}
	}
}

// Lithic's focus ring stands a gap outside the control (FocusRing.qml: outset is gap + ring
// width) and grows the cut by focusCutGrow.
func TestLithicFocusRing(t *testing.T) {
	th := theme.New(palette.Signature(true))
	var want, got op.Ops
	StrokeCut(&want, image.Rect(6, 6, 54, 36), 6, 2, palette.WithAlpha(th.R.Fg2, 1))
	FocusRing(shapeContext(&got, 1), th, image.Rect(10, 10, 50, 32), 4)
	if !bytes.Equal(opBytes(&want), opBytes(&got)) {
		t.Error("lithic focus ring is not the cut ring 4 px out with the cut grown by 2")
	}
}

// A tablet in a run of Material rows is one segment of a group: the outer corner where the run
// ends, the inner one where it joins a neighbour, opening on hover and fully when chosen. Alone,
// or in a style without segments, it keeps the row corner.
func TestTabletJoinsARunOfSegments(t *testing.T) {
	gtx := layout.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	bounds := image.Rect(0, 0, 300, 64)
	th := theme.New(palette.Signature(true))
	th.Design = design.Material
	spec := th.Spec()
	outer, inner, hover := spec.Corner.Row, spec.Corner.RowInner, spec.Corner.RowHover
	first, middle := Tablet{JoinsBelow: true}, Tablet{JoinsAbove: true, JoinsBelow: true}
	cases := []struct {
		name   string
		tablet Tablet
		chosen bool
		hover  float32
		want   corners
	}{
		{"alone", Tablet{}, false, 0, corners{outer, outer, outer, outer}},
		{"first", first, false, 0, corners{outer, outer, inner, inner}},
		{"middle", middle, false, 0, corners{inner, inner, inner, inner}},
		{"middle hovered", middle, false, 1, corners{hover, hover, hover, hover}},
		{"middle chosen", middle, true, 0, corners{outer, outer, outer, outer}},
	}
	for _, c := range cases {
		if got := c.tablet.shape(gtx, th, bounds, c.chosen, c.hover, 0, 0); got != c.want {
			t.Errorf("material %s = %v, want %v", c.name, got, c.want)
		}
	}
	th.Design = design.Lithic
	row := th.Spec().Corner.Row
	if got := middle.shape(gtx, th, bounds, false, 0, 0, 0); got != (corners{row, row, row, row}) {
		t.Errorf("lithic middle = %v, want its row corner %v", got, row)
	}
}

package kit

import (
	"image"
	"image/color"
	"slices"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// corners are a part's four corners in pixels, clockwise from the north-west: the length of a
// cut in Lithic, a radius in a round style.
type corners [4]float32

func even(corner float32) corners { return corners{corner, corner, corner, corner} }

// partCorner is Lithic.partCorner in pixels: what the style file says for a part, held in a
// round style to half the shorter side of bounds.
func partCorner(gtx layout.Context, th *theme.Theme, value float32, bounds image.Rectangle) float32 {
	if !th.Spec().Round {
		return float32(dp(gtx, value))
	}
	return min(value*pxPerDp(gtx), halfSide(bounds))
}

// morphCorner is the corner amount of the way from one value of the style file to another.
// Each end is held to the shape first, so a pill starts to move at once.
func morphCorner(gtx layout.Context, th *theme.Theme, from, to, amount float32, bounds image.Rectangle) float32 {
	start, end := partCorner(gtx, th, from, bounds), partCorner(gtx, th, to, bounds)
	if !th.Spec().Round {
		return start + float32(int((end-start)*amount+.5))
	}
	return min(max(0, start+(end-start)*amount), halfSide(bounds))
}

func pxPerDp(gtx layout.Context) float32 {
	if gtx.Metric.PxPerDp <= 0 {
		return 1
	}
	return gtx.Metric.PxPerDp
}

func halfSide(bounds image.Rectangle) float32 {
	return float32(max(0, min(bounds.Dx(), bounds.Dy()))) / 2
}

func partPath(gtx layout.Context, th *theme.Theme, bounds image.Rectangle, c corners) clip.PathSpec {
	if !th.Spec().Round {
		return CutPath(gtx.Ops, bounds, int(c[0]+.5), int(c[1]+.5), int(c[2]+.5), int(c[3]+.5))
	}
	return roundPath(gtx.Ops, bounds, c)
}

func fillPart(gtx layout.Context, th *theme.Theme, bounds image.Rectangle, c corners, ink color.NRGBA) {
	if bounds.Empty() || ink.A == 0 {
		return
	}
	if !th.Spec().Round {
		FillCutCorners(gtx.Ops, bounds, int(c[0]+.5), int(c[1]+.5), int(c[2]+.5), int(c[3]+.5), ink)
		return
	}
	if c == (corners{}) {
		plainRect(gtx.Ops, bounds, ink)
		return
	}
	shape := clip.Outline{Path: roundPath(gtx.Ops, bounds, c)}.Op()
	if !splitFill(gtx.Ops, bounds, slices.Max(c[:]), ink, shape) {
		paint.FillShape(gtx.Ops, ink, shape)
	}
}

// strokePart draws an even stroke wholly inside bounds. A round stroke is the ring between the
// outline and the outline inset by width, whose radii shrink by width, as a QML border.
func strokePart(gtx layout.Context, th *theme.Theme, bounds image.Rectangle, c corners, width int, ink color.NRGBA) {
	if bounds.Empty() || width <= 0 || ink.A == 0 {
		return
	}
	if !th.Spec().Round {
		StrokeCutCorners(gtx.Ops, bounds, int(c[0]+.5), int(c[1]+.5), int(c[2]+.5), int(c[3]+.5), width, ink)
		return
	}
	deepest := slices.Max(c[:])
	var path clip.Path
	path.Begin(gtx.Ops)
	appendRoundRect(&path, float32(bounds.Min.X), float32(bounds.Min.Y), float32(bounds.Max.X), float32(bounds.Max.Y), c, false)
	if inner := bounds.Inset(width); !inner.Empty() {
		for index := range c {
			c[index] = max(0, c[index]-float32(width))
		}
		appendRoundRect(&path, float32(inner.Min.X), float32(inner.Min.Y), float32(inner.Max.X), float32(inner.Max.Y), c, true)
	}
	ring := clip.Outline{Path: path.End()}.Op()
	if !splitStroke(gtx.Ops, bounds, deepest, width, ink, ring) {
		paint.FillShape(gtx.Ops, ink, ring)
	}
}

// hairline is the style's thinnest line, never less than a pixel.
func hairline(gtx layout.Context, th *theme.Theme) int {
	return max(1, dp(gtx, th.Spec().Size.Hairline))
}

// fillRound fills a rounded box on fractions of a pixel, for the round faces that grow and
// travel (a knob, a handle, a dot).
func fillRound(gtx layout.Context, x0, y0, x1, y1, radius float32, ink color.NRGBA) {
	if x1 <= x0 || y1 <= y0 || ink.A == 0 {
		return
	}
	var path clip.Path
	path.Begin(gtx.Ops)
	appendRoundRect(&path, x0, y0, x1, y1, even(min(radius, (x1-x0)/2, (y1-y0)/2)), false)
	paint.FillShape(gtx.Ops, ink, clip.Outline{Path: path.End()}.Op())
}

// fillDisc fills a circle of this diameter around x, y.
func fillDisc(gtx layout.Context, x, y, diameter float32, ink color.NRGBA) {
	r := diameter / 2
	fillRound(gtx, x-r, y-r, x+r, y+r, r, ink)
}

// FillPart fills bounds in a corner of th.Spec().Corner, for a shape the host draws itself.
// Fill takes a Lithic cut instead and turns it into the style's nearest step.
func FillPart(gtx layout.Context, th *theme.Theme, bounds image.Rectangle, corner float32, ink color.NRGBA) {
	fillPart(gtx, th, bounds, even(partCorner(gtx, th, corner, bounds)), ink)
}

// StrokePart is FillPart's hairline, drawn wholly inside bounds.
func StrokePart(gtx layout.Context, th *theme.Theme, bounds image.Rectangle, corner float32, ink color.NRGBA) {
	strokePart(gtx, th, bounds, even(partCorner(gtx, th, corner, bounds)), hairline(gtx, th), ink)
}

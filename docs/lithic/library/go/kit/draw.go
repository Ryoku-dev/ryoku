// Package kit provides the reusable Gio foundation and Lithic components.
package kit

import (
	"image"
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/spatial"
)

func cutOutline(bounds image.Rectangle, northwest, northeast, southeast, southwest int) spatial.Path {
	return spatial.Cut(boxOf(bounds), spatial.Corners{TL: float64(northwest), TR: float64(northeast), BR: float64(southeast), BL: float64(southwest)})
}

func pathFromPoints(ops *op.Ops, points []f32.Point) clip.PathSpec {
	var path clip.Path
	path.Begin(ops)
	if len(points) > 0 {
		path.MoveTo(points[0])
		for _, point := range points[1:] {
			path.LineTo(point)
		}
		path.Close()
	}
	return path.End()
}

// CutPath returns a cut rectangle path with independent corner cuts, each turn a small arc.
func CutPath(ops *op.Ops, bounds image.Rectangle, northwest, northeast, southeast, southwest int) clip.PathSpec {
	return spatialPath(ops, cutOutline(bounds, northwest, northeast, southeast, southwest), f32.Point{})
}

// FillCut fills a rectangle with the same cut on every corner.
func FillCut(ops *op.Ops, bounds image.Rectangle, cut int, ink color.NRGBA) {
	FillCutCorners(ops, bounds, cut, cut, cut, cut, ink)
}

// FillCutCorners fills a cut rectangle with independent corner cuts.
func FillCutCorners(ops *op.Ops, bounds image.Rectangle, northwest, northeast, southeast, southwest int, ink color.NRGBA) {
	if bounds.Empty() || ink.A == 0 {
		return
	}
	deepest := max(northwest, northeast, southeast, southwest)
	if deepest <= 0 {
		plainRect(ops, bounds, ink)
		return
	}
	shape := clip.Outline{Path: CutPath(ops, bounds, northwest, northeast, southeast, southwest)}.Op()
	if !splitFill(ops, bounds, cutReach(deepest), ink, shape) {
		paint.FillShape(ops, ink, shape)
	}
}

func cutReach(cut int) float32 { return float32(spatial.Reach(float64(max(0, cut)))) }

// FillCutTop fills a rectangle whose top corners alone are cut.
func FillCutTop(ops *op.Ops, bounds image.Rectangle, cut int, ink color.NRGBA) {
	FillCutCorners(ops, bounds, cut, cut, 0, 0, ink)
}

func insetCut(cut, width int) int {
	return max(0, int(math.Round(float64(cut)-float64(width)*(2-math.Sqrt2))))
}

// StrokeCut draws an even stroke wholly inside a cut rectangle.
func StrokeCut(ops *op.Ops, bounds image.Rectangle, cut, width int, ink color.NRGBA) {
	StrokeCutCorners(ops, bounds, cut, cut, cut, cut, width, ink)
}

// StrokeCutCorners draws an inside stroke with independent corner cuts.
func StrokeCutCorners(ops *op.Ops, bounds image.Rectangle, northwest, northeast, southeast, southwest, width int, ink color.NRGBA) {
	if bounds.Empty() || width <= 0 || ink.A == 0 {
		return
	}
	var inner spatial.Path
	if innerBounds := bounds.Inset(width); !innerBounds.Empty() {
		inner = cutOutline(innerBounds, insetCut(northwest, width), insetCut(northeast, width), insetCut(southeast, width), insetCut(southwest, width))
	}
	ring := spatialRing(ops, cutOutline(bounds, northwest, northeast, southeast, southwest), inner, f32.Point{})
	if !splitStroke(ops, bounds, cutReach(max(northwest, northeast, southeast, southwest)), width, ink, ring) {
		paint.FillShape(ops, ink, ring)
	}
}

// Slab paints a cut background behind widget.
func Slab(gtx layout.Context, ink color.NRGBA, cut unit.Dp, widget layout.Widget) layout.Dimensions {
	record := op.Record(gtx.Ops)
	dimensions := widget(gtx)
	call := record.Stop()
	FillCut(gtx.Ops, image.Rectangle{Max: dimensions.Size}, gtx.Dp(cut), ink)
	call.Add(gtx.Ops)
	return dimensions
}

// Notch draws a right-triangle state mark from at. It is Lithic's mark and
// stays angular in every design; ToneMark draws the mark the design wears.
func Notch(ops *op.Ops, at image.Point, size int, ink color.NRGBA) {
	if size <= 0 || ink.A == 0 {
		return
	}
	points := [...]f32.Point{
		f32.Pt(float32(at.X), float32(at.Y)),
		f32.Pt(float32(at.X+size), float32(at.Y)),
		f32.Pt(float32(at.X), float32(at.Y+size)),
	}
	paint.FillShape(ops, ink, clip.Outline{Path: pathFromPoints(ops, points[:])}.Op())
}

// Blade draws a bar with a 45 degree leading edge. It is Lithic's bar and
// stays angular in every design; FillBlade draws the bar the design wears.
func Blade(ops *op.Ops, bounds image.Rectangle, ink color.NRGBA) {
	if bounds.Empty() || ink.A == 0 {
		return
	}
	cut := min(max(0, bounds.Dy()), max(0, bounds.Dx()))
	points := [...]f32.Point{
		f32.Pt(float32(bounds.Min.X), float32(bounds.Min.Y)),
		f32.Pt(float32(bounds.Max.X-cut), float32(bounds.Min.Y)),
		f32.Pt(float32(bounds.Max.X), float32(bounds.Max.Y)),
		f32.Pt(float32(bounds.Min.X), float32(bounds.Max.Y)),
	}
	paint.FillShape(ops, ink, clip.Outline{Path: pathFromPoints(ops, points[:])}.Op())
}

// Hatch engraves clipped 45 degree lines across bounds.
func Hatch(ops *op.Ops, area clip.PathSpec, bounds image.Rectangle, spacing, width int, ink color.NRGBA) {
	if bounds.Empty() || spacing <= 0 || width <= 0 || ink.A == 0 {
		return
	}
	stack := clip.Outline{Path: area}.Op().Push(ops)
	height := bounds.Dy()
	for x := bounds.Min.X - height; x <= bounds.Max.X; x += spacing {
		var path clip.Path
		path.Begin(ops)
		path.MoveTo(f32.Pt(float32(x), float32(bounds.Max.Y)))
		path.LineTo(f32.Pt(float32(x+height), float32(bounds.Min.Y)))
		paint.FillShape(ops, ink, clip.Stroke{Path: path.End(), Width: float32(width)}.Op())
	}
	stack.Pop()
}

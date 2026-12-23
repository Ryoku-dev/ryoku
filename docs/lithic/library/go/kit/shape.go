package kit

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// The painters an app hands a cut, as the QML controls hand theirs to CutRect: Lithic fits it
// to the shape and cuts the corner by it, a round style turns it into a radius through its steps (Lithic.cornerRadius).
// A cut of 0 stays a square corner in every style. The kit's own parts name a part instead
// (part.go). Notch, Blade and Flake stay angular whatever the style.

// arcHandle places the cubic control points of a quarter circle.
const arcHandle = 0.5522847498

// cutCorners returns the corners the cuts, in pixels, take in th's style.
func cutCorners(gtx layout.Context, th *theme.Theme, bounds image.Rectangle, northwest, northeast, southeast, southwest int) corners {
	scale := pxPerDp(gtx)
	width, height := float32(max(0, bounds.Dx()))/scale, float32(max(0, bounds.Dy()))/scale
	var c corners
	for index, cut := range [4]int{northwest, northeast, southeast, southwest} {
		c[index] = float32(cut)
		if cut > 0 {
			c[index] = th.Design.Corner(float32(cut)/scale, width, height) * scale
		}
	}
	return c
}

// appendRoundRect appends a closed rounded rectangle to path. Forward runs
// clockwise on screen; reverse runs the other way, so an inner ring cuts a hole
// under the non-zero rule.
func appendRoundRect(path *clip.Path, x0, y0, x1, y1 float32, radii corners, reverse bool) {
	nw, ne, se, sw := radii[0], radii[1], radii[2], radii[3]
	k := float32(arcHandle)
	// the eight joints clockwise from the north-west corner's end, each with the
	// controls of the arc that ends there (a straight edge has none)
	type segment struct {
		to, c0, c1 f32.Point
		arc        bool
	}
	start := f32.Pt(x0+nw, y0)
	segments := [8]segment{
		{to: f32.Pt(x1-ne, y0)},
		{to: f32.Pt(x1, y0+ne), c0: f32.Pt(x1-ne+k*ne, y0), c1: f32.Pt(x1, y0+ne-k*ne), arc: ne > 0},
		{to: f32.Pt(x1, y1-se)},
		{to: f32.Pt(x1-se, y1), c0: f32.Pt(x1, y1-se+k*se), c1: f32.Pt(x1-se+k*se, y1), arc: se > 0},
		{to: f32.Pt(x0+sw, y1)},
		{to: f32.Pt(x0, y1-sw), c0: f32.Pt(x0+sw-k*sw, y1), c1: f32.Pt(x0, y1-sw+k*sw), arc: sw > 0},
		{to: f32.Pt(x0, y0+nw)},
		{to: start, c0: f32.Pt(x0, y0+nw-k*nw), c1: f32.Pt(x0+nw-k*nw, y0), arc: nw > 0},
	}
	path.MoveTo(start)
	if !reverse {
		for _, s := range segments {
			if s.arc {
				path.CubeTo(s.c0, s.c1, s.to)
			} else {
				path.LineTo(s.to)
			}
		}
		path.Close()
		return
	}
	for index := len(segments) - 1; index >= 0; index-- {
		from := start
		if index > 0 {
			from = segments[index-1].to
		}
		if s := segments[index]; s.arc {
			path.CubeTo(s.c1, s.c0, from)
		} else {
			path.LineTo(from)
		}
	}
	path.Close()
}

func roundPath(ops *op.Ops, bounds image.Rectangle, radii corners) clip.PathSpec {
	var path clip.Path
	path.Begin(ops)
	appendRoundRect(&path, float32(bounds.Min.X), float32(bounds.Min.Y), float32(bounds.Max.X), float32(bounds.Max.Y), radii, false)
	return path.End()
}

// Shape returns the outline of bounds with the four corner cuts in th's
// design: CutPath's equivalent, for clips and for Hatch.
func Shape(gtx layout.Context, th *theme.Theme, bounds image.Rectangle, northwest, northeast, southeast, southwest int) clip.PathSpec {
	return partPath(gtx, th, bounds, cutCorners(gtx, th, bounds, northwest, northeast, southeast, southwest))
}

// Fill fills bounds with the same cut on every corner, in th's design.
func Fill(gtx layout.Context, th *theme.Theme, bounds image.Rectangle, cut int, ink color.NRGBA) {
	FillCorners(gtx, th, bounds, cut, cut, cut, cut, ink)
}

// FillCorners fills bounds with independent corner cuts, in th's design.
func FillCorners(gtx layout.Context, th *theme.Theme, bounds image.Rectangle, northwest, northeast, southeast, southwest int, ink color.NRGBA) {
	fillPart(gtx, th, bounds, cutCorners(gtx, th, bounds, northwest, northeast, southeast, southwest), ink)
}

// Stroke draws an even stroke wholly inside bounds with the same cut on every
// corner, in th's design.
func Stroke(gtx layout.Context, th *theme.Theme, bounds image.Rectangle, cut, width int, ink color.NRGBA) {
	StrokeCorners(gtx, th, bounds, cut, cut, cut, cut, width, ink)
}

// StrokeCorners draws an even stroke wholly inside bounds with independent
// corner cuts, in th's design.
func StrokeCorners(gtx layout.Context, th *theme.Theme, bounds image.Rectangle, northwest, northeast, southeast, southwest, width int, ink color.NRGBA) {
	strokePart(gtx, th, bounds, cutCorners(gtx, th, bounds, northwest, northeast, southeast, southwest), width, ink)
}

// barCut is the cut a thin bar (a meter's track, a progress line, a slider's
// track) hands the painters: 0 in Lithic, whose bars are square, and half the
// shorter side in a round design, which closes the bar into round ends.
func barCut(th *theme.Theme, bounds image.Rectangle) int {
	if !th.Spec().Round {
		return 0
	}
	return max(1, min(bounds.Dx(), bounds.Dy())/2)
}

// FillBlade fills the measured part of a meter or a progress line in th's
// design: Blade's 45 degree leading edge in Lithic, round ends in Material,
// Adwaita and Fluent. Clip to the track's Shape first when the bar must stay
// inside a round track.
func FillBlade(gtx layout.Context, th *theme.Theme, bounds image.Rectangle, ink color.NRGBA) {
	if !th.Spec().Round {
		Blade(gtx.Ops, bounds, ink)
		return
	}
	Fill(gtx, th, bounds, barCut(th, bounds), ink)
}

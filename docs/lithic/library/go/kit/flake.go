package kit

import (
	"image"
	"math"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// Flake draws the state mark for tone and a becoming fill fraction: the parallelogram in
// Lithic, a dot in the round styles.
func Flake(gtx layout.Context, th *theme.Theme, tone palette.Tone, fraction float64, size unit.Dp) layout.Dimensions {
	height := max(1, int(float32(gtx.Dp(size))*0.7+0.5))
	width := max(1, int(float32(gtx.Dp(size))*1.4+0.5))
	dimensions := layout.Dimensions{Size: gtx.Constraints.Constrain(image.Pt(width, height))}
	if th.Spec().Look.Layer {
		flakeDot(gtx, th, dimensions.Size, tone, fraction)
		return dimensions
	}
	cut := min(dimensions.Size.Y, dimensions.Size.X/2)
	points := [...]f32.Point{
		f32.Pt(float32(cut), 0), f32.Pt(float32(dimensions.Size.X), 0),
		f32.Pt(float32(dimensions.Size.X-cut), float32(dimensions.Size.Y)), f32.Pt(0, float32(dimensions.Size.Y)),
	}
	path := pathFromPoints(gtx.Ops, points[:])
	if tone == palette.Idle {
		paint.FillShape(gtx.Ops, th.R.Vein, clip.Stroke{Path: path, Width: float32(max(1, gtx.Dp(unit.Dp(1.5))))}.Op())
		return dimensions
	}
	shape := clip.Outline{Path: path}.Op()
	stone := th.R.Stone(tone)
	if tone == palette.Becoming && fraction >= 0 && fraction < 1 {
		paint.FillShape(gtx.Ops, th.R.Vein, shape)
		filled := int(math.Round(float64(dimensions.Size.X) * min(max(fraction, 0), 1)))
		if filled > 0 {
			stack := clip.Rect(image.Rect(0, 0, filled, dimensions.Size.Y)).Push(gtx.Ops)
			paint.FillShape(gtx.Ops, stone, shape)
			stack.Pop()
		}
		return dimensions
	}
	paint.FillShape(gtx.Ops, stone, shape)
	return dimensions
}

// flakeDot is the round styles' state mark: a ring while idle, a dot that grows in it while becoming.
func flakeDot(gtx layout.Context, th *theme.Theme, size image.Point, tone palette.Tone, fraction float64) {
	x, y, diameter := float32(size.X)/2, float32(size.Y)/2, float32(min(size.X, size.Y))
	growing := tone == palette.Becoming && fraction >= 0 && fraction < 1
	if tone == palette.Idle || growing {
		bounds := image.Rect(0, 0, int(diameter), int(diameter)).Add(image.Pt(int(x-diameter/2), int(y-diameter/2)))
		strokePart(gtx, th, bounds, even(diameter/2), max(1, dp(gtx, th.Spec().Size.FlakeOutline)), shown(gtx, th, th.R.Fg3))
	}
	if tone == palette.Idle {
		return
	}
	if growing {
		diameter *= float32(fraction)
	}
	fillDisc(gtx, x, y, diameter, shown(gtx, th, th.R.Stone(tone)))
}

package look

import (
	"image"
	"image/color"
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/spatial"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
)

// workingStep is the one clock every visible working mark shares: the seal
// turns in steps, so work in several places costs one low-rate frame, not
// display-rate frames per mark.
const workingStep = 75 * time.Millisecond

// WorkingPhase is a looping zero-to-one phase on the shared working clock:
// a sweep that moves while work runs costs one low-rate frame, as the seal
// does, and not a frame per display refresh.
func WorkingPhase(gtx layout.Context, period time.Duration) float32 {
	if anim.Reduced() || period <= 0 {
		return 0
	}
	tick := gtx.Now.Truncate(workingStep)
	gtx.Execute(op.InvalidateCmd{At: tick.Add(workingStep)})
	return float32(tick.UnixNano()%int64(period)) / float32(period)
}

// Working is Lithic's waiting seal (kit.Working) on the shared low-rate clock.
// It stands still when inactive and under reduced motion.
type Working struct {
	Active bool
	Size   unit.Dp
}

// Layout requests frames only while Active, one per workingStep.
func (working Working) Layout(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	size := working.Size
	if size <= 0 {
		size = tokens.SizeIconPlaqueIcon
	}
	pixels := max(1, gtx.Dp(size))
	ink, body := th.R.Sel, th.R.Field
	if !gtx.Source.Enabled() {
		ink = palette.SRGBAlpha(ink, th.R.Ground, tokens.AlphaDisabled)
		body = palette.SRGBAlpha(body, th.R.Ground, tokens.AlphaDisabled)
	}
	seal := spatial.StillSeal(float64(pixels))
	if working.Active && !anim.Reduced() && tokens.MotionSeal > 0 {
		tick := gtx.Now.Truncate(workingStep)
		gtx.Execute(op.InvalidateCmd{At: tick.Add(workingStep)})
		period := int64(tokens.MotionSeal)
		seal = spatial.SealAt(float64(tick.UnixNano()%period)/float64(period), float64(pixels))
	}
	centre := f32.Pt(float32(pixels)/2, float32(pixels)/2)
	turn := op.Affine(f32.Affine2D{}.Rotate(centre, float32(seal.Turn*math.Pi/180))).Push(gtx.Ops)
	fillSeal(gtx.Ops, seal.Outline, body)
	fillSeal(gtx.Ops, seal.Lobe, ink)
	turn.Pop()
	return layout.Dimensions{Size: gtx.Constraints.Constrain(image.Pt(pixels, pixels))}
}

// fillSeal fills one spatial outline, each of its subpaths closed
func fillSeal(ops *op.Ops, outline spatial.Path, ink color.NRGBA) {
	if len(outline) == 0 || ink.A == 0 {
		return
	}
	var path clip.Path
	path.Begin(ops)
	point := func(p spatial.Point) f32.Point { return f32.Pt(float32(p.X), float32(p.Y)) }
	var start f32.Point
	open := false
	step := func() {
		if !open {
			path.MoveTo(start)
			open = true
		}
	}
	end := func() {
		if open {
			path.Close()
		}
		open = false
	}
	for _, segment := range outline {
		switch segment.Op {
		case spatial.OpMove:
			end()
			start = point(segment.Points[0])
		case spatial.OpLine:
			step()
			path.LineTo(point(segment.Points[0]))
		case spatial.OpQuad:
			step()
			path.QuadTo(point(segment.Points[0]), point(segment.Points[1]))
		case spatial.OpCubic:
			step()
			path.CubeTo(point(segment.Points[0]), point(segment.Points[1]), point(segment.Points[2]))
		case spatial.OpClose:
			end()
		}
	}
	end()
	paint.FillShape(ops, ink, clip.Outline{Path: path.End()}.Op())
}

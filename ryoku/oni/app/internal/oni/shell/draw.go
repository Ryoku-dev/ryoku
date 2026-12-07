package shell

import (
	"image"
	"image/color"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// at lays a widget out at a point with an exact size.
func at(gtx layout.Context, point, size image.Point, w layout.Widget) layout.Dimensions {
	size.X, size.Y = max(0, size.X), max(0, size.Y)
	gtx.Constraints = layout.Exact(size)
	offset := op.Offset(point).Push(gtx.Ops)
	dims := w(gtx)
	offset.Pop()
	return dims
}

// wash eases a hover wash in and out on the kit's hover durations.
func wash(gtx layout.Context, th *theme.Theme, tween *anim.Tween, on bool) float32 {
	return ease(gtx, tween, on && gtx.Source.Enabled(), th.Motion.HoverIn, th.Motion.HoverOut)
}

// focusValue eases the keyboard focus ring in and out.
func focusValue(gtx layout.Context, th *theme.Theme, tween *anim.Tween, on bool) float32 {
	return ease(gtx, tween, on && gtx.Source.Enabled(), th.Motion.FocusIn, th.Motion.FocusOut)
}

func ease(gtx layout.Context, tween *anim.Tween, on bool, in, out time.Duration) float32 {
	tween.Ease = anim.EaseChisel
	if on {
		tween.Duration = in
		tween.Set(gtx, 1)
	} else {
		tween.Duration = out
		tween.Set(gtx, 0)
	}
	return tween.Value(gtx)
}

func withAlpha(ink color.NRGBA, alpha float32) color.NRGBA {
	return palette.WithAlpha(ink, min(max(alpha, 0), 1))
}

// colour records a paint of one ink, the material a text label draws with.
func colour(ops *op.Ops, ink color.NRGBA) op.CallOp {
	macro := op.Record(ops)
	paint.ColorOp{Color: ink}.Add(ops)
	return macro.Stop()
}

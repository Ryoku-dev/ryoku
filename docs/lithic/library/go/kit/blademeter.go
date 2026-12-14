package kit

import (
	"image"
	"image/color"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
)

// BladeMeter is a quiet determinate host meter. Lithic draws a square track
// and a blade with a 45 degree leading edge; a round design draws both with
// round ends.
type BladeMeter struct {
	Fraction float64
	Ink      color.NRGBA
}

// Layout draws the meter, using amber automatically from 90 percent.
func (meter BladeMeter) Layout(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	height := max(1, dp(gtx, th.Spec().Size.BladeTrack))
	size := gtx.Constraints.Constrain(image.Pt(gtx.Constraints.Max.X, height))
	track := image.Rectangle{Max: size}
	fraction := min(max(meter.Fraction, 0), 1)
	ink := meter.Ink
	if ink.A == 0 {
		ink = th.R.Fg2
	}
	if fraction >= tokens.SizeBladeMeterAlertAt {
		ink = th.R.Amber
	}
	if th.Spec().Round {
		meter.layoutRound(gtx, th, size, float32(fraction), ink)
		return layout.Dimensions{Size: size}
	}
	Fill(gtx, th, track, 0, th.R.Field)
	if filled := int(float64(size.X) * fraction); filled > 0 {
		FillBlade(gtx, th, image.Rect(0, 0, filled, size.Y), ink)
	}
	return layout.Dimensions{Size: size}
}

// layoutRound draws the two as a progress line's runs, with the gap of a style that leaves one.
func (meter BladeMeter) layoutRound(gtx layout.Context, th *theme.Theme, size image.Point, fraction float32, ink color.NRGBA) {
	spec := th.Spec()
	rest := th.R.Field
	if spec.Look.Layer {
		rest = shown(gtx, th, th.R.Paint(spec.Paint.ProgressRest))
	}
	done := float32(size.X) * fraction
	from := float32(0)
	if spec.Look.Progress == "gap" && done > 0 {
		from = done + min(spec.Size.ProgressGap*pxPerDp(gtx), float32(size.Y))
	}
	progressRun(gtx, th, from, float32(size.X), size.Y, rest)
	progressRun(gtx, th, 0, done, size.Y, ink)
}

package widgets

import (
	"image"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// Bar is one row of a BarList.
type Bar struct {
	Label string
	// Value is the row's figure, already written.
	Value string
	// Share is the row's part of the whole, from 0 to 1.
	Share float64
}

// BarList ranks things by their share: a label, a value and a measured bar.
// The bars grow in once, the first time the list is shown.
type BarList struct {
	Rows []Bar

	grown anim.Tween
	shown bool
}

// Layout draws the rows in the width it is given.
func (b *BarList) Layout(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	width := gtx.Constraints.Max.X
	b.grown.Duration, b.grown.Ease = th.Motion.CountUp, anim.EaseChisel
	if !b.shown {
		b.grown.Set(gtx, 0)
		b.shown = true
	}
	b.grown.Set(gtx, 1)
	grown := b.grown.Value(gtx)
	text := gtx.Sp(th.T.Body.Line)
	bar := max(2, gtx.Dp(3))
	row := text + gtx.Dp(th.Sp.S1) + bar + gtx.Dp(th.Sp.S3)
	share := gtx.Dp(44)
	at := 0
	for i, r := range b.Rows {
		// every name is in the text ink: the bar carries the rank, and a dimmer name reads as a hovered row
		measure := th.R.Fg2
		if i == 0 {
			measure = th.R.Fg
		}
		percent, percentDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			return line(gtx, th, th.T.Mono, th.R.Fg3, Compact(r.Share*100)+"%")
		})
		place(gtx, image.Pt(width-percentDims.Size.X, at+(text-percentDims.Size.Y)/2), percent)
		value, valueDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			return line(gtx, th, th.T.Mono, th.R.Fg, r.Value)
		})
		valueEnd := width - share
		place(gtx, image.Pt(valueEnd-valueDims.Size.X, at+(text-valueDims.Size.Y)/2), value)
		label, _ := record(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = max(0, valueEnd-valueDims.Size.X-gtx.Dp(th.Sp.S3))
			return line(gtx, th, th.T.Body, th.R.Fg, r.Label)
		})
		place(gtx, image.Pt(0, at), label)

		track := image.Rect(0, at+text+gtx.Dp(th.Sp.S1), width, at+text+gtx.Dp(th.Sp.S1)+bar)
		kit.Fill(gtx, th, track, 1, th.R.Line())
		measured := track
		measured.Max.X = int(float64(width)*min(max(r.Share, 0), 1)*float64(grown) + .5)
		if measured.Dx() > 0 {
			kit.Fill(gtx, th, measured, 1, measure)
		}
		at += row
	}
	return layout.Dimensions{Size: image.Pt(width, max(0, at-gtx.Dp(th.Sp.S3)))}
}

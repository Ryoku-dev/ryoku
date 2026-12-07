package overview

import (
	"fmt"
	"image"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op/clip"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/app/internal/oni/widgets"
)

// ranked is one row of a ranking as it is printed.
type ranked struct {
	key string
	// label is the name to show and mono sets it as an identifier.
	label string
	mono  bool
	// tokens is the row's count and part its share of the range, 0 to 1.
	tokens int64
	part   float64
}

// ranking lists who moved the range's tokens: a name, its count, its share
// and a bar measured against the whole. When the reading changes each bar
// travels to its new length; a name that is new grows from nothing.
type ranking struct {
	bars map[string]*anim.Tween
}

// rankingRow is one row's height in dp.
const rankingRow = 38

func (r *ranking) layout(gtx layout.Context, th *theme.Theme, rows []ranked) layout.Dimensions {
	width := gtx.Constraints.Max.X
	if r.bars == nil {
		r.bars = map[string]*anim.Tween{}
	}
	live := make(map[string]bool, len(rows))
	text := gtx.Sp(th.T.Label.Line)
	bar := max(2, gtx.Dp(3))
	height := gtx.Dp(rankingRow)
	shareWidth := gtx.Dp(44)
	at := 0
	for i, row := range rows {
		live[row.key] = true
		tween := r.bars[row.key]
		if tween == nil {
			tween = &anim.Tween{}
			tween.Set(gtx, 0)
			r.bars[row.key] = tween
		}
		tween.Duration, tween.Ease = th.Motion.CountUp, anim.EaseChisel
		tween.Set(gtx, float32(row.part))
		grown := tween.Value(gtx)

		// every name is in the text ink: the bar carries the rank, and a dimmer name reads as a hovered row
		ink := th.R.Fg
		// the leading share carries the accent; the rest follow in its lower tone
		measure := ramp(th, th.Planes().Pane).rim
		if i == 0 {
			measure = accent(th)
		}
		percentText := fmt.Sprintf("%.0f%%", row.part*100)
		if row.part > 0 && row.part < .01 {
			percentText = "<1%"
		}
		share, shareDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			return line(gtx, th, th.T.Mono, th.R.Fg3, percentText)
		})
		place(gtx, image.Pt(width-shareDims.Size.X, at+(text-shareDims.Size.Y)/2), share)
		count, countDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			return line(gtx, th, th.T.Mono, th.R.Fg, widgets.Compact(float64(row.tokens)))
		})
		countEnd := width - shareWidth
		place(gtx, image.Pt(countEnd-countDims.Size.X, at+(text-countDims.Size.Y)/2), count)
		style := th.T.Label
		if row.mono {
			style = mono(th, 11)
		}
		name, nameDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = max(0, countEnd-countDims.Size.X-gtx.Dp(th.Sp.S3))
			return line(gtx, th, style, ink, row.label)
		})
		place(gtx, image.Pt(0, at+(text-nameDims.Size.Y)/2), name)

		track := image.Rect(0, at+text+gtx.Dp(th.Sp.S1)+gtx.Dp(2), width, at+text+gtx.Dp(th.Sp.S1)+gtx.Dp(2)+bar)
		kit.Fill(gtx, th, track, 1, th.R.Line())
		measured := track
		measured.Max.X = int(float32(width)*min(max(grown, 0), 1) + .5)
		if measured.Dx() > 0 {
			kit.FillBlade(gtx, th, measured, measure)
		}
		area := clip.Rect(image.Rect(0, at, width, at+height)).Push(gtx.Ops)
		semantic.LabelOp(row.label).Add(gtx.Ops)
		semantic.DescriptionOp(widgets.Compact(float64(row.tokens)) + ", " + percentText).Add(gtx.Ops)
		area.Pop()
		at += height
	}
	for key := range r.bars {
		if !live[key] {
			delete(r.bars, key)
		}
	}
	return layout.Dimensions{Size: image.Pt(width, max(0, at-gtx.Dp(th.Sp.S3)))}
}

package kit

import (
	"image"
	"math"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// Skeleton is a loading placeholder, still in Lithic and breathing elsewhere. Inactive skeletons occupy no space.
type Skeleton struct {
	Active bool
	Rows   int
}

// Layout draws tablet placeholders.
func (skeleton Skeleton) Layout(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	if !skeleton.Active || skeleton.Rows <= 0 {
		return layout.Dimensions{}
	}
	rowHeight := max(1, gtx.Dp(th.RowHeight()))
	gap := dp(gtx, th.Spec().Size.RowListGap)
	total := skeleton.Rows*rowHeight + max(0, skeleton.Rows-1)*gap
	size := gtx.Constraints.Constrain(image.Pt(gtx.Constraints.Max.X, total))
	viewport := clip.Rect(image.Rectangle{Max: size}).Push(gtx.Ops)
	barHeight := max(1, dp(gtx, th.Spec().Size.SkeletonBarHeight))
	barGap := dp(gtx, th.Spec().Size.SkeletonBarGap)
	inset := dp(gtx, th.Spec().Size.SkeletonInset)
	available := max(0, size.X-2*inset)
	plane, bone := th.R.Stone2, th.R.Stone3
	card, bar := corners{}, corners{}
	if th.Spec().Look.Layer {
		fill := th.R.Paint(th.Spec().Paint.Card)
		plane = shown(gtx, th, fill)
		// nothing is hatched here, so the bars breathe while they wait
		share := float32(1)
		if !anim.Reduced() && th.Motion.Sweep > 0 {
			const step = 80 * time.Millisecond
			tick := gtx.Now.Truncate(step)
			gtx.Execute(op.InvalidateCmd{At: tick.Add(step)})
			phase := anim.EaseChisel(loopAt(tick, th.Motion.Sweep))
			share = .5 + .5*float32(math.Abs(1-2*float64(phase)))
		}
		bone = shownAt(within(gtx, th, fill, false), th, palette.WithAlpha(th.R.Fg, .1), share)
		card = cardCorners(gtx, th, image.Rect(0, 0, size.X, rowHeight))
		bar = even(partCorner(gtx, th, th.Spec().Corner.Progress, image.Rect(0, 0, size.X, barHeight)))
	}
	for index := range skeleton.Rows {
		y := index * (rowHeight + gap)
		fillPart(gtx, th, image.Rect(0, y, size.X, y+rowHeight), card, plane)
		barsHeight := 2*barHeight + barGap
		barY := y + max(0, (rowHeight-barsHeight)/2)
		long := int(float32(available) * float32(th.Spec().Size.SkeletonBarLongFraction))
		short := int(float32(available) * float32(th.Spec().Size.SkeletonBarShortFraction))
		fillPart(gtx, th, image.Rect(inset, barY, inset+long, barY+barHeight), bar, bone)
		fillPart(gtx, th, image.Rect(inset, barY+barHeight+barGap, inset+short, barY+2*barHeight+barGap), bar, bone)
	}
	viewport.Pop()
	return layout.Dimensions{Size: size}
}

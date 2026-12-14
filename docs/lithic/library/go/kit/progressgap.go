package kit

import (
	"image"
	"image/color"
	"time"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// Material's progress leaves a gap between what is done and what is not, and marks where it
// ends. With no end known, two bars chase each other through the track.

const gapLoop = 1750 * time.Millisecond

var gapCurve = [4]float32{.3, 0, .8, .15}

// progressRun paints the stretch of a progress line from one x to another, with the part's ends.
func progressRun(gtx layout.Context, th *theme.Theme, from, to float32, height int, ink color.NRGBA) {
	if to-from < .5 {
		return
	}
	corner := partCorner(gtx, th, th.Spec().Corner.Progress, image.Rect(0, 0, int(to-from+.5), height))
	fillRound(gtx, from, 0, to, float32(height), corner, ink)
}

func (progress BladeProgress) layoutGap(gtx layout.Context, th *theme.Theme, size image.Point, value float64) {
	spec := th.Spec()
	gap, stop := spec.Size.ProgressGap*pxPerDp(gtx), spec.Size.ProgressStop*pxPerDp(gtx)
	ink, rest := shown(gtx, th, th.R.Paint(spec.Paint.Progress)), shown(gtx, th, th.R.Paint(spec.Paint.ProgressRest))
	ink, rest = disabledInk(gtx, th, ink), disabledInk(gtx, th, rest)
	width, height := float32(size.X), size.Y
	// the rest starts a gap past whatever is before it, or at the edge with nothing there
	after := func(x float32) float32 {
		if x <= 0 {
			return 0
		}
		return x + gap
	}
	if progress.Fraction >= 0 {
		done := width * float32(value)
		progressRun(gtx, th, after(done), width, height, rest)
		progressRun(gtx, th, 0, done, height, ink)
		if done < width-stop {
			progressRun(gtx, th, width-stop, width, height, disabledInk(gtx, th, shown(gtx, th, th.R.Paint(spec.Paint.ProgressStop))))
		}
		return
	}
	var clock time.Duration
	if progress.Active && !anim.Reduced() {
		clock = time.Duration(workTick(gtx, smoothTick).UnixNano() % int64(gapLoop))
	}
	at := func(start, span time.Duration) float32 {
		return width * anim.Bezier(gapCurve, min(max(float32(clock-start*time.Millisecond)/float32(span*time.Millisecond), 0), 1))
	}
	head, tail, head2, tail2 := at(0, 1000), at(250, 1000), at(650, 850), at(900, 850)
	progressRun(gtx, th, after(head), width, height, rest)
	progressRun(gtx, th, after(head2), tail-gap, height, rest)
	if head2 > 0 {
		progressRun(gtx, th, 0, tail2-gap, height, rest)
	}
	progressRun(gtx, th, tail, head, height, ink)
	progressRun(gtx, th, tail2, head2, height, ink)
}

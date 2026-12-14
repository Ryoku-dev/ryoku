package kit

import (
	"image"
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/spatial"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
)

// BladeProgress is determinate at a nonnegative fraction and indeterminate
// below zero. A sel blade runs on a field blade track chamfered at both ends;
// Material leaves a gap after it (progressgap.go), the other round styles fill a
// round bar. Indeterminate work moves through the track while Active.
type BladeProgress struct {
	Fraction float64
	Active   bool
	// Motion, kept by the host beside the progress, lets the blade ease to
	// each new value while its front shoulders flex once; without it a new
	// value lands still.
	Motion *BladeMotion
}

// BladeMotion is where a BladeProgress's blade stands between frames.
type BladeMotion struct {
	from, to float64
	start    time.Time
	placed   bool
}

// step moves toward target and returns the blade's value and flex at gtx.Now;
// a reset to 0 lands at once and the blade never passes its value
func (motion *BladeMotion) step(gtx layout.Context, target float64) (value, flex float64) {
	if !motion.placed || anim.Reduced() || target == 0 {
		motion.from, motion.to, motion.start, motion.placed = target, target, time.Time{}, true
	}
	if target != motion.to {
		shown, _ := motion.at(gtx)
		motion.from, motion.to, motion.start = shown, target, gtx.Now
	}
	value, flex = motion.at(gtx)
	if !motion.start.IsZero() {
		gtx.Execute(op.InvalidateCmd{})
	}
	return value, flex
}

func (motion *BladeMotion) at(gtx layout.Context) (value, flex float64) {
	if motion.start.IsZero() {
		return motion.to, 0
	}
	t := float64(gtx.Now.Sub(motion.start)) / float64(tokens.MotionBladeFlex)
	if t >= 1 {
		motion.from, motion.start = motion.to, time.Time{}
		return motion.to, 0
	}
	return spatial.BladeAt(motion.from, motion.to, math.Max(t, 0))
}

// Layout draws job progress and requests frames only while the blade moves or
// the sweep is active.
func (progress BladeProgress) Layout(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	height := max(1, dp(gtx, th.Spec().Size.BladeTrack))
	size := gtx.Constraints.Constrain(image.Pt(gtx.Constraints.Max.X, height))
	if size.X <= 0 || size.Y <= 0 {
		return layout.Dimensions{Size: size}
	}
	round := th.Spec().Round
	w, h := float64(size.X), float64(size.Y)
	target := min(max(progress.Fraction, 0), 1)
	value, flex := target, 0.0
	if progress.Motion != nil && progress.Fraction >= 0 {
		value, flex = progress.Motion.step(gtx, target)
	}
	if th.Spec().Look.Progress == "gap" {
		progress.layoutGap(gtx, th, size, value)
		return layout.Dimensions{Size: size}
	}
	// only Lithic's blade has shoulders to flex
	rest, ink := th.R.Field, th.R.Sel
	if th.Spec().Look.Layer {
		flex = 0
		rest, ink = shown(gtx, th, th.R.Paint(th.Spec().Paint.ProgressRest)), shown(gtx, th, th.R.Paint(th.Spec().Paint.Progress))
	}
	rest, ink = disabledInk(gtx, th, rest), disabledInk(gtx, th, ink)
	// the sweep enters and leaves through the track's ends
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	defer area.Pop()
	fillSpatial(gtx.Ops, spatial.Blade(w, h, 0, round), f32.Point{}, rest)
	if progress.Fraction < 0 {
		segment := w * tokens.SizeBladeIndeterminateFraction
		x := (w - segment) / 2
		if progress.Active && !anim.Reduced() && th.Motion.Sweep > 0 {
			// align every sweep to one low-rate clock instead of waking each display frame
			tick := workTick(gtx, slowTick)
			phase := float64(tick.UnixNano()%int64(th.Motion.Sweep)) / float64(th.Motion.Sweep)
			x = (w+segment)*phase - segment
		}
		fillSpatial(gtx.Ops, spatial.Blade(segment, h, 0, round), f32.Pt(float32(x), 0), ink)
		return layout.Dimensions{Size: size}
	}
	if shown := w * value; shown >= 0.5 {
		fillSpatial(gtx.Ops, spatial.Blade(shown, h, flex, round), f32.Point{}, ink)
	}
	return layout.Dimensions{Size: size}
}

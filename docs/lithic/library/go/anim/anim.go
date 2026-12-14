// Package anim provides Lithic motion that requests frames only while moving.
package anim

import (
	"math"
	"sync/atomic"
	"time"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
)

var reduce atomic.Bool

// SetReduce turns every animation into an instant state change.
func SetReduce(enabled bool) { reduce.Store(enabled) }

// Reduced reports whether reduced motion is active.
func Reduced() bool { return reduce.Load() }

// Spring moves toward its target at mass 1. Damping and Stiffness are a style's own numbers;
// without a stiffness it is critically damped at Omega.
type Spring struct {
	Omega     float32
	Damping   float32
	Stiffness float32
	// Rest is the distance that no longer shows: half a pixel, or 0.002 of a share.
	Rest   float32
	pos    float32
	vel    float32
	target float32
	last   time.Time
	init   bool
}

// Set changes the target, placing an uninitialized spring there directly.
func (spring *Spring) Set(target float32) {
	if !spring.init {
		spring.pos, spring.target, spring.init = target, target, true
		return
	}
	spring.target = target
}

// Snap jumps to value and settles.
func (spring *Spring) Snap(value float32) {
	spring.pos, spring.target, spring.vel, spring.init = value, value, 0, true
}

// Target returns the current target.
func (spring *Spring) Target() float32 { return spring.target }

// constants returns the damping ratio and the stiffness the spring runs on.
func (spring *Spring) constants() (damping, stiffness float64) {
	if spring.Stiffness > 0 {
		return float64(spring.Damping), float64(spring.Stiffness)
	}
	omega := float64(spring.Omega)
	if omega <= 0 {
		omega = 18
	}
	return 1, omega * omega
}

// Moving reports whether position or velocity is outside the rest threshold.
func (spring *Spring) Moving() bool {
	rest := float64(spring.Rest)
	if rest <= 0 {
		rest = 0.001
	}
	_, stiffness := spring.constants()
	return math.Abs(float64(spring.pos-spring.target)) >= rest || math.Abs(float64(spring.vel)) >= rest*math.Sqrt(stiffness)
}

// Value advances the spring to gtx.Now. A spring at rest forgets the time, so the next move
// starts on its own first frame and not at the end of the idle time.
func (spring *Spring) Value(gtx layout.Context) float32 {
	if !spring.init {
		return spring.target
	}
	if !Reduced() && !spring.last.IsZero() {
		damping, stiffness := spring.constants()
		position, velocity := Step(float64(spring.pos), float64(spring.vel), float64(spring.target),
			damping, stiffness, gtx.Now.Sub(spring.last).Seconds())
		spring.pos, spring.vel = float32(position), float32(velocity)
	}
	if Reduced() || !spring.Moving() {
		spring.pos, spring.vel, spring.last = spring.target, 0, time.Time{}
		return spring.pos
	}
	spring.last = gtx.Now
	gtx.Execute(op.InvalidateCmd{})
	return spring.pos
}

// Step is one exact step of a damped spring at mass 1: position, speed, target, damping
// ratio, stiffness and seconds in, position and speed out. Any frame length gives the same
// path (docs/material/motion.md, "The maths").
func Step(x, v, target, damping, stiffness, seconds float64) (position, velocity float64) {
	w, e := math.Sqrt(stiffness), x-target
	if damping >= 1 {
		b, d := v+w*e, math.Exp(-w*seconds)
		return target + (e+b*seconds)*d, (b - w*(e+b*seconds)) * d
	}
	s, q := damping*w, w*math.Sqrt(1-damping*damping)
	b := (v + s*e) / q
	d, c, n := math.Exp(-s*seconds), math.Cos(q*seconds), math.Sin(q*seconds)
	return target + d*(e*c+b*n), d * ((b*q-s*e)*c - (e*q+s*b)*n)
}

// Tween moves between two values over a fixed duration.
type Tween struct {
	Duration time.Duration
	// Ease wins over Curve, a style's cubic curve; without either it runs on the chisel curve.
	Ease  func(float32) float32
	Curve [4]float32
	from  float32
	to    float32
	start time.Time
	init  bool
}

// Set starts a run from the current value to value.
func (tween *Tween) Set(gtx layout.Context, value float32) {
	if !tween.init {
		tween.from, tween.to, tween.init = value, value, true
		return
	}
	if value == tween.to {
		return
	}
	tween.from, tween.to, tween.start = tween.Value(gtx), value, gtx.Now
}

// Value returns the current value and requests another frame while moving.
func (tween *Tween) Value(gtx layout.Context) float32 {
	if !tween.init || Reduced() || tween.Duration <= 0 || tween.start.IsZero() {
		return tween.to
	}
	progress := float32(gtx.Now.Sub(tween.start)) / float32(tween.Duration)
	if progress >= 1 {
		return tween.to
	}
	progress = max(progress, 0)
	gtx.Execute(op.InvalidateCmd{})
	eased := float32(0)
	switch {
	case tween.Ease != nil:
		eased = tween.Ease(progress)
	case tween.Curve != [4]float32{}:
		eased = Bezier(tween.Curve, progress)
	default:
		eased = EaseChisel(progress)
	}
	return tween.from + (tween.to-tween.from)*eased
}

// Moving reports whether the run Set started is still on its way.
func (tween *Tween) Moving(gtx layout.Context) bool {
	return !Reduced() && tween.from != tween.to && gtx.Now.Sub(tween.start) < tween.Duration
}

// Phase returns a looping zero-to-one phase and requests another frame.
func Phase(gtx layout.Context, period time.Duration) float32 {
	if Reduced() || period <= 0 {
		return 0
	}
	gtx.Execute(op.InvalidateCmd{})
	return float32(gtx.Now.UnixNano()%int64(period)) / float32(period)
}

// EaseChisel evaluates cubic-bezier(.2, 0, 0, 1).
func EaseChisel(progress float32) float32 { return Bezier(tokens.MotionCurve, progress) }

// Bezier evaluates a CSS cubic curve at progress. A style's curve may pass 1 on its way.
func Bezier(curve [4]float32, progress float32) float32 {
	if progress <= 0 {
		return 0
	}
	if progress >= 1 {
		return 1
	}
	bezier := func(value, first, second float32) float32 {
		inverse := 1 - value
		return 3*inverse*inverse*value*first + 3*inverse*value*value*second + value*value*value
	}
	low, high := float32(0), float32(1)
	for range 24 {
		middle := (low + high) / 2
		if bezier(middle, curve[0], curve[2]) < progress {
			low = middle
		} else {
			high = middle
		}
	}
	return bezier((low+high)/2, curve[1], curve[3])
}

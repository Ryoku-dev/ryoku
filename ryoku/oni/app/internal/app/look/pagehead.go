package look

import (
	"image"
	"math"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
)

const revealRise unit.Dp = 8

type Spec struct {
	Label, Value string
	Lit          bool
}

func SpecStrip(gtx layout.Context, th *Theme, specs []Spec) layout.Dimensions {
	return layout.Dimensions{}
}

// Reveal is a page's entrance as the Hub plays it: its first five groups
// each fade in and settle from 8 dp below, 40 ms after the group before, once.
// A refresh moves nothing until Reset; under reduced motion nothing plays.
type Reveal struct {
	groups [anim.RevealGroups]anim.Reveal
}

// Reset arms the groups again, for a page that has just opened.
func (r *Reveal) Reset() { r.groups = [anim.RevealGroups]anim.Reveal{} }

// Group lays w out as the page's group at order, 0 for the first, and rises
// it in on its turn; later groups stand.
func (r *Reveal) Group(gtx layout.Context, th *Theme, order int, w layout.Widget) layout.Dimensions {
	if order < 0 || order >= len(r.groups) {
		return w(gtx)
	}
	group := &r.groups[order]
	group.Order = order
	if group.Done() {
		return w(gtx)
	}
	opacity, offset := group.Step(gtx, th.Motion.Navigate, th.Motion.RevealStagger, float32(gtx.Dp(revealRise)))
	if opacity >= 1 && offset == 0 {
		return w(gtx)
	}
	// drawn even at nothing, so the group's handlers are in the frame while it arrives
	fade := paint.PushOpacity(gtx.Ops, opacity)
	rise := op.Offset(image.Pt(0, int(offset+.5))).Push(gtx.Ops)
	dimensions := w(gtx)
	rise.Pop()
	fade.Pop()
	return dimensions
}

// CountUp runs a board's figure up to its value when it first shows and from
// the old value to a new one after, over th.Motion.CountUp; under reduced
// motion the figure is simply there.
type CountUp struct {
	ready    bool
	from, to int
	start    time.Time
}

func (c *CountUp) Value(gtx layout.Context, th *Theme, target int) int {
	duration := th.Motion.CountUp
	if anim.Reduced() || duration <= 0 || gtx.Now.IsZero() {
		c.ready, c.from, c.to = true, target, target
		return target
	}
	if !c.ready || target != c.to {
		from := 0
		if c.ready {
			from = c.at(gtx.Now, duration)
		}
		c.ready, c.from, c.to, c.start = true, from, target, gtx.Now
	}
	value := c.at(gtx.Now, duration)
	if value != c.to {
		gtx.Execute(op.InvalidateCmd{})
	}
	return value
}

func (c *CountUp) at(now time.Time, duration time.Duration) int {
	elapsed := now.Sub(c.start)
	if elapsed >= duration {
		return c.to
	}
	progress := anim.EaseOutCubic(float32(elapsed) / float32(duration))
	return c.from + int(math.Round(float64(float32(c.to-c.from)*progress)))
}

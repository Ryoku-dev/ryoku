package widgets

import (
	"image"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// StatePlaque states one fact about the system: what it is and how it
// stands. When the value changes it is lit once and settles; at rest it is
// still.
type StatePlaque struct {
	Icon  *widget.Icon
	Label string
	Value string
	// Tone marks the plaque's corner; Idle marks nothing.
	Tone palette.Tone

	last  string
	seen  bool
	flash anim.Tween
}

// Layout draws the plaque as wide as it is allowed and 68 high.
func (p *StatePlaque) Layout(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(68))
	bounds := image.Rectangle{Max: size}
	cut := gtx.Dp(th.Cut.Mid)
	kit.SlabSurface(gtx, th, bounds, cut, th.R.Slab)

	p.flash.Duration, p.flash.Ease = 3*th.Motion.Move, anim.EaseChisel
	if !p.seen {
		p.flash.Set(gtx, 0)
		p.seen, p.last = true, p.Value
	}
	if p.Value != p.last {
		// lit at once, then it fades: the change is the news, not the arrival
		p.flash = anim.Tween{Duration: 3 * th.Motion.Move, Ease: anim.EaseChisel}
		p.flash.Set(gtx, 1)
		p.flash.Set(gtx, 0)
		p.last = p.Value
	}
	if lit := p.flash.Value(gtx); lit > 0 {
		kit.Fill(gtx, th, bounds, cut, palette.WithAlpha(th.R.Select(), lit))
	}
	kit.ToneMark(gtx, th, bounds, p.Tone)

	pad := gtx.Dp(th.Sp.S3)
	at := image.Pt(pad, pad)
	if p.Icon != nil {
		side := gtx.Dp(16)
		icon := gtx
		icon.Constraints = layout.Exact(image.Pt(side, side))
		call, _ := record(icon, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(side, side))
			return p.Icon.Layout(gtx, th.R.Fg2)
		})
		place(gtx, at, call)
		at.X += side + gtx.Dp(6)
	}
	label, labelDims := record(gtx, kit.SpacedCaps(th, th.T.MonoSm, th.R.Fg2, 1.2, p.Label))
	place(gtx, image.Pt(at.X, pad+(gtx.Dp(16)-labelDims.Size.Y)/2), label)
	value, _ := record(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = max(0, size.X-2*pad)
		return line(gtx, th, valueStyle(th, 15), th.R.Fg, p.Value)
	})
	place(gtx, image.Pt(pad, pad+gtx.Dp(16)+gtx.Dp(th.Sp.S2)), value)

	area := clip.Rect(bounds).Push(gtx.Ops)
	semantic.LabelOp(p.Label).Add(gtx.Ops)
	semantic.DescriptionOp(p.Value).Add(gtx.Ops)
	area.Pop()
	return layout.Dimensions{Size: size}
}

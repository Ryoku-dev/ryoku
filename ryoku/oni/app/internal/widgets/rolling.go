package widgets

import (
	"image/color"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// Rolling is a number that counts to its value: up from nothing the first
// time it is shown, and from where it stood after each change.
type Rolling struct {
	Value float64
	// Format writes the number; nil means Compact.
	Format func(float64) string
	// Style is the text style; the zero style is the value face at 21.
	Style theme.TextStyle
	// Ink is the text colour; zero means fg.
	Ink color.NRGBA

	count anim.Tween
	shown bool
}

// Layout draws the number at its current count.
func (r *Rolling) Layout(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	format, style, ink := r.Format, r.Style, r.Ink
	if format == nil {
		format = Compact
	}
	if style.Size == 0 {
		style = valueStyle(th, 21)
	}
	if ink == (color.NRGBA{}) {
		ink = th.R.Fg
	}
	r.count.Duration, r.count.Ease = th.Motion.CountUp, anim.EaseChisel
	if !r.shown {
		r.count.Set(gtx, 0)
		r.shown = true
	}
	target := float32(r.Value)
	r.count.Set(gtx, target)
	shown := r.Value
	// a settled count shows the value itself, not its float32 shadow
	if now := r.count.Value(gtx); now != target {
		shown = float64(now)
	}
	return line(gtx, th, style, ink, format(shown))
}

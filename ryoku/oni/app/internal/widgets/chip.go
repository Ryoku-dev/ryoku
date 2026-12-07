package widgets

import (
	"image"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// Chip is a word on a small plate: a kind, a state, a tag. It is not a
// control. A tone dyes it with that tone's mineral; Idle is plain.
type Chip struct {
	Text string
	Tone palette.Tone
}

// Layout draws the chip at its own width, 22 high.
func (c Chip) Layout(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	height, pad := gtx.Dp(22), gtx.Dp(th.Sp.S2)
	ink := th.R.Fg2
	if c.Tone != palette.Idle {
		ink = th.R.Stone(c.Tone)
	}
	text, dims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		return line(gtx, th, th.T.Group, ink, c.Text)
	})
	size := image.Pt(dims.Size.X+2*pad, height)
	bounds := image.Rectangle{Max: size}
	cut := gtx.Dp(th.Cut.Token)
	if c.Tone == palette.Idle {
		kit.Fill(gtx, th, bounds, cut, th.R.Field)
		kit.Stroke(gtx, th, bounds, cut, max(1, gtx.Dp(1)), th.R.Vein)
	} else {
		kit.Fill(gtx, th, bounds, cut, th.R.MineralField(c.Tone))
	}
	place(gtx, image.Pt(pad, (height-dims.Size.Y)/2), text)
	return layout.Dimensions{Size: size}
}

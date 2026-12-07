package helper

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// listRow is one line of a list: a title over a detail at the left and its
// controls at the right edge, a hairline above it when it is not the first.
// In a narrow width the controls go under the text, so nothing is cut.
func listRow(gtx layout.Context, th *theme.Theme, first bool, title, detail layout.Widget, controls ...layout.Widget) layout.Dimensions {
	width := gtx.Constraints.Max.X
	pad := gtx.Dp(th.Sp.S3)
	between := gtx.Dp(th.Sp.S2)
	least := gtx.Dp(52)

	type piece struct {
		call op.CallOp
		size image.Point
	}
	var pieces []piece
	total := 0
	for _, control := range controls {
		if control == nil {
			continue
		}
		call, dims := record(gtx, control)
		pieces = append(pieces, piece{call, dims.Size})
		total += dims.Size.X + between
	}
	if len(pieces) > 0 {
		total -= between
	}
	stacked := len(pieces) > 0 && (total > width*2/5 || width < gtx.Dp(460))
	textWidth := width
	if len(pieces) > 0 && !stacked {
		textWidth = max(0, width-total-pad)
	}
	text, textDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = textWidth
		if detail == nil {
			return column(gtx, title)
		}
		return column(gtx, title, gap(th.Sp.S1), detail)
	})
	y := 0
	if !first {
		fill(gtx, image.Rect(0, 0, width, max(1, gtx.Dp(1))), th.R.Vein)
	}
	height := max(least, textDims.Size.Y+2*gtx.Dp(th.Sp.S3))
	if stacked {
		height = textDims.Size.Y + 2*gtx.Dp(th.Sp.S3)
		controlsHeight := 0
		for _, p := range pieces {
			controlsHeight = max(controlsHeight, p.size.Y)
		}
		place(gtx, image.Pt(0, gtx.Dp(th.Sp.S3)), text)
		x := 0
		y = height - gtx.Dp(th.Sp.S1)
		for _, p := range pieces {
			place(gtx, image.Pt(x, y), p.call)
			x += p.size.X + between
		}
		return layout.Dimensions{Size: image.Pt(width, y+controlsHeight+gtx.Dp(th.Sp.S3))}
	}
	place(gtx, image.Pt(0, (height-textDims.Size.Y)/2), text)
	x := width
	for index := len(pieces) - 1; index >= 0; index-- {
		p := pieces[index]
		x -= p.size.X
		place(gtx, image.Pt(x, (height-p.size.Y)/2), p.call)
		x -= between
	}
	return layout.Dimensions{Size: image.Pt(width, height)}
}

// chip is a pin: a small plate with a word, pressed to pin or to unpin.
// It is drawn filled in the tonal plate when pinned.
type chip struct {
	kit.Click
}

// layout draws the pin with its word, named for a screen reader as name.
func (c *chip) layout(gtx layout.Context, th *theme.Theme, word, name string, pinned bool) layout.Dimensions {
	height := gtx.Dp(28)
	label, labelDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		ink := th.R.Fg2
		if pinned {
			ink = th.R.Fg
		}
		return line(th, th.T.Label, ink, word)(gtx)
	})
	icon := pinOff
	if pinned {
		icon = pinOn
	}
	side := gtx.Dp(16)
	size := image.Pt(gtx.Dp(th.Sp.S3)*2+side+gtx.Dp(th.Sp.S1)+labelDims.Size.X, height)
	return c.Click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semanticToggle(gtx, name, pinned)
		bounds := image.Rectangle{Max: size}
		cut := gtx.Dp(th.Cut.Small)
		switch {
		case pinned:
			kit.Fill(gtx, th, bounds, cut, palette.Mix(th.R.Ground, th.R.Sel, .2))
			kit.Stroke(gtx, th, bounds, cut, max(1, gtx.Dp(1)), withAlpha(th.R.Sel, .6))
		default:
			kit.Stroke(gtx, th, bounds, cut, max(1, gtx.Dp(1)), th.R.Vein)
		}
		if c.Hovered() && gtx.Source.Enabled() {
			kit.Fill(gtx, th, bounds, cut, withAlpha(th.R.Fg, .07))
		}
		ink := th.R.Fg2
		if pinned {
			ink = th.R.Fg
		}
		place(gtx, image.Pt(gtx.Dp(th.Sp.S3), (height-side)/2), iconCall(gtx, icon, 16, ink))
		place(gtx, image.Pt(gtx.Dp(th.Sp.S3)+side+gtx.Dp(th.Sp.S1), (height-labelDims.Size.Y)/2), label)
		return layout.Dimensions{Size: size}
	})
}

package knowledge

import (
	"errors"
	"image"
	"image/color"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/wire"
)

// fill paints a square-cornered rectangle: a rule or a hairline. No design
// rounds these.
func fill(gtx layout.Context, bounds image.Rectangle, ink color.NRGBA) {
	if bounds.Empty() || ink.A == 0 {
		return
	}
	paint.FillShape(gtx.Ops, ink, clip.Rect(bounds).Op())
}

// faint is the ink of what is read last: an ordinal, a line number, a
// text's own scaffolding. The third ink alone is too weak for these on a
// light paper, so they are set halfway to the second.
func faint(th *theme.Theme) color.NRGBA {
	return palette.Mix(th.R.Fg3, th.R.Fg2, .5)
}

// line lays out one line of text at its own width, cut short at the width
// it is allowed.
func line(gtx layout.Context, th *theme.Theme, style theme.TextStyle, ink color.NRGBA, value string) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	return kit.Label{Style: style, Color: ink, MaxLines: 1}.Layout(gtx, th, value)
}

// prose lays out text that wraps in the width it is allowed.
func prose(gtx layout.Context, th *theme.Theme, style theme.TextStyle, ink color.NRGBA, value string) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	return kit.Label{Style: style, Color: ink}.Layout(gtx, th, value)
}

// caps lays out one line of small spaced capitals, the label face.
func caps(gtx layout.Context, th *theme.Theme, ink color.NRGBA, value string) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	return kit.LayoutSpacedCaps(gtx, th, th.T.MonoSm, ink, 1.2, value)
}

// record lays a widget out without placing it, so it can be measured first.
func record(gtx layout.Context, w layout.Widget) (op.CallOp, layout.Dimensions) {
	macro := op.Record(gtx.Ops)
	gtx.Constraints.Min = image.Point{}
	dims := w(gtx)
	return macro.Stop(), dims
}

func place(gtx layout.Context, at image.Point, call op.CallOp) {
	offset := op.Offset(at).Push(gtx.Ops)
	call.Add(gtx.Ops)
	offset.Pop()
}

// put measures a widget and places it in one step, returning its size.
func put(gtx layout.Context, at image.Point, w layout.Widget) layout.Dimensions {
	call, dims := record(gtx, w)
	place(gtx, at, call)
	return dims
}

// mono is the value face at a size the type scale does not carry.
func mono(th *theme.Theme, size unit.Sp) theme.TextStyle {
	return theme.TextStyle{Face: th.T.Mono.Face, Size: size, Line: size + 7}
}

// glyph draws a symbol in a square of side pixels.
func glyph(gtx layout.Context, symbol *widget.Icon, side int, ink color.NRGBA) layout.Dimensions {
	gtx.Constraints = layout.Exact(image.Pt(side, side))
	return symbol.Layout(gtx, ink)
}

// named gives an area the name and value a screen reader says for it.
func named(gtx layout.Context, bounds image.Rectangle, label, description string) {
	area := clip.Rect(bounds).Push(gtx.Ops)
	semantic.LabelOp(label).Add(gtx.Ops)
	if description != "" {
		semantic.DescriptionOp(description).Add(gtx.Ops)
	}
	area.Pop()
}

// sections is how many parts the page has; each head says which it is.
const sections = 4

// section is one part of the page under the kit's ruled and numbered head,
// so a part reads here as it does on every other page of the window. n is
// its place in the order the page is read.
func section(gtx layout.Context, th *theme.Theme, title string, n int, parts ...layout.Widget) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return kit.SectionStyle{Title: title, Ruled: true, Mark: kit.Ordinal(n, sections)}.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions {
		return stack(gtx, th.Sp.S3, parts...)
	})
}

// stack lays parts one under another with gap between them and returns the
// whole.
func stack(gtx layout.Context, gap unit.Dp, parts ...layout.Widget) layout.Dimensions {
	width, at := gtx.Constraints.Max.X, 0
	gtx.Constraints.Min = image.Pt(width, 0)
	for _, part := range parts {
		offset := op.Offset(image.Pt(0, at)).Push(gtx.Ops)
		dims := part(gtx)
		offset.Pop()
		if dims.Size.Y > 0 {
			at += dims.Size.Y + gtx.Dp(gap)
		}
	}
	if at > 0 {
		at -= gtx.Dp(gap)
	}
	return layout.Dimensions{Size: image.Pt(width, at)}
}

// sentence is what a failed call says to the reader: the daemon's own
// sentence when it sent one.
func sentence(err error) string {
	var said *wire.Error
	if errors.As(err, &said) && said.Message != "" {
		return said.Message
	}
	return i18n.T("Oni did not answer. Try again in a moment.")
}

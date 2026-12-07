package approvals

import (
	"image"
	"image/color"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// fill paints a square-cornered rectangle: a rule or a hairline, which no
// design rounds.
func fill(gtx layout.Context, bounds image.Rectangle, ink color.NRGBA) {
	if bounds.Empty() || ink.A == 0 {
		return
	}
	paint.FillShape(gtx.Ops, ink, clip.Rect(bounds).Op())
}

// line lays out one line of text at its own width.
func line(gtx layout.Context, th *theme.Theme, style theme.TextStyle, ink color.NRGBA, value string) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	return kit.Label{Style: style, Color: ink, MaxLines: 1}.Layout(gtx, th, value)
}

// prose lays out text that may wrap, as wide as it is allowed.
func prose(gtx layout.Context, th *theme.Theme, style theme.TextStyle, ink color.NRGBA, value string) layout.Dimensions {
	return wrapped(gtx, th, style, ink, 0, value)
}

// wrapped lays out text on up to lines lines, or as many as it needs when
// lines is zero. A label tells a screen reader it is as tall as it is
// allowed to be, and in a scrolling pane that is without end, so the text
// is measured first and then allowed exactly its own height.
func wrapped(gtx layout.Context, th *theme.Theme, style theme.TextStyle, ink color.NRGBA, lines int, value string) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	label := kit.Label{Style: style, Color: ink, MaxLines: lines}
	macro := op.Record(gtx.Ops)
	measured := label.Layout(gtx, th, value)
	macro.Stop()
	gtx.Constraints.Max.Y = measured.Size.Y
	return label.Layout(gtx, th, value)
}

// caps lays out one line of small spaced capitals, the face of a label
// that says what a value is.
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
	return theme.TextStyle{Face: th.T.Mono.Face, Size: size, Line: size + 6}
}

// glyph draws a symbol in a square of side pixels.
func glyph(gtx layout.Context, symbol *widget.Icon, side int, ink color.NRGBA) layout.Dimensions {
	gtx.Constraints = layout.Exact(image.Pt(side, side))
	return symbol.Layout(gtx, ink)
}

// named gives an area the name and the words a screen reader says for it.
func named(gtx layout.Context, bounds image.Rectangle, name, says string) {
	area := clip.Rect(bounds).Push(gtx.Ops)
	semantic.LabelOp(name).Add(gtx.Ops)
	if says != "" {
		semantic.DescriptionOp(says).Add(gtx.Ops)
	}
	area.Pop()
}

// stack lays widgets one under another at the full width, gap apart, and
// skips the ones that draw nothing.
func stack(gtx layout.Context, gap int, parts ...layout.Widget) layout.Dimensions {
	width := gtx.Constraints.Max.X
	y := 0
	for _, part := range parts {
		if part == nil {
			continue
		}
		call, dims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, gtx.Constraints.Max.Y)}
			return part(gtx)
		})
		if dims.Size.Y == 0 {
			continue
		}
		if y > 0 {
			y += gap
		}
		place(gtx, image.Pt(0, y), call)
		y += dims.Size.Y
	}
	return layout.Dimensions{Size: image.Pt(width, y)}
}

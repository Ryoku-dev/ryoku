package activity

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// fill paints a square-cornered rectangle: a rule or the timeline's rail.
// No design rounds these.
func fill(gtx layout.Context, bounds image.Rectangle, ink color.NRGBA) {
	if bounds.Empty() || ink.A == 0 {
		return
	}
	paint.FillShape(gtx.Ops, ink, clip.Rect(bounds).Op())
}

// line lays out one line of text at its own width, cut short when the room
// it is given ends.
func line(gtx layout.Context, th *theme.Theme, style theme.TextStyle, ink color.NRGBA, value string) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	return kit.Label{Style: style, Color: ink, MaxLines: 1}.Layout(gtx, th, value)
}

// clamped lays text out over at most lines lines; a row's second line may
// take a second line of its own before anything is cut.
func clamped(gtx layout.Context, th *theme.Theme, style theme.TextStyle, ink color.NRGBA, value string, lines int) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	return kit.Label{Style: style, Color: ink, MaxLines: lines}.Layout(gtx, th, value)
}

// wrapped lays out text over as many lines as it needs.
func wrapped(gtx layout.Context, th *theme.Theme, style theme.TextStyle, ink color.NRGBA, value string) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	return kit.Label{Style: style, Color: ink}.Layout(gtx, th, value)
}

// caps lays out one line of small spaced capitals, the face of a label.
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

// room lays a widget out in exactly the width it is given, at a point.
func room(gtx layout.Context, at image.Point, width int, w layout.Widget) layout.Dimensions {
	offset := op.Offset(at).Push(gtx.Ops)
	gtx.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, gtx.Constraints.Max.Y)}
	dims := w(gtx)
	offset.Pop()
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

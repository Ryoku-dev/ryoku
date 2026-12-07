package kura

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
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
)

// kuraMark is Kura's sign: the kanji for a storehouse, set in type.
const kuraMark = "蔵"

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

// at lays a widget out at a point in an exact size.
func at(gtx layout.Context, point, size image.Point, w layout.Widget) layout.Dimensions {
	gtx.Constraints = layout.Exact(image.Pt(max(0, size.X), max(0, size.Y)))
	offset := op.Offset(point).Push(gtx.Ops)
	dims := w(gtx)
	offset.Pop()
	return dims
}

func fill(gtx layout.Context, bounds image.Rectangle, ink color.NRGBA) {
	if bounds.Empty() || ink.A == 0 {
		return
	}
	paint.FillShape(gtx.Ops, ink, clip.Rect(bounds).Op())
}

// mono is the face names and values are set in, at a size that stands
// beside body text.
func mono(th *theme.Theme, size unit.Sp) theme.TextStyle {
	return theme.TextStyle{Face: th.T.Mono.Face, Size: size, Line: size + 6}
}

// caps is a small spaced label: what a thing is, over or beside its value.
func caps(th *theme.Theme, text string) layout.Widget {
	return kit.SpacedCaps(th, th.T.MonoSm, th.R.Fg2, 1.2, text)
}

// prose is wrapping text in the reading face.
func prose(th *theme.Theme, style theme.TextStyle, ink color.NRGBA, text string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		return kit.Label{Style: style, Color: ink}.Layout(gtx, th, text)
	}
}

func space(height unit.Dp) layout.FlexChild {
	return layout.Rigid(layout.Spacer{Height: height}.Layout)
}

func gapX(width unit.Dp) layout.FlexChild {
	return layout.Rigid(layout.Spacer{Width: width}.Layout)
}

// stack lays widgets one under another at the full width.
func stack(gtx layout.Context, parts ...layout.Widget) layout.Dimensions {
	children := make([]layout.FlexChild, len(parts))
	for i, part := range parts {
		children[i] = layout.Rigid(part)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// row lays widgets side by side on their middles with the plaque gap.
func row(gtx layout.Context, parts ...layout.Widget) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	children := make([]layout.FlexChild, 0, 2*len(parts))
	for i, part := range parts {
		if i > 0 {
			children = append(children, gapX(tokens.SizePlaqueGap))
		}
		children = append(children, layout.Rigid(part))
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
}

// drawMark is Kura's sign on its cut plate, the one accent of a pane that
// is about the store itself.
func drawMark(gtx layout.Context, th *theme.Theme, side unit.Dp) layout.Dimensions {
	px := gtx.Dp(side)
	bounds := image.Rectangle{Max: image.Pt(px, px)}
	kit.Fill(gtx, th, bounds, int(float32(px)*tokens.SizeBrandCutRatio+.5), th.R.Sel)
	measure := gtx
	measure.Constraints = layout.Constraints{Max: image.Pt(2*px, 2*px)}
	macro := op.Record(gtx.Ops)
	material := op.Record(gtx.Ops)
	paint.ColorOp{Color: th.R.OnSel}.Add(gtx.Ops)
	glyph := unit.Sp(gtx.Metric.PxToSp(px) * .56)
	drawn := widget.Label{MaxLines: 1}.Layout(measure, th.Shaper, th.T.Mono.Face, glyph, kuraMark, material.Stop())
	call := macro.Stop()
	place(gtx, image.Pt((px-drawn.Size.X)/2, (px-drawn.Size.Y)/2), call)
	return layout.Dimensions{Size: bounds.Max}
}

// icon draws a symbol at a size in an ink.
func icon(symbol *widget.Icon, size unit.Dp, ink color.NRGBA) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		px := gtx.Dp(size)
		gtx.Constraints = layout.Exact(image.Pt(px, px))
		return symbol.Layout(gtx, ink)
	}
}

// named gives an area the name a screen reader says for it.
func named(gtx layout.Context, bounds image.Rectangle, label, description string) {
	area := clip.Rect(bounds).Push(gtx.Ops)
	semantic.LabelOp(label).Add(gtx.Ops)
	if description != "" {
		semantic.DescriptionOp(description).Add(gtx.Ops)
	}
	area.Pop()
}

// problem is a failure said next to the control that met it.
func problem(th *theme.Theme, text string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if text == "" {
			return layout.Dimensions{}
		}
		return layout.Inset{Top: th.Sp.S2}.Layout(gtx, prose(th, th.T.Detail, th.R.Jasper, text))
	}
}

// off returns a context whose controls take nothing while busy is true.
func off(gtx layout.Context, busy bool) layout.Context {
	if busy {
		return gtx.Disabled()
	}
	return gtx
}

// hint is the one short line under a form that says what a waiting action
// still needs. Nothing is drawn while there is nothing to say.
func hint(th *theme.Theme, words string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if words == "" {
			return layout.Dimensions{}
		}
		return layout.Inset{Top: th.Sp.S2}.Layout(gtx, prose(th, th.T.Detail, th.R.Fg2, words))
	}
}

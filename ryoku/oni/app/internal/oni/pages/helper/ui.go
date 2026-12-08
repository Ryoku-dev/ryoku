package helper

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
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/app/internal/app/look"
)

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

// at lays a widget out at a point with an exact size.
func at(gtx layout.Context, point, size image.Point, w layout.Widget) layout.Dimensions {
	size.X, size.Y = max(0, size.X), max(0, size.Y)
	gtx.Constraints = layout.Exact(size)
	offset := op.Offset(point).Push(gtx.Ops)
	dims := w(gtx)
	offset.Pop()
	return dims
}

// fill paints a square-cornered rectangle, for hairlines no design rounds.
func fill(gtx layout.Context, bounds image.Rectangle, ink color.NRGBA) {
	if bounds.Empty() || ink.A == 0 {
		return
	}
	paint.FillShape(gtx.Ops, ink, clip.Rect(bounds).Op())
}

// mono is the value face at a size that stands beside body text.
func mono(th *theme.Theme, size unit.Sp) theme.TextStyle {
	return theme.TextStyle{Face: th.T.Mono.Face, Size: size, Line: size + 6}
}

// line is one line of text, cut with an ellipsis when it does not fit.
func line(th *theme.Theme, style theme.TextStyle, ink color.NRGBA, value string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		return kit.Label{Style: style, Color: ink, MaxLines: 1}.Layout(gtx, th, value)
	}
}

// prose is text that wraps in the width it is given and is never cut.
func prose(th *theme.Theme, style theme.TextStyle, ink color.NRGBA, value string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		// a line of prose longer than this is hard to follow back to its start
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(620))
		return kit.Label{Style: style, Color: ink}.Layout(gtx, th, value)
	}
}

// clamped is text that wraps and stops at a number of lines.
func clamped(th *theme.Theme, style theme.TextStyle, ink color.NRGBA, lines int, value string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		return kit.Label{Style: style, Color: ink, MaxLines: lines}.Layout(gtx, th, value)
	}
}

// column stacks parts one under another in the full width it is given. A
// nil part is skipped, so a caller can leave one out with a condition.
func column(gtx layout.Context, parts ...layout.Widget) layout.Dimensions {
	width := gtx.Constraints.Max.X
	y := 0
	for _, part := range parts {
		if part == nil {
			continue
		}
		child := gtx
		child.Constraints = layout.Constraints{Max: image.Pt(width, gtx.Constraints.Max.Y)}
		offset := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		dims := part(child)
		offset.Pop()
		y += dims.Size.Y
	}
	return layout.Dimensions{Size: image.Pt(width, y)}
}

// gap is empty height between two parts of a column.
func gap(height unit.Dp) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(0, gtx.Dp(height))}
	}
}

// beside sets parts on one line at their own widths, centred on its middle,
// and wraps to a new line when the next part would not fit.
func beside(space unit.Dp, parts ...layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		width := gtx.Constraints.Max.X
		between := gtx.Dp(space)
		type piece struct {
			call op.CallOp
			size image.Point
		}
		var rows [][]piece
		var row []piece
		x := 0
		for _, part := range parts {
			if part == nil {
				continue
			}
			call, dims := record(gtx, part)
			if len(row) > 0 && x+between+dims.Size.X > width {
				rows, row, x = append(rows, row), nil, 0
			}
			if len(row) > 0 {
				x += between
			}
			row = append(row, piece{call, dims.Size})
			x += dims.Size.X
		}
		if len(row) > 0 {
			rows = append(rows, row)
		}
		y, widest := 0, 0
		for index, pieces := range rows {
			if index > 0 {
				y += between
			}
			height := 0
			for _, p := range pieces {
				height = max(height, p.size.Y)
			}
			x := 0
			for i, p := range pieces {
				if i > 0 {
					x += between
				}
				place(gtx, image.Pt(x, y+(height-p.size.Y)/2), p.call)
				x += p.size.X
			}
			widest = max(widest, x)
			y += height
		}
		return layout.Dimensions{Size: image.Pt(widest, y)}
	}
}

// fault is a failure said next to the control that caused it.
func fault(th *theme.Theme, text string) layout.Widget {
	if text == "" {
		return nil
	}
	return func(gtx layout.Context) layout.Dimensions {
		return column(gtx, gap(8), prose(th, th.T.Detail, th.R.Jasper, text))
	}
}

// callout is a sentence the reader has to act on, on the tone's own field
// with the tone's sign before it.
func callout(th *theme.Theme, tone palette.Tone, text string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		width := gtx.Constraints.Max.X
		pad := gtx.Dp(th.Sp.S3)
		side := gtx.Dp(18)
		between := gtx.Dp(th.Sp.S2)
		body, dims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = max(0, width-2*pad-side-between)
			return kit.Label{Style: th.T.Detail, Color: th.R.Fg}.Layout(gtx, th, text)
		})
		height := max(dims.Size.Y, side) + 2*pad
		bounds := image.Rect(0, 0, width, height)
		field := th.R.MineralField(tone)
		if tone == palette.Idle {
			// the idle field is the card's own tone; a note on it sits in the card's recess
			field = th.R.Field
		}
		kit.Fill(gtx, th, bounds, gtx.Dp(th.Cut.Small), field)
		ink := th.R.Fg2
		if tone != palette.Idle {
			ink = th.R.Stone(tone)
		}
		rise := max(0, (gtx.Sp(th.T.Detail.Line)-side)/2)
		place(gtx, image.Pt(pad, pad+rise), iconCall(gtx, toneSign(tone), 18, ink))
		place(gtx, image.Pt(pad+side+between, pad), body)
		return layout.Dimensions{Size: bounds.Size()}
	}
}

// toneSign is the sign a callout of a tone opens with.
func toneSign(tone palette.Tone) *widget.Icon {
	switch tone {
	case palette.Alive:
		return look.Icon.Check
	case palette.Failed:
		return look.Icon.Error
	case palette.Attention, palette.Paused:
		return look.Icon.Warning
	}
	return look.Icon.Forward
}

// named gives an area a name and a description for a screen reader.
func named(gtx layout.Context, bounds image.Rectangle, label, description string) {
	area := clip.Rect(bounds).Push(gtx.Ops)
	semantic.LabelOp(label).Add(gtx.Ops)
	if description != "" {
		semantic.DescriptionOp(description).Add(gtx.Ops)
	}
	area.Pop()
}

// glyph draws an icon in a square of side dp.
func glyph(gtx layout.Context, icon *widget.Icon, side unit.Dp, ink color.NRGBA) layout.Dimensions {
	size := gtx.Dp(side)
	gtx.Constraints = layout.Exact(image.Pt(size, size))
	return icon.Layout(gtx, ink)
}

func withAlpha(ink color.NRGBA, alpha float32) color.NRGBA {
	return palette.WithAlpha(ink, min(max(alpha, 0), 1))
}

// submitted reports a Return in a single-line editor.
func submitted(gtx layout.Context, editor *widget.Editor) bool {
	editor.Submit = true
	hit := false
	for {
		event, ok := editor.Update(gtx)
		if !ok {
			return hit
		}
		if _, ok := event.(widget.SubmitEvent); ok {
			hit = true
		}
	}
}

// sentence is an error as the page words it.
func sentence(err error) string { return err.Error() }

// themeT is the kit's theme, as every page of Oni names it.
type themeT = theme.Theme

// iconCall records an icon at a size so it can be placed.
func iconCall(gtx layout.Context, icon *widget.Icon, side int, ink color.NRGBA) op.CallOp {
	call, _ := record(gtx, func(gtx layout.Context) layout.Dimensions {
		size := gtx.Dp(unit.Dp(side))
		gtx.Constraints = layout.Exact(image.Pt(size, size))
		return icon.Layout(gtx, ink)
	})
	return call
}

// semanticButton names a pressable area for a screen reader.
func semanticButton(gtx layout.Context, label string, selected bool) {
	semantic.Button.Add(gtx.Ops)
	semantic.LabelOp(label).Add(gtx.Ops)
	semantic.SelectedOp(selected).Add(gtx.Ops)
}

var checkIcon = kit.Icon(symbols.Check)

var (
	pinOn  = look.Icon.Pinned
	pinOff = look.Icon.Pin
)

// semanticToggle names a pressable area that holds a state.
func semanticToggle(gtx layout.Context, label string, on bool) {
	semantic.Button.Add(gtx.Ops)
	semantic.LabelOp(label).Add(gtx.Ops)
	semantic.SelectedOp(on).Add(gtx.Ops)
	semantic.EnabledOp(gtx.Source.Enabled()).Add(gtx.Ops)
}

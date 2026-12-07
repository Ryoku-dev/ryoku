package widgets

import (
	"image"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// Fact is one labelled value.
type Fact struct {
	Label string
	Value string
	// Mono sets the value in the value face: for names, addresses and counts.
	Mono bool
}

// Facts is a block of labelled values set as a datasheet: small spaced
// capitals for what a thing is, the value beside it, a hairline between
// rows. It is tighter than the kit's settings-sized Facts. A value that does
// not fit one line takes a second and its row grows; the label and the
// value's first line stand on one baseline.
func Facts(th *theme.Theme, facts []Fact) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		width := gtx.Constraints.Max.X
		row := gtx.Dp(34)
		// the value column starts clear of the longest label, and no label takes more than half the block
		labelWidth := gtx.Dp(132)
		labels := make([]op.CallOp, len(facts))
		labelDims := make([]layout.Dimensions, len(facts))
		for i, f := range facts {
			labels[i], labelDims[i] = record(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = width / 2
				return kit.LayoutSpacedCaps(gtx, th, th.T.MonoSm, th.R.Fg2, 1.2, f.Label)
			})
			labelWidth = max(labelWidth, labelDims[i].Size.X+gtx.Dp(th.Sp.S4))
		}
		labelWidth = min(labelWidth, width/2+gtx.Dp(th.Sp.S4))
		at := 0
		for i, f := range facts {
			if i > 0 {
				fill(gtx, image.Rect(0, at, width, at+1), th.R.Line())
			}
			style := th.T.Body
			if f.Mono {
				style = valueStyle(th, 12)
			}
			text := f.Value
			if text == "" {
				text = "-"
			}
			value, valueDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = max(0, width-labelWidth)
				return kit.Label{Style: style, Color: th.R.Fg}.Layout(gtx, th, text)
			})
			height := max(row, valueDims.Size.Y+2*gtx.Dp(th.Sp.S1))
			top := (height - valueDims.Size.Y) / 2
			clipped := clip.Rect(image.Rect(0, at, labelWidth-gtx.Dp(th.Sp.S3), at+height)).Push(gtx.Ops)
			place(gtx, image.Pt(0, at+top+ascent(valueDims)-ascent(labelDims[i])), labels[i])
			clipped.Pop()
			place(gtx, image.Pt(labelWidth, at+top), value)
			area := clip.Rect(image.Rect(0, at, width, at+height)).Push(gtx.Ops)
			semantic.LabelOp(f.Label).Add(gtx.Ops)
			semantic.DescriptionOp(text).Add(gtx.Ops)
			area.Pop()
			at += height
		}
		return layout.Dimensions{Size: image.Pt(width, at)}
	}
}

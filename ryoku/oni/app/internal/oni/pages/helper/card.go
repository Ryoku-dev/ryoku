package helper

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"ryoku/oni/app/internal/oni/widgets"
)

// iconT is an icon as the kit draws it.
type iconT = *widget.Icon

// card lays body on the design's raised card, the one the Models page
// stands its cards on.
func card(th *themeT, body layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		return widgets.RaisedCard(gtx, th, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return body(gtx)
		})
	}
}

// well is a recess inside a card for what is read as data: a path, a
// template.
func well(gtx layout.Context, th *themeT, body layout.Widget) layout.Dimensions {
	pad := layout.Inset{Top: th.Sp.S2, Bottom: th.Sp.S2, Left: th.Sp.S3, Right: th.Sp.S2}
	record := op.Record(gtx.Ops)
	child := gtx
	child.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
	dims := pad.Layout(child, body)
	call := record.Stop()
	widgets.Well(gtx, th, image.Rectangle{Max: dims.Size})
	call.Add(gtx.Ops)
	return dims
}

// headLine is a card's first line: what it is at the left and its controls
// at the right edge. In a narrow width the controls go under it.
func headLine(gtx layout.Context, th *themeT, title layout.Widget, controls ...layout.Widget) layout.Dimensions {
	width := gtx.Constraints.Max.X
	between := gtx.Dp(th.Sp.S2)
	type piece struct {
		call op.CallOp
		size image.Point
	}
	var pieces []piece
	total, tallest := 0, 0
	for _, control := range controls {
		if control == nil {
			continue
		}
		call, dims := record(gtx, control)
		pieces = append(pieces, piece{call, dims.Size})
		total += dims.Size.X + between
		tallest = max(tallest, dims.Size.Y)
	}
	if len(pieces) > 0 {
		total -= between
	}
	stacked := len(pieces) > 0 && total > width/2
	textWidth := width
	if len(pieces) > 0 && !stacked {
		textWidth = max(0, width-total-gtx.Dp(th.Sp.S3))
	}
	text, textDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = textWidth
		return title(gtx)
	})
	if stacked {
		place(gtx, image.Point{}, text)
		y := textDims.Size.Y + gtx.Dp(th.Sp.S2)
		x := 0
		for _, p := range pieces {
			place(gtx, image.Pt(x, y), p.call)
			x += p.size.X + between
		}
		return layout.Dimensions{Size: image.Pt(width, y+tallest)}
	}
	height := max(textDims.Size.Y, tallest)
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

package projects

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
)

func measure(gtx layout.Context, w layout.Widget) (op.CallOp, layout.Dimensions) {
	// a measured part takes the room it needs, never all it is offered
	gtx.Constraints.Min = image.Point{}
	record := op.Record(gtx.Ops)
	dimensions := w(gtx)
	return record.Stop(), dimensions
}

func place(gtx layout.Context, at image.Point, call op.CallOp) {
	offset := op.Offset(at).Push(gtx.Ops)
	call.Add(gtx.Ops)
	offset.Pop()
}

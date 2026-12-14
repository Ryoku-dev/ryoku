package kit

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
)

// lastLook keeps an overlay's content as its last open frame drew it. The overlay fades out with
// that picture: laid out again its parts would turn to their disabled grey first, or answer keys.
type lastLook struct {
	ops  op.Ops
	call op.CallOp
	dims layout.Dimensions
}

func (l *lastLook) layout(gtx layout.Context, open bool, content layout.Widget) (layout.Dimensions, op.CallOp) {
	if open {
		l.ops.Reset()
		gtx.Ops = &l.ops
		record := op.Record(gtx.Ops)
		l.dims = content(gtx)
		l.call = record.Stop()
	}
	return l.dims, l.call
}

// blockInput lays an unseen plane over the picture, whose parts would still take a press.
func blockInput(gtx layout.Context, size image.Point, tag event.Tag) {
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, tag)
	area.Pop()
}

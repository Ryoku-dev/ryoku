package routines

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"ryoku/oni/app/internal/app/look"
)

// the list stands this wide beside the detail; narrower than splitFrom the
// detail takes the pane while an item is open
const (
	listWidth unit.Dp = 384
	listMin   unit.Dp = 300
	splitFrom unit.Dp = 640
)

// listDetail stands the list beside the detail with a vein between them
func listDetail(gtx layout.Context, th *look.Theme, open bool, list, detail layout.Widget) layout.Dimensions {
	size := gtx.Constraints.Max
	gtx.Constraints = layout.Exact(size)
	if size.X < gtx.Dp(splitFrom) {
		if open {
			return detail(gtx)
		}
		return list(gtx)
	}
	width := min(gtx.Dp(listWidth), max(gtx.Dp(listMin), size.X*2/5))
	left := gtx
	left.Constraints = layout.Exact(image.Pt(width, size.Y))
	list(left)
	hair := max(1, gtx.Dp(1))
	look.FillRect(gtx, image.Rect(width, 0, width+hair, size.Y), th.R.Line())
	right := gtx
	right.Constraints = layout.Exact(image.Pt(size.X-width-hair, size.Y))
	offset := op.Offset(image.Pt(width+hair, 0)).Push(gtx.Ops)
	detail(right)
	offset.Pop()
	return layout.Dimensions{Size: size}
}

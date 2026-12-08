package approvals

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/app/internal/oni/widgets"
)

// bleed is the room a pane keeps at its leading edge, in dp, so the focus
// ring of a control that starts at the column's edge is not cut by the
// pane's own clip.
const bleed = 4

// scroller is one pane's scrolling column: its parts one under another,
// with the kit's scroll rail at its trailing edge and the column clear of it.
type scroller struct {
	list widgets.List
	rail kit.ScrollRail
}

// column is how wide the parts are in a pane of the given width.
func (s *scroller) column(gtx layout.Context, th *theme.Theme, width int) int {
	return max(0, width-gtx.Dp(bleed)-gtx.Dp(th.Sp.S4))
}

// layout draws the parts in the pane it is given.
func (s *scroller) layout(gtx layout.Context, th *theme.Theme, parts ...layout.Widget) layout.Dimensions {
	s.list.Axis = layout.Vertical
	size := gtx.Constraints.Max
	lead := gtx.Dp(bleed)
	width := s.column(gtx, th, size.X)
	gtx.Constraints = layout.Exact(size)
	s.list.Layout(gtx, len(parts)+1, func(gtx layout.Context, index int) layout.Dimensions {
		// a blank row at the foot, so the last part ends clear of the pane's edge
		if index == len(parts) {
			return layout.Dimensions{Size: image.Pt(size.X, gtx.Dp(th.Sp.S5))}
		}
		offset := op.Offset(image.Pt(lead, 0)).Push(gtx.Ops)
		gtx.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, gtx.Constraints.Max.Y)}
		dims := parts[index](gtx)
		offset.Pop()
		return layout.Dimensions{Size: image.Pt(size.X, dims.Size.Y)}
	})
	s.rail.Layout(gtx, th, &s.list.List, len(parts)+1)
	return layout.Dimensions{Size: size}
}

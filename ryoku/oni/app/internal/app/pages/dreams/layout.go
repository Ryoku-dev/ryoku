package dreams

import (
	"gioui.org/layout"
	"gioui.org/unit"

	"ryoku/oni/app/internal/app/look"
)

// the widgets of a column one under the other, a nil one left out
func stack(gtx layout.Context, widgets ...layout.Widget) layout.Dimensions {
	children := make([]layout.FlexChild, 0, len(widgets))
	for _, widget := range widgets {
		if widget != nil {
			children = append(children, layout.Rigid(widget))
		}
	}
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func gap(height unit.Dp) layout.Widget {
	return layout.Spacer{Height: height}.Layout
}

// a quiet line said where a part has nothing to show
func quiet(th *look.Theme, value string) layout.Widget {
	return look.Paragraph(th, th.T.Caption, th.R.Fg3, value)
}

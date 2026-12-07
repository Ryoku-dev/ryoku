package teams

import (
	"gioui.org/layout"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
)

// a page's column: centred up to the width a page reads at, inset from the pane like the header's title
const pageWidth = 960

func pageInset(gtx layout.Context, e *env.Env, child layout.Widget) layout.Dimensions {
	th := e.Theme
	return layout.Inset{Top: th.Sp.S4, Bottom: th.Sp.S5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return look.Centred(gtx, e.Class, pageWidth, child)
	})
}

// the widgets of a column one under the other, a nil one left out
func sections(gtx layout.Context, widgets ...layout.Widget) layout.Dimensions {
	children := make([]layout.FlexChild, 0, len(widgets))
	for _, widget := range widgets {
		if widget != nil {
			children = append(children, layout.Rigid(widget))
		}
	}
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// one ruled part of a page; a nil body leaves the part out
func section(th *look.Theme, title string, body layout.Widget) layout.Widget {
	if body == nil {
		return nil
	}
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return look.Section(gtx, th, look.Head{Title: title}, body)
	}
}

// a quiet line said where a section has nothing to show
func quiet(th *look.Theme, value string) layout.Widget {
	return look.Paragraph(th, th.T.Caption, th.R.Fg3, value)
}

package look

import (
	"gioui.org/layout"
	"gioui.org/unit"
)

const ColophonHeight unit.Dp = 0

type Sheet struct{}

func (s *Sheet) Layout(gtx layout.Context, th *Theme, page SheetPage, body layout.Widget) layout.Dimensions {
	body(gtx)
	return layout.Dimensions{Size: gtx.Constraints.Max}
}

func (s *Sheet) Colophon(gtx layout.Context, th *Theme, page SheetPage) layout.Dimensions {
	return layout.Dimensions{}
}

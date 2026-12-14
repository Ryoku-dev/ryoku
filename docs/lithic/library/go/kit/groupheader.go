package kit

import (
	"strconv"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// GroupHeader lays out a populated fleet group title and count.
func GroupHeader(th *theme.Theme, title string, count int) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if count <= 0 {
			return layout.Dimensions{}
		}
		return layout.Inset{
			Top: unit.Dp(th.Spec().Size.GroupHeaderTop), Right: unit.Dp(th.Spec().Size.GroupHeaderRight),
			Bottom: unit.Dp(th.Spec().Size.GroupHeaderBottom), Left: unit.Dp(th.Spec().Size.GroupHeaderLeft),
		}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, Text(th, th.T.Group, th.R.Fg3, title)),
				layout.Rigid(Text(th, th.T.Caption, th.R.Fg3, strconv.Itoa(count))),
			)
		})
	}
}

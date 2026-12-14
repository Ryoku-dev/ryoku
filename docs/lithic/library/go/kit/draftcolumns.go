package kit

import (
	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// DraftColumns lays out a form and its live aside at the canonical breakpoint.
func DraftColumns(gtx layout.Context, th *theme.Theme, form, aside layout.Widget) layout.Dimensions {
	available := gtx.Constraints.Max.X
	column := func(width int, widget layout.Widget) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = width, width
			if widget == nil {
				return layout.Dimensions{Size: gtx.Constraints.Min}
			}
			return widget(gtx)
		}
	}
	formMax := dp(gtx, th.Spec().Size.DraftFormMax)
	if aside == nil {
		return column(min(available, formMax), form)(gtx)
	}
	if available < dp(gtx, th.Spec().Size.DraftWideAt) {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(column(min(available, formMax), form)),
			layout.Rigid(layout.Spacer{Height: th.Sp.S5}.Layout),
			layout.Rigid(column(min(available, dp(gtx, th.Spec().Size.DraftAsideBelow)), aside)),
		)
	}
	gap := gtx.Dp(th.Sp.S5)
	asideWidth := int(float32(available) * float32(th.Spec().Size.DraftAsideFraction))
	asideWidth = max(dp(gtx, th.Spec().Size.DraftAsideMin), min(asideWidth, dp(gtx, th.Spec().Size.DraftAsideMax)))
	formWidth := min(formMax, available-gap-asideWidth)
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
		layout.Rigid(column(formWidth, form)),
		layout.Rigid(layout.Spacer{Width: th.Sp.S5}.Layout),
		layout.Rigid(column(asideWidth, aside)),
	)
}

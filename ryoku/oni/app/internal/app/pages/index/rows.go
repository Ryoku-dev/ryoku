package index

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/look"
)

// folderRow is one indexed folder: flat on the pane, its name over what it
// holds, a mark only while it reads or failed, and its menu at the far end so
// the keyboard reaches it as well as the pointer
type folderRow struct {
	click kit.Click
	hover look.Hover
	press anim.Tween
	more  kit.IconPlaque
}

func (row *folderRow) layout(gtx layout.Context, th *look.Theme, title, facts string, tone palette.Tone, selected bool) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(look.SideRowTall))
	if size.X <= 0 {
		return layout.Dimensions{}
	}
	gtx.Constraints = layout.Exact(size)
	_, hover := row.hover.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions {
		return row.click.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: size} })
	})
	press := look.Transition(gtx, &row.press, row.click.Pressed(), th.Motion.Press, th.Motion.Press)
	bounds := image.Rectangle{Max: size}
	look.RowWash(gtx, th, bounds, hover, press, selected)
	kit.ToneMark(gtx, th.Theme, bounds, tone)
	ink, quiet := look.RowInk(th, selected)

	row.more.Kind, row.more.Small, row.more.Icon, row.more.Description = kit.PlaqueQuiet, true, look.Icon.More, i18n.T("Read again, open or remove")
	free := gtx
	free.Constraints = layout.Constraints{Max: size}
	record := op.Record(gtx.Ops)
	more := row.more.Layout(free, th.Theme)
	call := record.Stop()
	right := size.X - gtx.Dp(th.Sp.S1) - more.Size.X
	offset := op.Offset(image.Pt(right, (size.Y-more.Size.Y)/2)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	offset.Pop()

	left := gtx.Dp(th.Sp.S3)
	text := gtx
	text.Constraints = layout.Constraints{Max: image.Pt(max(0, right-gtx.Dp(th.Sp.S2)-left), size.Y)}
	look.MiddleLeft(text, left, size.Y, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(kit.RawText(th.Theme, th.T.Body, ink, title)),
			layout.Rigid(kit.RawText(th.Theme, th.T.Detail, quiet, facts)),
		)
	})
	return layout.Dimensions{Size: size}
}

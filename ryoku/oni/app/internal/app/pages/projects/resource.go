package projects

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"

	"ryoku/oni/app/internal/app/look"
)

// listRow is one item of a list pane: flat on the pane, 36 high with a title
// alone and 48 with a quiet second line, its state as a mark only when it has
// one and a quiet fact at the far end.
type listRow struct {
	click kit.Click
	hover look.Hover
	press anim.Tween
}

type rowContent struct {
	Title, Detail string
	// Trail is a short fact at the far end, mono and quiet
	Trail     string
	TrailDiff [2]int
	Tone      palette.Tone
}

func (row *listRow) Clicked(gtx layout.Context) bool { return row.click.Clicked(gtx) }

func (row *listRow) Layout(gtx layout.Context, th *look.Theme, content rowContent, selected bool) layout.Dimensions {
	height := look.SideRowHeight
	if content.Detail != "" {
		height = look.SideRowTall
	}
	width := gtx.Constraints.Max.X
	if width <= 0 {
		return layout.Dimensions{}
	}
	size := image.Pt(width, gtx.Dp(height))
	gtx.Constraints = layout.Exact(size)
	_, hover := row.hover.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions {
		return row.click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: size}
		})
	})
	press := look.Transition(gtx, &row.press, row.click.Pressed(), th.Motion.Press, th.Motion.Press)
	bounds := image.Rectangle{Max: size}
	look.RowWash(gtx, th, bounds, hover, press, selected)
	kit.ToneMark(gtx, th.Theme, bounds, content.Tone)
	ink, quiet := look.RowInk(th, selected)
	left, right := gtx.Dp(th.Sp.S3), width-gtx.Dp(th.Sp.S3)
	var trail layout.Widget
	switch {
	case content.TrailDiff[0]+content.TrailDiff[1] > 0:
		trail = look.DiffCount(th, content.TrailDiff[0], content.TrailDiff[1], false)
	case content.Trail != "":
		trail = kit.RawText(th.Theme, th.T.MonoSm, quiet, content.Trail)
	}
	if trail != nil {
		free := gtx
		free.Constraints = layout.Constraints{Max: image.Pt(max(0, (right-left)/2), size.Y)}
		record := op.Record(gtx.Ops)
		dimensions := trail(free)
		call := record.Stop()
		right -= dimensions.Size.X
		offset := op.Offset(image.Pt(right, (size.Y-dimensions.Size.Y)/2)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		offset.Pop()
		right -= gtx.Dp(th.Sp.S3)
	}
	text := gtx
	text.Constraints = layout.Constraints{Max: image.Pt(max(0, right-left), size.Y)}
	look.MiddleLeft(text, left, size.Y, func(gtx layout.Context) layout.Dimensions {
		if content.Detail == "" {
			return kit.RawText(th.Theme, th.T.Body, ink, content.Title)(gtx)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(kit.RawText(th.Theme, th.T.Body, ink, content.Title)),
			layout.Rigid(kit.RawText(th.Theme, th.T.Detail, quiet, content.Detail)),
		)
	})
	return layout.Dimensions{Size: size}
}

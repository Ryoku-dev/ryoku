package look

import (
	"image"
	"strconv"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
)

// Head is the quiet ruled head of a page's part: the title, a vein rule and,
// for a board's group, its count at the far end.
type Head struct {
	Title      string
	Number, Of int
	Count      int
}

var counts = map[int]string{}

func countText(count int) string {
	text, ok := counts[count]
	if !ok {
		text = strconv.Itoa(count)
		counts[count] = text
	}
	return text
}

func (head Head) layout(gtx layout.Context, th *Theme) layout.Dimensions {
	free := gtx
	free.Constraints.Min = image.Point{}
	title := kit.LayoutTracked(free, th.Theme, th.T.Title, th.R.Fg, 0, head.Title)
	if head.Title != "" {
		area := clip.Rect(image.Rectangle{Max: title.Size}).Push(gtx.Ops)
		semantic.LabelOp(head.Title).Add(gtx.Ops)
		area.Pop()
	}
	width := max(gtx.Constraints.Max.X, title.Size.X)
	end := width
	if head.Count > 0 {
		record := op.Record(gtx.Ops)
		count := kit.RawText(th.Theme, th.T.Caption, th.R.Fg3, countText(head.Count))(free)
		call := record.Stop()
		end -= count.Size.X
		offset := op.Offset(image.Pt(end, (title.Size.Y-count.Size.Y)/2)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		offset.Pop()
		end -= gtx.Dp(th.Sp.S3)
	}
	if start := title.Size.X + gtx.Dp(th.Sp.S3); head.Title != "" && end > start {
		hair := max(1, gtx.Dp(tokens.SizeHairline))
		top := (title.Size.Y - hair) / 2
		FillRect(gtx, image.Rect(start, top, end, top+hair), th.R.Vein)
	}
	return layout.Dimensions{Size: image.Pt(width, title.Size.Y), Baseline: title.Baseline}
}

// SectionHead is the head alone, across the width it is given, for a part
// whose body the page places itself.
func SectionHead(th *Theme, head Head) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions { return head.layout(gtx, th) }
}

// Section is a part of a page: its head, the body under it and the gap a
// section keeps below.
func Section(gtx layout.Context, th *Theme, head Head, body layout.Widget) layout.Dimensions {
	top := head.layout(gtx, th)
	y := top.Size.Y + gtx.Dp(tokens.SizeSlabTitleGap)
	width := top.Size.X
	if body != nil {
		child := gtx
		child.Constraints.Min.Y = 0
		child.Constraints.Max.Y = max(0, gtx.Constraints.Max.Y-y)
		offset := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		dimensions := body(child)
		offset.Pop()
		y += dimensions.Size.Y
		width = max(width, dimensions.Size.X)
	}
	y += gtx.Dp(tokens.SizeSlabBelow)
	return layout.Dimensions{Size: gtx.Constraints.Constrain(image.Pt(width, y)), Baseline: top.Baseline}
}

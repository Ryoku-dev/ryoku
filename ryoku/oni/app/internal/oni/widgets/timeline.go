package widgets

import (
	"image"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// TimelineRow is one event on a timeline: when, what, a line of detail and
// a figure at the end. Rows stacked one under another join into one rail.
type TimelineRow struct {
	Time   string
	Title  string
	Detail string
	// Meta is the figure at the row's end, such as how long it took.
	Meta string
	// Tone inks the rail's mark; Idle leaves it an outline.
	Tone palette.Tone
	// First and Last end the rail above and below the mark.
	First, Last bool
}

// Layout draws the row in the width it is given. The detail takes as many
// lines as it needs; a row taller than one line still joins its rail.
func (r TimelineRow) Layout(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	width := gtx.Constraints.Max.X
	title := gtx.Sp(th.T.Label.Line)
	timeWidth := gtx.Dp(52)
	rail := timeWidth + gtx.Dp(th.Sp.S3)
	text := rail + gtx.Dp(th.Sp.S4)
	top := gtx.Dp(th.Sp.S2)
	centre := top + title/2

	height := top + title + top
	var detail op.CallOp
	if r.Detail != "" {
		var dims layout.Dimensions
		detail, dims = record(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = max(0, width-text)
			return kit.Label{Style: th.T.Detail, Color: th.R.Fg2}.Layout(gtx, th, r.Detail)
		})
		height += dims.Size.Y
	}

	// the secondary words stand at Fg2 at least: Fg3 is too faint on the plate the row sits on
	when, whenDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		return line(gtx, th, th.T.MonoSm, th.R.Fg2, r.Time)
	})
	place(gtx, image.Pt(timeWidth-whenDims.Size.X, centre-whenDims.Size.Y/2), when)

	mark := gtx.Dp(7)
	box := image.Rect(rail-mark/2, centre-mark/2, rail-mark/2+mark, centre-mark/2+mark)
	if !r.First {
		fill(gtx, image.Rect(rail, 0, rail+1, box.Min.Y-gtx.Dp(3)), th.R.Guide())
	}
	if !r.Last {
		fill(gtx, image.Rect(rail, box.Max.Y+gtx.Dp(3), rail+1, height), th.R.Guide())
	}
	// a cut of 1 keeps the mark a square in Lithic and lets a round design close it into its dot
	if r.Tone == palette.Idle {
		kit.Stroke(gtx, th, box, 1, max(1, gtx.Dp(1)), th.R.Fg3)
	} else {
		kit.Fill(gtx, th, box, 1, th.R.Stone(r.Tone))
	}

	meta, metaDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		return line(gtx, th, th.T.MonoSm, th.R.Fg2, r.Meta)
	})
	place(gtx, image.Pt(width-metaDims.Size.X, centre-metaDims.Size.Y/2), meta)
	room := max(0, width-text-metaDims.Size.X-gtx.Dp(th.Sp.S3))
	head, _ := record(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = room
		return line(gtx, th, th.T.Label, th.R.Fg, r.Title)
	})
	place(gtx, image.Pt(text, top), head)
	if r.Detail != "" {
		place(gtx, image.Pt(text, top+title), detail)
	}
	size := image.Pt(width, height)
	area := clip.Rect(image.Rectangle{Max: size}).Push(gtx.Ops)
	semantic.LabelOp(r.Title).Add(gtx.Ops)
	area.Pop()
	return layout.Dimensions{Size: size}
}

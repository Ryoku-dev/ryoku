package widgets

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
)

// ColumnLimit is the widest a page's column stands when it names no width.
const ColumnLimit unit.Dp = 1040

// BoardMax is the widest column of the Oni overview: the mockup's, so the
// chart and its figures keep their proportions.
const BoardMax unit.Dp = 960

// Column is where a page's content stands in a stage of the given width:
// inset from the sides as far as the window's header, no wider than limit
// (zero means ColumnLimit) and beginning where the header begins when the
// stage is wider. The header takes the same width as its Cap.
func Column(gtx layout.Context, stage int, limit unit.Dp) (x, width int) {
	side := gtx.Dp(32)
	if stage < gtx.Dp(600) {
		side = gtx.Dp(20)
	}
	if limit == 0 {
		limit = ColumnLimit
	}
	width = min(gtx.Dp(limit), max(0, stage-2*side))
	return side, width
}

// Group is a titled part of a page: its name over its body, with the gap
// that sets it apart from the next one.
func Group(th *theme.Theme, title string, body layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(kit.Text(th, th.T.Title, th.R.Fg, title)),
			layout.Rigid(layout.Spacer{Height: th.Sp.S2}.Layout),
			layout.Rigid(body),
			layout.Rigid(layout.Spacer{Height: th.Sp.S4}.Layout),
		)
	}
}

// Slab is the design's card around body. It fills the least height it is
// given, so cards in one row of Columns end on one line.
func Slab(th *theme.Theme, body layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		// the kit's inset does not take itself off the least size, so it is done here
		least := gtx.Constraints.Min.Y - 2*gtx.Dp(tokens.SizeSlabInset)
		gtx.Constraints.Min.Y = 0
		return kit.SlabContent(gtx, th, func(gtx layout.Context) layout.Dimensions {
			dims := body(gtx)
			dims.Size.Y = max(dims.Size.Y, least)
			return dims
		})
	}
}

// Columns lays cells side by side in equal shares with the kit's gap, each
// as tall as the tallest.
func Columns(gtx layout.Context, th *theme.Theme, cells ...layout.Widget) layout.Dimensions {
	gap := gtx.Dp(th.Sp.S3)
	width := (gtx.Constraints.Max.X - gap*(len(cells)-1)) / len(cells)
	cell := gtx
	cell.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, gtx.Constraints.Max.Y)}
	// a first pass that draws nothing finds the tallest
	height := 0
	for _, w := range cells {
		macro := op.Record(gtx.Ops)
		height = max(height, w(cell).Size.Y)
		macro.Stop()
	}
	cell.Constraints.Min.Y = height
	for i, w := range cells {
		offset := op.Offset(image.Pt(i*(width+gap), 0)).Push(gtx.Ops)
		w(cell)
		offset.Pop()
	}
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, height)}
}

// Lane is the strip a scrolling list keeps free on its left for the focus
// ring of whatever stands at its edge.
const Lane unit.Dp = 6

// Laned lays a scrolling list out with a Lane on its left, in the same place
// and size as the bare list. A list clips what it holds, and a focus ring
// stands outside its control: without the lane the ring of anything at the
// list's left edge would be cut off.
func Laned(gtx layout.Context, list *layout.List, count int, item layout.ListElement) layout.Dimensions {
	lane := gtx.Dp(Lane)
	shift := op.Offset(image.Pt(-lane, 0)).Push(gtx.Ops)
	gtx.Constraints.Max.X += lane
	if gtx.Constraints.Min.X > 0 {
		gtx.Constraints.Min.X += lane
	}
	dims := list.Layout(gtx, count, func(gtx layout.Context, index int) layout.Dimensions {
		inner := op.Offset(image.Pt(lane, 0)).Push(gtx.Ops)
		gtx.Constraints.Max.X -= lane
		gtx.Constraints.Min.X = max(0, gtx.Constraints.Min.X-lane)
		dims := item(gtx, index)
		inner.Pop()
		dims.Size.X += lane
		return dims
	})
	shift.Pop()
	dims.Size.X = max(0, dims.Size.X-lane)
	return dims
}

// Sheet is a page's scrolling column: its parts one under another, no wider
// than a line of text reads well, with the kit's scroll rail at the edge.
//
// Every part is laid out in every frame, the ones out of sight too. That is
// what lets Tab reach a control below the fold: a control that is not laid
// out cannot take the focus, and once it has it the window scrolls it into
// view by itself. The sheet spans the pane and insets its parts, so a focus
// ring at the column's edge is never cut.
type Sheet struct {
	// Max is the column's greatest width; zero means Column's own.
	Max unit.Dp

	list layout.List
	rail kit.ScrollRail
}

// Layout draws the parts in the pane it is given.
func (s *Sheet) Layout(gtx layout.Context, th *theme.Theme, parts ...layout.Widget) layout.Dimensions {
	s.list.Axis = layout.Vertical
	size := gtx.Constraints.Max
	// a blank stretch above and below, so the column starts and ends clear of the pane
	top, foot := gtx.Dp(th.Sp.S4), gtx.Dp(th.Sp.S5)
	side, column := Column(gtx, size.X, s.Max)
	gtx.Constraints = layout.Exact(size)
	s.list.Layout(gtx, 1, func(gtx layout.Context, _ int) layout.Dimensions {
		y := top
		for _, part := range parts {
			offset := op.Offset(image.Pt(side, y)).Push(gtx.Ops)
			inner := gtx
			inner.Constraints = layout.Constraints{Min: image.Pt(column, 0), Max: image.Pt(column, gtx.Constraints.Max.Y)}
			y += part(inner).Size.Y
			offset.Pop()
		}
		return layout.Dimensions{Size: image.Pt(size.X, y+foot)}
	})
	s.rail.Layout(gtx, th, &s.list, 1)
	return layout.Dimensions{Size: size}
}

package models

import (
	"image"
	"strconv"

	"gioui.org/gesture"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
)

// reorderRowHeight is one ordered row's height in dp.
const reorderRowHeight = 48

// entry is what one ordered row says.
type entry struct {
	id, name, note string
	// dim marks a model that cannot answer now
	dim bool
}

type reorderRow struct {
	handle kit.Click
	drag   gesture.Drag
	remove kit.IconPlaque
	hover  anim.Tween
	focus  anim.Tween
	// off is how far the row stands from its place, in pixels: rows part
	// around a dragged one and settle after a move
	off     anim.Tween
	arrival arrival
	seen    bool
	y       int
}

// reorder is an ordered list whose rows move by dragging their handle or
// with Alt and the arrows. It never changes the list: it reports a move or
// a removal and the host applies it.
type reorder struct {
	rows map[string]*reorderRow
	ids  []string

	dragging        bool
	dragFrom        int
	dragStart, diff float32
	// applied is how far the row in hand was drawn from its place last frame.
	// Its handle moved that far with it, and the pointer is reported from
	// where the handle is.
	applied float32

	moveFrom, moveTo int
	moved            bool
	removed          int
	removedOK        bool
	settle           bool
	focusNext        event.Tag
	drawn            bool
}

func (r *reorder) row(id string) *reorderRow {
	if r.rows == nil {
		r.rows = map[string]*reorderRow{}
	}
	if r.rows[id] == nil {
		r.rows[id] = &reorderRow{}
	}
	return r.rows[id]
}

// reset forgets the rows, for another list taking their place.
func (r *reorder) reset() {
	r.rows, r.ids, r.dragging, r.drawn, r.settle = nil, nil, false, false, false
}

// Moved reports once a move the reader asked for.
func (r *reorder) Moved() (from, to int, ok bool) {
	from, to, ok = r.moveFrom, r.moveTo, r.moved
	r.moved = false
	return from, to, ok
}

// Removed reports once a row the reader removed.
func (r *reorder) Removed() (int, bool) {
	index, ok := r.removed, r.removedOK
	r.removedOK = false
	return index, ok
}

// Dragging reports the row in the reader's hand.
func (r *reorder) Dragging() (int, bool) { return r.dragFrom, r.dragging }

func (r *reorder) move(from, to int) {
	r.moveFrom, r.moveTo, r.moved, r.settle = from, to, true, true
}

// target is the place a dragged row would land: the count of other rows
// whose centre lies above its own.
func (r *reorder) target(height int) int {
	centre := r.dragFrom*height + height/2 + int(r.diff)
	target := 0
	for index := range r.ids {
		if index != r.dragFrom && index*height+height/2 < centre {
			target++
		}
	}
	return target
}

// Update hears the rows of the list as it was last drawn. The host reads
// Moved and Removed after it and draws the list as it then stands.
func (r *reorder) Update(gtx layout.Context) {
	height := gtx.Dp(reorderRowHeight)
	count := len(r.ids)
	for index, id := range r.ids {
		row := r.row(id)
		for row.handle.Clicked(gtx) {
		}
		if row.remove.Clicked(gtx) {
			r.removed, r.removedOK, r.settle = index, true, true
			switch {
			case index+1 < count:
				r.focusNext = &r.row(r.ids[index+1]).remove.Clickable
			case index > 0:
				r.focusNext = &r.row(r.ids[index-1]).remove.Clickable
			}
		}
		for _, tag := range []event.Tag{&row.handle.Clickable, &row.remove.Clickable} {
			for {
				value, ok := gtx.Event(
					key.Filter{Focus: tag, Name: key.NameUpArrow, Required: key.ModAlt},
					key.Filter{Focus: tag, Name: key.NameDownArrow, Required: key.ModAlt},
				)
				if !ok {
					break
				}
				pressed, ok := value.(key.Event)
				if !ok || pressed.State != key.Press || r.moved {
					continue
				}
				to := index + 1
				if pressed.Name == key.NameUpArrow {
					to = index - 1
				}
				if to >= 0 && to < count {
					r.move(index, to)
					// the row keeps its handle, so focus rides with it
					r.focusNext = tag
				}
			}
		}
		for {
			value, ok := row.drag.Update(gtx.Metric, gtx.Source, gesture.Vertical)
			if !ok {
				break
			}
			switch value.Kind {
			case pointer.Press:
				r.dragging, r.dragFrom = true, index
				r.dragStart, r.diff, r.applied = value.Position.Y, 0, 0
			case pointer.Drag:
				if r.dragging && r.dragFrom == index {
					r.diff = value.Position.Y - r.dragStart + r.applied
					gtx.Execute(op.InvalidateCmd{})
				}
			case pointer.Release:
				if r.dragging && r.dragFrom == index {
					r.dragging = false
					r.settle = true
					if to := r.target(height); to != index {
						r.move(index, to)
					}
					gtx.Execute(op.InvalidateCmd{})
				}
			case pointer.Cancel:
				r.dragging, r.settle = false, true
			}
		}
	}
	if r.dragging && r.dragFrom >= count {
		r.dragging = false
	}
	if r.focusNext != nil {
		gtx.Execute(key.FocusCmd{Tag: r.focusNext})
		r.focusNext = nil
	}
}

// Layout draws the rows in the order they are given.
func (r *reorder) Layout(gtx layout.Context, th *theme.Theme, entries []entry) layout.Dimensions {
	width := gtx.Constraints.Max.X
	height := gtx.Dp(reorderRowHeight)
	if len(r.ids) != len(entries) {
		r.dragging = false
	}
	r.ids = r.ids[:0]
	for _, e := range entries {
		r.ids = append(r.ids, e.id)
	}
	for id := range r.rows {
		keep := false
		for _, e := range entries {
			keep = keep || e.id == id
		}
		if !keep {
			delete(r.rows, id)
		}
	}
	dragTo := -1
	if r.dragging {
		dragTo = r.target(height)
	}
	total := len(entries) * height
	var lifted op.CallOp
	liftedY := 0
	for index, e := range entries {
		row := r.row(e.id)
		slot := index * height
		row.off.Duration, row.off.Ease = th.Motion.Move, anim.EaseChisel
		if r.settle && row.seen {
			// a row that changed place starts from where it was seen and settles
			row.off = anim.Tween{Duration: th.Motion.Move, Ease: anim.EaseChisel}
			row.off.Set(gtx, float32(row.y-slot))
		}
		if !row.seen {
			row.seen = true
			if r.drawn {
				row.arrival.start(gtx, th)
			}
		}
		// place is where the row would stand if the hand let go now
		shift, place := float32(0), index
		if r.dragging && index != r.dragFrom {
			switch {
			case r.dragFrom < index && index <= dragTo:
				shift, place = float32(-height), index-1
			case dragTo <= index && index < r.dragFrom:
				shift, place = float32(height), index+1
			}
		}
		row.off.Set(gtx, shift)
		y := slot + int(row.off.Value(gtx)+.5)
		dragged := r.dragging && index == r.dragFrom
		if dragged {
			place = dragTo
			y = max(0, min(total-height, slot+int(r.diff+.5)))
			row.off = anim.Tween{}
			row.off.Set(gtx, float32(y-slot))
			r.applied = float32(y - slot)
		}
		row.y = y
		rowGtx := gtx
		rowGtx.Constraints = layout.Exact(image.Pt(width, height))
		call, _ := rec(rowGtx, func(gtx layout.Context) layout.Dimensions { return r.layoutRow(gtx, th, place, e, row, dragged) })
		if dragged {
			lifted, liftedY = call, y
			continue
		}
		done := row.arrival.push(gtx)
		at(gtx, image.Pt(0, y), call)
		done()
	}
	r.settle, r.drawn = false, true
	if r.dragging {
		// the row in hand is drawn last so the rows it passes do not show through
		at(gtx, image.Pt(0, liftedY), lifted)
	}
	return layout.Dimensions{Size: image.Pt(width, total)}
}

func (r *reorder) layoutRow(gtx layout.Context, th *theme.Theme, index int, e entry, row *reorderRow, dragged bool) layout.Dimensions {
	size := gtx.Constraints.Max
	bounds := image.Rectangle{Max: size}
	cut := gtx.Dp(th.Cut.Small)
	if dragged {
		// the row in hand is a step off the pane, so it reads as lifted in every design
		kit.Fill(gtx, th, bounds, cut, palette.Mix(th.Planes().Pane, th.R.Fg, .08))
		kit.Stroke(gtx, th, bounds, cut, px(gtx), th.R.Fg2)
	} else {
		hair(gtx, th, image.Rect(0, size.Y-px(gtx), size.X, size.Y))
	}
	nameInk := th.R.Fg
	if e.dim {
		nameInk = th.R.Fg2
	}

	handleSize := gtx.Dp(tokens.SizeIconPlaqueSmall)
	handleGtx := gtx
	handleGtx.Constraints = layout.Exact(image.Pt(handleSize, handleSize))
	handle, _ := rec(handleGtx, func(gtx layout.Context) layout.Dimensions {
		return row.handle.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			area := image.Rectangle{Max: gtx.Constraints.Min}
			semantic.Button.Add(gtx.Ops)
			semantic.LabelOp(i18n.Tf("Move %s", e.name)).Add(gtx.Ops)
			semantic.DescriptionOp(i18n.T("Drag it, or hold Alt and press the up or down arrow.")).Add(gtx.Ops)
			held := clip.Rect(area).Push(gtx.Ops)
			pointer.CursorGrab.Add(gtx.Ops)
			row.drag.Add(gtx.Ops)
			held.Pop()
			if hover := ease(gtx, th, &row.hover, row.handle.Hovered() || dragged); hover > 0 {
				kit.Fill(gtx, th, area, cut, palette.WithAlpha(th.R.Field, hover))
			}
			ink := th.R.Fg2
			if dragged || gtx.Focused(&row.handle.Clickable) {
				ink = th.R.Fg
			}
			iconSize := gtx.Dp(tokens.SizeIconPlaqueIcon)
			iconGtx := gtx
			iconGtx.Constraints = layout.Exact(image.Pt(iconSize, iconSize))
			glyph, _ := rec(iconGtx, func(gtx layout.Context) layout.Dimensions { return iconDrag.Layout(gtx, ink) })
			at(gtx, image.Pt((area.Dx()-iconSize)/2, (area.Dy()-iconSize)/2), glyph)
			row.focus.Duration, row.focus.Ease = th.Motion.FocusIn, anim.EaseChisel
			focused := float32(0)
			if gtx.Focused(&row.handle.Clickable) {
				focused = 1
			}
			row.focus.Set(gtx, focused)
			kit.FocusRingAlpha(gtx, th, area, cut, row.focus.Value(gtx))
			return layout.Dimensions{Size: area.Max}
		})
	})
	pad := gtx.Dp(4)
	at(gtx, image.Pt(pad, (size.Y-handleSize)/2), handle)

	x := pad + handleSize + gtx.Dp(th.Sp.S2)
	number, numberDims := rec(gtx, func(gtx layout.Context) layout.Dimensions {
		return line(gtx, th, th.T.Mono, th.R.Fg2, strconv.Itoa(index+1))
	})
	at(gtx, image.Pt(x, (size.Y-numberDims.Size.Y)/2), number)
	x += gtx.Dp(22)

	row.remove.Kind, row.remove.Small, row.remove.Icon = kit.PlaqueQuiet, true, iconClose
	row.remove.Description = i18n.Tf("Take %s out of the route", e.name)
	free := gtx
	free.Constraints.Min = image.Point{}
	remove, removeDims := rec(free, func(gtx layout.Context) layout.Dimensions { return row.remove.Layout(gtx, th) })
	at(gtx, image.Pt(size.X-pad-removeDims.Size.X, (size.Y-removeDims.Size.Y)/2), remove)

	text := gtx
	text.Constraints = layout.Constraints{Max: image.Pt(max(0, size.X-x-removeDims.Size.X-pad-gtx.Dp(th.Sp.S2)), size.Y)}
	block, blockDims := rec(text, func(gtx layout.Context) layout.Dimensions {
		return column(gtx, 2,
			func(gtx layout.Context) layout.Dimensions { return line(gtx, th, th.T.Label, nameInk, e.name) },
			func(gtx layout.Context) layout.Dimensions { return line(gtx, th, th.T.Mono, th.R.Fg2, e.note) },
		)
	})
	at(gtx, image.Pt(x, (size.Y-blockDims.Size.Y)/2), block)
	return layout.Dimensions{Size: size}
}

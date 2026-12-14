package kit

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// SlabContent lays out a standard slab: the style's card (SlabSurface) inside
// its corner and the canonical inset. A slab of setting rows is their group: a
// style whose rows draw their own planes leaves the card undrawn.
func SlabContent(gtx layout.Context, th *theme.Theme, body layout.Widget) layout.Dimensions {
	return TonedSlabContent(gtx, th, palette.Idle, body)
}

// TonedSlabContent lays out a slab dyed by tone: the one hero plane of a view,
// such as the thing that needs you. Idle is the plain slab.
func TonedSlabContent(gtx layout.Context, th *theme.Theme, tone palette.Tone, body layout.Widget) layout.Dimensions {
	fill, toned := th.R.Slab, tone != palette.Idle
	plane := th.R.Paint(th.Spec().Paint.Card)
	if toned {
		fill = th.R.MineralField(tone)
		plane = fill
	}
	return slabContent(gtx, th, plane, toned, body, func(gtx layout.Context, bounds image.Rectangle) {
		slabSurface(gtx, th, bounds, cardCorners(gtx, th, bounds), fill)
	})
}

// OutlinedSlabContent lays out a slab that stands on another card, in a dialog
// or in a popover: SlabOutline inside the card's corner and the canonical inset.
func OutlinedSlabContent(gtx layout.Context, th *theme.Theme, body layout.Widget) layout.Dimensions {
	return slabContent(gtx, th, color.NRGBA{}, false, body, func(gtx layout.Context, bounds image.Rectangle) {
		strokePart(gtx, th, bounds, cardCorners(gtx, th, bounds), hairline(gtx, th), th.R.Vein)
	})
}

func cardCorners(gtx layout.Context, th *theme.Theme, bounds image.Rectangle) corners {
	return even(partCorner(gtx, th, th.Spec().Corner.Card, bounds))
}

func slabContent(gtx layout.Context, th *theme.Theme, plane color.NRGBA, toned bool, body layout.Widget, surface func(layout.Context, image.Rectangle)) layout.Dimensions {
	inset := dp(gtx, th.Spec().Size.SlabInset)
	inner, rows := gtx, &slabRows{toned: toned}
	inner.Constraints = layout.Constraints{
		Min: image.Pt(max(0, gtx.Constraints.Min.X-2*inset), max(0, gtx.Constraints.Min.Y-2*inset)),
		Max: image.Pt(max(0, gtx.Constraints.Max.X-2*inset), max(0, gtx.Constraints.Max.Y-2*inset)),
	}
	if th.Spec().Look.Layer {
		inner = withScope(inner, scope{plane: over(plane, under(gtx, th)), slab: rows})
	}
	record := op.Record(gtx.Ops)
	dimensions := body(inner)
	call := record.Stop()
	foot := inset
	if rows.count > 0 && !toned {
		foot = 0
	}
	size := gtx.Constraints.Constrain(dimensions.Size.Add(image.Pt(2*inset, 2*foot)))
	if rows.count == 0 || toned {
		surface(gtx, image.Rectangle{Max: size})
	}
	offset := op.Offset(image.Pt(inset, foot)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	offset.Pop()
	return layout.Dimensions{Size: size, Baseline: dimensions.Baseline + foot}
}

// SlabSurface paints a slab's plane in bounds. A plain slab (fill is the slab
// role) is the design's card, th.Planes().Card with its CardStroke: in Lithic
// the paper it stands on, drawn by its vein hairline alone; in Material and
// Adwaita a tonal card with no line; in Fluent a tonal card with a thin
// outline. Any other fill, a mineral field or a caller's tone, is filled as it
// is and carries no line. The corners follow the design from cut.
//
// A plain slab is a card on the page pane. One that stands on another card, in
// a dialog or in a popover would lie tone on tone there: use SlabOutline.
func SlabSurface(gtx layout.Context, th *theme.Theme, bounds image.Rectangle, cut int, fill color.NRGBA) {
	slabSurface(gtx, th, bounds, cutCorners(gtx, th, bounds, cut, cut, cut, cut), fill)
}

func slabSurface(gtx layout.Context, th *theme.Theme, bounds image.Rectangle, c corners, fill color.NRGBA) {
	if fill != th.R.Slab {
		fillPart(gtx, th, bounds, c, fill)
		return
	}
	planes, line := th.Planes(), hairline(gtx, th)
	if !th.Spec().Look.Layer {
		if planes.Card != th.R.Slab {
			fillPart(gtx, th, bounds, c, planes.Card)
		}
		strokePart(gtx, th, bounds, c, line, planes.CardStroke)
		return
	}
	castShadow(gtx, th, bounds, c, th.Spec().Shadow.Card, 1)
	fillPart(gtx, th, bounds, c, shownAt(gtx, th, planes.Card, 1))
	strokePart(gtx, th, bounds, c, line, shownAt(gtx, th, planes.CardStroke, 1))
}

// SlabOutline paints a slab by its vein hairline alone, in every design, as
// the Hub draws a slab it gives no card plane: for a slab nested in a card, a
// dialog or a popover. The corners follow the design from cut.
func SlabOutline(gtx layout.Context, th *theme.Theme, bounds image.Rectangle, cut int) {
	Stroke(gtx, th, bounds, cut, hairline(gtx, th), th.R.Vein)
}

// SlabRows lays out rows inside a standard slab at full width. Space, not a
// rule, separates them.
func SlabRows(gtx layout.Context, th *theme.Theme, rows ...layout.Widget) layout.Dimensions {
	return SlabContent(gtx, th, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		children := make([]layout.FlexChild, 0, max(0, len(rows)*2-1))
		for index, row := range rows {
			if index > 0 {
				children = append(children, layout.Rigid(layout.Spacer{Height: th.Sp.S4}.Layout))
			}
			children = append(children, layout.Rigid(row))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

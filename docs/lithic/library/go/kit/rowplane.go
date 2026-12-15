package kit

import (
	"image"
	"image/color"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// rowPlane is what one row of a setting group lies on where the style's rows are not ruled
// (RowPlane.qml): a plane of its own with a small gap (Material), one card with lines between
// (Adwaita), or a card each (Fluent).
type rowPlane struct {
	first, last bool
	// on a plane that is drawn already: only its answer to the pointer shows
	bare bool
	// hover, press, focus and wide (held or focused: every corner opens) run from 0 to 1
	hover, press, focus, wide float32
	click                     *Click
	held                      bool
}

func (row rowPlane) draw(gtx layout.Context, th *theme.Theme, bounds image.Rectangle) {
	spec := th.Spec()
	base, ink := color.NRGBA{}, th.R.Paint(spec.Paint.RowInk)
	if !row.bare {
		base = th.R.Paint(spec.Paint.RowPlane)
	}
	outer, inner := partCorner(gtx, th, spec.Corner.Row, bounds), partCorner(gtx, th, spec.Corner.RowInner, bounds)
	if spec.Look.Rows == "segmented" {
		hover := partCorner(gtx, th, spec.Corner.RowHover, bounds)
		inner += (hover - inner) * row.hover
		inner += (outer - inner) * row.wide
	}
	c := corners{inner, inner, inner, inner}
	if row.first || row.bare {
		c[0], c[1] = outer, outer
	}
	if row.last || row.bare {
		c[2], c[3] = outer, outer
	}
	fill := rowFill(th, base, ink, row.hover, row.press, row.focus)
	fillPart(gtx, th, bounds, c, shown(gtx, th, fill))
	if !row.bare && spec.Look.Rows != "segmented" {
		strokePart(gtx, th, bounds, c, hairline(gtx, th), shown(gtx, th, th.R.Paint(spec.Paint.CardStroke)))
	}
	if !row.bare && !row.first && spec.Look.Rows == "boxed" {
		line := image.Rect(bounds.Min.X, bounds.Min.Y-hairline(gtx, th), bounds.Max.X, bounds.Min.Y)
		fillPart(gtx, th, line, corners{}, shown(gtx, th, th.R.Paint(spec.Paint.RowLine)))
	}
	if row.click != nil {
		ripple(gtx, th, row.click, bounds, c, ink, fill, row.held)
	}
}

// rowFill is a row's plane under the pointer, held and focused: a share of its ink, over the
// plane or, where that is clear, alone, as Lithic's RowPlane mixes it. Where the style draws a
// ripple the ripple is the press, so the plane does not show it twice.
func rowFill(th *theme.Theme, base, ink color.NRGBA, hover, press, focus float32) color.NRGBA {
	alpha := &th.Spec().Alpha
	press = heldFill(th, press)
	if base.A == 0 {
		return palette.WithAlpha(ink, max(alpha.HoverPlane*hover, (alpha.HoverPlane+alpha.PressRow)*press, alpha.FocusFill*focus))
	}
	return palette.Mix(base, ink, max(alpha.HoverPlane*hover, alpha.PressRow*press, alpha.FocusFill*focus))
}

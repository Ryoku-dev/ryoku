package kit

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op/clip"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// FieldSurface paints the surface every kit field shares, for a host's own
// field (a multi-line editor, a composer, a select): fill, the field role or
// that role under a hover wash, with an edge hairline at rest that turns fg2
// as focus goes from 0 to 1 and jasper while invalid. A disabled context fades
// both. A layer style draws its own field, and reads a fill that is not the
// field role as a hover. Draw it behind the field's content; the field keeps
// its own focus ring.
func FieldSurface(gtx layout.Context, th *theme.Theme, bounds image.Rectangle, cut int, fill color.NRGBA, focus float32, invalid bool) {
	if th.Spec().Look.Layer {
		hover := float32(0)
		if fill != th.R.Field {
			hover = 1
		}
		fieldBox(gtx, th, bounds, fieldState{hover: hover, focus: focus, invalid: invalid})
		return
	}
	Fill(gtx, th, bounds, cut, disabledInk(gtx, th, fill))
	line := palette.Mix(th.R.Edge, th.R.Fg2, min(max(focus, 0), 1))
	if invalid {
		line = th.R.Jasper
	}
	Stroke(gtx, th, bounds, cut, hairline(gtx, th), disabledInk(gtx, th, line))
}

// fieldState is what a field's box shows, hover and focus from 0 to 1. A search may have a
// shape and a tone of its own.
type fieldState struct {
	search, invalid bool
	hover, focus    float32
}

// fieldBox is FieldSurface.qml: the box a field, a search or a picker stands in.
func fieldBox(gtx layout.Context, th *theme.Theme, bounds image.Rectangle, state fieldState) {
	spec, ink := th.Spec(), th.R.Paint
	corner, base, edge := spec.Corner.Field, ink(spec.Paint.Field), ink(spec.Paint.FieldStroke)
	if state.search {
		corner, base, edge = spec.Corner.Search, ink(spec.Paint.Search), ink(spec.Paint.SearchStroke)
	}
	if !spec.Look.Layer {
		FieldSurface(gtx, th, bounds, dp(gtx, corner), palette.Mix(base, th.R.Fg, spec.Alpha.HoverPlane*state.hover), state.focus, state.invalid)
		return
	}
	c, focus := even(partCorner(gtx, th, corner, bounds)), min(max(state.focus, 0), 1)
	switch {
	case base.A > 0:
		base = palette.Mix(base, th.R.Fg, spec.Alpha.HoverPlane*state.hover)
	case edge.A > 0:
		edge = palette.Mix(edge, th.R.Fg, state.hover)
	}
	fillPart(gtx, th, bounds, c, shown(gtx, th, base))

	width := spec.Size.TextFieldStroke
	if focus > 0 || state.invalid && edge.A == 0 {
		width = spec.Size.TextFieldStrokeFocus
	}
	line := tint(edge, ink(spec.Paint.FieldFocus), focus)
	if state.invalid {
		line = th.R.Jasper
	}
	strokePart(gtx, th, bounds, c, max(1, dp(gtx, width)), shown(gtx, th, line))

	// the accent along the foot, in a style that marks focus there
	if spec.Size.TextFieldLine <= 0 {
		return
	}
	foot := max(1, dp(gtx, lerp32(spec.Size.TextFieldLine, spec.Size.TextFieldLineFocus, focus)))
	line = palette.Mix(th.R.Edge, ink(spec.Paint.FieldLine), focus)
	if state.invalid {
		line = th.R.Jasper
	}
	strip := clip.Rect(image.Rect(bounds.Min.X, bounds.Max.Y-foot, bounds.Max.X, bounds.Max.Y)).Push(gtx.Ops)
	fillPart(gtx, th, bounds, c, shown(gtx, th, line))
	strip.Pop()
}

// quietInk is a hint's or a help line's ink: the faintest one in an engraved style, and a
// step stronger where the planes are soft.
func quietInk(th *theme.Theme) color.NRGBA {
	if th.Spec().Look.Engraved {
		return th.R.Fg3
	}
	return th.R.Fg2
}

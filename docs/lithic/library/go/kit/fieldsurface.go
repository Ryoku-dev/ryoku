package kit

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op/clip"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// FieldSurface paints the surface every kit field shares, for a host's own field (a multi-line
// editor, a composer, a select). The style says its fill, its edge and its corner; a fill that
// is not the field role reads as a hover. Focus goes from 0 to 1, invalid turns the edge jasper
// and a disabled context fades it. Draw it behind the field's content, which keeps its own ring.
func FieldSurface(gtx layout.Context, th *theme.Theme, bounds image.Rectangle, _ int, fill color.NRGBA, focus float32, invalid bool) {
	hover := float32(0)
	if fill != th.R.Field {
		hover = 1
	}
	fieldBox(gtx, th, bounds, fieldState{hover: hover, focus: focus, invalid: invalid})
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
	c, focus := even(partCorner(gtx, th, corner, bounds)), min(max(state.focus, 0), 1)
	switch {
	case base.A > 0:
		base = palette.Mix(base, th.R.Fg, spec.Alpha.HoverPlane*state.hover)
	case edge.A > 0:
		lit := th.R.Fg3
		if spec.Look.Layer {
			lit = th.R.Fg
		}
		edge = palette.Mix(edge, lit, state.hover)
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

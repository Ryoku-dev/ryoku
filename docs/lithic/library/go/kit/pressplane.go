package kit

import (
	"image"
	"image/color"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// PressPlane answers the pointer and the keyboard on a plane the host draws itself, such as a
// card that is one button: Wash goes under the content, Ring over it and outside the click's
// clip. corner is a value of th.Spec().Corner.
type PressPlane struct {
	// Ink is the ink of what the plane holds; unset, it is the row's. A chosen row on its
	// container sets that container's ink, so its layer and ripple take the content colour
	Ink                 color.NRGBA
	hover, press, focus anim.Tween
}

func (p *PressPlane) ink(th *theme.Theme) color.NRGBA {
	if p.Ink.A == 0 {
		return th.R.Paint(th.Spec().Paint.RowInk)
	}
	return p.Ink
}

// Wash draws the style's hover, press and ripple. lit lights the plane as the pointer would.
func (p *PressPlane) Wash(gtx layout.Context, th *theme.Theme, click *Click, bounds image.Rectangle, corner float32, lit bool) {
	c := even(partCorner(gtx, th, corner, bounds))
	hover := hoverValue(gtx, th, &p.hover, lit || click.Hovered())
	press := transitionValue(gtx, th, &p.press, click.Pressed(), th.Motion.Press, th.Motion.Press)
	focus := focusValue(gtx, th, &p.focus, gtx.Focused(&click.Clickable))
	if !th.Spec().Look.Layer {
		fillPart(gtx, th, bounds, c, washed(gtx, th, palette.Roles.Hover, hover*(1-press)))
		fillPart(gtx, th, bounds, c, washed(gtx, th, palette.Roles.Press, press))
		return
	}
	ink := p.ink(th)
	fill := rowFill(th, color.NRGBA{}, ink, hover, press, focus)
	fillPart(gtx, th, bounds, c, shown(gtx, th, fill))
	ripple(gtx, th, click, bounds, c, ink, fill, false)
}

// Ring draws the style's focus ring while the keyboard is on click.
func (p *PressPlane) Ring(gtx layout.Context, th *theme.Theme, click *Click, bounds image.Rectangle, corner float32) {
	focusRing(gtx, th, bounds, even(partCorner(gtx, th, corner, bounds)), focusValue(gtx, th, &p.focus, gtx.Focused(&click.Clickable)))
}

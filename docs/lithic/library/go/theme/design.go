package theme

import (
	"image"
	"image/color"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/design"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
)

// NewFor creates a theme for what the desktop asks for: its roles and its design. It also
// sets anim's reduced motion from d, so swapping themes on a WatchDesktop callback carries
// the desktop's reduced-motion switch with it.
func NewFor(d palette.Desktop, options ...Option) *Theme {
	anim.SetReduce(d.ReduceMotion)
	return New(d.Roles, options...).In(d.Design, d.Roles)
}

// In is a copy of the theme in another style, wearing roles: the style's type and durations
// with the same shaper and density. Take the roles from palette.Desktop.RolesFor(style).
func (t *Theme) In(style design.Style, roles palette.Roles) *Theme {
	in := *t
	spec := design.For(style)
	in.Design, in.R, in.T, in.Motion = style, roles, typeOf(spec), motionOf(spec)
	return &in
}

// Spec is everything the theme's style says: corners, paints, sizes, looks and motion.
func (t *Theme) Spec() *design.Spec { return design.For(t.Design) }

// Paint is the colour one of the style's paints names (Spec().Paint), ready for Gio: a share
// of a role is solved over under, the plane it lies on, so it lands where Qt's blend does.
func (t *Theme) Paint(paint string, under color.NRGBA) color.NRGBA {
	role, share := design.Paint(paint, t.R.Dark)
	if role == "container" && t.Design == design.Lithic {
		return palette.SRGBAlpha(t.R.Container, under, share)
	}
	if role == "" || share >= 1 {
		return t.R.Paint(role)
	}
	return palette.SRGBAlpha(t.R.Paint(role), under, share)
}

// Corner returns the corner a shape with this cut wears in the theme's style, in pixels: the
// cut fitted to the shape in Lithic, a radius from the style's steps in the others, held to
// half the shorter side. A cut <= 0 stays as it is.
func (t *Theme) Corner(gtx layout.Context, cut int, b image.Rectangle) int {
	if cut <= 0 {
		return cut
	}
	scale := gtx.Metric.PxPerDp
	if scale <= 0 {
		scale = 1
	}
	return int(t.Design.Corner(float32(cut)/scale, float32(b.Dx())/scale, float32(b.Dy())/scale)*scale + 0.5)
}

// Planes returns the planes a window lays out in the theme's design (Lithic.planes):
// the side, the pane and the card with their strokes.
func (t *Theme) Planes() palette.Planes {
	return t.R.Planes(t.Design)
}

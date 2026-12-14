package kit

import (
	"image"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/design"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// drawOverlay draws the plane of what floats over a page (a menu, a dialog, a tip): the
// style's shadow, fill and line for that part. It returns the corners, to clip content by.
func drawOverlay(gtx layout.Context, th *theme.Theme, bounds image.Rectangle, corner float32, fill, stroke string, shadow design.Shadow, opacity float32) corners {
	c, plane := even(partCorner(gtx, th, corner, bounds)), th.R.Paint(fill)
	castShadow(gtx, th, bounds, c, shadow, opacity)
	fillPart(gtx, th, bounds, c, plane)
	line := th.R.Paint(stroke)
	if line.A != 255 {
		line = over(line, plane)
	}
	if th.R.Paint(stroke).A > 0 {
		strokePart(gtx, th, bounds, c, hairline(gtx, th), line)
	}
	return c
}

// OverlaySurface draws the plane of a host's own panel in a popover as the kit's menu draws its
// own: the style's fill, line, corner and shadow.
func OverlaySurface(gtx layout.Context, th *theme.Theme, bounds image.Rectangle) {
	spec := th.Spec()
	drawOverlay(gtx, th, bounds, spec.Corner.Menu, spec.Paint.Menu, spec.Paint.MenuStroke, spec.Shadow.Menu, 1)
}

// DialogSurface is OverlaySurface for a host's own panel that stands as a dialog does.
func DialogSurface(gtx layout.Context, th *theme.Theme, bounds image.Rectangle) {
	spec := th.Spec()
	drawOverlay(gtx, th, bounds, spec.Corner.Dialog, spec.Paint.Dialog, spec.Paint.DialogStroke, spec.Shadow.Dialog, 1)
}

package kit

import (
	"image/color"
	"maps"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/design"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// scope is what a control needs to know of where it stands: the opaque plane under it, for
// its translucent paints, and whether that is a settings row, where controls are shorter.
type scope struct {
	plane color.NRGBA
	row   bool
	slab  *slabRows
}

// slabRows is a slab's word with the setting rows in it. A plain slab that holds any is their
// group: it leaves itself undrawn, and they draw their own planes over its side inset.
type slabRows struct {
	count int
	// a toned slab keeps its plane, and its rows lie bare on it
	toned bool
}

const scopeKey = "lithic.scope"

// On is gtx for what an app lays on an opaque plane of its own: its sidebar's, a card's, a
// menu's. The kit's own panes, slabs and menus say it themselves; without it a control stands
// on the style's page.
func On(gtx layout.Context, th *theme.Theme, plane color.NRGBA) layout.Context {
	return within(gtx, th, plane, false)
}

// Under is the opaque plane gtx stands on, for an app's own translucent paints: pass it to
// theme.Paint or palette.SRGBAlpha.
func Under(gtx layout.Context, th *theme.Theme) color.NRGBA { return under(gtx, th) }

// within lays children on plane.
func within(gtx layout.Context, th *theme.Theme, plane color.NRGBA, row bool) layout.Context {
	return withScope(gtx, scope{plane: over(plane, under(gtx, th)), row: row})
}

func withScope(gtx layout.Context, place scope) layout.Context {
	values := maps.Clone(gtx.Values)
	if values == nil {
		values = make(map[string]any, 1)
	}
	values[scopeKey] = place
	gtx.Values = values
	return gtx
}

// under is the opaque plane the control stands on: the part around it, or the style's pane.
func under(gtx layout.Context, th *theme.Theme) color.NRGBA {
	if place, ok := gtx.Values[scopeKey].(scope); ok {
		return place.plane
	}
	return th.R.Paint(th.Spec().Paint.Pane)
}

// rawPaint is one of the style's paints as Qt names it, for shown and shownAt to solve. Lithic's
// container is a share of the accent that Roles.Paint has solved over the ground already.
func rawPaint(th *theme.Theme, paint string) color.NRGBA {
	if !th.Spec().Look.Layer {
		if role, _ := design.Paint(paint, th.R.Dark); role == "container" {
			return th.R.Container
		}
	}
	return th.R.Paint(paint)
}

// washed is Roles.Hover or Roles.Press over the plane the control stands on in Lithic: solved
// over the ground, as the roles are, they fade on the lighter planes.
func washed(gtx layout.Context, th *theme.Theme, wash func(palette.Roles) color.NRGBA, share float32) color.NRGBA {
	on := th.R
	on.Ground = under(gtx, th)
	return palette.WithAlpha(wash(on), share)
}

// inRow is Lithic.inRow.
func inRow(gtx layout.Context) bool {
	place, _ := gtx.Values[scopeKey].(scope)
	return place.row
}

// slabOf is the slab a setting row stands in, or nil.
func slabOf(gtx layout.Context) *slabRows {
	place, _ := gtx.Values[scopeKey].(scope)
	return place.slab
}

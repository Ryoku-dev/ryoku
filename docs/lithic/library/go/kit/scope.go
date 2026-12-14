package kit

import (
	"image/color"
	"maps"

	"gioui.org/layout"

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

// within lays children on plane. Lithic keeps one ground for all its planes, as it always has.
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
	if !th.Spec().Look.Layer {
		return th.R.Ground
	}
	if place, ok := gtx.Values[scopeKey].(scope); ok {
		return place.plane
	}
	return th.R.Paint(th.Spec().Paint.Pane)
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

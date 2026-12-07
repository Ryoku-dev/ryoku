package host

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"

	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
)

// header is the head of the Oni place: its name, its two pages as tabs and
// the one switch that matters for all of it, at the far end. Oni's setting
// pages stand under Settings, whose head the window draws.
type header struct {
	bar   look.PlaceBar
	power kit.Toggle
}

// placeTabs are the Oni place's pages, in the order its tabs stand.
var placeTabs = []string{pages.Overview, pages.Activity}

// Layout draws the head. on is where the switch stands; busy holds it while
// a change is on its way.
func (h *header) Layout(gtx layout.Context, th *look.Theme, page string, on, busy bool) layout.Dimensions {
	labels := []string{i18n.T("Overview"), i18n.T("Activity")}
	selected := 0
	if page == pages.Activity {
		selected = 1
	}
	h.power.Value = on
	// the switch stands where the page's column ends
	h.bar.Cap = widgets.ColumnLimit
	if page == pages.Overview {
		h.bar.Cap = widgets.BoardMax
	}
	trail := func(gtx layout.Context) layout.Dimensions {
		words := i18n.T("Oni is off")
		if on {
			words = i18n.T("Oni is on")
		}
		if busy {
			gtx = gtx.Disabled()
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(kit.RawText(th.Theme, th.T.Detail, th.R.Fg2, words)),
			layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				h.power.Label = i18n.T("Oni")
				return h.power.Layout(gtx, th.Theme)
			}),
		)
	}
	return h.bar.Layout(gtx, th, i18n.T("Oni"), labels, selected, trail)
}

// Chosen reports a tab the reader picked, by the page it names.
func (h *header) Chosen() (string, bool) {
	index, ok := h.bar.Changed()
	if !ok || index >= len(placeTabs) {
		return "", false
	}
	return placeTabs[index], true
}

// Toggled reports one change of the master switch and where it now stands.
func (h *header) Toggled() (bool, bool) { return h.power.Value, h.power.Changed() }

func measured(gtx layout.Context, w layout.Widget) (op.CallOp, layout.Dimensions) {
	macro := op.Record(gtx.Ops)
	gtx.Constraints.Min = image.Point{}
	dims := w(gtx)
	return macro.Stop(), dims
}

package widgets

import (
	"image"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// Primary picks the plate for a page's main action. A waiting action keeps a
// visible tonal plate and its full-ink label instead of going plate-less or
// dimmed, so the user still sees it is the action to take and can press it to
// be taken to the field that still needs input.
func Primary(ready bool) kit.PlaqueKind {
	if ready {
		return kit.PlaqueGold
	}
	return kit.PlaqueTonal
}

// Action lays out a plaque whose kind comes from Primary. A waiting one is
// the tonal plate, which in some designs is a tone near the page's own, so it
// gets a hairline outline to read as a plate in all of them. A ready or busy
// action is drawn as the kit draws it.
func Action(gtx layout.Context, th *theme.Theme, p *kit.Plaque) layout.Dimensions {
	dims := p.Layout(gtx, th)
	if p.Kind == kit.PlaqueTonal && !p.Busy {
		cut := th.Cut.Mid
		if p.Small {
			cut = th.Cut.Small
		}
		kit.Stroke(gtx, th, image.Rectangle{Max: dims.Size}, gtx.Dp(cut), max(1, gtx.Dp(1)), th.R.Vein)
	}
	return dims
}

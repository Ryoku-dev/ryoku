package harnesses

import (
	"image"

	"gioui.org/layout"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/wire"
)

// firstStep is what a person who has connected nothing yet should do: the
// harness to start with, which is the first one found on this machine. show
// is false once Oni runs on a harness or any is connected; found is false
// when there is nothing on this machine to start with.
func (p *Page) firstStep() (start wire.Harness, found, show bool) {
	if p.reg.chosen != "" {
		return wire.Harness{}, false, false
	}
	for _, h := range p.reg.list {
		if h.Connected != wire.ConnectedNo {
			return wire.Harness{}, false, false
		}
		if !found && h.Installed {
			start, found = h, true
		}
	}
	return start, found, len(p.reg.list) > 0
}

// layoutFirstStep is the line above the list that says what to do, with the
// one action that does it. A window wide enough for the work pane has the
// same words there, so the line is only drawn where the list stands alone.
func (p *Page) layoutFirstStep(gtx layout.Context, env *pages.Env, width int) layout.Dimensions {
	th, l := env.Th, &p.pane
	start, found, show := p.firstStep()
	if !show || p.wide {
		return layout.Dimensions{}
	}
	words := i18n.T("None of these harnesses is installed yet. Install one, then check again.")
	room := width - gtx.Dp(16)
	var action layout.Dimensions
	var drawAction func(y int)
	if found {
		words = i18n.T("Nothing is connected yet. Pick a harness to connect it to Oni.")
		if l.start.Clicked(gtx) {
			p.show(start.ID)
			p.detail = true
		}
		l.start.Kind, l.start.Small, l.start.Label = kit.PlaqueGold, true, i18n.Tf("Start with %s", start.Name)
		call, dims := record(gtx, func(gtx layout.Context) layout.Dimensions { return l.start.Layout(gtx, th) })
		action = dims
		room -= dims.Size.X + gtx.Dp(th.Sp.S3)
		drawAction = func(y int) { place(gtx, image.Pt(width-dims.Size.X, y), call) }
	}
	text, textDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = max(0, room)
		return prose(th, th.T.Detail, th.R.Fg, words)(gtx)
	})
	height := max(textDims.Size.Y, action.Size.Y)
	place(gtx, image.Pt(gtx.Dp(16), (height-textDims.Size.Y)/2), text)
	if drawAction != nil {
		drawAction((height - action.Size.Y) / 2)
	}
	return layout.Dimensions{Size: image.Pt(width, height)}
}

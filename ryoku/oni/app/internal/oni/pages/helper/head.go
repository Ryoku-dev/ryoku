package helper

import (
	"image"

	"gioui.org/layout"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

// head is the switch and the one line that says whether Oni Helper can
// answer.
type head struct {
	row    kit.SettingRow
	toggle kit.Toggle
	busy   bool
	fail   string

	fix     kit.Plaque
	fixBusy bool
	fixFail string
}

func autoWord() string { return i18n.T("Auto") }

func (p *Page) layoutSwitch(gtx layout.Context, env *pages.Env) layout.Dimensions {
	th, d, h := env.Th, &p.d, &p.head

	if !h.busy {
		h.toggle.Value = d.on()
	}
	flipped := h.row.Row.Clicked(gtx) && !h.busy
	if flipped {
		h.toggle.Value = !h.toggle.Value
	}
	if (h.toggle.Changed() || flipped) && !h.busy {
		value := h.toggle.Value
		h.busy, h.fail = true, ""
		d.settings.On = value
		env.Conn.SettingsPatch(wire.SettingHelperOn, value, func(err error) {
			h.busy = false
			if err != nil {
				h.fail = sentence(err)
			}
			p.reload(env)
		})
	}
	if h.fix.Clicked(gtx) && !h.fixBusy {
		p.fixIt(env, d.status.FixAction)
	}

	h.row.Title, h.row.First, h.row.NoReset, h.row.Activatable = i18n.T("Oni Helper"), true, true, true
	h.row.Detail = i18n.T("Acts on the text you select, in browsers and everywhere else: translate, explain, summarize, rewrite and read aloud. Off, nothing of it runs and the browser extension is not added.")
	switchRow := func(gtx layout.Context) layout.Dimensions {
		return h.row.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions { return h.toggle.Layout(gtx, th) })
	}

	title := func(gtx layout.Context) layout.Dimensions {
		return column(gtx,
			line(th, th.T.Sentence, th.R.Fg, i18n.T("Oni Helper")),
			gap(th.Sp.S1),
			line(th, mono(th, 12), th.R.Fg2, p.words()),
			gap(th.Sp.S4),
		)
	}
	return column(gtx, title, switchRow, fault(th, h.fail), fault(th, d.failure), gap(th.Sp.S3), p.statusLine(env))
}

// statusLine says whether the helper can answer. When it cannot, it says why
// and offers the one thing that fixes it.
func (p *Page) statusLine(env *pages.Env) layout.Widget {
	th, d, h := env.Th, &p.d, &p.head
	switch {
	case !d.on():
		return func(gtx layout.Context) layout.Dimensions {
			return column(gtx,
				prose(th, th.T.Body, th.R.Fg2, i18n.T("Turn it on to choose the model that answers, the voice that reads aloud and the browsers it reaches. It appears by itself when you select text in a browser, and on triple-tap of the right Alt key or Super+Shift+O everywhere else.")),
				gap(th.Sp.S4),
			)
		}
	case d.status.Ready:
		return func(gtx layout.Context) layout.Dimensions {
			return column(gtx,
				beside(th.Sp.S3,
					func(gtx layout.Context) layout.Dimensions {
						return widgets.Chip{Text: i18n.T("Ready"), Tone: palette.Alive}.Layout(gtx, th)
					},
					line(th, th.T.Body, th.R.Fg2, i18n.Tf("Quick actions answer with %s.", d.modelName(d.settings.ModelQuick))),
				),
				gap(th.Sp.S4),
			)
		}
	}
	return func(gtx layout.Context) layout.Dimensions {
		why := d.status.Why
		if why == "" {
			why = i18n.T("Oni Helper cannot answer yet.")
		}
		parts := []layout.Widget{callout(th, palette.Attention, why)}
		if d.status.Fix != "" {
			parts = append(parts, gap(th.Sp.S3), func(gtx layout.Context) layout.Dimensions {
				h.fix.Kind, h.fix.Label, h.fix.Busy = kit.PlaqueGold, d.status.Fix, h.fixBusy
				return h.fix.Layout(gtx, th)
			}, fault(th, h.fixFail))
		}
		parts = append(parts, gap(th.Sp.S4))
		return column(gtx, parts...)
	}
}

// fixIt does the one thing the status names.
func (p *Page) fixIt(env *pages.Env, action string) {
	h := &p.head
	done := func(err error) {
		h.fixBusy = false
		if err != nil {
			h.fixFail = sentence(err)
		}
		p.reload(env)
	}
	h.fixBusy, h.fixFail = true, ""
	yes := true
	switch action {
	case wire.HelperFixHelper:
		p.d.settings.On = true
		env.Conn.SettingsPatch(wire.SettingHelperOn, true, done)
	case wire.HelperFixGate:
		env.Conn.GateSet(wire.GateSetArgs{On: &yes}, done)
	case wire.HelperFixOni:
		env.Conn.SetOn(true, done)
	case wire.HelperFixKuraUnlock:
		env.Conn.KuraUnlockPrompt(done)
	case wire.HelperFixProvider:
		h.fixBusy = false
		env.Navigate(pages.Models, "")
	case wire.HelperFixModel:
		h.fixBusy = false
		p.goTo = "model"
	default:
		h.fixBusy = false
	}
}

var _ = image.Point{}

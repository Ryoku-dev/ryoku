package kura

import (
	"image"

	"gioui.org/layout"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/wire"
)

// usesShown is how many uses the section starts with and adds per ask.
const usesShown = 6

// history is an item's recent uses: when, where, who asked and how it went.
type history struct {
	limit int
	more  kit.Plaque
}

func (h *history) reset() { h.limit = usesShown }

func (h *history) Layout(gtx layout.Context, p *Page, item wire.Item) layout.Dimensions {
	th := p.env.Th
	if h.limit < usesShown {
		h.limit = usesShown
	}
	if h.more.Clicked(gtx) {
		h.limit += 2 * usesShown
	}
	// one past the limit says whether older ones exist
	events := p.d.usesOf(item.Name, h.limit+1)
	older := len(events) > h.limit
	if older {
		events = events[:h.limit]
	}
	if len(events) == 0 {
		return prose(th, th.T.Body, th.R.Fg2, i18n.T("Not used yet. A use shows here with who asked and how it ended."))(gtx)
	}
	now := p.env.Now()
	parts := make([]layout.Widget, 0, len(events)+1)
	for index, event := range events {
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return layoutUse(gtx, th, clock(now, event.Time), event, index > 0, false)
		})
	}
	if older {
		h.more.Kind, h.more.Label, h.more.Small = kit.PlaqueQuiet, i18n.T("Show older uses"), true
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return row(gtx, func(gtx layout.Context) layout.Dimensions { return h.more.Layout(gtx, th) })
			})
		})
	}
	return stack(gtx, parts...)
}

// layoutUse is one event as a line: the time in its own column, then what
// happened and how it was decided. A use that failed is said in the
// failure ink, in words, with no mark to decode.
func layoutUse(gtx layout.Context, th *theme.Theme, when string, e wire.KuraEvent, ruled, withItem bool) layout.Dimensions {
	width := gtx.Constraints.Max.X
	top := 0
	if ruled {
		top = gtx.Dp(th.Sp.S2)
	}
	column := gtx.Dp(72)
	title := useTitle(e)
	if withItem && e.Item != "" {
		title = i18n.Tf("%s: %s", e.Item, title)
	}
	ink := th.R.Fg
	if failed(e) {
		ink = th.R.Jasper
	}
	outcome := useOutcome(e)
	text, textDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = max(0, width-column)
		gtx.Constraints.Min.X = 0
		if outcome == "" {
			return prose(th, th.T.Detail, ink, title)(gtx)
		}
		return stack(gtx, prose(th, th.T.Detail, ink, title), prose(th, th.T.Caption, th.R.Fg2, outcome))
	})
	stamp, _ := record(gtx, kit.Text(th, th.T.MonoSm, th.R.Fg2, when))
	place(gtx, image.Pt(0, top+gtx.Dp(2)), stamp)
	place(gtx, image.Pt(column, top), text)
	named(gtx, image.Rect(0, top, width, top+textDims.Size.Y), title, outcome)
	return layout.Dimensions{Size: image.Pt(width, top+textDims.Size.Y)}
}

// permits is the standing permissions of one item, or of all of them: what
// a past "for this session" or "always" answer still lets through.
type permits struct {
	rows    map[string]*kit.Plaque
	busy    string
	problem string
}

func (pm *permits) Layout(gtx layout.Context, p *Page, grants []wire.KuraGrant, withItem bool, none string) layout.Dimensions {
	env, th := p.env, p.env.Th
	if pm.rows == nil {
		pm.rows = map[string]*kit.Plaque{}
	}
	if len(grants) == 0 {
		return prose(th, th.T.Body, th.R.Fg2, none)(gtx)
	}
	now := env.Now()
	parts := make([]layout.Widget, 0, len(grants)+1)
	for index, grant := range grants {
		revoke := pm.rows[grant.ID]
		if revoke == nil {
			revoke = &kit.Plaque{}
			pm.rows[grant.ID] = revoke
		}
		if revoke.Clicked(off(gtx, pm.busy != "")) {
			pm.busy, pm.problem = grant.ID, ""
			gen := p.d.gen
			env.Conn.KuraGrantRevoke(grant.ID, func(err error) {
				pm.busy = ""
				if gen != p.d.gen {
					return
				}
				pm.problem = sentence(err)
				p.d.reload(env.Conn)
			})
		}
		revoke.Kind, revoke.Label, revoke.Small, revoke.Busy = kit.PlaqueTonal, i18n.T("Revoke"), true, pm.busy == grant.ID
		words := grantWords(grant)
		if withItem {
			words = i18n.Tf("%s: %s", grant.Item, words)
		}
		since := i18n.Tf("Allowed %s, since %s", scopeWords(grant.Scope), ago(now, grant.Created))
		if grant.Requester != "" {
			// a grant belongs to the one who was asking, and ends with that session
			since = i18n.Tf("Given to %s for its session, %s", grant.Requester, ago(now, grant.Created))
		}
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			top := unitIf(index > 0, th.Sp.S2)
			return layout.Inset{Top: top}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						dims := stack(gtx, prose(th, th.T.Detail, th.R.Fg, words), prose(th, th.T.Caption, th.R.Fg2, since))
						named(gtx, image.Rectangle{Max: dims.Size}, words, since)
						return dims
					}),
					gapX(th.Sp.S3),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Source = off(gtx, pm.busy != "").Source
						return revoke.Layout(gtx, th)
					}),
				)
			})
		})
	}
	parts = append(parts, problem(th, pm.problem))
	return stack(gtx, parts...)
}

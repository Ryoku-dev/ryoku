// Package helper is the page of Oni Helper: the small window that acts on
// selected text. It holds the switch, the model that answers, the voice that
// reads aloud, the browsers the extension is added to, the actions and what
// is pinned of them, the person's own rules and prompts, the places it stays
// away from and the excerpts kept.
package helper

import (
	"image"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

var icon = kit.Icon(symbols.AutoFixHigh)

// Page is the Oni Helper page.
type Page struct {
	d data

	list widgets.List
	rail kit.ScrollRail
	// goTo is a section a route asked to show first.
	goTo string

	// again is when to read once more: the daemon keeps what it read of
	// Kura's bindings a moment, so a binding just added shows after it
	again time.Time

	// the live view of the helper's topics
	stop     func()
	followed uint64

	head     head
	models   models
	speech   speech
	browsers browsers
	actions  actions
	prompts  prompts
	sites    sites
	excerpts excerpts
}

// New makes the page.
func New() *Page {
	p := &Page{}
	p.browsers.run = runProgram
	return p
}

func (*Page) ID() string         { return pages.Helper }
func (*Page) Title() string      { return i18n.T("Oni Helper") }
func (*Page) Icon() *widget.Icon { return icon }

// Leave lets go of what the page holds while it is out of sight: the live
// view, the dialogs it had open, and a typed key.
func (p *Page) Leave() {
	p.unfollow()
	p.models.chooser.dialog.Open = false
	p.actions.editor.dialog.Open = false
	p.prompts.editor.dialog.Open = false
	p.speech.key.close()
}

// Route opens a place inside the page: "model" asks for the model of quick
// actions, "read", "browsers", "actions", "prompts", "sites" and "excerpts" show that
// section first.
func (p *Page) Route(sub string) {
	p.goTo = strings.Trim(sub, "/")
}

// section names, in the order they stand when Oni Helper is on.
const (
	secSwitch   = "switch"
	secModel    = "model"
	secRead     = "read"
	secBrowsers = "browsers"
	secActions  = "actions"
	secPrompts  = "prompts"
	secSites    = "sites"
	secExcerpts = "excerpts"
)

// Layout draws the page.
func (p *Page) Layout(gtx layout.Context, env *pages.Env) layout.Dimensions {
	th, d := env.Th, &p.d
	if d.read.IsZero() || gtx.Now.Sub(d.read) > stale || d.link != env.Snap.Link {
		p.reload(env)
	}
	p.follow(env)
	if !p.again.IsZero() {
		if gtx.Now.Before(p.again) {
			gtx.Execute(op.InvalidateCmd{At: p.again})
		} else {
			p.again = time.Time{}
			p.reload(env)
		}
	}

	size := gtx.Constraints.Max
	left, width := widgets.Column(gtx, size.X, 760)
	if !d.loaded() {
		return layout.Dimensions{Size: size}
	}
	on := d.on()

	type part struct {
		name string
		body layout.Widget
	}
	parts := []part{{secSwitch, func(gtx layout.Context) layout.Dimensions { return p.layoutSwitch(gtx, env) }}}
	if on {
		parts = append(parts,
			part{secModel, func(gtx layout.Context) layout.Dimensions { return p.layoutModels(gtx, env) }},
			part{secRead, func(gtx layout.Context) layout.Dimensions { return p.layoutRead(gtx, env) }},
			part{secBrowsers, func(gtx layout.Context) layout.Dimensions { return p.layoutBrowsers(gtx, env) }},
			part{secActions, func(gtx layout.Context) layout.Dimensions { return p.layoutActions(gtx, env) }},
			part{secPrompts, func(gtx layout.Context) layout.Dimensions { return p.layoutPrompts(gtx, env) }},
			part{secSites, func(gtx layout.Context) layout.Dimensions { return p.layoutSites(gtx, env) }},
		)
	}
	parts = append(parts, part{secExcerpts, func(gtx layout.Context) layout.Dimensions { return p.layoutExcerpts(gtx, env) }})

	// the dialogs the sections own, drawn over the window
	env.Dialog(func(gtx layout.Context) layout.Dimensions { return p.models.chooser.layout(gtx, env, p) })
	env.Dialog(func(gtx layout.Context) layout.Dimensions { return p.actions.editor.layout(gtx, env, p) })
	env.Dialog(func(gtx layout.Context) layout.Dimensions { return p.prompts.editor.layout(gtx, env, p) })
	env.Dialog(func(gtx layout.Context) layout.Dimensions { return p.speech.key.layout(gtx, env, p) })

	if p.goTo != "" {
		target := p.goTo
		p.goTo = ""
		if target == "model" && on {
			p.models.chooser.show(gtx, p, "quick", nil)
			widgets.Rise(&p.models.chooser.dialog)
		}
		for index, section := range parts {
			if section.name == target {
				p.list.Position.First, p.list.Position.Offset = index, 0
			}
		}
	}

	p.list.Axis = layout.Vertical
	gtx.Constraints = layout.Exact(size)
	widgets.Laned(gtx, &p.list, len(parts), func(gtx layout.Context, index int) layout.Dimensions {
		gtx.Constraints = layout.Constraints{Max: image.Pt(width, gtx.Constraints.Max.Y)}
		inset := op.Offset(image.Pt(left, 0)).Push(gtx.Ops)
		defer inset.Pop()
		var dims layout.Dimensions
		if index == 0 {
			dims = column(gtx, gap(th.Sp.S4), parts[index].body)
		} else {
			dims = column(gtx, section(th, index, len(parts)-1, p.titleOf(parts[index].name), parts[index].body))
		}
		return layout.Dimensions{Size: image.Pt(size.X, dims.Size.Y)}
	})
	p.rail.Layout(gtx, th, &p.list.List, len(parts))
	return layout.Dimensions{Size: size}
}

// titleOf names a section.
func (p *Page) titleOf(name string) string {
	switch name {
	case secModel:
		return i18n.T("Model setup")
	case secRead:
		return i18n.T("Read aloud")
	case secBrowsers:
		return i18n.T("Browsers")
	case secActions:
		return i18n.T("Actions and pins")
	case secPrompts:
		return i18n.T("Prompts and rules")
	case secSites:
		return i18n.T("Off for these sites and apps")
	}
	return i18n.T("Kept excerpts")
}

// section is a titled part of the page with its number among the parts.
func section(th *themeT, n, of int, name string, body layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		return kit.SectionStyle{Title: name, Ruled: true, Mark: kit.Ordinal(n, of)}.Layout(gtx, th, body)
	}
}

// state words, one line under the title.
func (p *Page) words() string {
	d := &p.d
	switch {
	case !d.on():
		return i18n.T("Off")
	case d.status.Ready:
		return i18n.Tf("On, answering with %s", d.modelName(d.settings.ModelQuick))
	}
	return i18n.T("On, but it cannot answer yet")
}

// tone is the tone of the state line.
func (p *Page) tone() palette.Tone {
	switch {
	case !p.d.on():
		return palette.Idle
	case p.d.status.Ready:
		return palette.Alive
	}
	return palette.Attention
}

var _ = wire.HelperModeRead

package helper

import (
	"image"
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"

	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

var iconChevron = kit.Icon(symbols.ExpandMore)

// models is the model setup: one row for quick actions and one for a typed
// question, each Auto or a Gate model.
type models struct {
	quick, ask modelRow
	chooser    chooser
}

type modelRow struct {
	row  kit.SettingRow
	open widgets.Opener
}

// modelPick is what a row of the setup says and sets.
type modelPick struct {
	target  string
	key     string
	title   string
	detail  string
	current string
}

func (p *Page) layoutModels(gtx layout.Context, env *pages.Env) layout.Dimensions {
	th, d := env.Th, &p.d
	picks := []struct {
		pick modelPick
		row  *modelRow
	}{
		{modelPick{"quick", wire.SettingHelperModelQuick, i18n.T("Quick actions"),
			i18n.T("Translate, explain, summarize, rewrite and the rest answer straight through the Gate. Auto asks for a light, fast model, and a strong one for code."),
			d.settings.ModelQuick}, &p.models.quick},
		{modelPick{"ask", wire.SettingHelperModelAsk, i18n.T("Ask"),
			i18n.T("A question you type about the selection. Auto lets the Gate pick a model that suits the question."),
			d.settings.ModelAsk}, &p.models.ask},
	}
	var rows []layout.Widget
	for index, item := range picks {
		item := item
		row := item.row
		if row.open.Clicked(gtx) {
			p.models.chooser.show(gtx, p, item.pick.target, row.open.Anchor())
		}
		row.row.Title, row.row.Detail, row.row.First, row.row.NoReset = item.pick.title, item.pick.detail, index == 0, true
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			return row.row.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions {
				row.open.Kind, row.open.Icon, row.open.Label = kit.PlaqueLine, nil, d.modelName(item.pick.current)
				return row.open.Layout(gtx, th)
			})
		})
	}
	rows = append(rows, gap(th.Sp.S1), prose(th, th.T.Detail, th.R.Fg2, i18n.T("Helper answers are separate from your chats: a model chosen here never changes the one a chat uses.")))
	return column(gtx, rows...)
}

// chooser is the dialog that picks a model for one of the two rows.
type chooser struct {
	dialog kit.Dialog
	target string
	search kit.TextField
	auto   kit.Click
	cancel kit.Plaque
	list   widgets.List
	rail   kit.ScrollRail

	rows    []kit.Click
	models  []wire.Model
	total   int
	query   string
	loaded  bool
	loading bool
	failure string
	focus   bool
}

func (c *chooser) show(gtx layout.Context, p *Page, target string, from *widgets.Anchor) {
	c.target, c.failure, c.focus = target, "", true
	c.query, c.loaded, c.models = "", false, nil
	c.search.SetText("")
	c.dialog.Open = true
	if from != nil {
		c.dialog.Opener = nil
		widgets.Grow(gtx, &c.dialog, from)
	}
}

// read asks the Gate for the models that match what was typed.
func (c *chooser) read(env *pages.Env, query string) {
	c.loading, c.query = true, query
	conn.Call(env.Conn, wire.OpGateModels, wire.GateModelsArgs{Query: query, Limit: 40}, func(r wire.GateModelsResult, err error) {
		c.loading = false
		if err != nil {
			c.failure = sentence(err)
			return
		}
		// the models that can answer come first
		models := slices.Clone(r.Models)
		slices.SortStableFunc(models, func(a, b wire.Model) int {
			switch {
			case a.Available == b.Available:
				return 0
			case a.Available:
				return -1
			}
			return 1
		})
		c.models, c.total, c.loaded, c.failure = models, r.Total, true, ""
	})
}

func classWord(class string) string {
	switch class {
	case wire.ClassLight:
		return i18n.T("Light")
	case wire.ClassStrong:
		return i18n.T("Strong")
	case wire.ClassStandard:
		return i18n.T("Standard")
	}
	return ""
}

func (c *chooser) layout(gtx layout.Context, env *pages.Env, p *Page) layout.Dimensions {
	th := env.Th
	if !c.dialog.Open {
		return c.dialog.Layout(gtx, th, "", nil)
	}
	query := strings.TrimSpace(c.search.Text())
	if (!c.loaded && !c.loading) || (query != c.query && !c.loading) {
		c.read(env, query)
	}
	_ = submitted(gtx, &c.search.Editor)
	if c.cancel.Clicked(gtx) {
		c.dialog.Dismiss(gtx)
	}
	current := p.d.settings.ModelQuick
	setting := wire.SettingHelperModelQuick
	title := i18n.T("Model for quick actions")
	if c.target == "ask" {
		current, setting, title = p.d.settings.ModelAsk, wire.SettingHelperModelAsk, i18n.T("Model for Ask")
	}
	choose := func(id string) {
		if c.target == "ask" {
			p.d.settings.ModelAsk = id
		} else {
			p.d.settings.ModelQuick = id
		}
		p.patch(env, setting, id)
		c.dialog.Dismiss(gtx)
	}
	if c.auto.Clicked(gtx) {
		choose("")
	}
	if len(c.rows) < len(c.models) {
		c.rows = append(c.rows, make([]kit.Click, len(c.models)-len(c.rows))...)
	}
	for index := range c.models {
		if c.rows[index].Clicked(gtx) {
			choose(c.models[index].ID)
		}
	}
	if c.focus {
		c.focus = false
		c.search.Focus(gtx)
	}
	c.search.Placeholder = i18n.T("Search the Gate's models")
	c.cancel.Kind, c.cancel.Label = kit.PlaqueQuiet, i18n.T("Cancel")

	return c.dialog.Layout(gtx, th, title,
		func(gtx layout.Context) layout.Dimensions {
			rows := 1 + len(c.models)
			list := func(gtx layout.Context) layout.Dimensions {
				height := gtx.Dp(300)
				size := image.Pt(gtx.Constraints.Max.X, height)
				gtx.Constraints = layout.Exact(size)
				c.list.Axis = layout.Vertical
				widgets.Laned(gtx, &c.list, rows, func(gtx layout.Context, index int) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					if index == 0 {
						return chooserRow(gtx, th, &c.auto, autoWord(), i18n.T("The Gate picks by the action"), "", palette.Idle, current == "", true)
					}
					m := c.models[index-1]
					detail := m.Provider
					if m.ID != "" {
						detail = m.ID
					}
					note, tone := classWord(m.Class), palette.Idle
					if !m.Available {
						note, tone = i18n.T("Not available"), palette.Attention
					}
					return chooserRow(gtx, th, &c.rows[index-1], m.Name, detail, note, tone, current == m.ID, false)
				})
				c.rail.Layout(gtx, th, &c.list.List, rows)
				return layout.Dimensions{Size: size}
			}
			status := ""
			switch {
			case c.failure != "":
				status = c.failure
			case c.loaded && len(c.models) == 0:
				status = i18n.T("The Gate lists no model by that name.")
			case c.total > len(c.models):
				status = i18n.Tf("%d of %d models. Type to narrow the list.", len(c.models), c.total)
			}
			return column(gtx,
				func(gtx layout.Context) layout.Dimensions { return c.search.Layout(gtx, th) },
				gap(th.Sp.S3), list, gap(th.Sp.S2),
				func(gtx layout.Context) layout.Dimensions {
					if status == "" {
						return layout.Dimensions{}
					}
					return prose(th, th.T.Caption, th.R.Fg2, status)(gtx)
				},
			)
		},
		func(gtx layout.Context) layout.Dimensions { return c.cancel.Layout(gtx, th) },
	)
}

// layoutRow is one choice: its name over where it comes from, a note at the
// right and a check on the one that stands.
func chooserRow(gtx layout.Context, th *themeT, click *kit.Click, name, detail, note string, tone palette.Tone, chosen, first bool) layout.Dimensions {
	height := gtx.Dp(52)
	width := gtx.Constraints.Max.X
	size := image.Pt(width, height)
	dims := click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semanticButton(gtx, name, chosen)
		if click.Hovered() {
			kit.Fill(gtx, th, image.Rectangle{Max: size}, gtx.Dp(th.Cut.Small), withAlpha(th.R.Fg, .07))
		}
		pad := gtx.Dp(th.Sp.S3)
		right := width - pad
		if chosen {
			glyph := gtx.Dp(18)
			place(gtx, image.Pt(right-glyph, (height-glyph)/2), iconCall(gtx, checkIcon, 18, th.R.Fg))
			right -= glyph + gtx.Dp(th.Sp.S2)
		}
		if note != "" {
			call, nd := record(gtx, func(gtx layout.Context) layout.Dimensions {
				return widgets.Chip{Text: note, Tone: tone}.Layout(gtx, th)
			})
			right -= nd.Size.X
			place(gtx, image.Pt(right, (height-nd.Size.Y)/2), call)
			right -= gtx.Dp(th.Sp.S2)
		}
		text := max(0, right-pad)
		nameCall, nameDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = text
			return line(th, th.T.Row, th.R.Fg, name)(gtx)
		})
		detailCall, detailDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = text
			return line(th, th.T.Caption, th.R.Fg2, detail)(gtx)
		})
		top := (height - nameDims.Size.Y - detailDims.Size.Y) / 2
		place(gtx, image.Pt(pad, top), nameCall)
		place(gtx, image.Pt(pad, top+nameDims.Size.Y), detailCall)
		return layout.Dimensions{Size: size}
	})
	if !first {
		fill(gtx, image.Rect(gtx.Dp(th.Sp.S3), 0, width-gtx.Dp(th.Sp.S3), 1), th.R.Vein)
	}
	return dims
}

var _ widget.Icon

package models

import (
	"image"
	"strings"

	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

// finderRows is how many matches the route's model search shows.
const finderRows = 6

type finderRow struct {
	click kit.Click
	hover anim.Tween
	focus anim.Tween
}

// finder searches the Gate's models as the reader types and hands back the
// one they pick, for a route to take.
type finder struct {
	search  kit.Search
	query   string
	gen     int
	results []wire.Model
	total   int
	loading bool
	err     string
	rows    [finderRows]finderRow
	picked  *wire.Model
}

func (f *finder) clear() {
	f.search.SetText("")
	f.query, f.results, f.total, f.err, f.loading = "", nil, 0, "", false
	f.gen++
}

// Picked reports once the model the reader chose.
func (f *finder) Picked() (wire.Model, bool) {
	if f.picked == nil {
		return wire.Model{}, false
	}
	m := *f.picked
	f.picked = nil
	return m, true
}

func (f *finder) Layout(gtx layout.Context, env *pages.Env, has func(id string) bool) layout.Dimensions {
	th := env.Th
	entered := submitted(gtx, &f.search.Editor)
	query := strings.TrimSpace(f.search.Text())
	if query != f.query {
		f.query = query
		f.gen++
		f.err = ""
		if query == "" {
			f.results, f.total, f.loading = nil, 0, false
		} else {
			f.loading = true
			gen := f.gen
			env.Conn.GateModels(wire.GateModelsArgs{Query: query, Abilities: []string{}, Limit: finderRows}, func(result wire.GateModelsResult, err error) {
				if gen != f.gen {
					return
				}
				f.loading = false
				if err != nil {
					f.err = sentence(err)
					return
				}
				f.results, f.total = result.Models, result.Total
			})
		}
	}
	shown := f.results[:min(len(f.results), finderRows)]
	pick := func(index int) {
		if index < len(shown) && !has(shown[index].ID) {
			m := shown[index]
			f.picked = &m
			f.clear()
			f.search.Focus(gtx)
		}
	}
	if entered {
		for index := range shown {
			if !has(shown[index].ID) {
				pick(index)
				break
			}
		}
	}
	// Down from the field steps into the matches; the arrows walk them and Up from the first returns
	for {
		event, ok := gtx.Event(key.Filter{Focus: &f.search.Editor, Name: key.NameDownArrow})
		if !ok {
			break
		}
		if pressed, ok := event.(key.Event); ok && pressed.State == key.Press && len(shown) > 0 {
			gtx.Execute(key.FocusCmd{Tag: &f.rows[0].click.Clickable})
		}
	}
	for index := range shown {
		row := &f.rows[index]
		if row.click.Clicked(gtx) {
			pick(index)
		}
		for {
			tag := &row.click.Clickable
			event, ok := gtx.Event(key.Filter{Focus: tag, Name: key.NameUpArrow}, key.Filter{Focus: tag, Name: key.NameDownArrow})
			if !ok {
				break
			}
			pressed, ok := event.(key.Event)
			if !ok || pressed.State != key.Press {
				continue
			}
			switch {
			case pressed.Name == key.NameUpArrow && index == 0:
				f.search.Focus(gtx)
			case pressed.Name == key.NameUpArrow:
				gtx.Execute(key.FocusCmd{Tag: &f.rows[index-1].click.Clickable})
			case index+1 < len(shown):
				gtx.Execute(key.FocusCmd{Tag: &f.rows[index+1].click.Clickable})
			}
		}
	}

	parts := []layout.Widget{func(gtx layout.Context) layout.Dimensions {
		f.search.Placeholder, f.search.Hint = i18n.T("Find a model to add"), "Ctrl F"
		return f.search.Layout(gtx, th)
	}}
	switch {
	case f.err != "":
		parts = append(parts, func(gtx layout.Context) layout.Dimensions { return problem(gtx, th, f.err) })
	case f.query == "":
	case f.loading && len(shown) == 0:
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.Y = gtx.Dp(96)
			return kit.Skeleton{Active: true, Rows: 2}.Layout(gtx, th)
		})
	case len(shown) == 0:
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return wrap(gtx, th, th.T.Detail, th.R.Fg2, i18n.T("No model matches that."))
		})
	default:
		for index := range shown {
			parts = append(parts, func(gtx layout.Context) layout.Dimensions {
				return f.row(gtx, env, index, shown[index], has(shown[index].ID))
			})
		}
		if f.total > len(shown) {
			parts = append(parts, func(gtx layout.Context) layout.Dimensions {
				return line(gtx, th, th.T.Caption, th.R.Fg2, i18n.Tf("%s more match. Type more to narrow them.", count(int64(f.total-len(shown)))))
			})
		}
	}
	return column(gtx, 2, parts...)
}

func (f *finder) row(gtx layout.Context, env *pages.Env, index int, m wire.Model, taken bool) layout.Dimensions {
	th := env.Th
	row := &f.rows[index]
	width, height := gtx.Constraints.Max.X, gtx.Dp(44)
	bounds := image.Rect(0, 0, width, height)
	cut := gtx.Dp(th.Cut.Small)
	rowGtx := gtx
	rowGtx.Constraints = layout.Exact(bounds.Size())
	if taken {
		rowGtx = rowGtx.Disabled()
	}
	row.click.Layout(rowGtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(i18n.Tf("Add %s", m.Name)).Add(gtx.Ops)
		semantic.EnabledOp(!taken).Add(gtx.Ops)
		if hover := ease(gtx, th, &row.hover, row.click.Hovered()); hover > 0 {
			kit.Fill(gtx, th, bounds, cut, palette.WithAlpha(th.R.Hover(), hover))
		}
		if row.click.Pressed() {
			kit.Fill(gtx, th, bounds, cut, th.R.Press())
		}
		ink, quiet := th.R.Fg, th.R.Fg2
		end := i18n.T("Add")
		if taken {
			ink, end = th.R.Fg2, i18n.T("In this route")
		}
		pad := gtx.Dp(th.Sp.S2)
		free := gtx
		free.Constraints = layout.Constraints{Max: image.Pt(width/2, height)}
		endCall, endDims := rec(free, func(gtx layout.Context) layout.Dimensions { return line(gtx, th, th.T.Caption, quiet, end) })
		at(gtx, image.Pt(width-pad-endDims.Size.X, (height-endDims.Size.Y)/2), endCall)
		text := gtx
		text.Constraints = layout.Constraints{Max: image.Pt(max(0, width-2*pad-endDims.Size.X-gtx.Dp(th.Sp.S2)), height)}
		note := m.ID
		if m.Context > 0 {
			note += " · " + widgets.Compact(float64(m.Context))
		}
		if m.Reason != "" {
			note += " · " + m.Reason
		}
		block, blockDims := rec(text, func(gtx layout.Context) layout.Dimensions {
			return column(gtx, 1,
				func(gtx layout.Context) layout.Dimensions { return line(gtx, th, th.T.Label, ink, m.Name) },
				func(gtx layout.Context) layout.Dimensions { return line(gtx, th, th.T.Mono, quiet, note) },
			)
		})
		at(gtx, image.Pt(pad, (height-blockDims.Size.Y)/2), block)
		return layout.Dimensions{Size: bounds.Size()}
	})
	row.focus.Duration, row.focus.Ease = th.Motion.FocusIn, anim.EaseChisel
	focused := float32(0)
	if gtx.Focused(&row.click.Clickable) {
		focused = 1
	}
	row.focus.Set(gtx, focused)
	if ring := row.focus.Value(gtx); ring > 0 {
		kit.Stroke(gtx, th, bounds, cut, px(gtx), palette.WithAlpha(th.R.Fg2, ring))
	}
	return layout.Dimensions{Size: bounds.Size()}
}

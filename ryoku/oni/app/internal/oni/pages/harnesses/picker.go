package harnesses

import (
	"image"
	"strings"

	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

var iconCheck = kit.Icon(symbols.Check)

// gateProvider is the provider name the daemon gives the Gate's routes in
// a wired harness's list.
const gateProvider = "oni"

// pickRow is one line of the picker: a model, or the name of a group.
type pickRow struct {
	group  string
	option wire.ModelOption
}

type pickState struct {
	kit.Click
	hover anim.Tween
}

// picker is the searchable list of the models a harness offers. The search
// field keeps the keyboard: typing filters, the arrows move through the
// matches and Return chooses.
type picker struct {
	dialog  kit.Dialog
	search  kit.Search
	harness string
	opening bool

	list   widgets.List
	rail   kit.ScrollRail
	rows   []pickRow
	states map[string]*pickState
	// cursor is the row the arrow keys stand on.
	cursor int
	retry  kit.Plaque

	// what rows was built from, so it is matched once per change and not per frame
	query string
	from  *modelList
	count int
}

func (k *picker) show(harness string, opener any) {
	k.harness, k.opening = harness, true
	k.dialog.Open, k.dialog.Opener = true, opener
	k.search.SetText("")
	k.from = nil
}

func (k *picker) state(id string) *pickState {
	if k.states == nil {
		k.states = map[string]*pickState{}
	}
	if k.states[id] == nil {
		k.states[id] = &pickState{}
	}
	return k.states[id]
}

// build matches the list against the query: every word has to be in the
// model's name, id or provider. The Gate's routes come first, in a group of
// their own when the harness has models of its own too.
func (k *picker) build(list *modelList, query, harness, current string) {
	k.query, k.from, k.count = query, list, len(list.result.Models)
	words := strings.Fields(strings.ToLower(query))
	var routed, own []wire.ModelOption
	for _, option := range list.result.Models {
		text := strings.ToLower(option.Name + " " + option.ID + " " + option.Provider)
		matches := true
		for _, word := range words {
			matches = matches && strings.Contains(text, word)
		}
		switch {
		case !matches:
		case option.Provider == gateProvider:
			routed = append(routed, option)
		default:
			own = append(own, option)
		}
	}
	k.rows = k.rows[:0]
	grouped := len(routed) > 0 && len(own) > 0
	if grouped {
		k.rows = append(k.rows, pickRow{group: i18n.T("Through the Gate")})
	}
	for _, option := range routed {
		k.rows = append(k.rows, pickRow{option: option})
	}
	if grouped {
		k.rows = append(k.rows, pickRow{group: i18n.Tf("%s's own", harness)})
	}
	for _, option := range own {
		k.rows = append(k.rows, pickRow{option: option})
	}
	k.cursor = k.step(-1, 1)
	k.list.Position = layout.Position{}
	for index, row := range k.rows {
		if row.group == "" && row.option.ID == current {
			k.cursor = index
			// the model in use is in view when the list opens, with a little above it
			if query == "" && index > 4 {
				k.list.ScrollTo(index - 2)
			}
		}
	}
}

// step is the next model row from index in a direction, or index itself
// when there is none.
func (k *picker) step(index, direction int) int {
	for next := index + direction; next >= 0 && next < len(k.rows); next += direction {
		if k.rows[next].group == "" {
			return next
		}
	}
	return index
}

func (p *Page) layoutPicker(gtx layout.Context, env *pages.Env) layout.Dimensions {
	th, k := env.Th, &p.picker
	h, ok := p.reg.find(k.harness)
	if !ok {
		k.dialog.Open = false
	}
	k.dialog.Width = 560
	return k.dialog.Layout(gtx, th, i18n.Tf("Model for %s", h.Name), func(gtx layout.Context) layout.Dimensions {
		return p.layoutPickerBody(gtx, env, h)
	})
}

func (p *Page) layoutPickerBody(gtx layout.Context, env *pages.Env, h wire.Harness) layout.Dimensions {
	th, k := env.Th, &p.picker
	list := p.models(env, h)
	if k.retry.Clicked(gtx) {
		p.readModels(env.Conn, h.ID, list, h.Wired, env.Snap.Gate.On)
	}
	if query := k.search.Text(); k.from != list || k.query != query || k.count != len(list.result.Models) {
		k.build(list, query, h.Name, h.Model)
	}

	// asked before the field is laid out: the first asker of a key gets it, and the editor would keep these
	tag := &k.search.Editor
	for {
		raw, ok := gtx.Event(
			key.Filter{Focus: tag, Name: key.NameUpArrow}, key.Filter{Focus: tag, Name: key.NameDownArrow},
			key.Filter{Focus: tag, Name: key.NameReturn}, key.Filter{Focus: tag, Name: key.NameEnter},
		)
		if !ok {
			break
		}
		pressed, isKey := raw.(key.Event)
		if !isKey || pressed.State != key.Press {
			continue
		}
		switch pressed.Name {
		case key.NameUpArrow:
			k.cursor = k.step(k.cursor, -1)
		case key.NameDownArrow:
			k.cursor = k.step(k.cursor, 1)
		default:
			if k.cursor >= 0 && k.cursor < len(k.rows) && k.rows[k.cursor].group == "" {
				p.choose(env, h.ID, k.rows[k.cursor].option)
				k.dialog.Dismiss(gtx)
			}
			continue
		}
		if first := k.list.Position.First; k.cursor < first || k.cursor >= first+k.list.Position.Count-1 {
			k.list.ScrollTo(max(0, k.cursor-2))
		}
		gtx.Execute(op.InvalidateCmd{})
	}
	for _, row := range k.rows {
		if row.group == "" && k.state(row.option.ID).Clicked(gtx) {
			p.choose(env, h.ID, row.option)
			k.dialog.Dismiss(gtx)
		}
	}
	if k.opening {
		k.opening = false
		k.search.Focus(gtx)
	}

	width := gtx.Constraints.Max.X
	k.search.Placeholder = i18n.T("Find a model")
	// a fixed height, so the dialog stands still while the list under the field changes
	room := min(gtx.Dp(336), max(gtx.Dp(120), gtx.Constraints.Max.Y-gtx.Dp(64)))
	return column(gtx,
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = width
			return k.search.Layout(gtx, th)
		},
		gap(th.Sp.S3),
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(width, room))
			switch {
			case list.failure != "":
				k.retry.Kind, k.retry.Small, k.retry.Label = kit.PlaqueTonal, true, i18n.T("Read the list again")
				column(gtx, prose(th, th.T.Detail, th.R.Jasper, list.failure), gap(th.Sp.S2),
					func(gtx layout.Context) layout.Dimensions { return k.retry.Layout(gtx, th) })
			case !list.loaded:
				kit.Skeleton{Active: true, Rows: 4}.Layout(gtx, th)
			case len(list.result.Models) == 0:
				prose(th, th.T.Body, th.R.Fg2, i18n.Tf("%s lists no models to choose from.", h.Name))(gtx)
			case len(k.rows) == 0:
				prose(th, th.T.Body, th.R.Fg2, i18n.T("No model matches that."))(gtx)
			default:
				p.layoutPickerRows(gtx, th, h)
			}
			return layout.Dimensions{Size: image.Pt(width, room)}
		},
	)
}

func (p *Page) layoutPickerRows(gtx layout.Context, th *theme.Theme, h wire.Harness) {
	k := &p.picker
	size := gtx.Constraints.Max
	k.list.Axis = layout.Vertical
	k.list.Layout(gtx, len(k.rows), func(gtx layout.Context, index int) layout.Dimensions {
		row := k.rows[index]
		if row.group != "" {
			height := gtx.Dp(30)
			label, dims := record(gtx, caps(th, th.R.Fg2, row.group))
			place(gtx, image.Pt(gtx.Dp(12), height-dims.Size.Y-gtx.Dp(6)), label)
			return layout.Dimensions{Size: image.Pt(size.X, height)}
		}
		gtx.Constraints = layout.Exact(image.Pt(size.X-gtx.Dp(th.Sp.S3), gtx.Dp(48)))
		return k.layoutOption(gtx, th, row.option, index == k.cursor, row.option.ID == h.Model)
	})
	k.rail.Layout(gtx, th, &k.list.List, len(k.rows))
}

func (k *picker) layoutOption(gtx layout.Context, th *theme.Theme, option wire.ModelOption, under, current bool) layout.Dimensions {
	size := gtx.Constraints.Max
	bounds := image.Rectangle{Max: size}
	state := k.state(option.ID)
	name := option.Name
	if name == "" {
		name = option.ID
	}
	return state.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(name).Add(gtx.Ops)
		semantic.SelectedOp(current).Add(gtx.Ops)
		cut := gtx.Dp(th.Cut.Small)
		if current {
			kit.Fill(gtx, th, bounds, cut, th.R.Select())
		}
		lit := hoverValue(gtx, th, &state.hover, state.Hovered() || under)
		if lit > 0 {
			// rows on the dialog's plane lift under the pointer and the keys alike
			kit.Fill(gtx, th, bounds, cut, withAlpha(th.R.Hover(), lit))
		}
		pad := gtx.Dp(12)
		right := size.X - pad
		if current {
			check, checkDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return glyph(gtx, iconCheck, unit.Dp(18), th.R.Fg) })
			right -= checkDims.Size.X
			place(gtx, image.Pt(right, (size.Y-checkDims.Size.Y)/2), check)
			right -= pad
		}
		if option.Provider != "" && option.Provider != gateProvider {
			provider, providerDims := record(gtx, caps(th, th.R.Fg2, option.Provider))
			right -= providerDims.Size.X
			place(gtx, image.Pt(right, (size.Y-providerDims.Size.Y)/2), provider)
			right -= pad
		}
		title, titleDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = max(0, right-pad)
			return kit.Label{Style: th.T.Label, Color: th.R.Fg, MaxLines: 1}.Layout(gtx, th, name)
		})
		detail := option.ID
		if option.Note != "" && option.Provider != gateProvider {
			detail = option.ID + "   " + option.Note
		}
		code, codeDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = max(0, right-pad)
			return kit.Label{Style: mono(th, 11), Color: th.R.Fg2, MaxLines: 1}.Layout(gtx, th, detail)
		})
		y := (size.Y - titleDims.Size.Y - codeDims.Size.Y - gtx.Dp(2)) / 2
		place(gtx, image.Pt(pad, y), title)
		place(gtx, image.Pt(pad, y+titleDims.Size.Y+gtx.Dp(2)), code)
		return layout.Dimensions{Size: size}
	})
}

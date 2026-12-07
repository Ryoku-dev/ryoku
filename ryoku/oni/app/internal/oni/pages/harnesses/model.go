package harnesses

import (
	"image"
	"slices"

	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

var iconExpand = kit.Icon(symbols.ExpandMore)

// modelList is what a harness offers, as it was last read.
type modelList struct {
	loading bool
	loaded  bool
	result  wire.HarnessModelsResult
	failure string
	// wired and gateOn are how things stood at the read: the Gate's routes
	// are part of a wired harness's list, so a change of either makes it stale.
	wired, gateOn bool
}

type modelView struct {
	lists map[string]*modelList

	field        kit.Click
	anchor       widgets.Anchor
	hover, focus anim.Tween
	thinking     kit.Segmented
	levels       choice
	use          kit.Plaque
	retry        kit.Plaque
}

// models returns the list of h and reads it when there is none or the one
// held was read under other wiring. A harness that is not installed cannot
// be asked.
func (p *Page) models(env *pages.Env, h wire.Harness) *modelList {
	v := &p.work.model
	if v.lists == nil {
		v.lists = map[string]*modelList{}
	}
	list := v.lists[h.ID]
	if list == nil {
		list = &modelList{}
		v.lists[h.ID] = list
	}
	gateOn := env.Snap.Gate.On
	fresh := list.loaded && list.wired == h.Wired && list.gateOn == gateOn
	if !h.Installed || list.loading || fresh || list.failure != "" {
		return list
	}
	p.readModels(env.Conn, h.ID, list, h.Wired, gateOn)
	return list
}

func (p *Page) readModels(store *conn.Store, id string, list *modelList, wired, gateOn bool) {
	list.loading, list.failure = true, ""
	store.HarnessModels(id, func(result wire.HarnessModelsResult, err error) {
		list.loading = false
		if err != nil {
			list.failure = sentence(err)
			return
		}
		list.loaded, list.result, list.wired, list.gateOn = true, result, wired, gateOn
	})
}

// option finds a model of the list by its id.
func (l *modelList) option(id string) (wire.ModelOption, bool) {
	for _, option := range l.result.Models {
		if option.ID == id {
			return option, true
		}
	}
	return wire.ModelOption{}, false
}

// modelName is a model as the reader knows it: its name when the harness
// gave one, and the harness's own default when none is chosen.
func modelName(list *modelList, id string) string {
	if id == "" {
		return i18n.T("Its own default")
	}
	if option, ok := list.option(id); ok && option.Name != "" {
		return option.Name
	}
	return id
}

// use makes h the harness Oni runs its asks on. The daemon keeps the model
// in use when h offers it too, and otherwise starts h on its own default.
func (p *Page) use(env *pages.Env, h wire.Harness) {
	store := env.Conn
	p.send(store, h.ID, slotUse, wire.OpHarnessSelect, wire.IDArgs{ID: h.ID}, func(wire.Harness) { p.reread(store, h.ID) })
}

// choose sets the model Oni uses on h.
func (p *Page) choose(env *pages.Env, id string, option wire.ModelOption) {
	store := env.Conn
	p.send(store, id, slotModel, wire.OpHarnessModelSet, wire.HarnessModelSetArgs{
		ID: id, Model: option.ID, Provider: option.Provider, Thinking: env.Snap.Status.Thinking,
	}, func(wire.Harness) { p.reread(store, id) })
}

// reread reads a harness's list again after its model changed: which model
// is chosen and whose it is are part of the daemon's answer. The list held
// stays on screen until the new one is here.
func (p *Page) reread(store *conn.Store, id string) {
	if list := p.work.model.lists[id]; list != nil && list.loaded && !list.loading {
		p.readModels(store, id, list, list.wired, list.gateOn)
	}
}

func (p *Page) layoutModel(gtx layout.Context, env *pages.Env, h wire.Harness) layout.Dimensions {
	if h.ID != p.reg.chosen {
		return p.layoutUse(gtx, env, h)
	}
	th, v := env.Th, &p.work.model
	list := p.models(env, h)
	model, thinking := p.reg.slot(h.ID, slotModel), p.reg.slot(h.ID, slotThinking)
	// a field drawn disabled still hears a press, so it is held back here too
	if v.field.Clicked(gtx) && list.loaded && !model.busy {
		p.picker.show(h.ID, &v.field.Clickable)
		widgets.Grow(gtx, &p.picker.dialog, &v.anchor)
	}
	if v.retry.Clicked(gtx) {
		p.readModels(env.Conn, h.ID, list, h.Wired, env.Snap.Gate.On)
	}

	var rows []fact
	switch {
	case list.loaded && len(list.result.Models) == 0:
		rows = append(rows, fact{i18n.T("Model"), prose(th, th.T.Body, th.R.Fg,
			i18n.Tf("%s lists no models to choose from, so it answers on its own default.", h.Name))})
	default:
		rows = append(rows, fact{i18n.T("Model"), func(gtx layout.Context) layout.Dimensions {
			if model.busy || !list.loaded {
				gtx = gtx.Disabled()
			}
			return v.layoutField(gtx, th, modelName(list, h.Model), h.Model)
		}})
	}
	// only while the answer held is about the model now in use: between a change and its reread it is the old one's
	if provider := list.result.Provider; list.loaded && h.Model != "" && list.result.Selected == h.Model && provider != "" {
		value := line(th, mono(th, 12), th.R.Fg, provider)
		if provider == gateProvider {
			value = line(th, th.T.Body, th.R.Fg, i18n.T("The Gate"))
		}
		rows = append(rows, fact{i18n.T("Provider"), value})
	}

	levels := list.result.Thinking
	if len(levels) > 1 {
		current := slices.Index(levels, env.Snap.Status.Thinking)
		labels := make([]string, len(levels))
		for index, level := range levels {
			labels[index] = title(level)
		}
		pick := func(index int) {
			if thinking.busy {
				return
			}
			thinking.busy, thinking.failure = true, ""
			store := env.Conn
			store.SettingsPatch(wire.SettingThinking, levels[index], func(err error) {
				thinking.busy = false
				if err != nil {
					thinking.failure = sentence(err)
					return
				}
				store.Refresh()
			})
		}
		rows = append(rows, fact{i18n.T("Thinking"), func(gtx layout.Context) layout.Dimensions {
			// the segmented control holds five at most and always shows one chosen
			if current < 0 || len(levels) > 5 {
				dims := v.levels.layout(gtx, th, labels, current)
				if index, ok := v.levels.changed(); ok {
					pick(index)
				}
				return dims
			}
			v.thinking.Labels = labels
			if !thinking.busy {
				v.thinking.Selected = current
			}
			dims := v.thinking.Layout(gtx, th)
			if index, ok := v.thinking.Changed(); ok {
				pick(index)
			}
			return dims
		}})
	}

	var source, again layout.Widget
	if words := sourceWords(list.result.Source, h); list.loaded && words != "" && len(list.result.Models) > 0 {
		source = func(gtx layout.Context) layout.Dimensions {
			return column(gtx, gap(th.Sp.S2), prose(th, th.T.Detail, th.R.Fg2, words))
		}
	}
	if list.failure != "" {
		v.retry.Kind, v.retry.Small, v.retry.Label = kit.PlaqueTonal, true, i18n.T("Read the list again")
		again = func(gtx layout.Context) layout.Dimensions {
			return column(gtx, gap(th.Sp.S2), func(gtx layout.Context) layout.Dimensions { return v.retry.Layout(gtx, th) })
		}
	}
	return column(gtx,
		facts(th, rows...), source,
		fault(th, list.failure), again, fault(th, model.failure), fault(th, thinking.failure),
	)
}

// layoutField is the model in use as a field that opens the picker.
func (v *modelView) layoutField(gtx layout.Context, th *theme.Theme, name, id string) layout.Dimensions {
	size := image.Pt(min(gtx.Constraints.Max.X, gtx.Dp(460)), gtx.Dp(44))
	bounds := image.Rectangle{Max: size}
	gtx.Constraints = layout.Exact(size)
	return v.anchor.Layout(gtx, &v.field.Clickable, gtx.Dp(th.Cut.Mid), th.R.Field, func(gtx layout.Context) layout.Dimensions {
		return v.fieldLayout(gtx, th, bounds, size, name, id)
	})
}

// fieldLayout is the field itself, drawn as the picker's origin.
func (v *modelView) fieldLayout(gtx layout.Context, th *theme.Theme, bounds image.Rectangle, size image.Point, name, id string) layout.Dimensions {
	return v.field.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(i18n.Tf("Model: %s", name)).Add(gtx.Ops)
		semantic.EnabledOp(gtx.Source.Enabled()).Add(gtx.Ops)
		fill := th.R.Field
		if hover := hoverValue(gtx, th, &v.hover, v.field.Hovered()); hover > 0 {
			fill = mix(fill, th.R.Fg, .06*hover)
		}
		focus := focusValue(gtx, th, &v.focus, gtx.Focused(&v.field.Clickable))
		kit.FieldSurface(gtx, th, bounds, gtx.Dp(th.Cut.Mid), fill, focus, false)
		pad := gtx.Dp(14)
		chevron, chevronDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return glyph(gtx, iconExpand, 20, th.R.Fg2) })
		right := size.X - pad - chevronDims.Size.X
		place(gtx, image.Pt(right, (size.Y-chevronDims.Size.Y)/2), chevron)
		label, labelDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = max(0, right-2*pad)
			return kit.Label{Style: th.T.Body, Color: th.R.Fg, MaxLines: 1}.Layout(gtx, th, name)
		})
		place(gtx, image.Pt(pad, (size.Y-labelDims.Size.Y)/2), label)
		// the id the harness is started with, when the name beside it is not the id itself
		if id != "" && id != name {
			code, codeDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = max(0, right-3*pad-labelDims.Size.X)
				return kit.Label{Style: mono(th, 11), Color: th.R.Fg2, MaxLines: 1}.Layout(gtx, th, id)
			})
			if codeDims.Size.X > gtx.Dp(40) {
				place(gtx, image.Pt(right-pad/2-codeDims.Size.X, (size.Y-codeDims.Size.Y)/2), code)
			}
		}
		return layout.Dimensions{Size: size}
	})
}

// layoutUse is the Model section of a harness Oni does not run on: who
// answers now, and the plaque that hands the asks to this one.
func (p *Page) layoutUse(gtx layout.Context, env *pages.Env, h wire.Harness) layout.Dimensions {
	th, v := env.Th, &p.work.model
	use := p.reg.slot(h.ID, slotUse)
	var blocked string
	switch {
	case !h.Installed:
		blocked = i18n.Tf("%s is not installed, so it cannot answer.", h.Name)
	case h.Connected != wire.ConnectedYes:
		blocked = i18n.Tf("Connect %s first: without Oni's skill it does not know Oni's tools.", h.Name)
	}
	// a plaque drawn waiting still hears a press: it takes the reader to what has to happen first
	if v.use.Clicked(gtx) {
		switch {
		case blocked == "":
			p.use(env, h)
		case h.Installed:
			gtx.Execute(key.FocusCmd{Tag: &p.work.connection.connect.Clickable})
		default:
			gtx.Execute(key.FocusCmd{Tag: &p.work.connection.check.Clickable})
		}
	}
	now := i18n.Tf("Oni has no harness to run its asks on. Choose %s and it answers them.", h.Name)
	if chosen, ok := p.reg.find(p.reg.chosen); ok {
		now = i18n.Tf("Oni runs its asks on %s. Hand them to %s and it answers from the next one on, on the same model if it offers it.", chosen.Name, h.Name)
	}
	// one consequential act per pane: while Connect is still the act to take, this one waits as a tonal plate
	v.use.Kind, v.use.Label, v.use.Busy = widgets.Primary(blocked == ""), i18n.T("Use this harness for Oni"), use.busy
	var reason layout.Widget
	if blocked != "" {
		reason = func(gtx layout.Context) layout.Dimensions {
			return column(gtx, gap(th.Sp.S2), prose(th, th.T.Detail, th.R.Fg2, blocked))
		}
	}
	return column(gtx,
		prose(th, th.T.Body, th.R.Fg2, now), gap(th.Sp.S3),
		func(gtx layout.Context) layout.Dimensions { return widgets.Action(gtx, th, &v.use) },
		reason, fault(th, use.failure),
	)
}

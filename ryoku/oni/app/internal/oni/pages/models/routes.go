package models

import (
	"image"
	"slices"
	"strings"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

// routesTab is the Routes tab: the routes in a list pane, and the chosen
// one's ordered models in a work pane.
type routesTab struct {
	add   widgets.Opener
	list  rowList
	split split
	retry kit.Plaque
	lock  lockBanner

	selected string
	scroll   scroller
	rise     anim.Rise
	fresh    bool

	local     kit.Toggle
	localBusy bool
	copyName  kit.IconPlaque
	order     reorder
	finder    finder
	removeAct widgets.Opener
	removing  bool
	err       string

	// known holds what the page has read about the models routes name
	known map[string]wire.Model
	asked map[string]bool
	// learnt is the daemon's state the models were last read under
	learnt string

	form    routeForm
	decider deciderPane
	deep    string
	// deeper marks a route still waiting for the list it opens in
	deeper bool
}

func (t *routesTab) open(rest string) { t.deep, t.deeper = rest, true }

func (t *routesTab) action() *kit.Plaque {
	t.add.Kind, t.add.Small, t.add.Icon, t.add.Label = kit.PlaqueTonal, true, iconAdd, i18n.T("New route")
	return &t.add.Plaque
}

func (t *routesTab) choose(id string) {
	if id != t.selected {
		t.selected, t.fresh, t.err = id, true, ""
		t.order.reset()
		t.finder.clear()
		t.scroll.top()
	}
	t.split.open = true
}

// routeMeaning says what a route does, in one sentence.
func routeMeaning(r wire.Route) string {
	if len(r.Targets) > 0 {
		if r.LocalOnly {
			return i18n.T("Oni tries these models in order and takes the first that can answer. Only models on this machine may answer.")
		}
		return i18n.T("Oni tries these models in order and takes the first that can answer.")
	}
	switch r.ID {
	case "fast":
		return i18n.T("Oni picks a light model, the quickest to answer.")
	case "smart":
		return i18n.T("Oni picks a strong model that can answer.")
	case "local":
		return i18n.T("Oni picks among the models on this machine, in the order of its servers, largest first.")
	}
	if r.LocalOnly {
		return i18n.T("Oni picks among the models on this machine, so nothing leaves it.")
	}
	return i18n.T("Oni sorts each request light, standard or strong and picks a model of that class: models on this machine first, then free endpoints. A paid model answers only when it is named.")
}

// learn reads what the Gate knows about the models a route names, all of
// them in one lookup by id, and again when the daemon's state has moved,
// since a model that could not answer may answer now.
func (t *routesTab) learn(env *pages.Env, d *data, ids []string) {
	if d.seen != t.learnt {
		t.learnt, t.asked = d.seen, map[string]bool{}
	}
	var missing []string
	for _, id := range ids {
		if !t.asked[id] {
			t.asked[id] = true
			missing = append(missing, id)
		}
	}
	if len(missing) == 0 {
		return
	}
	env.Conn.GateModels(wire.GateModelsArgs{IDs: missing, Abilities: []string{}}, func(result wire.GateModelsResult, err error) {
		if err != nil {
			for _, id := range missing {
				delete(t.asked, id)
			}
			return
		}
		for _, m := range result.Models {
			t.known[m.ID] = m
		}
	})
}

// save applies a change to a route at once and sends it; a refusal is said
// beside the route and the list is read again so it shows what holds.
func (t *routesTab) save(env *pages.Env, d *data, route wire.Route, done func()) {
	for index := range d.routes.items {
		if d.routes.items[index].ID == route.ID {
			d.routes.items[index] = route
		}
	}
	t.err = ""
	env.Conn.GateRoutePut(route, func(err error) {
		if done != nil {
			done()
		}
		if err != nil {
			t.err = sentence(err)
			d.routes.stale = true
		}
	})
}

func (t *routesTab) Layout(gtx layout.Context, env *pages.Env, d *data) layout.Dimensions {
	th := env.Th
	size := gtx.Constraints.Max
	d.wantRoutes(env.Conn)
	d.wantProviders(env.Conn)
	if t.add.Clicked(gtx) {
		t.form.open(gtx, &t.add.Clickable, t.add.Anchor())
	}
	if id, ok := t.form.saved(); ok {
		d.routes.stale = true
		t.choose(id)
	}
	t.form.Layout(gtx, env, d)
	if !d.routes.loaded {
		return loadingPane(gtx, th, d.routes.err, &t.retry, func() { d.routes.stale, d.routes.err = true, "" })
	}
	if t.deeper {
		t.deeper = false
		switch {
		case t.deep == "new":
			t.form.open(gtx, &t.add.Clickable, nil)
		case t.deep == "decider":
			t.choose(deciderRow)
		case t.deep != "":
			if r, ok := d.route(t.deep); ok {
				t.choose(r.ID)
			}
		}
	}
	// the first row is how Oni decides the class a request needs; the routes follow
	routes := d.routes.items
	at := slices.IndexFunc(routes, func(r wire.Route) bool { return r.ID == t.selected }) + 1
	if t.selected == deciderRow {
		at = 0
	} else if at == 0 && len(routes) > 0 && (t.selected == "" || !d.routes.loading && !d.routes.stale) {
		t.selected, at, t.fresh = routes[0].ID, 1, true
		t.order.reset()
	}
	for index, r := range routes {
		if d.routes.took(r.ID) {
			t.list.Arrive(index + 1)
			t.list.Reveal(index + 1)
		}
	}
	t.list.Heads = append(t.list.Heads[:0], i18n.T("Deciding"), i18n.T("Routes"))
	t.split.Layout(gtx, th, i18n.T("All routes"),
		func(gtx layout.Context) layout.Dimensions {
			return t.list.Layout(gtx, th, len(routes)+1, at, 52, func(gtx layout.Context, index int, chosen bool) layout.Dimensions {
				if index == 0 {
					return deciderEntry(gtx, th, d, chosen)
				}
				return routeRow(gtx, th, routes[index-1], chosen)
			})
		},
		func(gtx layout.Context) layout.Dimensions {
			if t.selected == deciderRow {
				return t.decider.Layout(gtx, env, d)
			}
			r, ok := d.route(t.selected)
			if !ok {
				return widgets.Empty{Icon: iconRoute, Title: i18n.T("No route is open"), Body: i18n.T("Choose a route to see the models it tries, or make one of your own.")}.Layout(gtx, th)
			}
			return t.work(gtx, env, d, r)
		},
	)
	if index, ok := t.list.Chosen(); ok && index <= len(routes) {
		if index == 0 {
			t.choose(deciderRow)
		} else {
			t.choose(routes[index-1].ID)
		}
	}
	return layout.Dimensions{Size: size}
}

func routeRow(gtx layout.Context, th *theme.Theme, r wire.Route, chosen bool) layout.Dimensions {
	size := gtx.Constraints.Max
	semantic.LabelOp(r.Name).Add(gtx.Ops)
	titleInk, quietInk := rowInks(th, chosen)
	order := i18n.T("automatic order")
	if len(r.Targets) > 0 {
		order = modelsWord(len(r.Targets))
	}
	claim := i18n.T("Yours")
	switch {
	case r.Builtin && r.LocalOnly:
		claim = i18n.T("Built in, local only")
	case r.Builtin:
		claim = i18n.T("Built in")
	case r.LocalOnly:
		claim = i18n.T("Yours, local only")
	}
	pad := gtx.Dp(th.Sp.S3)
	free := gtx
	free.Constraints = layout.Constraints{Max: image.Pt(size.X/2, size.Y)}
	claimCall, claimDims := rec(free, func(gtx layout.Context) layout.Dimensions { return line(gtx, th, th.T.Caption, quietInk, claim) })
	text := gtx
	text.Constraints = layout.Constraints{Max: image.Pt(max(0, size.X-2*pad-claimDims.Size.X-gtx.Dp(th.Sp.S2)), size.Y)}
	titleCall, titleDims := rec(text, func(gtx layout.Context) layout.Dimensions { return line(gtx, th, th.T.Label, titleInk, r.Name) })
	factsCall, factsDims := rec(text, func(gtx layout.Context) layout.Dimensions {
		return line(gtx, th, th.T.Mono, quietInk, "oni/"+r.ID+" · "+order)
	})
	top := (size.Y - titleDims.Size.Y - gtx.Dp(2) - factsDims.Size.Y) / 2
	at(gtx, image.Pt(pad, top), titleCall)
	at(gtx, image.Pt(pad, top+titleDims.Size.Y+gtx.Dp(2)), factsCall)
	at(gtx, image.Pt(size.X-pad-claimDims.Size.X, top+(titleDims.Size.Y-claimDims.Size.Y)/2), claimCall)
	return layout.Dimensions{Size: size}
}

// entries are a route's models as rows. waits reports that Kura's lock
// keeps at least one of them from answering; the pane says that once, so
// the rows it holds back do not each repeat it.
func (t *routesTab) entries(env *pages.Env, d *data, r wire.Route) (entries []entry, waits bool) {
	entries = make([]entry, len(r.Targets))
	t.learn(env, d, r.Targets)
	for index, id := range r.Targets {
		e := entry{id: id, name: id, note: id}
		if m, ok := t.known[id]; ok {
			e.name, e.dim = m.Name, !m.Available
			p, _ := d.provider(m.Provider)
			switch {
			case env.Snap.Gate.KuraLocked && p.Enabled && p.KeyState == keyLocked:
				waits = true
			case m.Reason != "":
				e.note = id + " · " + m.Reason
			}
		}
		entries[index] = e
	}
	return entries, waits
}

func (t *routesTab) work(gtx layout.Context, env *pages.Env, d *data, r wire.Route) layout.Dimensions {
	th := env.Th
	if t.known == nil {
		t.known, t.asked = map[string]wire.Model{}, map[string]bool{}
	}
	if t.fresh {
		t.fresh = false
		t.rise.Start(gtx)
	}
	asked := "oni/" + r.ID
	if t.copyName.Clicked(gtx) {
		copyText(gtx, asked)
		env.Toast(i18n.Tf("%s is on the clipboard.", asked))
	}
	if !t.localBusy {
		t.local.Value = r.LocalOnly
	}

	t.order.Update(gtx)
	if from, to, ok := t.order.Moved(); ok && from < len(r.Targets) && to < len(r.Targets) {
		next := r
		next.Targets = slices.Clone(r.Targets)
		moved := next.Targets[from]
		next.Targets = slices.Insert(slices.Delete(next.Targets, from, from+1), to, moved)
		t.save(env, d, next, nil)
		r = next
	}
	if index, ok := t.order.Removed(); ok && index < len(r.Targets) {
		next := r
		next.Targets = slices.Delete(slices.Clone(r.Targets), index, index+1)
		t.save(env, d, next, nil)
		r = next
	}
	if m, ok := t.finder.Picked(); ok && !slices.Contains(r.Targets, m.ID) {
		next := r
		next.Targets = append(slices.Clone(r.Targets), m.ID)
		t.known[m.ID] = m
		t.save(env, d, next, nil)
		r = next
	}
	if t.removeAct.Clicked(gtx) {
		env.Confirm(pages.Confirm{
			Title:  i18n.Tf("Remove the route %s?", r.Name),
			From:   t.removeAct.Anchor(),
			Body:   i18n.Tf("A client or harness that asks for %s will be told the route is gone.", asked),
			Action: i18n.T("Remove route"), Danger: true,
			Do: func() {
				t.removing, t.err = true, ""
				env.Conn.GateRouteRemove(r.ID, func(err error) {
					t.removing = false
					if err != nil {
						t.err = sentence(err)
						return
					}
					d.routes.stale = true
				})
			},
		})
	}

	entries, waits := t.entries(env, d, r)
	header := func(gtx layout.Context) layout.Dimensions {
		return column(gtx, th.Sp.S2,
			func(gtx layout.Context) layout.Dimensions { return line(gtx, th, th.T.Sentence, th.R.Fg, r.Name) },
			func(gtx layout.Context) layout.Dimensions {
				// the copy button sits at the end of the name it copies
				text, textDims := rec(gtx, func(gtx layout.Context) layout.Dimensions {
					return line(gtx, th, mono(th, 11), th.R.Fg2, i18n.Tf("A harness asks for it as %s", asked))
				})
				t.copyName.Kind, t.copyName.Small, t.copyName.Icon, t.copyName.Description = kit.PlaqueQuiet, true, iconCopy, i18n.Tf("Copy %s", asked)
				free := gtx
				free.Constraints.Min = image.Point{}
				button, buttonDims := rec(free, func(gtx layout.Context) layout.Dimensions { return t.copyName.Layout(gtx, th) })
				height := max(textDims.Size.Y, buttonDims.Size.Y)
				at(gtx, image.Pt(0, (height-textDims.Size.Y)/2), text)
				at(gtx, image.Pt(textDims.Size.X+gtx.Dp(th.Sp.S1), (height-buttonDims.Size.Y)/2), button)
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, height)}
			},
			func(gtx layout.Context) layout.Dimensions {
				return wrap(gtx, th, th.T.Detail, th.R.Fg2, routeMeaning(r))
			},
			func(gtx layout.Context) layout.Dimensions { return problem(gtx, th, t.err) },
		)
	}
	order := func(gtx layout.Context) layout.Dimensions {
		if len(r.Targets) == 0 {
			return column(gtx, th.Sp.S1,
				func(gtx layout.Context) layout.Dimensions {
					return line(gtx, th, th.T.Body, th.R.Fg, i18n.T("Automatic order"))
				},
				func(gtx layout.Context) layout.Dimensions {
					return wrap(gtx, th, th.T.Detail, th.R.Fg2, i18n.T("No model is named, so Oni chooses each time. Add a model below to set the order yourself."))
				},
			)
		}
		return t.order.Layout(gtx, th, entries)
	}
	find := func(gtx layout.Context) layout.Dimensions {
		return t.finder.Layout(gtx, env, func(id string) bool { return slices.Contains(r.Targets, id) })
	}
	type part struct {
		title string
		body  layout.Widget
	}
	sections := []part{{i18n.T("Order"), order}, {i18n.T("Add a model"), find}}
	if !r.Builtin {
		sections = append(sections, part{i18n.T("This route"), func(gtx layout.Context) layout.Dimensions {
			return column(gtx, th.Sp.S4,
				func(gtx layout.Context) layout.Dimensions {
					dims := spread(gtx, th,
						func(gtx layout.Context) layout.Dimensions {
							return wrap(gtx, th, th.T.Detail, th.R.Fg2, i18n.T("With local only on, a model that is not on this machine is skipped, so nothing leaves it."))
						},
						func(gtx layout.Context) layout.Dimensions {
							t.local.Label = i18n.T("Local only")
							return t.local.Layout(gtx, th)
						},
					)
					if t.local.Changed() {
						if t.localBusy {
							t.local.Value = !t.local.Value
						} else {
							next := r
							next.LocalOnly = t.local.Value
							t.localBusy = true
							t.save(env, d, next, func() { t.localBusy = false })
						}
					}
					return dims
				},
				func(gtx layout.Context) layout.Dimensions {
					t.removeAct.Kind, t.removeAct.Small, t.removeAct.Icon, t.removeAct.Label, t.removeAct.Busy = kit.PlaqueDangerLine, true, iconDelete, i18n.T("Remove route"), t.removing
					gtx.Constraints.Min = image.Point{}
					return t.removeAct.Layout(gtx, th)
				},
			)
		}})
	}
	parts := []layout.Widget{header}
	if waits {
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return t.lock.Layout(gtx, env, i18n.T("Kura is locked, so the models here that need a key are skipped until it is unlocked."))
		})
	}
	for index, s := range sections {
		parts = append(parts, section(th, s.title, index+1, len(sections), s.body))
	}
	opacity, shift := t.rise.Value(gtx)
	fade := paint.PushOpacity(gtx.Ops, opacity)
	move := op.Offset(image.Pt(int(shift+.5), 0)).Push(gtx.Ops)
	dims := t.scroll.Layout(gtx, th, th.Sp.S4, parts...)
	move.Pop()
	fade.Pop()
	return dims
}

// routeForm makes a route of the reader's own.
type routeForm struct {
	dialog kit.Dialog
	name   kit.TextField
	cancel kit.Plaque
	save   kit.Plaque
	need   need
	busy   bool
	err    string
	focus  bool
	id     string
	done   bool
}

func (f *routeForm) open(gtx layout.Context, opener any, from *widgets.Anchor) {
	f.name.SetText("")
	f.err, f.busy, f.focus = "", false, true
	f.need.reset()
	f.dialog.Open, f.dialog.Opener = true, opener
	widgets.Grow(gtx, &f.dialog, from)
	gtx.Execute(layoutAgain)
}

func (f *routeForm) saved() (string, bool) {
	done := f.done
	f.done = false
	return f.id, done
}

// routeID makes the name a harness asks for out of the name the reader gave.
func routeID(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		case b.Len() > 0 && !dash:
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.TrimRight(b.String(), "-")
}

func (f *routeForm) Layout(gtx layout.Context, env *pages.Env, d *data) {
	th := env.Th
	if f.cancel.Clicked(gtx) {
		f.dialog.Dismiss(gtx)
	}
	name := strings.TrimSpace(f.name.Text())
	id := routeID(name)
	missing := ""
	if id == "" {
		missing = i18n.T("Give the route a name with a letter or a digit in it.")
	}
	if (f.save.Clicked(gtx) || submitted(gtx, &f.name.Editor)) && f.dialog.Open && !f.busy {
		switch _, taken := d.route(id); {
		case f.need.holds(gtx, missing, f.name.Focus):
		case taken:
			f.err = i18n.Tf("There is already a route that is asked for as oni/%s.", id)
		default:
			f.busy, f.err = true, ""
			env.Conn.GateRoutePut(wire.Route{ID: id, Name: name, Targets: []string{}}, func(err error) {
				f.busy = false
				if err != nil {
					f.err = sentence(err)
					return
				}
				f.id, f.done = id, true
				f.dialog.Open = false
			})
		}
	}
	if f.focus && f.dialog.Open {
		f.focus = false
		f.name.Focus(gtx)
	}
	env.Dialog(func(gtx layout.Context) layout.Dimensions {
		f.name.Label, f.name.Placeholder = i18n.T("Name"), i18n.T("Night shift")
		f.cancel.Kind, f.cancel.Label = kit.PlaqueQuiet, i18n.T("Cancel")
		f.save.Kind, f.save.Label, f.save.Busy = widgets.Primary(missing == ""), i18n.T("Make route"), f.busy
		asked := i18n.T("A harness asks for a route by the name Oni makes from this one.")
		if id != "" {
			asked = i18n.Tf("A harness will ask for it as oni/%s.", id)
		}
		return f.dialog.Layout(gtx, th, i18n.T("New route"),
			func(gtx layout.Context) layout.Dimensions {
				return dialogBody(gtx, th,
					func(gtx layout.Context) layout.Dimensions {
						return wrap(gtx, th, th.T.Body, th.R.Fg2, i18n.T("A route is a list of models Oni tries in order. It starts empty, in automatic order, and you add models to it next."))
					},
					func(gtx layout.Context) layout.Dimensions { return f.name.Layout(gtx, th) },
					func(gtx layout.Context) layout.Dimensions { return wrap(gtx, th, mono(th, 11), th.R.Fg2, asked) },
					func(gtx layout.Context) layout.Dimensions {
						if f.err != "" {
							return problem(gtx, th, f.err)
						}
						return wanted(gtx, th, f.need.said(missing))
					},
				)
			},
			func(gtx layout.Context) layout.Dimensions { return f.cancel.Layout(gtx, th) },
			func(gtx layout.Context) layout.Dimensions { return widgets.Action(gtx, th, &f.save) },
		)
	})
}

package helper

import (
	"image"
	"slices"
	"strings"

	"gioui.org/layout"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"

	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

// actions is the menu: the rows that come with Oni Helper, the ones the
// person saved, and what is pinned to the pill.
type actions struct {
	add    widgets.Opener
	rows   []actionRow
	editor editor
	fail   string
}

type actionRow struct {
	read, write chip
	edit        kit.IconPlaque
	remove      kit.IconPlaque
}

// pinsOf are the pins of one kind of text, in their order.
func (p *Page) pinsOf(mode string) []string {
	if mode == wire.HelperModeWrite {
		return p.d.settings.PinsWrite
	}
	return p.d.settings.PinsRead
}

// titleOfAction names an action by its id; the id itself when it is unknown.
func (p *Page) titleOfAction(id string) string {
	for _, a := range p.d.actions {
		if a.ID == id {
			return a.Title
		}
	}
	return id
}

// togglePin pins an action to the pill, or takes it off. The last pin of a
// kind stays, and a kind holds no more than the daemon allows.
func (p *Page) togglePin(env *pages.Env, mode, id string) {
	pins := slices.Clone(p.pinsOf(mode))
	at := slices.Index(pins, id)
	switch {
	case at >= 0 && len(pins) > 1:
		pins = slices.Delete(pins, at, at+1)
	case at < 0 && len(pins) < wire.HelperPinsMax:
		pins = append(pins, id)
	default:
		return
	}
	key := wire.SettingHelperPinsRead
	if mode == wire.HelperModeWrite {
		p.d.settings.PinsWrite = pins
		key = wire.SettingHelperPinsWrite
	} else {
		p.d.settings.PinsRead = pins
	}
	p.patch(env, key, pins)
}

func modeWords(mode string) string {
	switch mode {
	case wire.HelperModeWrite:
		return i18n.T("Text you can change")
	case wire.HelperModeBoth:
		return i18n.T("Any text")
	}
	return i18n.T("Text you read")
}

func (p *Page) layoutActions(gtx layout.Context, env *pages.Env) layout.Dimensions {
	th, d, a := env.Th, &p.d, &p.actions
	if !d.haveActions {
		return column(gtx, prose(th, th.T.Body, th.R.Fg2, i18n.T("Reading the actions.")))
	}
	if a.add.Clicked(gtx) {
		a.editor.show(gtx, p, nil, a.add.Anchor())
	}
	if len(a.rows) < len(d.actions) {
		a.rows = append(a.rows, make([]actionRow, len(d.actions)-len(a.rows))...)
	}
	names := func(mode string) string {
		var out []string
		for _, id := range p.pinsOf(mode) {
			out = append(out, p.titleOfAction(id))
		}
		return strings.Join(out, " · ")
	}
	a.add.Kind, a.add.Icon, a.add.Label = kit.PlaqueLine, look.Icon.Add, i18n.T("Add action")
	parts := []layout.Widget{
		prose(th, th.T.Body, th.R.Fg2, i18n.Tf("Pins are the buttons shown first on the pill: up to %d for text you read and %d for text you can change. The last pin of each stays.", wire.HelperPinsMax, wire.HelperPinsMax)),
		gap(th.Sp.S3),
		func(gtx layout.Context) layout.Dimensions {
			return column(gtx,
				beside(th.Sp.S3, line(th, th.T.Caption, th.R.Fg2, i18n.T("Reading")), line(th, th.T.Detail, th.R.Fg, names(wire.HelperModeRead))),
				gap(th.Sp.S1),
				beside(th.Sp.S3, line(th, th.T.Caption, th.R.Fg2, i18n.T("Writing")), line(th, th.T.Detail, th.R.Fg, names(wire.HelperModeWrite))),
			)
		},
		gap(th.Sp.S3),
		func(gtx layout.Context) layout.Dimensions { return a.add.Layout(gtx, th) },
		gap(th.Sp.S2),
		fault(th, a.fail),
	}
	for index, action := range d.actions {
		parts = append(parts, p.layoutAction(env, &a.rows[index], action, index == 0))
	}
	return column(gtx, parts...)
}

func (p *Page) layoutAction(env *pages.Env, row *actionRow, action wire.HelperAction, first bool) layout.Widget {
	th := env.Th
	return func(gtx layout.Context) layout.Dimensions {
		reads := action.Mode == wire.HelperModeRead || action.Mode == wire.HelperModeBoth
		writes := action.Mode == wire.HelperModeWrite || action.Mode == wire.HelperModeBoth
		if row.read.Clicked(gtx) {
			p.togglePin(env, wire.HelperModeRead, action.ID)
		}
		if row.write.Clicked(gtx) {
			p.togglePin(env, wire.HelperModeWrite, action.ID)
		}
		if row.edit.Clicked(gtx) {
			p.actions.editor.show(gtx, p, &action, nil)
		}
		if row.remove.Clicked(gtx) {
			id := action.ID
			conn.Call(env.Conn, wire.OpHelperActionRemove, wire.IDArgs{ID: id}, func(_ wire.Empty, err error) {
				if err != nil {
					p.actions.fail = sentence(err)
					return
				}
				env.Toast(i18n.Tf("Removed %s.", action.Title))
				p.reload(env)
			})
		}
		detail := modeWords(action.Mode)
		if action.Kind == wire.HelperKindSaved {
			detail = i18n.T("Saved") + " · " + detail
		}
		pinned := func(mode string) bool { return slices.Contains(p.pinsOf(mode), action.ID) }
		var controls []layout.Widget
		if reads {
			controls = append(controls, func(gtx layout.Context) layout.Dimensions {
				on := pinned(wire.HelperModeRead)
				if !on && len(p.pinsOf(wire.HelperModeRead)) >= wire.HelperPinsMax || on && len(p.pinsOf(wire.HelperModeRead)) <= 1 {
					gtx = gtx.Disabled()
				}
				return row.read.layout(gtx, th, i18n.T("Read"), i18n.Tf("Pin %s for text you read", action.Title), on)
			})
		}
		if writes {
			controls = append(controls, func(gtx layout.Context) layout.Dimensions {
				on := pinned(wire.HelperModeWrite)
				if !on && len(p.pinsOf(wire.HelperModeWrite)) >= wire.HelperPinsMax || on && len(p.pinsOf(wire.HelperModeWrite)) <= 1 {
					gtx = gtx.Disabled()
				}
				return row.write.layout(gtx, th, i18n.T("Write"), i18n.Tf("Pin %s for text you can change", action.Title), on)
			})
		}
		if action.Kind == wire.HelperKindSaved {
			controls = append(controls,
				func(gtx layout.Context) layout.Dimensions {
					row.edit.Icon, row.edit.Kind, row.edit.Small = look.Icon.Rename, kit.PlaqueQuiet, true
					row.edit.Description = i18n.Tf("Edit %s", action.Title)
					return row.edit.Layout(gtx, th)
				},
				func(gtx layout.Context) layout.Dimensions {
					row.remove.Icon, row.remove.Kind, row.remove.Small = look.Icon.Delete, kit.PlaqueQuiet, true
					row.remove.Description = i18n.Tf("Remove %s", action.Title)
					return row.remove.Layout(gtx, th)
				})
		}
		icon := actionIcon(action.Icon)
		title := func(gtx layout.Context) layout.Dimensions {
			side := gtx.Dp(18)
			call := iconCall(gtx, icon, 18, th.R.Fg2)
			gap := gtx.Dp(th.Sp.S2)
			gtx.Constraints.Max.X = max(0, gtx.Constraints.Max.X-side-gap)
			text, dims := record(gtx, line(th, th.T.Row, th.R.Fg, action.Title))
			height := max(side, dims.Size.Y)
			place(gtx, image.Pt(0, (height-side)/2), call)
			place(gtx, image.Pt(side+gap, (height-dims.Size.Y)/2), text)
			return layout.Dimensions{Size: image.Pt(side+gap+dims.Size.X, height)}
		}
		indent := layout.Inset{Left: 18 + th.Sp.S2}
		note := line(th, th.T.Caption, th.R.Fg2, detail)
		return listRow(gtx, th, first, title, func(gtx layout.Context) layout.Dimensions {
			return indent.Layout(gtx, note)
		}, controls...)
	}
}

// editor is the dialog that adds a saved action or changes one.
type editor struct {
	dialog kit.Dialog
	// editing is the action being changed, empty when a new one is added
	editing string
	title   kit.TextField
	prompt  kit.TextField
	mode    kit.Segmented
	save    kit.Plaque
	cancel  kit.Plaque
	busy    bool
	err     string
	focus   bool
}

var modeOrder = []string{wire.HelperModeRead, wire.HelperModeWrite, wire.HelperModeBoth}

func (e *editor) show(gtx layout.Context, p *Page, action *wire.HelperAction, from *widgets.Anchor) {
	e.err, e.busy, e.focus, e.editing = "", false, true, ""
	e.title.SetText("")
	e.prompt.SetText("")
	e.mode.Selected = 0
	if action != nil {
		e.editing = action.ID
		e.title.SetText(action.Title)
		e.prompt.SetText(strings.ReplaceAll(strings.TrimSuffix(strings.TrimSpace(action.Prompt), "{{content}}"), "\n", " "))
		e.mode.Selected = max(0, slices.Index(modeOrder, action.Mode))
	}
	e.dialog.Open = true
	if from != nil {
		widgets.Grow(gtx, &e.dialog, from)
	} else {
		widgets.Rise(&e.dialog)
	}
}

func (e *editor) layout(gtx layout.Context, env *pages.Env, p *Page) layout.Dimensions {
	th := env.Th
	if !e.dialog.Open {
		return e.dialog.Layout(gtx, th, "", nil)
	}
	e.mode.Labels = []string{i18n.T("Read"), i18n.T("Write"), i18n.T("Both")}
	titleText, promptText := strings.TrimSpace(e.title.Text()), strings.TrimSpace(e.prompt.Text())
	missing := ""
	switch {
	case titleText == "":
		missing = i18n.T("Give the action a title first.")
	case promptText == "":
		missing = i18n.T("Say what the action should do with the text.")
	}
	if e.cancel.Clicked(gtx) {
		e.dialog.Dismiss(gtx)
	}
	typed := submitted(gtx, &e.title.Editor) || submitted(gtx, &e.prompt.Editor)
	if (e.save.Clicked(gtx) || typed) && !e.busy && missing == "" {
		e.submit(env, p, titleText, promptText, modeOrder[e.mode.Selected])
	}
	if e.focus {
		e.focus = false
		e.title.Focus(gtx)
	}
	heading := i18n.T("New action")
	if e.editing != "" {
		heading = i18n.T("Change action")
	}
	e.title.Label, e.title.Placeholder = i18n.T("Title"), i18n.T("Fix my tone")
	e.prompt.Label, e.prompt.Placeholder = i18n.T("What it does with the text"), i18n.T("Make this friendlier without changing what it says")
	e.prompt.Help = i18n.T("The selection is added after what you write, as material to work on.")
	e.cancel.Kind, e.cancel.Label = kit.PlaqueQuiet, i18n.T("Cancel")
	e.save.Kind, e.save.Label, e.save.Busy = widgets.Primary(missing == ""), i18n.T("Save action"), e.busy
	return e.dialog.Layout(gtx, th, heading,
		func(gtx layout.Context) layout.Dimensions {
			return column(gtx,
				func(gtx layout.Context) layout.Dimensions { return e.title.Layout(gtx, th) }, gap(th.Sp.S3),
				func(gtx layout.Context) layout.Dimensions { return e.prompt.Layout(gtx, th) }, gap(th.Sp.S3),
				line(th, th.T.Detail, th.R.Fg2, i18n.T("Offered for")), gap(th.Sp.S1),
				func(gtx layout.Context) layout.Dimensions { return e.mode.Layout(gtx, th) }, gap(th.Sp.S2),
				func(gtx layout.Context) layout.Dimensions {
					if e.err != "" {
						return prose(th, th.T.Detail, th.R.Jasper, e.err)(gtx)
					}
					return layout.Dimensions{}
				},
			)
		},
		func(gtx layout.Context) layout.Dimensions { return e.cancel.Layout(gtx, th) },
		func(gtx layout.Context) layout.Dimensions { return widgets.Action(gtx, th, &e.save) },
	)
}

// submit keeps the action. A change keeps a new action and takes the old
// one away, with the pins moved to the new one, since the daemon names a
// saved action once.
func (e *editor) submit(env *pages.Env, p *Page, title, prompt, mode string) {
	e.busy, e.err = true, ""
	old := e.editing
	conn.Call(env.Conn, wire.OpHelperActionSave, wire.HelperActionSaveArgs{Title: title, Prompt: prompt, Mode: mode},
		func(saved wire.HelperAction, err error) {
			if err != nil {
				e.busy, e.err = false, sentence(err)
				return
			}
			finish := func() {
				e.busy = false
				e.dialog.Open = false
				p.reload(env)
			}
			if old == "" {
				finish()
				return
			}
			for _, kind := range []string{wire.HelperModeRead, wire.HelperModeWrite} {
				pins := slices.Clone(p.pinsOf(kind))
				if at := slices.Index(pins, old); at >= 0 {
					if saved.Mode == kind || saved.Mode == wire.HelperModeBoth {
						pins[at] = saved.ID
					} else if len(pins) > 1 {
						pins = slices.Delete(pins, at, at+1)
					} else {
						continue
					}
					key := wire.SettingHelperPinsRead
					if kind == wire.HelperModeWrite {
						key = wire.SettingHelperPinsWrite
					}
					env.Conn.SettingsPatch(key, pins, nil)
				}
			}
			conn.Call(env.Conn, wire.OpHelperActionRemove, wire.IDArgs{ID: old}, func(_ wire.Empty, err error) { finish() })
		})
}

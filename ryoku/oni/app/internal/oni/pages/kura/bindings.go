package kura

import (
	"image"
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

// The two modes of a binding, in the order the control shows them: the
// same words and order as the rules on the Approvals page.
var modes = [...]string{wire.ModeAsk, wire.ModeAllow}

// The ways a value goes on a request and the methods a host binding may
// name, in the order their controls show them.
var (
	attachTypes = [...]string{"bearer", "header", "basic", "query", "cloudflare"}
	methodNames = [...]string{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"}
)

func modeLabels() []string {
	return []string{i18n.T("Ask first"), i18n.T("Allow")}
}

func bindingIcon(kind string) *widget.Icon {
	switch kind {
	case bindProgram:
		return iconProgram
	case bindWindow:
		return iconWindow
	}
	return iconHost
}

// bindRow is the controls of one binding's line.
type bindRow struct {
	mode         kit.Segmented
	edit, remove widgets.IconOpener
}

// places is the "Where it may be used" part of an item: its bindings as
// lines, each with its mode, and the way to add one.
type places struct {
	rows    map[string]*bindRow
	add     widgets.Opener
	problem string
}

// saveBindings sends an item's bindings to the keeper, with everything
// else the keeper would otherwise clear left as it stands. When Kura closed
// in this window while the save was out, the page that asked is gone, so a
// failure is said where it is still seen.
func (p *Page) saveBindings(item wire.Item, bindings []wire.Binding, done func(error)) {
	env := p.env
	gen := p.d.gen
	env.Conn.KuraItemPut(wire.ItemInput{
		ID: item.ID, Kind: item.Kind, Set: item.Set, Provider: item.Provider, Note: item.Note, Bindings: bindings,
	}, func(saved wire.Item, err error) {
		if gen != p.d.gen {
			if err != nil {
				env.Toast(i18n.Tf("Kura closed in this window before the places of %s were saved, so they did not change: %s", item.Name, sentence(err)))
			}
			return
		}
		if err == nil {
			p.d.put(saved)
		}
		p.d.reload(env.Conn)
		done(err)
	})
}

func (pl *places) Layout(gtx layout.Context, p *Page, item wire.Item) layout.Dimensions {
	th := p.env.Th
	if pl.rows == nil {
		pl.rows = map[string]*bindRow{}
	}
	if pl.add.Clicked(gtx) {
		p.bind.start(gtx, &pl.add.Clickable, pl.add.Anchor(), item, nil)
	}
	pl.add.Kind, pl.add.Label, pl.add.Icon, pl.add.Small = kit.PlaqueTonal, i18n.T("Add a place"), iconAdd, true

	parts := make([]layout.Widget, 0, len(item.Bindings)+3)
	if len(item.Bindings) == 0 {
		parts = append(parts, prose(th, th.T.Body, th.R.Fg2, i18n.T("Bound nowhere yet. Until it is, every use asks for your passphrase in Kura's own window.")))
	}
	for index, binding := range item.Bindings {
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return pl.layoutRow(gtx, p, item, index, binding)
		})
	}
	parts = append(parts,
		problem(th, pl.problem),
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 18}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return row(gtx, func(gtx layout.Context) layout.Dimensions { return pl.add.Layout(gtx, th) })
			})
		},
	)
	return kit.SlabContent(gtx, th, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return stack(gtx, parts...)
	})
}

// layoutRow is one binding: where, how, and what a use there needs.
func (pl *places) layoutRow(gtx layout.Context, p *Page, item wire.Item, index int, b wire.Binding) layout.Dimensions {
	th := p.env.Th
	state := pl.rows[b.ID]
	if state == nil {
		state = &bindRow{}
		pl.rows[b.ID] = state
	}
	if choice, ok := state.mode.Changed(); ok && b.Kind != bindWindow {
		next := slices.Clone(item.Bindings)
		next[index].Mode = modes[choice]
		// shown at once; the keeper's answer confirms it or puts the old mode back
		changed := item
		changed.Bindings = next
		p.d.put(changed)
		pl.problem = ""
		p.saveBindings(item, next, func(err error) { pl.problem = sentence(err) })
	}
	if state.edit.Clicked(gtx) {
		p.bind.start(gtx, &state.edit.Clickable, state.edit.Anchor(), item, &b)
	}
	if state.remove.Clicked(gtx) {
		title := bindingTitle(b)
		p.env.Confirm(pages.Confirm{
			From:   state.remove.Anchor(),
			Title:  i18n.Tf("Unbind %s?", title),
			Body:   i18n.Tf("%s stays in Kura. A use at %s will ask for your passphrase again.", item.Name, title),
			Action: i18n.T("Unbind"), Danger: true,
			Do: func() {
				next := slices.DeleteFunc(slices.Clone(item.Bindings), func(other wire.Binding) bool { return other.ID == b.ID })
				pl.problem = ""
				p.saveBindings(item, next, func(err error) { pl.problem = sentence(err) })
			},
		})
	}
	state.mode.Labels = modeLabels()
	state.mode.Selected = max(0, slices.Index(modes[:], b.Mode))
	state.edit.Kind, state.edit.Icon, state.edit.Small = kit.PlaqueQuiet, iconEdit, true
	state.edit.Description = i18n.Tf("Change %s", bindingTitle(b))
	state.remove.Kind, state.remove.Icon, state.remove.Small = kit.PlaqueQuiet, iconDelete, true
	state.remove.Description = i18n.Tf("Unbind %s", bindingTitle(b))

	width := gtx.Constraints.Max.X
	top := 0
	if index > 0 {
		top = gtx.Dp(th.Sp.S3)
		fill(gtx, image.Rect(0, top/2, width, top/2+1), th.R.Line())
		top += gtx.Dp(1)
	}
	controls, controlDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if b.Kind == bindWindow {
					return caps(th, i18n.T("Always asks first"))(gtx)
				}
				return state.mode.Layout(gtx, th)
			}),
			gapX(th.Sp.S2),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return state.edit.Layout(gtx, th) }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return state.remove.Layout(gtx, th) }),
		)
	})
	iconSide := gtx.Dp(18)
	textX := iconSide + gtx.Dp(th.Sp.S3)
	// beside the words when the line is wide enough to keep them readable, under them when not
	beside := width-textX-controlDims.Size.X-gtx.Dp(th.Sp.S4) >= gtx.Dp(220)
	textWidth := width - textX
	if beside {
		textWidth -= controlDims.Size.X + gtx.Dp(th.Sp.S4)
	}
	text, textDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = max(0, textWidth)
		return stack(gtx,
			func(gtx layout.Context) layout.Dimensions {
				return kit.Label{Style: mono(th, 12), Color: th.R.Fg, MaxLines: 2}.Layout(gtx, th, bindingTitle(b))
			},
			prose(th, th.T.Caption, th.R.Fg2, bindingFacts(b)),
		)
	})
	height := textDims.Size.Y
	if beside {
		height = max(height, controlDims.Size.Y)
	}
	total := height
	if !beside {
		total += gtx.Dp(th.Sp.S2) + controlDims.Size.Y
	}
	offset := op.Offset(image.Pt(0, top+(min(height, gtx.Dp(36))-iconSide)/2)).Push(gtx.Ops)
	icon(bindingIcon(b.Kind), 18, th.R.Fg2)(gtx)
	offset.Pop()
	place(gtx, image.Pt(textX, top+(height-textDims.Size.Y)/2), text)
	if beside {
		place(gtx, image.Pt(width-controlDims.Size.X, top+(height-controlDims.Size.Y)/2), controls)
	} else {
		place(gtx, image.Pt(textX, top+height+gtx.Dp(th.Sp.S2)), controls)
	}
	return layout.Dimensions{Size: image.Pt(width, top+total)}
}

// bindDialog adds a place to an item or changes one.
type bindDialog struct {
	dialog kit.Dialog
	scroll widgets.List

	item    wire.Item
	editing string
	offered []string
	kind    string

	kindPick                          kit.Segmented
	host, path, header, prefix, query kit.TextField
	attach                            kit.Segmented
	methods                           [len(methodNames)]kit.Plaque
	chosen                            [len(methodNames)]bool
	more                              kit.Disclosure
	moreToggle                        kit.Plaque
	plain, private                    kit.Toggle
	program                           kit.TextField
	appID, title                      kit.TextField
	mode                              kit.Segmented
	ok, cancel                        kit.Plaque

	busy    bool
	problem string
	// aim counts the frames since opening, for the one on which the field
	// for the place takes the focus.
	aim int
}

// start opens the dialog for a new place on item, or for one it has.
func (d *bindDialog) start(gtx layout.Context, opener any, from *widgets.Anchor, item wire.Item, existing *wire.Binding) {
	*d = bindDialog{dialog: d.dialog, scroll: d.scroll, item: item}
	d.offered = []string{bindHost, bindProgram}
	if item.Kind == kindLogin {
		d.offered = []string{bindWindow, bindHost}
	}
	d.kind = d.offered[0]
	d.mode.Selected = slices.Index(modes[:], wire.ModeAsk)
	if item.Kind == kindLogin {
		d.attach.Selected = slices.Index(attachTypes[:], "basic")
	}
	if existing != nil {
		b := *existing
		d.editing, d.kind = b.ID, b.Kind
		d.host.SetText(b.Host)
		d.path.SetText(b.PathPrefix)
		d.program.SetText(b.Program)
		d.appID.SetText(b.AppID)
		d.title.SetText(b.Title)
		d.attach.Selected = max(0, slices.Index(attachTypes[:], b.Attach.Type))
		switch b.Attach.Type {
		case "header":
			d.header.SetText(b.Attach.Name)
			d.prefix.SetText(b.Attach.Prefix)
		case "query":
			d.query.SetText(b.Attach.Name)
		}
		for i, name := range methodNames {
			d.chosen[i] = slices.Contains(b.Methods, name)
		}
		d.plain.Value, d.private.Value = b.AllowHTTP, b.AllowPrivate
		d.more.Open = len(b.Methods) > 0 || b.PathPrefix != "" || b.AllowHTTP || b.AllowPrivate
		d.mode.Selected = max(0, slices.Index(modes[:], b.Mode))
	}
	d.kindPick.Selected = max(0, slices.Index(d.offered, d.kind))
	d.dialog.Opener, d.dialog.Open = opener, true
	widgets.Grow(gtx, &d.dialog, from)
}

func (d *bindDialog) close() { d.dialog.Open = false }

// binding reads the fields into the binding they describe.
func (d *bindDialog) binding() wire.Binding {
	b := wire.Binding{ID: d.editing, Kind: d.kind, Mode: modes[d.mode.Selected], Methods: []string{}}
	switch d.kind {
	case bindProgram:
		b.Program = strings.TrimSpace(d.program.Text())
	case bindWindow:
		b.Mode = wire.ModeAsk
		b.AppID, b.Title = strings.TrimSpace(d.appID.Text()), strings.TrimSpace(d.title.Text())
	default:
		host, plain := placeOf(d.host.Text())
		b.Host, b.PathPrefix = host, strings.TrimSpace(d.path.Text())
		b.Attach.Type = attachTypes[d.attach.Selected]
		switch b.Attach.Type {
		case "header":
			b.Attach.Name, b.Attach.Prefix = strings.TrimSpace(d.header.Text()), d.prefix.Text()
		case "query":
			b.Attach.Name = strings.TrimSpace(d.query.Text())
		}
		for i, name := range methodNames {
			if d.chosen[i] {
				b.Methods = append(b.Methods, name)
			}
		}
		b.AllowHTTP, b.AllowPrivate = d.plain.Value || plain, d.private.Value
	}
	return b
}

// placeOf reads the host field: a host as Kura writes it, or a whole
// address pasted from a provider's settings, which gives its host and says
// whether it is plain http. The path stays the person's to limit.
func placeOf(text string) (host string, plain bool) {
	text = strings.TrimSpace(text)
	scheme, rest, found := strings.Cut(text, "://")
	if !found {
		return strings.ToLower(text), false
	}
	scheme = strings.ToLower(scheme)
	if scheme != "http" && scheme != "https" {
		return strings.ToLower(text), false
	}
	host, _, _ = strings.Cut(rest, "/")
	host, _, _ = strings.Cut(host, "?")
	host = strings.ToLower(host)
	if _, port, ok := strings.Cut(host, ":"); ok && (scheme == "https" && port == "443" || scheme == "http" && port == "80") {
		host = strings.TrimSuffix(host, ":"+port)
	}
	return host, scheme == "http"
}

func (d *bindDialog) submit(p *Page) {
	if d.busy {
		return
	}
	b := d.binding()
	switch {
	case b.Kind == bindHost && b.Host == "":
		d.problem = i18n.T("Name the host first, such as api.example.com.")
		return
	case b.Kind == bindProgram && b.Program == "":
		d.problem = i18n.T("Give the program's full path first, such as /usr/bin/gh.")
		return
	case b.Kind == bindWindow && b.AppID == "":
		d.problem = i18n.T("Name the app first, such as firefox.")
		return
	}
	item, found := p.d.byID(d.item.ID)
	if !found {
		d.close()
		return
	}
	next := slices.Clone(item.Bindings)
	if i := slices.IndexFunc(next, func(other wire.Binding) bool { return other.ID == d.editing }); d.editing != "" && i >= 0 {
		next[i] = b
	} else {
		next = append(next, b)
	}
	d.busy, d.problem = true, ""
	editing := d.editing != ""
	p.saveBindings(item, next, func(err error) {
		d.busy = false
		if err != nil {
			d.problem = sentence(err)
			return
		}
		d.close()
		said := i18n.Tf("%s may be used at %s now.", item.Name, bindingTitle(b))
		if editing {
			said = i18n.Tf("The place %s of %s is changed.", bindingTitle(b), item.Name)
		}
		p.env.Toast(said)
	})
}

func (d *bindDialog) Layout(gtx layout.Context, p *Page) layout.Dimensions {
	th := p.env.Th
	if d.dialog.Open {
		if choice, ok := d.kindPick.Changed(); ok && d.editing == "" {
			d.kind, d.problem, d.aim = d.offered[choice], "", 2
		}
		// the dialog hands the focus to its first control on its second frame; the field takes it after that
		if d.aim++; d.aim == 3 {
			switch d.kind {
			case bindProgram:
				d.program.Focus(gtx)
			case bindWindow:
				d.appID.Focus(gtx)
			default:
				d.host.Focus(gtx)
			}
		}
		for i := range d.methods {
			if d.methods[i].Clicked(gtx) {
				d.chosen[i] = !d.chosen[i]
			}
		}
		if d.moreToggle.Clicked(gtx) {
			d.more.Open = !d.more.Open
		}
		sent := false
		for _, field := range []*kit.TextField{&d.host, &d.path, &d.header, &d.prefix, &d.query, &d.program, &d.appID, &d.title} {
			if submits(gtx, field) {
				sent = true
			}
		}
		if sent || d.ok.Clicked(gtx) {
			d.submit(p)
		}
		if d.cancel.Clicked(gtx) {
			d.close()
		}
	}
	title := i18n.T("Add a place")
	if d.editing != "" {
		title = i18n.T("Change a place")
	}
	d.dialog.Width = 560
	d.ok.Kind, d.ok.Label, d.ok.Busy = kit.PlaqueGold, i18n.T("Add this place"), d.busy
	if d.editing != "" {
		d.ok.Label = i18n.T("Save")
	}
	d.cancel.Kind, d.cancel.Label = kit.PlaqueQuiet, i18n.T("Cancel")
	return d.dialog.Layout(gtx, th, title,
		func(gtx layout.Context) layout.Dimensions {
			// a short window scrolls the form instead of cutting it; the title,
			// the problem and the actions stay
			said, saidDims := record(gtx, problem(th, d.problem))
			gtx.Constraints.Max.Y = max(gtx.Dp(120), gtx.Constraints.Max.Y-gtx.Dp(150)-saidDims.Size.Y)
			gtx.Constraints.Min.Y = 0
			d.scroll.Axis = layout.Vertical
			form := d.scroll.Layout(gtx, 1, func(gtx layout.Context, _ int) layout.Dimensions {
				return d.layoutForm(gtx, th)
			})
			place(gtx, image.Pt(0, form.Size.Y), said)
			return layout.Dimensions{Size: image.Pt(max(form.Size.X, saidDims.Size.X), form.Size.Y+saidDims.Size.Y)}
		},
		func(gtx layout.Context) layout.Dimensions { return d.cancel.Layout(gtx, th) },
		func(gtx layout.Context) layout.Dimensions { return d.ok.Layout(gtx, th) },
	)
}

func (d *bindDialog) layoutForm(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	parts := []layout.Widget{func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Bottom: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(caps(th, i18n.T("Where it may be used"))),
				gapX(th.Sp.S2),
				layout.Rigid(kit.Text(th, mono(th, 12), th.R.Fg, d.item.Name)),
			)
		})
	}}
	gap := func(height int) {
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: image.Pt(0, gtx.Dp(th.Sp.S3)*height/13)}
		})
	}
	if d.editing == "" && len(d.offered) > 1 {
		labels := make([]string, len(d.offered))
		for i, kind := range d.offered {
			switch kind {
			case bindProgram:
				labels[i] = i18n.T("A program")
			case bindWindow:
				labels[i] = i18n.T("A window")
			default:
				labels[i] = i18n.T("A host")
			}
		}
		d.kindPick.Labels = labels
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			return d.kindPick.Layout(gtx, th)
		})
		gap(21)
	}
	switch d.kind {
	case bindProgram:
		d.program.Label, d.program.Mono, d.program.Placeholder = i18n.T("Program"), true, "/usr/bin/gh"
		d.program.Help = i18n.T("Its full path. Kura runs this file and never looks the name up.")
		parts = append(parts,
			func(gtx layout.Context) layout.Dimensions { return d.program.Layout(gtx, th) },
		)
		gap(13)
		parts = append(parts, prose(th, th.T.Detail, th.R.Fg,
			i18n.T("A bound program reads its settings from the folder it runs in. Programs that run configured commands (git, npm, cargo, make) hand the value to whoever wrote those settings.")))
	case bindWindow:
		d.appID.Label, d.appID.Mono, d.appID.Placeholder = i18n.T("App"), true, "firefox"
		d.appID.Help = i18n.T("The window's app id, as the desktop names it.")
		d.title.Label, d.title.Placeholder = i18n.T("Title has"), i18n.T("Any title")
		d.title.Help = i18n.T("Words the window's title must hold, such as the site's name.")
		parts = append(parts, func(gtx layout.Context) layout.Dimensions { return d.appID.Layout(gtx, th) })
		gap(13)
		parts = append(parts, func(gtx layout.Context) layout.Dimensions { return d.title.Layout(gtx, th) })
	default:
		d.host.Label, d.host.Mono, d.host.Placeholder = i18n.T("Host"), true, "api.example.com"
		d.host.Help = i18n.T("One name, or *.example.com for every name under it. A whole address, such as https://api.example.com/v1, gives its host.")
		parts = append(parts, func(gtx layout.Context) layout.Dimensions { return d.host.Layout(gtx, th) })
		gap(13)
		if d.item.Kind == kindLogin {
			parts = append(parts, prose(th, th.T.Detail, th.R.Fg2, i18n.T("A login goes on a request as a basic sign-in: its username and password.")))
		} else {
			d.attach.Labels = []string{i18n.T("Bearer"), i18n.T("Header"), i18n.T("Basic"), i18n.T("Query"), i18n.T("Cloudflare")}
			parts = append(parts,
				kit.Text(th, th.T.Detail, th.R.Fg2, i18n.T("How the value goes on the request")),
				func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: th.Sp.S1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return d.attach.Layout(gtx, th) })
				},
			)
			switch attachTypes[d.attach.Selected] {
			case "header":
				d.header.Label, d.header.Mono, d.header.Placeholder = i18n.T("Header name"), true, "X-Api-Key"
				d.prefix.Label, d.prefix.Mono, d.prefix.Placeholder = i18n.T("Text before the value"), true, i18n.T("None")
				gap(13)
				parts = append(parts, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return d.header.Layout(gtx, th) }),
						gapX(th.Sp.S3),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return d.prefix.Layout(gtx, th) }),
					)
				})
			case "query":
				d.query.Label, d.query.Mono, d.query.Placeholder = i18n.T("Parameter name"), true, "key"
				gap(13)
				parts = append(parts, func(gtx layout.Context) layout.Dimensions { return d.query.Layout(gtx, th) })
			}
		}
		gap(13)
		d.moreToggle.Kind, d.moreToggle.Small, d.moreToggle.Label = kit.PlaqueQuiet, true, i18n.T("More options")
		d.moreToggle.Icon = iconForward
		parts = append(parts,
			func(gtx layout.Context) layout.Dimensions {
				return row(gtx, func(gtx layout.Context) layout.Dimensions { return d.moreToggle.Layout(gtx, th) })
			},
			func(gtx layout.Context) layout.Dimensions {
				return d.more.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions { return d.layoutMore(gtx, th) })
			},
		)
	}
	gap(21)
	if d.kind == bindWindow {
		parts = append(parts, prose(th, th.T.Detail, th.R.Fg2, i18n.T("Typing a login into a window always asks first, and the question names the window.")))
	} else {
		d.mode.Labels = modeLabels()
		explain := i18n.T("A use here goes through without a question.")
		if modes[d.mode.Selected] == wire.ModeAsk {
			explain = i18n.T("A use here takes one click: once, or for the whole session.")
		}
		parts = append(parts,
			kit.Text(th, th.T.Detail, th.R.Fg2, i18n.T("Inside this place")),
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: th.Sp.S1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = 0
					return d.mode.Layout(gtx, th)
				})
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: th.Sp.S1}.Layout(gtx, prose(th, th.T.Caption, th.R.Fg2, explain))
			},
		)
	}
	return stack(gtx, parts...)
}

// layoutMore is what most host bindings leave alone.
func (d *bindDialog) layoutMore(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	d.path.Label, d.path.Mono, d.path.Placeholder = i18n.T("Only under this path"), true, "/v1"
	d.plain.Label = i18n.T("Allow plain HTTP")
	d.private.Label = i18n.T("Allow private and local addresses")
	chips := make([]layout.Widget, len(methodNames))
	for i, name := range methodNames {
		plaque := &d.methods[i]
		plaque.Label, plaque.Small, plaque.Kind = name, true, kit.PlaqueTonal
		if d.chosen[i] {
			plaque.Kind = kit.PlaqueOn
		}
		chips[i] = func(gtx layout.Context) layout.Dimensions { return plaque.Layout(gtx, th) }
	}
	return layout.Inset{Top: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return stack(gtx,
			kit.Text(th, th.T.Detail, th.R.Fg2, i18n.T("Methods. None chosen means any.")),
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: th.Sp.S1, Bottom: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return flow(gtx, gtx.Dp(6), chips...)
				})
			},
			func(gtx layout.Context) layout.Dimensions { return d.path.Layout(gtx, th) },
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return d.plain.Layout(gtx, th) })
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return d.private.Layout(gtx, th) })
			},
		)
	})
}

// flow lays widgets left to right and wraps them onto further lines.
func flow(gtx layout.Context, gap int, parts ...layout.Widget) layout.Dimensions {
	width := gtx.Constraints.Max.X
	gtx.Constraints.Min = image.Point{}
	x, y, line := 0, 0, 0
	for _, part := range parts {
		call, dims := record(gtx, part)
		if x > 0 && x+dims.Size.X > width {
			x, y, line = 0, y+line+gap, 0
		}
		place(gtx, image.Pt(x, y), call)
		x += dims.Size.X + gap
		line = max(line, dims.Size.Y)
	}
	return layout.Dimensions{Size: image.Pt(width, y+line)}
}

package kura

import (
	"image"
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

// sheetMax is the widest the work pane's column grows.
const sheetMax unit.Dp = 760

// section is a numbered, ruled part of the work pane with its body on a slab.
func section(th *theme.Theme, n, of int, title string, body layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return kit.SectionStyle{Title: title, Ruled: true, Mark: kit.Ordinal(n, of)}.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions {
			return kit.SlabContent(gtx, th, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return body(gtx)
			})
		})
	}
}

// pair is a small label with its value, for the quiet facts under a title.
func pair(th *theme.Theme, label, value string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		dims := layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(caps(th, label)),
			gapX(6),
			layout.Rigid(kit.Text(th, th.T.MonoSm, th.R.Fg, value)),
		)
		named(gtx, image.Rectangle{Max: dims.Size}, label, value)
		return dims
	}
}

func unitIf(on bool, value unit.Dp) unit.Dp {
	if on {
		return value
	}
	return 0
}

// submits drains a field's events and reports a Return in it.
func submits(gtx layout.Context, field *kit.TextField) bool {
	field.Submit = true
	sent := false
	for {
		event, ok := field.Update(gtx)
		if !ok {
			break
		}
		if _, submitted := event.(widget.SubmitEvent); submitted {
			sent = true
		}
	}
	return sent
}

// itemPane is the work pane for one item: its value, where it may be used,
// its details, its recent uses and its standing permissions.
type itemPane struct {
	sheet widgets.Sheet
	back  kit.Plaque
	// id is the item the fields were filled for.
	id string

	show        widgets.Opener
	hide        kit.Plaque
	replace     kit.TextField
	put         kit.Plaque
	putting     bool
	putProblem  string
	showCode    widgets.Opener
	showSeed    widgets.Opener
	dropSeed    widgets.Opener
	seed        kit.TextField
	putSeed     kit.Plaque
	seedBusy    bool
	seedProblem string
	places      places
	name, note  kit.TextField
	provider    kit.TextField
	username    kit.TextField
	sets        setChooser
	save        kit.Plaque
	saving      bool
	saveProblem string
	// putHint and saveHint say what a waiting Replace or Save still needs.
	putHint, saveHint string
	remove            widgets.Opener
	removeProblem     string
	history           history
	permits           permits
}

// fill sets the fields to what the item holds.
func (v *itemPane) fill(item wire.Item) {
	v.id = item.ID
	v.name.SetText(item.Name)
	v.note.SetText(item.Note)
	v.provider.SetText(item.Provider)
	v.username.SetText(item.Username)
	v.sets.chosen = item.Set
	v.replace.SetText("")
	v.seed.SetText("")
	v.putProblem, v.seedProblem, v.saveProblem, v.removeProblem, v.places.problem, v.permits.problem = "", "", "", "", "", ""
	v.history.reset()
	v.sheet = widgets.Sheet{Max: sheetMax}
}

// changed reports whether the details differ from what is stored.
func (v *itemPane) changed(item wire.Item) bool {
	if itemName(item.Kind, v.name.Text()) != item.Name || strings.TrimSpace(v.note.Text()) != item.Note {
		return true
	}
	switch item.Kind {
	case kindVariable:
		return v.sets.chosen != item.Set
	case kindKey:
		return strings.TrimSpace(v.provider.Text()) != item.Provider
	}
	return strings.TrimSpace(v.username.Text()) != item.Username
}

// inputOf is the item as a put must carry it: the keeper replaces the set,
// the provider and the note on every put, so they always go along.
func inputOf(item wire.Item) wire.ItemInput {
	return wire.ItemInput{ID: item.ID, Kind: item.Kind, Set: item.Set, Provider: item.Provider, Note: item.Note}
}

// send puts an item and takes the keeper's answer into the lists.
func (p *Page) send(in wire.ItemInput, done func(wire.Item, error)) {
	env := p.env
	gen := p.d.gen
	env.Conn.KuraItemPut(in, func(saved wire.Item, err error) {
		if gen != p.d.gen {
			return
		}
		if err == nil {
			p.d.put(saved)
			p.d.reload(env.Conn)
		}
		done(saved, err)
	})
}

// askReveal opens the passphrase dialog for one field of an item; it grows
// out of from when a click on it asked.
func (p *Page) askReveal(gtx layout.Context, opener any, from *widgets.Anchor, item wire.Item, field, title, action string) {
	env := p.env
	gen := p.d.gen
	p.ask.ask(gtx, opener, from, title, action,
		[]string{i18n.Tf("It stays on screen for %d seconds, then Kura seals it again.", int(revealFor.Seconds()))},
		func(passphrase string, done func(error)) {
			env.Conn.KuraItemReveal(item.ID, field, passphrase, func(result wire.KuraItemRevealResult, err error) {
				if gen != p.d.gen {
					return
				}
				if err == nil {
					p.reveal.take(item.ID, field, result, passphrase, true)
				}
				done(err)
			})
		})
}

func (v *itemPane) Layout(gtx layout.Context, p *Page, item wire.Item, narrow bool) layout.Dimensions {
	th := p.env.Th
	if v.id != item.ID {
		v.fill(item)
	}
	v.update(gtx, p, item)

	login := item.Kind == kindLogin
	grants := p.d.grantsOf(item.Name)
	total := 4
	if len(grants) > 0 {
		total = 5
	}
	first := i18n.T("Value")
	if login {
		first = i18n.T("Sign-in")
	}
	parts := []layout.Widget{
		func(gtx layout.Context) layout.Dimensions { return v.layoutHead(gtx, p, item, narrow) },
		section(th, 1, total, first, func(gtx layout.Context) layout.Dimensions {
			if login {
				return v.layoutSignIn(gtx, p, item)
			}
			return v.layoutValue(gtx, p, item)
		}),
		func(gtx layout.Context) layout.Dimensions {
			return kit.SectionStyle{Title: i18n.T("Where it may be used"), Ruled: true, Mark: kit.Ordinal(2, total)}.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions {
				return v.places.Layout(gtx, p, item)
			})
		},
		section(th, 3, total, i18n.T("Details"), func(gtx layout.Context) layout.Dimensions { return v.layoutDetails(gtx, p, item) }),
		section(th, 4, total, i18n.T("Recent uses"), func(gtx layout.Context) layout.Dimensions { return v.history.Layout(gtx, p, item) }),
	}
	if len(grants) > 0 {
		parts = append(parts, section(th, 5, total, i18n.T("Standing permissions"), func(gtx layout.Context) layout.Dimensions {
			return v.permits.Layout(gtx, p, grants, false, "")
		}))
	}
	return v.sheet.Layout(gtx, th, parts...)
}

// update acts on the pane's controls.
func (v *itemPane) update(gtx layout.Context, p *Page, item wire.Item) {
	env := p.env
	if v.back.Clicked(gtx) {
		p.backToList()
	}
	if v.hide.Clicked(gtx) {
		p.reveal.hide()
	}
	if v.show.Clicked(gtx) {
		field, title := wire.FieldValue, i18n.Tf("Reveal %s", item.Name)
		if item.Kind == kindLogin {
			field, title = wire.FieldPassword, i18n.Tf("Reveal the password of %s", item.Name)
		}
		p.askReveal(gtx, &v.show.Clickable, v.show.Anchor(), item, field, title, i18n.T("Reveal"))
	}
	if v.showCode.Clicked(gtx) {
		p.askReveal(gtx, &v.showCode.Clickable, v.showCode.Anchor(), item, wire.FieldCode, i18n.Tf("Show the one-time code of %s", item.Name), i18n.T("Show the code"))
	}
	if v.showSeed.Clicked(gtx) {
		p.askReveal(gtx, &v.showSeed.Clickable, v.showSeed.Anchor(), item, wire.FieldSeed, i18n.Tf("Show the seed of %s", item.Name), i18n.T("Show the seed"))
	}

	// fields stay live while their call is out: a control that stops taking input loses the focus
	putSent := submits(gtx, &v.replace)
	if v.put.Clicked(gtx) {
		putSent = true
	}
	if putSent && v.replace.Text() == "" {
		v.putHint = i18n.T("Type or paste the new one first.")
		v.replace.Focus(gtx)
	}
	if v.replace.Text() != "" {
		v.putHint = ""
	}
	if putSent && v.replace.Text() != "" && !v.putting {
		value := v.replace.Text()
		v.replace.SetText("")
		v.putting, v.putProblem = true, ""
		in := inputOf(item)
		what := i18n.Tf("%s has a new value.", item.Name)
		if item.Kind == kindLogin {
			in.Password = &value
			what = i18n.Tf("%s has a new password.", item.Name)
		} else {
			in.Value = &value
		}
		p.reveal.hide()
		p.send(in, func(_ wire.Item, err error) {
			v.putting = false
			if v.putProblem = sentence(err); err == nil {
				env.Toast(what)
			}
		})
	}

	setSeed := func(seed, done string) {
		v.seedBusy, v.seedProblem = true, ""
		in := inputOf(item)
		in.CodeSeed = &seed
		p.reveal.hide()
		p.send(in, func(_ wire.Item, err error) {
			v.seedBusy = false
			if v.seedProblem = sentence(err); err == nil {
				env.Toast(done)
			}
		})
	}
	if (submits(gtx, &v.seed) || v.putSeed.Clicked(gtx)) && strings.TrimSpace(v.seed.Text()) != "" && !v.seedBusy {
		seed := strings.TrimSpace(v.seed.Text())
		v.seed.SetText("")
		setSeed(seed, i18n.Tf("%s makes one-time codes now.", item.Name))
	}
	if v.dropSeed.Clicked(gtx) && !v.seedBusy {
		env.Confirm(pages.Confirm{
			From:   v.dropSeed.Anchor(),
			Title:  i18n.Tf("Remove the one-time code of %s?", item.Name),
			Body:   i18n.T("Kura forgets the seed and can no longer make codes for this login. The site still expects them until you turn them off there."),
			Action: i18n.T("Remove the seed"), Danger: true,
			Do: func() { setSeed("", i18n.Tf("%s no longer makes one-time codes.", item.Name)) },
		})
	}

	sent := false
	for _, field := range []*kit.TextField{&v.name, &v.note, &v.provider, &v.username} {
		if submits(gtx, field) {
			sent = true
		}
	}
	saveSent := sent
	if v.save.Clicked(gtx) {
		saveSent = true
	}
	if saveSent && !v.changed(item) {
		v.saveHint = i18n.T("Nothing has changed yet. Change a field first.")
		v.name.Focus(gtx)
	}
	if saveSent && v.changed(item) && !v.saving {
		v.saving, v.saveProblem = true, ""
		in := inputOf(item)
		in.Name, in.Note = itemName(item.Kind, v.name.Text()), strings.TrimSpace(v.note.Text())
		switch item.Kind {
		case kindVariable:
			in.Set = v.sets.chosen
		case kindKey:
			in.Provider = strings.TrimSpace(v.provider.Text())
		default:
			username := strings.TrimSpace(v.username.Text())
			in.Username = &username
		}
		p.send(in, func(saved wire.Item, err error) {
			v.saving = false
			if v.saveProblem = sentence(err); err == nil && v.id == saved.ID {
				v.name.SetText(saved.Name)
				v.note.SetText(saved.Note)
			}
		})
	}

	if v.remove.Clicked(gtx) {
		body := i18n.Tf("Its value goes with it, and whatever uses %s will fail until you add it again.", item.Name)
		if len(item.Bindings) > 0 {
			body = i18n.Tf("Its value and the places it is bound to go with it, and whatever uses %s will fail until you add it again.", item.Name)
		}
		gen := p.d.gen
		env.Confirm(pages.Confirm{
			From:  v.remove.Anchor(),
			Title: i18n.Tf("Remove %s?", item.Name), Body: body, Action: i18n.T("Remove"), Danger: true,
			Do: func() {
				v.removeProblem = ""
				env.Conn.KuraItemRemove(item.ID, func(err error) {
					if gen != p.d.gen {
						return
					}
					if err != nil {
						v.removeProblem = sentence(err)
						return
					}
					p.removed(item)
					env.Toast(i18n.Tf("%s is removed.", item.Name))
				})
			},
		})
	}
}

// layoutHead is what the item is, and the way to remove it.
func (v *itemPane) layoutHead(gtx layout.Context, p *Page, item wire.Item, narrow bool) layout.Dimensions {
	th := p.env.Th
	now := p.env.Now()
	over := kindName(item.Kind)
	switch {
	case item.Kind == kindVariable && item.Set != "":
		over = i18n.Tf("%s in %s", over, item.Set)
	case item.Kind == kindKey && item.Provider != "":
		over = i18n.Tf("%s for %s", over, item.Provider)
	}
	v.remove.Kind, v.remove.Label, v.remove.Small, v.remove.Icon = kit.PlaqueQuiet, i18n.T("Remove"), true, iconDelete
	v.back.Kind, v.back.Label, v.back.Small, v.back.Icon = kit.PlaqueQuiet, kindPlural(item.Kind), true, iconBack
	facts := []layout.Widget{pair(th, i18n.T("Uses"), count(item.Uses))}
	if item.LastUsed > 0 {
		facts = append(facts, pair(th, i18n.T("Last"), ago(now, item.LastUsed)))
	}
	facts = append(facts, pair(th, i18n.T("Changed"), day(item.Updated)))
	return layout.Inset{Bottom: th.Sp.S4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return stack(gtx,
			func(gtx layout.Context) layout.Dimensions {
				if !narrow {
					return layout.Dimensions{}
				}
				return layout.Inset{Bottom: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return row(gtx, func(gtx layout.Context) layout.Dimensions { return v.back.Layout(gtx, th) })
				})
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Start}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return stack(gtx,
							caps(th, over),
							func(gtx layout.Context) layout.Dimensions {
								return layout.Inset{Top: th.Sp.S1, Bottom: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return kit.Label{Style: mono(th, 24), Color: th.R.Fg, MaxLines: 2}.Layout(gtx, th, item.Name)
								})
							},
							func(gtx layout.Context) layout.Dimensions {
								return flow(gtx, gtx.Dp(th.Sp.S4), facts...)
							},
						)
					}),
					gapX(th.Sp.S3),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.remove.Layout(gtx, th) }),
				)
			},
			problem(th, v.removeProblem),
			func(gtx layout.Context) layout.Dimensions {
				if item.Note == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: th.Sp.S3}.Layout(gtx, prose(th, th.T.Body, th.R.Fg2, item.Note))
			},
		)
	})
}

// sealedRow is a plate with the way to draw it back, or to seal it again.
func (v *itemPane) sealedRow(gtx layout.Context, p *Page, item wire.Item, field string, pl plate, show *widgets.Opener, label string, extra ...layout.Widget) layout.Dimensions {
	th := p.env.Th
	show.Kind, show.Label, show.Small, show.Icon = kit.PlaqueTonal, label, true, iconShow
	v.hide.Kind, v.hide.Label, v.hide.Small = kit.PlaqueTonal, i18n.T("Seal it now"), true
	shown := p.reveal.shows(item.ID, field)
	return stack(gtx,
		func(gtx layout.Context) layout.Dimensions { return pl.Layout(gtx, th, &p.reveal, item.ID, field) },
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				controls := []layout.Widget{func(gtx layout.Context) layout.Dimensions {
					if shown {
						return v.hide.Layout(gtx, th)
					}
					return show.Layout(gtx, th)
				}}
				return row(gtx, append(controls, extra...)...)
			})
		},
	)
}

// replaceRow is the field that puts a new secret in place of the old.
func (v *itemPane) replaceRow(gtx layout.Context, th *theme.Theme, label string) layout.Dimensions {
	v.replace.Label, v.replace.Secret, v.replace.Mono = label, true, true
	v.replace.Placeholder = i18n.T("Paste or type the new one")
	v.put.Kind, v.put.Label, v.put.Busy = widgets.Primary(v.replace.Text() != "" || v.putting), i18n.T("Replace"), v.putting
	return stack(gtx,
		func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.End}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return v.replace.Layout(gtx, th) }),
				gapX(th.Sp.S2),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return widgets.Action(gtx, th, &v.put) })
				}),
			)
		},
		hint(th, v.putHint),
		problem(th, v.putProblem),
	)
}

func (v *itemPane) layoutValue(gtx layout.Context, p *Page, item wire.Item) layout.Dimensions {
	th := p.env.Th
	return stack(gtx,
		func(gtx layout.Context) layout.Dimensions {
			return v.sealedRow(gtx, p, item, wire.FieldValue, plate{Name: i18n.T("Value"), Sealed: bytesOf(item.Size)}, &v.show, i18n.T("Reveal"))
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: th.Sp.S4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return v.replaceRow(gtx, th, i18n.T("Replace the value"))
			})
		},
	)
}

// layoutSignIn is a login: the username in the open, the password and the
// one-time code under their seals.
func (v *itemPane) layoutSignIn(gtx layout.Context, p *Page, item wire.Item) layout.Dimensions {
	th := p.env.Th
	username := item.Username
	if username == "" {
		username = i18n.T("none")
	}
	label := func(text string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: th.Sp.S1}.Layout(gtx, kit.Text(th, th.T.Detail, th.R.Fg2, text))
		}
	}
	parts := []layout.Widget{
		label(i18n.T("Username")),
		func(gtx layout.Context) layout.Dimensions {
			dims := kit.Label{Style: mono(th, 13), Color: th.R.Fg, MaxLines: 2}.Layout(gtx, th, username)
			named(gtx, image.Rectangle{Max: dims.Size}, i18n.T("Username"), username)
			return dims
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: image.Pt(0, gtx.Dp(th.Sp.S4))}
		},
		label(i18n.T("Password")),
		func(gtx layout.Context) layout.Dimensions {
			return v.sealedRow(gtx, p, item, wire.FieldPassword, plate{Name: i18n.T("Password"), Sealed: i18n.T("password")}, &v.show, i18n.T("Reveal"))
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return v.replaceRow(gtx, th, i18n.T("Replace the password"))
			})
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: image.Pt(0, gtx.Dp(th.Sp.S4))}
		},
		label(i18n.T("One-time code")),
	}
	if item.HasCode {
		// the seed takes the code's plate while it is shown, so one secret is out at a time
		field := wire.FieldCode
		if p.reveal.item == item.ID && p.reveal.field == wire.FieldSeed {
			field = wire.FieldSeed
		}
		v.showSeed.Kind, v.showSeed.Label, v.showSeed.Small = kit.PlaqueQuiet, i18n.T("Show the seed"), true
		v.dropSeed.Kind, v.dropSeed.Label, v.dropSeed.Small, v.dropSeed.Busy = kit.PlaqueQuiet, i18n.T("Remove the seed"), true, v.seedBusy
		parts = append(parts,
			func(gtx layout.Context) layout.Dimensions {
				return v.sealedRow(gtx, p, item, field,
					plate{Name: i18n.T("One-time code"), Sealed: i18n.T("six digits, new every 30 s"), Large: field == wire.FieldCode},
					&v.showCode, i18n.T("Show the code"),
					func(gtx layout.Context) layout.Dimensions { return v.showSeed.Layout(gtx, th) },
					func(gtx layout.Context) layout.Dimensions { return v.dropSeed.Layout(gtx, th) },
				)
			},
			problem(th, v.seedProblem),
		)
	} else {
		v.seed.Label, v.seed.Secret, v.seed.Mono = "", true, true
		v.seed.Placeholder = i18n.T("The seed the site shows, or its otpauth:// address")
		v.seed.Help = i18n.T("With a seed, Kura makes the six-digit code this login asks for.")
		v.putSeed.Kind, v.putSeed.Label, v.putSeed.Busy = kit.PlaqueTonal, i18n.T("Add the seed"), v.seedBusy
		parts = append(parts,
			func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Start}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return v.seed.Layout(gtx, th) }),
					gapX(th.Sp.S2),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Source = off(gtx, strings.TrimSpace(v.seed.Text()) == "").Source
						return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return v.putSeed.Layout(gtx, th) })
					}),
				)
			},
			problem(th, v.seedProblem),
		)
	}
	return stack(gtx, parts...)
}

func (v *itemPane) layoutDetails(gtx layout.Context, p *Page, item wire.Item) layout.Dimensions {
	th := p.env.Th
	v.name.Label, v.name.Mono = i18n.T("Name"), item.Kind != kindLogin
	v.name.Help = i18n.T("Capitals, digits and underscores, as a program reads it.")
	if item.Kind == kindLogin {
		v.name.Help = ""
	}
	v.note.Label, v.note.Placeholder = i18n.T("Note"), i18n.T("What it is for")
	v.provider.Label, v.provider.Mono, v.provider.Placeholder = i18n.T("Provider"), true, "anthropic"
	v.provider.Help = i18n.T("The model provider this key belongs to, if it is one.")
	v.username.Label, v.username.Mono = i18n.T("Username"), true
	v.save.Kind, v.save.Label, v.save.Busy = widgets.Primary(v.changed(item) || v.saving), i18n.T("Save"), v.saving
	if v.changed(item) {
		v.saveHint = ""
	}
	field := func(f *kit.TextField) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions { return f.Layout(gtx, th) }
	}
	gap := func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(0, gtx.Dp(th.Sp.S3))}
	}
	parts := []layout.Widget{field(&v.name), gap}
	switch item.Kind {
	case kindVariable:
		parts = append(parts, func(gtx layout.Context) layout.Dimensions { return v.sets.Layout(gtx, th, p.d.sets) }, gap)
	case kindKey:
		parts = append(parts, field(&v.provider), gap)
	default:
		parts = append(parts, field(&v.username), gap)
	}
	parts = append(parts, field(&v.note), problem(th, v.saveProblem),
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return row(gtx, func(gtx layout.Context) layout.Dimensions { return widgets.Action(gtx, th, &v.save) })
			})
		},
		hint(th, v.saveHint),
	)
	return stack(gtx, parts...)
}

// setChooser picks the set a variable lives in: one small plaque per set,
// wrapping, since a popover has no anchor it can trust inside a scrolling
// column.
type setChooser struct {
	chosen  string
	plaques map[string]*kit.Plaque
}

func (c *setChooser) Layout(gtx layout.Context, th *theme.Theme, sets []wire.Set) layout.Dimensions {
	if c.plaques == nil {
		c.plaques = map[string]*kit.Plaque{}
	}
	names := make([]string, 0, len(sets)+1)
	for _, set := range sets {
		names = append(names, set.Name)
	}
	// a set that was removed while the item still names it stays choosable until the item moves
	if c.chosen != "" && !slices.Contains(names, c.chosen) {
		names = append(names, c.chosen)
	}
	names = append(names, "")
	chips := make([]layout.Widget, len(names))
	for i, name := range names {
		plaque := c.plaques[name]
		if plaque == nil {
			plaque = &kit.Plaque{}
			c.plaques[name] = plaque
		}
		if plaque.Clicked(gtx) {
			c.chosen = name
		}
		plaque.Label, plaque.Small, plaque.Kind = name, true, kit.PlaqueTonal
		if name == "" {
			plaque.Label = i18n.T("No set")
		}
		if name == c.chosen {
			plaque.Kind = kit.PlaqueOn
		}
		chips[i] = func(gtx layout.Context) layout.Dimensions { return plaque.Layout(gtx, th) }
	}
	return stack(gtx,
		kit.Text(th, th.T.Detail, th.R.Fg2, i18n.T("Set")),
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: th.Sp.S1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return flow(gtx, gtx.Dp(6), chips...)
			})
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: th.Sp.S1}.Layout(gtx, prose(th, th.T.Caption, th.R.Fg2,
				i18n.T("A set is one project's variables. A program run in the set's folder gets them by name.")))
		},
	)
}

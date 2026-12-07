package kura

import (
	"image"
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/text"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

// setRow is the controls of one set's line.
type setRow struct {
	refs   kit.Plaque
	remove widgets.IconOpener
}

// ownPane is the work pane for Kura itself: how it locks, its passphrase
// and recovery code, the sets, the import, every standing permission, and
// what the store does and does not protect.
type ownPane struct {
	sheet widgets.Sheet
	back  kit.Plaque
	lock  kit.Plaque

	locking     bool
	idle        kit.Stepper
	idleRow     kit.SettingRow
	screen      kit.Toggle
	screenRow   kit.SettingRow
	suspend     kit.Toggle
	suspendRow  kit.SettingRow
	login       kit.Toggle
	loginRow    kit.SettingRow
	lockProblem string
	// sent is the options the page last asked for, shown until the keeper
	// answers so a control does not jump back while its call is out.
	sent    *wire.KuraOptions
	pending int

	change, renew       widgets.Opener
	changeRow, renewRow kit.SettingRow

	sets       map[string]*setRow
	setName    kit.TextField
	setPath    kit.TextField
	addSet     kit.Plaque
	setBusy    bool
	setProblem string

	file          kit.TextField
	read          kit.Plaque
	into          setChooser
	overwrite     kit.Toggle
	bring, forget kit.Plaque
	// text is the file as read, kept only between the preview and the
	// import; names is all of it the page shows.
	text       string
	names      []string
	importing  bool
	fileNote   string
	fileFailed bool
	// importFirst puts the import at the top, for the reader who came from
	// setup to bring a file in.
	importFirst bool

	permits permits
}

// drop forgets the file that was read, which holds values.
func (v *ownPane) drop() {
	v.text, v.names = "", nil
}

func (v *ownPane) Layout(gtx layout.Context, p *Page, narrow bool) layout.Dimensions {
	th := p.env.Th
	if v.sheet.Max == 0 {
		v.sheet.Max = sheetMax
	}
	v.update(gtx, p)
	parts := []struct {
		title string
		body  layout.Widget
	}{
		{i18n.T("Locking"), func(gtx layout.Context) layout.Dimensions { return v.layoutLocking(gtx, p) }},
		{i18n.T("Passphrase and recovery code"), func(gtx layout.Context) layout.Dimensions { return v.layoutSecrets(gtx, th) }},
		{i18n.T("Sets"), func(gtx layout.Context) layout.Dimensions { return v.layoutSets(gtx, p) }},
		{i18n.T("Import a .env file"), func(gtx layout.Context) layout.Dimensions { return v.layoutImport(gtx, p) }},
		{i18n.T("Standing permissions"), func(gtx layout.Context) layout.Dimensions {
			return v.permits.Layout(gtx, p, p.d.grants, true,
				i18n.T("None. When you answer a question with \"for this session\" or \"always\", the permission shows here and can be taken back."))
		}},
		{i18n.T("What Kura protects"), func(gtx layout.Context) layout.Dimensions { return layoutProtects(gtx, th) }},
	}
	if v.importFirst {
		const importAt = 3
		bring := parts[importAt]
		copy(parts[1:importAt+1], parts[:importAt])
		parts[0] = bring
	}
	sheet := make([]layout.Widget, 0, len(parts)+1)
	sheet = append(sheet, func(gtx layout.Context) layout.Dimensions { return v.layoutHead(gtx, p, narrow) })
	for i, part := range parts {
		sheet = append(sheet, section(th, i+1, len(parts), part.title, part.body))
	}
	return v.sheet.Layout(gtx, th, sheet...)
}

// options is what the locking controls show: the last thing asked for
// while a call is out, the keeper's own otherwise.
func (v *ownPane) options(p *Page) wire.KuraOptions {
	if v.sent != nil {
		return *v.sent
	}
	state := p.env.Snap.Kura
	return wire.KuraOptions{LockOnScreen: state.LockOnScreen, LockOnSuspend: state.LockOnSuspend, IdleMinutes: state.IdleMinutes}
}

func (v *ownPane) setOptions(p *Page, next wire.KuraOptions) {
	env := p.env
	v.sent, v.lockProblem = &next, ""
	v.pending++
	env.Conn.KuraOptionsSet(next, func(err error) {
		v.pending--
		if err != nil {
			v.lockProblem = sentence(err)
		}
		if v.pending == 0 {
			v.sent = nil
		}
	})
}

func (v *ownPane) update(gtx layout.Context, p *Page) {
	env := p.env
	state := env.Snap.Kura
	if v.back.Clicked(gtx) {
		p.backToList()
	}
	if v.lock.Clicked(gtx) && !v.locking {
		v.locking, v.lockProblem = true, ""
		env.Conn.KuraLock(func(err error) {
			v.locking = false
			v.lockProblem = sentence(err)
		})
	}
	// a press anywhere on a switch's row flips it, which also gives the switch its name for a screen reader
	flipped := func(row *kit.SettingRow, toggle *kit.Toggle) bool {
		changed := toggle.Changed()
		if row.Row.Clicked(gtx) {
			toggle.Value, changed = !toggle.Value, true
		}
		return changed
	}
	current := v.options(p)
	if v.idle.Changed() {
		current.IdleMinutes = v.idle.Value
		v.setOptions(p, current)
	}
	if flipped(&v.screenRow, &v.screen) {
		current.LockOnScreen = v.screen.Value
		v.setOptions(p, current)
	}
	if flipped(&v.suspendRow, &v.suspend) {
		current.LockOnSuspend = v.suspend.Value
		v.setOptions(p, current)
	}
	if flipped(&v.loginRow, &v.login) {
		on := v.login.Value
		// the switch moves when the keeper has done it, not when it is pressed
		v.login.Value = state.AutoUnlock
		title, action := i18n.T("Unlock when I log in"), i18n.T("Turn it on")
		lines := []string{
			i18n.T("Kura's passphrase goes into your login keyring, and Kura opens by itself when you log in."),
			i18n.T("Any program you run can then read every Kura value while you are logged in."),
		}
		if !on {
			title, action = i18n.T("Stop unlocking when I log in"), i18n.T("Turn it off")
			lines = []string{i18n.T("Kura takes its passphrase out of your login keyring and asks you for it again after each login.")}
		}
		p.ask.ask(gtx, &v.login, nil, title, action, lines, func(passphrase string, done func(error)) {
			env.Conn.KuraAutoUnlock(on, passphrase, done)
		})
	}
	if v.change.Clicked(gtx) {
		p.change.open(gtx, &v.change.Clickable, v.change.Anchor())
	}
	if v.renew.Clicked(gtx) {
		gen := p.d.gen
		p.ask.ask(gtx, &v.renew.Clickable, v.renew.Anchor(), i18n.T("Make a new recovery code"), i18n.T("Make the code"),
			[]string{i18n.T("The code you saved stops working the moment the new one is made.")},
			func(passphrase string, done func(error)) {
				env.Conn.KuraRecovery(passphrase, func(result wire.RecoveryResult, err error) {
					if err == nil && gen == p.d.gen {
						p.fresh.show(&v.renew.Clickable, result.Recovery)
					}
					done(err)
				})
			})
	}
	v.updateSets(gtx, p)
	v.updateImport(gtx, p)
}

func (v *ownPane) updateSets(gtx layout.Context, p *Page) {
	env := p.env
	live := off(gtx, v.setBusy)
	gen := p.d.gen
	settle := func(err error) {
		v.setBusy = false
		if gen != p.d.gen {
			return
		}
		v.setProblem = sentence(err)
		p.d.reload(env.Conn)
	}
	sent := submits(gtx, &v.setName)
	if submits(gtx, &v.setPath) {
		sent = true
	}
	if (sent || v.addSet.Clicked(gtx)) && !v.setBusy {
		name, path := strings.ToLower(strings.TrimSpace(v.setName.Text())), strings.TrimSpace(v.setPath.Text())
		if name == "" {
			v.setProblem = i18n.T("Name the set first, such as the project's name.")
		} else {
			v.setBusy, v.setProblem = true, ""
			env.Conn.KuraSetPut(wire.Set{Name: name, Path: path}, func(_ wire.Set, err error) {
				if err == nil {
					v.setName.SetText("")
					v.setPath.SetText("")
				}
				settle(err)
			})
		}
	}
	for _, set := range p.d.sets {
		state := v.sets[set.ID]
		if state == nil {
			continue
		}
		if state.refs.Clicked(live) {
			v.setBusy, v.setProblem = true, ""
			env.Conn.KuraExportRefs(set.Name, func(result wire.Text, err error) {
				if err == nil {
					// references name where a value lives and hold none, so the clipboard may keep them
					p.copy = result.Text
					env.Toast(i18n.Tf("References to the variables of %s are copied. They name the values and hold none.", set.Name))
				}
				settle(err)
			})
		}
		if state.remove.Clicked(live) {
			env.Confirm(pages.Confirm{
				From:   state.remove.Anchor(),
				Title:  i18n.Tf("Remove the set %s?", set.Name),
				Body:   i18n.T("A set can be removed once it holds no variables. Nothing else changes."),
				Action: i18n.T("Remove the set"), Danger: true,
				Do: func() {
					v.setBusy, v.setProblem = true, ""
					env.Conn.KuraSetRemove(set.ID, settle)
				},
			})
		}
	}
}

func (v *ownPane) updateImport(gtx layout.Context, p *Page) {
	env := p.env
	live := off(gtx, v.importing)
	if (submits(gtx, &v.file) || v.read.Clicked(gtx)) && !v.importing {
		v.drop()
		v.fileNote, v.fileFailed = "", false
		text, err := readEnvFile(v.file.Text())
		if err == nil {
			var names []string
			if names, err = envNames(text); err == nil && len(names) == 0 {
				v.fileNote = i18n.T("That file sets no variables.")
			} else if err == nil {
				v.text, v.names = text, names
			}
		}
		if err != nil {
			v.fileNote, v.fileFailed = err.Error(), true
		}
	}
	if v.forget.Clicked(gtx) {
		v.drop()
		v.fileNote, v.fileFailed = "", false
	}
	if v.bring.Clicked(live) && v.text != "" {
		text := v.text
		v.drop()
		v.importing, v.fileNote, v.fileFailed = true, "", false
		gen := p.d.gen
		env.Conn.KuraImportEnv(wire.KuraImportEnvArgs{Text: text, Set: v.into.chosen, Overwrite: v.overwrite.Value}, func(result wire.KuraImportEnvResult, err error) {
			v.importing = false
			if gen != p.d.gen {
				return
			}
			if err != nil {
				v.fileNote, v.fileFailed = sentence(err), true
				return
			}
			v.fileNote = i18n.Tf("Added %d, updated %d, left %d as they were.", result.Added, result.Updated, result.Skipped)
			v.file.SetText("")
			p.d.reload(env.Conn)
		})
	}
}

func (v *ownPane) layoutHead(gtx layout.Context, p *Page, narrow bool) layout.Dimensions {
	th := p.env.Th
	v.back.Kind, v.back.Label, v.back.Small, v.back.Icon = kit.PlaqueQuiet, i18n.T("Kura"), true, iconBack
	v.lock.Kind, v.lock.Label, v.lock.Icon, v.lock.Busy = kit.PlaqueTonal, i18n.T("Lock now"), iconLock, v.locking
	facts := []layout.Widget{
		pair(th, i18n.T("Variables"), count(p.d.countOf(kindVariable))),
		pair(th, i18n.T("Keys"), count(p.d.countOf(kindKey))),
		pair(th, i18n.T("Logins"), count(p.d.countOf(kindLogin))),
	}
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
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return drawMark(gtx, th, 44) }),
					gapX(th.Sp.S3),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return stack(gtx,
							kit.Text(th, th.T.Section, th.R.Fg, i18n.T("Kura itself")),
							func(gtx layout.Context) layout.Dimensions {
								return layout.Inset{Top: th.Sp.S1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return flow(gtx, gtx.Dp(th.Sp.S4), facts...)
								})
							},
							layoutNotices(th, p.env.Snap.Kura, false, text.Start),
						)
					}),
					gapX(th.Sp.S3),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.lock.Layout(gtx, th) }),
				)
			},
		)
	})
}

func (v *ownPane) layoutLocking(gtx layout.Context, p *Page) layout.Dimensions {
	th := p.env.Th
	state := p.env.Snap.Kura
	shown := v.options(p)
	v.idle.Min, v.idle.Max, v.idle.Step, v.idle.Unit, v.idle.Editable = 0, 240, 5, i18n.T("min"), true
	v.idle.Value = shown.IdleMinutes
	v.screen.Value, v.suspend.Value = shown.LockOnScreen, shown.LockOnSuspend
	if !p.ask.dialog.Open {
		v.login.Value = state.AutoUnlock
	}
	settingRow(&v.idleRow, i18n.T("Lock after idle time"), i18n.T("Minutes without a use before Kura locks itself. 0 leaves it open."), true)
	v.screenRow.Activatable, v.suspendRow.Activatable, v.loginRow.Activatable = true, true, true
	settingRow(&v.screenRow, i18n.T("Lock with the screen"), "", false)
	settingRow(&v.suspendRow, i18n.T("Lock when the computer sleeps"), "", false)
	settingRow(&v.loginRow, i18n.T("Unlock when I log in"),
		i18n.T("Any program you run can then read every Kura value while you are logged in."), false)
	return stack(gtx,
		func(gtx layout.Context) layout.Dimensions {
			return v.idleRow.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions { return v.idle.Layout(gtx, th) })
		},
		func(gtx layout.Context) layout.Dimensions {
			return v.screenRow.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions { return v.screen.Layout(gtx, th) })
		},
		func(gtx layout.Context) layout.Dimensions {
			return v.suspendRow.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions { return v.suspend.Layout(gtx, th) })
		},
		func(gtx layout.Context) layout.Dimensions {
			return v.loginRow.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions { return v.login.Layout(gtx, th) })
		},
		problem(th, v.lockProblem),
	)
}

// settingRow names a row; the kit keeps the rest of its state.
func settingRow(row *kit.SettingRow, title, detail string, first bool) {
	row.Title, row.Detail, row.First, row.NoReset = title, detail, first, true
}

func (v *ownPane) layoutSecrets(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	v.change.Kind, v.change.Label, v.change.Small = kit.PlaqueTonal, i18n.T("Change"), true
	v.renew.Kind, v.renew.Label, v.renew.Small = kit.PlaqueTonal, i18n.T("Make a new code"), true
	settingRow(&v.changeRow, i18n.T("Passphrase"), i18n.T("Opens Kura. Changing it does not change the recovery code."), true)
	settingRow(&v.renewRow, i18n.T("Recovery code"), i18n.T("Opens Kura when the passphrase is lost. A new code ends the old one."), false)
	return stack(gtx,
		func(gtx layout.Context) layout.Dimensions {
			return v.changeRow.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions { return v.change.Layout(gtx, th) })
		},
		func(gtx layout.Context) layout.Dimensions {
			return v.renewRow.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions { return v.renew.Layout(gtx, th) })
		},
	)
}

func (v *ownPane) layoutSets(gtx layout.Context, p *Page) layout.Dimensions {
	th := p.env.Th
	if v.sets == nil {
		v.sets = map[string]*setRow{}
	}
	live := off(gtx, v.setBusy)
	parts := []layout.Widget{
		prose(th, th.T.Body, th.R.Fg2, i18n.T("A set is one project's variables and the folder they belong to. A program run in that folder gets them by name.")),
	}
	for _, set := range p.d.sets {
		state := v.sets[set.ID]
		if state == nil {
			state = &setRow{}
			v.sets[set.ID] = state
		}
		state.refs.Kind, state.refs.Label, state.refs.Small, state.refs.Icon = kit.PlaqueQuiet, i18n.T("Copy references"), true, iconCopy
		state.remove.Kind, state.remove.Icon, state.remove.Small = kit.PlaqueQuiet, iconDelete, true
		state.remove.Description = i18n.Tf("Remove the set %s", set.Name)
		path := set.Path
		if path == "" {
			path = i18n.T("no folder")
		}
		holds := i18n.Tf("%d variables", set.Items)
		if set.Items == 1 {
			holds = i18n.T("1 variable")
		}
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						dims := stack(gtx,
							func(gtx layout.Context) layout.Dimensions {
								return kit.Label{Style: mono(th, 12), Color: th.R.Fg, MaxLines: 1}.Layout(gtx, th, set.Name)
							},
							func(gtx layout.Context) layout.Dimensions {
								return kit.Label{Style: th.T.Caption, Color: th.R.Fg2, MaxLines: 1}.Layout(gtx, th, i18n.Tf("%s, in %s", holds, path))
							},
						)
						named(gtx, image.Rectangle{Max: dims.Size}, set.Name, holds)
						return dims
					}),
					gapX(th.Sp.S2),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Source = live.Source
						return row(gtx,
							func(gtx layout.Context) layout.Dimensions { return state.refs.Layout(gtx, th) },
							func(gtx layout.Context) layout.Dimensions { return state.remove.Layout(gtx, th) },
						)
					}),
				)
			})
		})
	}
	v.setName.Label, v.setName.Mono, v.setName.Placeholder = i18n.T("New set"), true, "blog"
	v.setPath.Label, v.setPath.Mono, v.setPath.Placeholder = i18n.T("Its folder"), true, "/home/you/Work/blog"
	v.addSet.Kind, v.addSet.Label, v.addSet.Busy = kit.PlaqueTonal, i18n.T("Add the set"), v.setBusy
	parts = append(parts,
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: th.Sp.S4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.End}.Layout(gtx,
					layout.Flexed(2, func(gtx layout.Context) layout.Dimensions { return v.setName.Layout(gtx, th) }),
					gapX(th.Sp.S2),
					layout.Flexed(3, func(gtx layout.Context) layout.Dimensions { return v.setPath.Layout(gtx, th) }),
					gapX(th.Sp.S2),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return v.addSet.Layout(gtx, th) })
					}),
				)
			})
		},
		problem(th, v.setProblem),
	)
	return stack(gtx, parts...)
}

func (v *ownPane) layoutImport(gtx layout.Context, p *Page) layout.Dimensions {
	th := p.env.Th
	v.file.Label, v.file.Mono, v.file.Placeholder = i18n.T("File"), true, "~/Work/site/.env"
	v.read.Kind, v.read.Label = kit.PlaqueTonal, i18n.T("Read the names")
	parts := []layout.Widget{
		prose(th, th.T.Body, th.R.Fg2, i18n.T("Kura takes the variables of a .env file. You see the names before anything is stored, and never the values.")),
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.End}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return v.file.Layout(gtx, th) }),
					gapX(th.Sp.S2),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return v.read.Layout(gtx, th) })
					}),
				)
			})
		},
	}
	if len(v.names) > 0 {
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: th.Sp.S4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return v.layoutPreview(gtx, p)
			})
		})
	}
	if v.fileNote != "" {
		ink := th.R.Fg
		if v.fileFailed {
			ink = th.R.Jasper
		}
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: th.Sp.S2}.Layout(gtx, prose(th, th.T.Detail, ink, v.fileNote))
		})
	}
	return stack(gtx, parts...)
}

// layoutPreview is the names a file would bring, each marked with what the
// import would do to it, and the choices that change that.
func (v *ownPane) layoutPreview(gtx layout.Context, p *Page) layout.Dimensions {
	th := p.env.Th
	held := map[string]bool{}
	for _, item := range p.d.items {
		// a name is taken across variables and keys alike, in the set it would land in
		if item.Kind != kindLogin && (item.Set == v.into.chosen || item.Kind == kindKey) {
			held[item.Name] = true
		}
	}
	fresh, known := 0, 0
	for _, name := range v.names {
		if held[name] {
			known++
		} else {
			fresh++
		}
	}
	summary := i18n.Tf("%d names in the file: %d new, %d already in Kura.", len(v.names), fresh, known)
	doing := i18n.T("Those already in Kura keep their values.")
	if v.overwrite.Value {
		doing = i18n.T("Those already in Kura get the file's values.")
	}
	if known == 0 {
		doing = ""
	}
	v.overwrite.Label = i18n.T("Replace values that are already in Kura")
	v.bring.Kind, v.bring.Busy = kit.PlaqueGold, v.importing
	v.bring.Label = i18n.Tf("Import %d variables", len(v.names))
	if len(v.names) == 1 {
		v.bring.Label = i18n.T("Import 1 variable")
	}
	v.forget.Kind, v.forget.Label = kit.PlaqueQuiet, i18n.T("Forget the file")
	names := slices.Clone(v.names)
	return kit.OutlinedSlabContent(gtx, th, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return stack(gtx,
			prose(th, th.T.Detail, th.R.Fg, strings.TrimSpace(summary+" "+doing)),
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: th.Sp.S3, Bottom: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layoutNames(gtx, th, names, held, v.overwrite.Value)
				})
			},
			func(gtx layout.Context) layout.Dimensions { return v.into.Layout(gtx, th, p.d.sets) },
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return v.overwrite.Layout(gtx, th) })
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: th.Sp.S4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return row(gtx,
						func(gtx layout.Context) layout.Dimensions { return v.bring.Layout(gtx, th) },
						func(gtx layout.Context) layout.Dimensions { return v.forget.Layout(gtx, th) },
					)
				})
			},
		)
	})
}

// layoutNames lists the names in columns, each with what happens to it.
func layoutNames(gtx layout.Context, th *theme.Theme, names []string, held map[string]bool, overwrite bool) layout.Dimensions {
	width := gtx.Constraints.Max.X
	columns := max(1, width/gtx.Dp(300))
	cell := width / columns
	lineHeight := gtx.Dp(22)
	rows := (len(names) + columns - 1) / columns
	for i, name := range names {
		// down each column first, so the file's order reads top to bottom
		column, line := i/rows, i%rows
		fate, ink := i18n.T("new"), th.R.Fg
		switch {
		case held[name] && overwrite:
			fate = i18n.T("replaced")
		case held[name]:
			fate, ink = i18n.T("kept"), th.R.Fg2
		}
		origin := image.Pt(column*cell, line*lineHeight)
		label, labelDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Point{}
			gtx.Constraints.Max.X = cell - gtx.Dp(88)
			return kit.Label{Style: mono(th, 12), Color: ink, MaxLines: 1}.Layout(gtx, th, name)
		})
		place(gtx, origin, label)
		tag, _ := record(gtx, caps(th, fate))
		place(gtx, origin.Add(image.Pt(labelDims.Size.X+gtx.Dp(th.Sp.S2), gtx.Dp(2))), tag)
		named(gtx, image.Rectangle{Min: origin, Max: origin.Add(image.Pt(cell, lineHeight))}, name, fate)
	}
	return layout.Dimensions{Size: image.Pt(width, rows*lineHeight)}
}

// layoutProtects is the four plain lines on what the store does and does
// not keep safe.
func layoutProtects(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	lines := []string{
		i18n.T("Values never go to a model or a harness. They go only to the host, the program or the window you bound."),
		i18n.T("Another program running as you, outside the Shield, can still watch the keyboard, fake a window or read a running program's environment."),
		i18n.T("Hiding a value in a program's output is a net for accidents, not a guarantee, and values shorter than six characters are not hidden."),
		i18n.T("The store file is sealed with your passphrase and the recovery code."),
	}
	parts := make([]layout.Widget, len(lines))
	for i, line := range lines {
		parts[i] = func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: unitIf(i > 0, th.Sp.S3)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Start}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Top: 3}.Layout(gtx, kit.Text(th, th.T.MonoSm, th.R.Fg2, kit.Pad2(i+1)))
					}),
					gapX(th.Sp.S3),
					layout.Flexed(1, prose(th, th.T.Body, th.R.Fg, line)),
				)
			})
		}
	}
	return stack(gtx, parts...)
}

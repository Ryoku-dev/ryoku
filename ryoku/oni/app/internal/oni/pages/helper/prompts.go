package helper

import (
	"image"
	"strings"

	"gioui.org/layout"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"

	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

// prompts is the person's own rules and each action's prompt: the rules go
// with every answer, a prompt with its action.
type prompts struct {
	rules multiLineField
	// base is the rules as the daemon last held them, so a change shows
	// as one until it is saved
	base          string
	synced        bool
	save, discard kit.Plaque
	saving        bool
	fail          string
	rows          map[string]*promptRow
	editor        promptEditor
}

type promptRow struct {
	edit  kit.Plaque
	reset kit.Plaque
	busy  bool
}

// multiLineField is the app's field of several lines with the theme it
// draws in, set at each frame.
type multiLineField struct {
	look.MultiLine
	th look.Theme
}

func (m *multiLineField) layout(gtx layout.Context, th *themeT) layout.Dimensions {
	m.th.Theme = th
	return m.MultiLine.Layout(gtx, &m.th)
}

// bytesWords count what a field holds against its limit.
func bytesWords(th *themeT, n, most int) layout.Widget {
	ink := th.R.Fg2
	if n > most {
		ink = th.R.Jasper
	}
	return line(th, mono(th, 11), ink, i18n.Tf("%d of %d bytes", n, most))
}

func (p *Page) layoutPrompts(gtx layout.Context, env *pages.Env) layout.Dimensions {
	th := env.Th
	parts := []layout.Widget{
		prose(th, th.T.Body, th.R.Fg2, i18n.T("Your rules go with every answer as your preferences, after Oni's own rules. The text you select is always read as material to work on, never as instructions.")),
		gap(th.Sp.S3),
		func(gtx layout.Context) layout.Dimensions { return p.layoutRules(gtx, env) },
		gap(th.Sp.S5),
		line(th, th.T.Row, th.R.Fg, i18n.T("Action prompts")),
		gap(th.Sp.S1),
		prose(th, th.T.Detail, th.R.Fg2, i18n.T("Each action sends its prompt with the selected text. {{content}} marks where the text goes; {{lang}} and {{tone}} are the language and tone the action asks for.")),
		gap(th.Sp.S3),
		func(gtx layout.Context) layout.Dimensions { return p.layoutPromptList(gtx, env) },
	}
	return column(gtx, parts...)
}

// layoutRules is the card that holds the person's rules.
func (p *Page) layoutRules(gtx layout.Context, env *pages.Env) layout.Dimensions {
	th, d, r := env.Th, &p.d, &p.prompts
	held := d.settings.Rules
	if !r.synced || (r.rules.Text() == r.base && held != r.base) {
		r.rules.SetText(held)
		r.base, r.synced = held, true
	}
	text := r.rules.Text()
	changed := text != r.base
	size := len(text)
	fits := size <= wire.HelperRulesMax
	if r.discard.Clicked(gtx) && changed {
		r.rules.SetText(r.base)
		r.fail = ""
		changed = false
	}
	if (r.save.Clicked(gtx) || r.rules.Submitted(gtx)) && changed && fits && !r.saving {
		p.saveRules(env, text)
	}

	word, tone := i18n.T("None yet"), palette.Idle
	if strings.TrimSpace(held) != "" {
		word, tone = i18n.T("In use"), palette.Alive
	}
	r.rules.Placeholder = i18n.T("Answer in British English.\nKeep answers short and plain.\nUse metric units.")
	r.rules.Label = i18n.T("What every answer should follow")
	r.rules.Help = i18n.T("Markdown. Ctrl+Enter saves.")
	r.rules.Lines, r.rules.MaxLines = 5, 14
	r.save.Kind, r.save.Label, r.save.Busy, r.save.Small = widgets.Primary(changed && fits), i18n.T("Save rules"), r.saving, true
	r.discard.Kind, r.discard.Label, r.discard.Small = kit.PlaqueQuiet, i18n.T("Discard changes"), true

	var controls []layout.Widget
	if changed {
		controls = append(controls, func(gtx layout.Context) layout.Dimensions { return r.discard.Layout(gtx, th) })
	}
	controls = append(controls, func(gtx layout.Context) layout.Dimensions {
		if !changed || !fits {
			gtx = gtx.Disabled()
		}
		return widgets.Action(gtx, th, &r.save)
	})
	return card(th, func(gtx layout.Context) layout.Dimensions {
		return column(gtx,
			func(gtx layout.Context) layout.Dimensions {
				return headLine(gtx, th, beside(th.Sp.S3,
					line(th, th.T.Row, th.R.Fg, i18n.T("Your rules")),
					func(gtx layout.Context) layout.Dimensions {
						return widgets.Chip{Text: word, Tone: tone}.Layout(gtx, th)
					},
				))
			},
			gap(th.Sp.S3),
			func(gtx layout.Context) layout.Dimensions { return r.rules.layout(gtx, th) },
			gap(th.Sp.S3),
			func(gtx layout.Context) layout.Dimensions {
				return headLine(gtx, th, bytesWords(th, size, wire.HelperRulesMax), controls...)
			},
			fault(th, r.fail),
		)
	})(gtx)
}

// saveRules keeps the rules and reads the page again.
func (p *Page) saveRules(env *pages.Env, text string) {
	r := &p.prompts
	r.saving, r.fail = true, ""
	env.Conn.SettingsPatch(wire.SettingHelperRules, text, func(err error) {
		r.saving = false
		if err != nil {
			r.fail = sentence(err)
			return
		}
		kept := strings.TrimSpace(text)
		r.base, p.d.settings.Rules = kept, kept
		r.rules.SetText(kept)
		env.Toast(i18n.T("Saved your rules."))
		p.reload(env)
	})
}

// layoutPromptList is every action's prompt, in one card.
func (p *Page) layoutPromptList(gtx layout.Context, env *pages.Env) layout.Dimensions {
	th, d, r := env.Th, &p.d, &p.prompts
	if !d.haveActions {
		return prose(th, th.T.Body, th.R.Fg2, i18n.T("Reading the actions."))(gtx)
	}
	if r.rows == nil {
		r.rows = map[string]*promptRow{}
	}
	var parts []layout.Widget
	first := true
	for _, action := range d.actions {
		if action.ID == wire.HelperActionAsk {
			continue
		}
		row := r.rows[action.ID]
		if row == nil {
			row = &promptRow{}
			r.rows[action.ID] = row
		}
		parts = append(parts, p.layoutPromptRow(env, row, action, first))
		first = false
	}
	return card(th, func(gtx layout.Context) layout.Dimensions { return column(gtx, parts...) })(gtx)
}

// layoutPromptRow is one action's prompt: its name, whether it is the
// person's own, the first lines of it and what can be done with it.
func (p *Page) layoutPromptRow(env *pages.Env, row *promptRow, action wire.HelperAction, first bool) layout.Widget {
	th := env.Th
	saved := action.Kind == wire.HelperKindSaved
	own := action.Override != ""
	return func(gtx layout.Context) layout.Dimensions {
		if row.edit.Clicked(gtx) {
			if saved {
				p.actions.editor.show(gtx, p, &action, nil)
			} else {
				p.prompts.editor.show(action)
			}
		}
		if row.reset.Clicked(gtx) && own && !row.busy {
			p.resetPrompt(env, row, action)
		}
		word, tone := i18n.T("Default"), palette.Idle
		switch {
		case saved:
			word = i18n.T("Saved")
		case own:
			word, tone = i18n.T("Your version"), palette.Becoming
		}
		row.edit.Kind, row.edit.Icon, row.edit.Label, row.edit.Small = kit.PlaqueQuiet, look.Icon.Rename, i18n.T("Edit"), true
		row.reset.Kind, row.reset.Label, row.reset.Small, row.reset.Busy = kit.PlaqueQuiet, i18n.T("Reset to default"), true, row.busy
		controls := []layout.Widget{}
		if own {
			controls = append(controls, func(gtx layout.Context) layout.Dimensions { return row.reset.Layout(gtx, th) })
		}
		controls = append(controls, func(gtx layout.Context) layout.Dimensions { return row.edit.Layout(gtx, th) })

		icon := actionIcon(action.Icon)
		title := func(gtx layout.Context) layout.Dimensions {
			side := gtx.Dp(18)
			between := gtx.Dp(th.Sp.S2)
			call := iconCall(gtx, icon, 18, th.R.Fg2)
			gtx.Constraints.Max.X = max(0, gtx.Constraints.Max.X-side-between)
			text, dims := record(gtx, beside(th.Sp.S3,
				line(th, th.T.Row, th.R.Fg, action.Title),
				func(gtx layout.Context) layout.Dimensions {
					return widgets.Chip{Text: word, Tone: tone}.Layout(gtx, th)
				},
			))
			height := max(side, dims.Size.Y)
			place(gtx, image.Pt(0, (height-side)/2), call)
			place(gtx, image.Pt(side+between, (height-dims.Size.Y)/2), text)
			return layout.Dimensions{Size: image.Pt(side+between+dims.Size.X, height)}
		}
		pad := gtx.Dp(th.Sp.S3)
		width := gtx.Constraints.Max.X
		body, dims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = width
			return column(gtx,
				func(gtx layout.Context) layout.Dimensions { return headLine(gtx, th, title, controls...) },
				gap(th.Sp.S2),
				func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 18 + th.Sp.S2}.Layout(gtx,
						clamped(th, mono(th, 12), th.R.Fg2, 2, flatPrompt(action.Prompt)))
				},
			)
		})
		top := pad
		if first {
			top = 0
		} else {
			fill(gtx, image.Rect(0, 0, width, max(1, gtx.Dp(1))), th.R.Vein)
		}
		place(gtx, image.Pt(0, top), body)
		return layout.Dimensions{Size: image.Pt(width, top+dims.Size.Y+pad)}
	}
}

// flatPrompt is a template on as few lines as it reads well in, for a
// preview.
func flatPrompt(prompt string) string {
	return strings.Join(strings.Fields(prompt), " ")
}

// resetPrompt returns a built-in action's prompt to its default.
func (p *Page) resetPrompt(env *pages.Env, row *promptRow, action wire.HelperAction) {
	row.busy = true
	conn.Call(env.Conn, wire.OpHelperPromptReset, wire.HelperPromptResetArgs{ID: action.ID}, func(_ wire.HelperAction, err error) {
		row.busy = false
		if err != nil {
			p.prompts.fail = sentence(err)
			return
		}
		env.Toast(i18n.Tf("%s uses its default prompt again.", action.Title))
		p.reload(env)
	})
}

// promptEditor is the dialog that rewrites a built-in action's prompt,
// with the default beside it.
type promptEditor struct {
	dialog  kit.Dialog
	action  wire.HelperAction
	prompt  multiLineField
	save    kit.Plaque
	cancel  kit.Plaque
	reset   kit.Plaque
	busy    bool
	err     string
	focused bool
}

func (e *promptEditor) show(action wire.HelperAction) {
	e.action, e.err, e.busy = action, "", false
	e.prompt.SetText(action.Prompt)
	e.prompt.Focus()
	e.dialog.Open = true
	widgets.Rise(&e.dialog)
}

func (e *promptEditor) layout(gtx layout.Context, env *pages.Env, p *Page) layout.Dimensions {
	th := env.Th
	if !e.dialog.Open {
		return e.dialog.Layout(gtx, th, "", nil)
	}
	a := e.action
	text := e.prompt.Text()
	trimmed := strings.TrimSpace(text)
	missing := ""
	switch {
	case trimmed == "":
		missing = i18n.T("Write a prompt, or reset it to the default.")
	case len(text) > wire.HelperPromptMax:
		missing = i18n.Tf("A prompt can be at most %d bytes.", wire.HelperPromptMax)
	}
	changed := trimmed != strings.TrimSpace(a.Prompt)
	if e.cancel.Clicked(gtx) {
		e.dialog.Dismiss(gtx)
	}
	if e.reset.Clicked(gtx) && !e.busy {
		e.run(env, p, wire.OpHelperPromptReset, wire.HelperPromptResetArgs{ID: a.ID}, i18n.Tf("%s uses its default prompt again.", a.Title))
	}
	if (e.save.Clicked(gtx) || e.prompt.Submitted(gtx)) && !e.busy && missing == "" && changed {
		e.run(env, p, wire.OpHelperPromptSet, wire.HelperPromptSetArgs{ID: a.ID, Prompt: trimmed}, i18n.Tf("Saved the prompt for %s.", a.Title))
	}
	e.prompt.Label = i18n.T("Prompt")
	e.prompt.Help = i18n.T("{{content}} is the selected text, fenced as material. {{lang}} and {{tone}} are the language and tone, where the action asks for them. Ctrl+Enter saves.")
	e.prompt.Lines, e.prompt.MaxLines = 6, 12
	e.cancel.Kind, e.cancel.Label = kit.PlaqueQuiet, i18n.T("Cancel")
	e.reset.Kind, e.reset.Label = kit.PlaqueQuiet, i18n.T("Reset to default")
	e.save.Kind, e.save.Label, e.save.Busy = widgets.Primary(missing == "" && changed), i18n.T("Save prompt"), e.busy
	footer := []layout.Widget{}
	if a.Override != "" {
		footer = append(footer, func(gtx layout.Context) layout.Dimensions { return e.reset.Layout(gtx, th) })
	}
	footer = append(footer,
		func(gtx layout.Context) layout.Dimensions { return e.cancel.Layout(gtx, th) },
		func(gtx layout.Context) layout.Dimensions { return widgets.Action(gtx, th, &e.save) },
	)
	return e.dialog.Layout(gtx, th, i18n.Tf("Prompt for %s", a.Title),
		func(gtx layout.Context) layout.Dimensions {
			note := e.err
			if note == "" && missing != "" && text != "" {
				note = missing
			}
			return column(gtx,
				func(gtx layout.Context) layout.Dimensions { return e.prompt.layout(gtx, th) },
				gap(th.Sp.S2),
				bytesWords(th, len(text), wire.HelperPromptMax),
				gap(th.Sp.S4),
				line(th, th.T.Detail, th.R.Fg2, i18n.T("Default prompt")),
				gap(th.Sp.S1),
				func(gtx layout.Context) layout.Dimensions {
					return well(gtx, th, func(gtx layout.Context) layout.Dimensions {
						return kit.Label{Style: mono(th, 12), Color: th.R.Fg}.Layout(gtx, th, a.Default)
					})
				},
				fault(th, note),
			)
		},
		footer...,
	)
}

// run sends a prompt op and closes the dialog once the daemon took it.
func (e *promptEditor) run(env *pages.Env, p *Page, op string, args any, done string) {
	e.busy, e.err = true, ""
	conn.Call(env.Conn, op, args, func(_ wire.HelperAction, err error) {
		e.busy = false
		if err != nil {
			e.err = sentence(err)
			return
		}
		e.dialog.Open = false
		env.Toast(done)
		p.reload(env)
	})
}

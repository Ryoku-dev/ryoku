package kura

import (
	"image"
	"strings"

	"gioui.org/layout"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"

	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

// draftPane is the work pane while something new is being added.
type draftPane struct {
	sheet widgets.Sheet
	kind  string

	name, value, note, provider kit.TextField
	username, password, seed    kit.TextField
	sets                        setChooser
	create, cancel              kit.Plaque

	busy    bool
	problem string
	focused bool
}

// begin empties the pane for a new item of a kind.
func (v *draftPane) begin(kind, set string) {
	*v = draftPane{kind: kind, sheet: widgets.Sheet{Max: sheetMax}}
	v.sets.chosen = set
}

// clear forgets what was typed: a draft holds a secret until it is sent.
func (v *draftPane) clear() { v.begin(v.kind, "") }

// itemName writes a variable's or a key's name the way programs read it.
func itemName(kind, typed string) string {
	typed = strings.TrimSpace(typed)
	if kind == kindLogin {
		return typed
	}
	return strings.ToUpper(strings.ReplaceAll(typed, "-", "_"))
}

func (v *draftPane) submit(p *Page) {
	if v.busy {
		return
	}
	in := wire.ItemInput{Kind: v.kind, Name: itemName(v.kind, v.name.Text()), Note: strings.TrimSpace(v.note.Text())}
	secret := v.value.Text()
	switch v.kind {
	case kindVariable:
		in.Set = v.sets.chosen
		in.Value = &secret
	case kindKey:
		in.Provider = strings.TrimSpace(v.provider.Text())
		in.Value = &secret
	default:
		secret = v.password.Text()
		username := strings.TrimSpace(v.username.Text())
		in.Username, in.Password = &username, &secret
		if seed := strings.TrimSpace(v.seed.Text()); seed != "" {
			in.CodeSeed = &seed
		}
	}
	switch {
	case in.Name == "":
		v.problem = i18n.T("Give it a name first.")
		return
	case secret == "" && v.kind == kindLogin:
		v.problem = i18n.T("Type the password first.")
		return
	case secret == "":
		v.problem = i18n.T("Type or paste the value first.")
		return
	}
	v.busy, v.problem = true, ""
	env := p.env
	p.send(in, func(saved wire.Item, err error) {
		v.busy = false
		if err != nil {
			v.problem = sentence(err)
			return
		}
		v.clear()
		p.choose(saved.ID)
		env.Toast(i18n.Tf("%s is in Kura. Bind it to the place that may use it.", saved.Name))
	})
}

func (v *draftPane) Layout(gtx layout.Context, p *Page) layout.Dimensions {
	th := p.env.Th
	sent := false
	for _, field := range []*kit.TextField{&v.name, &v.value, &v.note, &v.provider, &v.username, &v.password, &v.seed} {
		if submits(gtx, field) {
			sent = true
		}
	}
	if sent || v.create.Clicked(gtx) {
		v.submit(p)
	}
	if v.cancel.Clicked(gtx) {
		v.clear()
		p.closeDraft()
	}
	if !v.focused {
		v.focused = true
		v.name.Focus(gtx)
	}

	title, lead, example := i18n.T("Add a variable"), i18n.T("A variable is a setting a program reads by name. In Kura it stays out of files and out of a model's sight."), "DATABASE_URL"
	switch v.kind {
	case kindKey:
		title, lead, example = i18n.T("Add a key"), i18n.T("A key signs requests to a service. Bound to the service's host, programs use it without ever holding it."), "STRIPE_API_KEY"
	case kindLogin:
		title, lead, example = i18n.T("Add a login"), i18n.T("A login is a username and a password, with the one-time code when the site asks for one."), "GitHub"
	}
	v.name.Label, v.name.Mono, v.name.Placeholder = i18n.T("Name"), v.kind != kindLogin, example
	v.name.Help = i18n.T("Capitals, digits and underscores, as a program reads it.")
	if v.kind == kindLogin {
		v.name.Help = i18n.T("What you call it, such as the site's name.")
	}
	v.value.Label, v.value.Secret, v.value.Mono = i18n.T("Value"), true, true
	v.value.Placeholder = i18n.T("Paste or type it")
	v.note.Label, v.note.Placeholder = i18n.T("Note"), i18n.T("What it is for")
	v.provider.Label, v.provider.Mono, v.provider.Placeholder = i18n.T("Provider"), true, "anthropic"
	v.provider.Help = i18n.T("The model provider this key belongs to, if it is one.")
	v.username.Label, v.username.Mono = i18n.T("Username"), true
	v.password.Label, v.password.Secret, v.password.Mono = i18n.T("Password"), true, true
	v.seed.Label, v.seed.Secret, v.seed.Mono = i18n.T("One-time code seed"), true, true
	v.seed.Help = i18n.T("Only if the site asks for a six-digit code. The seed it shows, or its otpauth:// address.")
	v.create.Kind, v.create.Label, v.create.Busy = kit.PlaqueGold, i18n.Tf("Add the %s", kindName(v.kind)), v.busy
	v.cancel.Kind, v.cancel.Label = kit.PlaqueQuiet, i18n.T("Cancel")

	field := func(f *kit.TextField) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions { return f.Layout(gtx, th) }
	}
	gap := func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(0, gtx.Dp(th.Sp.S3))}
	}
	fields := []layout.Widget{field(&v.name), gap}
	switch v.kind {
	case kindVariable:
		fields = append(fields, field(&v.value), gap, func(gtx layout.Context) layout.Dimensions { return v.sets.Layout(gtx, th, p.d.sets) }, gap)
	case kindKey:
		fields = append(fields, field(&v.value), gap, field(&v.provider), gap)
	default:
		fields = append(fields, field(&v.username), gap, field(&v.password), gap, field(&v.seed), gap)
	}
	fields = append(fields, field(&v.note), problem(th, v.problem),
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: th.Sp.S4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return row(gtx,
					func(gtx layout.Context) layout.Dimensions { return v.create.Layout(gtx, th) },
					func(gtx layout.Context) layout.Dimensions { return v.cancel.Layout(gtx, th) },
				)
			})
		},
	)
	return v.sheet.Layout(gtx, th,
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: th.Sp.S4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return stack(gtx,
					caps(th, i18n.Tf("New %s", kindName(v.kind))),
					func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Top: th.Sp.S1, Bottom: th.Sp.S2}.Layout(gtx, kit.Text(th, th.T.Section, th.R.Fg, title))
					},
					prose(th, th.T.Body, th.R.Fg2, lead),
				)
			})
		},
		func(gtx layout.Context) layout.Dimensions {
			return kit.SlabContent(gtx, th, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return stack(gtx, fields...)
			})
		},
	)
}

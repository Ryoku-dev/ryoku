package models

import (
	"slices"
	"strings"

	"gioui.org/layout"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"

	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

var (
	protocols = []string{"chat", "responses", "anthropic"}
	authWays  = []string{"bearer", "header", "none"}
)

// providerForm adds a provider of the reader's own, edits one, or changes
// the address of a server on this machine.
type providerForm struct {
	dialog  kit.Dialog
	editing wire.Provider
	edit    bool

	name     kit.TextField
	address  kit.TextField
	header   kit.TextField
	private  kit.Toggle
	protocol kit.Segmented
	auth     kit.Segmented
	cancel   kit.Plaque
	save     kit.Plaque
	need     need

	busy    bool
	err     string
	focus   bool
	savedID string
	done    bool
}

func (f *providerForm) openNew(gtx layout.Context, opener any, from *widgets.Anchor) {
	f.editing, f.edit = wire.Provider{}, false
	f.name.SetText("")
	f.address.SetText("")
	f.header.SetText("")
	f.protocol.Selected, f.auth.Selected, f.private.Value = 0, 0, false
	f.show(gtx, opener, from)
}

func (f *providerForm) openEdit(gtx layout.Context, p wire.Provider, opener any, from *widgets.Anchor) {
	f.editing, f.edit = p, true
	f.name.SetText(p.Name)
	f.address.SetText(p.BaseURL)
	f.header.SetText("")
	f.protocol.Selected = max(0, slices.Index(protocols, p.Protocol))
	way, name, _ := strings.Cut(p.Auth, ":")
	f.auth.Selected = max(0, slices.Index(authWays, way))
	f.header.SetText(name)
	f.private.Value = p.AllowPrivate
	f.show(gtx, opener, from)
}

func (f *providerForm) show(gtx layout.Context, opener any, from *widgets.Anchor) {
	f.err, f.busy, f.focus = "", false, true
	f.need.reset()
	f.dialog.Open, f.dialog.Opener = true, opener
	widgets.Grow(gtx, &f.dialog, from)
	gtx.Execute(layoutAgain)
}

// saved reports once the id of the provider a save made or changed.
func (f *providerForm) saved() (string, bool) {
	done := f.done
	f.done = false
	return f.savedID, done
}

func (f *providerForm) local() bool { return f.edit && f.editing.Kind == kindLocal }

// waiting is what the form still needs before it can be sent, and the field
// that takes it. An address on this computer or a private network is reached
// only when the reader allows it, which Oni says here in the reader's words
// before the daemon refuses in its own.
func (f *providerForm) waiting() (string, func(layout.Context)) {
	address := strings.TrimSpace(f.address.Text())
	switch {
	case !f.local() && strings.TrimSpace(f.name.Text()) == "":
		return i18n.T("Give the provider a name."), f.name.Focus
	case address == "":
		return i18n.T("Type the address of its API."), f.address.Focus
	case !f.local() && f.auth.Selected == 1 && strings.TrimSpace(f.header.Text()) == "":
		return i18n.T("Name the header the key goes in, such as X-Api-Key."), f.header.Focus
	case !f.local() && privateAddress(address) && !f.private.Value:
		return i18n.T("That address is on this computer or a private network. Turn on Allow this address to let Oni reach it."), nil
	}
	return "", nil
}

// submit sends a form that is not waiting for anything.
func (f *providerForm) submit(env *pages.Env) {
	p := plain(f.editing)
	p.BaseURL = strings.TrimSpace(f.address.Text())
	p.AllowPrivate = !f.local() && privateAddress(p.BaseURL)
	if !f.local() {
		p.Name = strings.TrimSpace(f.name.Text())
		p.Protocol = protocols[f.protocol.Selected]
		p.Auth = authWays[f.auth.Selected]
		if p.Auth == "header" {
			p.Auth = "header:" + strings.TrimSpace(f.header.Text())
		}
	}
	if !f.edit {
		p.Enabled = true
	}
	f.busy, f.err = true, ""
	conn.Call(env.Conn, wire.OpGateProviderPut, wire.GateProviderPutArgs{Provider: p}, func(saved wire.Provider, err error) {
		f.busy = false
		if err != nil {
			f.err = sentence(err)
			return
		}
		f.savedID, f.done = saved.ID, true
		f.dialog.Open = false
	})
}

func (f *providerForm) Layout(gtx layout.Context, env *pages.Env) {
	th := env.Th
	if f.cancel.Clicked(gtx) {
		f.dialog.Dismiss(gtx)
	}
	typed := submitted(gtx, &f.name.Editor)
	typed = submitted(gtx, &f.address.Editor) || typed
	typed = submitted(gtx, &f.header.Editor) || typed
	missing, focus := f.waiting()
	if (f.save.Clicked(gtx) || typed) && f.dialog.Open && !f.busy && !f.need.holds(gtx, missing, focus) {
		f.submit(env)
	}
	if f.focus && f.dialog.Open {
		f.focus = false
		if f.local() {
			f.address.Focus(gtx)
		} else {
			f.name.Focus(gtx)
		}
	}
	env.Dialog(func(gtx layout.Context) layout.Dimensions {
		title, action := i18n.T("Add a provider"), i18n.T("Add provider")
		if f.edit {
			title, action = i18n.Tf("Edit %s", f.editing.Name), i18n.T("Save provider")
		}
		f.name.Label, f.name.Placeholder = i18n.T("Name"), i18n.T("Lab server")
		f.address.Label, f.address.Mono, f.address.Placeholder = i18n.T("Address of its API"), true, "https://host.example/v1"
		f.header.Label, f.header.Mono, f.header.Placeholder = i18n.T("Header name"), true, "X-Api-Key"
		f.protocol.Labels = []string{i18n.T("Chat"), i18n.T("Responses"), i18n.T("Anthropic")}
		f.auth.Labels = []string{i18n.T("Bearer"), i18n.T("Header"), i18n.T("Keyless")}
		f.cancel.Kind, f.cancel.Label = kit.PlaqueQuiet, i18n.T("Cancel")
		f.save.Kind, f.save.Label, f.save.Busy = widgets.Primary(missing == ""), action, f.busy
		// the label stands beside its control: the dialog has to fit a short window whole
		labelled := func(label string, control layout.Widget) layout.Widget {
			return func(gtx layout.Context) layout.Dimensions {
				return spread(gtx, th,
					func(gtx layout.Context) layout.Dimensions { return line(gtx, th, th.T.Detail, th.R.Fg2, label) },
					control,
				)
			}
		}
		fields := []layout.Widget{func(gtx layout.Context) layout.Dimensions { return f.address.Layout(gtx, th) }}
		if !f.local() {
			fields = []layout.Widget{
				func(gtx layout.Context) layout.Dimensions { return f.name.Layout(gtx, th) },
				fields[0],
				labelled(i18n.T("It speaks"), func(gtx layout.Context) layout.Dimensions { return f.protocol.Layout(gtx, th) }),
				labelled(i18n.T("Its key goes as"), func(gtx layout.Context) layout.Dimensions { return f.auth.Layout(gtx, th) }),
			}
			if f.auth.Selected == 1 {
				fields = append(fields, func(gtx layout.Context) layout.Dimensions { return f.header.Layout(gtx, th) })
			}
			if privateAddress(strings.TrimSpace(f.address.Text())) {
				fields = append(fields, func(gtx layout.Context) layout.Dimensions {
					return spread(gtx, th,
						func(gtx layout.Context) layout.Dimensions {
							return wrap(gtx, th, th.T.Detail, th.R.Fg2, i18n.T("This address is on this computer or a private network. Oni reaches such an address only when you allow it."))
						},
						func(gtx layout.Context) layout.Dimensions {
							f.private.Label = i18n.T("Allow this address")
							return f.private.Layout(gtx, th)
						},
					)
				})
			}
		}
		fields = append(fields, func(gtx layout.Context) layout.Dimensions {
			if f.err != "" {
				return problem(gtx, th, f.err)
			}
			return wanted(gtx, th, f.need.said(missing))
		})
		return f.dialog.Layout(gtx, th, title,
			func(gtx layout.Context) layout.Dimensions { return dialogBody(gtx, th, fields...) },
			func(gtx layout.Context) layout.Dimensions { return f.cancel.Layout(gtx, th) },
			func(gtx layout.Context) layout.Dimensions { return widgets.Action(gtx, th, &f.save) },
		)
	})
}

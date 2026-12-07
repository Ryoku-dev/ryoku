package models

import (
	"image"
	"strings"

	"gioui.org/layout"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

// clientForm makes a client and then shows its token, once.
type clientForm struct {
	dialog kit.Dialog
	name   kit.TextField
	cancel kit.Plaque
	save   kit.Plaque
	need   need
	copy   kit.Plaque
	done   kit.Plaque
	busy   bool
	err    string
	focus  bool

	// token is held only while the dialog shows it
	token  string
	client wire.Client
	copied bool
	id     string
	fresh  bool
}

func (f *clientForm) open(gtx layout.Context, opener any, from *widgets.Anchor) {
	f.name.SetText("")
	f.err, f.busy, f.focus, f.token, f.copied = "", false, true, "", false
	f.need.reset()
	f.dialog.Open, f.dialog.Opener = true, opener
	widgets.Grow(gtx, &f.dialog, from)
	gtx.Execute(layoutAgain)
}

// made reports once the id of a client the form made.
func (f *clientForm) made() (string, bool) {
	fresh := f.fresh
	f.fresh = false
	return f.id, fresh
}

func (f *clientForm) Layout(gtx layout.Context, env *pages.Env) {
	th := env.Th
	if f.cancel.Clicked(gtx) {
		f.dialog.Dismiss(gtx)
	}
	if f.done.Clicked(gtx) {
		f.dialog.Dismiss(gtx)
	}
	// the token leaves with the dialog, however it was closed
	if f.dialog.Closed() {
		f.token = ""
	}
	if f.copy.Clicked(gtx) && f.token != "" {
		copyText(gtx, f.token)
		f.copied = true
	}
	name := strings.TrimSpace(f.name.Text())
	missing := ""
	if name == "" {
		missing = i18n.T("Give the client a name, such as the program that will use it.")
	}
	if (f.save.Clicked(gtx) || submitted(gtx, &f.name.Editor)) && f.dialog.Open && !f.busy && f.token == "" {
		if !f.need.holds(gtx, missing, f.name.Focus) {
			f.busy, f.err = true, ""
			env.Conn.GateClientCreate(wire.GateClientCreateArgs{Name: name}, func(result wire.GateClientCreateResult, err error) {
				f.busy = false
				if err != nil {
					f.err = sentence(err)
					return
				}
				f.token, f.client, f.copied = result.Token, result.Client, false
				f.id, f.fresh = result.Client.ID, true
			})
		}
	}
	if f.focus && f.dialog.Open {
		f.focus = false
		f.name.Focus(gtx)
	}
	env.Dialog(func(gtx layout.Context) layout.Dimensions {
		if f.token != "" {
			return f.shown(gtx, env)
		}
		f.name.Label, f.name.Placeholder = i18n.T("Name"), i18n.T("Backup script")
		f.cancel.Kind, f.cancel.Label = kit.PlaqueQuiet, i18n.T("Cancel")
		f.save.Kind, f.save.Label, f.save.Busy = widgets.Primary(missing == ""), i18n.T("Make client"), f.busy
		return f.dialog.Layout(gtx, th, i18n.T("New client"),
			func(gtx layout.Context) layout.Dimensions {
				return dialogBody(gtx, th,
					func(gtx layout.Context) layout.Dimensions {
						return wrap(gtx, th, th.T.Body, th.R.Fg2, i18n.T("A client is a program allowed to use the Gate. Oni gives it a token, which the program sends as its API key."))
					},
					func(gtx layout.Context) layout.Dimensions { return f.name.Layout(gtx, th) },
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

// shown is the dialog once the client exists: its token, the way to copy
// it, and the plain fact that this is the only time it is shown.
func (f *clientForm) shown(gtx layout.Context, env *pages.Env) layout.Dimensions {
	th := env.Th
	f.copy.Kind, f.copy.Icon, f.copy.Label = kit.PlaqueGold, iconCopy, i18n.T("Copy token")
	if f.copied {
		f.copy.Kind, f.copy.Label = kit.PlaqueTonal, i18n.T("Copied")
	}
	f.done.Kind, f.done.Label = kit.PlaqueQuiet, i18n.T("Done")
	endpoint := env.Snap.Gate.Endpoint
	return f.dialog.Layout(gtx, th, i18n.Tf("Token for %s", f.client.Name),
		func(gtx layout.Context) layout.Dimensions {
			return dialogBody(gtx, th,
				func(gtx layout.Context) layout.Dimensions {
					return wrap(gtx, th, th.T.Body, th.R.Fg, i18n.T("This token is not shown again. Copy it now and give it to the program as its API key."))
				},
				func(gtx layout.Context) layout.Dimensions {
					pad := gtx.Dp(th.Sp.S3)
					inner := gtx
					inner.Constraints = layout.Constraints{Max: image.Pt(max(0, gtx.Constraints.Max.X-2*pad), gtx.Constraints.Max.Y)}
					call, dims := rec(inner, func(gtx layout.Context) layout.Dimensions { return wrap(gtx, th, mono(th, 12), th.R.Fg, f.token) })
					bounds := image.Rect(0, 0, gtx.Constraints.Max.X, dims.Size.Y+2*pad)
					kit.Fill(gtx, th, bounds, gtx.Dp(th.Cut.Small), th.R.Field)
					at(gtx, image.Pt(pad, pad), call)
					named(gtx, bounds, i18n.T("Token"), i18n.T("Shown once"))
					return layout.Dimensions{Size: bounds.Size()}
				},
				func(gtx layout.Context) layout.Dimensions {
					if endpoint == "" {
						return wrap(gtx, th, th.T.Detail, th.R.Fg2, i18n.T("The program reaches the Gate at its endpoint once the Gate is on."))
					}
					return wrap(gtx, th, th.T.Detail, th.R.Fg2, i18n.Tf("The program reaches the Gate at %s.", endpoint))
				},
			)
		},
		func(gtx layout.Context) layout.Dimensions { return f.done.Layout(gtx, th) },
		func(gtx layout.Context) layout.Dimensions { return f.copy.Layout(gtx, th) },
	)
}

package models

import (
	"net/url"
	"slices"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

// keyUnbound is a key Kura holds that is not bound to the host the Gate
// would send it to, as gate.providers and gate.decider say.
const keyUnbound = "unbound"

// namesFresh is how long the daemon keeps what it read of Kura's bindings:
// a binding just added shows in the key state only after it.
const namesFresh = 2500 * time.Millisecond

// gateBinding lets the Gate send a key to address: its host, any method and
// path, attached the way auth says. It asks first, which the Gate's own
// requests never wait for, so only an agent that names the key is asked.
func gateBinding(address, auth string, allowPrivate bool) wire.Binding {
	binding := wire.Binding{Kind: "host", Host: hostOf(address), Mode: wire.ModeAsk, Methods: []string{}, Attach: wire.Attach{Type: "bearer"}}
	switch {
	case auth == "cloudflare":
		binding.Attach.Type = "cloudflare"
	case strings.HasPrefix(auth, "header:"):
		binding.Attach = wire.Attach{Type: "header", Name: strings.TrimPrefix(auth, "header:")}
	}
	if u, err := url.Parse(address); err == nil {
		binding.AllowHTTP = u.Scheme == "http"
		binding.AllowPrivate = allowPrivate || privateAddress(address)
	}
	return binding
}

// bindOffer is the words of the one press that binds an item for the Gate.
func bindOffer(item, address string) string {
	return i18n.Tf("Let the Gate use %s for %s", item, hostOf(address))
}

// gateBind adds the binding that lets the Gate send an item to a host. It
// goes over the app's own Kura connection, the person's, and nowhere else:
// no harness and no command line can widen where a key goes. With that
// connection proven it is one press; otherwise it asks for the passphrase
// first and binds as soon as it is proven.
type gateBind struct {
	dialog kit.Dialog

	item    string
	binding wire.Binding
	done    func()

	pass      kit.TextField
	unlock    kit.Plaque
	unlocking bool
	cancel    kit.Plaque
	need      need
	focus     bool

	// waiting is a bind that runs once the passphrase is proven
	waiting bool
	busy    bool
	err     string
}

// press binds item for the Gate at the binding's host, asking for the
// passphrase first when this window has not proven it. done runs once the
// binding is stored.
func (b *gateBind) press(gtx layout.Context, env *pages.Env, item string, binding wire.Binding, opener any, from *widgets.Anchor, done func()) {
	if b.busy {
		return
	}
	b.item, b.binding, b.done, b.err = item, binding, done, ""
	snap := env.Snap
	if snap.Kura.Exists && !snap.Kura.Locked && snap.KuraOpen {
		b.run(env)
		return
	}
	b.waiting, b.focus = true, true
	b.pass.SetText("")
	b.need.reset()
	b.dialog.Open, b.dialog.Opener = true, opener
	widgets.Grow(gtx, &b.dialog, from)
	gtx.Execute(layoutAgain)
}

// run adds the binding to the item Kura holds under the name, keeping
// everything else about it.
func (b *gateBind) run(env *pages.Env) {
	b.busy, b.err = true, ""
	item, binding := b.item, b.binding
	fail := func(words string) {
		b.busy, b.err = false, words
	}
	env.Conn.KuraItems(wire.KuraItemsArgs{}, func(held wire.KuraItemsResult, err error) {
		if err != nil {
			fail(sentence(err))
			return
		}
		at := slices.IndexFunc(held.Items, func(it wire.Item) bool {
			return it.Name == item && (it.Kind == "key" || it.Kind == "variable" && it.Set == "")
		})
		if at < 0 {
			fail(i18n.Tf("Kura holds no key or variable called %s, so there is nothing to bind.", item))
			return
		}
		had := held.Items[at]
		bindings := slices.Clone(had.Bindings)
		if !slices.ContainsFunc(bindings, func(o wire.Binding) bool {
			return o.Kind == "host" && o.Host == binding.Host && o.PathPrefix == "" && o.Attach == binding.Attach
		}) {
			bindings = append(bindings, binding)
		}
		env.Conn.KuraItemPut(wire.ItemInput{ID: had.ID, Kind: had.Kind, Set: had.Set, Provider: had.Provider, Note: had.Note, Bindings: bindings},
			func(_ wire.Item, err error) {
				if err != nil {
					fail(sentence(err))
					return
				}
				b.busy = false
				b.dialog.Open = false
				env.Toast(i18n.Tf("The Gate may now send %s to %s.", item, binding.Host))
				if b.done != nil {
					b.done()
				}
			})
	})
}

// Layout is the passphrase question a bind may need first.
func (b *gateBind) Layout(gtx layout.Context, env *pages.Env) {
	th, snap := env.Th, env.Snap
	proven := snap.Kura.Exists && !snap.Kura.Locked && snap.KuraOpen
	if b.waiting && proven && !b.busy {
		b.waiting = false
		b.run(env)
	}
	if !b.dialog.Open {
		b.waiting = false
		return
	}
	if b.cancel.Clicked(gtx) {
		b.pass.SetText("")
		b.waiting = false
		b.dialog.Dismiss(gtx)
	}
	missing := ""
	if b.pass.Text() == "" {
		missing = i18n.T("Type Kura's passphrase first.")
	}
	if (b.unlock.Clicked(gtx) || submitted(gtx, &b.pass.Editor)) && !b.unlocking && !proven && snap.Kura.Exists {
		if !b.need.holds(gtx, missing, b.pass.Focus) {
			passphrase := b.pass.Text()
			b.unlocking, b.err = true, ""
			proved := func(err error) {
				b.unlocking = false
				if err != nil {
					b.err = sentence(err)
					b.pass.SetCaret(b.pass.Len(), 0)
					b.focus = true
					return
				}
				b.pass.SetText("")
			}
			if snap.Kura.Locked {
				env.Conn.KuraUnlock(passphrase, "", proved)
			} else {
				env.Conn.KuraAuth(passphrase, proved)
			}
		}
	}
	if b.focus {
		b.focus = false
		b.pass.Focus(gtx)
	}
	env.Dialog(func(gtx layout.Context) layout.Dimensions {
		title := bindOffer(b.item, "https://"+b.binding.Host)
		words := i18n.Tf("Only you can let the Gate send %s to %s. Type Kura's passphrase so this window may add the binding.", b.item, b.binding.Host)
		if snap.Kura.Locked {
			words = i18n.Tf("Kura is locked. Type its passphrase to unlock it, and the Gate may then send %s to %s.", b.item, b.binding.Host)
		}
		if !snap.Kura.Exists {
			words = i18n.T("Kura has not been set up on this machine, so it holds nothing to bind.")
		}
		b.pass.Label, b.pass.Secret = i18n.T("Kura passphrase"), true
		b.cancel.Kind, b.cancel.Label = kit.PlaqueQuiet, i18n.T("Cancel")
		b.unlock.Kind, b.unlock.Label, b.unlock.Busy = widgets.Primary(missing == ""), i18n.T("Unlock and bind"), b.unlocking || b.busy
		return b.dialog.Layout(gtx, th, title,
			func(gtx layout.Context) layout.Dimensions {
				return dialogBody(gtx, th,
					func(gtx layout.Context) layout.Dimensions { return wrap(gtx, th, th.T.Body, th.R.Fg2, words) },
					func(gtx layout.Context) layout.Dimensions { return b.pass.Layout(gtx, th) },
					func(gtx layout.Context) layout.Dimensions {
						if b.err != "" {
							return problem(gtx, th, b.err)
						}
						return wanted(gtx, th, b.need.said(missing))
					},
				)
			},
			func(gtx layout.Context) layout.Dimensions { return b.cancel.Layout(gtx, th) },
			func(gtx layout.Context) layout.Dimensions { return widgets.Action(gtx, th, &b.unlock) },
		)
	})
}

// recheck reads a list again once the daemon's read of Kura's bindings has
// aged out, so the state a bind changed shows.
type recheck struct{ at time.Time }

func (r *recheck) after(now time.Time) { r.at = now.Add(namesFresh) }

// due reports once that the time came, and asks for a frame then.
func (r *recheck) due(gtx layout.Context) bool {
	if r.at.IsZero() {
		return false
	}
	if gtx.Now.Before(r.at) {
		gtx.Execute(op.InvalidateCmd{At: r.at})
		return false
	}
	r.at = time.Time{}
	return true
}

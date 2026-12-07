package models

import (
	"net/url"
	"slices"
	"strings"

	"gioui.org/layout"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

// keyDialog stores a provider's key. The value goes from its field to Kura
// over the app's own Kura connection and nowhere else: the Gate is only
// told the item's name. With Kura locked, or this window not yet proved to
// it, the dialog asks for the passphrase first.
type keyDialog struct {
	dialog   kit.Dialog
	provider wire.Provider

	pass      kit.TextField
	unlock    kit.Plaque
	unlocking bool
	value     kit.TextField
	save      kit.Plaque
	saving    bool
	cancel    kit.Plaque
	setup     kit.Plaque
	passNeed  need
	saveNeed  need

	err   string
	focus bool
	done  bool
}

func (k *keyDialog) open(gtx layout.Context, p wire.Provider, opener any, from *widgets.Anchor) {
	k.provider, k.err, k.unlocking, k.saving, k.focus = p, "", false, false, true
	k.pass.SetText("")
	k.value.SetText("")
	k.dialog.Open, k.dialog.Opener = true, opener
	widgets.Grow(gtx, &k.dialog, from)
	k.passNeed.reset()
	k.saveNeed.reset()
	gtx.Execute(layoutAgain)
}

// stored reports once that a key was stored.
func (k *keyDialog) stored() bool {
	done := k.done
	k.done = false
	return done
}

// itemName is the Kura item a provider's key is kept under.
func itemName(p wire.Provider) string {
	if p.Key != "" {
		return p.Key
	}
	return strings.ToUpper(strings.NewReplacer("-", "_", ".", "_").Replace(p.ID)) + "_API_KEY"
}

// keyBinding is what lets the Gate use the key: the provider's host and how
// the key goes onto a request there. It asks first, which the Gate's own
// requests never wait for, so only an agent that names the key is asked.
func keyBinding(p wire.Provider) wire.Binding {
	binding := wire.Binding{Kind: "host", Host: hostOf(p.BaseURL), Mode: wire.ModeAsk, Methods: []string{}, Attach: wire.Attach{Type: "bearer"}}
	switch {
	case p.Auth == "cloudflare":
		binding.Attach.Type = "cloudflare"
	case strings.HasPrefix(p.Auth, "header:"):
		binding.Attach = wire.Attach{Type: "header", Name: strings.TrimPrefix(p.Auth, "header:")}
	}
	if u, err := url.Parse(p.BaseURL); err == nil {
		binding.AllowHTTP = u.Scheme == "http"
		binding.AllowPrivate = p.AllowPrivate || privateAddress(p.BaseURL)
	}
	return binding
}

func (k *keyDialog) fail(err error) {
	k.unlocking, k.saving = false, false
	k.err = sentence(err)
}

// store puts the key into Kura, then tells the Gate which item holds it.
func (k *keyDialog) store(env *pages.Env, value string) {
	k.saving, k.err = true, ""
	p := k.provider
	name := itemName(p)
	env.Conn.KuraItems(wire.KuraItemsArgs{Kind: "key"}, func(held wire.KuraItemsResult, err error) {
		if err != nil {
			k.fail(err)
			return
		}
		item := wire.ItemInput{Kind: "key", Name: name, Provider: p.ID, Value: &value, Bindings: []wire.Binding{}}
		for _, had := range held.Items {
			if had.Name == name {
				item.ID, item.Note, item.Bindings = had.ID, had.Note, had.Bindings
			}
		}
		bound := keyBinding(p)
		if !slices.ContainsFunc(item.Bindings, func(b wire.Binding) bool { return b.Kind == bound.Kind && b.Host == bound.Host }) {
			item.Bindings = append(slices.Clone(item.Bindings), bound)
		}
		env.Conn.KuraItemPut(item, func(_ wire.Item, err error) {
			if err != nil {
				k.fail(err)
				return
			}
			put := plain(p)
			put.Enabled, put.Key = true, name
			env.Conn.GateProviderPut(put, func(err error) {
				k.saving = false
				if err != nil {
					k.err = i18n.Tf("Kura holds the key now, but the Gate did not take it: %s", sentence(err))
					return
				}
				k.value.SetText("")
				k.dialog.Open, k.done = false, true
				env.Toast(i18n.Tf("Kura now holds the key for %s.", p.Name))
			})
		})
	})
}

func (k *keyDialog) Layout(gtx layout.Context, env *pages.Env) {
	th, snap, p := env.Th, env.Snap, k.provider
	needsSetup := !snap.Kura.Exists
	needsProof := !needsSetup && !snap.KuraOpen

	if k.cancel.Clicked(gtx) {
		k.pass.SetText("")
		k.value.SetText("")
		k.dialog.Dismiss(gtx)
	}
	if k.setup.Clicked(gtx) {
		k.dialog.Dismiss(gtx)
		env.Navigate(pages.Kura, "")
	}
	typedPass, typedKey := submitted(gtx, &k.pass.Editor), submitted(gtx, &k.value.Editor)
	missingPass, missingKey := "", ""
	if k.pass.Text() == "" {
		missingPass = i18n.T("Type Kura's passphrase first.")
	}
	if strings.TrimSpace(k.value.Text()) == "" {
		missingKey = i18n.T("Paste the key first.")
	}
	if (k.unlock.Clicked(gtx) || typedPass) && k.dialog.Open && needsProof && !k.unlocking {
		passphrase := k.pass.Text()
		if !k.passNeed.holds(gtx, missingPass, k.pass.Focus) {
			k.unlocking, k.err = true, ""
			proved := func(err error) {
				k.unlocking = false
				if err != nil {
					// the whole of it is selected, so the next key typed starts it again
					k.err = sentence(err)
					k.pass.SetCaret(k.pass.Len(), 0)
					k.focus = true
					return
				}
				k.pass.SetText("")
				k.focus = true
			}
			if snap.Kura.Locked {
				env.Conn.KuraUnlock(passphrase, "", proved)
			} else {
				env.Conn.KuraAuth(passphrase, proved)
			}
		}
	}
	if (k.save.Clicked(gtx) || typedKey) && k.dialog.Open && !needsSetup && !needsProof && !k.saving {
		if !k.saveNeed.holds(gtx, missingKey, k.value.Focus) {
			k.store(env, strings.TrimSpace(k.value.Text()))
		}
	}
	if k.focus && k.dialog.Open && !needsSetup {
		k.focus = false
		if needsProof {
			k.pass.Focus(gtx)
		} else {
			k.value.Focus(gtx)
		}
	}

	env.Dialog(func(gtx layout.Context) layout.Dimensions {
		k.cancel.Kind, k.cancel.Label = kit.PlaqueQuiet, i18n.T("Cancel")
		title := i18n.Tf("Key for %s", p.Name)
		failure := func(n *need, missing string) layout.Widget {
			return func(gtx layout.Context) layout.Dimensions {
				if k.err != "" {
					return problem(gtx, th, k.err)
				}
				return wanted(gtx, th, n.said(missing))
			}
		}
		cancel := func(gtx layout.Context) layout.Dimensions { return k.cancel.Layout(gtx, th) }
		switch {
		case needsSetup:
			k.setup.Kind, k.setup.Label = kit.PlaqueGold, i18n.T("Set up Kura")
			return k.dialog.Layout(gtx, th, title,
				func(gtx layout.Context) layout.Dimensions {
					return wrap(gtx, th, th.T.Body, th.R.Fg2, i18n.T("Oni keeps provider keys in Kura, its sealed store, and Kura has not been set up on this machine yet."))
				},
				cancel, func(gtx layout.Context) layout.Dimensions { return k.setup.Layout(gtx, th) },
			)
		case needsProof:
			words := i18n.T("Type Kura's passphrase so this window may store the key.")
			if snap.Kura.Locked {
				words = i18n.T("Kura is locked. Type its passphrase to unlock it, and then the key can be stored.")
			}
			k.pass.Label, k.pass.Secret = i18n.T("Kura passphrase"), true
			k.unlock.Kind, k.unlock.Label, k.unlock.Busy = widgets.Primary(missingPass == ""), i18n.T("Unlock"), k.unlocking
			return k.dialog.Layout(gtx, th, title,
				func(gtx layout.Context) layout.Dimensions {
					return dialogBody(gtx, th,
						func(gtx layout.Context) layout.Dimensions { return wrap(gtx, th, th.T.Body, th.R.Fg2, words) },
						func(gtx layout.Context) layout.Dimensions { return k.pass.Layout(gtx, th) },
						failure(&k.passNeed, missingPass),
					)
				},
				cancel, func(gtx layout.Context) layout.Dimensions { return widgets.Action(gtx, th, &k.unlock) },
			)
		}
		words := i18n.Tf("The key goes straight into Kura as %s and is used only at %s. Oni never shows it again.", itemName(p), hostOf(p.BaseURL))
		if p.KeyState == keyStored || p.KeyState == keyLocked {
			words = i18n.Tf("The key replaces the one Kura holds as %s and is used only at %s. Oni never shows it again.", itemName(p), hostOf(p.BaseURL))
		}
		k.value.Label, k.value.Secret, k.value.Mono = i18n.T("Key"), true, true
		k.save.Kind, k.save.Label, k.save.Busy = widgets.Primary(missingKey == ""), i18n.T("Store key"), k.saving
		return k.dialog.Layout(gtx, th, title,
			func(gtx layout.Context) layout.Dimensions {
				return dialogBody(gtx, th,
					func(gtx layout.Context) layout.Dimensions { return wrap(gtx, th, th.T.Body, th.R.Fg2, words) },
					func(gtx layout.Context) layout.Dimensions { return k.value.Layout(gtx, th) },
					failure(&k.saveNeed, missingKey),
				)
			},
			cancel, func(gtx layout.Context) layout.Dimensions { return widgets.Action(gtx, th, &k.save) },
		)
	})
}

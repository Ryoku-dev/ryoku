package helper

import (
	"slices"
	"strings"
	"time"

	"gioui.org/layout"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

// keyDialog stores a voice engine's key in Kura, or only lets Oni send the
// key Kura already holds to the engine's host. The value goes from its field
// to Kura over the app's own connection and nowhere else; with Kura locked,
// or this window not yet proved to it, the dialog asks for the passphrase
// first.
type keyDialog struct {
	dialog   kit.Dialog
	engine   string
	bindOnly bool

	pass      kit.TextField
	value     kit.TextField
	unlock    kit.Plaque
	save      kit.Plaque
	cancel    kit.Plaque
	setup     kit.Plaque
	unlocking bool
	saving    bool
	err       string
	focus     bool
}

func (k *keyDialog) open(gtx layout.Context, engine string, bindOnly bool, from *widgets.Anchor) {
	k.engine, k.bindOnly, k.err = engine, bindOnly, ""
	k.unlocking, k.saving, k.focus = false, false, true
	k.pass.SetText("")
	k.value.SetText("")
	k.dialog.Open = true
	widgets.Grow(gtx, &k.dialog, from)
}

// close drops what was typed.
func (k *keyDialog) close() {
	k.pass.SetText("")
	k.value.SetText("")
	k.dialog.Open = false
}

func (k *keyDialog) fail(err error) {
	k.unlocking, k.saving = false, false
	k.err = sentence(err)
}

// store puts the key into Kura if there is one to put, adds the binding to
// the engine's host and tells the helper which item holds the key.
func (k *keyDialog) store(env *pages.Env, p *Page, value string) {
	k.saving, k.err = true, ""
	engine := k.engine
	name := p.keyName(engine)
	bound := p.binding(engine)
	env.Conn.KuraItems(wire.KuraItemsArgs{}, func(held wire.KuraItemsResult, err error) {
		if err != nil {
			k.fail(err)
			return
		}
		item := wire.ItemInput{Kind: "key", Name: name, Bindings: []wire.Binding{}}
		found := false
		for _, had := range held.Items {
			if had.Name == name && (had.Kind == "key" || had.Kind == "variable" && had.Set == "") {
				item.ID, item.Kind, item.Set, item.Provider, item.Note, item.Bindings = had.ID, had.Kind, had.Set, had.Provider, had.Note, had.Bindings
				found = true
			}
		}
		if k.bindOnly {
			if !found {
				k.fail(wire.NewError(wire.CodeNotFound, i18n.Tf("Kura holds no key or variable called %s, so there is nothing to bind.", name)))
				return
			}
		} else {
			item.Value = &value
		}
		if !slices.ContainsFunc(item.Bindings, func(b wire.Binding) bool { return b.Kind == bound.Kind && b.Host == bound.Host }) {
			item.Bindings = append(slices.Clone(item.Bindings), bound)
		}
		env.Conn.KuraItemPut(item, func(_ wire.Item, err error) {
			if err != nil {
				k.fail(err)
				return
			}
			key := wire.SettingHelperTTSOpenAIKey
			if engine == wire.HelperEngineElevenLabs {
				key = wire.SettingHelperTTSElevenLabsKey
			}
			env.Conn.SettingsPatch(key, name, func(err error) {
				k.saving = false
				if err != nil {
					k.err = i18n.Tf("Kura holds the key now, but Oni Helper did not take its name: %s", sentence(err))
					return
				}
				k.close()
				if k.bindOnly {
					env.Toast(i18n.Tf("Oni may now send %s to %s.", name, bound.Host))
				} else {
					env.Toast(i18n.Tf("Kura now holds the key %s.", name))
				}
				p.reload(env)
				p.again = env.Now().Add(3 * time.Second)
			})
		})
	})
}

func (k *keyDialog) layout(gtx layout.Context, env *pages.Env, p *Page) layout.Dimensions {
	th, snap := env.Th, env.Snap
	if !k.dialog.Open {
		return k.dialog.Layout(gtx, th, "", nil)
	}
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
	if !k.bindOnly && strings.TrimSpace(k.value.Text()) == "" {
		missingKey = i18n.T("Paste the key first.")
	}
	if (k.unlock.Clicked(gtx) || typedPass) && needsProof && !k.unlocking && missingPass == "" {
		passphrase := k.pass.Text()
		k.unlocking, k.err = true, ""
		proved := func(err error) {
			k.unlocking = false
			if err != nil {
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
	if (k.save.Clicked(gtx) || typedKey) && !needsSetup && !needsProof && !k.saving && missingKey == "" {
		k.store(env, p, strings.TrimSpace(k.value.Text()))
	}
	if k.focus {
		k.focus = false
		switch {
		case needsSetup:
		case needsProof:
			k.pass.Focus(gtx)
		case !k.bindOnly:
			k.value.Focus(gtx)
		}
	}

	name := p.keyName(k.engine)
	host := p.binding(k.engine).Host
	title := i18n.Tf("Key for %s", engineWord(k.engine))
	if k.bindOnly {
		title = i18n.Tf("Let Oni use %s", name)
	}
	k.cancel.Kind, k.cancel.Label = kit.PlaqueQuiet, i18n.T("Cancel")
	cancel := func(gtx layout.Context) layout.Dimensions { return k.cancel.Layout(gtx, th) }
	problem := func(gtx layout.Context) layout.Dimensions {
		if k.err == "" {
			return layout.Dimensions{}
		}
		return prose(th, th.T.Detail, th.R.Jasper, k.err)(gtx)
	}
	switch {
	case needsSetup:
		k.setup.Kind, k.setup.Label = kit.PlaqueGold, i18n.T("Set up Kura")
		return k.dialog.Layout(gtx, th, title,
			prose(th, th.T.Body, th.R.Fg2, i18n.T("Oni keeps voice keys in Kura, its sealed store, and Kura has not been set up on this machine yet.")),
			cancel, func(gtx layout.Context) layout.Dimensions { return k.setup.Layout(gtx, th) },
		)
	case needsProof:
		words := i18n.T("Type Kura's passphrase so this window may add the key.")
		if snap.Kura.Locked {
			words = i18n.T("Kura is locked. Type its passphrase to unlock it, and then the key can be added.")
		}
		k.pass.Label, k.pass.Secret = i18n.T("Kura passphrase"), true
		k.unlock.Kind, k.unlock.Label, k.unlock.Busy = widgets.Primary(missingPass == ""), i18n.T("Unlock"), k.unlocking
		return k.dialog.Layout(gtx, th, title,
			func(gtx layout.Context) layout.Dimensions {
				return column(gtx, prose(th, th.T.Body, th.R.Fg2, words), gap(th.Sp.S3),
					func(gtx layout.Context) layout.Dimensions { return k.pass.Layout(gtx, th) }, gap(th.Sp.S2), problem)
			},
			cancel, func(gtx layout.Context) layout.Dimensions { return widgets.Action(gtx, th, &k.unlock) },
		)
	}
	if k.bindOnly {
		k.save.Kind, k.save.Label, k.save.Busy = kit.PlaqueGold, i18n.T("Let Oni use it"), k.saving
		return k.dialog.Layout(gtx, th, title,
			func(gtx layout.Context) layout.Dimensions {
				return column(gtx,
					prose(th, th.T.Body, th.R.Fg2, i18n.Tf("Kura holds %s. Only you can let Oni send it, and only to %s.", name, host)),
					gap(th.Sp.S2), problem)
			},
			cancel, func(gtx layout.Context) layout.Dimensions { return k.save.Layout(gtx, th) },
		)
	}
	k.value.Label, k.value.Secret, k.value.Mono = i18n.T("Key"), true, true
	k.save.Kind, k.save.Label, k.save.Busy = widgets.Primary(missingKey == ""), i18n.T("Store key"), k.saving
	return k.dialog.Layout(gtx, th, title,
		func(gtx layout.Context) layout.Dimensions {
			return column(gtx,
				prose(th, th.T.Body, th.R.Fg2, i18n.Tf("The key goes straight into Kura as %s and is sent only to %s. Oni never shows it again.", name, host)),
				gap(th.Sp.S3),
				func(gtx layout.Context) layout.Dimensions { return k.value.Layout(gtx, th) }, gap(th.Sp.S2), problem)
		},
		cancel, func(gtx layout.Context) layout.Dimensions { return widgets.Action(gtx, th, &k.save) },
	)
}

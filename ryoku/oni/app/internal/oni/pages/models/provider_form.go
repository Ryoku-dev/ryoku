package models

import (
	"net/url"
	"regexp"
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
	tiers     = []string{"free", "paid"}
	// keyItemRE is the shape of a Kura key item's name
	keyItemRE = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,63}$`)
)

// The two things the form adds.
const (
	addEndpoint = iota
	addServer
)

// providerForm adds an OpenAI-compatible endpoint or a llama.cpp server,
// edits an endpoint, or moves a server to another address.
type providerForm struct {
	dialog  kit.Dialog
	editing wire.Provider
	edit    bool

	kind     kit.Segmented
	name     kit.TextField
	address  kit.TextField
	header   kit.TextField
	key      kit.TextField
	kura     kit.Plaque
	private  kit.Toggle
	protocol kit.Segmented
	auth     kit.Segmented
	tier     kit.Segmented
	cancel   kit.Plaque
	save     kit.Plaque
	need     need

	// autoKey is the key item name the form last filled in from the name;
	// tierChosen is set once the reader picked a tier
	autoKey    string
	tierChosen bool

	busy    bool
	err     string
	focus   bool
	savedID string
	done    bool
}

func (f *providerForm) openNew(gtx layout.Context, opener any, from *widgets.Anchor) {
	f.editing, f.edit = wire.Provider{}, false
	for _, field := range []*kit.TextField{&f.name, &f.address, &f.header, &f.key} {
		field.SetText("")
	}
	f.kind.Selected, f.protocol.Selected, f.auth.Selected, f.tier.Selected, f.private.Value = addEndpoint, 0, 0, 1, false
	f.autoKey, f.tierChosen = "", false
	f.show(gtx, opener, from)
}

func (f *providerForm) openEdit(gtx layout.Context, p wire.Provider, opener any, from *widgets.Anchor) {
	f.editing, f.edit = p, true
	f.kind.Selected = addEndpoint
	if p.Kind == kindLocal {
		f.kind.Selected = addServer
	}
	f.name.SetText(p.Name)
	f.address.SetText(p.BaseURL)
	f.protocol.Selected = max(0, slices.Index(protocols, p.Protocol))
	way, name, _ := strings.Cut(p.Auth, ":")
	f.auth.Selected = max(0, slices.Index(authWays, way))
	f.header.SetText(name)
	f.key.SetText(p.Key)
	f.tier.Selected = max(0, slices.Index(tiers, p.Tier))
	f.autoKey, f.tierChosen = "", true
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

func (f *providerForm) server() bool { return f.kind.Selected == addServer }

// defaultKeyItem is the Kura item a provider called name keeps its key
// under unless the reader names another.
func defaultKeyItem(name string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(strings.TrimSpace(name)) {
		switch {
		case r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "_"):
			b.WriteByte('_')
		}
	}
	base := strings.TrimSuffix(b.String(), "_")
	if base == "" || base[0] < 'A' || base[0] > 'Z' {
		return ""
	}
	return base + "_API_KEY"
}

// webAddress reports an http or https address with a host and no user.
func webAddress(address string) bool {
	u, err := url.Parse(address)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && u.User == nil
}

// follow keeps what the form fills in for the reader in step with what
// they typed: the key item's name from the provider's name, and the tier
// from the address until they choose one.
func (f *providerForm) follow() {
	if _, ok := f.tier.Changed(); ok {
		f.tierChosen = true
	}
	if !f.tierChosen {
		f.tier.Selected = 1
		if privateAddress(strings.TrimSpace(f.address.Text())) {
			f.tier.Selected = 0
		}
	}
	if f.edit {
		return
	}
	if key := strings.TrimSpace(f.key.Text()); key == "" || key == f.autoKey {
		f.autoKey = defaultKeyItem(f.name.Text())
		if key != f.autoKey {
			f.key.SetText(f.autoKey)
		}
	}
}

// waiting is what the form still needs before it can be sent, and the field
// that takes it. An address on this computer or a private network is reached
// only when the reader allows it, which Oni says here in the reader's words
// before the daemon refuses in its own.
func (f *providerForm) waiting() (string, func(layout.Context)) {
	address := strings.TrimSpace(f.address.Text())
	if f.server() {
		switch {
		case address == "":
			return i18n.T("Type the server's address, such as http://127.0.0.1:9931/v1."), f.address.Focus
		case !webAddress(address):
			return i18n.T("The address must start with http:// or https:// and name a host."), f.address.Focus
		}
		return "", nil
	}
	keyed := f.auth.Selected != 2
	switch {
	case strings.TrimSpace(f.name.Text()) == "":
		return i18n.T("Give the provider a name."), f.name.Focus
	case address == "":
		return i18n.T("Type the address of its API."), f.address.Focus
	case !webAddress(address):
		return i18n.T("The address must start with http:// or https:// and name a host."), f.address.Focus
	case f.auth.Selected == 1 && strings.TrimSpace(f.header.Text()) == "":
		return i18n.T("Name the header the key goes in, such as X-Api-Key."), f.header.Focus
	case keyed && !keyItemRE.MatchString(strings.TrimSpace(f.key.Text())):
		return i18n.T("Name the Kura item that holds the key: capitals, digits and underscores, such as GROQ_API_KEY."), f.key.Focus
	case privateAddress(address) && !f.private.Value:
		return i18n.T("That address is on this computer or a private network. Turn on Allow this address to let Oni reach it."), nil
	}
	return "", nil
}

// submit sends a form that is not waiting for anything.
func (f *providerForm) submit(env *pages.Env) {
	address := strings.TrimSpace(f.address.Text())
	f.busy, f.err = true, ""
	done := func(saved wire.Provider, err error) {
		f.busy = false
		if err != nil {
			f.err = sentence(err)
			return
		}
		f.savedID, f.done = saved.ID, true
		f.dialog.Open = false
	}
	if f.server() {
		server := wire.GateLocalServer{Address: address}
		if f.edit {
			server.ID = f.editing.ID
		}
		conn.Call(env.Conn, wire.OpGateLocalPut, wire.GateLocalPutArgs{Server: server}, done)
		return
	}
	p := plain(f.editing)
	p.Name, p.BaseURL = strings.TrimSpace(f.name.Text()), address
	p.AllowPrivate = privateAddress(address)
	p.Protocol, p.Auth, p.Tier = protocols[f.protocol.Selected], authWays[f.auth.Selected], tiers[f.tier.Selected]
	if p.Auth == "header" {
		p.Auth = "header:" + strings.TrimSpace(f.header.Text())
	}
	p.Key = ""
	if p.Auth != "none" {
		p.Key = strings.TrimSpace(f.key.Text())
	}
	if !f.edit {
		p.Enabled = true
	}
	conn.Call(env.Conn, wire.OpGateProviderPut, wire.GateProviderPutArgs{Provider: p}, done)
}

func (f *providerForm) Layout(gtx layout.Context, env *pages.Env) {
	th := env.Th
	if f.cancel.Clicked(gtx) {
		f.dialog.Dismiss(gtx)
	}
	if f.kura.Clicked(gtx) {
		f.dialog.Dismiss(gtx)
		env.Navigate(pages.Kura, "")
	}
	f.follow()
	typed := false
	for _, field := range []*kit.TextField{&f.name, &f.address, &f.header, &f.key} {
		typed = submitted(gtx, &field.Editor) || typed
	}
	missing, focus := f.waiting()
	if (f.save.Clicked(gtx) || typed) && f.dialog.Open && !f.busy && !f.need.holds(gtx, missing, focus) {
		f.submit(env)
	}
	if f.focus && f.dialog.Open {
		f.focus = false
		if f.server() {
			f.address.Focus(gtx)
		} else {
			f.name.Focus(gtx)
		}
	}
	env.Dialog(func(gtx layout.Context) layout.Dimensions {
		title, action := i18n.T("Add a provider"), i18n.T("Add provider")
		switch {
		case f.edit && f.server():
			title, action = i18n.Tf("Move %s", f.editing.Name), i18n.T("Save address")
		case f.edit:
			title, action = i18n.Tf("Edit %s", f.editing.Name), i18n.T("Save provider")
		case f.server():
			action = i18n.T("Add server")
		}
		f.kind.Labels = []string{i18n.T("Endpoint"), i18n.T("llama.cpp server")}
		f.name.Label, f.name.Placeholder = i18n.T("Name"), "Groq"
		f.address.Label, f.address.Mono, f.address.Placeholder = i18n.T("Base URL"), true, "https://api.groq.com/openai/v1"
		if f.server() {
			f.address.Placeholder = "http://127.0.0.1:9931/v1"
		}
		f.header.Label, f.header.Mono, f.header.Placeholder = i18n.T("Header name"), true, "X-Api-Key"
		f.key.Label, f.key.Mono, f.key.Placeholder = i18n.T("Kura item with the key"), true, "GROQ_API_KEY"
		f.kura.Kind, f.kura.Small, f.kura.Icon, f.kura.Label = kit.PlaqueQuiet, true, iconLock, i18n.T("Open Kura")
		f.protocol.Labels = []string{i18n.T("Chat"), i18n.T("Responses"), i18n.T("Anthropic")}
		f.auth.Labels = []string{i18n.T("Bearer"), i18n.T("Header"), i18n.T("Keyless")}
		f.tier.Labels = []string{i18n.T("Free"), i18n.T("Paid")}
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
		var fields []layout.Widget
		if !f.edit {
			fields = append(fields, labelled(i18n.T("Add"), func(gtx layout.Context) layout.Dimensions { return f.kind.Layout(gtx, th) }))
		}
		addressField := func(gtx layout.Context) layout.Dimensions { return f.address.Layout(gtx, th) }
		if f.server() {
			fields = append(fields, addressField, func(gtx layout.Context) layout.Dimensions {
				return wrap(gtx, th, th.T.Detail, th.R.Fg2, i18n.T("Oni never starts or installs llama.cpp: it uses a server you run. A server stays off until you switch it on."))
			})
		} else {
			fields = append(fields,
				func(gtx layout.Context) layout.Dimensions { return f.name.Layout(gtx, th) },
				addressField,
				labelled(i18n.T("It speaks"), func(gtx layout.Context) layout.Dimensions { return f.protocol.Layout(gtx, th) }),
				labelled(i18n.T("Its key goes as"), func(gtx layout.Context) layout.Dimensions { return f.auth.Layout(gtx, th) }),
			)
			if f.auth.Selected == 1 {
				fields = append(fields, func(gtx layout.Context) layout.Dimensions { return f.header.Layout(gtx, th) })
			}
			if f.auth.Selected != 2 {
				// the key itself stays in Kura: the form names the item that holds it
				fields = append(fields, func(gtx layout.Context) layout.Dimensions {
					return spread(gtx, th,
						func(gtx layout.Context) layout.Dimensions { return f.key.Layout(gtx, th) },
						func(gtx layout.Context) layout.Dimensions { return f.kura.Layout(gtx, th) },
					)
				})
			}
			fields = append(fields, labelled(i18n.T("Tier"), func(gtx layout.Context) layout.Dimensions { return f.tier.Layout(gtx, th) }))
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
			func(gtx layout.Context) layout.Dimensions { return column(gtx, th.Sp.S3, fields...) },
			func(gtx layout.Context) layout.Dimensions { return f.cancel.Layout(gtx, th) },
			func(gtx layout.Context) layout.Dimensions { return widgets.Action(gtx, th, &f.save) },
		)
	})
}

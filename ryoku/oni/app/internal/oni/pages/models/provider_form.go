package models

import (
	"image"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/widget"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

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

// What the form is at: choosing a preset, or filling in the one chosen.
const (
	stageChoose = iota
	stageEndpoint
	stageServer
	stageLogin
)

// presetIDs name the presets in a route: providers/add/endpoint and so on.
var presetIDs = []string{"", "endpoint", "llama", "login"}

// providerForm adds a provider from a preset picked by name: an
// OpenAI-compatible endpoint, llama.cpp on this computer, or a harness's
// own sign-in (Codex's ChatGPT login, Claude Code's Claude login). It also
// edits an endpoint, or moves a server to another address.
type providerForm struct {
	dialog  kit.Dialog
	editing wire.Provider
	edit    bool

	stage int
	// presets are the preset cards: endpoint, llama.cpp, then each sign-in
	presets []kit.Click
	// logins are the harness sign-ins the Gate can add, as it last said
	logins      []wire.GateLogin
	loginsAsked bool
	loginsErr   string
	// login is the sign-in being added
	login  wire.GateLogin
	back   kit.Plaque
	scroll widgets.List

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

// openNew opens the form on the presets, or straight on the one preset
// named: endpoint, llama, or a sign-in's id.
func (f *providerForm) openNew(gtx layout.Context, opener any, from *widgets.Anchor, preset string) {
	f.editing, f.edit = wire.Provider{}, false
	for _, field := range []*kit.TextField{&f.name, &f.address, &f.header, &f.key} {
		field.SetText("")
	}
	f.protocol.Selected, f.auth.Selected, f.tier.Selected, f.private.Value = 0, 0, 1, false
	f.autoKey, f.tierChosen = "", false
	f.loginsAsked, f.loginsErr, f.logins, f.login = false, "", nil, wire.GateLogin{}
	f.stage = stageChoose
	switch preset {
	case "endpoint":
		f.stage = stageEndpoint
	case "llama":
		f.stage = stageServer
	case "":
	default:
		// a sign-in is chosen once the Gate has said how it stands
		f.login = wire.GateLogin{ID: preset}
		f.stage = stageLogin
	}
	f.show(gtx, opener, from)
}

func (f *providerForm) openEdit(gtx layout.Context, p wire.Provider, opener any, from *widgets.Anchor) {
	f.editing, f.edit = p, true
	f.stage = stageEndpoint
	if p.Kind == kindLocal {
		f.stage = stageServer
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

func (f *providerForm) server() bool { return f.stage == stageServer }

// wantLogins asks the Gate once which sign-ins it can add and how each
// stands, while the form is open on the presets or on a sign-in.
func (f *providerForm) wantLogins(env *pages.Env) {
	if f.loginsAsked || f.edit || f.stage != stageChoose && f.stage != stageLogin {
		return
	}
	f.loginsAsked = true
	env.Conn.GateLogins(func(result wire.GateLoginsResult, err error) {
		if err != nil {
			f.loginsErr = sentence(err)
			return
		}
		f.logins, f.loginsErr = result.Logins, ""
		for _, l := range result.Logins {
			if l.ID == f.login.ID {
				f.login = l
			}
		}
	})
}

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
	switch f.stage {
	case stageChoose:
		return i18n.T("Choose what to add."), nil
	case stageLogin:
		switch {
		case f.login.Name == "":
			return i18n.T("Oni is still asking how this sign-in stands."), nil
		case !f.login.Ready:
			return f.login.Why, nil
		}
		return "", nil
	}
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
	if f.stage == stageLogin {
		conn.Call(env.Conn, wire.OpGateProviderPut, wire.GateProviderPutArgs{Provider: wire.Provider{Kind: wire.ProviderLogin, Login: f.login.ID}}, done)
		return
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
	if f.back.Clicked(gtx) && !f.busy {
		f.stage, f.err = stageChoose, ""
		f.need.reset()
		gtx.Execute(layoutAgain)
	}
	if f.kura.Clicked(gtx) {
		f.dialog.Dismiss(gtx)
		env.Navigate(pages.Kura, "")
	}
	f.wantLogins(env)
	f.choosePreset(gtx)
	f.follow()
	typed := false
	for _, field := range []*kit.TextField{&f.name, &f.address, &f.header, &f.key} {
		typed = submitted(gtx, &field.Editor) || typed
	}
	missing, focus := f.waiting()
	if (f.save.Clicked(gtx) || typed) && f.dialog.Open && !f.busy && f.stage != stageChoose && !f.need.holds(gtx, missing, focus) {
		f.submit(env)
	}
	if f.focus && f.dialog.Open && f.stage != stageChoose && f.stage != stageLogin {
		f.focus = false
		if f.server() {
			f.address.Focus(gtx)
		} else {
			f.name.Focus(gtx)
		}
	}
	env.Dialog(func(gtx layout.Context) layout.Dimensions {
		f.dialog.Width = 600
		title, action := i18n.T("Add a provider"), i18n.T("Add provider")
		switch {
		case f.edit && f.server():
			title, action = i18n.Tf("Move %s", f.editing.Name), i18n.T("Save address")
		case f.edit:
			title, action = i18n.Tf("Edit %s", f.editing.Name), i18n.T("Save provider")
		case f.stage == stageServer:
			title, action = i18n.T("Add llama.cpp on this computer"), i18n.T("Add server")
		case f.stage == stageEndpoint:
			title = i18n.T("Add an endpoint")
		case f.stage == stageLogin:
			title, action = i18n.T("Add a sign-in"), i18n.T("Add sign-in")
		}
		f.cancel.Kind, f.cancel.Label = kit.PlaqueQuiet, i18n.T("Cancel")
		f.back.Kind, f.back.Icon, f.back.Label = kit.PlaqueQuiet, iconBack, i18n.T("Back")
		f.save.Kind, f.save.Label, f.save.Busy = widgets.Primary(missing == ""), action, f.busy
		var body layout.Widget
		switch f.stage {
		case stageChoose:
			body = func(gtx layout.Context) layout.Dimensions { return f.presetCards(gtx, th) }
		case stageLogin:
			body = func(gtx layout.Context) layout.Dimensions { return f.loginBody(gtx, th) }
		default:
			body = func(gtx layout.Context) layout.Dimensions { return f.fields(gtx, th, missing) }
		}
		scrolled := func(gtx layout.Context) layout.Dimensions {
			// a window too short for the whole form scrolls it, title and buttons held still
			f.scroll.Axis = layout.Vertical
			return f.scroll.Layout(gtx, 1, func(gtx layout.Context, _ int) layout.Dimensions { return body(gtx) })
		}
		actions := []layout.Widget{func(gtx layout.Context) layout.Dimensions { return f.cancel.Layout(gtx, th) }}
		if f.stage != stageChoose {
			actions = append(actions, func(gtx layout.Context) layout.Dimensions { return widgets.Action(gtx, th, &f.save) })
			if !f.edit {
				actions = append([]layout.Widget{func(gtx layout.Context) layout.Dimensions { return f.back.Layout(gtx, th) }}, actions...)
			}
		}
		return f.dialog.Layout(gtx, th, title, scrolled, actions...)
	})
}

// presetCount is how many presets the form offers: the endpoint, llama.cpp
// and each sign-in the Gate can add.
func (f *providerForm) presetCount() int { return 2 + len(f.logins) }

// choosePreset moves the form on to the preset pressed. A sign-in already
// added opens that provider instead.
func (f *providerForm) choosePreset(gtx layout.Context) {
	for index := range f.presets {
		if !f.presets[index].Clicked(gtx) || f.stage != stageChoose {
			continue
		}
		switch {
		case index == 0:
			f.stage = stageEndpoint
		case index == 1:
			f.stage = stageServer
		case index-2 < len(f.logins):
			f.login = f.logins[index-2]
			if f.login.Added {
				f.savedID, f.done = f.login.ID, true
				f.dialog.Dismiss(gtx)
				return
			}
			f.stage = stageLogin
		}
		f.focus, f.err = true, ""
		f.need.reset()
		gtx.Execute(layoutAgain)
	}
}

// preset is one preset as its card says it.
type preset struct {
	name, hint string
	icon       *widget.Icon
	accent     bool
	// state is said at the card's end; its tone colours its dot
	state string
	tone  palette.Tone
	ready bool
}

func (f *providerForm) presetList() []preset {
	list := []preset{
		{name: i18n.T("OpenAI-compatible endpoint"), hint: i18n.T("A provider on the web, such as Groq, OpenRouter or Mistral, with its key kept in Kura."), icon: iconLinkOut, ready: true},
		{name: i18n.T("llama.cpp on this computer"), hint: i18n.T("A llama-server you run here or on your network. No key, nothing leaves your network."), icon: iconComputer, ready: true},
	}
	for _, l := range f.logins {
		p := preset{name: l.Name, hint: l.Hint, icon: iconSignIn, accent: true, ready: l.Ready}
		switch {
		case l.Added:
			p.state, p.tone, p.ready = i18n.T("Added"), palette.Alive, true
		case l.Ready:
			p.state, p.tone = i18n.T("Signed in"), palette.Alive
		default:
			p.state, p.tone = i18n.T("Sign in first"), palette.Attention
		}
		list = append(list, p)
	}
	return list
}

// presetCards are the presets, one card each: its sign, its name and one
// line on what it is.
func (f *providerForm) presetCards(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	list := f.presetList()
	for len(f.presets) < len(list) {
		f.presets = append(f.presets, kit.Click{})
	}
	parts := []layout.Widget{func(gtx layout.Context) layout.Dimensions {
		return wrap(gtx, th, th.T.Body, th.R.Fg2, i18n.T("Choose what Oni should send model requests to. You can add more than one."))
	}}
	for index, p := range list {
		parts = append(parts, func(gtx layout.Context) layout.Dimensions { return presetCard(gtx, th, &f.presets[index], p) })
	}
	switch {
	case f.loginsErr != "":
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return wrap(gtx, th, th.T.Caption, th.R.Fg2, i18n.Tf("The harness sign-ins could not be read: %s", f.loginsErr))
		})
	case !f.loginsAsked || f.logins == nil:
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return wrap(gtx, th, th.T.Caption, th.R.Fg2, i18n.T("Looking for Codex and Claude Code sign-ins…"))
		})
	}
	return column(gtx, th.Sp.S2, parts...)
}

func presetCard(gtx layout.Context, th *theme.Theme, click *kit.Click, p preset) layout.Dimensions {
	width := gtx.Constraints.Max.X
	pad := gtx.Dp(th.Sp.S3)
	mark := gtx.Dp(40)
	end := gtx
	end.Constraints = layout.Constraints{Max: image.Pt(width/3, gtx.Constraints.Max.Y)}
	endCall, endDims := rec(end, func(gtx layout.Context) layout.Dimensions {
		if p.state == "" {
			call, dims := rec(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(20), gtx.Dp(20)))
				return iconNext.Layout(gtx, th.R.Fg2)
			})
			call.Add(gtx.Ops)
			return dims
		}
		return widgets.Status{Text: p.state, Tone: p.tone}.Layout(gtx, th)
	})
	text := gtx
	text.Constraints = layout.Constraints{Max: image.Pt(max(0, width-2*pad-mark-gtx.Dp(th.Sp.S3)-endDims.Size.X-gtx.Dp(th.Sp.S3)), gtx.Constraints.Max.Y)}
	textCall, textDims := rec(text, func(gtx layout.Context) layout.Dimensions {
		return column(gtx, 2,
			func(gtx layout.Context) layout.Dimensions { return line(gtx, th, th.T.Title, th.R.Fg, p.name) },
			func(gtx layout.Context) layout.Dimensions { return wrap(gtx, th, th.T.Caption, th.R.Fg2, p.hint) },
		)
	})
	height := max(mark, textDims.Size.Y) + 2*pad
	bounds := image.Rect(0, 0, width, height)
	cut := gtx.Dp(th.Cut.Mid)
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(p.name).Add(gtx.Ops)
		semantic.DescriptionOp(p.hint).Add(gtx.Ops)
		kit.Fill(gtx, th, bounds, cut, th.R.Field)
		switch {
		case click.Pressed():
			kit.Fill(gtx, th, bounds, cut, th.R.Press())
		case click.Hovered():
			kit.Fill(gtx, th, bounds, cut, th.R.Hover())
		}
		ring := th.R.Line()
		if gtx.Focused(&click.Clickable) || click.Hovered() {
			ring = th.R.Sel
		}
		kit.Stroke(gtx, th, bounds, cut, px(gtx), ring)
		markCall, _ := rec(gtx, func(gtx layout.Context) layout.Dimensions {
			return widgets.Mark{Name: p.name, Icon: p.icon, Accent: p.accent}.Layout(gtx, th, 40)
		})
		at(gtx, image.Pt(pad, (height-mark)/2), markCall)
		at(gtx, image.Pt(pad+mark+gtx.Dp(th.Sp.S3), (height-textDims.Size.Y)/2), textCall)
		at(gtx, image.Pt(width-pad-endDims.Size.X, (height-endDims.Size.Y)/2), endCall)
		return layout.Dimensions{Size: bounds.Max}
	})
}

// loginBody is a sign-in before it is added: what it uses, whether it is
// ready, and what to do when it is not.
func (f *providerForm) loginBody(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	l := f.login
	if l.Name == "" {
		if f.loginsErr != "" {
			return problem(gtx, th, i18n.Tf("The harness sign-ins could not be read: %s", f.loginsErr))
		}
		return wrap(gtx, th, th.T.Body, th.R.Fg2, i18n.T("Asking the Gate how this sign-in stands…"))
	}
	status := widgets.Status{Text: i18n.T("Signed in and ready to add"), Tone: palette.Alive}
	if !l.Ready {
		status = widgets.Status{Text: i18n.T("Not ready yet"), Tone: palette.Attention}
	}
	return column(gtx, th.Sp.S4,
		func(gtx layout.Context) layout.Dimensions {
			return widgets.RaisedInset(gtx, th, th.Sp.S4, func(gtx layout.Context) layout.Dimensions {
				side := gtx.Dp(48)
				widgets.Mark{Name: l.Name, Icon: iconSignIn, Accent: true}.Layout(gtx, th, 48)
				names := gtx
				names.Constraints.Max.X = max(0, gtx.Constraints.Max.X-side-gtx.Dp(th.Sp.S3))
				call, dims := rec(names, func(gtx layout.Context) layout.Dimensions {
					return column(gtx, th.Sp.S1,
						func(gtx layout.Context) layout.Dimensions { return line(gtx, th, th.T.Section, th.R.Fg, l.Name) },
						func(gtx layout.Context) layout.Dimensions { return status.Layout(gtx, th) },
					)
				})
				height := max(side, dims.Size.Y)
				at(gtx, image.Pt(side+gtx.Dp(th.Sp.S3), (height-dims.Size.Y)/2), call)
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, height)}
			})
		},
		func(gtx layout.Context) layout.Dimensions { return wrap(gtx, th, th.T.Body, th.R.Fg, l.Hint) },
		func(gtx layout.Context) layout.Dimensions {
			return wrap(gtx, th, th.T.Detail, th.R.Fg2, i18n.T("Oni asks the harness itself, so its models answer with your plan's allowance. Auto uses them once you mark them as favourites or give them a setting."))
		},
		func(gtx layout.Context) layout.Dimensions {
			if l.Ready {
				return problem(gtx, th, f.err)
			}
			return wanted(gtx, th, l.Why)
		},
	)
}

// fields are an endpoint's or a server's fields, each with a plain label
// and one line on what it is for.
func (f *providerForm) fields(gtx layout.Context, th *theme.Theme, missing string) layout.Dimensions {
	f.name.Label, f.name.Placeholder, f.name.Help = i18n.T("Name"), "Groq", i18n.T("How Oni names it in lists.")
	f.address.Label, f.address.Mono = i18n.T("Address"), true
	f.address.Placeholder, f.address.Help = "https://api.groq.com/openai/v1", i18n.T("The base address its documentation gives, up to /v1.")
	if f.server() {
		f.address.Placeholder, f.address.Help = "http://127.0.0.1:8080/v1", i18n.T("Where llama-server listens: http://127.0.0.1 and its port, then /v1.")
	}
	f.header.Label, f.header.Mono, f.header.Placeholder, f.header.Help = i18n.T("Header name"), true, "X-Api-Key", i18n.T("The header its documentation says the key goes in.")
	f.key.Label, f.key.Mono, f.key.Placeholder, f.key.Help = i18n.T("Key name in Kura"), true, "GROQ_API_KEY", ""
	f.kura.Kind, f.kura.Small, f.kura.Icon, f.kura.Label = kit.PlaqueQuiet, true, iconLock, i18n.T("Open Kura")
	f.protocol.Labels = []string{i18n.T("OpenAI chat"), i18n.T("Responses"), i18n.T("Anthropic")}
	f.auth.Labels = []string{i18n.T("Bearer token"), i18n.T("Header"), i18n.T("No key")}
	f.tier.Labels = []string{i18n.T("Free"), i18n.T("Paid")}
	// a choice's label stands beside it and its hint under both, so the form fits a short window
	choice := func(label, hint string, control layout.Widget) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			name := func(gtx layout.Context) layout.Dimensions { return line(gtx, th, th.T.Label, th.R.Fg, label) }
			gtx.Constraints.Min = image.Point{}
			_, nameDims := rec(gtx, name)
			_, controlDims := rec(gtx, control)
			head := func(gtx layout.Context) layout.Dimensions { return spread(gtx, th, name, control) }
			if nameDims.Size.X+gtx.Dp(th.Sp.S4)+controlDims.Size.X > gtx.Constraints.Max.X {
				// too narrow for both on one line: the label stands over its control
				head = func(gtx layout.Context) layout.Dimensions { return column(gtx, th.Sp.S1, name, control) }
			}
			return column(gtx, th.Sp.S1, head,
				func(gtx layout.Context) layout.Dimensions { return wrap(gtx, th, th.T.Caption, th.R.Fg2, hint) },
			)
		}
	}
	field := func(field *kit.TextField) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions { return field.Layout(gtx, th) }
	}
	var fields []layout.Widget
	if f.server() {
		fields = append(fields, field(&f.address), func(gtx layout.Context) layout.Dimensions {
			return wrap(gtx, th, th.T.Detail, th.R.Fg2, i18n.T("Oni never starts or installs llama.cpp: it uses a server you run. A server stays off until you switch it on."))
		})
	} else {
		fields = append(fields,
			field(&f.name),
			field(&f.address),
			choice(i18n.T("Request format"), i18n.T("Most providers take OpenAI chat requests. Choose another only when its documentation says so."),
				func(gtx layout.Context) layout.Dimensions { return f.protocol.Layout(gtx, th) }),
			choice(i18n.T("Key sent as"), i18n.T("Most providers take the key as a bearer token."),
				func(gtx layout.Context) layout.Dimensions { return f.auth.Layout(gtx, th) }),
		)
		if f.auth.Selected == 1 {
			fields = append(fields, field(&f.header))
		}
		if f.auth.Selected != 2 {
			// the key itself stays in Kura: the form names the item that holds it
			fields = append(fields, func(gtx layout.Context) layout.Dimensions {
				return column(gtx, th.Sp.S1,
					func(gtx layout.Context) layout.Dimensions {
						return spread(gtx, th, field(&f.key), func(gtx layout.Context) layout.Dimensions { return f.kura.Layout(gtx, th) })
					},
					func(gtx layout.Context) layout.Dimensions {
						return wrap(gtx, th, th.T.Caption, th.R.Fg2, i18n.T("The key stays in Kura under this name. Once the endpoint is added you paste it once, and it is sent to this address only."))
					},
				)
			})
		}
		fields = append(fields, choice(i18n.T("Price"), i18n.T("Oni uses a paid provider's models only when a route or a client names them."),
			func(gtx layout.Context) layout.Dimensions { return f.tier.Layout(gtx, th) }))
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
	return column(gtx, th.Sp.S3, fields...)
}

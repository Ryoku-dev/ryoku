package models

import (
	"image"
	"net/url"
	"slices"
	"strings"
	"time"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

// Health words and key states, as the daemon writes them.
const (
	healthOff     = "off"
	healthStopped = "stopped"
	healthLocked  = "locked"
	healthNoKey   = "no key"
	healthResting = "resting"
	healthUnbound = "unbound"
	// healthFound is a server on this machine that answers and is not switched on
	healthFound = "found"
	healthOK    = "ok"
	// a harness's sign-in that is signed out, or whose harness is not installed
	healthSignedOut    = "signed out"
	healthNotInstalled = "not installed"

	keyNone    = "none"
	keyStored  = "stored"
	keyMissing = "missing"
	keyLocked  = "locked"

	kindCustom = "custom"
	kindLocal  = "local"
	kindLogin  = "login"
)

// providersTab is the Providers tab: every provider in a list pane and the
// chosen one in a work pane.
type providersTab struct {
	add    widgets.Opener
	search kit.Search
	filter kit.Filters
	list   rowList
	split  split
	lock   lockBanner
	retry  kit.Plaque

	selected string
	shown    []wire.Provider
	work     providerWork
	key      keyDialog
	bind     gateBind
	rebind   recheck
	form     providerForm

	// keyFor is the provider just added, whose key is asked for once the
	// list is read again
	keyFor string

	// deep is the rest of a route, kept until the providers are read
	deep   string
	deeper bool

	// quick holds the button of each row whose provider is off
	quick    map[string]*widgets.Opener
	shownAt  int
	shownFor string
}

func (t *providersTab) open(rest string) { t.deep, t.deeper = rest, true }

func (t *providersTab) action() *kit.Plaque {
	t.add.Kind, t.add.Small, t.add.Icon, t.add.Label = kit.PlaqueTonal, true, iconAdd, i18n.T("Add a provider")
	return &t.add.Plaque
}

// follow opens what a route asked for, once there is a list to open it in.
func (t *providersTab) follow(gtx layout.Context, d *data) {
	if !t.deeper || !d.providers.loaded {
		return
	}
	t.deeper = false
	id, verb, _ := strings.Cut(t.deep, "/")
	switch {
	case id == "add":
		t.form.openNew(gtx, &t.add.Clickable, nil, verb)
	case id != "":
		if p, ok := d.provider(id); ok {
			t.choose(p.ID)
			if verb == "key" && !p.Keyless {
				t.key.open(gtx, p, nil, nil)
			}
		}
	}
}

func (t *providersTab) choose(id string) {
	if id != t.selected {
		t.selected, t.bind.err = id, ""
		t.work.changed()
	}
	t.split.open = true
}

// claim is the one state a provider's row says, and its tone; an answering
// provider says only how its key stands.
func providerClaim(p wire.Provider, now time.Time) (string, palette.Tone) {
	if p.Refused != "" {
		return i18n.T("Not trusted"), palette.Attention
	}
	switch p.Health {
	case healthFound:
		return i18n.T("Found on this machine, off"), palette.Idle
	case healthOff:
		if p.Kind == kindLocal {
			return i18n.T("Not found on this machine"), palette.Idle
		}
		return i18n.T("Off"), palette.Idle
	case healthStopped:
		return i18n.T("Not running"), palette.Idle
	case healthNoKey:
		return i18n.T("Needs a key"), palette.Attention
	case healthUnbound:
		return i18n.Tf("Key not bound to %s", hostOf(p.BaseURL)), palette.Attention
	case healthResting:
		return i18n.Tf("Rests until %s", clock(p.CoolUntil, now)), palette.Idle
	case healthSignedOut:
		return i18n.T("Signed out"), palette.Attention
	case healthNotInstalled:
		return i18n.T("Not installed"), palette.Attention
	}
	if p.Kind == kindLogin {
		return i18n.T("Signed in"), palette.Idle
	}
	switch p.KeyState {
	case keyStored, keyLocked:
		return i18n.T("Key in Kura"), palette.Idle
	}
	return i18n.T("No key needed"), palette.Idle
}

func protocolName(protocol string) string {
	switch protocol {
	case "acp":
		return i18n.T("The harness's own sign-in")
	case "anthropic":
		return i18n.T("Anthropic Messages")
	case "responses":
		return i18n.T("OpenAI Responses")
	case "chat":
		return i18n.T("Chat Completions")
	}
	return protocol
}

// tierWord says what a provider's models cost, in a word.
func tierWord(tier string) string {
	switch tier {
	case "free":
		return i18n.T("Free")
	case "credits":
		return i18n.T("Credits")
	case "paid":
		return i18n.T("Paid")
	case "local":
		return i18n.T("On this computer")
	}
	return tier
}

// placeWord says where a server runs: on this computer or elsewhere on the
// network.
func placeWord(address string) string {
	u, err := url.Parse(address)
	if err == nil {
		switch host := u.Hostname(); {
		case host == "localhost", strings.HasPrefix(host, "127."), host == "::1":
			return i18n.T("On this computer")
		}
	}
	return i18n.T("On your network")
}

// loginPlan says whose plan a harness's sign-in spends.
func loginPlan(p wire.Provider) string {
	switch p.Login {
	case wire.LoginCodex:
		return i18n.T("ChatGPT plan")
	case wire.LoginClaude:
		return i18n.T("Claude plan")
	}
	return i18n.T("Your plan")
}

// providerGroup is where a provider stands in the list: the ones that are
// on first, then the servers found on this machine, then the endpoints that
// are off, and last the servers that do not answer: there is nothing to
// turn on yet.
func providerGroup(p wire.Provider) int {
	switch {
	case p.Enabled:
		return 0
	case p.Kind == kindLocal && p.Health == healthFound:
		return 1
	case p.Kind == kindLocal:
		return 3
	}
	return 2
}

func groupName(group int) string {
	return []string{i18n.T("On"), i18n.T("Found on this machine"), i18n.T("Off"), i18n.T("Not found on this machine")}[group]
}

// unbound reports a provider whose key Kura holds but has not bound to the
// provider's host, so the Gate may not send it there.
func unbound(p wire.Provider) bool {
	return !p.Keyless && p.Kind != kindLocal && p.KeyState == keyUnbound
}

// bindKey binds the provider's key item to its host, for the Gate, and
// reads the providers again once the daemon sees the binding.
func (t *providersTab) bindKey(gtx layout.Context, env *pages.Env, d *data, p wire.Provider, opener any, from *widgets.Anchor) {
	item := itemName(p)
	t.bind.press(gtx, env, item, keyBinding(p), opener, from, func() {
		d.providers.stale = true
		t.rebind.after(env.Now())
	})
}

// needsKey reports a provider that cannot be turned on before Kura holds
// its key.
func needsKey(p wire.Provider) bool {
	return !p.Keyless && p.Kind != kindLocal && p.KeyState == keyMissing
}

func (t *providersTab) Layout(gtx layout.Context, env *pages.Env, d *data) layout.Dimensions {
	th := env.Th
	size := gtx.Constraints.Max
	d.wantProviders(env.Conn)
	t.follow(gtx, d)
	if t.add.Clicked(gtx) {
		t.form.openNew(gtx, &t.add.Clickable, t.add.Anchor(), "")
	}
	if saved, ok := t.form.saved(); ok {
		d.providers.stale = true
		t.choose(saved)
		t.keyFor = saved
	}
	// an endpoint just added whose key Kura does not hold asks for it at
	// once, and one whose key Kura holds for another host offers the bind
	if t.keyFor != "" && d.providers.loaded && !d.providers.loading && !d.providers.stale {
		if p, ok := d.provider(t.keyFor); ok && !t.form.dialog.Open {
			switch {
			case needsKey(p):
				t.key.open(gtx, p, nil, nil)
			case unbound(p):
				t.bindKey(gtx, env, d, p, nil, nil)
			}
		}
		t.keyFor = ""
	}
	if t.key.stored() {
		d.providers.stale = true
	}
	if t.rebind.due(gtx) {
		d.providers.stale = true
	}
	// a row's own button turns its provider on, asks for the key that does,
	// or binds the key Kura holds to the provider's host
	for _, p := range t.shown {
		if quick := t.quick[p.ID]; quick != nil && quick.Clicked(gtx) {
			current, ok := d.provider(p.ID)
			if !ok {
				continue
			}
			t.choose(current.ID)
			switch {
			case unbound(current):
				t.bindKey(gtx, env, d, current, &quick.Clickable, quick.Anchor())
			case current.Enabled:
			case needsKey(current):
				t.key.open(gtx, current, &quick.Clickable, quick.Anchor())
			default:
				t.work.setEnabled(env, d, current, true)
			}
		}
	}
	t.work.bindAct.Busy = t.bind.busy
	if !t.bind.dialog.Open {
		// the dialog says its own problem; a press that needed none says it in the pane
		t.work.bindErr = t.bind.err
	}
	if t.work.bindAct.Clicked(gtx) {
		if current, ok := d.provider(t.selected); ok && unbound(current) {
			t.bindKey(gtx, env, d, current, &t.work.bindAct.Clickable, t.work.bindAct.Anchor())
		}
	}
	t.key.Layout(gtx, env)
	t.bind.Layout(gtx, env)
	t.form.Layout(gtx, env)

	if !d.providers.loaded {
		return loadingPane(gtx, th, d.providers.err, &t.retry, func() { d.providers.stale, d.providers.err = true, "" })
	}

	query := strings.ToLower(strings.TrimSpace(t.search.Text()))
	on, custom, local := 0, 0, 0
	for _, p := range d.providers.items {
		if p.Enabled {
			on++
		}
		if p.Kind == kindLocal {
			local++
		} else {
			custom++
		}
	}
	t.shown = t.shown[:0]
	for _, p := range d.providers.items {
		if query != "" && !strings.Contains(strings.ToLower(p.Name), query) && !strings.Contains(p.ID, query) {
			continue
		}
		switch t.filter.Selected {
		case 1:
			if !p.Enabled {
				continue
			}
		case 2:
			if p.Kind == kindLocal {
				continue
			}
		case 3:
			if p.Kind != kindLocal {
				continue
			}
		}
		t.shown = append(t.shown, p)
	}
	slices.SortStableFunc(t.shown, func(a, b wire.Provider) int { return providerGroup(a) - providerGroup(b) })
	t.list.Heads = t.list.Heads[:0]
	for index, p := range t.shown {
		head := ""
		if group := providerGroup(p); index == 0 || group != providerGroup(t.shown[index-1]) {
			head = groupName(group)
		}
		t.list.Heads = append(t.list.Heads, head)
	}
	at := slices.IndexFunc(t.shown, func(p wire.Provider) bool { return p.ID == t.selected })
	settled := !d.providers.loading && !d.providers.stale
	if at < 0 && len(t.shown) > 0 && (t.selected == "" || settled && !slices.ContainsFunc(d.providers.items, func(p wire.Provider) bool { return p.ID == t.selected })) {
		t.selected, at = t.shown[0].ID, 0
		t.work.changed()
	}
	for index, p := range t.shown {
		if d.providers.took(p.ID) {
			t.list.Arrive(index)
			t.list.Reveal(index)
		}
	}
	// a provider that changed group took its row along: keep it in view
	if at >= 0 && at != t.shownAt && t.shownFor == t.selected {
		t.list.Reveal(at)
	}
	t.shownAt, t.shownFor = at, t.selected

	top := 0
	waiting := slices.ContainsFunc(d.providers.items, func(p wire.Provider) bool { return p.Enabled && p.KeyState == keyLocked })
	if env.Snap.Gate.KuraLocked && waiting {
		banner := gtx
		banner.Constraints = layout.Constraints{Max: image.Pt(size.X, size.Y)}
		top = t.lock.Layout(banner, env, i18n.T("Kura is locked, so providers that need a key wait until it is unlocked.")).Size.Y + gtx.Dp(th.Sp.S3)
	}
	sized(gtx, image.Rect(0, top, size.X, size.Y), func(gtx layout.Context) layout.Dimensions {
		return t.split.Layout(gtx, th, i18n.T("All providers"),
			func(gtx layout.Context) layout.Dimensions {
				return t.listPane(gtx, env, at, []int{len(d.providers.items), on, custom, local})
			},
			func(gtx layout.Context) layout.Dimensions {
				p, ok := d.provider(t.selected)
				if !ok {
					return widgets.Empty{Icon: iconProvider, Title: i18n.T("No provider is open"), Body: i18n.T("Choose a provider from the list to see its key, its allowance and what Oni sent it.")}.Layout(gtx, th)
				}
				return t.work.Layout(gtx, env, d, p, &t.key, &t.form)
			},
		)
	})
	if index, ok := t.list.Chosen(); ok && index < len(t.shown) {
		t.choose(t.shown[index].ID)
	}
	return layout.Dimensions{Size: size}
}

func (t *providersTab) listPane(gtx layout.Context, env *pages.Env, selected int, counts []int) layout.Dimensions {
	th := env.Th
	size := gtx.Constraints.Max
	t.search.Placeholder, t.search.Hint = i18n.T("Find a provider"), "Ctrl F"
	t.filter.Labels = []string{i18n.T("All"), i18n.T("On"), i18n.T("Endpoints"), i18n.T("llama.cpp")}
	t.filter.Counts = counts
	if size.X < gtx.Dp(300) {
		// a narrow pane has room for the four names, not for their counts too
		t.filter.Counts = nil
	}
	free := gtx
	free.Constraints = layout.Constraints{Max: image.Pt(size.X, size.Y)}
	chips, chipsDims := rec(free, func(gtx layout.Context) layout.Dimensions { return t.filter.Layout(gtx, th) })
	search := func(width int) layout.Dimensions {
		return sized(gtx, image.Rect(0, 0, width, size.Y), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Point{}
			return t.search.Layout(gtx, th)
		})
	}
	var y int
	if room := size.X - chipsDims.Size.X - gtx.Dp(th.Sp.S3); room >= gtx.Dp(200) {
		// the list is the whole window here, and a window this short cannot spare a row for the chips
		searchDims := search(room)
		at(gtx, image.Pt(size.X-chipsDims.Size.X, (searchDims.Size.Y-chipsDims.Size.Y)/2), chips)
		y = searchDims.Size.Y + gtx.Dp(th.Sp.S2)
	} else {
		y = search(size.X).Size.Y + gtx.Dp(th.Sp.S2)
		at(gtx, image.Pt(0, y), chips)
		y += chipsDims.Size.Y + gtx.Dp(th.Sp.S1)
	}
	if _, ok := t.filter.Changed(); ok {
		t.list.Reveal(0)
	}
	rows := image.Rect(0, y, size.X, size.Y)
	if len(t.shown) == 0 {
		return sized(gtx, image.Rect(0, y+gtx.Dp(th.Sp.S3), size.X, size.Y), func(gtx layout.Context) layout.Dimensions {
			return wrap(gtx, th, th.T.Detail, th.R.Fg2, i18n.T("No provider matches. Clear the search, or add an endpoint or a llama.cpp server."))
		})
	}
	if t.quick == nil {
		t.quick = map[string]*widgets.Opener{}
	}
	now := env.Now()
	sized(gtx, rows, func(gtx layout.Context) layout.Dimensions {
		return t.list.Layout(gtx, th, len(t.shown), selected, 60, func(gtx layout.Context, index int, chosen bool) layout.Dimensions {
			p := t.shown[index]
			var quick *widgets.Opener
			// a server Oni will not trust has nothing to turn on; a key not
			// bound to the provider's host has its one press here too
			if !p.Enabled && p.Refused == "" || unbound(p) {
				if t.quick[p.ID] == nil {
					t.quick[p.ID] = &widgets.Opener{}
				}
				quick = t.quick[p.ID]
				quick.Busy = t.work.pending && t.selected == p.ID || t.bind.busy && t.selected == p.ID
			}
			return providerRow(gtx, th, p, chosen, now, quick)
		})
	})
	return layout.Dimensions{Size: size}
}

// providerRow is one provider in the list: its mark, its name over what it
// is in plain words, and the one state it is in with a dot in its tone. One
// that is off ends in the button that turns it on.
func providerRow(gtx layout.Context, th *theme.Theme, p wire.Provider, chosen bool, now time.Time, quick *widgets.Opener) layout.Dimensions {
	size := gtx.Constraints.Max
	semantic.LabelOp(p.Name).Add(gtx.Ops)
	titleInk, quietInk := rowInks(th, chosen)
	word, tone := providerClaim(p, now)
	semantic.DescriptionOp(word).Add(gtx.Ops)
	pad := gtx.Dp(th.Sp.S3)
	mark := gtx.Dp(providerMarkSize)
	markCall, _ := rec(gtx, func(gtx layout.Context) layout.Dimensions {
		return providerMark(p).Layout(gtx, th, providerMarkSize)
	})
	at(gtx, image.Pt(pad, (size.Y-mark)/2), markCall)
	left := pad + mark + gtx.Dp(th.Sp.S3)

	free := gtx
	free.Constraints = layout.Constraints{Max: image.Pt(max(0, size.X*45/100), size.Y)}
	var endCall op.CallOp
	var endDims layout.Dimensions
	if quick != nil {
		quick.Kind, quick.Small, quick.Label = kit.PlaqueTonal, true, i18n.T("Turn on")
		switch {
		case unbound(p):
			quick.Kind, quick.Label = kit.PlaqueGold, bindOffer(itemName(p), p.BaseURL)
		case needsKey(p):
			quick.Label = i18n.T("Add key")
		}
		endCall, endDims = rec(free, func(gtx layout.Context) layout.Dimensions { return quick.Layout(gtx, th) })
	} else {
		status := widgets.Status{Text: word, Tone: providerTone(p, tone)}
		if chosen && tone == palette.Idle {
			status.Ink = quietInk
		}
		endCall, endDims = rec(free, func(gtx layout.Context) layout.Dimensions { return status.Layout(gtx, th) })
	}
	text := gtx
	text.Constraints = layout.Constraints{Max: image.Pt(max(0, size.X-left-pad-endDims.Size.X-gtx.Dp(th.Sp.S2)), size.Y)}
	titleCall, titleDims := rec(text, func(gtx layout.Context) layout.Dimensions { return line(gtx, th, th.T.Label, titleInk, p.Name) })
	facts, factsInk := providerFacts(p), quietInk
	if quick != nil && unbound(p) {
		// the button says what one press does; the line under the name says why
		facts, factsInk = word, th.R.Stone(tone)
	}
	factsCall, factsDims := rec(text, func(gtx layout.Context) layout.Dimensions { return line(gtx, th, th.T.Caption, factsInk, facts) })
	top := (size.Y - titleDims.Size.Y - gtx.Dp(2) - factsDims.Size.Y) / 2
	at(gtx, image.Pt(left, top), titleCall)
	at(gtx, image.Pt(left, top+titleDims.Size.Y+gtx.Dp(2)), factsCall)
	at(gtx, image.Pt(size.X-pad-endDims.Size.X, (size.Y-endDims.Size.Y)/2), endCall)
	return layout.Dimensions{Size: size}
}

// providerMarkSize is the side of a provider's mark in a list row.
const providerMarkSize unit.Dp = 34

// providerMark is a provider's sign: a computer for a server on this
// machine or the network, a person for a harness's sign-in, its initials
// for an endpoint.
func providerMark(p wire.Provider) widgets.Mark {
	switch p.Kind {
	case kindLocal:
		return widgets.Mark{Name: p.Name, Icon: iconComputer}
	case kindLogin:
		return widgets.Mark{Name: p.Name, Icon: iconSignIn, Accent: true}
	}
	return widgets.Mark{Name: p.Name}
}

// providerTone is the dot a provider's state wears: green for one that
// answers, the claim's own tone for one that asks for something, and quiet
// for one that is off.
func providerTone(p wire.Provider, claim palette.Tone) palette.Tone {
	switch {
	case claim != palette.Idle:
		return claim
	case p.Enabled && p.Health == healthOK:
		return palette.Alive
	}
	return palette.Idle
}

// providerFacts says what a provider is in plain words: what it costs or
// where it runs, and how many models it lists.
func providerFacts(p wire.Provider) string {
	models := modelsWord(p.Models)
	switch p.Kind {
	case kindLocal:
		if p.Health == healthOff || p.Health == healthStopped {
			return placeWord(p.BaseURL)
		}
		return i18n.Tf("%s · %s", placeWord(p.BaseURL), models)
	case kindLogin:
		return i18n.Tf("%s · %s", loginPlan(p), models)
	}
	return i18n.Tf("%s · %s", tierWord(p.Tier), models)
}

// loadingPane stands in for a tab whose list has not been read: a skeleton
// while it is on its way, and a sentence with a way to ask again when the
// read failed.
func loadingPane(gtx layout.Context, th *theme.Theme, err string, retry *kit.Plaque, again func()) layout.Dimensions {
	size := gtx.Constraints.Max
	if err == "" {
		gtx.Constraints.Max.X = min(size.X, gtx.Dp(340))
		kit.Skeleton{Active: true, Rows: max(1, min(6, size.Y/gtx.Dp(60)))}.Layout(gtx, th)
		return layout.Dimensions{Size: size}
	}
	retry.Kind, retry.Small, retry.Icon, retry.Label = kit.PlaqueTonal, true, iconRefresh, i18n.T("Read again")
	if retry.Clicked(gtx) {
		again()
	}
	column(gtx, th.Sp.S3,
		func(gtx layout.Context) layout.Dimensions { return problem(gtx, th, err) },
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Point{}
			return retry.Layout(gtx, th)
		},
	)
	return layout.Dimensions{Size: size}
}

// lockBanner is the one line that says Kura is locked, with the way to
// unlock it, so no row has to repeat it.
type lockBanner struct {
	unlock  kit.Plaque
	pending bool
	err     string
}

func (b *lockBanner) Layout(gtx layout.Context, env *pages.Env, words string) layout.Dimensions {
	th := env.Th
	b.unlock.Kind, b.unlock.Small, b.unlock.Icon, b.unlock.Label, b.unlock.Busy = kit.PlaqueTonal, true, iconLock, i18n.T("Unlock Kura"), b.pending
	if b.unlock.Clicked(gtx) {
		b.pending, b.err = true, ""
		env.Conn.KuraUnlockPrompt(func(err error) {
			b.pending = false
			if err != nil {
				b.err = sentence(err)
			}
		})
	}
	width := gtx.Constraints.Max.X
	pad := gtx.Dp(th.Sp.S3)
	inner := gtx
	inner.Constraints = layout.Constraints{Max: image.Pt(max(0, width-2*pad), gtx.Constraints.Max.Y)}
	call, dims := rec(inner, func(gtx layout.Context) layout.Dimensions {
		return spread(gtx, th,
			func(gtx layout.Context) layout.Dimensions {
				return column(gtx, th.Sp.S1,
					func(gtx layout.Context) layout.Dimensions { return wrap(gtx, th, th.T.Detail, th.R.Fg, words) },
					func(gtx layout.Context) layout.Dimensions { return problem(gtx, th, b.err) },
				)
			},
			func(gtx layout.Context) layout.Dimensions { return b.unlock.Layout(gtx, th) },
		)
	})
	height := dims.Size.Y + 2*gtx.Dp(th.Sp.S2)
	bounds := image.Rect(0, 0, width, height)
	// a locked Kura is a state to act on, not an alarm: the line is outlined, not coloured
	kit.Stroke(gtx, th, bounds, gtx.Dp(th.Cut.Small), px(gtx), th.R.Line())
	at(gtx, image.Pt(pad, gtx.Dp(th.Sp.S2)), call)
	return layout.Dimensions{Size: bounds.Size()}
}

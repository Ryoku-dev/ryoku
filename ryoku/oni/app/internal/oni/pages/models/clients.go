package models

import (
	"image"
	"maps"
	"slices"
	"sort"
	"strings"
	"time"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

// Mapping words, as the daemon reads them.
const (
	mapNative   = "native"
	mapAny      = "*"
	mapFallback = "fallback"
	mapRoute    = "route:"
)

// families are the model families a Claude Code client names.
var families = []string{"opus", "sonnet", "haiku"}

// clientsTab is the Clients tab: who may use the Gate, and what each one's
// model names go to.
type clientsTab struct {
	add   widgets.Opener
	list  rowList
	split split
	retry kit.Plaque

	selected string
	scroll   scroller
	rise     anim.Rise
	fresh    bool

	pass     kit.Toggle
	passBusy bool
	revoke   widgets.Opener
	revoking bool
	err      string

	targets map[string]*widgets.Opener
	chooser chooser
	form    clientForm

	deep   string
	deeper bool
}

func (t *clientsTab) open(rest string) { t.deep, t.deeper = rest, true }

func (t *clientsTab) action() *kit.Plaque {
	t.add.Kind, t.add.Small, t.add.Icon, t.add.Label = kit.PlaqueTonal, true, iconAdd, i18n.T("New client")
	return &t.add.Plaque
}

func (t *clientsTab) choose(id string) {
	if id != t.selected {
		t.selected, t.fresh, t.err = id, true, ""
		t.scroll.top()
	}
	t.split.open = true
}

// when says a moment as a time today, or as a date.
func when(at int64, now time.Time) string {
	if at <= 0 {
		return i18n.T("Never")
	}
	moment := time.UnixMilli(at).In(now.Location())
	if sameDay(moment, now) {
		return i18n.Tf("Today at %s", moment.Format("15:04"))
	}
	return moment.Format("2 Jan 2006")
}

func harnessName(id string) string {
	switch id {
	case "claude":
		return "Claude Code"
	case "omp":
		return "Oh My Pi"
	case "codex":
		return "Codex"
	case "":
		return i18n.T("No harness")
	}
	return id
}

// mapKeys are the names a client's mapping answers, in the order they are
// read: the families, then exact names, then every other name, then the
// one used when the first choice cannot answer.
func mapKeys(c wire.Client) []string {
	var keys, exact []string
	for _, family := range families {
		if _, ok := c.Mapping[family]; ok || c.Harness == "claude" {
			keys = append(keys, family)
		}
	}
	for key := range c.Mapping {
		if !slices.Contains(families, key) && key != mapAny && key != mapFallback {
			exact = append(exact, key)
		}
	}
	sort.Strings(exact)
	keys = append(append(keys, exact...), mapAny)
	if _, ok := c.Mapping[mapFallback]; ok {
		keys = append(keys, mapFallback)
	}
	return keys
}

func mapKeyWords(key string) string {
	switch key {
	case "opus":
		return i18n.T("Opus models")
	case "sonnet":
		return i18n.T("Sonnet models")
	case "haiku":
		return i18n.T("Haiku models")
	case mapAny:
		return i18n.T("Any other model")
	case mapFallback:
		return i18n.T("When that cannot answer")
	}
	return key
}

// mapValue is what a name goes to; a family with no line of its own goes
// where every other name goes.
func mapValue(c wire.Client, key string) string {
	if value, ok := c.Mapping[key]; ok {
		return value
	}
	if value, ok := c.Mapping[mapAny]; ok {
		return value
	}
	return mapRoute + "auto"
}

func mapValueWords(d *data, value string) string {
	switch {
	case value == mapNative:
		return i18n.T("Its own provider")
	case strings.HasPrefix(value, mapRoute), strings.HasPrefix(value, "oni/"):
		id := strings.TrimPrefix(strings.TrimPrefix(value, mapRoute), "oni/")
		if r, ok := d.route(id); ok {
			return i18n.Tf("Route %s", r.Name)
		}
		return i18n.Tf("Route %s", id)
	}
	return value
}

func (t *clientsTab) Layout(gtx layout.Context, env *pages.Env, d *data) layout.Dimensions {
	th := env.Th
	size := gtx.Constraints.Max
	d.wantClients(env.Conn)
	d.wantRoutes(env.Conn)
	if t.add.Clicked(gtx) {
		t.form.open(gtx, &t.add.Clickable, t.add.Anchor())
	}
	if id, ok := t.form.made(); ok {
		d.clients.stale = true
		t.choose(id)
	}
	t.form.Layout(gtx, env)
	if key, value, ok := t.chooser.Chose(gtx); ok {
		if c, found := t.client(d); found {
			next := c
			next.Mapping = maps.Clone(c.Mapping)
			if next.Mapping == nil {
				next.Mapping = map[string]string{}
			}
			next.Mapping[key] = value
			t.put(env, d, next, nil)
		}
	}
	t.chooser.Layout(gtx, env)
	if !d.clients.loaded {
		return loadingPane(gtx, th, d.clients.err, &t.retry, func() { d.clients.stale, d.clients.err = true, "" })
	}
	if t.deeper {
		t.deeper = false
		switch {
		case t.deep == "new":
			t.form.open(gtx, &t.add.Clickable, nil)
		case t.deep != "":
			if slices.ContainsFunc(d.clients.items, func(c wire.Client) bool { return c.ID == t.deep }) {
				t.choose(t.deep)
			}
		}
	}
	clients := d.clients.items
	if len(clients) == 0 {
		return widgets.Empty{Icon: iconClient, Title: i18n.T("No client yet"), Body: i18n.T("A client is a program allowed to use the Gate. Connecting a harness makes one, or make one here for a program of your own."), Action: t.action()}.Layout(gtx, th)
	}
	at := slices.IndexFunc(clients, func(c wire.Client) bool { return c.ID == t.selected })
	// a client just made is chosen before the list that holds it is read
	if at < 0 && (t.selected == "" || !d.clients.loading && !d.clients.stale) {
		t.selected, at, t.fresh = clients[0].ID, 0, true
	}
	for index, c := range clients {
		if d.clients.took(c.ID) {
			t.list.Arrive(index)
			t.list.Reveal(index)
		}
	}
	now := env.Now()
	t.split.Layout(gtx, th, i18n.T("All clients"),
		func(gtx layout.Context) layout.Dimensions {
			return t.list.Layout(gtx, th, len(clients), at, 52, func(gtx layout.Context, index int, chosen bool) layout.Dimensions {
				return clientRow(gtx, th, clients[index], chosen, now)
			})
		},
		func(gtx layout.Context) layout.Dimensions {
			c, ok := t.client(d)
			if !ok {
				return layout.Dimensions{Size: gtx.Constraints.Max}
			}
			return t.work(gtx, env, d, c)
		},
	)
	if index, ok := t.list.Chosen(); ok && index < len(clients) {
		t.choose(clients[index].ID)
	}
	return layout.Dimensions{Size: size}
}

func (t *clientsTab) client(d *data) (wire.Client, bool) {
	for _, c := range d.clients.items {
		if c.ID == t.selected {
			return c, true
		}
	}
	return wire.Client{}, false
}

// put applies a change to a client at once and sends it; a refusal is said
// in the pane and the list is read again so it shows what holds.
func (t *clientsTab) put(env *pages.Env, d *data, c wire.Client, done func()) {
	for index := range d.clients.items {
		if d.clients.items[index].ID == c.ID {
			d.clients.items[index] = c
		}
	}
	t.err = ""
	env.Conn.GateClientPut(c, func(err error) {
		if done != nil {
			done()
		}
		if err != nil {
			t.err = sentence(err)
			d.clients.stale = true
		}
	})
}

func clientRow(gtx layout.Context, th *theme.Theme, c wire.Client, chosen bool, now time.Time) layout.Dimensions {
	size := gtx.Constraints.Max
	semantic.LabelOp(c.Name).Add(gtx.Ops)
	titleInk, quietInk := rowInks(th, chosen)
	pad := gtx.Dp(th.Sp.S3)
	used := i18n.T("Not used yet")
	if c.LastUsed > 0 {
		used = when(c.LastUsed, now)
	}
	free := gtx
	free.Constraints = layout.Constraints{Max: image.Pt(size.X/2, size.Y)}
	usedCall, usedDims := rec(free, func(gtx layout.Context) layout.Dimensions { return line(gtx, th, th.T.Caption, quietInk, used) })
	text := gtx
	text.Constraints = layout.Constraints{Max: image.Pt(max(0, size.X-2*pad-usedDims.Size.X-gtx.Dp(th.Sp.S2)), size.Y)}
	titleCall, titleDims := rec(text, func(gtx layout.Context) layout.Dimensions { return line(gtx, th, th.T.Label, titleInk, c.Name) })
	facts := harnessName(c.Harness)
	if c.Passthrough {
		facts += " · " + i18n.T("pass-through")
	}
	factsCall, factsDims := rec(text, func(gtx layout.Context) layout.Dimensions { return line(gtx, th, th.T.Mono, quietInk, facts) })
	top := (size.Y - titleDims.Size.Y - gtx.Dp(2) - factsDims.Size.Y) / 2
	at(gtx, image.Pt(pad, top), titleCall)
	at(gtx, image.Pt(pad, top+titleDims.Size.Y+gtx.Dp(2)), factsCall)
	at(gtx, image.Pt(size.X-pad-usedDims.Size.X, top+(titleDims.Size.Y-usedDims.Size.Y)/2), usedCall)
	return layout.Dimensions{Size: size}
}

func (t *clientsTab) work(gtx layout.Context, env *pages.Env, d *data, c wire.Client) layout.Dimensions {
	th, now := env.Th, env.Now()
	if t.fresh {
		t.fresh = false
		t.rise.Start(gtx)
	}
	if !t.passBusy {
		t.pass.Value = c.Passthrough
	}
	if t.targets == nil {
		t.targets = map[string]*widgets.Opener{}
	}
	keys := mapKeys(c)
	for _, key := range keys {
		if plaque := t.targets[key]; plaque != nil && plaque.Clicked(gtx) {
			t.chooser.open(gtx, d, c, key, &plaque.Clickable, plaque.Anchor())
		}
	}
	if t.revoke.Clicked(gtx) {
		env.Confirm(pages.Confirm{
			Title:  i18n.Tf("Revoke %s?", c.Name),
			From:   t.revoke.Anchor(),
			Body:   i18n.T("Its token stops working at once. A program that still holds it is refused until it is given a new client."),
			Action: i18n.T("Revoke client"), Danger: true,
			Do: func() {
				t.revoking, t.err = true, ""
				env.Conn.GateClientRevoke(c.ID, func(err error) {
					t.revoking = false
					if err != nil {
						t.err = sentence(err)
						return
					}
					d.clients.stale = true
				})
			},
		})
	}

	header := func(gtx layout.Context) layout.Dimensions {
		return column(gtx, th.Sp.S3,
			func(gtx layout.Context) layout.Dimensions {
				return column(gtx, 2,
					func(gtx layout.Context) layout.Dimensions { return line(gtx, th, th.T.Sentence, th.R.Fg, c.Name) },
					func(gtx layout.Context) layout.Dimensions { return line(gtx, th, mono(th, 11), th.R.Fg2, c.ID) },
				)
			},
			func(gtx layout.Context) layout.Dimensions { return problem(gtx, th, t.err) },
			widgets.Facts(th, []widgets.Fact{
				{Label: i18n.T("Harness"), Value: harnessName(c.Harness)},
				{Label: i18n.T("Created"), Value: when(c.Created, now)},
				{Label: i18n.T("Last used"), Value: when(c.LastUsed, now)},
			}),
		)
	}
	pass := func(gtx layout.Context) layout.Dimensions {
		return column(gtx, th.Sp.S3,
			func(gtx layout.Context) layout.Dimensions {
				dims := spread(gtx, th,
					func(gtx layout.Context) layout.Dimensions {
						return wrap(gtx, th, th.T.Body, th.R.Fg, i18n.T("A model name that goes to its own provider is passed on with the client's own sign-in."))
					},
					func(gtx layout.Context) layout.Dimensions {
						t.pass.Label = i18n.T("Pass-through")
						return t.pass.Layout(gtx, th)
					},
				)
				if t.pass.Changed() {
					if t.passBusy {
						t.pass.Value = !t.pass.Value
					} else {
						next := c
						next.Passthrough = t.pass.Value
						t.passBusy = true
						t.put(env, d, next, func() { t.passBusy = false })
					}
				}
				return dims
			},
			func(gtx layout.Context) layout.Dimensions {
				return wrap(gtx, th, th.T.Detail, th.R.Fg2, i18n.T("A subscription harness such as Claude Code keeps using its own sign-in through the Gate while pass-through is on, and nothing of that sign-in is stored."))
			},
		)
	}
	mapping := func(gtx layout.Context) layout.Dimensions {
		rows := make([]layout.Widget, 0, len(keys)+1)
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			return wrap(gtx, th, th.T.Detail, th.R.Fg2, i18n.T("What each model name this client asks for goes to."))
		})
		for _, key := range keys {
			if t.targets[key] == nil {
				t.targets[key] = &widgets.Opener{}
			}
			plaque := t.targets[key]
			value := mapValue(c, key)
			words := mapValueWords(d, value)
			rows = append(rows, func(gtx layout.Context) layout.Dimensions {
				dims := spread(gtx, th,
					func(gtx layout.Context) layout.Dimensions {
						if key != mapKeyWords(key) {
							return line(gtx, th, th.T.Body, th.R.Fg, mapKeyWords(key))
						}
						return line(gtx, th, mono(th, 12), th.R.Fg, key)
					},
					func(gtx layout.Context) layout.Dimensions {
						plaque.Kind, plaque.Small, plaque.Label = kit.PlaqueTonal, true, words
						return plaque.Layout(gtx, th)
					},
				)
				named(gtx, image.Rectangle{Max: dims.Size}, mapKeyWords(key), words)
				hair(gtx, th, image.Rect(0, dims.Size.Y+gtx.Dp(6), dims.Size.X, dims.Size.Y+gtx.Dp(6)+px(gtx)))
				return layout.Dimensions{Size: image.Pt(dims.Size.X, dims.Size.Y+gtx.Dp(7))}
			})
		}
		return column(gtx, th.Sp.S2, rows...)
	}
	end := func(gtx layout.Context) layout.Dimensions {
		t.revoke.Kind, t.revoke.Small, t.revoke.Icon, t.revoke.Label, t.revoke.Busy = kit.PlaqueDangerLine, true, iconDelete, i18n.T("Revoke client"), t.revoking
		return spread(gtx, th,
			func(gtx layout.Context) layout.Dimensions {
				return wrap(gtx, th, th.T.Detail, th.R.Fg2, i18n.T("Revoking ends this client's token. The token itself is never shown again; make a new client to get a new one."))
			},
			func(gtx layout.Context) layout.Dimensions { return t.revoke.Layout(gtx, th) },
		)
	}
	parts := []layout.Widget{
		header,
		section(th, i18n.T("Pass-through"), 1, 3, pass),
		section(th, i18n.T("Model mapping"), 2, 3, mapping),
		section(th, i18n.T("Token"), 3, 3, end),
	}
	opacity, shift := t.rise.Value(gtx)
	fade := paint.PushOpacity(gtx.Ops, opacity)
	move := op.Offset(image.Pt(int(shift+.5), 0)).Push(gtx.Ops)
	dims := t.scroll.Layout(gtx, th, th.Sp.S4, parts...)
	move.Pop()
	fade.Pop()
	return dims
}

// chooser picks what one model name of a client goes to: the client's own
// provider, or one of the routes.
type chooser struct {
	dialog kit.Dialog
	list   rowList
	cancel kit.Plaque
	client wire.Client
	key    string
	values []string
	words  []string
	notes  []string
	at     int
	focus  bool
	picked bool
}

func (c *chooser) open(gtx layout.Context, d *data, client wire.Client, key string, opener any, from *widgets.Anchor) {
	c.client, c.key = client, key
	c.values, c.words, c.notes = c.values[:0], c.words[:0], c.notes[:0]
	add := func(value, words, note string) {
		c.values, c.words, c.notes = append(c.values, value), append(c.words, words), append(c.notes, note)
	}
	if key != mapFallback {
		add(mapNative, i18n.T("Its own provider"), i18n.T("Passed on untouched, with the client's own sign-in."))
	}
	for _, r := range d.routes.items {
		add(mapRoute+r.ID, i18n.Tf("Route %s", r.Name), routeMeaning(r))
	}
	current := mapValue(client, key)
	if !slices.Contains(c.values, current) {
		add(current, mapValueWords(d, current), i18n.T("One model, named exactly."))
	}
	c.at = max(0, slices.Index(c.values, current))
	c.focus = true
	c.dialog.Open, c.dialog.Opener = true, opener
	widgets.Grow(gtx, &c.dialog, from)
	gtx.Execute(layoutAgain)
}

// Chose reports once the name and what the reader chose for it.
func (c *chooser) Chose(gtx layout.Context) (key, value string, ok bool) {
	if c.cancel.Clicked(gtx) {
		c.dialog.Dismiss(gtx)
	}
	if !c.picked {
		return "", "", false
	}
	c.picked = false
	return c.key, c.values[c.at], true
}

func (c *chooser) Layout(gtx layout.Context, env *pages.Env) {
	th := env.Th
	env.Dialog(func(gtx layout.Context) layout.Dimensions {
		c.cancel.Kind, c.cancel.Label = kit.PlaqueQuiet, i18n.T("Cancel")
		title := i18n.Tf("%s of %s go to", mapKeyWords(c.key), c.client.Name)
		if c.key == mapFallback {
			title = i18n.Tf("When that cannot answer, %s goes to", c.client.Name)
		}
		return c.dialog.Layout(gtx, th, title,
			func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = 0
				gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, len(c.values)*gtx.Dp(62))
				if c.focus && c.dialog.Open {
					c.focus = false
					c.list.Focus(c.at)
				}
				dims := c.list.Layout(gtx, th, len(c.values), c.at, 60, func(gtx layout.Context, index int, chosen bool) layout.Dimensions {
					size := gtx.Constraints.Max
					semantic.LabelOp(i18n.Tf("Choose %s", c.words[index])).Add(gtx.Ops)
					ink, quiet := rowInks(th, chosen)
					pad := gtx.Dp(th.Sp.S3)
					text := gtx
					text.Constraints = layout.Constraints{Max: image.Pt(max(0, size.X-2*pad), size.Y)}
					block, blockDims := rec(text, func(gtx layout.Context) layout.Dimensions {
						return column(gtx, 2,
							func(gtx layout.Context) layout.Dimensions { return line(gtx, th, th.T.Label, ink, c.words[index]) },
							func(gtx layout.Context) layout.Dimensions { return line(gtx, th, th.T.Caption, quiet, c.notes[index]) },
						)
					})
					at(gtx, image.Pt(pad, (size.Y-blockDims.Size.Y)/2), block)
					return layout.Dimensions{Size: size}
				})
				if index, ok := c.list.Chosen(); ok && index < len(c.values) {
					// the arrows walk the choices; a press or Return takes one
					c.at = index
					if !c.list.byKey {
						c.picked = true
						c.dialog.Open = false
					}
				}
				return dims
			},
			func(gtx layout.Context) layout.Dimensions { return c.cancel.Layout(gtx, th) },
		)
	})
}

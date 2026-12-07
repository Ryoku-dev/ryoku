package models

import (
	"fmt"
	"image"
	"net/netip"
	"net/url"
	"sort"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

// providerWork is the work pane of one provider: its switch, its key, its
// allowance and balance, what Oni sent it, and its details.
type providerWork struct {
	scroll scroller
	rise   anim.Rise
	fresh  bool

	toggle  kit.Toggle
	pending bool
	err     string

	keyAct widgets.Opener
	kura   kit.Plaque
	// bindAct binds the key Kura holds to the provider's host, and bindErr
	// is why the last press did not
	bindAct   widgets.Opener
	bindErr   string
	editAct   widgets.Opener
	removeAct widgets.Opener
	unlistAct widgets.Opener
	removing  bool

	meters           meters
	today, thisMonth widgets.Rolling
}

// changed says another provider is in the pane: it opens from its top and
// its meters grow again.
func (w *providerWork) changed() {
	w.fresh, w.err, w.meters = true, "", nil
	w.today, w.thisMonth = widgets.Rolling{}, widgets.Rolling{}
	w.scroll.top()
}

// plain strips what only the daemon writes from a provider, so a save
// sends back just what the reader may set.
func plain(p wire.Provider) wire.Provider {
	p.Limits, p.Today, p.Month = nil, wire.ProviderUse{}, wire.ProviderUse{}
	p.KeyState, p.Health, p.CoolUntil, p.Models, p.Refused = "", "", 0, 0, ""
	return p
}

// hostOf is the host a provider's address names, with its port only when
// that is not the scheme's own.
func hostOf(address string) string {
	u, err := url.Parse(address)
	if err != nil || u.Host == "" {
		return ""
	}
	host := strings.ToLower(u.Host)
	if port := u.Port(); u.Scheme == "https" && port == "443" || u.Scheme == "http" && port == "80" {
		host = strings.ToLower(u.Hostname())
	}
	return host
}

// privateAddress reports an address on this computer or a private network,
// which Oni reaches only for a provider saved to be reached there.
func privateAddress(address string) bool {
	u, err := url.Parse(address)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	return ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || netip.MustParsePrefix("100.64.0.0/10").Contains(ip)
}

func modelsWord(n int) string {
	if n == 1 {
		return i18n.T("1 model")
	}
	return i18n.Tf("%s models", count(int64(n)))
}

// limitWords says an allowance the way its provider does.
func limitWords(l wire.Limit) string {
	amount := widgets.Compact(float64(l.Limit))
	switch l.Unit + " " + l.Span {
	case "requests minute":
		return i18n.Tf("%s requests a minute", amount)
	case "requests day":
		return i18n.Tf("%s requests a day", amount)
	case "requests month":
		return i18n.Tf("%s requests a month", amount)
	case "tokens minute":
		return i18n.Tf("%s tokens a minute", amount)
	case "tokens day":
		return i18n.Tf("%s tokens a day", amount)
	case "tokens month":
		return i18n.Tf("%s tokens a month", amount)
	}
	return i18n.Tf("%s %s a %s", amount, l.Unit, l.Span)
}

func (w *providerWork) Layout(gtx layout.Context, env *pages.Env, d *data, p wire.Provider, key *keyDialog, form *providerForm) layout.Dimensions {
	th := env.Th
	if w.meters == nil {
		w.meters = meters{}
	}
	if w.fresh {
		w.fresh = false
		w.rise.Start(gtx)
	}
	if !w.pending {
		w.toggle.Value = p.Enabled
	}
	if w.keyAct.Clicked(gtx) {
		key.open(gtx, p, &w.keyAct.Clickable, w.keyAct.Anchor())
	}
	if w.kura.Clicked(gtx) {
		env.Navigate(pages.Kura, "")
	}
	if w.editAct.Clicked(gtx) {
		form.openEdit(gtx, p, &w.editAct.Clickable, w.editAct.Anchor())
	}
	if w.removeAct.Clicked(gtx) {
		w.askRemove(env, d, p)
	}
	if w.unlistAct.Clicked(gtx) {
		w.askUnlist(env, d, p)
	}

	var parts []layout.Widget
	parts = append(parts, func(gtx layout.Context) layout.Dimensions { return w.header(gtx, env, d, p) })
	type part struct {
		title string
		body  layout.Widget
	}
	var sections []part
	if !p.Keyless && p.Kind != kindLocal {
		sections = append(sections, part{i18n.T("Key"), func(gtx layout.Context) layout.Dimensions { return w.keySection(gtx, th, p) }})
	}
	if len(p.Limits) > 0 {
		sections = append(sections, part{i18n.T("Allowance"), func(gtx layout.Context) layout.Dimensions { return w.allowance(gtx, env, p) }})
	}
	sections = append(sections,
		part{i18n.T("Sent by Oni"), func(gtx layout.Context) layout.Dimensions { return w.sent(gtx, th, d, p) }},
		part{i18n.T("Details"), func(gtx layout.Context) layout.Dimensions { return w.details(gtx, th, p) }},
	)
	for index, s := range sections {
		parts = append(parts, section(th, s.title, index+1, len(sections), s.body))
	}
	opacity, shift := w.rise.Value(gtx)
	fade := paint.PushOpacity(gtx.Ops, opacity)
	move := op.Offset(image.Pt(int(shift+.5), 0)).Push(gtx.Ops)
	dims := w.scroll.Layout(gtx, th, th.Sp.S4, parts...)
	move.Pop()
	fade.Pop()
	return dims
}

func (w *providerWork) header(gtx layout.Context, env *pages.Env, d *data, p wire.Provider) layout.Dimensions {
	th := env.Th
	return column(gtx, th.Sp.S2,
		func(gtx layout.Context) layout.Dimensions {
			dims := spread(gtx, th,
				func(gtx layout.Context) layout.Dimensions {
					return column(gtx, 2,
						func(gtx layout.Context) layout.Dimensions { return line(gtx, th, th.T.Sentence, th.R.Fg, p.Name) },
						func(gtx layout.Context) layout.Dimensions { return line(gtx, th, mono(th, 11), th.R.Fg2, p.BaseURL) },
					)
				},
				func(gtx layout.Context) layout.Dimensions {
					// the label is the state the switch shows, never the opposite of it
					w.toggle.Label = i18n.T("Off")
					if w.toggle.Value {
						w.toggle.Label = i18n.T("On")
					}
					return w.toggle.Layout(gtx, th)
				},
			)
			if w.toggle.Changed() {
				w.setEnabled(env, d, p, w.toggle.Value)
			}
			return dims
		},
		func(gtx layout.Context) layout.Dimensions { return problem(gtx, th, w.err) },
		func(gtx layout.Context) layout.Dimensions {
			if p.Refused != "" {
				// Oni will not reach it, and says why in its own sentence
				return wrap(gtx, th, th.T.Detail, th.R.Stone(palette.Attention), p.Refused)
			}
			note := p.Note
			switch {
			case p.Enabled:
			case p.Kind == kindLocal && p.Note != "":
				// the Gate's own sentence, such as why it will not trust what listens at the address
			case p.Health == healthFound:
				note = i18n.T("Oni found this server running on this machine. Nothing is sent to it until it is switched on.")
			case p.Kind == kindLocal:
				note = i18n.T("Oni found no server at this address. Start it, or change the address below.")
			case needsKey(p):
				note = i18n.T("Nothing is sent to it while it is off. Saving its key turns it on.")
			case p.Keyless:
				note = i18n.T("It needs no key, and nothing is sent to it while it is off.")
			default:
				note = i18n.T("Nothing is sent to it while it is off.")
			}
			if note == "" {
				return layout.Dimensions{}
			}
			return wrap(gtx, th, th.T.Detail, th.R.Fg2, note)
		},
	)
}

func (w *providerWork) setEnabled(env *pages.Env, d *data, p wire.Provider, on bool) {
	if w.pending {
		w.toggle.Value = !on
		return
	}
	w.pending, w.err = true, ""
	put := plain(p)
	put.Enabled = on
	env.Conn.GateProviderPut(put, func(err error) {
		w.pending = false
		if err != nil {
			w.err = sentence(err)
			return
		}
		d.providers.stale = true
	})
}

func (w *providerWork) askRemove(env *pages.Env, d *data, p wire.Provider) {
	env.Confirm(pages.Confirm{
		From:   w.removeAct.Anchor(),
		Title:  i18n.Tf("Remove %s?", p.Name),
		Body:   i18n.T("Oni forgets its address and stops offering its models. Its key stays in Kura until you remove it there."),
		Action: i18n.T("Remove provider"), Danger: true,
		Do: func() {
			w.removing, w.err = true, ""
			env.Conn.GateProviderRemove(p.ID, func(err error) {
				w.removing = false
				if err != nil {
					w.err = sentence(err)
					return
				}
				d.providers.stale = true
			})
		},
	})
}

// askUnlist asks before a llama.cpp server leaves the list.
func (w *providerWork) askUnlist(env *pages.Env, d *data, p wire.Provider) {
	env.Confirm(pages.Confirm{
		From:   w.unlistAct.Anchor(),
		Title:  i18n.Tf("Remove %s?", p.Name),
		Body:   i18n.T("Oni stops looking for a server at this address and forgets its model settings. The server itself is not touched."),
		Action: i18n.T("Remove server"), Danger: true,
		Do: func() {
			w.removing, w.err = true, ""
			conn.Call(env.Conn, wire.OpGateLocalRemove, wire.IDArgs{ID: p.ID}, func(_ wire.Empty, err error) {
				w.removing = false
				if err != nil {
					w.err = sentence(err)
					return
				}
				d.providers.stale = true
			})
		},
	})
}

func (w *providerWork) keySection(gtx layout.Context, th *theme.Theme, p wire.Provider) layout.Dimensions {
	words := i18n.T("Kura holds this provider's key.")
	w.keyAct.Kind, w.keyAct.Label = kit.PlaqueTonal, i18n.T("Replace key")
	switch p.KeyState {
	case keyLocked:
		words = i18n.T("Kura holds this provider's key, and Kura is locked.")
	case keyMissing:
		words = i18n.T("Oni has no key for this provider, so it cannot answer.")
		w.keyAct.Kind, w.keyAct.Label = kit.PlaqueGold, i18n.T("Add key")
	case keyUnbound:
		words = i18n.Tf("Kura holds %s, but it is not bound to %s, so the Gate may not send it there and this provider cannot answer.", itemName(p), hostOf(p.BaseURL))
	}
	w.keyAct.Icon, w.keyAct.Small = iconKey, true
	where := itemName(p)
	if host := hostOf(p.BaseURL); host != "" && p.KeyState != keyUnbound {
		where = i18n.Tf("%s, used only at %s", itemName(p), host)
	}
	bind := func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} }
	if p.KeyState == keyUnbound {
		w.bindAct.Kind, w.bindAct.Small, w.bindAct.Icon, w.bindAct.Label = kit.PlaqueGold, true, iconKey, bindOffer(itemName(p), p.BaseURL)
		bind = func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Point{}
			return w.bindAct.Layout(gtx, th)
		}
	}
	return column(gtx, th.Sp.S3,
		func(gtx layout.Context) layout.Dimensions {
			return spread(gtx, th,
				func(gtx layout.Context) layout.Dimensions {
					return column(gtx, th.Sp.S1,
						func(gtx layout.Context) layout.Dimensions { return wrap(gtx, th, th.T.Body, th.R.Fg, words) },
						func(gtx layout.Context) layout.Dimensions { return wrap(gtx, th, mono(th, 11), th.R.Fg2, where) },
					)
				},
				func(gtx layout.Context) layout.Dimensions { return w.keyAct.Layout(gtx, th) },
			)
		},
		bind,
		func(gtx layout.Context) layout.Dimensions { return problem(gtx, th, w.bindErr) },
		func(gtx layout.Context) layout.Dimensions {
			w.kura.Kind, w.kura.Small, w.kura.Icon, w.kura.Label = kit.PlaqueQuiet, true, iconLock, i18n.T("Open Kura")
			return spread(gtx, th,
				func(gtx layout.Context) layout.Dimensions {
					return wrap(gtx, th, th.T.Detail, th.R.Fg2, i18n.T("Kura keeps the key; the Gate is told only the item's name."))
				},
				func(gtx layout.Context) layout.Dimensions { return w.kura.Layout(gtx, th) },
			)
		},
	)
}

// measure is one measured line of a provider: what it measures, the figure
// at its end, a quiet meter when there is a share to show, and a caption.
func (w *providerWork) measure(gtx layout.Context, th *theme.Theme, key, words, figure, caption string, share float64, metered bool) layout.Dimensions {
	dims := column(gtx, th.Sp.S2,
		func(gtx layout.Context) layout.Dimensions {
			return spread(gtx, th,
				func(gtx layout.Context) layout.Dimensions { return wrap(gtx, th, th.T.Body, th.R.Fg, words) },
				func(gtx layout.Context) layout.Dimensions { return line(gtx, th, mono(th, 12), th.R.Fg, figure) },
			)
		},
		func(gtx layout.Context) layout.Dimensions {
			if !metered {
				return layout.Dimensions{}
			}
			return w.meters.at(key).Layout(gtx, th, share)
		},
		func(gtx layout.Context) layout.Dimensions {
			if caption == "" {
				return layout.Dimensions{}
			}
			return wrap(gtx, th, th.T.Caption, th.R.Fg2, caption)
		},
	)
	named(gtx, image.Rectangle{Max: dims.Size}, words, strings.TrimSpace(figure+" "+caption))
	return dims
}

func (w *providerWork) allowance(gtx layout.Context, env *pages.Env, p wire.Provider) layout.Dimensions {
	th, now := env.Th, env.Now()
	rows := make([]layout.Widget, 0, len(p.Limits)+1)
	unreported := false
	for _, l := range p.Limits {
		reported := l.Remaining != nil && l.Limit > 0
		unreported = unreported || !reported
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			caption, figure, share := "", "", 0.0
			if reported {
				figure = i18n.Tf("%s left", widgets.Compact(float64(*l.Remaining)))
				share = float64(l.Limit-*l.Remaining) / float64(l.Limit)
				caption = i18n.T("As the provider last reported it.")
				if l.Reset > 0 {
					caption = i18n.Tf("As the provider last reported it. It starts again at %s.", clock(l.Reset, now))
				}
			}
			return w.measure(gtx, th, fmt.Sprintf("limit %s %s", l.Span, l.Unit), limitWords(l), figure, caption, share, reported)
		})
	}
	if unreported {
		// said once for every limit the provider has only published
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			return wrap(gtx, th, th.T.Caption, th.R.Fg2, i18n.T("A limit with no meter is the provider's published one. It has not said how much of it is left."))
		})
	}
	return column(gtx, th.Sp.S3, rows...)
}

// sent is what Oni sent this provider today and this month, each beside
// its share of everything Oni sent in that time.
func (w *providerWork) sent(gtx layout.Context, th *theme.Theme, d *data, p wire.Provider) layout.Dimensions {
	if p.Month.Requests == 0 && p.Today.Requests == 0 {
		return wrap(gtx, th, th.T.Body, th.R.Fg2, i18n.T("Oni has sent it nothing this month."))
	}
	var allToday, allMonth int64
	for _, other := range d.providers.items {
		allToday += other.Today.Requests
		allMonth += other.Month.Requests
	}
	cell := func(key, label string, use wire.ProviderUse, all int64, rolling *widgets.Rolling, of func(percent string) string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			share := 0.0
			if all > 0 {
				share = float64(use.Requests) / float64(all)
			}
			rolling.Value, rolling.Style = float64(use.Requests), mono(th, 21)
			dims := column(gtx, th.Sp.S2,
				func(gtx layout.Context) layout.Dimensions { return caps(gtx, th, th.R.Fg2, label) },
				func(gtx layout.Context) layout.Dimensions {
					return spread(gtx, th,
						func(gtx layout.Context) layout.Dimensions { return rolling.Layout(gtx, th) },
						func(gtx layout.Context) layout.Dimensions {
							return line(gtx, th, mono(th, 11), th.R.Fg2, i18n.Tf("%s tokens", widgets.Compact(float64(use.Tokens))))
						},
					)
				},
				func(gtx layout.Context) layout.Dimensions { return w.meters.at(key).Layout(gtx, th, share) },
				func(gtx layout.Context) layout.Dimensions {
					return wrap(gtx, th, th.T.Caption, th.R.Fg2, of(widgets.Compact(share*100)))
				},
			)
			named(gtx, image.Rectangle{Max: dims.Size}, label, i18n.Tf("%s requests, %s tokens", count(use.Requests), widgets.Compact(float64(use.Tokens))))
			return dims
		}
	}
	today := cell("today", i18n.T("Requests today"), p.Today, allToday, &w.today,
		func(percent string) string { return i18n.Tf("%s%% of what Oni sent today", percent) })
	month := cell("month", i18n.T("Requests this month"), p.Month, allMonth, &w.thisMonth,
		func(percent string) string { return i18n.Tf("%s%% of what Oni sent this month", percent) })
	if gtx.Constraints.Max.X < gtx.Dp(360) {
		return column(gtx, th.Sp.S4, today, month)
	}
	gap := gtx.Dp(th.Sp.S4)
	half := (gtx.Constraints.Max.X - gap) / 2
	left := gtx
	left.Constraints = layout.Constraints{Min: image.Pt(half, 0), Max: image.Pt(half, gtx.Constraints.Max.Y)}
	a := today(left)
	b := offsetBy(left, image.Pt(half+gap, 0), month)
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, max(a.Size.Y, b.Size.Y))}
}

func (w *providerWork) details(gtx layout.Context, th *theme.Theme, p wire.Provider) layout.Dimensions {
	sends := i18n.T("No key")
	switch {
	case p.Auth == "bearer":
		sends = i18n.T("Authorization: Bearer")
	case strings.HasPrefix(p.Auth, "header:"):
		sends = i18n.Tf("The %s header", strings.TrimPrefix(p.Auth, "header:"))
	case p.Auth == "cloudflare":
		sends = i18n.T("Cloudflare account and token")
	}
	tier := map[string]string{
		"free": i18n.T("Free"), "credits": i18n.T("Credits"), "paid": i18n.T("Paid"), "local": i18n.T("On this machine"),
	}[p.Tier]
	if tier == "" {
		tier = p.Tier
	}
	facts := []widgets.Fact{
		{Label: i18n.T("Speaks"), Value: protocolName(p.Protocol)},
		{Label: i18n.T("Tier"), Value: tier},
		{Label: i18n.T("Models"), Value: count(int64(p.Models)), Mono: true},
		{Label: i18n.T("Key goes as"), Value: sends},
	}
	if len(p.ExtraHeaders) > 0 {
		names := make([]string, 0, len(p.ExtraHeaders))
		for name := range p.ExtraHeaders {
			names = append(names, name)
		}
		sort.Strings(names)
		facts = append(facts, widgets.Fact{Label: i18n.T("Also sends"), Value: strings.Join(names, ", "), Mono: true})
	}
	return column(gtx, th.Sp.S3,
		widgets.Facts(th, facts),
		func(gtx layout.Context) layout.Dimensions {
			if p.Tier != "paid" {
				return layout.Dimensions{}
			}
			return wrap(gtx, th, th.T.Caption, th.R.Fg2, i18n.T("Oni uses a paid model only when a route or a client names it."))
		},
		func(gtx layout.Context) layout.Dimensions {
			switch p.Kind {
			case kindCustom:
				w.editAct.Kind, w.editAct.Small, w.editAct.Icon, w.editAct.Label = kit.PlaqueTonal, true, iconEdit, i18n.T("Edit provider")
				w.removeAct.Kind, w.removeAct.Small, w.removeAct.Icon, w.removeAct.Label, w.removeAct.Busy = kit.PlaqueDangerLine, true, iconDelete, i18n.T("Remove provider"), w.removing
				return layout.Flex{Spacing: layout.SpaceEnd, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return w.editAct.Layout(gtx, th) }),
					layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return w.removeAct.Layout(gtx, th) }),
				)
			case kindLocal:
				w.editAct.Kind, w.editAct.Small, w.editAct.Icon, w.editAct.Label = kit.PlaqueTonal, true, iconEdit, i18n.T("Change address")
				w.unlistAct.Kind, w.unlistAct.Small, w.unlistAct.Icon, w.unlistAct.Label, w.unlistAct.Busy = kit.PlaqueDangerLine, true, iconDelete, i18n.T("Remove from the list"), w.removing
				return layout.Flex{Spacing: layout.SpaceEnd, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return w.editAct.Layout(gtx, th) }),
					layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return w.unlistAct.Layout(gtx, th) }),
				)
			}
			return layout.Dimensions{}
		},
	)
}

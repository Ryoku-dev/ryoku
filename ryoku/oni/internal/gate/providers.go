package gate

import (
	"context"
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"ryoku/oni/internal/gate/catalog"
	"ryoku/oni/internal/gate/local"
	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/gate/route"
	"ryoku/oni/wire"
)

// keyName is the shape of a Kura key item's name.
var keyName = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,63}$`)

// Kinds of provider on the wire.
const (
	kindBuiltin = "builtin"
	kindCustom  = "custom"
	kindLocal   = "local"
)

// authHeaderPrefix spells a custom provider that takes its key in a named
// header, as "header:X-Api-Key".
const authHeaderPrefix = catalog.AuthHeader + ":"

// Providers are every provider with its key, health, allowance and use. It
// starts reading the accounts that are due in the background and never
// waits for them.
func (g *Gate) Providers(ctx context.Context) []wire.Provider {
	g.background(func(bg context.Context) { _ = g.router.RefreshBalances(bg, "") })
	views := g.router.Providers(ctx)
	out := make([]wire.Provider, 0, len(views))
	for _, v := range views {
		out = append(out, g.wireProvider(v))
	}
	return out
}

func (g *Gate) wireProvider(v route.ProviderView) wire.Provider {
	p := wire.Provider{
		ID: v.ID, Name: v.Name, Kind: kindBuiltin, Tier: v.Tier, BaseURL: v.BaseURL, Protocol: string(v.Protocol),
		Auth: catalog.AuthNone, KeyState: string(v.KeyState), Note: v.Note, SignupURL: v.Signup,
		Enabled: v.Enabled, Keyless: v.Keyless, Models: v.Models,
	}
	switch {
	case v.Local:
		p.Kind = kindLocal
	case v.Custom:
		p.Kind = kindCustom
	}
	if def, ok := g.table().Find(v.ID); ok {
		p.Auth = def.Auth
		if def.Auth == catalog.AuthHeader {
			p.Auth = authHeaderPrefix + def.AuthHeader
		}
		p.ExtraHeaders = maps.Clone(def.ExtraHeaders)
		p.AllowPrivate = def.Custom && def.AllowPrivate
	}
	p.Refused = v.Refused
	if !v.Keyless && !v.Local && (v.Enabled || g.namedKey(v.ID)) {
		p.Key = g.keyItem(v.ID)
	}
	if v.CooldownUntil != nil {
		p.CoolUntil = v.CooldownUntil.UnixMilli()
	}
	p.Health = health(v)
	if v.Limits != nil {
		for _, w := range v.Limits.Windows {
			limit := wire.Limit{Span: w.Span, Unit: w.Unit, Limit: w.Limit, Remaining: w.Remaining, Source: w.Source}
			if w.Reset != nil {
				limit.Reset = w.Reset.UnixMilli()
			}
			p.Limits = append(p.Limits, limit)
		}
		p.Today = wire.ProviderUse{Requests: v.Limits.Today.Requests, Tokens: v.Limits.Today.Tokens}
		p.Month = wire.ProviderUse{Requests: v.Limits.Month.Requests, Tokens: v.Limits.Month.Tokens}
	}
	if c := v.Credits; c != nil {
		p.Credits = &wire.Credits{Limit: c.Limit, Remaining: c.Remaining, Used: c.Used, Currency: c.Currency, FreeTier: c.FreeTier, Seen: c.Seen.UnixMilli()}
	}
	return p
}

// health is one word for whether a provider can answer now.
func health(v route.ProviderView) string {
	switch {
	case !v.Enabled && v.Local && v.Running:
		// a server answers on the port, and waits for the user to choose it
		return "found"
	case !v.Enabled:
		return "off"
	case v.Local && !v.Running:
		return "stopped"
	case v.KeyState == catalog.KeyLocked:
		return "locked"
	case v.KeyState == catalog.KeyMissing:
		return "no key"
	case v.CooldownUntil != nil:
		return "resting"
	}
	return "ok"
}

// PutProvider saves a provider: a new custom one when its id is empty,
// otherwise the user's settings of one that exists. A built-in provider
// takes only its switch and key item; a local one also its address.
func (g *Gate) PutProvider(ctx context.Context, in wire.Provider) (wire.Provider, error) {
	key := strings.TrimSpace(in.Key)
	if key != "" && !keyName.MatchString(key) {
		return wire.Provider{}, invalid(fmt.Sprintf("%q cannot name a Kura key: use capitals, digits and underscores, starting with a capital.", key))
	}
	g.mu.Lock()
	id := strings.ToLower(strings.TrimSpace(in.ID))
	custom := slices.Clone(g.cfg.Custom)
	localAddresses := maps.Clone(g.cfg.Local)
	switch {
	case id == "":
		p, err := customProvider(in, catalog.Provider{})
		if err != nil {
			g.mu.Unlock()
			return wire.Provider{}, err
		}
		p.ID = g.freeIDLocked(in.Name)
		custom = append(custom, p)
		id = p.ID
	case slices.ContainsFunc(custom, func(p catalog.Provider) bool { return p.ID == id }):
		i := slices.IndexFunc(custom, func(p catalog.Provider) bool { return p.ID == id })
		p, err := customProvider(in, custom[i])
		if err != nil {
			g.mu.Unlock()
			return wire.Provider{}, err
		}
		custom[i] = p
	case slices.Contains(local.IDs, id):
		if address := strings.TrimRight(strings.TrimSpace(in.BaseURL), "/"); address != "" {
			if err := checkAddress(address, id); err != nil {
				g.mu.Unlock()
				return wire.Provider{}, err
			}
			if localAddresses == nil {
				localAddresses = map[string]string{}
			}
			localAddresses[id] = address
		}
	default:
		if _, ok := g.tbl.Find(id); !ok {
			g.mu.Unlock()
			return wire.Provider{}, notFound(fmt.Sprintf("Oni has no provider %s.", id))
		}
	}
	table, err := catalog.Merge(custom)
	if err != nil {
		g.mu.Unlock()
		return wire.Provider{}, invalid(err.Error())
	}
	// a key saved for a provider turns it on: naming the key is choosing
	// the provider; a custom provider is on when it is made
	keyed := !slices.Contains(local.IDs, id)
	if p, ok := table.Find(id); ok && p.Keyless {
		keyed = false
	}
	setting := g.cfg.Providers[id]
	// the key the app was shown: the named one, or for a provider that is
	// on, the default name; sending it back is no new key
	shown := setting.Key
	if shown == "" && g.enabledLocked(id) {
		shown = defaultKeyItem(id)
	}
	newKey := keyed && key != "" && key != shown
	on := in.Enabled || newKey || strings.TrimSpace(in.ID) == ""
	setting.Enabled = &on
	if keyed && key != "" {
		setting.Key = key
	}
	if g.cfg.Providers == nil {
		g.cfg.Providers = map[string]providerSetting{}
	}
	g.cfg.Providers[id] = setting
	g.cfg.Custom, g.cfg.Local, g.tbl = custom, localAddresses, table
	err = g.saveLocked()
	g.mu.Unlock()
	if err != nil {
		return wire.Provider{}, err
	}
	g.router.SetCatalog(table)
	if newKey {
		// a key put or replaced belongs to an account whose rests and
		// balance are not the old key's
		_ = g.ledger.ClearCooldowns(id)
		_ = g.ledger.ClearCredits(id)
	}
	return g.findProvider(ctx, id)
}

// RemoveProvider removes a custom provider, or forgets the user's settings
// of a built-in or local one.
func (g *Gate) RemoveProvider(id string) error {
	id = strings.ToLower(strings.TrimSpace(id))
	g.mu.Lock()
	custom := slices.DeleteFunc(slices.Clone(g.cfg.Custom), func(p catalog.Provider) bool { return p.ID == id })
	_, builtin := g.tbl.Find(id)
	if len(custom) == len(g.cfg.Custom) && !builtin && !slices.Contains(local.IDs, id) {
		g.mu.Unlock()
		return notFound(fmt.Sprintf("Oni has no provider %s.", id))
	}
	table, err := catalog.Merge(custom)
	if err != nil {
		g.mu.Unlock()
		return invalid(err.Error())
	}
	if len(custom) < len(g.cfg.Custom) {
		// the models of a provider that is gone cannot stay favourites
		g.cfg.Favourites = slices.DeleteFunc(g.cfg.Favourites, func(f string) bool { return strings.HasPrefix(f, id+"/") })
	}
	delete(g.cfg.Providers, id)
	delete(g.cfg.Local, id)
	g.cfg.Custom, g.tbl = custom, table
	err = g.saveLocked()
	g.mu.Unlock()
	g.router.SetCatalog(table)
	return err
}

func (g *Gate) findProvider(ctx context.Context, id string) (wire.Provider, error) {
	for _, v := range g.router.Providers(ctx) {
		if v.ID == id {
			return g.wireProvider(v), nil
		}
	}
	return wire.Provider{}, notFound(fmt.Sprintf("Oni has no provider %s.", id))
}

// customProvider is a custom provider from what the user sent, over what
// it had.
func customProvider(in wire.Provider, had catalog.Provider) (catalog.Provider, error) {
	p := had
	p.Name = strings.TrimSpace(in.Name)
	p.BaseURL = strings.TrimRight(strings.TrimSpace(in.BaseURL), "/")
	p.Protocol = proto.Kind(strings.TrimSpace(in.Protocol))
	p.Tier = strings.TrimSpace(in.Tier)
	p.ExtraHeaders = maps.Clone(in.ExtraHeaders)
	p.AllowPrivate = in.AllowPrivate
	p.AuthHeader = ""
	auth := strings.TrimSpace(in.Auth)
	if name, ok := strings.CutPrefix(auth, authHeaderPrefix); ok {
		auth, p.AuthHeader = catalog.AuthHeader, strings.TrimSpace(name)
	}
	p.Auth, p.Keyless = auth, auth == catalog.AuthNone
	if p.Name == "" {
		return catalog.Provider{}, invalid("A provider needs a name.")
	}
	if p.BaseURL == "" {
		return catalog.Provider{}, invalid(fmt.Sprintf("The provider %s needs the address of its API.", p.Name))
	}
	return p, nil
}

// freeIDLocked is an id made from a name that no provider has yet.
func (g *Gate) freeIDLocked(name string) string {
	base := strings.Trim(strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '.', r == '_':
			return r
		case r >= 'A' && r <= 'Z':
			return r + ('a' - 'A')
		}
		return '-'
	}, strings.TrimSpace(name)), "-._")
	if base == "" {
		base = "custom"
	}
	if len(base) > 40 {
		base = base[:40]
	}
	id := base
	for n := 2; ; n++ {
		_, taken := g.tbl.Find(id)
		if !taken && !slices.Contains(local.IDs, id) {
			return id
		}
		id = fmt.Sprintf("%s-%d", base, n)
	}
}

// checkAddress refuses a local server address that is not http on this
// computer or the local network.
func checkAddress(address, id string) error {
	u, err := url.Parse(address)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return invalid(fmt.Sprintf("The address of %s must be an http address with a host.", id))
	}
	return nil
}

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
	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/gate/route"
	"ryoku/oni/wire"
)

// keyName is the shape of a Kura key item's name.
var keyName = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,63}$`)

// authHeaderPrefix spells a custom provider that takes its key in a named
// header, as "header:X-Api-Key".
const authHeaderPrefix = catalog.AuthHeader + ":"

// Providers are every provider with its key, health, allowance and use:
// the local servers first, then the ones the person added.
func (g *Gate) Providers(ctx context.Context) []wire.Provider {
	views := g.router.Providers(ctx)
	out := make([]wire.Provider, 0, len(views))
	for _, v := range views {
		out = append(out, g.wireProvider(v))
	}
	return out
}

func (g *Gate) wireProvider(v route.ProviderView) wire.Provider {
	p := wire.Provider{
		ID: v.ID, Name: v.Name, Kind: wire.ProviderCustom, Tier: v.Tier, BaseURL: v.BaseURL, Protocol: string(v.Protocol),
		Auth: catalog.AuthNone, KeyState: string(v.KeyState), Note: v.Note, Automatic: v.Automatic,
		Enabled: v.Enabled, Keyless: v.Keyless, Models: v.Models,
	}
	if v.Local {
		p.Kind = wire.ProviderLocal
		p.Settings = wireSettings(g.localSettings(v.ID))
	}
	if def, ok := g.table().Find(v.ID); ok {
		p.Auth = def.Auth
		if def.Auth == catalog.AuthHeader {
			p.Auth = authHeaderPrefix + def.AuthHeader
		}
		p.ExtraHeaders = maps.Clone(def.ExtraHeaders)
		p.AllowPrivate = def.AllowPrivate
		p.Settings = wireSettings(def.Settings)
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
	return p
}

func wireSettings(in map[string]catalog.ModelSetting) map[string]wire.ModelSetting {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]wire.ModelSetting, len(in))
	for id, s := range in {
		out[id] = wire.ModelSetting{Class: s.Class, Tools: s.Tools}
	}
	return out
}

// localSettings are the person's model settings of a local server.
func (g *Gate) localSettings(id string) map[string]catalog.ModelSetting {
	g.mu.Lock()
	defer g.mu.Unlock()
	if i := g.localIndexLocked(id); i >= 0 {
		return maps.Clone(g.cfg.LocalServers[i].Settings)
	}
	return nil
}

// localIndexLocked is the place of a local server in the list, -1 for none.
// The caller holds g.mu.
func (g *Gate) localIndexLocked(id string) int {
	return slices.IndexFunc(g.cfg.LocalServers, func(s localServer) bool { return s.ID == id })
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
	case v.KeyState == catalog.KeyUnbound:
		return "unbound"
	case v.CooldownUntil != nil:
		return "resting"
	}
	return "ok"
}

// PutProvider saves a provider: a new custom one when its id is empty,
// otherwise the person's settings of one that exists. A local server takes
// its switch and, when given, a new address.
func (g *Gate) PutProvider(ctx context.Context, in wire.Provider) (wire.Provider, error) {
	key := strings.TrimSpace(in.Key)
	if key != "" && !keyName.MatchString(key) {
		return wire.Provider{}, invalid(fmt.Sprintf("%q cannot name a Kura key: use capitals, digits and underscores, starting with a capital.", key))
	}
	g.mu.Lock()
	id := strings.ToLower(strings.TrimSpace(in.ID))
	custom := slices.Clone(g.cfg.Custom)
	servers := slices.Clone(g.cfg.LocalServers)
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
	case g.localIndexLocked(id) >= 0:
		if address := strings.TrimRight(strings.TrimSpace(in.BaseURL), "/"); address != "" {
			if err := checkAddress(address, id); err != nil {
				g.mu.Unlock()
				return wire.Provider{}, err
			}
			servers[g.localIndexLocked(id)].Address = address
		}
	default:
		g.mu.Unlock()
		return wire.Provider{}, notFound(fmt.Sprintf("Oni has no provider %s.", id))
	}
	table, err := catalog.Build(custom)
	if err != nil {
		g.mu.Unlock()
		return wire.Provider{}, invalid(err.Error())
	}
	// a key saved for a provider turns it on: naming the key is choosing
	// the provider; a custom provider is on when it is made
	keyed := !catalog.LocalID(id)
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
	g.cfg.Custom, g.cfg.LocalServers, g.tbl = custom, servers, table
	err = g.saveLocked()
	g.mu.Unlock()
	if err != nil {
		return wire.Provider{}, err
	}
	g.router.SetCatalog(table)
	if newKey {
		// a key put or replaced belongs to an account whose rests are not
		// the old key's
		_ = g.ledger.ClearCooldowns(id)
	}
	return g.findProvider(ctx, id)
}

// RemoveProvider removes a provider the person added, or forgets the switch
// of a local server, which stays listed.
func (g *Gate) RemoveProvider(id string) error {
	id = strings.ToLower(strings.TrimSpace(id))
	g.mu.Lock()
	custom := slices.DeleteFunc(slices.Clone(g.cfg.Custom), func(p catalog.Provider) bool { return p.ID == id })
	if len(custom) == len(g.cfg.Custom) && g.localIndexLocked(id) < 0 {
		g.mu.Unlock()
		return notFound(fmt.Sprintf("Oni has no provider %s.", id))
	}
	table, err := catalog.Build(custom)
	if err != nil {
		g.mu.Unlock()
		return invalid(err.Error())
	}
	if len(custom) < len(g.cfg.Custom) {
		// the models of a provider that is gone cannot stay favourites
		g.cfg.Favourites = slices.DeleteFunc(g.cfg.Favourites, func(f string) bool { return strings.HasPrefix(f, id+"/") })
	}
	delete(g.cfg.Providers, id)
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

// customProvider is a custom provider from what the person sent, over
// what it had; the model settings it had stay, gate.model.set changes them.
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
		if !taken && !catalog.LocalID(id) {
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

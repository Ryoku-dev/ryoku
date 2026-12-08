package gate

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"ryoku/oni/internal/gate/catalog"
	"ryoku/oni/internal/gate/local"
	"ryoku/oni/internal/gate/route"
	"ryoku/oni/internal/settings"
	"ryoku/oni/wire"
)

// Defaults of a Gate nobody configured.
const (
	defaultPort   = 4102
	defaultSticky = 30
	maxSticky     = 24 * 60
)

// config is gate.json. Durable client tokens are kept only as hashes.
type config struct {
	Port          int    `json:"port"`
	Savers        string `json:"savers"`
	StickyMinutes int    `json:"stickyMinutes"`
	// Providers are the person's switch and key item for the providers they
	// added and the local servers, by id.
	Providers map[string]providerSetting `json:"providers,omitempty"`
	// Custom are the providers the person added.
	Custom []catalog.Provider `json:"custom,omitempty"`
	// LocalServers are the llama.cpp servers the person listed, in routing
	// order; null is the defaults, an empty list none.
	LocalServers []localServer `json:"localServers"`
	// LegacyLocal is the older {"llamacpp": address} map, read once into
	// LocalServers and never written.
	LegacyLocal map[string]string `json:"local,omitempty"`
	Routes      []routeRecord     `json:"routes,omitempty"`
	Favourites  []string          `json:"favourites,omitempty"`
	Clients     []clientRecord    `json:"clients,omitempty"`
	// Logins are the harness sign-ins the person added as providers.
	Logins []loginRecord `json:"logins,omitempty"`
	// Decider is the optional decision model that refines the rules.
	Decider deciderConfig `json:"decider"`
}

// providerSetting is what the person chose for one provider.
type providerSetting struct {
	// Enabled is the person's switch. With no choice made a local server is
	// off, so switching the Gate on sends nothing to a program the person
	// did not choose; a custom provider, made by the person, is on.
	Enabled *bool `json:"enabled,omitempty"`
	// Key is the Kura item holding the provider's key, once the person
	// named one.
	Key string `json:"key,omitempty"`
}

// localServer is one llama.cpp server the person listed.
type localServer struct {
	ID      string `json:"id"`
	Address string `json:"address"`
	// Settings are the person's choices for its models, by model id.
	Settings map[string]catalog.ModelSetting `json:"settings,omitempty"`
}

// routeRecord is a route the user made, or a built-in one whose targets
// the user set.
type routeRecord struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	LocalOnly bool     `json:"localOnly,omitempty"`
	Targets   []string `json:"targets,omitempty"`
}

// clientRecord is a durable client.
type clientRecord struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Harness     string            `json:"harness,omitempty"`
	TokenHash   string            `json:"tokenHash"`
	Passthrough bool              `json:"passthrough,omitempty"`
	Mapping     map[string]string `json:"mapping,omitempty"`
	Created     int64             `json:"created"`
	LastUsed    int64             `json:"lastUsed,omitempty"`
}

func defaultConfig() config {
	return config{Port: defaultPort, Savers: wire.SaversOff, StickyMinutes: defaultSticky}
}

// loadConfig reads gate.json; a missing file is the defaults. A file an
// older Oni wrote is brought up to date: its local addresses become the
// server list, and the settings it kept for built-in providers, which no
// longer exist, are dropped.
func loadConfig(path string) (config, error) {
	cfg := defaultConfig()
	if err := settings.ReadFile(path, &cfg); err != nil && !errors.Is(err, os.ErrNotExist) {
		return config{}, err
	}
	if cfg.LocalServers == nil {
		cfg.LocalServers = defaultServers()
		if address := strings.TrimSpace(cfg.LegacyLocal[catalog.LlamaCpp]); address != "" {
			cfg.LocalServers[0].Address = address
		}
	}
	cfg.LegacyLocal = nil
	for id := range cfg.Providers {
		login := slices.ContainsFunc(cfg.Logins, func(r loginRecord) bool { return r.ID == id })
		if !catalog.LocalID(id) && !login && !slices.ContainsFunc(cfg.Custom, func(p catalog.Provider) bool { return strings.EqualFold(p.ID, id) }) {
			delete(cfg.Providers, id)
		}
	}
	if err := cfg.check(); err != nil {
		return config{}, fmt.Errorf("%s: %w", path, err)
	}
	return cfg, nil
}

// defaultServers are the local servers listed until the person changes the
// list.
func defaultServers() []localServer {
	var servers []localServer
	for _, a := range local.Defaults() {
		servers = append(servers, localServer{ID: a.ID, Address: a.URL})
	}
	return servers
}

// check refuses a config the Gate cannot run with.
func (c *config) check() error {
	if c.Port < 1024 || c.Port > 65535 {
		return fmt.Errorf("The port %d is not one the Gate can use: choose one from 1024 to 65535.", c.Port)
	}
	if !saverLevel(c.Savers) {
		return fmt.Errorf("The level %q for the token savers is not off, safe or strong.", c.Savers)
	}
	if c.StickyMinutes < 0 || c.StickyMinutes > maxSticky {
		return fmt.Errorf("A conversation can keep its model for 0 to %d minutes, not %d.", maxSticky, c.StickyMinutes)
	}
	for _, r := range c.Routes {
		if !routeID.MatchString(r.ID) {
			return fmt.Errorf("%q cannot be a route id.", r.ID)
		}
	}
	logins := map[string]bool{}
	for _, r := range c.Logins {
		if _, ok := findLoginKind(r.ID); !ok || logins[r.ID] {
			return fmt.Errorf("%q cannot be a sign-in: use %s or %s, once each.", r.ID, wire.LoginCodex, wire.LoginClaude)
		}
		logins[r.ID] = true
		if err := catalog.CheckSettings(r.ID, r.Settings); err != nil {
			return err
		}
	}
	seen := map[string]bool{}
	for _, s := range c.LocalServers {
		if !catalog.LocalID(s.ID) || seen[s.ID] {
			return fmt.Errorf("%q cannot be the id of a local server: use llamacpp or llamacpp-<name>, once each.", s.ID)
		}
		seen[s.ID] = true
		if err := checkAddress(s.Address, s.ID); err != nil {
			return err
		}
		if err := catalog.CheckSettings(s.ID, s.Settings); err != nil {
			return err
		}
	}
	return c.Decider.check()
}

func saverLevel(level string) bool {
	return level == wire.SaversOff || level == wire.SaversSafe || level == wire.SaversStrong
}

// saveLocked writes gate.json. The caller holds g.mu.
func (g *Gate) saveLocked() error {
	return settings.WriteFile(g.opts.ConfigPath, g.cfg)
}

// builtinRoutes are the routes that always exist. With no targets each
// uses the router's automatic order in its mode: auto decides the class
// each turn needs, fast asks for a light model, smart for a strong one,
// local keeps the person's server order.
var builtinRoutes = []routeRecord{
	{ID: "auto", Name: "Auto"},
	{ID: "fast", Name: "Fast"},
	{ID: "smart", Name: "Smart"},
	{ID: "local", Name: "Local", LocalOnly: true},
}

func builtinRoute(id string) bool {
	return slices.ContainsFunc(builtinRoutes, func(r routeRecord) bool { return r.ID == id })
}

// routesLocked are every route, built-in ones first with the user's
// targets applied. The caller holds g.mu.
func (g *Gate) routesLocked() []wire.Route {
	routes := make([]wire.Route, 0, len(builtinRoutes)+len(g.cfg.Routes))
	for _, b := range builtinRoutes {
		r := wire.Route{ID: b.ID, Name: b.Name, Builtin: true, LocalOnly: b.LocalOnly, Targets: []string{}}
		if i := slices.IndexFunc(g.cfg.Routes, func(u routeRecord) bool { return u.ID == b.ID }); i >= 0 {
			if name := strings.TrimSpace(g.cfg.Routes[i].Name); name != "" {
				r.Name = name
			}
			r.Targets = append(r.Targets, g.cfg.Routes[i].Targets...)
		}
		routes = append(routes, r)
	}
	for _, u := range g.cfg.Routes {
		if builtinRoute(u.ID) {
			continue
		}
		routes = append(routes, wire.Route{ID: u.ID, Name: u.Name, LocalOnly: u.LocalOnly, Targets: append([]string{}, u.Targets...)})
	}
	return routes
}

// routePlan is the plan of one route; ok is false when no route has the id.
// The caller holds g.mu.
func (g *Gate) routePlanLocked(id string) (route.Plan, bool) {
	for _, r := range g.routesLocked() {
		if r.ID != id {
			continue
		}
		plan := route.Plan{Candidates: r.Targets, LocalOnly: r.LocalOnly, Route: r.ID}
		switch r.ID {
		case "fast":
			plan.Mode = route.Fast
		case "smart":
			plan.Mode = route.Smart
		case "local":
			plan.Mode = route.Local
		}
		return plan, true
	}
	return route.Plan{}, false
}

// keyItem is the Kura item holding a provider's key: the user's choice, or
// the provider's id in capitals followed by _API_KEY.
func (g *Gate) keyItem(providerID string) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.keyItemLocked(providerID)
}

func (g *Gate) keyItemLocked(providerID string) string {
	if item := g.cfg.Providers[providerID].Key; item != "" {
		return item
	}
	return defaultKeyItem(providerID)
}

func defaultKeyItem(providerID string) string {
	return strings.ToUpper(strings.NewReplacer("-", "_", ".", "_").Replace(providerID)) + "_API_KEY"
}

// disabled says a provider is off: the person switched it off, or it is a
// local server they never switched on.
func (g *Gate) disabled(providerID string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return !g.enabledLocked(providerID)
}

func (g *Gate) enabledLocked(providerID string) bool {
	if on := g.cfg.Providers[providerID].Enabled; on != nil {
		return *on
	}
	// a local server is off until chosen too: whatever listens on its port
	// may be another program, and would get every client's prompts; a
	// provider or sign-in the person added is on
	return slices.ContainsFunc(g.cfg.Custom, func(p catalog.Provider) bool { return p.ID == providerID }) || g.loginIndexLocked(providerID) >= 0
}

// namedKey says the user named a Kura item for a provider's key.
func (g *Gate) namedKey(providerID string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.cfg.Providers[providerID].Key != ""
}

// localAddresses are the local servers the person listed, as the probe
// asks them.
func (g *Gate) localAddresses() []local.Address {
	g.mu.Lock()
	defer g.mu.Unlock()
	addresses := make([]local.Address, 0, len(g.cfg.LocalServers))
	for _, s := range g.cfg.LocalServers {
		addresses = append(addresses, local.Address{ID: s.ID, URL: s.Address, Settings: s.Settings})
	}
	return addresses
}

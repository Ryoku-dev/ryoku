package gate

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"ryoku/oni/internal/gate/catalog"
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
	// Providers are the user's settings for built-in, local and custom
	// providers, by id.
	Providers map[string]providerSetting `json:"providers,omitempty"`
	// Custom are the providers the user added.
	Custom []catalog.Provider `json:"custom,omitempty"`
	// Local are the addresses of the local servers, by provider id, where
	// they differ from the default.
	Local      map[string]string `json:"local,omitempty"`
	Routes     []routeRecord     `json:"routes,omitempty"`
	Favourites []string          `json:"favourites,omitempty"`
	Clients    []clientRecord    `json:"clients,omitempty"`
}

// providerSetting is what the user chose for one provider.
type providerSetting struct {
	// Enabled is the user's switch. With no choice made a built-in provider
	// or local server is off, so switching the Gate on sends nothing to a
	// provider the user did not choose; a custom provider, made by the
	// user, is on.
	Enabled *bool `json:"enabled,omitempty"`
	// Key is the Kura item holding the provider's key, once the user named
	// one.
	Key string `json:"key,omitempty"`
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

// loadConfig reads gate.json; a missing file is the defaults.
func loadConfig(path string) (config, error) {
	cfg := defaultConfig()
	if err := settings.ReadFile(path, &cfg); err != nil && !errors.Is(err, os.ErrNotExist) {
		return config{}, err
	}
	if err := cfg.check(); err != nil {
		return config{}, fmt.Errorf("%s: %w", path, err)
	}
	return cfg, nil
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
	return nil
}

func saverLevel(level string) bool {
	return level == wire.SaversOff || level == wire.SaversSafe || level == wire.SaversStrong
}

// saveLocked writes gate.json. The caller holds g.mu.
func (g *Gate) saveLocked() error {
	return settings.WriteFile(g.opts.ConfigPath, g.cfg)
}

// builtinRoutes are the routes that always exist. With no targets each
// uses the router's automatic order in its mode.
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

// disabled says a provider is off: the user switched it off, or it is a
// built-in remote one the user never switched on.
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
	// may be another program, and would get every client's prompts
	return slices.ContainsFunc(g.cfg.Custom, func(p catalog.Provider) bool { return p.ID == providerID })
}

// namedKey says the user named a Kura item for a provider's key.
func (g *Gate) namedKey(providerID string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.cfg.Providers[providerID].Key != ""
}

// localAddresses are the local servers' addresses the user set.
func (g *Gate) localAddresses() map[string]string {
	g.mu.Lock()
	defer g.mu.Unlock()
	addresses := make(map[string]string, len(g.cfg.Local))
	for id, address := range g.cfg.Local {
		addresses[id] = address
	}
	return addresses
}

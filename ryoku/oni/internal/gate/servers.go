package gate

import (
	"context"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"

	"ryoku/oni/internal/gate/catalog"
	"ryoku/oni/wire"
)

// maxServers bounds the list of local servers.
const maxServers = 16

// PutLocalServer lists a llama.cpp server, or moves one: an empty id adds
// one, named by its port. A server is off until the person switches it on.
func (g *Gate) PutLocalServer(ctx context.Context, in wire.GateLocalServer) (wire.Provider, error) {
	id := strings.ToLower(strings.TrimSpace(in.ID))
	address := strings.TrimRight(strings.TrimSpace(in.Address), "/")
	if address == "" {
		return wire.Provider{}, invalid("A local server needs its address, such as http://127.0.0.1:9931/v1.")
	}
	g.mu.Lock()
	servers := slices.Clone(g.cfg.LocalServers)
	if servers == nil {
		servers = []localServer{}
	}
	switch i := g.localIndexLocked(id); {
	case id == "":
		if len(servers) >= maxServers {
			g.mu.Unlock()
			return wire.Provider{}, invalid(fmt.Sprintf("Oni lists at most %d local servers.", maxServers))
		}
		id = g.freeServerIDLocked(address)
		if err := checkAddress(address, id); err != nil {
			g.mu.Unlock()
			return wire.Provider{}, err
		}
		servers = append(servers, localServer{ID: id, Address: address})
	case i >= 0:
		if err := checkAddress(address, id); err != nil {
			g.mu.Unlock()
			return wire.Provider{}, err
		}
		servers[i].Address = address
	default:
		g.mu.Unlock()
		return wire.Provider{}, notFound(fmt.Sprintf("Oni lists no local server %s.", id))
	}
	g.cfg.LocalServers = servers
	err := g.saveLocked()
	g.mu.Unlock()
	if err != nil {
		return wire.Provider{}, err
	}
	return g.findProvider(ctx, id)
}

// RemoveLocalServer unlists a llama.cpp server and forgets its switch.
func (g *Gate) RemoveLocalServer(id string) error {
	id = strings.ToLower(strings.TrimSpace(id))
	g.mu.Lock()
	defer g.mu.Unlock()
	i := g.localIndexLocked(id)
	if i < 0 {
		return notFound(fmt.Sprintf("Oni lists no local server %s.", id))
	}
	// an empty list is kept as one, never read back as the defaults
	g.cfg.LocalServers = slices.Delete(slices.Clone(g.cfg.LocalServers), i, i+1)
	delete(g.cfg.Providers, id)
	g.cfg.Favourites = slices.DeleteFunc(g.cfg.Favourites, func(f string) bool { return strings.HasPrefix(f, id+"/") })
	return g.saveLocked()
}

// freeServerIDLocked is a local server id made from an address's port that
// no server has yet. The caller holds g.mu.
func (g *Gate) freeServerIDLocked(address string) string {
	base := catalog.LlamaCpp
	if u, err := url.Parse(address); err == nil && u.Port() != "" {
		base += "-" + u.Port()
	}
	id := base
	for n := 2; g.localIndexLocked(id) >= 0; n++ {
		id = fmt.Sprintf("%s-%d", base, n)
	}
	return id
}

// SetModel saves the person's class, tools and vision settings of one model. A
// setting for a model a provider the person added does not list adds it,
// so an endpoint without a listing still serves; empty fields clear the
// setting.
func (g *Gate) SetModel(ctx context.Context, args wire.GateModelSetArgs) (wire.Model, error) {
	id := strings.TrimSpace(args.ID)
	provider, model, ok := strings.Cut(id, "/")
	if !ok || provider == "" || model == "" {
		return wire.Model{}, invalid(fmt.Sprintf("%q is not a provider/model.", id))
	}
	setting := catalog.ModelSetting{Class: strings.TrimSpace(args.Class), Tools: strings.TrimSpace(args.Tools), Vision: strings.TrimSpace(args.Vision)}
	if err := catalog.CheckSettings(provider, map[string]catalog.ModelSetting{model: setting}); err != nil {
		return wire.Model{}, invalid(err.Error())
	}
	change := func(settings map[string]catalog.ModelSetting) map[string]catalog.ModelSetting {
		settings = maps.Clone(settings)
		if setting == (catalog.ModelSetting{}) {
			delete(settings, model)
			return settings
		}
		if settings == nil {
			settings = map[string]catalog.ModelSetting{}
		}
		settings[model] = setting
		return settings
	}
	g.mu.Lock()
	custom := slices.Clone(g.cfg.Custom)
	servers := slices.Clone(g.cfg.LocalServers)
	if i := slices.IndexFunc(custom, func(p catalog.Provider) bool { return p.ID == provider }); i >= 0 {
		custom[i].Settings = change(custom[i].Settings)
	} else if i := g.localIndexLocked(provider); i >= 0 {
		servers[i].Settings = change(servers[i].Settings)
	} else if i := g.loginIndexLocked(provider); i >= 0 {
		g.cfg.Logins = slices.Clone(g.cfg.Logins)
		g.cfg.Logins[i].Settings = change(g.cfg.Logins[i].Settings)
	} else {
		g.mu.Unlock()
		return wire.Model{}, notFound(fmt.Sprintf("Oni has no provider %s.", provider))
	}
	table, err := catalog.Build(custom)
	if err != nil {
		g.mu.Unlock()
		return wire.Model{}, invalid(err.Error())
	}
	g.cfg.Custom, g.cfg.LocalServers, g.tbl = custom, servers, table
	err = g.saveLocked()
	g.mu.Unlock()
	if err != nil {
		return wire.Model{}, err
	}
	g.router.SetCatalog(table)
	got, err := g.modelsByID(ctx, wire.GateModelsArgs{IDs: []string{id}})
	if err != nil {
		return wire.Model{}, err
	}
	if len(got.Models) == 0 {
		// a local server that does not serve the model now keeps the
		// setting for when it does
		m := wire.Model{ID: id, Provider: provider, Name: model, DisplayName: catalog.TidyID(model), ProviderName: provider, Class: setting.Class}
		if setting.Class != "" {
			m.ClassBy = catalog.ClassBySetting
		}
		if setting.Vision != "" {
			m.Vision, m.VisionBy = setting.Vision == catalog.VisionYes, catalog.VisionBySetting
		}
		return m, nil
	}
	return got.Models[0], nil
}

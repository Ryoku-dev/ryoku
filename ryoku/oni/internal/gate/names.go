package gate

import (
	"strings"

	"ryoku/oni/internal/gate/catalog"
	"ryoku/oni/internal/gate/local"
	"ryoku/oni/internal/gate/route"
)

// oniName is the provider name of a route: Oni picks the model.
const oniName = "Oni"

// nameBook is the names to show for the models and providers known now.
type nameBook struct {
	models    map[string]string
	providers map[string]string
	routes    map[string]string
}

// names reads the names of the models and providers known now, for a
// page of rows or one lookup. It never asks a server: the providers' own
// listings come from what was last read, and a local model reads as its
// file name tidied.
func (g *Gate) names() nameBook {
	b := nameBook{models: map[string]string{}, providers: map[string]string{}, routes: map[string]string{}}
	for _, p := range g.table().Providers() {
		if g.lister != nil {
			p = g.lister.Provider(p)
		}
		b.add(p)
	}
	for _, p := range g.loginProviders() {
		b.add(p)
	}
	g.mu.Lock()
	for _, s := range g.cfg.LocalServers {
		b.providers[s.ID] = local.Name(s.Address)
	}
	for _, r := range g.routesLocked() {
		b.routes[r.ID] = r.Name
	}
	g.mu.Unlock()
	return b
}

func (b nameBook) add(p catalog.Provider) {
	b.providers[p.ID] = p.Name
	for i := range p.Models {
		b.models[p.ID+"/"+p.Models[i].ID] = catalog.DisplayName(&p.Models[i])
	}
}

// of is the model and provider names of a Gate model id: provider/model,
// or oni/<route> (Oni picks), "" for Auto. A provider id alone gives its
// name and an empty model.
func (b nameBook) of(id string) (model, provider string) {
	id = strings.TrimSpace(id)
	if id == "" {
		id = routePrefix + "auto"
	}
	if r, ok := strings.CutPrefix(id, routePrefix); ok {
		if name := b.routes[r]; name != "" {
			return name, oniName
		}
		return catalog.TidyID(r), oniName
	}
	p, m, _ := strings.Cut(id, "/")
	provider = b.providers[p]
	if provider == "" {
		provider = p
	}
	if m == "" {
		return "", provider
	}
	if name := b.models[id]; name != "" {
		return name, provider
	}
	return catalog.TidyID(m), provider
}

// Names are the model's and its provider's names to show for a Gate model
// id: provider/model, or "" and oni/<route> for a route, whose provider
// is Oni. An id Oni does not know reads as its model part tidied and its
// provider id.
func (g *Gate) Names(model string) (modelName, providerName string) {
	return g.names().of(model)
}

// modelName is a model view's name for the wire, its display name.
func modelName(v route.ModelView) string {
	if v.DisplayName != "" {
		return v.DisplayName
	}
	if v.Name != "" {
		return v.Name
	}
	return v.ID
}

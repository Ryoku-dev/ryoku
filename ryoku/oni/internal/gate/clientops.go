package gate

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"ryoku/oni/wire"
)

// maxMapping bounds one client's mapping.
const maxMapping = 64

// Clients are every durable client and session.
func (g *Gate) Clients() []wire.Client {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make([]wire.Client, 0, len(g.cfg.Clients)+len(g.sessions))
	for _, c := range g.cfg.Clients {
		out = append(out, wireClient(c))
	}
	sessions := make([]*session, 0, len(g.sessions))
	for _, s := range g.sessions {
		sessions = append(sessions, s)
	}
	slices.SortFunc(sessions, func(a, b *session) int { return strings.Compare(a.id, b.id) })
	for _, s := range sessions {
		out = append(out, wire.Client{ID: s.id, Name: s.harness, Harness: s.harness, Created: s.created, LastUsed: s.lastUsed})
	}
	return out
}

func wireClient(c clientRecord) wire.Client {
	return wire.Client{
		ID: c.ID, Name: c.Name, Harness: c.Harness, Created: c.Created, LastUsed: c.LastUsed,
		Passthrough: c.Passthrough, Durable: true, Mapping: maps.Clone(c.Mapping),
	}
}

// CreateClient makes a durable client and returns its token, which is
// never shown again.
func (g *Gate) CreateClient(args wire.GateClientCreateArgs) (wire.GateClientCreateResult, error) {
	name := strings.TrimSpace(args.Name)
	if name == "" {
		name = strings.TrimSpace(args.Harness)
	}
	if name == "" {
		return wire.GateClientCreateResult{}, invalid("A Gate client needs a name.")
	}
	mapping := args.Mapping
	if mapping == nil {
		mapping = defaultMapping
	}
	if err := g.checkMapping(mapping); err != nil {
		return wire.GateClientCreateResult{}, err
	}
	token := newToken()
	rec := clientRecord{
		ID: newClientID("c-"), Name: name, Harness: strings.TrimSpace(args.Harness), TokenHash: hashToken(token),
		Passthrough: args.Passthrough, Mapping: maps.Clone(mapping), Created: g.now().UnixMilli(),
	}
	g.mu.Lock()
	g.cfg.Clients = append(g.cfg.Clients, rec)
	err := g.saveLocked()
	g.mu.Unlock()
	if err != nil {
		return wire.GateClientCreateResult{}, err
	}
	return wire.GateClientCreateResult{Client: wireClient(rec), Token: token}, nil
}

// PutClient changes a durable client's name, pass-through switch and
// mapping.
func (g *Gate) PutClient(c wire.Client) (wire.Client, error) {
	if err := g.checkMapping(c.Mapping); err != nil {
		return wire.Client{}, err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	i := slices.IndexFunc(g.cfg.Clients, func(r clientRecord) bool { return r.ID == c.ID })
	if i < 0 {
		return wire.Client{}, notFound(fmt.Sprintf("Oni has no durable Gate client %s.", c.ID))
	}
	rec := &g.cfg.Clients[i]
	if name := strings.TrimSpace(c.Name); name != "" {
		rec.Name = name
	}
	rec.Passthrough, rec.Mapping = c.Passthrough, maps.Clone(c.Mapping)
	if err := g.saveLocked(); err != nil {
		return wire.Client{}, err
	}
	return wireClient(*rec), nil
}

// RevokeClient removes a durable client or ends a session, so its token
// stops working.
func (g *Gate) RevokeClient(id string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if i := slices.IndexFunc(g.cfg.Clients, func(r clientRecord) bool { return r.ID == id }); i >= 0 {
		g.cfg.Clients = slices.Delete(g.cfg.Clients, i, i+1)
		return g.saveLocked()
	}
	for token, s := range g.sessions {
		if s.id == id {
			delete(g.sessions, token)
			return nil
		}
	}
	return notFound(fmt.Sprintf("Oni has no Gate client %s.", id))
}

// checkMapping refuses a mapping a request could not follow.
func (g *Gate) checkMapping(mapping map[string]string) error {
	if len(mapping) > maxMapping {
		return invalid(fmt.Sprintf("A client can map at most %d names.", maxMapping))
	}
	for key, value := range mapping {
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if key == "" {
			return invalid("A mapping entry needs the name it maps.")
		}
		switch {
		case value == mapNative:
			if key == mapFallback {
				return invalid("The fallback must be a route or a model, not the harness's own host.")
			}
		case strings.HasPrefix(value, mapRoute) || strings.HasPrefix(value, routePrefix):
			id := strings.TrimPrefix(strings.TrimPrefix(value, mapRoute), routePrefix)
			g.mu.Lock()
			_, ok := g.routePlanLocked(id)
			g.mu.Unlock()
			if !ok {
				return invalid(fmt.Sprintf("The mapping of %s names the route %s, which does not exist.", key, id))
			}
		case !g.exactModel(value):
			return invalid(fmt.Sprintf("The mapping of %s must be native, route:<id> or a provider/model Oni knows, not %q.", key, value))
		}
	}
	return nil
}

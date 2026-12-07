package models

import (
	"slices"
	"strings"

	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/wire"
)

// feed is one list the page reads from the daemon and keeps: what it holds,
// whether it has been read, and why the last read failed.
type feed[T any] struct {
	items   []T
	loaded  bool
	loading bool
	stale   bool
	err     string
	// fresh holds the ids that first appeared in the newest read, for the
	// rows that should play their entrance.
	fresh []string
}

// want reads the list when it was never read or went stale. id names an
// item, so a later read can tell which ones are new.
func (f *feed[T]) want(fetch func(done func([]T, error)), id func(T) string) {
	if f.loading || f.loaded && !f.stale {
		return
	}
	f.loading, f.stale = true, false
	fetch(func(items []T, err error) {
		f.loading = false
		if err != nil {
			f.err = sentence(err)
			return
		}
		if f.loaded {
			for _, item := range items {
				if !slices.ContainsFunc(f.items, func(had T) bool { return id(had) == id(item) }) {
					f.fresh = append(f.fresh, id(item))
				}
			}
		}
		f.items, f.loaded, f.err = items, true, ""
	})
}

// took reports once whether id arrived in the newest read.
func (f *feed[T]) took(id string) bool {
	at := slices.Index(f.fresh, id)
	if at < 0 {
		return false
	}
	f.fresh = slices.Delete(f.fresh, at, at+1)
	return true
}

// data is what the Gate's tabs share: every tab reads providers, and the
// clients' mapping names routes.
type data struct {
	providers feed[wire.Provider]
	routes    feed[wire.Route]
	clients   feed[wire.Client]
	// seen is the daemon's state the lists were read under.
	seen string
}

// follow marks the lists stale when the daemon's state moved under them.
func (d *data) follow(snap conn.Snapshot) {
	g := snap.Gate
	var b strings.Builder
	for _, flag := range []bool{g.On, g.Listening, g.KuraLocked, snap.Kura.Exists, snap.Kura.Locked, snap.KuraOpen} {
		if flag {
			b.WriteByte('1')
		} else {
			b.WriteByte('0')
		}
	}
	for _, n := range []int{g.Port, g.Providers, g.Models, g.Clients, snap.Kura.Items, len(g.Wired)} {
		b.WriteByte(' ')
		b.WriteString(count(int64(n)))
	}
	if seen := b.String(); seen != d.seen {
		if d.seen != "" {
			d.providers.stale, d.routes.stale, d.clients.stale = true, true, true
		}
		d.seen = seen
	}
}

func (d *data) wantProviders(store *conn.Store) {
	d.providers.want(func(done func([]wire.Provider, error)) {
		store.GateProviders(func(result wire.GateProvidersResult, err error) { done(result.Providers, err) })
	}, func(p wire.Provider) string { return p.ID })
}

func (d *data) wantRoutes(store *conn.Store) {
	d.routes.want(func(done func([]wire.Route, error)) {
		store.GateRoutes(func(result wire.GateRoutesResult, err error) { done(result.Routes, err) })
	}, func(r wire.Route) string { return r.ID })
}

func (d *data) wantClients(store *conn.Store) {
	d.clients.want(func(done func([]wire.Client, error)) {
		store.GateClients(func(result wire.GateClientsResult, err error) { done(result.Clients, err) })
	}, func(c wire.Client) string { return c.ID })
}

func (d *data) provider(id string) (wire.Provider, bool) {
	for _, p := range d.providers.items {
		if p.ID == id {
			return p, true
		}
	}
	return wire.Provider{}, false
}

func (d *data) route(id string) (wire.Route, bool) {
	for _, r := range d.routes.items {
		if r.ID == id {
			return r, true
		}
	}
	return wire.Route{}, false
}

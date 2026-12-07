package kura

import (
	"slices"
	"strings"

	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/wire"
)

// eventsKept is how many of Kura's events the page reads: enough for the
// recent uses of every item on screen.
const eventsKept = 400

// data is what the page has read from the keeper while Kura is open to
// this window. Nothing in it is a value.
type data struct {
	// gen moves whenever the window's proof starts or ends, so an answer
	// that was asked for under an older proof is dropped.
	gen      int
	open     bool
	loaded   bool
	inFlight int
	again    bool
	// problem is why the lists could not be read.
	problem string

	items   []wire.Item
	sets    []wire.Set
	grants  []wire.KuraGrant
	events  []wire.KuraEvent
	options wire.KuraOptions

	// seen and top are the public state and the newest activity entry the
	// lists were last read under.
	seen wire.KuraState
	top  string
	// revision moves when the lists change, for what is built from them.
	revision int
}

// follow keeps the lists true to the store: read when the window's proof
// begins, and again when the keeper's public state or a new use says they
// may have changed.
func (d *data) follow(env *pages.Env, open bool) {
	if open != d.open {
		d.open = open
		d.gen++
		d.inFlight, d.again = 0, false
		if open {
			d.seen = env.Snap.Kura
			d.top = newestUse(env.Snap)
			d.reload(env.Conn)
		}
		return
	}
	if !open {
		return
	}
	stale := false
	if env.Snap.Kura != d.seen {
		d.seen, stale = env.Snap.Kura, true
	}
	if top := newestUse(env.Snap); top != d.top {
		d.top, stale = top, true
	}
	if stale {
		d.reload(env.Conn)
	}
}

// newestUse names the newest activity entry that is a use of Kura.
func newestUse(snap conn.Snapshot) string {
	for _, entry := range snap.Activity {
		if entry.Kind == "use" || entry.Kind == "kura" {
			return entry.ID
		}
	}
	return ""
}

// drop forgets everything read, once the store is sealed again.
func (d *data) drop() {
	d.loaded, d.problem = false, ""
	d.items, d.sets, d.grants, d.events = nil, nil, nil, nil
	d.revision++
}

// reload reads the lists again. One read runs at a time; a request that
// arrives meanwhile runs once more after it.
func (d *data) reload(store *conn.Store) {
	if d.inFlight > 0 {
		d.again = true
		return
	}
	gen := d.gen
	d.inFlight = 5
	settle := func() {
		d.inFlight--
		if d.inFlight > 0 {
			return
		}
		d.loaded = true
		d.revision++
		if d.again {
			d.again = false
			d.reload(store)
		}
	}
	store.KuraItems(wire.KuraItemsArgs{}, func(result wire.KuraItemsResult, err error) {
		if gen != d.gen {
			return
		}
		if err != nil {
			d.problem = sentence(err)
		} else {
			d.items, d.problem = result.Items, ""
		}
		settle()
	})
	store.KuraSets(func(result wire.KuraSetsResult, err error) {
		if gen != d.gen {
			return
		}
		if err == nil {
			d.sets = result.Sets
		}
		settle()
	})
	store.KuraGrants(func(result wire.KuraGrantsResult, err error) {
		if gen != d.gen {
			return
		}
		if err == nil {
			d.grants = result.Grants
		}
		settle()
	})
	store.KuraEvents(wire.EventsArgs{Limit: eventsKept}, func(result wire.KuraEventsResult, err error) {
		if gen != d.gen {
			return
		}
		if err == nil {
			d.events = result.Events
		}
		settle()
	})
	store.KuraOptions(func(result wire.KuraOptions, err error) {
		if gen != d.gen {
			return
		}
		if err == nil {
			d.options = result
		}
		settle()
	})
}

// put replaces one item with what the keeper saved, so the page shows the
// change before the next read arrives.
func (d *data) put(item wire.Item) {
	items := slices.Clone(d.items)
	if i := slices.IndexFunc(items, func(it wire.Item) bool { return it.ID == item.ID }); i >= 0 {
		items[i] = item
	} else {
		items = append(items, item)
	}
	d.items = items
	d.revision++
}

func (d *data) byID(id string) (wire.Item, bool) {
	for _, item := range d.items {
		if item.ID == id {
			return item, true
		}
	}
	return wire.Item{}, false
}

// named finds an item of a kind by its name, for a route that names one.
func (d *data) named(kind, name string) (wire.Item, bool) {
	for _, item := range d.items {
		if item.Kind == kind && strings.EqualFold(item.Name, name) {
			return item, true
		}
	}
	return wire.Item{}, false
}

// of returns the items of a kind whose name holds the query, in the
// keeper's order: by set, then by name.
func (d *data) of(kind, query string) []wire.Item {
	query = strings.ToLower(strings.TrimSpace(query))
	var out []wire.Item
	for _, item := range d.items {
		if item.Kind != kind {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(item.Name), query) &&
			!strings.Contains(strings.ToLower(item.Set), query) && !strings.Contains(strings.ToLower(item.Provider), query) &&
			!strings.Contains(strings.ToLower(item.Username), query) {
			continue
		}
		out = append(out, item)
	}
	return out
}

func (d *data) countOf(kind string) int {
	n := 0
	for _, item := range d.items {
		if item.Kind == kind {
			n++
		}
	}
	return n
}

// usesOf returns the events that name an item, newest first, at most limit.
func (d *data) usesOf(name string, limit int) []wire.KuraEvent {
	var out []wire.KuraEvent
	for _, event := range d.events {
		if involves(event, name) {
			out = append(out, event)
			if len(out) == limit {
				break
			}
		}
	}
	return out
}

func (d *data) grantsOf(name string) []wire.KuraGrant {
	var out []wire.KuraGrant
	for _, grant := range d.grants {
		if grant.Item == name {
			out = append(out, grant)
		}
	}
	return out
}

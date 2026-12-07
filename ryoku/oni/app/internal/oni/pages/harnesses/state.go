package harnesses

import (
	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/wire"
)

// Names of the page's actions; one slot per harness and action holds
// whether it is on its way and how it last failed.
const (
	slotLink     = "link"
	slotCheck    = "check"
	slotUse      = "use"
	slotModel    = "model"
	slotThinking = "thinking"
	slotShield   = "shield"
	slotFolders  = "folders"
	slotEnv      = "env"
	slotWire     = "wire"
	slotRemove   = "remove"
)

// everyone is the slot id of an action on the whole registry.
const everyone = ""

type slot struct {
	busy    bool
	failure string
}

type slotKey struct{ id, name string }

// registry is the harness list as the store holds it for this frame, with
// the page's own slots beside it. The store keeps the list current: the
// daemon publishes after every harness op, and each op's reply is merged
// into the snapshot as it arrives.
type registry struct {
	list []wire.Harness
	// chosen is the harness Oni runs its asks on.
	chosen string
	slots  map[slotKey]*slot
	// reloading is true while a fresh list is on its way.
	reloading bool
}

// sync takes this frame's list from the store.
func (r *registry) sync(snap conn.Snapshot) {
	r.list, r.chosen = snap.Harnesses, snap.Selected
}

func (r *registry) index(id string) int {
	for index := range r.list {
		if r.list[index].ID == id {
			return index
		}
	}
	return -1
}

func (r *registry) find(id string) (wire.Harness, bool) {
	if index := r.index(id); index >= 0 {
		return r.list[index], true
	}
	return wire.Harness{}, false
}
func (r *registry) slot(id, name string) *slot {
	if r.slots == nil {
		r.slots = map[slotKey]*slot{}
	}
	key := slotKey{id, name}
	if r.slots[key] == nil {
		r.slots[key] = &slot{}
	}
	return r.slots[key]
}

// sentence is a failure in words for the reader. The store hands every
// failure over as a whole sentence, the daemon's own or its own for a link
// that broke.
func sentence(err error) string { return err.Error() }

// send runs an op that answers with the harness it changed. The store takes
// the reply into its list, and the daemon publishes the list after an op
// that failed halfway; the failure itself is kept for the control's slot.
func (p *Page) send(store *conn.Store, id, name, op string, args any, after func(wire.Harness)) {
	s := p.reg.slot(id, name)
	if s.busy {
		return
	}
	s.busy, s.failure = true, ""
	conn.Call(store, op, args, func(h wire.Harness, err error) {
		s.busy = false
		if err != nil {
			s.failure = sentence(err)
			return
		}
		if after != nil {
			after(h)
		}
	})
}

// reload has the store read the whole list again, without changing
// anything on disk.
func (p *Page) reload(store *conn.Store) {
	if p.reg.reloading {
		return
	}
	p.chatCount(store)
	p.reg.reloading = true
	conn.Call(store, wire.OpHarnessList, wire.Empty{}, func(wire.HarnessListResult, error) { p.reg.reloading = false })
}

// check asks the daemon to look at one harness again, or at all of them:
// whether it is installed, whether Oni's files are current and wired.
func (p *Page) check(store *conn.Store, id string) {
	s := p.reg.slot(id, slotCheck)
	if s.busy {
		return
	}
	s.busy, s.failure = true, ""
	conn.Call(store, wire.OpHarnessRefresh, wire.IDArgs{ID: id}, func(_ wire.HarnessRefreshResult, err error) {
		s.busy = false
		if err != nil {
			s.failure = sentence(err)
		}
	})
}

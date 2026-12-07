package conn

import (
	"encoding/json"

	"ryoku/oni/wire"
)

// harnessReplies are the ops that answer with harnesses as they stand after
// the op. The daemon announces the harness topic only when a stored record
// or the selection changes, so the reply is the one sure word on the rest
// (connected, wired, files), and it is put into the snapshot as it arrives.
var harnessReplies = map[string]bool{
	wire.OpHarnessList: true, wire.OpHarnessRegister: true, wire.OpHarnessUpdate: true, wire.OpHarnessUnregister: true,
	wire.OpHarnessSelect: true, wire.OpHarnessConnect: true, wire.OpHarnessDisconnect: true,
	wire.OpHarnessRefresh: true, wire.OpHarnessModelSet: true,
}

// idOf reads the id an op was sent with, whatever the type of its args.
func idOf(args any) string {
	data, err := json.Marshal(args)
	if err != nil {
		return ""
	}
	var named struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(data, &named)
	return named.ID
}

// mergeHarness puts a harness op's reply into the snapshot.
func (s *Store) mergeHarness(op string, args any, reply json.RawMessage) {
	switch op {
	case wire.OpHarnessList:
		var list wire.HarnessListResult
		if wire.DecodeArgs(reply, &list) == nil {
			s.change(func(snap *Snapshot) { snap.Harnesses, snap.Selected = list.Harnesses, list.Selected })
		}
	case wire.OpHarnessRefresh:
		var checked wire.HarnessRefreshResult
		if wire.DecodeArgs(reply, &checked) != nil {
			return
		}
		// a check of everything is the whole registry; a check of one is that one
		whole := idOf(args) == ""
		s.change(func(snap *Snapshot) {
			if whole {
				snap.Harnesses = checked.Harnesses
				return
			}
			for _, h := range checked.Harnesses {
				put(snap, h)
			}
		})
	case wire.OpHarnessUnregister:
		id := idOf(args)
		s.change(func(snap *Snapshot) {
			kept := make([]wire.Harness, 0, len(snap.Harnesses))
			for _, h := range snap.Harnesses {
				if h.ID != id {
					kept = append(kept, h)
				}
			}
			snap.Harnesses = kept
		})
	default:
		var h wire.Harness
		if wire.DecodeArgs(reply, &h) == nil && h.ID != "" {
			s.change(func(snap *Snapshot) { put(snap, h) })
		}
	}
}

// put replaces one harness in the snapshot, or adds it. The list a page may
// still hold is left as it was: the snapshot gets a new one.
func put(snap *Snapshot, h wire.Harness) {
	list := make([]wire.Harness, 0, len(snap.Harnesses)+1)
	found := false
	for _, old := range snap.Harnesses {
		switch {
		case old.ID == h.ID:
			old, found = h, true
		case h.Selected:
			// one harness answers asks; the daemon sends no model for the others
			old.Selected, old.Model = false, ""
		}
		list = append(list, old)
	}
	if !found {
		list = append(list, h)
	}
	snap.Harnesses = list
	if h.Selected {
		snap.Selected = h.ID
		snap.Status.Harness = wire.HarnessBrief{ID: h.ID, Name: h.Name, Model: h.Model, Connected: h.Connected == wire.ConnectedYes}
	}
}

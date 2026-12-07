package activity

import (
	"strings"

	"ryoku-i18n"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/wire"
)

// pageSize is how many entries one read of the timeline asks for.
const pageSize = 80

// feed is the timeline as the page holds it: the entries of one filter and
// search, read from the daemon a page at a time and kept current by the
// entries the store hears of.
type feed struct {
	filter int
	query  string

	// entries are shown, newest first; held arrived while the reader was
	// further down and wait to be let in.
	entries []wire.Entry
	held    []wire.Entry
	seen    map[string]bool
	// arrived names the entries that joined the top since the rows were
	// last built, so the list can show them coming.
	arrived []string

	// more says older entries exist; loading is the first read on its way
	// and older a later one.
	more, loading, older bool
	// answered is true once the daemon answered for this filter and search.
	answered bool
	problem  string

	// gen tells an answer for an earlier filter or search from the current one.
	gen int
	// head is the newest entry of the store already looked at; mark is the
	// one that was newest when the current read was asked for.
	head, mark string
	recheck    bool
	begun      bool
	// sealed is how Kura stood when the timeline was read: its own record
	// joins the timeline only while it is open.
	sealed bool
	// revision moves whenever what is shown changed.
	revision int
}

func (f *feed) kinds() []string { return filters[f.filter].kinds }

func (f *feed) keeps(e wire.Entry) bool { return keeps(e, f.kinds(), f.query) }

func headOf(entries []wire.Entry) string {
	if len(entries) == 0 {
		return ""
	}
	return entries[0].ID
}

// show sets what is shown and forgets what was held.
func (f *feed) show(entries []wire.Entry) {
	f.entries, f.held, f.arrived = entries, nil, nil
	f.seen = make(map[string]bool, len(entries))
	for _, e := range entries {
		f.seen[e.ID] = true
	}
	f.revision++
}

// read asks the daemon for the newest page of the current filter and
// search. Until it answers the page shows what the store already holds, so
// a filter never opens on a blank list when the entries are at hand.
func (f *feed) read(env *pages.Env) {
	f.gen++
	at := env.Snap.Activity
	have := make([]wire.Entry, 0, len(at))
	for _, e := range at {
		if f.keeps(e) {
			have = append(have, e)
		}
	}
	f.show(have)
	f.more, f.loading, f.older, f.answered, f.problem = false, true, false, false, ""
	f.head, f.mark, f.recheck = headOf(at), headOf(at), false
	f.sealed = env.Snap.Kura.Locked || !env.Snap.Kura.Exists
	f.begun = true
	f.ask(env, 0)
}

func (f *feed) ask(env *pages.Env, before int64) {
	gen := f.gen
	env.Conn.ActivityList(wire.ActivityListArgs{Limit: pageSize, Before: before, Kinds: f.kinds(), Query: f.query},
		func(result wire.ActivityListResult, err error) {
			if gen != f.gen {
				return
			}
			first := before == 0
			f.loading, f.older = f.loading && !first, false
			if err != nil {
				f.problem = i18n.Tf("The timeline could not be read. %s", err.Error())
				f.revision++
				return
			}
			f.problem, f.more = "", result.More
			if first {
				f.show(append([]wire.Entry(nil), result.Entries...))
				// what arrived while the read was on its way is in the store and not in the answer
				f.answered, f.recheck = true, true
				return
			}
			for _, e := range result.Entries {
				if !f.seen[e.ID] {
					f.seen[e.ID] = true
					f.entries = append(f.entries, e)
				}
			}
			f.revision++
		})
}

// sync starts the first read, reads again when Kura opened or closed, and
// takes in the entries the store heard of since the last frame. atTop says
// the reader is looking at the newest entry, so new ones may join in view.
func (f *feed) sync(env *pages.Env, atTop bool) {
	sealed := env.Snap.Kura.Locked || !env.Snap.Kura.Exists
	if !f.begun || sealed != f.sealed {
		f.read(env)
		return
	}
	at := env.Snap.Activity
	if len(at) == 0 || (at[0].ID == f.head && !f.recheck) {
		return
	}
	stop := f.head
	if f.recheck {
		stop = f.mark
	}
	var fresh []wire.Entry
	for _, e := range at {
		if e.ID == stop {
			break
		}
		if !f.seen[e.ID] && f.keeps(e) {
			fresh = append(fresh, e)
		}
	}
	f.head, f.recheck = at[0].ID, false
	if len(fresh) == 0 {
		return
	}
	for _, e := range fresh {
		f.seen[e.ID] = true
	}
	if atTop && len(f.held) == 0 {
		f.entries = append(fresh, f.entries...)
		for _, e := range fresh {
			f.arrived = append(f.arrived, e.ID)
		}
	} else {
		f.held = append(fresh, f.held...)
	}
	f.revision++
}

// release lets the held entries into the list.
func (f *feed) release() {
	if len(f.held) == 0 {
		return
	}
	for _, e := range f.held {
		f.arrived = append(f.arrived, e.ID)
	}
	f.entries = append(f.held, f.entries...)
	f.held = nil
	f.revision++
}

// extend reads the page before the oldest entry shown.
func (f *feed) extend(env *pages.Env) {
	if !f.more || f.loading || f.older || f.problem != "" || len(f.entries) == 0 {
		return
	}
	f.older = true
	f.revision++
	f.ask(env, f.entries[len(f.entries)-1].Time)
}

// retry asks again for the read that failed.
func (f *feed) retry(env *pages.Env) {
	if f.answered && len(f.entries) > 0 {
		f.problem = ""
		f.more = true
		f.extend(env)
		return
	}
	f.read(env)
}

// choose changes the filter, the search or both and reads again.
func (f *feed) choose(env *pages.Env, filter int, query string) {
	query = strings.ToLower(strings.TrimSpace(query))
	if f.begun && filter == f.filter && query == f.query {
		return
	}
	f.filter, f.query = filter, query
	f.read(env)
}

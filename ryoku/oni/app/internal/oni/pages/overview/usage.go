package overview

import (
	"sort"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"ryoku-i18n"

	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/wire"
)

// span is one range the board can show.
type span struct {
	// id is the range's name in a route.
	id     string
	hours  int64
	bucket string
}

// spans are the ranges in tab order. Seven days keeps hourly buckets so the
// rhythm of each working day shows; thirty days counts by the day.
var spans = [...]span{
	{id: "24h", hours: 24, bucket: "hour"},
	{id: "7d", hours: 7 * 24, bucket: "hour"},
	{id: "30d", hours: 30 * 24, bucket: "day"},
}

func spanLabels() []string {
	return []string{i18n.T("24 hours"), i18n.T("7 days"), i18n.T("30 days")}
}

// refreshEvery is the least time between two reads of the ledger while
// requests keep finishing.
const refreshEvery = 5 * time.Second

// bucket is one column of the chart: what the Gate counted from start.
type bucket struct {
	// start is unix milliseconds.
	start                                  int64
	requests, input, output, cached, saved int64
}

func (b bucket) tokens() int64 { return b.input + b.output + b.cached }

// share is one row of a ranking: a harness or a model and its part of the
// range's tokens.
type share struct {
	key    string
	tokens int64
	part   float64
}

// reading is everything the board shows for one range, read at one moment.
type reading struct {
	span     int
	from, to int64
	buckets  []bucket
	totals   wire.Totals
	clients  []share
	models   []share
}

// tokensIn is everything sent to models: fresh input, cache writes and
// cache reads.
func (r reading) tokensIn() int64 {
	return r.totals.Input + r.totals.CacheWrite + r.totals.CacheRead
}

// usage keeps the reading for the chosen range current.
type usage struct {
	span int
	// gen numbers the reads, so an answer to a superseded one is dropped.
	gen     int
	loading bool
	// problem is the sentence a failed read left.
	problem string
	asked   time.Time
	// newest is the latest request the last read could have counted.
	newest string
	have   bool
	now    reading
	// filling is the read in flight and left the answers it still waits for.
	filling reading
	left    int
	failed  error
	// fresh counts the readings taken, so the chart can tell a new one.
	fresh int
	// link is the connection the last read went over.
	link uint64
}

func newestRequest(snap conn.Snapshot) string {
	if len(snap.Requests) == 0 {
		return ""
	}
	return snap.Requests[0].ID
}

// update starts a read when the board has none for the range, when the
// connection is a new one, and when requests finished since the last read,
// no more often than refreshEvery.
func (u *usage) update(gtx layout.Context, env *pages.Env) {
	snap := env.Snap
	if !snap.Gate.On || snap.Phase != conn.Ready {
		if !snap.Gate.On {
			// a Gate switched on later starts from a new read, not from what stood here before
			u.have, u.problem = false, ""
		}
		return
	}
	if snap.Link != u.link {
		// a new connection may be another daemon: what the last one answered, a failure
		// included, is asked again, and an answer still owed over the old one is dropped
		u.link = snap.Link
		u.read(env)
		return
	}
	if u.loading {
		return
	}
	// a failed read is not tried again by itself: Try again does it, or the next request that finishes
	news := newestRequest(snap) != u.newest
	switch {
	case !u.current() && u.problem == "":
		u.read(env)
	case news:
		if due := u.asked.Add(refreshEvery); gtx.Now.Before(due) {
			gtx.Execute(op.InvalidateCmd{At: due})
		} else {
			u.read(env)
		}
	}
}

// current reports whether the reading on hand is of the range the tabs show.
func (u *usage) current() bool { return u.have && u.now.span == u.span }

// shown reports whether there is a reading to draw: the range's own, or the
// last one while the next is on its way. A range that could not be read
// shows no other range's figures in its place.
func (u *usage) shown() bool { return u.have && (u.current() || u.problem == "") }

// choose turns the board to another range.
func (u *usage) choose(span int) {
	if span != u.span {
		u.span, u.problem = span, ""
	}
}

// read asks the ledger for the range three ways: as one series for the
// chart, by client and by model.
func (u *usage) read(env *pages.Env) {
	u.gen++
	gen := u.gen
	sp := spans[u.span]
	now := env.Now()
	to := now.Unix()
	from := to - sp.hours*3600
	u.loading, u.problem, u.asked, u.failed = true, "", now, nil
	u.newest = newestRequest(env.Snap)
	u.filling = reading{span: u.span, from: from * 1000, to: to * 1000}
	u.left = 3
	done := func(apply func(wire.GateUsageResult)) func(wire.GateUsageResult, error) {
		return func(result wire.GateUsageResult, err error) {
			if gen != u.gen {
				return
			}
			if err != nil {
				u.failed = err
			} else {
				apply(result)
			}
			if u.left--; u.left > 0 {
				return
			}
			u.loading = false
			if u.failed != nil {
				u.problem = i18n.T("The Gate's ledger could not be read.")
				if wire.CodeOf(u.failed) != "" {
					u.problem += " " + u.failed.Error()
				}
				if u.current() {
					u.problem += " " + i18n.T("These figures are from the last reading.")
				}
				return
			}
			u.now, u.have = u.filling, true
			u.fresh++
		}
	}
	args := wire.GateUsageArgs{From: from, To: to, Bucket: sp.bucket}
	env.Conn.GateUsage(args, done(func(result wire.GateUsageResult) {
		u.filling.totals = result.Totals
		u.filling.buckets = columns(result)
	}))
	args.Group = "client"
	env.Conn.GateUsage(args, done(func(result wire.GateUsageResult) { u.filling.clients = shares(result) }))
	args.Group = "model"
	env.Conn.GateUsage(args, done(func(result wire.GateUsageResult) { u.filling.models = shares(result) }))
}

// retry reads again after a failure.
func (u *usage) retry(env *pages.Env) {
	if !u.loading {
		u.read(env)
	}
}

// columns folds every series of an ungrouped answer into one column per bucket.
func columns(result wire.GateUsageResult) []bucket {
	out := make([]bucket, len(result.Buckets))
	at := func(values []int64, i int) int64 {
		if i < len(values) {
			return values[i]
		}
		return 0
	}
	for i, start := range result.Buckets {
		out[i].start = start
		for _, s := range result.Series {
			out[i].requests += at(s.Requests, i)
			// a cache write is fresh input the provider also kept
			out[i].input += at(s.Input, i) + at(s.CacheWrite, i)
			out[i].output += at(s.Output, i)
			out[i].cached += at(s.CacheRead, i)
			out[i].saved += at(s.Saved, i)
		}
	}
	return out
}

// shares ranks the groups of an answer by the tokens they moved.
func shares(result wire.GateUsageResult) []share {
	sum := func(values []int64) (total int64) {
		for _, v := range values {
			total += v
		}
		return total
	}
	out := make([]share, 0, len(result.Series))
	var whole int64
	for _, s := range result.Series {
		tokens := sum(s.Input) + sum(s.CacheWrite) + sum(s.CacheRead) + sum(s.Output)
		if tokens == 0 {
			continue
		}
		out = append(out, share{key: s.Key, tokens: tokens})
		whole += tokens
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].tokens > out[j].tokens })
	for i := range out {
		out[i].part = float64(out[i].tokens) / float64(whole)
	}
	return out
}

// recent is what only the request rows can say about a range: the ledger's
// counters hold no median and no count of failovers.
type recent struct {
	// rows is how many answered requests of the range the figures rest on.
	rows int
	// medianMs is the median time to the first byte of those rows.
	medianMs  int
	failovers int
}

// recentOf reads the request rows the store keeps that fall in a range.
func recentOf(rows []wire.RequestRow, from, to int64) recent {
	var out recent
	waits := make([]int, 0, len(rows))
	for _, row := range rows {
		if row.Time < from || row.Time > to {
			continue
		}
		if row.Attempts > 1 {
			out.failovers++
		}
		if row.Status < 400 && row.TTFBMs > 0 {
			waits = append(waits, row.TTFBMs)
		}
	}
	out.rows = len(waits)
	if len(waits) > 0 {
		sort.Ints(waits)
		middle := len(waits) / 2
		out.medianMs = waits[middle]
		if len(waits)%2 == 0 {
			out.medianMs = (waits[middle-1] + waits[middle]) / 2
		}
	}
	return out
}

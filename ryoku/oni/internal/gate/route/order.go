package route

import (
	"math"
	"sort"
	"time"
)

// order is how an automatic list of candidates is ranked.
type order struct {
	mode Mode
	// light is Oni's own small work: the smallest local models first, then
	// the quickest hosted ones
	light bool
	// tier is the class the request needs; the list goes by distance from it
	tier string
}

func sortCandidates(list []candidate, o order) {
	sort.SliceStable(list, func(i, j int) bool { return o.before(list[i], list[j]) })
}

func (o order) before(a, b candidate) bool {
	switch {
	case o.light:
		if ar, br := lightRank(a), lightRank(b); ar != br {
			return ar < br
		}
		if a.local() {
			if ap, bp := paramsKey(a, true), paramsKey(b, true); ap != bp {
				return ap < bp
			}
			return a.e.place < b.e.place
		}
		return quicker(a, b)
	case o.mode == Local:
		// the person's own order of servers first; within one, the largest
		if a.e.place != b.e.place {
			return a.e.place < b.e.place
		}
		return paramsKey(a, false) < paramsKey(b, false)
	}
	if da, db := tierDistance(o.tier, a.class()), tierDistance(o.tier, b.class()); da != db {
		return da < db
	}
	// within a class, a model on this computer answers with no account and
	// no quota
	if a.local() != b.local() {
		return a.local()
	}
	if a.local() {
		if a.e.place != b.e.place {
			return a.e.place < b.e.place
		}
		// the smallest fits light work, the largest the rest
		fewest := o.tier == Light
		if ap, bp := paramsKey(a, fewest), paramsKey(b, fewest); ap != bp {
			return ap < bp
		}
	}
	if o.tier == Light || o.mode == Fast {
		return quicker(a, b)
	}
	return steadier(a, b)
}

// lightRank orders light work: local light models, other local models,
// then hosted ones.
func lightRank(c candidate) int {
	switch {
	case c.local() && c.class() == Light:
		return 0
	case c.local():
		return 1
	}
	return 2
}

// paramsKey sorts on parameter count, fewest or most first; an unknown
// count goes after every known one.
func paramsKey(c candidate, fewest bool) int64 {
	switch {
	case c.m.Params <= 0:
		return math.MaxInt64
	case fewest:
		return c.m.Params
	}
	return math.MaxInt64 - 1 - c.m.Params
}

// quicker ranks two models of one class by measured time to first token,
// in steps that double from 100 ms; steadier by time to the whole answer, in
// steps that double from 250 ms. One answer's timing is noisy, and a model
// that was a little quicker once must not take every request from one the
// table puts first. A model never measured counts as quick until it is.
func quicker(a, b candidate) bool {
	return timeStep(a, a.stat.TTFB, 100*time.Millisecond) < timeStep(b, b.stat.TTFB, 100*time.Millisecond)
}

func steadier(a, b candidate) bool {
	return timeStep(a, a.stat.Latency, 250*time.Millisecond) < timeStep(b, b.stat.Latency, 250*time.Millisecond)
}

// timeStep is the step a measured time falls in: 0 below first, then one
// more for each doubling.
func timeStep(c candidate, d, first time.Duration) int {
	if !c.hasStat {
		return 0
	}
	step := 0
	for limit := first; d >= limit && step < 16; limit *= 2 {
		step++
	}
	return step
}

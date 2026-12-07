package route

import (
	"math"
	"sort"
)

// order is how an automatic list of candidates is ranked.
type order struct {
	mode Mode
	// light is Oni's own small work: the smallest local models first, then
	// the quickest hosted ones
	light bool
}

func sortCandidates(list []candidate, o order) {
	sort.SliceStable(list, func(i, j int) bool { return o.before(list[i], list[j]) })
}

func (o order) before(a, b candidate) bool {
	if o.light {
		if ar, br := lightRank(a), lightRank(b); ar != br {
			return ar < br
		}
		if a.local() {
			if ap, bp := paramsKey(a, true), paramsKey(b, true); ap != bp {
				return ap < bp
			}
			return a.e.place < b.e.place
		}
		return remoteBefore(a, b, Fast)
	}
	// a model on this computer answers with no account and no quota
	if a.local() != b.local() {
		return a.local()
	}
	if a.local() {
		// the user's own order of servers first; within one, the size suits
		// the mode
		if a.e.place != b.e.place {
			return a.e.place < b.e.place
		}
		if o.mode == Fast && a.hasStat && b.hasStat && a.stat.TTFB != b.stat.TTFB {
			return a.stat.TTFB < b.stat.TTFB
		}
		fewest := o.mode == Fast
		return paramsKey(a, fewest) < paramsKey(b, fewest)
	}
	return remoteBefore(a, b, o.mode)
}

// lightRank orders light work: local models marked light, other local
// models, then hosted ones.
func lightRank(c candidate) int {
	switch {
	case c.local() && c.m.Light:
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

// remoteBefore ranks two hosted models: Fast by measured time to first
// token then speed, Smart by quality, Auto by quality then latency.
func remoteBefore(a, b candidate, mode Mode) bool {
	if mode == Fast {
		if a.hasStat != b.hasStat {
			return a.hasStat
		}
		if a.hasStat && a.stat.TTFB != b.stat.TTFB {
			return a.stat.TTFB < b.stat.TTFB
		}
		if a.m.SpeedRank != b.m.SpeedRank {
			return a.m.SpeedRank > b.m.SpeedRank
		}
		return a.m.QualityRank > b.m.QualityRank
	}
	if a.m.QualityRank != b.m.QualityRank {
		return a.m.QualityRank > b.m.QualityRank
	}
	if mode == Smart {
		return false
	}
	if a.hasStat != b.hasStat {
		return a.hasStat
	}
	return a.hasStat && a.stat.Latency < b.stat.Latency
}

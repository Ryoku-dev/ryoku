package demo

import (
	"math"
	"math/rand/v2"
	"sort"
	"time"

	"ryoku/oni/wire"
)

// usageHours is how far back the ledger goes: thirty days of hourly counters.
const usageHours = 30 * 24

// flow is one steady line of traffic: a client sending one kind of request
// that one model answers.
type flow struct {
	client, harness, protocol, requested, provider, model, reason string
	// weight is requests in a peak hour.
	weight        float64
	input, output int
	// cached is the share of input read from the provider's cache.
	cached      float64
	passthrough bool
}

type counter struct {
	requests, failures, input, output, cacheRead, cacheWrite, saved, ttfb int64
}

// usage is the hourly ledger: one row of counters per flow.
type usage struct {
	flows []flow
	// first is the unix hour of column 0.
	first int64
	hours [][]counter
	loc   *time.Location
}

var flows = []flow{
	{"claude", "claude", "anthropic", "claude-sonnet-4-5", "anthropic", "claude-sonnet-4-5", "Passed through to the harness's own provider.", 18, 22000, 1200, .85, true},
	{"claude", "claude", "anthropic", "claude-haiku-4-5", "cerebras", "llama3.1-8b", "light by rules (the harness asked for claude-haiku-4-5); first light model of the fast route", 10, 5200, 420, 0, false},
	{"omp", "omp", "responses", "oni/smart", "openrouter", "anthropic/claude-sonnet-4.5", "strong by route smart; first strong model of the smart route", 9, 14000, 900, .7, false},
	{"omp", "omp", "responses", "oni/auto", "cerebras", "gpt-oss-120b", "standard by decider:local Julia-1-Q8_0 (difficulty 2.2 of 4); first standard model in use", 14, 6000, 500, 0, false},
	{"omp", "omp", "responses", "oni/auto", "groq", "llama-3.3-70b-versatile", "This conversation keeps its model for 30 minutes.", 5, 4800, 380, 0, false},
	{"omp", "omp", "responses", "oni/local", "llamacpp", "qwen2.5-coder-7b-instruct-q4_k_m", "Only models on this machine may answer the local route.", 3, 3200, 300, 0, false},
	{"zed", "", "chat", "openrouter/qwen/qwen3-coder", "openrouter", "qwen/qwen3-coder", "The client named this model.", 4, 7400, 640, .3, false},
	{"zed", "", "chat", "oni/auto", "lab-box", "devstral-small-24b", "standard by rules (code, system or tool work); first standard model in use", 3, 3900, 310, 0, false},
}

// rhythm is the share of a peak hour each hour of the day carries: quiet at
// night, a morning and an afternoon of work, a smaller evening.
var rhythm = [24]float64{.04, .02, .01, .01, .01, .02, .06, .18, .45, .80, 1, .95, .60, .75, .95, 1, .90, .70, .45, .40, .50, .42, .25, .10}

func load(t time.Time) float64 {
	share := rhythm[t.Hour()]
	switch t.Weekday() {
	case time.Saturday:
		share *= .35
	case time.Sunday:
		share *= .25
	}
	// each day runs a little hot or cold
	day := hashOf(t.Format("2006-01-02"))
	return share * (.8 + float64(day%40)/100)
}

func sample(rng *rand.Rand, mean float64) int64 {
	if mean <= 0 {
		return 0
	}
	return int64(math.Max(0, math.Round(mean+math.Sqrt(mean)*rng.NormFloat64())))
}

func seedUsage(now time.Time) usage {
	rng := rand.New(rand.NewPCG(0x7573616765, 30))
	u := usage{flows: flows, loc: now.Location(), first: now.Unix()/3600 - usageHours + 1}
	u.hours = make([][]counter, len(flows))
	for f, fl := range flows {
		u.hours[f] = make([]counter, usageHours)
		for h := range usageHours {
			at := time.Unix((u.first+int64(h))*3600, 0).In(u.loc)
			mean := fl.weight * load(at)
			if h == usageHours-1 {
				mean *= float64(now.Unix()%3600) / 3600
			}
			u.hours[f][h] = fl.count(rng, sample(rng, mean))
		}
	}
	return u
}

// count is the counters n requests of this flow leave behind.
func (fl flow) count(rng *rand.Rand, n int64) counter {
	if n == 0 {
		return counter{}
	}
	fail := .015
	if fl.provider == "groq" {
		fail = .07
	}
	c := counter{requests: n, failures: sample(rng, float64(n)*fail)}
	c.failures = min(c.failures, n)
	jitter := .75 + rng.Float64()/2
	input := int64(float64(n) * float64(fl.input) * jitter)
	c.cacheRead = int64(float64(input) * fl.cached)
	c.cacheWrite = c.cacheRead / 12
	c.input = input - c.cacheRead
	c.output = int64(float64(n) * float64(fl.output) * (.75 + rng.Float64()/2))
	if !fl.passthrough {
		// about a tenth of what was sent, which is what the savers take off tool results in a working session
		c.saved = input * int64(8+rng.IntN(7)) / 100
	}
	c.ttfb = n * int64(240+rng.IntN(420))
	return c
}

// add counts one finished request.
func (u *usage) add(f int, row wire.RequestRow) {
	h := row.Time/1000/3600 - u.first
	if h < 0 || f < 0 || f >= len(u.hours) {
		return
	}
	for int(h) >= len(u.hours[f]) {
		for i := range u.hours {
			u.hours[i] = append(u.hours[i], counter{})
		}
	}
	c := &u.hours[f][h]
	c.requests++
	if row.Status >= 400 {
		c.failures++
	}
	c.input += int64(row.Input)
	c.output += int64(row.Output)
	c.cacheRead += int64(row.CacheRead)
	c.cacheWrite += int64(row.CacheWrite)
	c.saved += int64(row.Saved)
	c.ttfb += int64(row.TTFBMs)
}

// sent is what Oni sent one provider from a time up to another: requests,
// and the tokens in and out, as the daemon counts a provider's use.
func (u *usage) sent(provider string, from, to time.Time) wire.ProviderUse {
	var use wire.ProviderUse
	for f, fl := range u.flows {
		if fl.provider != provider {
			continue
		}
		for h, c := range u.hours[f] {
			at := (u.first + int64(h)) * 3600
			if at < from.Unix() || at > to.Unix() {
				continue
			}
			use.Requests += c.requests
			use.Tokens += c.input + c.output
		}
	}
	return use
}

// query sums the ledger into buckets and groups, as gate.usage asks.
func (u *usage) query(a wire.GateUsageArgs, now time.Time) (wire.GateUsageResult, error) {
	to, from := a.To, a.From
	if to == 0 {
		to = now.Unix()
	}
	if from == 0 {
		from = to - 24*3600
	}
	if from >= to {
		return wire.GateUsageResult{}, invalid("The window ends before it starts.")
	}
	var starts []int64
	switch a.Bucket {
	case "", "hour":
		for at := from / 3600 * 3600; at < to; at += 3600 {
			starts = append(starts, at)
		}
	case "day":
		day := time.Unix(from, 0).In(u.loc)
		day = time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, u.loc)
		for ; day.Unix() < to; day = day.AddDate(0, 0, 1) {
			starts = append(starts, day.Unix())
		}
	default:
		return wire.GateUsageResult{}, invalid("A bucket is an hour or a day.")
	}
	if len(starts) > 24*62 {
		return wire.GateUsageResult{}, wire.NewError(wire.CodeTooLarge, "That window has too many buckets. Ask for days instead of hours.")
	}
	key := func(fl flow) string { return "all" }
	switch a.Group {
	case "", "none":
	case "client":
		key = func(fl flow) string { return fl.client }
	case "provider":
		key = func(fl flow) string { return fl.provider }
	case "model":
		key = func(fl flow) string { return fl.provider + "/" + fl.model }
	default:
		return wire.GateUsageResult{}, invalid("Usage is grouped by client, provider or model, or not at all.")
	}
	n := len(starts)
	series := map[string]*wire.Series{}
	var order []string
	var totals wire.Totals
	for f, fl := range u.flows {
		k := key(fl)
		s := series[k]
		if s == nil {
			s = &wire.Series{
				Key: k, Requests: make([]int64, n), Failures: make([]int64, n), Input: make([]int64, n), Output: make([]int64, n),
				CacheRead: make([]int64, n), CacheWrite: make([]int64, n), Saved: make([]int64, n), TTFBMs: make([]int64, n),
			}
			series[k] = s
			order = append(order, k)
		}
		for h, c := range u.hours[f] {
			at := (u.first + int64(h)) * 3600
			if at+3600 <= from || at >= to || c.requests == 0 {
				continue
			}
			b := sort.Search(n, func(i int) bool { return starts[i] > at }) - 1
			if b < 0 {
				continue
			}
			s.Requests[b] += c.requests
			s.Failures[b] += c.failures
			s.Input[b] += c.input
			s.Output[b] += c.output
			s.CacheRead[b] += c.cacheRead
			s.CacheWrite[b] += c.cacheWrite
			s.Saved[b] += c.saved
			s.TTFBMs[b] += c.ttfb
			totals.Requests += c.requests
			totals.Failures += c.failures
			totals.Input += c.input
			totals.Output += c.output
			totals.CacheRead += c.cacheRead
			totals.CacheWrite += c.cacheWrite
			totals.Saved += c.saved
			totals.TTFBMs += c.ttfb
		}
	}
	// time to first byte travels as a mean, the sums were only for adding up
	out := wire.GateUsageResult{Buckets: make([]int64, n), Series: make([]wire.Series, 0, len(order))}
	for i, at := range starts {
		out.Buckets[i] = at * 1000
	}
	volume := map[string]int64{}
	for _, k := range order {
		s := series[k]
		for b := range s.TTFBMs {
			volume[k] += s.Requests[b]
			if s.Requests[b] > 0 {
				s.TTFBMs[b] /= s.Requests[b]
			}
		}
		out.Series = append(out.Series, *s)
	}
	sort.SliceStable(out.Series, func(i, j int) bool { return volume[out.Series[i].Key] > volume[out.Series[j].Key] })
	if totals.Requests > 0 {
		totals.TTFBMs /= totals.Requests
	}
	out.Totals = totals
	return out, nil
}

// pickFlow chooses a flow by weight.
func (d *Daemon) pickFlow() int {
	total := 0.0
	for _, fl := range d.gate.usage.flows {
		total += fl.weight
	}
	roll := d.rng.Float64() * total
	for f, fl := range d.gate.usage.flows {
		if roll -= fl.weight; roll < 0 {
			return f
		}
	}
	return 0
}

// makeRow is one finished request of flow f at time t.
func (d *Daemon) makeRow(f int, t time.Time) wire.RequestRow {
	fl, rng := d.gate.usage.flows[f], d.rng
	input := int(float64(fl.input) * (.4 + rng.Float64()*1.3))
	read := int(float64(input) * fl.cached)
	row := wire.RequestRow{
		ID: d.id("req"), Time: ms(t), Client: fl.client, Harness: fl.harness, Protocol: fl.protocol,
		Requested: fl.requested, Provider: fl.provider, Model: fl.model, Reason: fl.reason,
		Attempts: 1, Status: 200, Input: input - read, Output: int(float64(fl.output) * (.3 + rng.Float64()*1.6)),
		CacheRead: read, CacheWrite: read / 12, TTFBMs: 180 + rng.IntN(640), Stream: true, Passthrough: fl.passthrough,
	}
	row.DurationMs = row.TTFBMs + row.Output*(4+rng.IntN(9))
	if !fl.passthrough {
		row.Saved = input * (8 + rng.IntN(7)) / 100
	}
	switch roll := rng.Float64(); {
	case roll < .025:
		row.Status, row.Output, row.Error = 502, 0, "The provider closed the stream before it answered."
		row.DurationMs = row.TTFBMs
	case roll < .07 && !fl.passthrough:
		row.Attempts = 2
		row.Reason = "Failed over after a rate limit at the first candidate."
	}
	return row
}

// seedRows fills the recent-request ring backwards from now, denser when the
// day is busy.
func (d *Daemon) seedRows(now time.Time) []wire.RequestRow {
	peak := 0.0
	for _, fl := range d.gate.usage.flows {
		peak += fl.weight
	}
	rows := make([]wire.RequestRow, 0, 320)
	at := now.Add(-20 * time.Second)
	for len(rows) < cap(rows) {
		rows = append(rows, d.makeRow(d.pickFlow(), at))
		perHour := math.Max(peak*load(at), 1.5)
		gap := time.Duration(d.rng.ExpFloat64() * float64(time.Hour) / perHour)
		at = at.Add(-min(gap, 50*time.Minute))
	}
	return rows
}

// finish records one request that just ended and tells the subscribers.
// Call it with the lock held.
func (d *Daemon) finish(f int) wire.RequestRow {
	row := d.makeRow(f, d.now())
	g := &d.gate
	g.rows = append([]wire.RequestRow{row}, g.rows[:min(len(g.rows), rowRing-1)]...)
	g.usage.add(f, row)
	for i := range g.clients {
		if g.clients[i].ID == row.Client {
			g.clients[i].LastUsed = row.Time
		}
	}
	d.send(wire.TopicUsage, row)
	// the timeline hears of the request as it finishes, not at its next poll
	d.tellRequests()
	if row.Status >= 400 {
		d.record(wire.Entry{
			Kind: "gate", Title: "Request failed", Detail: row.Provider + "/" + row.Model, Outcome: "failed",
			Ref: row.ID, DurationMs: row.DurationMs, Fields: map[string]string{"client": row.Client, "status": "502"},
		})
	}
	return row
}

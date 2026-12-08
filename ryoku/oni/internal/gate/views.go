package gate

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"ryoku/oni/internal/gate/catalog"
	"ryoku/oni/internal/gate/ledger"
	"ryoku/oni/internal/gate/route"
	"ryoku/oni/wire"
)

// Model list paging.
const (
	defaultPage = 100
	maxPage     = 1000
)

// Abilities a model search may ask for.
var abilities = map[string]func(m wire.Model) bool{
	"tools":     func(m wire.Model) bool { return m.Tools },
	"vision":    func(m wire.Model) bool { return m.Vision },
	"reasoning": func(m wire.Model) bool { return m.Reasoning },
	"local":     func(m wire.Model) bool { return m.Local },
	"available": func(m wire.Model) bool { return m.Available },
	"favourite": func(m wire.Model) bool { return m.Favourite },
	"free":      func(m wire.Model) bool { return m.Tier != catalog.TierPaid },
	"light":     func(m wire.Model) bool { return m.Class == catalog.ClassLight },
	"standard":  func(m wire.Model) bool { return m.Class == catalog.ClassStandard },
	"strong":    func(m wire.Model) bool { return m.Class == catalog.ClassStrong },
}

// Models are one page of the models that match a search.
func (g *Gate) Models(ctx context.Context, args wire.GateModelsArgs) (wire.GateModelsResult, error) {
	if args.IDs != nil {
		return g.modelsByID(ctx, args)
	}
	for _, a := range args.Abilities {
		if abilities[a] == nil {
			return wire.GateModelsResult{}, invalid(fmt.Sprintf("%q is not an ability a model search knows: use tools, vision, reasoning, local, available, favourite, free, light, standard or strong.", a))
		}
	}
	limit := args.Limit
	if limit <= 0 {
		limit = defaultPage
	}
	limit = min(limit, maxPage)
	offset := max(args.Offset, 0)
	favourites := g.Favourites()
	query := strings.ToLower(strings.TrimSpace(args.Query))
	var matched []wire.Model
	for _, v := range g.router.Models(ctx, args.Refresh) {
		if args.Provider != "" && v.Provider != args.Provider {
			continue
		}
		if query != "" && !slices.ContainsFunc([]string{v.ID, v.Name, v.DisplayName, v.ProviderName}, func(s string) bool { return strings.Contains(strings.ToLower(s), query) }) {
			continue
		}
		m := wireModel(v, slices.Contains(favourites, v.ID))
		if slices.ContainsFunc(args.Abilities, func(a string) bool { return !abilities[a](m) }) {
			continue
		}
		matched = append(matched, m)
	}
	result := wire.GateModelsResult{Models: []wire.Model{}, Total: len(matched)}
	if offset < len(matched) {
		result.Models = matched[offset:min(offset+limit, len(matched))]
	}
	return result, nil
}

// maxIDs bounds one lookup of models by id.
const maxIDs = 64

// modelsByID are exactly the models named, in the order named, leaving out
// ids no provider lists; the search filters do not apply.
func (g *Gate) modelsByID(ctx context.Context, args wire.GateModelsArgs) (wire.GateModelsResult, error) {
	if len(args.IDs) > maxIDs {
		return wire.GateModelsResult{}, invalid(fmt.Sprintf("Ask for at most %d models by id at once.", maxIDs))
	}
	views := make(map[string]route.ModelView)
	for _, v := range g.router.Models(ctx, args.Refresh) {
		if slices.Contains(args.IDs, v.ID) {
			views[v.ID] = v
		}
	}
	favourites := g.Favourites()
	result := wire.GateModelsResult{Models: []wire.Model{}}
	seen := make(map[string]bool, len(args.IDs))
	for _, id := range args.IDs {
		if v, ok := views[id]; ok && !seen[id] {
			seen[id] = true
			result.Models = append(result.Models, wireModel(v, slices.Contains(favourites, id)))
		}
	}
	result.Total = len(result.Models)
	return result, nil
}

func wireModel(v route.ModelView, favourite bool) wire.Model {
	m := wire.Model{
		ID: v.ID, Provider: v.Provider, Name: v.Name, DisplayName: v.DisplayName, ProviderName: v.ProviderName,
		Tier: v.Tier, Params: params(v.Params), Reason: v.Reason, VisionBy: v.VisionBy,
		Context: v.Context, Class: v.Class, ClassBy: v.ClassBy, Tools: v.Tools, ToolsKnown: v.ToolsKnown, ToolsBy: v.ToolsBy,
		Vision: v.Vision, Reasoning: v.Reasoning, Local: v.Tier == catalog.TierLocal, Favourite: favourite, Available: v.Available,
	}
	if !v.ToolsTested.IsZero() {
		m.ToolsTested = v.ToolsTested.UnixMilli()
	}
	return m
}

// params is a parameter count as people write it, such as 7B.
func params(n int64) string {
	switch {
	case n <= 0:
		return ""
	case n >= 1_000_000_000:
		return strings.TrimSuffix(strconv.FormatFloat(float64(n)/1e9, 'f', 1, 64), ".0") + "B"
	case n >= 1_000_000:
		return strings.TrimSuffix(strconv.FormatFloat(float64(n)/1e6, 'f', 1, 64), ".0") + "M"
	}
	return strconv.FormatInt(n, 10)
}

// Usage is the counters over a window, bucketed and grouped as asked.
func (g *Gate) Usage(args wire.GateUsageArgs) (wire.GateUsageResult, error) {
	to := g.now()
	if args.To > 0 {
		to = time.Unix(args.To, 0)
	}
	from := to.Add(-24 * time.Hour)
	if args.From > 0 {
		from = time.Unix(args.From, 0)
	}
	if !from.Before(to) {
		return wire.GateUsageResult{}, invalid("A usage window must start before it ends.")
	}
	bucket := ledger.Hour
	switch args.Bucket {
	case "", "hour":
	case "day":
		bucket = ledger.Day
	default:
		return wire.GateUsageResult{}, invalid(fmt.Sprintf("%q is not a bucket: use hour or day.", args.Bucket))
	}
	groups := map[string]ledger.Group{"": ledger.None, "none": ledger.None, "client": ledger.Client, "provider": ledger.Provider, "model": ledger.Model}
	group, ok := groups[args.Group]
	if !ok {
		return wire.GateUsageResult{}, invalid(fmt.Sprintf("%q is not a grouping: use none, client, provider or model.", args.Group))
	}
	report, err := g.ledger.Usage(from, to, bucket, group)
	if err != nil {
		return wire.GateUsageResult{}, invalid(err.Error())
	}
	out := wire.GateUsageResult{Buckets: make([]int64, len(report.Starts)), Series: make([]wire.Series, 0, len(report.Series))}
	for i, start := range report.Starts {
		out.Buckets[i] = start.UnixMilli()
	}
	var total ledger.Counts
	for _, s := range report.Series {
		series := wire.Series{Key: s.Name}
		for _, p := range s.Points {
			total.Add(p)
			series.Requests = append(series.Requests, p.Requests)
			series.Failures = append(series.Failures, p.Failures)
			series.Input = append(series.Input, p.Input)
			series.Output = append(series.Output, p.Output)
			series.CacheRead = append(series.CacheRead, p.CacheRead)
			series.CacheWrite = append(series.CacheWrite, p.CacheWrite)
			series.Saved = append(series.Saved, p.Saved)
			series.TTFBMs = append(series.TTFBMs, average(p.TTFBSum, p.TTFBCount))
		}
		out.Series = append(out.Series, series)
	}
	out.Totals = wire.Totals{
		Requests: total.Requests, Failures: total.Failures, Input: total.Input, Output: total.Output,
		CacheRead: total.CacheRead, CacheWrite: total.CacheWrite, Saved: total.Saved, TTFBMs: average(total.TTFBSum, total.TTFBCount),
	}
	return out, nil
}

func average(sum, count int64) int64 {
	if count == 0 {
		return 0
	}
	return sum / count
}

// Requests are the latest request rows before a time, newest first.
func (g *Gate) Requests(args wire.GateRequestsArgs) (wire.GateRequestsResult, error) {
	limit := args.Limit
	if limit <= 0 {
		limit = defaultPage
	}
	var before time.Time
	if args.Before > 0 {
		before = time.UnixMilli(args.Before)
	}
	rows, err := g.ledger.Recent(min(limit, ledger.RecentCap), before)
	if err != nil {
		return wire.GateRequestsResult{}, err
	}
	out := wire.GateRequestsResult{Rows: make([]wire.RequestRow, 0, len(rows))}
	names := g.names()
	for _, row := range rows {
		out.Rows = append(out.Rows, g.wireRow(row, names))
	}
	return out, nil
}

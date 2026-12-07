package route

import (
	"slices"
	"time"

	"ryoku/oni/internal/gate/ledger"
)

// documented is one published free limit: Limit of Unit per Span.
type documented struct {
	span  string
	unit  string
	limit int64
}

// documentedLimits are the free limits the two MIT-licensed lists the
// built-in table comes from publish for providers that report none live:
// github.com/open-free-llm-api/awesome-freellm-apis (README "Rate Limit"
// column and status.json) and github.com/nejib1/Free-LLM (README provider
// directory), as of November 2026. Limits per hour, per second or in
// provider units such as Cloudflare neurons have no window here and are left
// out; a live figure for the same window always wins.
var documentedLimits = map[string][]documented{
	"nvidia":     {{ledger.SpanMinute, ledger.UnitRequests, 40}},
	"modelscope": {{ledger.SpanDay, ledger.UnitRequests, 2000}},
	"openrouter": {
		{ledger.SpanMinute, ledger.UnitRequests, 20},
		{ledger.SpanDay, ledger.UnitRequests, 50},
	},
	"groq": {
		{ledger.SpanMinute, ledger.UnitRequests, 30},
		{ledger.SpanDay, ledger.UnitRequests, 1000},
	},
	"mistral": {{ledger.SpanMinute, ledger.UnitTokens, 500000}},
	"cohere": {
		{ledger.SpanMinute, ledger.UnitRequests, 20},
		{ledger.SpanMonth, ledger.UnitRequests, 1000},
	},
	"aion": {
		{ledger.SpanMinute, ledger.UnitRequests, 15},
		{ledger.SpanDay, ledger.UnitTokens, 20000},
	},
	"cerebras": {{ledger.SpanDay, ledger.UnitTokens, 1000000}},
	"sambanova": {
		{ledger.SpanMinute, ledger.UnitRequests, 20},
		{ledger.SpanDay, ledger.UnitRequests, 20},
		{ledger.SpanDay, ledger.UnitTokens, 200000},
	},
	"agnes": {{ledger.SpanMinute, ledger.UnitRequests, 30}},
	"llm7": {
		{ledger.SpanMinute, ledger.UnitRequests, 60},
		{ledger.SpanDay, ledger.UnitTokens, 100000},
	},
	"ovh": {{ledger.SpanMinute, ledger.UnitRequests, 2}},
}

// Limits is what is known of a provider's allowance: per span and unit the
// latest live window, refilled once its reset has passed, then the
// documented limits no live window covers, and what Oni sent there today
// and this month (UTC).
type Limits struct {
	Windows []ledger.Window
	Today   Use
	Month   Use
}

// Use is what was sent to a provider over a span.
type Use struct {
	Requests int64
	Tokens   int64
}

// limitWindows are a provider's windows at now from what its answers said.
func limitWindows(providerID string, kept []ledger.Window, now time.Time) []ledger.Window {
	windows := slices.Clone(kept)
	for i := range windows {
		w := &windows[i]
		if w.Reset != nil && !now.Before(*w.Reset) && w.Limit > 0 {
			full := w.Limit
			w.Remaining, w.Reset = &full, nil
		}
	}
	for _, d := range documentedLimits[providerID] {
		if !slices.ContainsFunc(windows, func(w ledger.Window) bool { return w.Span == d.span && w.Unit == d.unit }) {
			windows = append(windows, ledger.Window{Span: d.span, Unit: d.unit, Limit: d.limit, Source: ledger.FromDocumented})
		}
	}
	ledger.SortWindows(windows)
	return windows
}

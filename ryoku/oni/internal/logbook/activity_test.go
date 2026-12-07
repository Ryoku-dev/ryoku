package logbook

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"ryoku/oni/wire"
)

// pageRows serves rows (newest first) the way the control role pages them:
// up to limit rows older than before, zero meaning now.
func pageRows[T any](rows []T, at func(T) int64) func(int, int64) []T {
	return func(limit int, before int64) []T {
		out := []T{}
		for _, r := range rows {
			if before > 0 && at(r) >= before {
				continue
			}
			if len(out) == limit {
				break
			}
			out = append(out, r)
		}
		return out
	}
}

func timelineLog(t *testing.T) *Log {
	t.Helper()
	gate := []wire.RequestRow{
		{ID: "g6", Time: 6000, Provider: "openrouter", Requested: "oni/auto", Model: "qwen", Status: 200},
		{ID: "g3", Time: 3000, Provider: "anthropic", Requested: "oni/smart", Status: 529, Error: "upstream fault"},
		{ID: "g2", Time: 2000, Requested: "oni/local", Error: "no provider answered"},
	}
	kura := []wire.KuraEvent{
		{Time: 7000, Item: "GITHUB_TOKEN", Kind: "use", Target: "api.github.com", Verdict: "once", Outcome: "ok"},
		{Time: 4000, Kind: "unlock", Outcome: "ok"},
	}
	l := openLog(t, Options{
		Now:        func() time.Time { return time.UnixMilli(10000) },
		GateRows:   pageRows(gate, func(r wire.RequestRow) int64 { return r.Time }),
		KuraEvents: pageRows(kura, func(e wire.KuraEvent) int64 { return e.Time }),
		Names: func(id string) string {
			if id == "claude" {
				return "Claude Code"
			}
			return ""
		},
	})
	l.Record(Record{Time: time.UnixMilli(1000), Op: wire.OpAsk, Harness: "claude", Request: "hello", OK: true})
	l.Record(Record{Time: time.UnixMilli(3000), Op: wire.OpTool, Args: []string{"exec", "ls"}, OK: true})
	l.Record(Record{Time: time.UnixMilli(5000), Op: wire.OpHarnessConnect, Args: wire.IDArgs{ID: "omp"}, OK: false, Error: "omp is not installed"})
	return l
}

func titles(entries []wire.Entry) []string {
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.Title
	}
	return out
}

func TestActivityMergesNewestFirstWithPlainTitles(t *testing.T) {
	l := timelineLog(t)
	entries, more := l.Activity(wire.ActivityListArgs{})
	want := []string{
		"Used GITHUB_TOKEN for api.github.com",
		"Model request to openrouter",
		"Connected a harness",
		"Unlocked Kura",
		"Ran a command",
		"Model request to anthropic",
		"Model request that no provider answered",
		"Asked Claude Code",
	}
	if more || !slices.Equal(titles(entries), want) {
		t.Fatalf("got %q (more %v), want %q", titles(entries), more, want)
	}
	for i := 1; i < len(entries); i++ {
		if entries[i].Time > entries[i-1].Time {
			t.Fatalf("not newest first at %d", i)
		}
	}
	byTitle := map[string]wire.Entry{}
	for _, e := range entries {
		byTitle[e.Title] = e
	}
	if e := byTitle["Model request to anthropic"]; e.Outcome != "failed" || e.Kind != KindModel || e.Ref != "g3" {
		t.Fatalf("failed model request %+v", e)
	}
	if e := byTitle["Model request to openrouter"]; e.Outcome != "ok" || e.Detail != "oni/auto answered by qwen" {
		t.Fatalf("model request %+v", e)
	}
	if e := byTitle["Connected a harness"]; e.Outcome != "failed" || e.Fields["error"] != "omp is not installed" || e.Kind != KindControl {
		t.Fatalf("control entry %+v", e)
	}
	if e := byTitle["Used GITHUB_TOKEN for api.github.com"]; e.Kind != KindKura || e.Outcome != "ok" {
		t.Fatalf("kura entry %+v", e)
	}
	ids := map[string]bool{}
	for _, e := range entries {
		if e.ID == "" || ids[e.ID] {
			t.Fatalf("missing or repeated id %q", e.ID)
		}
		ids[e.ID] = true
	}
	again, _ := l.Activity(wire.ActivityListArgs{})
	for i := range entries {
		if again[i].ID != entries[i].ID {
			t.Fatal("entry ids are not stable between reads")
		}
	}
}

func TestActivityFilters(t *testing.T) {
	l := timelineLog(t)
	entries, _ := l.Activity(wire.ActivityListArgs{Kinds: []string{KindModel}})
	if len(entries) != 3 {
		t.Fatalf("model entries %q", titles(entries))
	}
	entries, _ = l.Activity(wire.ActivityListArgs{Kinds: []string{KindAsk, KindKura}})
	if !slices.Equal(titles(entries), []string{"Used GITHUB_TOKEN for api.github.com", "Unlocked Kura", "Asked Claude Code"}) {
		t.Fatalf("ask and kura entries %q", titles(entries))
	}
	entries, _ = l.Activity(wire.ActivityListArgs{Query: "GitHub"})
	if !slices.Equal(titles(entries), []string{"Used GITHUB_TOKEN for api.github.com"}) {
		t.Fatalf("search %q", titles(entries))
	}
	entries, _ = l.Activity(wire.ActivityListArgs{Query: "upstream fault"})
	if !slices.Equal(titles(entries), []string{"Model request to anthropic"}) {
		t.Fatalf("search in fields %q", titles(entries))
	}
	entries, _ = l.Activity(wire.ActivityListArgs{Before: 3000})
	if !slices.Equal(titles(entries), []string{"Model request that no provider answered", "Asked Claude Code"}) {
		t.Fatalf("before %q", titles(entries))
	}
}

func TestActivityPagingMissesNothing(t *testing.T) {
	l := timelineLog(t)
	full, _ := l.Activity(wire.ActivityListArgs{})
	for limit := 2; limit <= 4; limit++ {
		var got []wire.Entry
		before := int64(0)
		for pages := 0; ; pages++ {
			if pages > 20 {
				t.Fatalf("limit %d: paging does not end", limit)
			}
			page, more := l.Activity(wire.ActivityListArgs{Limit: limit, Before: before})
			if len(page) == 0 && more {
				t.Fatalf("limit %d: empty page with more", limit)
			}
			got = append(got, page...)
			if !more {
				break
			}
			before = page[len(page)-1].Time
		}
		if !slices.Equal(titles(got), titles(full)) {
			t.Fatalf("limit %d: pages gave %q, want %q", limit, titles(got), titles(full))
		}
	}
}

func TestActivityPageNeverSplitsAMillisecond(t *testing.T) {
	l := timelineLog(t)
	// entries 5 and 6 share 3000 ms; a page of 5 would split them
	page, more := l.Activity(wire.ActivityListArgs{Limit: 5})
	if !more || len(page) != 4 || page[3].Time != 4000 {
		t.Fatalf("page %q (more %v)", titles(page), more)
	}
}

func TestActivityReadsLongPagedSourcesAcrossBatches(t *testing.T) {
	rows := make([]wire.RequestRow, 0, 450)
	for i := range 450 {
		// three rows per millisecond, so batch edges fall inside one
		rows = append(rows, wire.RequestRow{ID: fmt.Sprint(i), Time: int64(100000 - i/3), Provider: "p", Status: 200})
	}
	l := openLog(t, Options{GateRows: pageRows(rows, func(r wire.RequestRow) int64 { return r.Time })})
	entries, more := l.Activity(wire.ActivityListArgs{Limit: MaxPage})
	if more || len(entries) != len(rows) {
		t.Fatalf("%d of %d rows (more %v)", len(entries), len(rows), more)
	}
	for i, e := range entries {
		if e.Ref != rows[i].ID {
			t.Fatalf("row %d is %s, want %s", i, e.Ref, rows[i].ID)
		}
	}
}

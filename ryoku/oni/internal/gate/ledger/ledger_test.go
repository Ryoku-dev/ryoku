package ledger

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"go.etcd.io/bbolt"
)

func openAt(t *testing.T, path string) *DB {
	t.Helper()
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func open(t *testing.T) *DB {
	t.Helper()
	return openAt(t, filepath.Join(t.TempDir(), "gate", "ledger.db"))
}

// Hour and day series start at the bucket holding from, carry one point per
// bucket in UTC with zeros where nothing was counted, and split by the
// group asked for.
func TestUsageSeriesAlignAcrossHoursAndDays(t *testing.T) {
	db := open(t)
	day1 := time.Date(2026, 11, 9, 23, 20, 0, 0, time.UTC)
	count := func(at time.Time, client, provider, model string, c Counts) {
		t.Helper()
		if err := db.Count(at, Key{Client: client, Provider: provider, Model: model}, c); err != nil {
			t.Fatal(err)
		}
	}
	count(day1, "claude", "groq", "llama", Counts{Requests: 1, Input: 100, Output: 10})
	count(day1.Add(10*time.Minute), "claude", "groq", "llama", Counts{Requests: 1, Failures: 1})
	count(day1.Add(2*time.Hour), "codex", "groq", "kimi", Counts{Requests: 2, Input: 5, TTFBSum: 300, TTFBCount: 2})
	// a local time zone must not move the hour
	count(time.Date(2026, 11, 10, 2, 0, 0, 0, time.FixedZone("here", 2*60*60)), "codex", "local", "small", Counts{Requests: 1})
	count(day1.Add(-48*time.Hour), "claude", "groq", "llama", Counts{Requests: 9})

	from := time.Date(2026, 11, 9, 22, 45, 0, 0, time.UTC)
	hours, err := db.Usage(from, from.Add(4*time.Hour), Hour, None)
	if err != nil {
		t.Fatal(err)
	}
	if len(hours.Starts) != 5 || !hours.Starts[0].Equal(time.Date(2026, 11, 9, 22, 0, 0, 0, time.UTC)) || len(hours.Series) != 1 {
		t.Fatalf("hours = %+v", hours)
	}
	points := hours.Series[0].Points
	// the bucket holding to counts too: 22:45 to 02:45 is five hours
	want := []int64{0, 2, 1, 2, 0}
	for i, p := range points {
		if p.Requests != want[i] {
			t.Fatalf("hour %d has %d requests, want %d (%+v)", i, p.Requests, want[i], points)
		}
	}
	if points[1].Input != 100 || points[1].Failures != 1 || points[3].TTFBSum != 300 {
		t.Fatalf("hour sums = %+v", points)
	}

	days, err := db.Usage(day1, day1.Add(24*time.Hour), Day, Provider)
	if err != nil {
		t.Fatal(err)
	}
	if len(days.Starts) != 2 || !days.Starts[1].Equal(time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("day starts = %v", days.Starts)
	}
	if len(days.Series) != 2 || days.Series[0].Name != "groq" || days.Series[1].Name != "local" {
		t.Fatalf("day series = %+v", days.Series)
	}
	groq, local := days.Series[0].Points, days.Series[1].Points
	if groq[0].Requests != 2 || groq[1].Requests != 2 || local[0].Requests != 0 || local[1].Requests != 1 {
		t.Fatalf("groq %+v, local %+v", groq, local)
	}

	models, err := db.Usage(day1, day1.Add(24*time.Hour), Day, Model)
	if err != nil {
		t.Fatal(err)
	}
	clients, err := db.Usage(day1, day1.Add(24*time.Hour), Day, Client)
	if err != nil {
		t.Fatal(err)
	}
	if len(models.Series) != 3 || models.Series[0].Name != "groq/kimi" || len(clients.Series) != 2 || clients.Series[1].Name != "codex" || clients.Series[1].Points[1].Requests != 3 {
		t.Fatalf("models %+v, clients %+v", models.Series, clients.Series)
	}

	empty, err := db.Usage(from, from, Hour, None)
	if err != nil || len(empty.Starts) != 0 || len(empty.Series) != 1 || len(empty.Series[0].Points) != 0 {
		t.Fatalf("an empty span = %+v, %v", empty, err)
	}
	if _, err := db.Usage(from, from.AddDate(2, 0, 0), Hour, None); err == nil {
		t.Fatal("two years of hours was not refused")
	}
}

// The ledger keeps the newest RecentCap rows, gives them newest first, and
// pages back by time.
func TestRecentKeepsTheNewestRows(t *testing.T) {
	db := open(t)
	start := time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC)
	for i := range RecentCap + 5 {
		if err := db.Append(Row{Time: start.Add(time.Duration(i) * time.Second), Client: "c", Attempts: i, Status: "ok"}); err != nil {
			t.Fatal(err)
		}
	}
	all, err := db.Recent(0, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != RecentCap || all[0].Attempts != RecentCap+4 || all[len(all)-1].Attempts != 5 {
		t.Fatalf("kept %d rows, newest %d, oldest %d", len(all), all[0].Attempts, all[len(all)-1].Attempts)
	}
	page, err := db.Recent(3, start.Add(10*time.Second))
	if err != nil || len(page) != 3 || page[0].Attempts != 9 || page[2].Attempts != 7 {
		t.Fatalf("page = %+v, %v", page, err)
	}
}

// Rests survive a restart, end on their own, and clearing a provider ends
// its rests and its models' but no other provider's.
func TestCooldownsPersistExpireAndClear(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger.db")
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	first, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []Cooldown{
		{Provider: "groq", Until: now.Add(time.Hour), Reason: "bad key"},
		{Provider: "groq", Model: "llama", Until: now.Add(2 * time.Hour), Reason: "rate limit"},
		{Provider: "groq-two", Model: "x", Until: now.Add(time.Hour), Reason: "model missing"},
		{Provider: "old", Until: now.Add(-time.Minute), Reason: "upstream fault"},
	} {
		if err := first.SetCooldown(c); err != nil {
			t.Fatal(err)
		}
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	db := openAt(t, path)
	if rest, ok, err := db.ProviderCooldown("groq", now); err != nil || !ok || rest.Reason != "bad key" {
		t.Fatalf("provider rest = %+v, %v, %v", rest, ok, err)
	}
	models, err := db.ModelCooldowns("groq", now)
	if err != nil || len(models) != 1 || models["llama"].Reason != "rate limit" {
		t.Fatalf("model rests = %+v, %v", models, err)
	}
	if _, ok, _ := db.ProviderCooldown("old", now); ok {
		t.Fatal("an ended rest still holds")
	}
	if all, _ := db.Cooldowns(now); len(all) != 3 {
		t.Fatalf("rests in force = %+v", all)
	}
	if err := db.ClearCooldowns("groq"); err != nil {
		t.Fatal(err)
	}
	all, _ := db.Cooldowns(now)
	if len(all) != 1 || all[0].Provider != "groq-two" {
		t.Fatalf("after clearing groq: %+v", all)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("ledger mode %v, %v", info.Mode().Perm(), err)
	}
}

// Ending rests by reason ends only those, of providers and of models alike,
// and names each provider that had one once.
func TestEndRestsByReason(t *testing.T) {
	db := open(t)
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	for _, c := range []Cooldown{
		{Provider: "groq", Until: now.Add(time.Hour), Reason: "bad key"},
		{Provider: "groq", Model: "llama", Until: now.Add(time.Hour), Reason: "bad key"},
		{Provider: "mistral", Until: now.Add(time.Hour), Reason: "bad key"},
		{Provider: "cerebras", Until: now.Add(time.Hour), Reason: "rate limit"},
		{Provider: "groq", Model: "qwen", Until: now.Add(time.Hour), Reason: "model missing"},
	} {
		if err := db.SetCooldown(c); err != nil {
			t.Fatal(err)
		}
	}
	ended, err := db.EndRests("bad key")
	if err != nil || !slices.Equal(ended, []string{"groq", "mistral"}) {
		t.Fatalf("ended %v, %v", ended, err)
	}
	all, _ := db.Cooldowns(now)
	var left []string
	for _, c := range all {
		left = append(left, c.Provider+"/"+c.Model+" "+c.Reason)
	}
	slices.Sort(left)
	if !slices.Equal(left, []string{"cerebras/ rate limit", "groq/qwen model missing"}) {
		t.Fatalf("left %v", left)
	}
	if ended, err := db.EndRests("bad key"); err != nil || len(ended) != 0 {
		t.Fatalf("a second end found %v, %v", ended, err)
	}
}

// A row keeps every fact it was given across a reopen.
func TestRowKeepsItsFacts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger.db")
	first, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	row := Row{Time: time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC), Client: "c", Status: "ok", Stream: true, Saved: 4096, TTFB: 250 * time.Millisecond, Passthrough: true}
	if err := first.Append(row); err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	rows, err := openAt(t, path).Recent(1, time.Time{})
	if err != nil || len(rows) != 1 || rows[0] != row {
		t.Fatalf("rows %+v, %v", rows, err)
	}
}

// A provider's latest answer replaces the windows it names and keeps the
// others; they are given minute first.
func TestLimitsReplaceWhatTheLatestAnswerNamed(t *testing.T) {
	db := open(t)
	n := func(v int64) *int64 { return &v }
	if err := db.ObserveLimits("groq", []Window{
		{Span: SpanDay, Unit: UnitRequests, Limit: 1000, Remaining: n(10), Source: FromHeaders},
		{Span: SpanMinute, Unit: UnitTokens, Limit: 6000, Remaining: n(1), Source: FromHeaders},
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.ObserveLimits("groq", []Window{{Span: SpanDay, Unit: UnitRequests, Limit: 1000, Remaining: n(9), Source: FromHeaders}}); err != nil {
		t.Fatal(err)
	}
	windows, err := db.Limits("groq")
	if err != nil || len(windows) != 2 || windows[0].Span != SpanMinute || *windows[1].Remaining != 9 {
		t.Fatalf("windows = %+v, %v", windows, err)
	}
}

// A tools test outlives a restart and stands for a day; a later test of the
// same model replaces it. The balances an older Oni kept are dropped.
func TestToolsTestsLastADay(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger.db")
	at := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	old, err := bbolt.Open(path, 0o600, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := old.Update(func(tx *bbolt.Tx) error {
		b, err := tx.CreateBucket([]byte("credits"))
		if err != nil {
			return err
		}
		return b.Put([]byte("deepseek"), []byte(`{"credits":{"used":1}}`))
	}); err != nil {
		t.Fatal(err)
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	first, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range []error{
		first.PutToolsTest("mine", "m1", ToolsTest{Tools: false, Reason: "it answered in text", At: at}),
		first.PutToolsTest("mine", "m1", ToolsTest{Tools: true, At: at.Add(time.Hour)}),
		first.PutToolsTest("mine", "old", ToolsTest{Tools: true, At: at.Add(-ToolsTestKept)}),
	} {
		if step != nil {
			t.Fatal(step)
		}
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	db := openAt(t, path)
	tests, err := db.ToolsTests(at.Add(2 * time.Hour))
	if err != nil || len(tests) != 1 || !tests["mine/m1"].Tools || !tests["mine/m1"].At.Equal(at.Add(time.Hour)) {
		t.Fatalf("tests = %+v, %v", tests, err)
	}
	if tests, _ := db.ToolsTests(at.Add(time.Hour + ToolsTestKept)); len(tests) != 0 {
		t.Fatalf("a test older than a day still stands: %+v", tests)
	}
	if err := db.db.View(func(tx *bbolt.Tx) error {
		if tx.Bucket([]byte("credits")) != nil {
			t.Error("the balances of an older Oni were kept")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// A report shows the 50 groups with the most tokens apart and sums the
// rest as other, so many keys cannot make it large; nothing is lost.
func TestUsageFoldsGroupsPastTheTop(t *testing.T) {
	db := open(t)
	now := time.Date(2026, 11, 10, 12, 30, 0, 0, time.UTC)
	var all int64
	for i := range 60 {
		tokens := int64(1000 + i)
		all += tokens
		if err := db.Count(now, Key{Client: "c", Provider: "anthropic", Model: fmt.Sprintf("claude-%s-%d", strings.Repeat("z", 200), i)}, Counts{Requests: 1, Input: tokens}); err != nil {
			t.Fatal(err)
		}
	}
	report, err := db.Usage(now.Add(-time.Hour), now.Add(time.Hour), Hour, Model)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Series) != MaxSeries+1 {
		t.Fatalf("%d series", len(report.Series))
	}
	var sum, other int64
	for _, s := range report.Series {
		for _, p := range s.Points {
			sum += p.Input
			if s.Name == OtherSeries {
				other += p.Requests
			}
		}
		if s.Name != OtherSeries && strings.HasSuffix(s.Name, "-0") {
			t.Fatalf("the group with the fewest tokens was shown apart: %s", s.Name)
		}
	}
	if sum != all || other != 10 {
		t.Fatalf("summed %d of %d tokens, other holds %d requests", sum, all, other)
	}
}

// Counters older than what is kept go when the ledger opens and when it is
// pruned; newer ones stay.
func TestUsagePrunedPastItsAge(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger.db")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	for _, at := range []time.Time{now.Add(-UsageKept - 48*time.Hour), now.Add(-UsageKept + 48*time.Hour), now} {
		if err := db.Count(at, Key{Client: "c"}, Counts{Requests: 1}); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db = openAt(t, path)
	count := func() int64 {
		report, err := db.Usage(now.Add(-UsageKept-72*time.Hour), now.Add(time.Hour), Day, None)
		if err != nil {
			t.Fatal(err)
		}
		var n int64
		for _, p := range report.Series[0].Points {
			n += p.Requests
		}
		return n
	}
	if n := count(); n != 2 {
		t.Fatalf("after opening %d counted requests remain, want 2", n)
	}
	if err := db.PruneUsage(now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if n := count(); n != 1 {
		t.Fatalf("after pruning %d counted requests remain, want 1", n)
	}
}

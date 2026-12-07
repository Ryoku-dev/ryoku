package discover

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"ryoku/oni/internal/gate/catalog"
)

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) Add(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

// memoryStore keeps listings in memory, as the ledger keeps them on disk.
type memoryStore struct {
	mu   sync.Mutex
	data map[string][]byte
}

func (s *memoryStore) Listings() (map[string][]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string][]byte, len(s.data))
	for k, v := range s.data {
		out[k] = v
	}
	return out, nil
}

func (s *memoryStore) PutListing(id string, data []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data == nil {
		s.data = map[string][]byte{}
	}
	s.data[id] = data
	return nil
}

// keyDoer stands for Kura: it attaches a key for the providers that have one
// and records what each request carried.
type keyDoer struct {
	keys map[string]string
	mu   sync.Mutex
	auth []string
}

func (d *keyDoer) Do(_ context.Context, p catalog.Provider, req *http.Request) (*http.Response, error) {
	if req.URL.Hostname() != "127.0.0.1" {
		return nil, fmt.Errorf("a test tried to reach %s", req.URL.Host)
	}
	if key := d.keys[p.ID]; key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	d.mu.Lock()
	d.auth = append(d.auth, req.Header.Get("Authorization"))
	d.mu.Unlock()
	return http.DefaultClient.Do(req)
}

// listingServer serves body as a listing and counts the reads.
type listingServer struct {
	*httptest.Server
	reads atomic.Int32
	fail  atomic.Bool
}

func newListingServer(t *testing.T, body string) *listingServer {
	t.Helper()
	s := &listingServer{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.reads.Add(1)
		if s.fail.Load() || !strings.HasSuffix(r.URL.Path, "/models") {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(s.Close)
	return s
}

func provider(id, baseURL string) catalog.Provider {
	return catalog.Provider{ID: id, Name: id, Tier: catalog.TierFree, BaseURL: baseURL, Auth: catalog.AuthNone, Keyless: true,
		Models: []catalog.Model{{ID: "curated", Name: "Curated", Tools: true}}}
}

// wait waits for the read the Lister started in the background.
func wait(t *testing.T, l *Lister, id string) {
	t.Helper()
	l.mu.Lock()
	reading := l.entry(id).reading
	l.mu.Unlock()
	if reading == nil {
		return
	}
	select {
	case <-reading:
	case <-time.After(5 * time.Second):
		t.Fatal("the listing was never read")
	}
}

// A listing is read in the background, never waited on, trusted for six
// hours, read again after; one that failed keeps what was read and waits
// fifteen minutes; and what was read outlives a restart.
func TestAListingIsKeptForItsTTL(t *testing.T) {
	server := newListingServer(t, `{"data":[{"id":"extra","supported_parameters":["tools"]}]}`)
	store := &memoryStore{}
	c := &clock{now: time.Date(2026, 11, 12, 9, 0, 0, 0, time.UTC)}
	open := func() *Lister {
		l := New(Options{Store: store, Doer: &keyDoer{}, Now: c.Now})
		t.Cleanup(l.Close)
		return l
	}
	l := open()
	p := provider("listed", server.URL)
	if got := l.Provider(p); len(got.Models) != 1 {
		t.Fatalf("the first answer waited on the listing: %+v", got.Models)
	}
	wait(t, l, "listed")
	got := l.Provider(p)
	if len(got.Models) != 2 || !got.Models[1].Listed || got.Models[1].ToolsUnknown || !l.Read("listed").Equal(c.Now()) {
		t.Fatalf("after the read: %+v", got.Models)
	}
	c.Add(ttl - time.Minute)
	l.Provider(p)
	wait(t, l, "listed")
	if server.reads.Load() != 1 {
		t.Fatalf("a fresh listing was read again: %d reads", server.reads.Load())
	}
	c.Add(2 * time.Minute)
	server.fail.Store(true)
	l.Provider(p)
	wait(t, l, "listed")
	if server.reads.Load() != 2 || len(l.Provider(p).Models) != 2 {
		t.Fatalf("a stale listing: %d reads, %d models", server.reads.Load(), len(l.Provider(p).Models))
	}
	c.Add(retry - time.Minute)
	l.Provider(p)
	wait(t, l, "listed")
	if server.reads.Load() != 2 {
		t.Fatalf("a failed listing was asked again within the retry: %d reads", server.reads.Load())
	}
	l.Close()
	if again := open(); again.Read("listed").IsZero() || len(again.Provider(p).Models) != 2 {
		t.Fatal("the listing was not kept across a restart")
	}
}

// A forced read happens at once and is waited for, but at most once a minute
// per provider, whoever asks.
func TestForcedReadsArePaced(t *testing.T) {
	server := newListingServer(t, `{"data":[{"id":"extra"}]}`)
	c := &clock{now: time.Date(2026, 11, 12, 9, 0, 0, 0, time.UTC)}
	l := New(Options{Doer: &keyDoer{}, Now: c.Now})
	t.Cleanup(l.Close)
	p := provider("listed", server.URL)
	l.Refresh(context.Background(), []catalog.Provider{p})
	if server.reads.Load() != 1 || len(l.Provider(p).Models) != 2 {
		t.Fatalf("forced read: %d reads", server.reads.Load())
	}
	c.Add(30 * time.Second)
	l.Refresh(context.Background(), []catalog.Provider{p})
	if server.reads.Load() != 1 {
		t.Fatalf("a second forced read within the minute reached the provider: %d reads", server.reads.Load())
	}
	c.Add(31 * time.Second)
	l.Refresh(context.Background(), []catalog.Provider{p})
	if server.reads.Load() != 2 {
		t.Fatalf("a forced read after the minute was not made: %d reads", server.reads.Load())
	}
}

// A keyed provider's listing is read with its key when Kura holds one, and
// not at all behind a locked Kura or without a key; a keyless provider's is
// read as it is.
func TestWhoseListingIsReadAndHow(t *testing.T) {
	server := newListingServer(t, `{"data":[{"id":"extra"}]}`)
	c := &clock{now: time.Date(2026, 11, 12, 9, 0, 0, 0, time.UTC)}
	var state atomic.Value
	state.Store(catalog.KeyMissing)
	doer := &keyDoer{keys: map[string]string{}}
	l := New(Options{Doer: doer, Now: c.Now, KeyState: func(string) catalog.KeyState { return state.Load().(catalog.KeyState) }})
	t.Cleanup(l.Close)
	keyed := provider("keyed", server.URL)
	keyed.Keyless, keyed.Auth = false, catalog.AuthBearer

	l.Refresh(context.Background(), []catalog.Provider{keyed})
	state.Store(catalog.KeyLocked)
	l.Refresh(context.Background(), []catalog.Provider{keyed})
	if server.reads.Load() != 0 {
		t.Fatalf("a listing without a usable key was read %d times", server.reads.Load())
	}
	state.Store(catalog.KeyStored)
	doer.keys["keyed"] = "secret"
	l.Provider(keyed)
	wait(t, l, "keyed")
	if server.reads.Load() != 1 || doer.auth[0] != "Bearer secret" {
		t.Fatalf("a key that arrived did not lead to a keyed read: %d reads with %q", server.reads.Load(), doer.auth)
	}
	open := provider("open", server.URL)
	l.Refresh(context.Background(), []catalog.Provider{open})
	if server.reads.Load() != 2 || doer.auth[1] != "" {
		t.Fatalf("a keyless listing: %d reads with %q", server.reads.Load(), doer.auth)
	}
}

// Free stays honest: a free provider's priced model is paid, a paid
// provider's models are paid whatever the listing says, and a keyless
// provider bills nobody.
func TestListedTier(t *testing.T) {
	free := catalog.Provider{Tier: catalog.TierFree}
	credits := catalog.Provider{Tier: catalog.TierCredits}
	keyless := catalog.Provider{Tier: catalog.TierFree, Keyless: true}
	paid := catalog.Provider{Tier: catalog.TierPaid}
	for _, c := range []struct {
		name string
		p    catalog.Provider
		m    listedModel
		tier string
	}{
		{"free provider unpriced", free, listedModel{}, ""},
		{"free provider priced", free, listedModel{Priced: true}, catalog.TierPaid},
		{"free provider free mark", free, listedModel{Free: true}, ""},
		{"credits provider priced", credits, listedModel{Priced: true}, ""},
		{"keyless priced", keyless, listedModel{Priced: true}, ""},
		{"paid provider free mark", paid, listedModel{Free: true}, catalog.TierPaid},
	} {
		if tier := listedTier(c.p, c.m); tier != c.tier {
			t.Errorf("%s: tier %q, want %q", c.name, tier, c.tier)
		}
	}
}

// A saved model keeps what the provider was saved with and only takes the
// context it lacked; the listing's own models follow, with the tier the
// rules give, whether their tools are known and a class; a model only the
// person's settings named takes the listing's facts and keeps the setting.
func TestMergeKeepsCuratedFacts(t *testing.T) {
	p := catalog.Settle(catalog.Provider{ID: "router", Tier: catalog.TierCredits, Custom: true, Models: []catalog.Model{
		{ID: "Curated:free", Name: "Curated", Context: 32000, Tools: true},
		{ID: "no-context:free", Name: "No context", Tools: true},
	}, Settings: map[string]catalog.ModelSetting{"named-pro": {Tools: catalog.ToolsNo}}})
	merged := merge(p, record{Models: []listedModel{
		{ID: "curated:free", Name: "Listed name", Context: 5, Free: true},
		{ID: "no-context:free", Context: 64000, Free: true},
		{ID: "new:free", Free: true, ToolsKnown: true, Tools: true, Context: 128000},
		{ID: "mystery:free", Free: true},
		{ID: "priced", Priced: true, ToolsKnown: true, Tools: true},
		{ID: "named-pro", Vision: true, ToolsKnown: true, Tools: true},
	}})
	if p.Models[1].Context != 0 {
		t.Fatal("the table's provider was changed")
	}
	byID := map[string]catalog.Model{}
	for _, m := range merged.Models {
		byID[m.ID] = m
	}
	if len(merged.Models) != 6 {
		t.Fatalf("merged = %+v", merged.Models)
	}
	if m := byID["Curated:free"]; m.Name != "Curated" || m.Context != 32000 || m.Listed || m.Class == "" {
		t.Fatalf("curated = %+v", m)
	}
	if m := byID["named-pro"]; !m.Vision || m.Named || m.Tools || m.ToolsBy != catalog.ToolsBySetting || m.Class != catalog.ClassStrong {
		t.Fatalf("a model the settings named = %+v", m)
	}
	if byID["no-context:free"].Context != 64000 {
		t.Fatalf("context not taken: %+v", byID["no-context:free"])
	}
	if m := byID["new:free"]; !m.Listed || m.ToolsUnknown || !m.Tools || m.ToolsBy != catalog.ToolsByListing || merged.TierOf(&m) != catalog.TierCredits || m.Name != "new:free" {
		t.Fatalf("listed = %+v", m)
	}
	if m := byID["mystery:free"]; !m.ToolsUnknown || m.Tools {
		t.Fatalf("unknown tools = %+v", m)
	}
	// a provider of credits spends them on what it prices
	if m := byID["priced"]; merged.TierOf(&m) != catalog.TierCredits {
		t.Fatalf("priced = %+v", m)
	}
}

// A listing keeps each model once whatever its case, across pages, at most
// maxModels of them; once full it reads no further page; a read that runs
// out of time stops between pages and while a page is parsed.
func TestListingsAreBoundedAndDeduplicated(t *testing.T) {
	page := func(from, to int) string {
		var b strings.Builder
		b.WriteString(`{"data":[`)
		for i := from; i < to; i++ {
			if i > from {
				b.WriteByte(',')
			}
			fmt.Fprintf(&b, `{"id":"Model-%d"},{"id":"model-%d"}`, i, i)
		}
		b.WriteString(`]}`)
		return b.String()
	}
	var reads atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reads.Add(1)
		switch r.URL.Query().Get("after_id") {
		case "":
			_, _ = fmt.Fprintf(w, `{"data":[{"id":"a"},{"id":"A"}],"has_more":true,"last_id":"A"}`)
		case "A":
			_, _ = fmt.Fprintf(w, `{"data":[{"id":"a"},{"id":"b"}],"has_more":false}`)
		}
	}))
	t.Cleanup(server.Close)
	l := New(Options{Doer: &keyDoer{}})
	t.Cleanup(l.Close)
	p := provider("anthropic-like", server.URL)
	p.Models = nil
	p.Listing = catalog.Listing{Shape: catalog.ShapeAnthropic, URL: server.URL + "/models"}
	l.Refresh(context.Background(), []catalog.Provider{p})
	if got := l.Provider(p).Models; len(got) != 2 || got[0].ID != "a" || got[1].ID != "b" || reads.Load() != 2 {
		t.Fatalf("across two pages: %+v after %d reads", got, reads.Load())
	}

	s := newSet()
	if _, err := parseListing(context.Background(), shapeOpenAI, []byte(page(0, 6000)), nil, s); err != nil {
		t.Fatal(err)
	}
	if len(s.models) != 5000 || !s.full() || s.models[0].ID != "Model-0" {
		t.Fatalf("kept %d models, first %q", len(s.models), s.models[0].ID)
	}
	started := time.Now()
	for range 1_000_000 {
		s.add(listedModel{ID: "MODEL-1"})
	}
	if len(s.models) != 5000 || time.Since(started) > 5*time.Second {
		t.Fatalf("a million repeats took %v and left %d models", time.Since(started), len(s.models))
	}

	// a full first page ends the listing; its next page is never asked for
	var bigReads atomic.Int32
	big := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bigReads.Add(1)
		var b strings.Builder
		b.WriteString(`{"data":[`)
		for i := range 6000 {
			if i > 0 {
				b.WriteByte(',')
			}
			fmt.Fprintf(&b, `{"id":"m%d-%s"}`, i, r.URL.Query().Get("after_id"))
		}
		b.WriteString(`],"has_more":true,"last_id":"more"}`)
		_, _ = io.WriteString(w, b.String())
	}))
	t.Cleanup(big.Close)
	bp := p
	bp.Listing.URL = big.URL + "/models"
	if got, err := l.read(context.Background(), bp); err != nil || len(got) != 5000 || bigReads.Load() != 1 {
		t.Fatalf("a listing past the cap: %d models after %d reads, %v", len(got), bigReads.Load(), err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := parseListing(ctx, shapeOpenAI, []byte(page(0, 10)), nil, newSet()); !errors.Is(err, context.Canceled) {
		t.Fatalf("a cancelled parse ended with %v", err)
	}
	// time runs out once the first page is in: the second is never asked for
	cut := &cancelDoer{}
	var cutCtx context.Context
	cutCtx, cut.cancel = context.WithCancel(context.Background())
	lc := New(Options{Doer: cut})
	t.Cleanup(lc.Close)
	if got, err := lc.read(cutCtx, p); !errors.Is(err, context.Canceled) || cut.reads != 1 {
		t.Fatalf("a read that ran out of time between pages: %d models, %d pages, %v", len(got), cut.reads, err)
	}
}

// cancelDoer answers every page of a two-page listing from memory, ending
// the read's time once it has answered the first.
type cancelDoer struct {
	cancel context.CancelFunc
	reads  int
}

func (d *cancelDoer) Do(_ context.Context, _ catalog.Provider, req *http.Request) (*http.Response, error) {
	d.reads++
	body := `{"data":[{"id":"a"}],"has_more":true,"last_id":"a"}`
	if req.URL.Query().Get("after_id") != "" {
		body = `{"data":[{"id":"b"}],"has_more":false}`
	}
	d.cancel()
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
}

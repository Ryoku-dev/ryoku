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
// again once a key arrives for a listing read without; a public listing is
// read without one; a listing behind a locked Kura or a missing key is not
// read at all.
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
	keyed.Listing.Public = true
	state.Store(catalog.KeyMissing)
	l.Refresh(context.Background(), []catalog.Provider{keyed})
	if server.reads.Load() != 1 || doer.auth[0] != "" {
		t.Fatalf("a public listing: %d reads with %q", server.reads.Load(), doer.auth)
	}
	state.Store(catalog.KeyStored)
	doer.keys["keyed"] = "secret"
	c.Add(retry + time.Minute)
	l.Provider(keyed)
	wait(t, l, "keyed")
	if server.reads.Load() != 2 || doer.auth[1] != "Bearer secret" {
		t.Fatalf("a key that arrived did not lead to a keyed read: %d reads with %q", server.reads.Load(), doer.auth)
	}
}

// Free stays honest: a mixed provider's model is free only when its listing
// says so, a free provider's priced model is paid, a renewed-credits
// provider spends its credits, and a keyless provider offers nothing it
// would charge for.
func TestListedTier(t *testing.T) {
	openrouter := catalog.Provider{Tier: catalog.TierCredits, Listing: catalog.Listing{Mixed: true}}
	groq := catalog.Provider{Tier: catalog.TierFree}
	inferbase := catalog.Provider{Tier: catalog.TierCredits}
	mixedKeyless := catalog.Provider{Tier: catalog.TierFree, Keyless: true, Listing: catalog.Listing{Mixed: true}}
	ovh := catalog.Provider{Tier: catalog.TierFree, Keyless: true}
	openai := catalog.Provider{Tier: catalog.TierPaid}
	for _, c := range []struct {
		name    string
		p       catalog.Provider
		m       listedModel
		tier    string
		offered bool
	}{
		{"openrouter :free", openrouter, listedModel{Free: true}, catalog.TierCredits, true},
		{"openrouter priced", openrouter, listedModel{Priced: true}, catalog.TierPaid, true},
		{"openrouter unpriced", openrouter, listedModel{}, catalog.TierPaid, true},
		{"free provider unpriced", groq, listedModel{}, catalog.TierFree, true},
		{"free provider priced", groq, listedModel{Priced: true}, catalog.TierPaid, true},
		{"credits provider priced", inferbase, listedModel{Priced: true}, catalog.TierCredits, true},
		{"keyless mixed free", mixedKeyless, listedModel{Free: true}, catalog.TierFree, true},
		{"keyless mixed priced", mixedKeyless, listedModel{Priced: true}, "", false},
		{"keyless priced", ovh, listedModel{Priced: true}, catalog.TierFree, true},
		{"paid provider free mark", openai, listedModel{Free: true}, catalog.TierPaid, true},
	} {
		tier, offered := listedTier(c.p, c.m)
		if tier != c.tier || offered != c.offered {
			t.Errorf("%s: tier %q offered %v, want %q %v", c.name, tier, offered, c.tier, c.offered)
		}
	}
}

// A curated model keeps what the table says of it and only takes the
// context it lacked; the listing's own models follow, with the tier the rules
// give and whether their tools are known.
func TestMergeKeepsCuratedFacts(t *testing.T) {
	p := catalog.Provider{ID: "router", Tier: catalog.TierCredits, Listing: catalog.Listing{Mixed: true}, Models: []catalog.Model{
		{ID: "Curated:free", Name: "Curated", Context: 32000, Tools: true, QualityRank: 90},
		{ID: "no-context:free", Name: "No context", Tools: true},
	}}
	merged := merge(p, record{Models: []listedModel{
		{ID: "curated:free", Name: "Listed name", Context: 5, Free: true},
		{ID: "no-context:free", Context: 64000, Free: true},
		{ID: "new:free", Free: true, ToolsKnown: true, Tools: true, Context: 128000},
		{ID: "mystery:free", Free: true},
		{ID: "priced", Priced: true, ToolsKnown: true, Tools: true},
	}})
	if p.Models[1].Context != 0 {
		t.Fatal("the table's provider was changed")
	}
	byID := map[string]catalog.Model{}
	for _, m := range merged.Models {
		byID[m.ID] = m
	}
	if len(merged.Models) != 5 {
		t.Fatalf("merged = %+v", merged.Models)
	}
	if m := byID["Curated:free"]; m.Name != "Curated" || m.Context != 32000 || m.QualityRank != 90 || m.Listed {
		t.Fatalf("curated = %+v", m)
	}
	if byID["no-context:free"].Context != 64000 {
		t.Fatalf("context not taken: %+v", byID["no-context:free"])
	}
	if m := byID["new:free"]; !m.Listed || m.ToolsUnknown || !m.Tools || merged.TierOf(&m) != catalog.TierCredits || m.Name != "new:free" {
		t.Fatalf("listed = %+v", m)
	}
	if m := byID["mystery:free"]; !m.ToolsUnknown || m.Tools {
		t.Fatalf("unknown tools = %+v", m)
	}
	if m := byID["priced"]; merged.TierOf(&m) != catalog.TierPaid {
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
		switch r.URL.Query().Get("page_token") {
		case "":
			_, _ = fmt.Fprintf(w, `{"models":[{"name":"a","endpoints":["chat"]},{"name":"A","endpoints":["chat"]}],"next_page_token":"two"}`)
		case "two":
			_, _ = fmt.Fprintf(w, `{"models":[{"name":"a","endpoints":["chat"]},{"name":"b","endpoints":["chat"]}]}`)
		}
	}))
	t.Cleanup(server.Close)
	l := New(Options{Doer: &keyDoer{}})
	t.Cleanup(l.Close)
	p := provider("cohere-like", server.URL)
	p.Models = nil
	p.Listing = catalog.Listing{Shape: catalog.ShapeCohere, URL: server.URL + "/models"}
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
		b.WriteString(`{"models":[`)
		for i := range 6000 {
			if i > 0 {
				b.WriteByte(',')
			}
			fmt.Fprintf(&b, `{"name":"m%d-%s","endpoints":["chat"]}`, i, r.URL.Query().Get("page_token"))
		}
		b.WriteString(`],"next_page_token":"more"}`)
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
	body := `{"models":[{"name":"a","endpoints":["chat"]}],"next_page_token":"two"}`
	if req.URL.Query().Get("page_token") != "" {
		body = `{"models":[{"name":"b","endpoints":["chat"]}]}`
	}
	d.cancel()
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
}

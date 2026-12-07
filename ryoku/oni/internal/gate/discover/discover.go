// Package discover reads providers' own model listings, which add the models
// the built-in table does not curate, keeps them for six hours, and merges
// them with the table. No request ever waits on a listing.
package discover

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"ryoku/oni/internal/gate/catalog"
)

const (
	// ttl is how long a listing is trusted before it is read again.
	ttl = 6 * time.Hour
	// retry is how long a listing that could not be read waits before it is
	// asked for again.
	retry = 15 * time.Minute
	// pace is the least time between two forced reads of one provider's
	// listing, whoever asks.
	pace = time.Minute
	// budget bounds reading one listing, every page of it.
	budget = 20 * time.Second
	// pageBytes bounds one page: OpenRouter's whole listing is under 1 MB.
	pageBytes = 16 << 20
	maxPages  = 20
	// readers is how many listings are read at once.
	readers = 4
)

// Doer sends a request to a provider. It attaches the provider's key when
// Kura holds one, and sends the request as it is otherwise.
type Doer interface {
	Do(ctx context.Context, p catalog.Provider, req *http.Request) (*http.Response, error)
}

// Store keeps listings across restarts.
type Store interface {
	Listings() (map[string][]byte, error)
	PutListing(provider string, data []byte) error
}

// Options configure a Lister.
type Options struct {
	Store Store
	Doer  Doer
	// KeyState says what Kura holds for a provider.
	KeyState func(providerID string) catalog.KeyState
	// Now is the clock; nil means time.Now.
	Now func() time.Time
}

// Lister reads and keeps listings.
type Lister struct {
	opts   Options
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	slots  chan struct{}

	mu      sync.Mutex
	loaded  bool
	entries map[string]*entry
}

// record is what is kept of a listing.
type record struct {
	// Read is when the listing was last read; Tried is the last attempt,
	// which may have failed.
	Read  time.Time `json:"read"`
	Tried time.Time `json:"tried"`
	// Keyed is a listing read with the user's key, which may list more than
	// the public one.
	Keyed  bool          `json:"keyed,omitempty"`
	Models []listedModel `json:"models"`
}

type entry struct {
	record record
	// base is the table provider merged was built from; merged is rebuilt
	// when either changes and never changed after, so a route may hold it
	// while the listing is read again.
	base   catalog.Provider
	merged *catalog.Provider
	// reading is closed when the read under way ends, nil when none is
	reading chan struct{}
	forced  time.Time
}

// New makes a Lister.
func New(opts Options) *Lister {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Lister{opts: opts, ctx: ctx, cancel: cancel, slots: make(chan struct{}, readers), entries: make(map[string]*entry)}
}

// Close stops the reads under way and waits for them.
func (l *Lister) Close() {
	l.cancel()
	l.wg.Wait()
}

// Provider is p with the models its own listing adds, and starts reading
// the listing in the background when it is due.
func (l *Lister) Provider(p catalog.Provider) catalog.Provider {
	readable, keyed := l.readable(p)
	l.mu.Lock()
	defer l.mu.Unlock()
	e := l.entry(p.ID)
	if readable && l.due(e, keyed) {
		l.start(p, e, keyed)
	}
	if e.merged == nil || !sameBase(e.base, p) {
		merged := merge(p, e.record)
		e.base, e.merged = p, &merged
	}
	return *e.merged
}

// Refresh reads the listings of providers now and waits for them within
// ctx. Each is read at most once a minute however often it is asked; a
// second ask in that minute waits for, or takes, what the first read.
func (l *Lister) Refresh(ctx context.Context, providers []catalog.Provider) {
	var waits []chan struct{}
	for _, p := range providers {
		readable, keyed := l.readable(p)
		if !readable {
			continue
		}
		l.mu.Lock()
		e := l.entry(p.ID)
		if e.reading == nil && l.opts.Now().Sub(e.forced) >= pace {
			e.forced = l.opts.Now()
			l.start(p, e, keyed)
		}
		if e.reading != nil {
			waits = append(waits, e.reading)
		}
		l.mu.Unlock()
	}
	for _, wait := range waits {
		select {
		case <-wait:
		case <-ctx.Done():
			return
		}
	}
}

// Read is when a provider's listing was last read, zero when never.
func (l *Lister) Read(id string) time.Time {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.entry(id).record.Read
}

// entry is the entry for id, read from the store the first time; the caller
// holds l.mu.
func (l *Lister) entry(id string) *entry {
	if !l.loaded {
		l.loaded = true
		if l.opts.Store != nil {
			// a store that cannot be read leaves every listing to be read again
			kept, _ := l.opts.Store.Listings()
			for provider, data := range kept {
				var r record
				if json.Unmarshal(data, &r) == nil {
					l.entries[provider] = &entry{record: r}
				}
			}
		}
	}
	e := l.entries[id]
	if e == nil {
		e = &entry{}
		l.entries[id] = e
	}
	return e
}

// readable says whether p's listing can be read now, and whether with its
// key.
func (l *Lister) readable(p catalog.Provider) (readable, keyed bool) {
	if p.Local() || l.opts.Doer == nil {
		return false, false
	}
	if p.Keyless {
		return true, false
	}
	state := catalog.KeyMissing
	if l.opts.KeyState != nil {
		state = l.opts.KeyState(p.ID)
	}
	switch {
	case state == catalog.KeyStored:
		return true, true
	case state == catalog.KeyLocked:
		// a locked Kura refuses every request for the provider, public or not
		return false, false
	}
	return p.Listing.Public, false
}

// due says a listing is stale, or was read without the key there is now;
// one that failed waits retry. The caller holds l.mu.
func (l *Lister) due(e *entry, keyed bool) bool {
	if e.reading != nil {
		return false
	}
	now := l.opts.Now()
	if !e.record.Tried.IsZero() && now.Sub(e.record.Tried) < retry {
		return false
	}
	return e.record.Read.IsZero() || now.Sub(e.record.Read) >= ttl || (keyed && !e.record.Keyed)
}

// start reads p's listing in the background. The caller holds l.mu.
func (l *Lister) start(p catalog.Provider, e *entry, keyed bool) {
	if l.ctx.Err() != nil {
		return
	}
	done := make(chan struct{})
	e.reading = done
	l.wg.Add(1)
	go func() {
		defer l.wg.Done()
		defer func() {
			l.mu.Lock()
			close(done)
			e.reading = nil
			l.mu.Unlock()
		}()
		select {
		case l.slots <- struct{}{}:
			defer func() { <-l.slots }()
		case <-l.ctx.Done():
			return
		}
		ctx, cancel := context.WithTimeout(l.ctx, budget)
		defer cancel()
		models, err := l.read(ctx, p)
		now := l.opts.Now()
		l.mu.Lock()
		r := e.record
		r.Tried = now
		if err == nil {
			r.Read, r.Keyed, r.Models = now, keyed, models
			e.merged = nil
		}
		e.record = r
		l.mu.Unlock()
		if l.opts.Store != nil {
			// what was read stays in memory when it cannot be kept
			if data, err := json.Marshal(r); err == nil {
				_ = l.opts.Store.PutListing(p.ID, data)
			}
		}
	}()
}

// read reads every page of p's listing.
func (l *Lister) read(ctx context.Context, p catalog.Provider) ([]listedModel, error) {
	address := p.Listing.URL
	if address == "" {
		address = strings.TrimRight(p.BaseURL, "/") + "/models"
	}
	page, err := url.Parse(address)
	if err != nil {
		return nil, fmt.Errorf("provider listing address: %w", err)
	}
	header := make(http.Header)
	header.Set("Accept", "application/json")
	for key, value := range p.ExtraHeaders {
		header.Set(key, value)
	}
	if p.Listing.Shape == shapeAnthropic {
		header.Set("anthropic-version", "2023-06-01")
	}
	s := newSet()
	for pages := 0; page != nil && pages < maxPages && !s.full(); pages++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		body, err := l.fetch(ctx, p, page, header)
		if err != nil {
			return nil, err
		}
		next, err := parseListing(ctx, p.Listing.Shape, body, page, s)
		if err != nil {
			return nil, err
		}
		page = next
	}
	return s.models, nil
}

// fetch reads one page. A refusal is reported by its status alone: the
// body may echo the request.
func (l *Lister) fetch(ctx context.Context, p catalog.Provider, page *url.URL, header http.Header) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, page.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header = header.Clone()
	resp, err := l.opts.Doer.Do(ctx, p, req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("provider listing answered %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, pageBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > pageBytes {
		return nil, errors.New("provider listing is too large")
	}
	return bytes.TrimSpace(body), nil
}

// sameBase says a table provider is the one a merge was built from. A
// table is never changed once built, so the same model list with the same
// settings is the same provider.
func sameBase(a, b catalog.Provider) bool {
	return a.ID == b.ID && a.Name == b.Name && a.Tier == b.Tier && a.Protocol == b.Protocol &&
		a.BaseURL == b.BaseURL && a.Auth == b.Auth && a.AuthHeader == b.AuthHeader && a.Keyless == b.Keyless &&
		a.PlainSchemas == b.PlainSchemas && a.Custom == b.Custom && a.Listing == b.Listing &&
		a.Signup == b.Signup && a.KeyHint == b.KeyHint && a.Note == b.Note &&
		maps.Equal(a.ExtraHeaders, b.ExtraHeaders) &&
		len(a.Models) == len(b.Models) && (len(a.Models) == 0 || &a.Models[0] == &b.Models[0])
}

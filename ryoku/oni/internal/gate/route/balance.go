package route

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"ryoku/oni/internal/gate/balance"
	"ryoku/oni/internal/gate/catalog"
)

// balanceEvery paces account reads per provider, however many windows,
// clients or restarts ask.
const balanceEvery = 10 * time.Minute

// reading are the providers whose accounts are being read.
type reading struct {
	mu  sync.Mutex
	ids map[string]bool
}

// RefreshBalances reads the accounts of the providers that are due, or only
// of providerID when it is set, keeps what they said, and returns when the
// reads are done. A provider is due when it has an account endpoint, is
// turned on, Kura holds its key, no read of it is under way and the last one
// is ten minutes old. A failed read keeps the last figures.
func (r *Router) RefreshBalances(ctx context.Context, providerID string) error {
	providerID = strings.ToLower(strings.TrimSpace(providerID))
	var due []catalog.Provider
	if providerID != "" {
		p, ok := r.catalog().Find(providerID)
		if !ok {
			return fmt.Errorf("Oni has no provider %s.", providerID)
		}
		due = append(due, p)
	} else {
		due = r.catalog().Providers()
	}
	var wg sync.WaitGroup
	for _, p := range due {
		if !r.claimBalance(&p) {
			continue
		}
		wg.Go(func() {
			defer r.releaseBalance(p.ID)
			r.readBalance(ctx, p)
		})
	}
	wg.Wait()
	return nil
}

// claimBalance says whether p's account is to be read now and marks it
// asked, so another caller, or a restart, waits its turn.
func (r *Router) claimBalance(p *catalog.Provider) bool {
	if !slices.Contains(balance.Readers(), p.ID) || r.disabled(p.ID) || r.keyState(p) != catalog.KeyStored {
		return false
	}
	r.reading.mu.Lock()
	defer r.reading.mu.Unlock()
	if r.reading.ids[p.ID] {
		return false
	}
	now := r.now()
	asked, err := r.opts.Ledger.BalanceAsked(p.ID)
	if err != nil || !asked.IsZero() && now.Sub(asked) < balanceEvery {
		return false
	}
	if err := r.opts.Ledger.MarkBalanceAsked(p.ID, now); err != nil {
		return false
	}
	if r.reading.ids == nil {
		r.reading.ids = make(map[string]bool)
	}
	r.reading.ids[p.ID] = true
	return true
}

func (r *Router) releaseBalance(id string) {
	r.reading.mu.Lock()
	delete(r.reading.ids, id)
	r.reading.mu.Unlock()
}

// readBalance asks p's account and keeps the answer.
func (r *Router) readBalance(ctx context.Context, p catalog.Provider) {
	do := func(req *http.Request) (*http.Response, error) { return r.opts.Doer.Do(req.Context(), p, req) }
	got, err := balance.Read(ctx, p.ID, p.BaseURL, do, r.now())
	if err != nil {
		return
	}
	_ = r.opts.Ledger.ObserveLimits(p.ID, got.Windows)
	if got.Credits != nil {
		_ = r.opts.Ledger.PutCredits(p.ID, *got.Credits)
	}
}

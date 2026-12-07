package route

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"ryoku/oni/internal/gate/catalog"
	"ryoku/oni/internal/gate/ledger"
)

// accountDoer stands for Kura reaching a provider: every request goes to
// the test's server whatever host the table names, with the provider's key
// attached.
type accountDoer struct {
	server *url.URL
}

func (d accountDoer) Do(_ context.Context, p catalog.Provider, req *http.Request) (*http.Response, error) {
	req.URL.Scheme, req.URL.Host = d.server.Scheme, d.server.Host
	req.Header.Set("Authorization", "Bearer key-of-"+p.ID)
	return http.DefaultClient.Do(req)
}

// accountServer answers OpenRouter's and DeepSeek's account endpoints and
// counts what each was asked.
type accountServer struct {
	*httptest.Server
	mu    sync.Mutex
	asked map[string]int
	// gate, when set, holds every answer until it is closed
	gate chan struct{}
}

func newAccountServer(t *testing.T) *accountServer {
	t.Helper()
	s := &accountServer{asked: map[string]int{}}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.asked[r.URL.Path]++
		gate := s.gate
		s.mu.Unlock()
		if gate != nil {
			<-gate
		}
		switch r.URL.Path {
		case "/api/v1/key":
			_, _ = w.Write([]byte(`{"data":{"limit":null,"limit_remaining":null,"usage":0.5,"is_free_tier":true,"free_model_daily_requests":{"limit":50,"remaining":47}}}`))
		case "/user/balance":
			_, _ = w.Write([]byte(`{"balance_infos":[{"currency":"USD","total_balance":"3.50"}]}`))
		default:
			w.WriteHeader(http.StatusForbidden)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *accountServer) count(path string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.asked[path]
}

func view(t *testing.T, r *Router, id string) ProviderView {
	t.Helper()
	for _, v := range r.Providers(context.Background()) {
		if v.ID == id {
			return v
		}
	}
	t.Fatalf("no provider %s", id)
	return ProviderView{}
}

// Accounts are read for providers that have an account endpoint, are
// turned on and have their key, at most every ten minutes, and what they
// said shows in the provider list.
func TestBalancesAreReadWhenDueAndShown(t *testing.T) {
	c := &clock{now: time.Date(2026, 11, 12, 10, 0, 0, 0, time.UTC)}
	server := newAccountServer(t)
	address, _ := url.Parse(server.URL)
	r, db := newRouter(t, setup{
		enable: []string{"openrouter", "deepseek", "siliconflow"},
		keys:   map[string]KeyState{"openrouter": catalog.KeyStored, "deepseek": catalog.KeyStored, "pollinations": catalog.KeyStored, "siliconflow": catalog.KeyMissing},
		doer:   accountDoer{address},
		now:    c.Now,
	})
	if err := r.RefreshBalances(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	// pollinations is turned off and siliconflow has no key
	if server.count("/api/v1/key") != 1 || server.count("/user/balance") != 1 || server.count("/account/balance") != 0 || server.count("/v1/user/info") != 0 {
		t.Fatalf("asked %v", server.asked)
	}
	deepseek := view(t, r, "deepseek")
	if deepseek.Credits == nil || *deepseek.Credits.Remaining != 3.5 || deepseek.Credits.Currency != "USD" {
		t.Fatalf("deepseek credits = %+v", deepseek.Credits)
	}
	openrouter := view(t, r, "openrouter")
	if openrouter.Credits == nil || !openrouter.Credits.FreeTier || openrouter.Credits.Used != 0.5 {
		t.Fatalf("openrouter credits = %+v", openrouter.Credits)
	}
	var daily *ledger.Window
	for i, w := range openrouter.Limits.Windows {
		if w.Span == ledger.SpanDay && w.Source == ledger.FromAccount {
			daily = &openrouter.Limits.Windows[i]
		}
	}
	if daily == nil || daily.Limit != 50 || *daily.Remaining != 47 {
		t.Fatalf("openrouter windows = %+v", openrouter.Limits.Windows)
	}

	c.Add(9 * time.Minute)
	_ = r.RefreshBalances(context.Background(), "")
	if server.count("/user/balance") != 1 {
		t.Fatal("an account was read again within ten minutes")
	}
	c.Add(2 * time.Minute)
	if err := r.RefreshBalances(context.Background(), "deepseek"); err != nil {
		t.Fatal(err)
	}
	if server.count("/user/balance") != 2 || server.count("/api/v1/key") != 1 {
		t.Fatalf("a named refresh asked %v", server.asked)
	}
	if err := r.RefreshBalances(context.Background(), "nowhere"); err == nil || err.Error() != "Oni has no provider nowhere." {
		t.Fatalf("an unknown provider: %v", err)
	}
	if err := db.ClearCredits("deepseek"); err != nil {
		t.Fatal(err)
	}
	if view(t, r, "deepseek").Credits != nil {
		t.Fatal("cleared credits still show")
	}
}

// Two refreshes at once read an account once, and the provider list answers
// from what is kept while a read is under way.
func TestOneBalanceReadAtATime(t *testing.T) {
	server := newAccountServer(t)
	server.gate = make(chan struct{})
	address, _ := url.Parse(server.URL)
	r, _ := newRouter(t, setup{
		enable: []string{"deepseek"},
		keys:   map[string]KeyState{"deepseek": catalog.KeyStored},
		doer:   accountDoer{address},
	})
	var done sync.WaitGroup
	var finished atomic.Int32
	for range 2 {
		done.Go(func() {
			_ = r.RefreshBalances(context.Background(), "deepseek")
			finished.Add(1)
		})
	}
	for server.count("/user/balance") == 0 {
		time.Sleep(time.Millisecond)
	}
	listed := make(chan ProviderView)
	go func() {
		for _, v := range r.Providers(context.Background()) {
			if v.ID == "deepseek" {
				listed <- v
			}
		}
	}()
	select {
	case v := <-listed:
		if v.Credits != nil {
			t.Fatalf("credits before the read finished: %+v", v.Credits)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the provider list waited on an account read")
	}
	close(server.gate)
	done.Wait()
	if server.count("/user/balance") != 1 || finished.Load() != 2 {
		t.Fatalf("asked %d times", server.count("/user/balance"))
	}
	if v := view(t, r, "deepseek"); v.Credits == nil {
		t.Fatal("the read's credits were not kept")
	}
}

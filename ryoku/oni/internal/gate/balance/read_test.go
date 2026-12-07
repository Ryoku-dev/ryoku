package balance

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// account serves each path's answer and records the paths and the key each
// request carried.
type account struct {
	*httptest.Server
	mu    sync.Mutex
	paths []string
	auth  []string
}

func newAccount(t *testing.T, answers map[string]string) *account {
	t.Helper()
	a := &account{}
	a.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		a.paths = append(a.paths, r.URL.Path)
		a.auth = append(a.auth, r.Header.Get("Authorization"))
		a.mu.Unlock()
		body, ok := answers[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(a.Close)
	return a
}

// keyed stands for Kura: it attaches the key and, like Kura, returns a
// redirect instead of following it.
func keyed(req *http.Request) (*http.Response, error) {
	req.Header.Set("Authorization", "Bearer the-key")
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return client.Do(req)
}

// Each reader asks its provider's documented endpoint under the address
// the table gives, with the key the caller attached, and reads the answer.
func TestEachReaderAsksItsEndpoint(t *testing.T) {
	now := time.Date(2026, 11, 12, 10, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		provider, base string
		answers        map[string]string
		paths          []string
		remaining      float64
		currency       string
	}{
		{"openrouter", "/api/v1", map[string]string{"/api/v1/key": openRouterKeySample, "/api/v1/credits": openRouterCreditsSample}, []string{"/api/v1/key", "/api/v1/credits"}, 74.75, "USD"},
		{"deepseek", "/v1", map[string]string{"/user/balance": deepSeekBalanceSample}, []string{"/user/balance"}, 110, "CNY"},
		{"siliconflow", "/v1", map[string]string{"/v1/user/info": siliconFlowInfoSample}, []string{"/v1/user/info"}, 88.88, "USD"},
		{"pollinations", "/v1", map[string]string{"/account/balance": pollinationsBalanceSample}, []string{"/account/balance"}, 12.5, "pollen"},
	} {
		t.Run(c.provider, func(t *testing.T) {
			server := newAccount(t, c.answers)
			got, err := Read(context.Background(), c.provider, server.URL+c.base+"/", keyed, now)
			if err != nil {
				t.Fatal(err)
			}
			if got.Credits == nil || *got.Credits.Remaining != c.remaining || got.Credits.Currency != c.currency || !got.Credits.Seen.Equal(now) {
				t.Fatalf("credits = %+v", got.Credits)
			}
			if !slices.Equal(server.paths, c.paths) || slices.ContainsFunc(server.auth, func(a string) bool { return a != "Bearer the-key" }) {
				t.Fatalf("asked %v with %v", server.paths, server.auth)
			}
		})
	}
}

// An ordinary OpenRouter key may not read the credits: what its key
// answer said is kept, the free-tier mark included.
func TestOpenRouterWithoutAManagementKeyKeepsTheKeyAnswer(t *testing.T) {
	server := newAccount(t, map[string]string{"/api/v1/key": openRouterUnlimitedKeySample})
	got, err := Read(context.Background(), "openrouter", server.URL+"/api/v1", keyed, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if got.Credits == nil || got.Credits.Used != 0.5 || !got.Credits.FreeTier || len(got.Windows) != 1 || got.Windows[0].Limit != 50 {
		t.Fatalf("reading = %+v", got)
	}
}

// A refusal, a redirect, an answer too large or one that never comes is an
// error in plain words, and no balance.
func TestReadRefusals(t *testing.T) {
	big := strings.Repeat(" ", maxBody+1)
	stall := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/refused/account/balance":
			w.WriteHeader(http.StatusUnauthorized)
		case "/moved/account/balance":
			http.Redirect(w, r, "/elsewhere", http.StatusFound)
		case "/elsewhere":
			t.Error("a redirect was followed")
		case "/big/account/balance":
			_, _ = w.Write([]byte(`{"balance":1` + big + `}`))
		case "/slow/account/balance":
			<-stall
		}
	}))
	t.Cleanup(server.Close)
	// the stalled handler must end before the server can close
	t.Cleanup(func() { close(stall) })
	for base, want := range map[string]string{
		"/refused": "The account endpoint answered with status 401.",
		"/moved":   "The account endpoint answered with status 302.",
		"/big":     "The account endpoint's answer is too large.",
	} {
		if _, err := Read(context.Background(), "pollinations", server.URL+base, keyed, time.Now()); err == nil || err.Error() != want {
			t.Fatalf("%s: %v, want %q", base, err, want)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := Read(ctx, "pollinations", server.URL+"/slow", keyed, time.Now()); err == nil || err.Error() != "The account endpoint did not answer within 15 seconds." {
		t.Fatalf("a stalled endpoint: %v", err)
	}
	if _, err := Read(context.Background(), "groq", server.URL, keyed, time.Now()); err == nil || err.Error() != "Oni cannot read the account of groq." {
		t.Fatalf("a provider with no account endpoint: %v", err)
	}
	if got := Readers(); !slices.Equal(got, []string{"deepseek", "openrouter", "pollinations", "siliconflow"}) {
		t.Fatalf("readers = %v", got)
	}
}

package apprelease

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func limitedServer(header map[string]string, code int) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		for k, v := range header {
			w.Header().Set(k, v)
		}
		w.WriteHeader(code)
	}))
}

// GitHub's anonymous allowance running out is named as that, with the wait.
func TestRateLimitNamesTheWait(t *testing.T) {
	reset := strconv.FormatInt(time.Now().Add(25*time.Minute).Unix(), 10)
	srv := limitedServer(map[string]string{"X-RateLimit-Remaining": "0", "X-RateLimit-Reset": reset}, http.StatusForbidden)
	defer srv.Close()
	var rec recorder
	c := lineClient(t, srv, Ryotunes.OnLine(UnstableLine), "1:2.0.9-1", &rec)
	_, err := c.Upgrade(context.Background())
	var limited *rateLimitError
	if !errors.As(err, &limited) || !strings.Contains(err.Error(), "25 minutes") {
		t.Fatalf("got %v, want the rate limit and its wait", err)
	}
}

// A 403 that is not the rate limit keeps its own words.
func TestForbiddenIsNotARateLimit(t *testing.T) {
	srv := limitedServer(map[string]string{"X-RateLimit-Remaining": "12"}, http.StatusForbidden)
	defer srv.Close()
	var rec recorder
	c := lineClient(t, srv, Ryotunes.OnLine(UnstableLine), "1:2.0.9-1", &rec)
	if _, err := c.Upgrade(context.Background()); err == nil || !strings.Contains(err.Error(), "403") {
		t.Fatalf("got %v, want the 403", err)
	}
}

// An update during the limit acts on the release the last check proved, and a
// release already proven costs one request, not three.
func TestKnownReleaseSurvivesTheLimitAndSkipsTheProof(t *testing.T) {
	f := unstableFixture()
	srv := f.server()
	defer srv.Close()
	var rec recorder
	c := lineClient(t, srv, Ryotunes.OnLine(UnstableLine), "1:2.0.10-1", &rec)
	for range 3 {
		if _, err := c.latestRelease(context.Background(), true); err != nil {
			t.Fatal(err)
		}
	}
	if f.compareHits != 1 || f.listHits != 3 {
		t.Fatalf("%d proofs for %d lookups, want 1 for 3", f.compareHits, f.listHits)
	}

	limited := limitedServer(map[string]string{"Retry-After": "60"}, http.StatusTooManyRequests)
	defer limited.Close()
	c.APIBase = limited.URL
	st, err := c.Upgrade(context.Background())
	if err != nil || st.Latest != "1:2.0.10-1" {
		t.Fatalf("Upgrade during the limit: %+v, %v", st, err)
	}
}

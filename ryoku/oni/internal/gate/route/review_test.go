package route

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"ryoku/oni/internal/gate/catalog"
)

// A provider's words that may repeat the request decide nothing on their
// own: only a status that says a limit was hit lets them rest a provider,
// any other refusal rests at most the one model, and a provider's own
// Retry-After rests it for an hour at most.
func TestRefusalTextCannotRestAProvider(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		status int
		text   string
		kind   failureKind
		rest   time.Duration
	}{
		// the reviewer's cases: words a client put in the request
		{404, "The model `insufficient credit balance` does not exist or you do not have access to it.", failureModel, 24 * time.Hour},
		{400, "Unrecognized request argument supplied: insufficient_credit_exhausted", failureFatal, 0},
		{400, "Invalid value for tool name 'rate limit': must match pattern", failureFatal, 0},
		{400, "daily quota exhausted for today is not a valid stop sequence", failureFatal, 0},
		// a status that says it, with or without the words
		{402, "pay up", failureCredit, 24 * time.Hour},
		{403, "Insufficient credit balance on this account.", failureCredit, 24 * time.Hour},
		{403, "rate limit reached", failureRate, time.Minute},
		{429, "slow down", failureRate, time.Minute},
		{429, "daily quota used up", failureRate, 12 * time.Hour},
	} {
		got := classifyFailure(&upstreamError{status: c.status, text: c.text}, "m1", now)
		if got.kind != c.kind || got.duration != c.rest {
			t.Errorf("%d %q: kind %d for %v, want kind %d for %v", c.status, c.text, got.kind, got.duration, c.kind, c.rest)
		}
	}
	for value, want := range map[string]time.Duration{
		"999999999": time.Hour,
		"30":        30 * time.Second,
		"7200":      time.Hour,
		now.Add(48 * time.Hour).Format(http.TimeFormat): time.Hour,
	} {
		if got := parseRetryAfter(value, now); got != want {
			t.Errorf("Retry-After %q rests %v, want %v", value, got, want)
		}
	}
}

// Through the router: a refusal that echoes credit words with a 400 rests
// neither the provider nor its model, and a 429 asking for a year rests the
// model for an hour.
func TestEchoedWordsRestNothing(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	echo := newUpstream(t, refuses(http.StatusBadRequest, "Unrecognized request argument supplied: insufficient_credit_balance"))
	greedy := newUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "31536000")
		refuses(http.StatusTooManyRequests, "slow down")(w, r)
	})
	r, db := newRouter(t, setup{providers: []catalog.Provider{free("echo", echo.URL, 100), free("greedy", greedy.URL, 10)}, now: func() time.Time { return now }})
	stream, err := r.Stream(context.Background(), hello(), Plan{Candidates: []string{"echo/chat"}, Strict: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := collect(t, stream); err == nil {
		t.Fatal("the refusal was not reported")
	}
	stream, err = r.Stream(context.Background(), hello(), Plan{Candidates: []string{"greedy/chat"}, Strict: true})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = collect(t, stream)
	rests, _ := db.Cooldowns(now)
	if len(rests) != 1 || rests[0].Provider != "greedy" || rests[0].Model != "chat" || !rests[0].Until.Equal(now.Add(time.Hour)) {
		t.Fatalf("rests = %+v", rests)
	}
}

// One client's conversation id never steers another client's request, and
// the table forgets the conversation set longest ago once it is full.
func TestStickinessBelongsToItsClient(t *testing.T) {
	best := newUpstream(t, says("best"))
	other := newUpstream(t, says("other"))
	r, _ := newRouter(t, setup{providers: []catalog.Provider{free("best", best.URL, 100), free("other", other.URL, 50)}})
	// client a's conversation answered by the lesser model
	ask(t, r, hello(), Plan{Client: "a", Conversation: "shared-id", Sticky: time.Hour, Candidates: []string{"other/chat", "best/chat"}})
	ask(t, r, hello(), Plan{Client: "a", Conversation: "shared-id", Sticky: time.Hour})
	if text, final := ask(t, r, hello(), Plan{Client: "a", Conversation: "shared-id", Sticky: time.Hour}); text != "other" || final.Reason != "kept for this conversation" {
		t.Fatalf("client a: %q, %q", text, final.Reason)
	}
	if text, final := ask(t, r, hello(), Plan{Client: "b", Conversation: "shared-id", Sticky: time.Hour}); text != "best" || final.Reason != helloReason {
		t.Fatalf("client b was steered by client a: %q, %q", text, final.Reason)
	}

	var s stickiness
	until := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range maxSticky + 10 {
		s.set("c", fmt.Sprint(i), "p/m", Standard, until)
	}
	if len(s.m) != maxSticky || s.order.Len() != maxSticky {
		t.Fatalf("the table holds %d", len(s.m))
	}
	if _, ok := s.get("c", "0", time.Now()); ok {
		t.Fatal("the oldest conversation was kept past the cap")
	}
	if _, ok := s.get("c", fmt.Sprint(maxSticky+9), time.Now()); !ok {
		t.Fatal("the newest conversation was dropped")
	}
}

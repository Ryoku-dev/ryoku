package route

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"ryoku/oni/internal/gate/catalog"
	"ryoku/oni/internal/llm"
)

// A provider that sends more than 1 MiB of bytes with nothing to show is
// given up as an upstream fault, and the next model answers.
func TestHeldBytesAreCapped(t *testing.T) {
	chunk := strings.Repeat("x", 4096)
	flood := newUpstream(t, func(w http.ResponseWriter, _ *http.Request) {
		for range maxHeld/len(chunk) + 2 {
			answerLines(w, line{Raw: chunk})
		}
		answerLines(w, line{Text: "too late"})
	})
	good := newUpstream(t, says("ok"))
	r, db := newRouter(t, setup{providers: []catalog.Provider{free("flood", flood.URL, 100), free("good", good.URL, 10)}})
	got, final := deltas(t, r)
	if len(got) != 1 || got[0].text != "ok" || final.Reason != "failed over from flood/chat: upstream fault" {
		t.Fatalf("got %d deltas, reason %q", len(got), final.Reason)
	}
	if rest, ok, _ := db.ProviderCooldown("flood", time.Now()); !ok || rest.Reason != "upstream fault" {
		t.Fatalf("the flooding provider rests as %+v", rest)
	}

	// strict, the reason says what happened in plain words
	r, _ = newRouter(t, setup{providers: []catalog.Provider{free("flood", flood.URL, 100)}})
	stream, err := r.Stream(context.Background(), hello(), Plan{Candidates: []string{"flood/chat"}, Strict: true})
	if err != nil {
		t.Fatal(err)
	}
	_, err = collect(t, stream)
	if err == nil || err.Error() != "flood chat did not answer: the provider sent more than 1 MiB before any answer. Pick another model or a route." {
		t.Fatalf("got %v", err)
	}
}

// A provider's own words never carry a key into what the client is told or
// what is kept, and are cut to a short line.
func TestProviderTextIsRedactedAndCut(t *testing.T) {
	const key = "sk-proj-a1B2c3D4e5F6g7H8i9J0k1L2"
	echo := newUpstream(t, refuses(http.StatusUnauthorized, "Incorrect API key provided: "+key+". Find your key at the dashboard."))
	long := newUpstream(t, refuses(http.StatusInternalServerError, strings.Repeat("overloaded ", 200)))
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	keyed := free("echo", echo.URL, 100)
	keyed.Auth, keyed.Tier = catalog.AuthBearer, catalog.TierCredits
	r, db := newRouter(t, setup{providers: []catalog.Provider{keyed, free("long", long.URL, 10)}, keys: map[string]KeyState{"echo": catalog.KeyStored}, now: func() time.Time { return now }})

	stream, err := r.Stream(context.Background(), hello(), Plan{Candidates: []string{"echo/chat"}, Strict: true})
	if err != nil {
		t.Fatal(err)
	}
	_, err = collect(t, stream)
	var refused *llm.NoRoute
	if err == nil || !errors.As(err, &refused) || strings.Contains(err.Error(), "sk-proj") || strings.Contains(refused.Reason, "a1B2c3D4") || !strings.Contains(err.Error(), "Incorrect API key provided") {
		t.Fatalf("the client was told %v", err)
	}
	rests, _ := db.Cooldowns(now)
	for _, rest := range rests {
		if strings.Contains(rest.Reason, "sk-proj") {
			t.Fatalf("a rest keeps the key: %+v", rest)
		}
	}

	r, _ = newRouter(t, setup{providers: []catalog.Provider{free("long", long.URL, 10)}, now: func() time.Time { return now.Add(time.Hour) }})
	stream, err = r.Stream(context.Background(), hello(), Plan{})
	if err != nil {
		t.Fatal(err)
	}
	_, err = collect(t, stream)
	prefix := "Every model that could take this request failed. The last one said: "
	if err == nil || !strings.HasPrefix(err.Error(), prefix) || len(err.Error()) > len(prefix)+maxProviderText+1 {
		t.Fatalf("a long refusal reached the client as %d bytes: %v", len(err.Error()), err)
	}

	// a key quoted in a stream that broke after the answer started
	broke := newUpstream(t, func(w http.ResponseWriter, _ *http.Request) {
		answerLines(w, line{Text: "partial"})
		_, _ = w.Write([]byte("Authorization: Bearer " + key + "\n"))
	})
	r, _ = newRouter(t, setup{providers: []catalog.Provider{free("broke", broke.URL, 10)}})
	stream, err = r.Stream(context.Background(), hello(), Plan{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = collect(t, stream); err == nil || strings.Contains(err.Error(), key) {
		t.Fatalf("a broken stream was told as %v", err)
	}
}

// A provider text loses its secrets before it is cut, so a key the cut
// would split cannot leave its first half; and the cut falls on a
// character boundary.
func TestProviderTextCutsAfterRedacting(t *testing.T) {
	const key = "sk-proj-a1B2c3D4e5F6g7H8i9J0k1L2"
	if text := providerText(strings.Repeat("a", 290) + " " + key); strings.Contains(text, "sk-proj") || len(text) > maxProviderText {
		t.Fatalf("a key across the cut became %q", text[280:])
	}
	text := providerText("a" + strings.Repeat("é", 200))
	if len(text) > maxProviderText || !strings.HasPrefix(text, "aé") || strings.ContainsRune(text, '\uFFFD') || !utf8.ValidString(text) {
		t.Fatalf("cut to %q", text)
	}
}

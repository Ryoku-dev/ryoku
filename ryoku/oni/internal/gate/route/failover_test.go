package route

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"ryoku/oni/internal/gate/catalog"
	"ryoku/oni/internal/gate/ledger"
	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
)

// Each kind of refusal fails over to the next model, rests what it should
// for as long as it should, is counted, and the answer says why its model
// answered.
func TestFailoverClassifiesEachRefusal(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	limited := newUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "30")
		refuses(http.StatusTooManyRequests, "slow down")(w, r)
	})
	badKey := newUpstream(t, refuses(http.StatusUnauthorized, "invalid api key"))
	missing := newUpstream(t, refuses(http.StatusNotFound, "no such model"))
	broken := newUpstream(t, refuses(http.StatusInternalServerError, "upstream exploded"))
	good := newUpstream(t, says("ok"))
	keyed := free("p1", badKey.URL, 99)
	keyed.Auth, keyed.Tier = catalog.AuthBearer, catalog.TierCredits
	r, db := newRouter(t, setup{
		providers: []catalog.Provider{free("p0", limited.URL, 100), keyed, free("p2", missing.URL, 98), free("p3", broken.URL, 97), free("p4", good.URL, 96)},
		keys:      map[string]KeyState{"p1": catalog.KeyStored},
		now:       func() time.Time { return now },
	})
	text, final := ask(t, r, hello(), Plan{Client: "harness"})
	if text != "ok" || final.Attempts != 5 || final.Model != "p4/chat" || final.Usage.Input != 10 || final.Usage.Estimated {
		t.Fatalf("answered %q with %+v", text, final)
	}
	want := "failed over from p0/chat: rate limit; p1/chat: bad key; p2/chat: model missing; p3/chat: upstream fault"
	if final.Reason != want {
		t.Fatalf("reason %q, want %q", final.Reason, want)
	}
	rests, err := db.Cooldowns(now)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]time.Duration{}
	for _, rest := range rests {
		got[rest.Provider+"/"+rest.Model] = rest.Until.Sub(now)
	}
	wantRests := map[string]time.Duration{"p0/chat": 30 * time.Second, "p1/": badKeyRest, "p2/chat": 24 * time.Hour, "p3/": 2 * time.Minute}
	if len(got) != len(wantRests) {
		t.Fatalf("rests %v, want %v", got, wantRests)
	}
	for scope, d := range wantRests {
		if got[scope] != d {
			t.Fatalf("rest of %s is %s, want %s (all %v)", scope, got[scope], d, got)
		}
	}
	report, err := db.Usage(now, now.Add(time.Hour), ledger.Hour, ledger.Model)
	if err != nil {
		t.Fatal(err)
	}
	counted := map[string]ledger.Counts{}
	for _, s := range report.Series {
		counted[s.Name] = s.Points[0]
	}
	if c := counted["p0/chat"]; c.Requests != 1 || c.Failures != 1 || c.Input != 0 {
		t.Fatalf("the refused attempt was counted as %+v", c)
	}
	if c := counted["p4/chat"]; c.Requests != 1 || c.Failures != 0 || c.Input != 10 || c.Output != 5 || c.TTFBCount != 1 {
		t.Fatalf("the answer was counted as %+v", c)
	}
	// the rested models are passed by on the next request
	if _, final := ask(t, r, hello(), Plan{}); final.Attempts != 1 || final.Model != "p4/chat" {
		t.Fatalf("a rested model was asked again: %+v", final)
	}
}

// Once the first piece of an answer reached the caller, a failure ends the
// answer: another model would start over in the middle.
func TestNoFailoverAfterTheFirstPiece(t *testing.T) {
	first := newUpstream(t, func(w http.ResponseWriter, _ *http.Request) {
		answerLines(w, line{Text: "partial"}, line{Broken: true})
	})
	fallback := newUpstream(t, says("wrong"))
	r, db := newRouter(t, setup{providers: []catalog.Provider{free("first", first.URL, 100), free("fallback", fallback.URL, 90)}})
	stream, err := r.Stream(context.Background(), hello(), Plan{})
	if err != nil {
		t.Fatal(err)
	}
	text, err := collect(t, stream)
	if text != "partial" || err == nil {
		t.Fatalf("answer %q ended with %v", text, err)
	}
	if fallback.hits() != 0 {
		t.Fatalf("the fallback was asked %d times after the answer started", fallback.hits())
	}
	report, _ := db.Usage(time.Now().Add(-time.Hour), time.Now().Add(time.Hour), ledger.Day, ledger.None)
	var total ledger.Counts
	for _, point := range report.Series[0].Points {
		total.Add(point)
	}
	if total.Failures != 1 || total.Output == 0 {
		t.Fatalf("a broken answer was counted as %+v", total)
	}
}

// A model that started answering and then went quiet ends the answer after
// the idle gap, without asking another.
func TestCommittedStreamThatGoesQuietEnds(t *testing.T) {
	previous := streamIdleGap
	streamIdleGap = 25 * time.Millisecond
	t.Cleanup(func() { streamIdleGap = previous })
	quiet := newUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		answerLines(w, line{Text: "partial"})
		<-r.Context().Done()
	})
	fallback := newUpstream(t, says("wrong"))
	r, _ := newRouter(t, setup{providers: []catalog.Provider{free("quiet", quiet.URL, 100), free("fallback", fallback.URL, 90)}})
	stream, err := r.Stream(context.Background(), hello(), Plan{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := collect(t, stream); !errors.Is(err, errStreamIdle) {
		t.Fatalf("a quiet answer ended with %v", err)
	}
	if fallback.hits() != 0 {
		t.Fatal("a quiet answer failed over")
	}
}

// A daily quota rests the model until the next UTC midnight, whatever the
// local time zone.
func TestDailyQuotaRestsUntilUTCMidnight(t *testing.T) {
	now := time.Date(2026, 11, 10, 22, 30, 0, 0, time.FixedZone("here", 2*60*60))
	limited := newUpstream(t, refuses(http.StatusTooManyRequests, "daily quota allocation used up"))
	good := newUpstream(t, says("ok"))
	r, db := newRouter(t, setup{providers: []catalog.Provider{free("limited", limited.URL, 100), free("good", good.URL, 90)}, now: func() time.Time { return now }})
	ask(t, r, hello(), Plan{})
	rests, _ := db.ModelCooldowns("limited", now)
	rest, ok := rests["chat"]
	if !ok || !rest.Until.Equal(time.Date(2026, 11, 11, 0, 0, 0, 0, time.UTC)) || rest.Reason != "daily quota" {
		t.Fatalf("rest = %+v, %v", rest, ok)
	}
}

// A plan's candidates fail over among themselves; a strict plan never goes
// past its one model and says, in its model's name, why it failed.
func TestPlanCandidatesAndStrict(t *testing.T) {
	failing := newUpstream(t, refuses(http.StatusServiceUnavailable, "upstream is overloaded."))
	second := newUpstream(t, says("second"))
	outside := newUpstream(t, says("outside"))
	p := free("pinned", failing.URL, 1)
	p.Models[0].Name = "Step 3.7 Flash"
	r, _ := newRouter(t, setup{providers: []catalog.Provider{p, free("second", second.URL, 50), free("outside", outside.URL, 100)}})

	text, final := ask(t, r, hello(), Plan{Candidates: []string{"pinned/chat", "second/chat"}, Route: "work"})
	if text != "second" || final.Attempts != 2 || final.Reason != "failed over from pinned/chat: upstream fault" {
		t.Fatalf("listed plan answered %q with %+v", text, final)
	}
	if outside.hits() != 0 {
		t.Fatal("a listed plan reached a model it does not list")
	}

	// the provider rests now; let it be asked again
	r2, _ := newRouter(t, setup{providers: []catalog.Provider{p, free("second", second.URL, 50)}})
	stream, err := r2.Stream(context.Background(), hello(), Plan{Candidates: []string{"pinned/chat", "second/chat"}, Strict: true})
	if err != nil {
		t.Fatal(err)
	}
	_, err = collect(t, stream)
	var refused *llm.NoRoute
	if !errors.As(err, &refused) {
		t.Fatalf("a strict failure is %v, want one that says what to do", err)
	}
	if want := "Step 3.7 Flash did not answer: upstream is overloaded. Pick another model or a route."; refused.Reason != want {
		t.Fatalf("the failure reads %q, want %q", refused.Reason, want)
	}
	if second.hits() != 1 {
		t.Fatalf("a strict plan reached its second candidate: %d hits", second.hits())
	}
}

// A strict plan naming a model Oni does not know, or one it cannot use now,
// says which and why.
func TestStrictPlanExplainsAnUnusableModel(t *testing.T) {
	r, _ := newRouter(t, setup{providers: []catalog.Provider{free("there", "http://127.0.0.1:1", 50)}})
	for _, c := range []struct{ id, want string }{
		{"there/ghost", "Oni knows no model there/ghost. Choose one from the model list, or a route."},
		{"nowhere/chat", "Oni knows no model nowhere/chat. Choose one from the model list, or a route."},
	} {
		_, err := r.Stream(context.Background(), hello(), Plan{Candidates: []string{c.id}, Strict: true})
		var refused *llm.NoRoute
		if !errors.As(err, &refused) || refused.Reason != c.want {
			t.Fatalf("%s: %v", c.id, err)
		}
	}
	keyed := free("keyed", "http://127.0.0.1:1", 50)
	keyed.Auth, keyed.Tier = catalog.AuthBearer, catalog.TierCredits
	r, _ = newRouter(t, setup{providers: []catalog.Provider{keyed}})
	_, err := r.Stream(context.Background(), hello(), Plan{Candidates: []string{"keyed/chat"}, Strict: true})
	var refused *llm.NoRoute
	if !errors.As(err, &refused) || refused.Reason != "keyed/chat is not available: it needs a key in Kura. Choose another model or a route." {
		t.Fatalf("a model without its key: %v", err)
	}
}

// A request whose keys are behind a locked Kura is told so, unless a model
// that needs no key can take it.
func TestLockedKuraIsAProblemOnlyWhenNothingElseCanAnswer(t *testing.T) {
	good := newUpstream(t, says("keyless"))
	keyed := free("keyed", "http://127.0.0.1:1", 100)
	keyed.Auth, keyed.Tier = catalog.AuthBearer, catalog.TierCredits
	locked := map[string]KeyState{"keyed": catalog.KeyLocked}
	r, _ := newRouter(t, setup{providers: []catalog.Provider{keyed}, keys: locked})
	_, err := r.Stream(context.Background(), hello(), Plan{})
	var problem *proto.Problem
	if !errors.As(err, &problem) || problem.Code != proto.CodeLocked || problem.Status != http.StatusServiceUnavailable {
		t.Fatalf("a request behind a locked Kura got %v", err)
	}
	r, _ = newRouter(t, setup{providers: []catalog.Provider{keyed, free("open", good.URL, 10)}, keys: locked})
	if text, _ := ask(t, r, hello(), Plan{}); text != "keyless" {
		t.Fatalf("answered %q", text)
	}
}

// A refusal the endpoint wants the client to see, such as Kura locking
// mid-request, ends the request as it is, with no failover.
func TestDoerProblemEndsTheRequest(t *testing.T) {
	locked := &proto.Problem{Status: http.StatusServiceUnavailable, Code: proto.CodeLocked, Message: "Kura is locked. Unlock it in Oni."}
	keyed := free("keyed", "http://127.0.0.1:1", 100)
	keyed.Auth, keyed.Tier = catalog.AuthBearer, catalog.TierCredits
	other := free("other", "http://127.0.0.1:1", 10)
	other.Auth, other.Tier = catalog.AuthBearer, catalog.TierCredits
	r, db := newRouter(t, setup{
		providers: []catalog.Provider{keyed, other},
		keys:      map[string]KeyState{"keyed": catalog.KeyStored, "other": catalog.KeyStored},
		doer:      fakeDoer{err: locked},
	})
	stream, err := r.Stream(context.Background(), hello(), Plan{})
	if err != nil {
		t.Fatal(err)
	}
	_, err = collect(t, stream)
	var problem *proto.Problem
	if !errors.As(err, &problem) || problem.Code != proto.CodeLocked {
		t.Fatalf("got %v", err)
	}
	if rests, _ := db.Cooldowns(time.Now()); len(rests) != 0 {
		t.Fatalf("a locked Kura rested providers: %+v", rests)
	}
}

// Every candidate failing names the last refusal and keeps it as the cause.
func TestEveryCandidateFailingSaysTheLastRefusal(t *testing.T) {
	a := newUpstream(t, refuses(http.StatusInternalServerError, "first fault"))
	b := newUpstream(t, refuses(http.StatusServiceUnavailable, "second fault."))
	r, _ := newRouter(t, setup{providers: []catalog.Provider{free("a", a.URL, 100), free("b", b.URL, 90)}})
	stream, err := r.Stream(context.Background(), hello(), Plan{})
	if err != nil {
		t.Fatal(err)
	}
	_, err = collect(t, stream)
	if err == nil || err.Error() != "Every model that could take this request failed. The last one said: second fault." {
		t.Fatalf("got %v", err)
	}
	var upstream *upstreamError
	if !errors.As(err, &upstream) || upstream.status != http.StatusServiceUnavailable {
		t.Fatalf("the cause was lost: %#v", err)
	}
}

// A request too long for a model's window goes past it, and a context
// refusal passes by every model with no larger window.
func TestContextWindows(t *testing.T) {
	small := newUpstream(t, says("small"))
	tooShort := newUpstream(t, refuses(http.StatusBadRequest, "This model's maximum context length is 8192 tokens"))
	big := newUpstream(t, says("big"))
	tiny := free("tiny", small.URL, 100)
	tiny.Models[0].Context = 50
	mid := free("mid", tooShort.URL, 90)
	mid.Models[0].Context = 8192
	same := free("same", small.URL, 80)
	same.Models[0].Context = 8000
	// windows this small read as light; the test is of windows alone
	for _, p := range []*catalog.Provider{&tiny, &mid, &same} {
		p.Settings = map[string]catalog.ModelSetting{"chat": {Class: catalog.ClassStandard}}
	}
	r, _ := newRouter(t, setup{providers: []catalog.Provider{tiny, mid, same, free("big", big.URL, 10)}})
	req := hello()
	req.Messages[0].Content = strings.Repeat("word ", 200)
	text, final := ask(t, r, req, Plan{})
	if text != "big" || final.Attempts != 2 || small.hits() != 0 {
		t.Fatalf("answered %q after %d attempts; the small models were asked %d times", text, final.Attempts, small.hits())
	}
}

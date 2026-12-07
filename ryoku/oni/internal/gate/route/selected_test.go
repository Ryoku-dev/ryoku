package route

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"ryoku/oni/internal/gate/catalog"
)

// menu is a free provider listing n tool-calling chat models m00, m01, ...
func menu(id, baseURL string, n int) catalog.Provider {
	p := free(id, baseURL, 100)
	p.Models = nil
	for i := range n {
		p.Models = append(p.Models, catalog.Model{ID: fmt.Sprintf("m%02d", i), Name: fmt.Sprintf("%s m%02d", id, i), Context: 128000, Tools: true})
	}
	return p
}

// Automatic routing reaches only the models the person selected; a
// provider with none selected routes all its models when it lists at most
// AutoListLimit and none when it lists more, and its view says so; named
// routes and strict ids reach any listed model.
func TestAutomaticRoutingUsesSelectedModels(t *testing.T) {
	long := newUpstream(t, says("long"))
	short := newUpstream(t, says("short"))
	var mu sync.Mutex
	var favourites []string
	selected := func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), favourites...)
	}
	set := func(ids ...string) {
		mu.Lock()
		favourites = ids
		mu.Unlock()
	}
	big := menu("big", long.URL, AutoListLimit+1)
	r, _ := newRouter(t, setup{providers: []catalog.Provider{big, menu("small", short.URL, AutoListLimit)}, selected: selected})
	notes := func() map[string]string {
		out := map[string]string{}
		for _, v := range r.Providers(context.Background()) {
			out[v.ID] = v.Automatic
		}
		return out
	}
	if n := notes(); n["small"] != "" || !strings.HasPrefix(n["big"], "It lists 21 models, so none routes automatically") {
		t.Fatalf("notes %q", n)
	}
	for range 3 {
		if text, _ := ask(t, r, hello(), Plan{}); text != "short" {
			t.Fatalf("an unselected model of a long listing answered: %q", text)
		}
	}
	if long.hits() != 0 {
		t.Fatal("the long listing was asked")
	}

	set("big/m07")
	if text, final := ask(t, r, hello(), Plan{Mode: Smart}); text != "long" || final.Model != "big/m07" {
		t.Fatalf("the favourite was not used: %q %+v", text, final)
	}
	if n := notes(); n["big"] != "Only the one model you selected routes automatically." || n["small"] != "" {
		t.Fatalf("notes %q", n)
	}

	// a setting selects a model too, and a provider with a selection routes
	// nothing else
	r2, _ := newRouter(t, setup{providers: []catalog.Provider{withSetting(menu("big", long.URL, 30), "m12"), withSetting(menu("small", short.URL, 3), "m01")}})
	for range 3 {
		_, final := ask(t, r2, hello(), Plan{Mode: Smart})
		if final.Model != "big/m12" && final.Model != "small/m01" {
			t.Fatalf("an unselected model answered: %+v", final)
		}
	}
	for _, plan := range []Plan{{Candidates: []string{"big/m20"}}, {Candidates: []string{"small/m02"}, Strict: true}} {
		if _, final := ask(t, r2, hello(), plan); final.Model != plan.Candidates[0] {
			t.Fatalf("%+v reached %s", plan, final.Model)
		}
	}

	// with only a long listing and nothing selected, the refusal says why
	r3, _ := newRouter(t, setup{providers: []catalog.Provider{menu("big", long.URL, 30)}})
	_, err := r3.Stream(context.Background(), hello(), Plan{})
	if err == nil || !strings.Contains(err.Error(), "lists 30 models and none is selected for automatic routing; mark the ones to use as favourites.") {
		t.Fatalf("refusal: %v", err)
	}
}

func withSetting(p catalog.Provider, model string) catalog.Provider {
	p.Settings = map[string]catalog.ModelSetting{model: {Tools: catalog.ToolsYes}}
	return p
}

// A refusal that says the model is not served fails over before the first
// byte and rests that model: a 404, or a 400 or 403 whose code says so or
// whose message names the model as unknown or not served. Words that do
// not name the model end the request, as before.
func TestModelNotServedFailsOver(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		name   string
		status int
		body   string
	}{
		{"free.ai", http.StatusBadRequest, `{"error":{"message":"'m00' is not a model this endpoint serves"}}`},
		{"chat code", http.StatusBadRequest, `{"error":{"message":"The model does not exist","type":"invalid_request_error","code":"model_not_found"}}`},
		{"messages", http.StatusBadRequest, `{"type":"error","error":{"type":"not_found_error","message":"model: m00"}}`},
		{"responses", http.StatusForbidden, `{"error":{"message":"Model m00 is not available on this project","type":"invalid_request_error","code":null}}`},
		{"not found", http.StatusNotFound, `{"error":{"message":"nope"}}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			gone := newUpstream(t, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(c.status)
				_, _ = w.Write([]byte(c.body))
			})
			good := newUpstream(t, says("ok"))
			r, db := newRouter(t, setup{providers: []catalog.Provider{menu("gone", gone.URL, 1), menu("good", good.URL, 1)}, now: func() time.Time { return now }})
			text, final := ask(t, r, hello(), Plan{Mode: Smart})
			if text != "ok" || final.Attempts != 2 || !strings.Contains(final.Reason, "gone/m00: model missing") {
				t.Fatalf("answered %q with %+v", text, final)
			}
			rests, _ := db.Cooldowns(now)
			if len(rests) != 1 || rests[0].Provider != "gone" || rests[0].Model != "m00" || rests[0].Until.Sub(now) != 24*time.Hour {
				t.Fatalf("rests %+v", rests)
			}
		})
	}
	for _, c := range []struct {
		status int
		text   string
		code   string
		kind   failureKind
	}{
		{400, "'m00' is not a model this endpoint serves", "", failureModel},
		{422, "Unknown model m00", "", failureModel},
		{400, "the tool 'lookup' was not found", "", failureFatal},
		{400, "'other' is not a model this endpoint serves", "", failureFatal},
		{400, "bad", "model_not_found", failureModel},
		{500, "m00 not found", "", failureUpstream},
	} {
		if got := classifyFailure(&upstreamError{status: c.status, text: c.text, code: c.code}, "m00", now); got.kind != c.kind {
			t.Errorf("%d %q %q: kind %d, want %d", c.status, c.text, c.code, got.kind, c.kind)
		}
	}
}

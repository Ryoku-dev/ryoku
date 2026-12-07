package route

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"ryoku/oni/internal/gate/catalog"
	"ryoku/oni/internal/gate/ledger"
	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
)

// Each candidate is asked through the codec of the protocol its provider
// speaks, and a plan that needs one protocol only reaches providers that
// speak it.
func TestEachProviderIsAskedInItsOwnProtocol(t *testing.T) {
	chat := newUpstream(t, says("chat"))
	anthropic := newUpstream(t, says("anthropic"))
	responses := newUpstream(t, says("responses"))
	a := free("claude", anthropic.URL, 100)
	a.Protocol = proto.Anthropic
	o := free("gpt", responses.URL, 99)
	o.Protocol = proto.Responses
	r, _ := newRouter(t, setup{providers: []catalog.Provider{free("open", chat.URL, 98), a, o}})

	for _, c := range []struct {
		candidate string
		kind      proto.Kind
		server    *upstream
	}{
		{"open/chat", proto.Chat, chat},
		{"claude/chat", proto.Anthropic, anthropic},
		{"gpt/chat", proto.Responses, responses},
	} {
		text, _ := ask(t, r, hello(), Plan{Candidates: []string{c.candidate}, Strict: true})
		if text != string(c.kind) || c.server.last().Kind != c.kind {
			t.Fatalf("%s answered %q, its provider was sent %q", c.candidate, text, c.server.last().Kind)
		}
	}

	text, final := ask(t, r, hello(), Plan{Protocol: proto.Responses})
	if text != "responses" || final.Provider != "gpt" {
		t.Fatalf("a plan needing Responses answered %q from %s", text, final.Provider)
	}
}

// With no provider speaking the protocol a request needs, the request is
// refused in words that say so.
func TestNoProviderSpeaksTheNeededProtocol(t *testing.T) {
	chat := newUpstream(t, says("chat"))
	r, _ := newRouter(t, setup{providers: []catalog.Provider{free("open", chat.URL, 98)}})
	_, err := r.Stream(context.Background(), hello(), Plan{Protocol: proto.Anthropic})
	var refused *llm.NoRoute
	if !errors.As(err, &refused) {
		t.Fatalf("got %v", err)
	}
	want := "This request uses what only a provider speaking Anthropic Messages can honour, and none is available. Add a key for such a provider in Oni."
	if refused.Reason != want {
		t.Fatalf("reason %q, want %q", refused.Reason, want)
	}
	if chat.hits() != 0 {
		t.Fatal("a provider of another protocol was asked")
	}
}

// A conversation keeps the model that answered it while that model stays
// available and the stickiness lasts; others get the plan's own order.
func TestAConversationKeepsItsModel(t *testing.T) {
	c := &clock{now: time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)}
	var served atomic.Bool
	best := newUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		if served.CompareAndSwap(false, true) {
			refuses(http.StatusInternalServerError, "busy")(w, r)
			return
		}
		says("best")(w, r)
	})
	other := newUpstream(t, says("other"))
	r, _ := newRouter(t, setup{providers: []catalog.Provider{free("best", best.URL, 100), free("other", other.URL, 50)}, now: c.Now})
	plan := Plan{Conversation: "conv-1", Sticky: 30 * time.Minute}

	if text, final := ask(t, r, hello(), plan); text != "other" || !strings.HasPrefix(final.Reason, "failed over from best/chat") {
		t.Fatalf("first turn: %q, %q", text, final.Reason)
	}
	c.Add(5 * time.Minute) // the best model's rest is over
	if text, final := ask(t, r, hello(), plan); text != "other" || final.Reason != "kept for this conversation" {
		t.Fatalf("second turn: %q, %q", text, final.Reason)
	}
	if text, final := ask(t, r, hello(), Plan{Conversation: "conv-2", Sticky: 30 * time.Minute}); text != "best" || final.Reason != "first in route auto" {
		t.Fatalf("another conversation: %q, %q", text, final.Reason)
	}
	c.Add(31 * time.Minute)
	if text, _ := ask(t, r, hello(), plan); text != "best" {
		t.Fatalf("an expired stickiness still kept %q", text)
	}
	// a strict plan is never moved
	if text, final := ask(t, r, hello(), Plan{Candidates: []string{"other/chat"}, Strict: true, Conversation: "conv-2", Sticky: time.Hour}); text != "other" || final.Reason != "named by the client" {
		t.Fatalf("strict: %q, %q", text, final.Reason)
	}
}

// The reason a model answered names the route, the mode or the kind of
// work it was first for.
func TestReasonNamesTheRoute(t *testing.T) {
	good := newUpstream(t, says("ok"))
	r, _ := newRouter(t, setup{providers: []catalog.Provider{free("good", good.URL, 100)}})
	light := hello()
	light.Light = true
	for _, c := range []struct {
		req  llm.Request
		plan Plan
		want string
	}{
		{hello(), Plan{Mode: Smart}, "first in route smart"},
		{hello(), Plan{Mode: Fast}, "first in route fast"},
		{hello(), Plan{Route: "work", Candidates: []string{"good/chat"}}, "first in route work"},
		{light, Plan{}, "first for light work"},
	} {
		if _, final := ask(t, r, c.req, c.plan); final.Reason != c.want {
			t.Fatalf("plan %+v: reason %q, want %q", c.plan, final.Reason, c.want)
		}
	}
}

// Automatic routing never spends on a paid model; one answers when the plan
// names it.
func TestAutomaticRoutingNeverReachesAPaidModel(t *testing.T) {
	paid := newUpstream(t, says("paid"))
	cheap := newUpstream(t, says("free"))
	billed := free("billed", paid.URL, 100)
	billed.Tier, billed.Auth = catalog.TierPaid, catalog.AuthBearer
	mixed := free("mixed", paid.URL, 99)
	mixed.Models[0].Tier = catalog.TierPaid
	keys := map[string]KeyState{"billed": catalog.KeyStored}
	r, _ := newRouter(t, setup{providers: []catalog.Provider{billed, mixed, free("free", cheap.URL, 10)}, keys: keys})
	for _, mode := range []Mode{Auto, Fast, Smart} {
		if text, _ := ask(t, r, hello(), Plan{Mode: mode}); text != "free" {
			t.Fatalf("%s answered %q", mode, text)
		}
	}
	if paid.hits() != 0 {
		t.Fatalf("automatic routing reached a paid model %d times", paid.hits())
	}
	if text, final := ask(t, r, hello(), Plan{Candidates: []string{"billed/chat"}, Strict: true}); text != "paid" || final.Model != "billed/chat" {
		t.Fatalf("a named paid model answered %q from %s", text, final.Model)
	}
}

// A request with tools passes models that cannot call them, and a model
// whose tool support nobody knows unless it is named.
func TestToolsGoOnlyToModelsThatCallThem(t *testing.T) {
	noTools := newUpstream(t, says("no tools"))
	tools := newUpstream(t, says("tools"))
	plain := free("plain", noTools.URL, 100)
	plain.Models[0].Tools = false
	r, _ := newRouter(t, setup{providers: []catalog.Provider{plain, free("tools", tools.URL, 10)}})
	if text, _ := ask(t, r, withTool(hello()), Plan{}); text != "tools" {
		t.Fatalf("a tool request answered %q", text)
	}
	if noTools.hits() != 0 {
		t.Fatal("a model without tools was sent a tool request")
	}
	if text, _ := ask(t, r, hello(), Plan{}); text != "no tools" {
		t.Fatalf("without tools the best model should answer, got %q", text)
	}
}

// Automatic routing reaches a listed model only when it is free and its
// tool support is known; a model whose tool support nobody knows answers
// when named, and a paid one only then.
func TestListedModelsUnknownToolsAndPrices(t *testing.T) {
	server := newUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/models") {
			_, _ = w.Write([]byte(`{"data":[
				{"id":"paid-best","pricing":{"prompt":"0.1","completion":"0.1"},"supported_parameters":["tools"]},
				{"id":"mystery:free","pricing":{"prompt":"0","completion":"0"}},
				{"id":"known:free","pricing":{"prompt":"0","completion":"0"},"supported_parameters":["tools"]}
			]}`))
			return
		}
		says("answered")(w, r)
	})
	// a free provider with a key: what its listing prices is paid
	router := catalog.Provider{ID: "router", Name: "Router", Tier: catalog.TierFree, Auth: catalog.AuthBearer, BaseURL: server.URL}
	r, _ := newRouter(t, setup{providers: []catalog.Provider{router}, keys: map[string]KeyState{"router": catalog.KeyStored}, discover: true})
	views := map[string]ModelView{}
	for _, v := range r.Models(context.Background(), true) {
		views[v.ID] = v
	}
	if v := views["router/paid-best"]; v.Tier != catalog.TierPaid || !v.Listed {
		t.Fatalf("the priced model of a free provider = %+v", v)
	}
	if v := views["router/mystery:free"]; v.ToolsKnown || v.Tools {
		t.Fatalf("the model without tool facts = %+v", v)
	}
	for _, mode := range []Mode{Auto, Fast, Smart} {
		if _, final := ask(t, r, withTool(hello()), Plan{Mode: mode}); final.Model != "router/known:free" {
			t.Fatalf("%s answered from %s", mode, final.Model)
		}
	}
	for _, named := range []string{"router/mystery:free", "router/paid-best"} {
		if _, final := ask(t, r, withTool(hello()), Plan{Candidates: []string{named}, Strict: true}); final.Model != named {
			t.Fatalf("naming %s answered from %s", named, final.Model)
		}
	}
}

// A picture goes only to a model that reads pictures; when none in use can,
// the refusal names the providers that could.
func TestPicturesGoOnlyToModelsThatSee(t *testing.T) {
	blind := newUpstream(t, says("a guess"))
	sighted := newUpstream(t, says("it says hello"))
	sees := free("sighted", sighted.URL, 10)
	sees.Models[0].Vision = true
	r, _ := newRouter(t, setup{providers: []catalog.Provider{free("blind", blind.URL, 100), sees}})
	picture := llm.Request{Messages: []llm.Message{{Role: llm.RoleUser, Content: "read this", Images: []llm.Image{{Mime: "image/png", Data: []byte("png")}}}}}
	if text, _ := ask(t, r, picture, Plan{}); text != "it says hello" || blind.hits() != 0 {
		t.Fatalf("a picture answered %q; the blind model was asked %d times", text, blind.hits())
	}
	_, err := r.Stream(context.Background(), picture, Plan{Candidates: []string{"blind/chat"}, Strict: true})
	var refused *llm.NoRoute
	if !errors.As(err, &refused) || !refused.NoVision || !strings.Contains(refused.Reason, "cannot read pictures") {
		t.Fatalf("a picture for a blind named model got %v", err)
	}

	r, _ = newRouter(t, setup{providers: []catalog.Provider{free("blind", blind.URL, 100)}})
	_, err = r.Stream(context.Background(), picture, Plan{})
	if !errors.As(err, &refused) || !refused.NoVision || !strings.Contains(refused.Reason, "Anthropic") {
		t.Fatalf("with no model in use that sees the router said %v", err)
	}
}

// A tool's pictures prefer a model that sees, and go to a blind one, left
// out, when nothing else can answer.
func TestToolPicturesFallBackToABlindModel(t *testing.T) {
	blind := newUpstream(t, says("blind"))
	r, _ := newRouter(t, setup{providers: []catalog.Provider{free("blind", blind.URL, 100)}})
	req := llm.Request{Messages: []llm.Message{
		{Role: llm.RoleUser, Content: "look"},
		{Role: llm.RoleTool, ToolCallID: "1", Content: "screenshot", Images: []llm.Image{{Mime: "image/png", Data: []byte("png")}}},
	}}
	if text, _ := ask(t, r, req, Plan{}); text != "blind" || blind.last().Vision {
		t.Fatalf("answered %q, vision %v", text, blind.last().Vision)
	}
}

// Local-only requests never leave this computer.
func TestLocalOnlyNeverReachesAHostedModel(t *testing.T) {
	hosted := newUpstream(t, says("hosted"))
	r, _ := newRouter(t, setup{providers: []catalog.Provider{free("hosted", hosted.URL, 100)}})
	_, err := r.Stream(context.Background(), hello(), Plan{LocalOnly: true})
	var refused *llm.NoRoute
	if !errors.As(err, &refused) || !strings.Contains(refused.Reason, "No model on this computer") {
		t.Fatalf("got %v", err)
	}
	_, err = r.Stream(context.Background(), hello(), Plan{LocalOnly: true, Strict: true, Candidates: []string{"hosted/chat"}})
	if !errors.As(err, &refused) || !strings.Contains(refused.Reason, "may only use local models") {
		t.Fatalf("a hosted model named under local only got %v", err)
	}
	if hosted.hits() != 0 {
		t.Fatal("a local-only request left the computer")
	}
}

// A refusal names what kept the nearest model out, so a harness whose
// prompt outgrows a small window is told so instead of only "no model".
func TestARefusalSaysWhatKeptTheNearestModelOut(t *testing.T) {
	small := newUpstream(t, says("small"))
	p := free("small", small.URL, 100)
	p.Models[0].Context = 64
	r, _ := newRouter(t, setup{providers: []catalog.Provider{p}})
	long := llm.Request{Messages: []llm.Message{{Role: llm.RoleUser, Content: strings.Repeat("words that fill a window ", 200)}}}
	_, err := r.Stream(context.Background(), long, Plan{})
	var refused *llm.NoRoute
	if !errors.As(err, &refused) || !strings.Contains(refused.Reason, "small chat came nearest, but its window of 64 tokens is smaller than this request") {
		t.Fatalf("got %v", err)
	}
	if small.hits() != 0 {
		t.Fatal("a request larger than the window was sent")
	}
}

// A provider that refuses optional schema keywords is sent tools without
// them; others get the schema as it came.
func TestPlainSchemaProvidersGetPlainTools(t *testing.T) {
	strict := newUpstream(t, says("plain"))
	lax := newUpstream(t, says("lax"))
	cohere := free("strict", strict.URL, 100)
	cohere.PlainSchemas = true
	r, _ := newRouter(t, setup{providers: []catalog.Provider{cohere, free("lax", lax.URL, 100)}})
	ask(t, r, withTool(hello()), Plan{Candidates: []string{"strict/chat"}, Strict: true})
	ask(t, r, withTool(hello()), Plan{Candidates: []string{"lax/chat"}, Strict: true})
	var plainSchema, laxSchema map[string]any
	_ = json.Unmarshal(strict.last().Tools[0], &plainSchema)
	_ = json.Unmarshal(lax.last().Tools[0], &laxSchema)
	if _, kept := plainSchema["additionalProperties"]; kept || plainSchema["properties"] == nil {
		t.Fatalf("the plain provider was sent %v", plainSchema)
	}
	if _, kept := laxSchema["additionalProperties"]; !kept {
		t.Fatalf("the schema was changed for a provider that takes it: %v", laxSchema)
	}
}

// The model list says which models a request could reach now and, as a
// sentence, why the others cannot.
func TestModelViewsSayWhyAModelIsUnavailable(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	good := newUpstream(t, says("ok"))
	keyed := free("keyed", good.URL, 50)
	keyed.Auth, keyed.Tier = catalog.AuthBearer, catalog.TierCredits
	r, db := newRouter(t, setup{providers: []catalog.Provider{free("open", good.URL, 90), keyed, free("resting", good.URL, 80)}, now: func() time.Time { return now }})
	if err := db.SetCooldown(ledger.Cooldown{Provider: "resting", Model: "chat", Until: now.Add(time.Hour), Reason: "rate limit"}); err != nil {
		t.Fatal(err)
	}
	views := map[string]ModelView{}
	for _, v := range r.Models(context.Background(), false) {
		views[v.ID] = v
	}
	if v := views["open/chat"]; !v.Available || v.Reason != "" {
		t.Fatalf("open = %+v", v)
	}
	if v := views["keyed/chat"]; v.Available || v.Reason != "Needs a key in Kura." {
		t.Fatalf("keyed = %+v", v)
	}
	if v := views["resting/chat"]; v.Available || v.Reason != "Resting until 13:00 UTC (rate limit)." || v.CooldownUntil == nil {
		t.Fatalf("resting = %+v", v)
	}
	if v := views["openrouter/nvidia/nemotron-3.5-lightning:free"]; v.Available || v.Reason != "Its provider is turned off." {
		t.Fatalf("a turned-off provider's model = %+v", v)
	}
}

// The provider list shows what each provider's answers said of its
// allowance, refilled once a window resets, its documented limits where no
// live window covers them, and what Oni sent there today.
func TestProviderViewsShowAllowanceAndUse(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	c := &clock{now: now}
	server := newUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("x-ratelimit-limit-requests", "1000")
		w.Header().Set("x-ratelimit-remaining-requests", "998")
		w.Header().Set("x-ratelimit-reset-requests", "30s")
		says("hi")(w, r)
	})
	r, _ := newRouter(t, setup{providers: []catalog.Provider{free("lim", server.URL, 80)}, now: c.Now})
	ask(t, r, hello(), Plan{})
	view := func() ProviderView {
		for _, v := range r.Providers(context.Background()) {
			if v.ID == "lim" {
				return v
			}
		}
		t.Fatal("no provider lim")
		return ProviderView{}
	}
	v := view()
	if v.Limits == nil || len(v.Limits.Windows) != 1 || *v.Limits.Windows[0].Remaining != 998 || v.Limits.Today.Requests != 1 || v.Limits.Today.Tokens != 15 || v.Limits.Month.Requests != 1 {
		t.Fatalf("limits = %+v", v.Limits)
	}
	if !v.Enabled || v.Available != 1 || v.Free != 1 || v.Models != 1 {
		t.Fatalf("provider = %+v", v)
	}
	c.Add(time.Minute)
	if w := view().Limits.Windows[0]; *w.Remaining != 1000 || w.Reset != nil {
		t.Fatalf("a window past its reset is not full again: %+v", w)
	}
	windows := limitWindows("groq", nil, now)
	if len(windows) != 2 || windows[0].Source != ledger.FromDocumented || windows[1].Span != ledger.SpanDay {
		t.Fatalf("groq's documented windows = %+v", windows)
	}
}

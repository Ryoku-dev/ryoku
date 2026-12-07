package route

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"ryoku/oni/internal/gate/catalog"
	"ryoku/oni/internal/gate/ledger"
	"ryoku/oni/internal/gate/local"
)

// A running llama.cpp server is found, and its model answers ahead of a
// hosted one of the same class under every mode; a request that names a
// hosted model in its plan keeps the plan's order.
func TestALocalServerAnswersFirstWithinItsClass(t *testing.T) {
	var chats atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/models":
			_, _ = io.WriteString(w, `{"data":[{"id":"llama3.1-8b","meta":{"n_ctx":8192,"n_params":8000000000}},{"id":"julia","architecture":{"output_modalities":["decisions"]}}]}`)
		case r.URL.Path == "/props":
			_, _ = io.WriteString(w, `{"default_generation_settings":{"n_ctx":8192},"chat_template_caps":{"supports_tool_calls":true}}`)
		case strings.HasPrefix(r.URL.Path, "/v1/fake/"):
			chats.Add(1)
			says("local")(w, r)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	hosted := newUpstream(t, says("hosted"))
	r, _ := newRouter(t, setup{providers: []catalog.Provider{free("hosted", hosted.URL, 100)}})
	r.opts.Local = local.New(func() []local.Address {
		return []local.Address{{ID: catalog.LlamaCpp, URL: "http://127.0.0.1:1/v1"}, {ID: "llamacpp-9931", URL: server.URL + "/v1"}}
	}, nil)
	t.Cleanup(r.opts.Local.Close)

	for _, mode := range []Mode{Auto, Fast, Smart, Local} {
		text, final := ask(t, r, withTool(hello()), Plan{Mode: mode})
		if text != "local" || final.Model != "llamacpp-9931/llama3.1-8b" || final.Context != 8192 {
			t.Fatalf("%s answered %q from %+v", mode, text, final)
		}
	}
	if hosted.hits() != 0 || chats.Load() != 4 {
		t.Fatalf("hosted asked %d times, local %d", hosted.hits(), chats.Load())
	}
	if text, _ := ask(t, r, hello(), Plan{Candidates: []string{"hosted/chat", "llamacpp-9931/llama3.1-8b"}}); text != "hosted" {
		t.Fatalf("a listed plan answered %q", text)
	}
	providers := r.Providers(t.Context())
	if providers[0].ID != catalog.LlamaCpp || providers[0].Running || providers[1].ID != "llamacpp-9931" || !providers[1].Running || providers[1].Available != 1 {
		t.Fatalf("local providers = %+v, %+v", providers[0], providers[1])
	}
}

func mk(id string, local bool, class string, params int64, place int) candidate {
	e := &entry{p: catalog.Provider{ID: id}, local: local, place: place}
	return candidate{e: e, m: &catalog.Model{ID: "chat", Params: params, Class: class}, named: -1}
}

func ids(list []candidate) string {
	var out []string
	for _, c := range list {
		out = append(out, c.e.p.ID)
	}
	return strings.Join(out, " ")
}

// The class a request needs comes first, then standard, then the other end;
// within a class local before hosted, then the person's server order and
// size; the local route keeps server order then the largest model; light
// work takes the smallest local model first.
func TestOrderByClass(t *testing.T) {
	strongHosted := mk("strong-hosted", false, Strong, 0, 3)
	standardHosted := mk("standard-hosted", false, Standard, 0, 4)
	lightHosted := mk("light-hosted", false, Light, 0, 5)
	bigLocal := mk("big-local", true, Strong, 32e9, 1)
	smallLocal := mk("small-local", true, Light, 2e9, 0)
	tinyLocal := mk("tiny-local", true, Light, 1e9, 2)
	all := []candidate{lightHosted, standardHosted, strongHosted, tinyLocal, smallLocal, bigLocal}
	for _, c := range []struct {
		o    order
		want string
	}{
		{order{mode: Auto, tier: Strong}, "big-local strong-hosted standard-hosted small-local tiny-local light-hosted"},
		{order{mode: Auto, tier: Standard}, "standard-hosted big-local strong-hosted small-local tiny-local light-hosted"},
		{order{mode: Fast, tier: Light}, "small-local tiny-local light-hosted standard-hosted big-local strong-hosted"},
		{order{mode: Local}, "small-local big-local tiny-local strong-hosted standard-hosted light-hosted"},
		{order{light: true}, "tiny-local small-local big-local light-hosted standard-hosted strong-hosted"},
	} {
		list := append([]candidate(nil), all...)
		sortCandidates(list, c.o)
		if got := ids(list); got != c.want {
			t.Errorf("%+v:\n got %s\nwant %s", c.o, got, c.want)
		}
	}
}

// Measured time breaks ties within a class in steps that double, so
// noise does not reorder the table; a model never measured counts as quick.
func TestMeasuredTimeBreaksTiesInSteps(t *testing.T) {
	timed := func(id string, place int, latency time.Duration) candidate {
		c := mk(id, false, Standard, 0, place)
		c.stat, c.hasStat = ledger.Stat{Latency: latency, TTFB: latency / 2}, true
		return c
	}
	slow := timed("slow", 0, 3*time.Second)
	first := timed("first", 1, 900*time.Millisecond)
	close := timed("close", 2, 600*time.Millisecond)
	fast := timed("fast", 3, 200*time.Millisecond)
	unmeasured := mk("unmeasured", false, Standard, 0, 4)
	list := []candidate{slow, first, close, fast, unmeasured}
	sortCandidates(list, order{mode: Auto, tier: Standard})
	if got := ids(list); got != "fast unmeasured first close slow" {
		t.Fatalf("order %s", got)
	}
	list = []candidate{slow, first, close, fast, unmeasured}
	sortCandidates(list, order{mode: Fast, tier: Light})
	if got := ids(list); got != "unmeasured fast close first slow" {
		t.Fatalf("fast order %s", got)
	}
}

package route

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"ryoku/oni/internal/gate/catalog"
	"ryoku/oni/internal/gate/local"
)

// A running Ollama is found, its chat model answers ahead of every hosted
// one under every mode, and a request that names a hosted model in its
// plan keeps the plan's order.
func TestALocalServerAnswersFirst(t *testing.T) {
	var chats atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v1/models":
			_, _ = io.WriteString(w, `{"data":[{"id":"llama3.2:latest"},{"id":"nomic-embed-text:latest"}]}`)
		case r.URL.Path == "/api/show":
			_, _ = io.WriteString(w, `{"capabilities":["completion","tools"],"details":{"parameter_size":"3B"},"model_info":{"general.architecture":"llama","llama.context_length":32768},"parameters":"num_ctx 8192"}`)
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
	r.opts.Local = local.New(func() map[string]string {
		return map[string]string{catalog.OllamaLocal: server.URL + "/v1", catalog.LlamaCpp: "http://127.0.0.1:1/v1"}
	}, nil)
	t.Cleanup(r.opts.Local.Close)

	for _, mode := range []Mode{Auto, Fast, Smart} {
		text, final := ask(t, r, withTool(hello()), Plan{Mode: mode})
		if text != "local" || final.Model != "ollama-local/llama3.2:latest" || final.Context != 8192 {
			t.Fatalf("%s answered %q from %+v", mode, text, final)
		}
	}
	if hosted.hits() != 0 || chats.Load() != 3 {
		t.Fatalf("hosted asked %d times, local %d", hosted.hits(), chats.Load())
	}
	if text, _ := ask(t, r, hello(), Plan{Candidates: []string{"hosted/chat", "ollama-local/llama3.2:latest"}}); text != "hosted" {
		t.Fatalf("a listed plan answered %q", text)
	}
	providers := r.Providers(t.Context())
	if providers[0].ID != catalog.LlamaCpp || providers[0].Running || providers[1].ID != catalog.OllamaLocal || !providers[1].Running || providers[1].Available != 1 {
		t.Fatalf("local providers = %+v, %+v", providers[0], providers[1])
	}
}

// Automatic order: local before hosted in every mode, the user's server
// order among local ones; light work takes the smallest local model first.
func TestRouteOrderLocalHostedAndLight(t *testing.T) {
	mk := func(id string, local bool, params int64, speed, place int) candidate {
		e := &entry{p: catalog.Provider{ID: id}, local: local, place: place}
		return candidate{e: e, m: &catalog.Model{ID: "chat", Params: params, SpeedRank: speed, Light: params > 0 && params <= catalog.LightParams}, named: -1}
	}
	large := mk("llamacpp", true, 8e9, 0, 0)
	small := mk("ollama-local", true, 1e9, 0, 1)
	hosted := mk("free", false, 0, 100, 2)
	for _, mode := range []Mode{Auto, Fast, Smart} {
		list := []candidate{hosted, small, large}
		sortCandidates(list, order{mode: mode})
		if list[0].e.p.ID != "llamacpp" || list[2].e.p.ID != "free" {
			t.Fatalf("%s order: %s, %s, %s", mode, list[0].e.p.ID, list[1].e.p.ID, list[2].e.p.ID)
		}
	}
	list := []candidate{hosted, large, small}
	sortCandidates(list, order{light: true})
	if list[0].e.p.ID != "ollama-local" || list[1].e.p.ID != "llamacpp" || list[2].e.p.ID != "free" {
		t.Fatalf("light order: %s, %s, %s", list[0].e.p.ID, list[1].e.p.ID, list[2].e.p.ID)
	}
}

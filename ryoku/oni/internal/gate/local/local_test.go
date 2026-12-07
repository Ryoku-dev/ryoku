package local

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"ryoku/oni/internal/gate/catalog"
)

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) Add(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

// probeAt is a probe whose servers are at the given addresses, the other
// one at a port that refuses at once.
func probeAt(addresses map[string]string, now func() time.Time) *Probe {
	all := map[string]string{catalog.LlamaCpp: "http://127.0.0.1:1/v1", catalog.OllamaLocal: "http://127.0.0.1:1/v1"}
	for id, address := range addresses {
		all[id] = address
	}
	return New(func() map[string]string { return all }, now)
}

func server(t *testing.T, id string, servers []Server) Server {
	t.Helper()
	for _, s := range servers {
		if s.Provider.ID == id {
			return s
		}
	}
	t.Fatalf("no server %s", id)
	return Server{}
}

// Both servers report vision, tools and size; llama.cpp's window is the one
// it runs, Ollama's the num_ctx it was given; and the answer is trusted for
// the TTL.
func TestServersReportWhatTheirModelsCanDo(t *testing.T) {
	for _, id := range IDs {
		t.Run(id, func(t *testing.T) {
			var asked atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/models", "/v1/models":
					asked.Add(1)
					_, _ = io.WriteString(w, `{"data":[{"id":"models/capture-model.gguf","architecture":{"input_modalities":["text","image"]},"meta":{"n_ctx":16384,"n_ctx_train":32768,"n_params":2000000000}},{"id":"nomic-embed-text"}]}`)
				case "/api/show":
					_, _ = io.WriteString(w, `{"capabilities":["completion","vision","tools"],"model_info":{"general.architecture":"lfm","lfm.context_length":32768,"general.parameter_count":2000000000},"parameters":"num_ctx 8192"}`)
				case "/props":
					_, _ = io.WriteString(w, `{"default_generation_settings":{"n_ctx":12288},"chat_template_caps":{"supports_tool_calls":true,"reasoning_effort_levels":["low","high"]},"modalities":{"vision":true}}`)
				default:
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			c := &clock{now: time.Date(2026, 11, 11, 9, 0, 0, 0, time.UTC)}
			p := probeAt(map[string]string{id: srv.URL + "/v1"}, c.Now)
			defer p.Close()
			for range 2 {
				s := server(t, id, p.Servers(context.Background(), false))
				if !s.Running || len(s.Provider.Models) != 1 || s.Provider.Tier != catalog.TierLocal || !s.Provider.Keyless {
					t.Fatalf("server = %+v", s)
				}
				m := s.Provider.Models[0]
				want := 12288
				if id == catalog.OllamaLocal {
					want = 8192
				}
				if !m.Vision || !m.Tools || m.Params != 2e9 || m.Context != want || !m.Light || m.Name != "capture-model" {
					t.Fatalf("model = %+v, want context %d", m, want)
				}
			}
			if asked.Load() != 1 {
				t.Fatalf("asked %d times within the TTL", asked.Load())
			}
			c.Add(ttl + time.Second)
			p.Servers(context.Background(), false)
			p.Servers(context.Background(), true)
			if asked.Load() != 3 {
				t.Fatalf("asked %d times after the TTL and a fresh ask, want 3", asked.Load())
			}
		})
	}
}

// A props answer that is broken or says no vision never makes a model see.
func TestABadPropsAnswerInventsNothing(t *testing.T) {
	for _, answer := range []string{`{`, `{"modalities":{"vision":false}}`} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/models":
				_, _ = io.WriteString(w, `{"data":[{"id":"model"}]}`)
			case "/props":
				_, _ = io.WriteString(w, answer)
			default:
				http.NotFound(w, r)
			}
		}))
		p := probeAt(map[string]string{catalog.LlamaCpp: srv.URL + "/v1"}, nil)
		s := server(t, catalog.LlamaCpp, p.Servers(context.Background(), true))
		if !s.Running || len(s.Provider.Models) != 1 || s.Provider.Models[0].Vision {
			t.Fatalf("invented vision from %q: %+v", answer, s)
		}
		p.Close()
		srv.Close()
	}
}

// A llama.cpp router lists models it has not loaded; asking one for its
// props would load it, so it is not asked.
func TestAnUnloadedRouterModelIsNotLoaded(t *testing.T) {
	var props atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/models":
			_, _ = io.WriteString(w, `{"data":[{"id":"small","status":{"value":"unloaded"},"architecture":{"input_modalities":["text","image"]}},{"id":"big","status":{"value":"loaded"}}]}`)
		case "/props":
			props.Add(1)
			if r.URL.Query().Get("model") != "big" || r.URL.Query().Get("autoload") != "false" {
				http.Error(w, "the listing loaded a model", http.StatusInternalServerError)
				return
			}
			_, _ = io.WriteString(w, `{"default_generation_settings":{"n_ctx":4096}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	p := probeAt(map[string]string{catalog.LlamaCpp: srv.URL + "/v1"}, nil)
	defer p.Close()
	s := server(t, catalog.LlamaCpp, p.Servers(context.Background(), true))
	if !s.Running || len(s.Provider.Models) != 2 || !s.Provider.Models[0].Vision || s.Provider.Models[1].Context != 4096 || props.Load() != 1 {
		t.Fatalf("router listing = %+v, props asked %d times", s, props.Load())
	}
}

// A server that is not running is reported so, quickly, and never as an
// error; an address off this computer and the local network is never
// reached.
func TestOnlyThisComputerAndTheLocalNetwork(t *testing.T) {
	for address, allowed := range map[string]bool{
		"127.0.0.1:11434": true, "[::1]:8080": true, "192.168.1.20:11434": true, "10.0.0.5:80": true, "[fd00::7]:80": true,
		"203.0.113.9:11434": false, "169.254.169.254:80": false, "[2001:db8::1]:80": false, "8.8.8.8:53": false, "[::ffff:8.8.8.8]:53": false,
	} {
		if err := onlyPrivate("tcp", address, nil); (err == nil) != allowed {
			t.Fatalf("%s: %v, allowed %v", address, err, allowed)
		}
	}
	p := probeAt(map[string]string{catalog.OllamaLocal: "http://203.0.113.9:11434/v1"}, nil)
	defer p.Close()
	started := time.Now()
	for _, s := range p.Servers(context.Background(), true) {
		if s.Running {
			t.Fatalf("%s reads as running", s.Provider.ID)
		}
	}
	if time.Since(started) > time.Second {
		t.Fatalf("asking took %s", time.Since(started))
	}
	req, _ := http.NewRequest(http.MethodGet, "http://203.0.113.9:11434/v1/models", nil)
	if resp, err := p.Do(req); err == nil {
		resp.Body.Close()
		t.Fatal("a public address was reached")
	}
}

// The shapes each server answers in are read as they come.
func TestServerAnswerShapes(t *testing.T) {
	var props llamaProps
	for _, c := range []struct {
		answer string
		window int
	}{
		{`{"default_generation_settings":{"n_ctx":12288},"n_ctx":8192}`, 12288},
		{`{"n_ctx":8192}`, 8192},
		{`{"model_info":{"n_ctx":4096}}`, 4096},
		{`{"default_generation_settings":{"n_ctx":0}}`, 0},
	} {
		props = llamaProps{}
		if err := json.Unmarshal([]byte(c.answer), &props); err != nil {
			t.Fatal(err)
		}
		if got := props.contextWindow(); got != c.window {
			t.Fatalf("%s gave %d, want %d", c.answer, got, c.window)
		}
	}
	for size, want := range map[string]int64{"2B": 2e9, "7.6B": 7.6e9, "270M": 270e6, "big": 0, "-1B": 0} {
		if got := parameterSize(size); got != want {
			t.Fatalf("%s read as %d, want %d", size, got, want)
		}
	}
	var show ollamaShow
	_ = json.Unmarshal([]byte(`{"capabilities":["completion","tools","thinking"],"details":{"parameter_size":"2B"},"model_info":{"general.architecture":"lfm","lfm.context_length":2048}}`), &show)
	m := catalog.Model{}
	applyOllama(&m, show, 8192)
	if !m.Tools || !m.Reasoning || m.Vision || m.Context != 2048 || m.Params != 2e9 {
		t.Fatalf("a window larger than training must be cut to it: %+v", m)
	}
}

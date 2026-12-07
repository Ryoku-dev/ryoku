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

// second is the id of the second default server.
const second = catalog.LlamaCpp + "-9931"

// probeAt is a probe whose two default servers are at the given addresses,
// any other at a port that refuses at once.
func probeAt(addresses map[string]string, now func() time.Time) *Probe {
	all := []Address{{ID: catalog.LlamaCpp, URL: "http://127.0.0.1:1/v1"}, {ID: second, URL: "http://127.0.0.1:1/v1"}}
	for i := range all {
		if address, ok := addresses[all[i].ID]; ok {
			all[i].URL = address
		}
	}
	return New(func() []Address { return all }, now)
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

// A server reports vision, tools, size and the window it runs; a model
// whose output is decisions or speech is left out; the person's settings
// and a class are applied; and the answer is trusted for the TTL.
func TestServersReportWhatTheirModelsCanDo(t *testing.T) {
	var asked atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/models", "/v1/models":
			asked.Add(1)
			_, _ = io.WriteString(w, `{"data":[
				{"id":"models/capture-model.gguf","architecture":{"input_modalities":["text","image"],"output_modalities":["text"]},"meta":{"n_ctx":16384,"n_ctx_train":32768,"n_params":2000000000}},
				{"id":"nomic-embed-text"},
				{"id":"julia","architecture":{"input_modalities":["text"],"output_modalities":["decisions"]},"meta":{"n_params":144192769}},
				{"id":"voice","architecture":{"input_modalities":["text"],"output_modalities":["audio"]}}
			]}`)
		case "/props":
			_, _ = io.WriteString(w, `{"default_generation_settings":{"n_ctx":12288},"chat_template_caps":{"supports_tool_calls":true,"reasoning_effort_levels":["low","high"]},"modalities":{"vision":true}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := &clock{now: time.Date(2026, 11, 11, 9, 0, 0, 0, time.UTC)}
	addresses := []Address{{ID: catalog.LlamaCpp, URL: srv.URL + "/v1"}}
	p := New(func() []Address { return addresses }, c.Now)
	defer p.Close()
	for range 2 {
		s := server(t, catalog.LlamaCpp, p.Servers(context.Background(), false))
		if !s.Running || len(s.Provider.Models) != 1 || s.Provider.Tier != catalog.TierLocal || !s.Provider.Keyless || s.Provider.Name != "llama.cpp at "+srv.Listener.Addr().String() {
			t.Fatalf("server = %+v", s)
		}
		m := s.Provider.Models[0]
		if !m.Vision || !m.Tools || m.ToolsBy != catalog.ToolsByServer || m.Params != 2e9 || m.Context != 12288 || m.Class != catalog.ClassLight || m.ClassBy != catalog.ClassBySize || m.Name != "capture-model" {
			t.Fatalf("model = %+v", m)
		}
	}
	if asked.Load() != 1 {
		t.Fatalf("asked %d times within the TTL", asked.Load())
	}
	addresses[0].Settings = map[string]catalog.ModelSetting{"models/capture-model.gguf": {Class: catalog.ClassStrong, Tools: catalog.ToolsNo}}
	if m := server(t, catalog.LlamaCpp, p.Servers(context.Background(), false)).Provider.Models[0]; m.Class != catalog.ClassStrong || m.Tools || m.ToolsBy != catalog.ToolsBySetting {
		t.Fatalf("the person's settings were not applied: %+v", m)
	}
	c.Add(ttl + time.Second)
	p.Servers(context.Background(), false)
	p.Servers(context.Background(), true)
	if asked.Load() != 3 {
		t.Fatalf("asked %d times after the TTL and a fresh ask, want 3", asked.Load())
	}
	// a server no longer listed is forgotten, and asked anew when listed again
	addresses = []Address{}
	if servers := p.Servers(context.Background(), false); len(servers) != 0 {
		t.Fatalf("an empty list gave %+v", servers)
	}
	addresses = []Address{{ID: catalog.LlamaCpp, URL: srv.URL + "/v1"}}
	p.Servers(context.Background(), false)
	if asked.Load() != 4 {
		t.Fatalf("a server listed again was not asked: %d", asked.Load())
	}
}

// With no list given, the two default addresses are asked: llama-server's
// older 8080 and its current 9931.
func TestDefaultServers(t *testing.T) {
	p := New(nil, nil)
	defer p.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	servers := p.Servers(ctx, true)
	if len(servers) != 2 || servers[0].Provider.ID != catalog.LlamaCpp || servers[0].Provider.BaseURL != "http://127.0.0.1:8080/v1" ||
		servers[1].Provider.ID != second || servers[1].Provider.BaseURL != "http://127.0.0.1:9931/v1" {
		t.Fatalf("defaults = %+v", servers)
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
	p := probeAt(map[string]string{second: "http://203.0.113.9:11434/v1"}, nil)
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
}

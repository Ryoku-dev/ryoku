package gate

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"ryoku/oni/internal/gate/local"
	"ryoku/oni/internal/settings"
	"ryoku/oni/wire"
)

// outbound counts every request that would leave for a provider, and sends
// none of them.
type outbound struct {
	mu    sync.Mutex
	hosts []string
}

func (o *outbound) RoundTrip(req *http.Request) (*http.Response, error) {
	o.mu.Lock()
	o.hosts = append(o.hosts, req.URL.Host)
	o.mu.Unlock()
	return nil, errors.New("this test sends nothing out")
}

func (o *outbound) seen() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return slices.Clone(o.hosts)
}

// recordingKura holds every key and records each use, answering for the
// provider without sending anything.
type recordingKura struct {
	outbound
	items []string
}

func (k *recordingKura) KeyState(string) string { return "stored" }

func (k *recordingKura) Do(_ context.Context, item string, req *http.Request) (*http.Response, error) {
	k.mu.Lock()
	k.items = append(k.items, item)
	k.mu.Unlock()
	k.outbound.RoundTrip(req)
	return &http.Response{StatusCode: http.StatusNotFound, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("{}")), Request: req}, nil
}

// silentServers are listeners for the local servers that accept and close,
// so probing them is counted and no server answers.
type silentServers struct {
	mu      sync.Mutex
	accepts int
	remote  []string
}

func (s *silentServers) listen(t *testing.T) string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			s.mu.Lock()
			s.accepts++
			s.remote = append(s.remote, conn.RemoteAddr().String())
			s.mu.Unlock()
			conn.Close()
		}
	}()
	return "http://" + l.Addr().String() + "/v1"
}

// freshGate is a Gate nobody chose a provider for, whose every way out is
// counted: the direct client, Kura, and the local probes.
func freshGate(t *testing.T) (*Gate, string, *outbound, *recordingKura, *silentServers) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	servers := &silentServers{}
	cfg := defaultConfig()
	cfg.Local = map[string]string{}
	for _, id := range local.IDs {
		cfg.Local[id] = servers.listen(t)
	}
	path := filepath.Join(home, "gate.json")
	if err := settings.WriteFile(path, cfg); err != nil {
		t.Fatal(err)
	}
	kura := &recordingKura{}
	g, err := Open(Options{ConfigPath: path, LedgerPath: filepath.Join(home, "ledger.db"), SavedDir: filepath.Join(home, "saved"), Kura: kura})
	if err != nil {
		t.Fatal(err)
	}
	out := &outbound{}
	g.plain.Transport = out
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	go g.Serve(ctx, l)
	t.Cleanup(func() {
		cancel()
		g.Close()
	})
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		if _, on := g.listening(); on {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the Gate never started serving")
		}
	}
	return g, "http://" + l.Addr().String(), out, kura, servers
}

// TestNothingChosenContactsNoProvider: a Gate turned on with no provider
// chosen lists every provider, answers model and completion requests, and
// sends nothing to any of them; only the local servers on loopback are
// probed.
func TestNothingChosenContactsNoProvider(t *testing.T) {
	g, url, out, kura, servers := freshGate(t)
	providers := g.Providers(context.Background())
	if len(providers) < 40 {
		t.Fatalf("only %d providers are offered", len(providers))
	}
	for _, p := range providers {
		if p.Kind == kindLocal {
			// off until chosen, and nothing answers at the silent ports
			if p.Enabled || p.Health != "off" || !strings.HasPrefix(p.BaseURL, "http://127.0.0.1:") {
				t.Fatalf("local server %+v", p)
			}
			continue
		}
		if p.Enabled || p.Health != "off" || p.Tier == "" || p.SignupURL == "" || p.Key != "" {
			t.Fatalf("a built-in provider nobody chose is %+v", p)
		}
	}
	if _, err := g.Models(context.Background(), wire.GateModelsArgs{Refresh: true}); err != nil {
		t.Fatal(err)
	}
	token, err := g.ClientToken("generic")
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"chat", "anthropic"} {
		req, _ := http.NewRequest(http.MethodPost, url+protocolPath[kind], strings.NewReader(requestBody(kind, "oni/auto", true, false)))
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body := readBody(t, resp)
		if message, ok := errorMessage(kind, body); resp.StatusCode != http.StatusServiceUnavailable || !ok || message != nothingOn {
			t.Fatalf("%s: %d %s", kind, resp.StatusCode, body)
		}
	}
	if result, _ := g.Test(context.Background(), "oni/auto", func(string) {}); result.OK || result.Error != nothingOn {
		t.Fatalf("gate.test %+v", result)
	}
	// the account reads run in the background; closing waits for them
	g.Close()
	if hosts := out.seen(); len(hosts) != 0 {
		t.Fatalf("providers nobody chose were contacted: %v", hosts)
	}
	if hosts := kura.seen(); len(hosts) != 0 {
		t.Fatalf("Kura was asked to reach %v", hosts)
	}
	servers.mu.Lock()
	defer servers.mu.Unlock()
	if servers.accepts == 0 {
		t.Fatal("the local servers were never probed")
	}
	for _, remote := range servers.remote {
		if host, _, _ := net.SplitHostPort(remote); !net.ParseIP(host).IsLoopback() {
			t.Fatalf("a local probe came from %s", remote)
		}
	}
}

// TestSavingAKeyTurnsOnThatProviderAlone: naming a key for one provider
// switches that one on, and only its host is asked for anything; sending
// it back switched off turns it off again.
func TestSavingAKeyTurnsOnThatProviderAlone(t *testing.T) {
	g, _, out, kura, _ := freshGate(t)
	got, err := g.PutProvider(context.Background(), wire.Provider{ID: "groq", Key: "GROQ_API_KEY"})
	if err != nil {
		t.Fatal(err)
	}
	if !got.Enabled || got.Key != "GROQ_API_KEY" {
		t.Fatalf("groq after its key was saved: %+v", got)
	}
	var on []string
	for _, p := range g.Providers(context.Background()) {
		if p.Enabled {
			on = append(on, p.ID)
		}
	}
	if !slices.Equal(on, []string{"groq"}) {
		t.Fatalf("switched on: %v", on)
	}
	if _, err := g.Models(context.Background(), wire.GateModelsArgs{Refresh: true}); err != nil {
		t.Fatal(err)
	}
	for _, host := range kura.seen() {
		if host != "api.groq.com" {
			t.Fatalf("a provider other than groq was asked: %v", kura.seen())
		}
	}
	if len(kura.seen()) == 0 || !slices.Equal(slices.Compact(kura.items), []string{"GROQ_API_KEY"}) {
		t.Fatalf("groq's listing was not read with its key: %v %v", kura.seen(), kura.items)
	}
	if hosts := out.seen(); len(hosts) != 0 {
		t.Fatalf("providers were contacted directly: %v", hosts)
	}

	got.Enabled = false
	if got, err = g.PutProvider(context.Background(), got); err != nil || got.Enabled {
		t.Fatalf("groq could not be switched off: %+v %v", got, err)
	}
	if got, err = g.PutProvider(context.Background(), wire.Provider{ID: "groq", Key: "GROQ_SECOND_KEY"}); err != nil || !got.Enabled {
		t.Fatalf("a new key did not switch groq back on: %+v %v", got, err)
	}
	if got, err := g.PutProvider(context.Background(), wire.Provider{ID: "ollama-local", Enabled: true}); err != nil || !got.Enabled {
		t.Fatalf("a local server could not be switched on: %+v %v", got, err)
	}
	if got, err := g.PutProvider(context.Background(), wire.Provider{ID: "ollama-local"}); err != nil || got.Enabled {
		t.Fatalf("a local server could not be switched off: %+v %v", got, err)
	}
	if !bytes.Contains(mustRead(t, g.opts.ConfigPath), []byte(`"enabled": false`)) {
		t.Fatal("the choice to switch a provider off is not kept")
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

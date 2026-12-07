// Package local finds the model servers the user runs on this computer or
// the local network, llama.cpp and Ollama, asks each what models it serves
// and what they can do, and reaches them through a client that refuses any
// other address.
package local

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"sync"
	"time"

	"ryoku/oni/internal/gate/catalog"
	"ryoku/oni/internal/gate/proto"
)

const (
	// ttl is how long a server's model list is trusted before the server
	// is asked again.
	ttl = 30 * time.Second
	// askBudget bounds asking a server for its models. One that is not
	// running refuses at once; one off the network gives up here.
	askBudget = 2 * time.Second
	// FirstByteBudget is how long a local model has to start answering: it
	// may first have to load from disk and read a long prompt on a small GPU.
	FirstByteBudget = 5 * time.Minute
)

// IDs are the local providers in routing order: the user's llama.cpp, then
// Ollama.
var IDs = []string{catalog.LlamaCpp, catalog.OllamaLocal}

// DefaultAddresses are where each local server listens out of the box.
func DefaultAddresses() map[string]string {
	return map[string]string{
		catalog.LlamaCpp:    "http://127.0.0.1:8080/v1",
		catalog.OllamaLocal: "http://127.0.0.1:11434/v1",
	}
}

// Server is one local provider and whether its server answered when last
// asked. Refused, when set, says why Oni will not reach it.
type Server struct {
	Provider catalog.Provider
	Running  bool
	Refused  string
}

// remoteNote marks a server on another machine of the private network.
const remoteNote = "This server is on another machine of your network, so Oni cannot check which program answers there; it is used because you set this address."

// Probe remembers what each local server said and reaches them. Every
// server is asked, a switched-off one too, so the app can offer it; the
// router never sends a request to one that is off.
type Probe struct {
	addresses func() map[string]string
	now       func() time.Time
	dialer    *net.Dialer
	client    *http.Client

	mu    sync.Mutex
	found map[string]*found
}

// found is one server's last answer, for the address it was asked at.
type found struct {
	mu      sync.Mutex
	address string
	at      time.Time
	running bool
	refused string
	models  []catalog.Model
}

// New makes a probe. addresses gives each local provider's address when it
// is needed, nil or a missing entry meaning the default; now is the clock,
// nil meaning time.Now.
func New(addresses func() map[string]string, now func() time.Time) *Probe {
	if now == nil {
		now = time.Now
	}
	p := &Probe{
		addresses: addresses,
		now:       now,
		dialer:    &net.Dialer{Timeout: askBudget, Control: onlyPrivate},
		found:     make(map[string]*found),
	}
	p.client = &http.Client{
		Transport: &http.Transport{
			// a proxy would carry a request for this computer somewhere else
			Proxy:                 nil,
			DialContext:           p.dial,
			MaxIdleConns:          8,
			MaxIdleConnsPerHost:   4,
			IdleConnTimeout:       90 * time.Second,
			ResponseHeaderTimeout: FirstByteBudget,
		},
		// a local server has no reason to send a model request elsewhere
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return p
}

// dial connects and, before anything is written, checks who listens there.
// Every connection is checked, so a server replaced after it was asked is
// caught too.
func (p *Probe) dial(ctx context.Context, network, address string) (net.Conn, error) {
	conn, err := p.dialer.DialContext(ctx, network, address)
	if err != nil {
		return nil, err
	}
	if remote, ok := conn.RemoteAddr().(*net.TCPAddr); !ok {
		_ = conn.Close()
		return nil, &RefusedError{Address: address}
	} else if err := checkListener(remote.AddrPort()); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return conn, nil
}

// Do sends a request to a local server.
func (p *Probe) Do(req *http.Request) (*http.Response, error) {
	return p.client.Do(req)
}

// Close drops idle connections to the servers.
func (p *Probe) Close() {
	p.client.CloseIdleConnections()
}

// Servers are the local providers with the models their servers serve. With
// fresh set every server is asked now; otherwise an answer younger than 30
// seconds stands.
func (p *Probe) Servers(ctx context.Context, fresh bool) []Server {
	defaults := DefaultAddresses()
	var configured map[string]string
	if p.addresses != nil {
		configured = p.addresses()
	}
	servers := make([]Server, 0, len(IDs))
	for _, id := range IDs {
		address := configured[id]
		if address == "" {
			address = defaults[id]
		}
		provider := blank(id)
		provider.BaseURL = address
		running, refused, models := p.models(ctx, id, address, fresh)
		provider.Models = models
		if remote(address) {
			provider.Note = remoteNote
		}
		servers = append(servers, Server{Provider: provider, Running: running, Refused: refused})
	}
	return servers
}

// blank is a local provider before its server is asked.
func blank(id string) catalog.Provider {
	p := catalog.Provider{ID: id, Tier: catalog.TierLocal, Protocol: proto.Chat, Auth: catalog.AuthNone, Keyless: true}
	switch id {
	case catalog.OllamaLocal:
		p.Name, p.Signup, p.Note = "Ollama", "https://ollama.com/download", "Install Ollama and run ollama serve."
	case catalog.LlamaCpp:
		p.Name, p.Signup, p.Note = "llama.cpp", "https://github.com/ggml-org/llama.cpp", "Run llama-server -m with your model file, such as model.gguf."
	}
	return p
}

// models are a server's models, asking it when its answer is stale or was
// for another address. A list is replaced whole on each ask and never
// changed, so callers share it and must not change it.
func (p *Probe) models(ctx context.Context, id, address string, fresh bool) (bool, string, []catalog.Model) {
	p.mu.Lock()
	f := p.found[id]
	if f == nil {
		f = &found{}
		p.found[id] = f
	}
	p.mu.Unlock()
	f.mu.Lock()
	defer f.mu.Unlock()
	now := p.now()
	if !fresh && f.address == address && !f.at.IsZero() && now.Sub(f.at) < ttl {
		return f.running, f.refused, f.models
	}
	var running bool
	var refused string
	var models []catalog.Model
	if err := p.reach(ctx, address); err != nil {
		if r, ok := errors.AsType[*RefusedError](err); ok {
			refused = r.Error()
		}
	} else {
		running, models = p.ask(ctx, id, address)
	}
	f.address, f.at, f.running, f.refused, f.models = address, now, running, refused, models
	return running, refused, models
}

// reach connects to a server's address once, so what listens there is
// checked and a refusal is told apart from a server that is not running.
func (p *Probe) reach(ctx context.Context, address string) error {
	u, err := url.Parse(address)
	if err != nil || u.Hostname() == "" {
		return fmt.Errorf("local server address %q: %w", address, err)
	}
	port := u.Port()
	if port == "" {
		port = "80"
		if u.Scheme == "https" {
			port = "443"
		}
	}
	ctx, cancel := context.WithTimeout(ctx, askBudget)
	defer cancel()
	conn, err := p.dial(ctx, "tcp", net.JoinHostPort(u.Hostname(), port))
	if err != nil {
		return err
	}
	return conn.Close()
}

// remote says address names another machine rather than this one.
func remote(address string) bool {
	u, err := url.Parse(address)
	if err != nil {
		return false
	}
	ip, err := netip.ParseAddr(u.Hostname())
	if err != nil {
		return u.Hostname() != "localhost"
	}
	return !ip.Unmap().IsLoopback()
}

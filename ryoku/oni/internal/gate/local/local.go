// Package local finds the llama.cpp servers the person runs on this computer
// or the local network, at the addresses they listed, asks each what models
// it serves and what they can do, and reaches them through a client that
// refuses any other address. It also runs the optional local decider: a
// llama-server Oni starts, on loopback, with a small decision model.
package local

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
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

// Address is one llama.cpp server the person listed: its provider id, the
// address its OpenAI paths go under, and the person's settings for its
// models.
type Address struct {
	ID       string
	URL      string
	Settings map[string]catalog.ModelSetting
}

// Defaults are the servers listed until the person changes the list:
// llama-server as its older builds and most guides start it, on 8080, and
// as current builds start it, on 9931.
func Defaults() []Address {
	return []Address{
		{ID: catalog.LlamaCpp, URL: "http://127.0.0.1:8080/v1"},
		{ID: catalog.LlamaCpp + "-9931", URL: "http://127.0.0.1:9931/v1"},
	}
}

// Name is how a server at address is shown.
func Name(address string) string {
	if u, err := url.Parse(address); err == nil && u.Host != "" {
		return "llama.cpp at " + u.Host
	}
	return "llama.cpp"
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
// server listed is asked, a switched-off one too, so the app can offer it;
// the router never sends a request to one that is off.
type Probe struct {
	addresses func() []Address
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

// New makes a probe. addresses gives the servers the person listed, in
// routing order, when they are needed; nil means Defaults. now is the clock,
// nil meaning time.Now.
func New(addresses func() []Address, now func() time.Time) *Probe {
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

// Servers are the listed servers with the models each serves, settled with
// the person's settings. With fresh set every server is asked now;
// otherwise an answer younger than 30 seconds stands.
func (p *Probe) Servers(ctx context.Context, fresh bool) []Server {
	addresses := Defaults()
	if p.addresses != nil {
		addresses = p.addresses()
	}
	p.forget(addresses)
	servers := make([]Server, 0, len(addresses))
	for _, a := range addresses {
		provider := catalog.Provider{
			ID: a.ID, Name: Name(a.URL), Tier: catalog.TierLocal, Protocol: proto.Chat, Auth: catalog.AuthNone, Keyless: true,
			BaseURL: a.URL, Note: startNote, Settings: a.Settings,
		}
		running, refused, models := p.models(ctx, a.ID, a.URL, fresh)
		provider.Models = models
		if remote(a.URL) {
			provider.Note = remoteNote
		}
		servers = append(servers, Server{Provider: catalog.Settle(provider), Running: running, Refused: refused})
	}
	return servers
}

// startNote says how a llama.cpp server is started.
const startNote = "Run llama-server -m with your model file, such as model.gguf, and list its address here."

// forget drops what was found of servers no longer listed.
func (p *Probe) forget(addresses []Address) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for id := range p.found {
		if !slices.ContainsFunc(addresses, func(a Address) bool { return a.ID == id }) {
			delete(p.found, id)
		}
	}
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
		running, models = p.ask(ctx, address)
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

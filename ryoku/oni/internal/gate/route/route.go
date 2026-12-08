// Package route picks the model that answers a Gate request and fails over
// when it cannot: it filters the providers and models that can take the
// request, decides the class of model the request needs (by rules that
// always answer, refined by an optional decider), orders the candidates by
// that class, asks each through the codec of the protocol it speaks, and
// records every attempt in the ledger. It knows no wire protocol itself.
package route

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"ryoku/oni/internal/gate/catalog"
	"ryoku/oni/internal/gate/discover"
	"ryoku/oni/internal/gate/ledger"
	"ryoku/oni/internal/gate/local"
	"ryoku/oni/internal/gate/proto"
)

// Doer is how a request reaches a provider; the endpoint supplies it. It
// attaches the provider's key when Kura holds one and sends the request as
// it is otherwise. A refusal it wants the client to see as it is, such as
// a locked Kura, comes back as a *proto.Problem and ends the request.
type Doer interface {
	Do(ctx context.Context, p catalog.Provider, req *http.Request) (*http.Response, error)
}

// KeyState is what Kura says of a provider's key.
type KeyState = catalog.KeyState

// Options configure a Router.
type Options struct {
	Catalog *catalog.Table
	Ledger  *ledger.DB
	// Local finds the model servers on this computer; nil means none. A
	// local server is reached through it, never through Doer.
	Local *local.Probe
	// Discover adds what providers' own listings say; nil means the table
	// as it is.
	Discover *discover.Lister
	Codecs   map[proto.Kind]proto.Codec
	Doer     Doer
	// KeyState says what Kura holds for a provider; the endpoint asks Kura.
	KeyState func(providerID string) KeyState
	// Disabled says the user turned a provider off; nil means none is.
	Disabled func(providerID string) bool
	// Logins are the harness sign-ins added as providers; nil means none.
	Logins Logins
	// Selected are the provider/model ids the person marked as favourites;
	// with the models that have a setting they are the models an automatic
	// order may use (see AutoListLimit). nil means none is marked.
	Selected func() []string
	// Now is the clock; nil means time.Now.
	Now func() time.Time
}

// Mode is how an automatic order picks the class of model.
type Mode int

const (
	// Auto decides the class each user turn needs, by the rules and the
	// decider, and keeps it for the turn's tool-loop steps.
	Auto Mode = iota
	// Fast asks for a light model, the quickest by measured time to first
	// token.
	Fast
	// Smart asks for a strong model.
	Smart
	// Local keeps the person's order of local servers, then the largest
	// model, as the local route always has.
	Local
)

func (m Mode) String() string {
	switch m {
	case Fast:
		return "fast"
	case Smart:
		return "smart"
	case Local:
		return "local"
	}
	return "auto"
}

// Plan is what the endpoint resolved a client's model name to.
type Plan struct {
	// Candidates are ordered exact provider/model ids; empty means the
	// automatic order of Mode over everything in use.
	Candidates []string
	Mode       Mode
	LocalOnly  bool
	// Strict is an exact model named by the client: the first candidate
	// answers or the request fails, never another.
	Strict bool
	// Conversation is the stickiness key, may be empty.
	Conversation string
	// Sticky is how long a conversation keeps the model that answered it.
	Sticky time.Duration
	// Client is the client id the ledger counts under.
	Client string
	// Route names the route the plan came from, for the reason a model
	// answered; empty uses the mode's name.
	Route string
	// Protocol, when set, limits the candidates to providers speaking it:
	// the request carries what only that protocol can honour.
	Protocol proto.Kind
	// TestTools is a tools test of the one model a strict plan names: it is
	// sent the tools whatever is known of it.
	TestTools bool
	// Requested is the model name the client asked for when its mapping led
	// to this route: a harness's own class (haiku, opus) is a hint the
	// rules follow.
	Requested string
}

// Router routes requests.
type Router struct {
	opts Options

	mu    sync.RWMutex
	table *catalog.Table

	sticky   stickiness
	deciding deciding
}

// New makes a Router.
func New(opts Options) (*Router, error) {
	switch {
	case opts.Ledger == nil:
		return nil, errors.New("The router needs a ledger.")
	case opts.Doer == nil:
		return nil, errors.New("The router needs a way to reach providers.")
	case len(opts.Codecs) == 0:
		return nil, errors.New("The router needs at least one protocol codec.")
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	return &Router{opts: opts, table: opts.Catalog}, nil
}

// SetCatalog replaces the provider table, as when the user changed their
// custom providers.
func (r *Router) SetCatalog(t *catalog.Table) {
	r.mu.Lock()
	r.table = t
	r.mu.Unlock()
}

func (r *Router) catalog() *catalog.Table {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.table
}

func (r *Router) now() time.Time { return r.opts.Now() }

func (r *Router) keyState(p *catalog.Provider) KeyState {
	if p.Keyless {
		return catalog.KeyNone
	}
	if r.opts.KeyState == nil {
		return catalog.KeyMissing
	}
	return r.opts.KeyState(p.ID)
}

func (r *Router) disabled(id string) bool {
	return r.opts.Disabled != nil && r.opts.Disabled(id)
}

// entry is one provider as routing sees it now.
type entry struct {
	p       catalog.Provider
	local   bool
	running bool
	refused string
	// login is a harness sign-in, asked over ACP rather than HTTP
	login bool
	// place is the provider's position in the provider order: the local
	// servers in IDs order, then the table, then the sign-ins
	place int
}

// entries lists every provider: the local servers first, then the table
// with what each provider's own listing adds, then the harness sign-ins. fresh asks the local servers
// now instead of trusting a recent answer.
func (r *Router) entries(ctx context.Context, fresh bool) []entry {
	table := r.catalog().Providers()
	var servers []local.Server
	if r.opts.Local != nil {
		servers = r.opts.Local.Servers(ctx, fresh)
	}
	out := make([]entry, 0, len(servers)+len(table))
	for _, s := range servers {
		out = append(out, entry{p: s.Provider, local: true, running: s.Running, refused: s.Refused, place: len(out)})
	}
	for _, p := range table {
		// a provider turned off is never asked for its listing
		if r.opts.Discover != nil && !r.disabled(p.ID) {
			p = r.opts.Discover.Provider(p)
		}
		out = append(out, entry{p: p, place: len(out)})
	}
	return append(out, r.loginEntries(len(out))...)
}

// send sends one request to e's provider.
func (r *Router) send(ctx context.Context, e *entry, req *http.Request) (*http.Response, error) {
	if e.local {
		return r.opts.Local.Do(req)
	}
	return r.opts.Doer.Do(ctx, e.p, req)
}

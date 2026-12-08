// Package gate is the Gate as the control role uses it: the local model
// endpoint that answers Anthropic Messages, OpenAI Responses and Chat
// Completions clients, authenticates them, resolves the model they name,
// and either passes a harness's own subscription through to its native host
// or routes the request across providers. It never holds a provider key:
// Kura attaches each one on the way out.
package gate

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"ryoku/oni/internal/gate/anthropic"
	"ryoku/oni/internal/gate/catalog"
	"ryoku/oni/internal/gate/chat"
	"ryoku/oni/internal/gate/discover"
	"ryoku/oni/internal/gate/ledger"
	"ryoku/oni/internal/gate/local"
	"ryoku/oni/internal/gate/logins"
	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/gate/responses"
	"ryoku/oni/internal/gate/route"
	"ryoku/oni/internal/gate/savers"
)

// Kura is how the Gate reaches stored keys without ever holding one.
// KeyState says "stored", "locked", "missing" or "unbound" for an item the
// Gate would send to address: unbound when Kura holds it but it is not
// bound to that host. Do sends req with the item's value attached the way
// the item's binding says, and streams the answer back.
type Kura interface {
	KeyState(item, address string) string
	Do(ctx context.Context, item string, req *http.Request) (*http.Response, error)
}

// Options configure Open.
type Options struct {
	// ConfigPath is gate.json.
	ConfigPath string
	// LedgerPath is the ledger file.
	LedgerPath string
	// SavedDir keeps the originals of tool results the savers cut.
	SavedDir string
	// DecidersDir keeps the decision models downloaded for the local
	// decider; empty is deciders under Oni's data directory.
	DecidersDir string
	Kura        Kura
	// Now is the clock; nil means time.Now.
	Now func() time.Time
	// Notify tells subscribers that a topic changed; nil means nobody
	// listens.
	Notify func(topic string, data any)
	// Logins runs the harness sign-ins added as providers; nil is the
	// real one, which starts Codex or Claude Code over ACP.
	Logins LoginRunner
}

// savedTTL is how long a cut tool result can be recalled.
const savedTTL = 24 * time.Hour

// Gate is an open Gate.
type Gate struct {
	opts   Options
	ledger *ledger.DB
	probe  *local.Probe
	lister *discover.Lister
	router *route.Router
	// saved keeps each client's cut tool results apart from every other's
	saved *savers.Owned
	// codecs answer clients; the router speaks to providers through its
	// own wrapped copies, which see each attempt
	codecs map[proto.Kind]proto.Codec
	plain  *http.Client

	mu sync.Mutex
	// pass are the fixed hosts a pass-through request may go to; see
	// passthrough.go
	pass     passHosts
	cfg      config
	tbl      *catalog.Table
	sessions map[string]*session
	inflight map[string]int
	busy     int
	limits   limits
	// bodyHeld is the request body bytes held now, across all clients
	bodyHeld int64
	conns    conns
	on       bool
	bindErr  string

	trackers trackers
	serving  serving

	// loginRunner runs the harness sign-ins; logins is what each last said
	loginRunner LoginRunner
	logins      loginBook

	// runtime is the local decider's llama-server; download fetches a
	// preset decision model, replaced by tests
	runtime  local.DeciderRuntime
	download func(ctx context.Context, p local.DeciderPreset, dir string, progress func(done, total int64)) (string, error)

	bg     context.Context
	stop   context.CancelFunc
	bgWait sync.WaitGroup
}

// Open reads gate.json, opens the ledger and builds the router.
func Open(opts Options) (*Gate, error) {
	if opts.ConfigPath == "" || opts.LedgerPath == "" || opts.SavedDir == "" {
		return nil, errors.New("The Gate needs its config path, ledger path and saved directory.")
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	cfg, err := loadConfig(opts.ConfigPath)
	if err != nil {
		return nil, err
	}
	table, err := catalog.Build(cfg.Custom)
	if err != nil {
		return nil, fmt.Errorf("The custom providers in %s are not valid: %w", opts.ConfigPath, err)
	}
	led, err := ledger.Open(opts.LedgerPath)
	if err != nil {
		return nil, err
	}
	g := &Gate{
		opts:     opts,
		ledger:   led,
		saved:    savers.NewOwned(opts.SavedDir, savedTTL),
		codecs:   map[proto.Kind]proto.Codec{proto.Chat: chat.New(), proto.Anthropic: anthropic.New(), proto.Responses: responses.New()},
		plain:    plainClient(),
		pass:     defaultPassHosts(),
		cfg:      cfg,
		tbl:      table,
		sessions: make(map[string]*session),
		inflight: make(map[string]int),
		limits:   defaultLimits(),
		download: local.Download,
	}
	g.loginRunner = opts.Logins
	if g.loginRunner == nil {
		g.loginRunner = logins.ACP{}
	}
	g.bg, g.stop = context.WithCancel(context.Background())
	g.probe = local.New(g.localAddresses, opts.Now)
	d := doer{g: g}
	g.lister = discover.New(discover.Options{Store: led, Doer: d, KeyState: g.keyState, Now: opts.Now})
	routerCodecs := make(map[proto.Kind]proto.Codec, len(g.codecs))
	for kind, codec := range g.codecs {
		routerCodecs[kind] = tracked{Codec: codec, g: g}
	}
	g.router, err = route.New(route.Options{
		Catalog: table, Ledger: led, Local: g.probe, Discover: g.lister, Codecs: routerCodecs,
		Doer: d, KeyState: g.keyState, Disabled: g.disabled, Selected: g.Favourites, Now: opts.Now, Logins: loginSource{g},
	})
	if err != nil {
		g.lister.Close()
		_ = led.Close()
		return nil, err
	}
	g.applyDecider()
	g.background(g.pruneDaily)
	return g, nil
}

// pruneDaily drops usage counters past their age once a day; opening the
// ledger already did it once.
func (g *Gate) pruneDaily(ctx context.Context) {
	tick := time.NewTicker(24 * time.Hour)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			_ = g.ledger.PruneUsage(g.now().Add(-ledger.UsageKept))
		}
	}
}

// Close stops serving and the local decider, waits for background reads
// and closes the ledger.
func (g *Gate) Close() error {
	g.Stop()
	g.stop()
	g.runtime.Stop()
	g.bgWait.Wait()
	g.runtime.Stop()
	g.lister.Close()
	g.probe.Close()
	g.plain.CloseIdleConnections()
	g.mu.Lock()
	err := g.saveLocked()
	g.mu.Unlock()
	return errors.Join(err, g.ledger.Close())
}

func (g *Gate) now() time.Time { return g.opts.Now() }

func (g *Gate) notify(topic string, data any) {
	if g.opts.Notify != nil {
		g.opts.Notify(topic, data)
	}
}

// Busy says a request is in flight, which keeps the daemon from idling out.
func (g *Gate) Busy() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.busy > 0
}

// SetSwitch tells the Gate whether shell.json has it on and on which port,
// as the control role reads them; the shell owns the listening sockets.
// The local decider runs only while the Gate is on.
func (g *Gate) SetSwitch(on bool, port int) {
	g.mu.Lock()
	g.on = on
	changed := port > 0 && port != g.cfg.Port
	if changed {
		g.cfg.Port = port
		_ = g.saveLocked()
	}
	g.mu.Unlock()
	g.applyDecider()
}

// SetBindError records why the shell could not bind the Gate's port; an
// empty text clears it.
func (g *Gate) SetBindError(text string) {
	g.mu.Lock()
	g.bindErr = text
	g.mu.Unlock()
}

// Routes are the ids of every route, built-in ones first.
func (g *Gate) Routes() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	routes := g.routesLocked()
	ids := make([]string, len(routes))
	for i, r := range routes {
		ids[i] = r.ID
	}
	return ids
}

// Favourites are the provider/model ids the user marked.
func (g *Gate) Favourites() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]string(nil), g.cfg.Favourites...)
}

// background runs fn until the Gate closes, without anyone waiting for it.
func (g *Gate) background(fn func(ctx context.Context)) {
	g.bgWait.Go(func() { fn(g.bg) })
}

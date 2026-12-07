package gate

import (
	"context"
	"net/http"
	"sync"

	"ryoku/oni/internal/gate/local"
	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
)

// tracker follows one routed request's attempts: how many were made, which
// provider and model the current one asks, and which answered. The router
// reports none of this before its stream ends, and the answer's headers
// must name the model that answers before its first byte.
type tracker struct {
	mu       sync.Mutex
	attempts int
	base     string
	provider string
	model    string
	// answering is set once an attempt sent a piece of its answer.
	answering bool
	ansProv   string
	ansModel  string
}

// trackers find a request's tracker from the request the router hands its
// codecs, by the client's Origin, which every copy of the request shares.
type trackers struct {
	mu sync.Mutex
	m  map[*llm.Origin]*tracker
}

type trackerKey struct{}

// track starts following req; the returned context carries the tracker to
// the Doer, and untrack must be called once the request ends. A request Oni
// built itself gets an Origin in no protocol, which every codec renders from
// the neutral form as it would a nil one, so the request has a key too.
func (g *Gate) track(ctx context.Context, req *llm.Request) (context.Context, *tracker, func()) {
	t := &tracker{}
	if req.Origin == nil {
		req.Origin = &llm.Origin{}
	}
	origin := req.Origin
	g.trackers.mu.Lock()
	if g.trackers.m == nil {
		g.trackers.m = make(map[*llm.Origin]*tracker)
	}
	g.trackers.m[origin] = t
	g.trackers.mu.Unlock()
	return context.WithValue(ctx, trackerKey{}, t), t, func() {
		g.trackers.mu.Lock()
		delete(g.trackers.m, origin)
		g.trackers.mu.Unlock()
	}
}

func (g *Gate) trackerOf(req llm.Request) *tracker {
	if req.Origin == nil {
		return nil
	}
	g.trackers.mu.Lock()
	defer g.trackers.mu.Unlock()
	return g.trackers.m[req.Origin]
}

func trackerFrom(ctx context.Context) *tracker {
	t, _ := ctx.Value(trackerKey{}).(*tracker)
	return t
}

// begin records an attempt at target; a local server's id is known from
// its address, a hosted provider's from the Doer.
func (t *tracker) begin(target proto.Target, localID string) {
	t.mu.Lock()
	t.attempts++
	t.base, t.provider, t.model = target.BaseURL, localID, target.Model
	t.mu.Unlock()
}

// sending records the provider the Doer sends the current attempt to.
func (t *tracker) sending(providerID, baseURL string) {
	t.mu.Lock()
	if baseURL == t.base {
		t.provider = providerID
	}
	t.mu.Unlock()
}

// commit marks the current attempt as the one answering.
func (t *tracker) commit(providerID, model string) {
	t.mu.Lock()
	if !t.answering {
		t.answering, t.ansProv, t.ansModel = true, providerID, model
	}
	t.mu.Unlock()
}

// current is the provider and model of the latest attempt.
func (t *tracker) current() (string, string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.provider, t.model
}

// snapshot is what the answer's headers say.
func (t *tracker) snapshot() (provider, model string, attempts int, answered bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.answering {
		return t.ansProv, t.ansModel, t.attempts, true
	}
	return t.provider, t.model, t.attempts, false
}

// tracked is a codec as the router uses it: the same codec, watching each
// attempt it builds and the stream that answers it.
type tracked struct {
	proto.Codec
	g *Gate
}

func (c tracked) Upstream(req llm.Request, target proto.Target) (*http.Request, error) {
	if t := c.g.trackerOf(req); t != nil {
		t.begin(target, c.g.localIDAt(target.BaseURL))
	}
	return c.Codec.Upstream(req, target)
}

func (c tracked) Stream(resp *http.Response, req llm.Request, target proto.Target) llm.Stream {
	inner := c.Codec.Stream(resp, req, target)
	t := c.g.trackerOf(req)
	if t == nil {
		return inner
	}
	provider, _ := t.current()
	return &watched{Stream: inner, t: t, provider: provider, model: target.Model}
}

// watched is one attempt's answer, which marks its attempt as answering on
// its first piece of content.
type watched struct {
	llm.Stream
	t        *tracker
	provider string
	model    string
}

func (w *watched) Next() (llm.Delta, error) {
	d, err := w.Stream.Next()
	if err == nil && hasContent(d) {
		w.t.commit(w.provider, w.model)
	}
	return d, err
}

func hasContent(d llm.Delta) bool {
	return d.Text != "" || d.Reasoning != "" || d.Signature != "" || d.ToolStart != nil || d.ToolArgs != nil || len(d.ToolCalls) > 0
}

// localIDAt is the local provider listening at a base address, empty for a
// hosted one.
func (g *Gate) localIDAt(base string) string {
	configured := g.localAddresses()
	defaults := local.DefaultAddresses()
	for _, id := range local.IDs {
		address := configured[id]
		if address == "" {
			address = defaults[id]
		}
		if address == base {
			return id
		}
	}
	return ""
}

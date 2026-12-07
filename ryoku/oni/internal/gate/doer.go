package gate

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"time"

	"ryoku/oni/internal/gate/catalog"
	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/wire"
)

// lockedProblem is what a client is told when the key it needs is behind
// a locked Kura.
func lockedProblem() *proto.Problem {
	return &proto.Problem{Status: http.StatusServiceUnavailable, Code: proto.CodeLocked, Message: "Kura is locked. Unlock it in Oni."}
}

// plainClient reaches keyless providers and pass-through hosts directly.
// It never follows a redirect, which could carry a prompt or a harness's
// credential to another host, and never goes through a proxy. Every address
// a name resolves to is checked as it is dialled: one on this computer or a
// private network is refused unless the request carries a custom provider
// the user allowed there.
func plainClient() *http.Client {
	dialer := &net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second, ControlContext: catalog.DialControl}
	return &http.Client{
		Transport: &http.Transport{
			Proxy:                 nil,
			DialContext:           dialer.DialContext,
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          32,
			MaxIdleConnsPerHost:   8,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   15 * time.Second,
			ExpectContinueTimeout: time.Second,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// doer is how the router and model discovery reach a hosted provider: with
// its key through Kura when Kura holds one, and directly otherwise.
type doer struct{ g *Gate }

func (d doer) Do(ctx context.Context, p catalog.Provider, req *http.Request) (*http.Response, error) {
	if d.g.disabled(p.ID) {
		// the router and discovery never ask an off provider; this keeps
		// that true whatever asks
		return nil, fmt.Errorf("%s is switched off in Oni.", p.Name)
	}
	if t := trackerFrom(ctx); t != nil {
		t.sending(p.ID, p.BaseURL)
	}
	return d.g.send(ctx, p, d.g.keyItem(p.ID), req)
}

// deciderDoer is how a decider is reached: the same way as a provider, with
// the decider's own key item, whatever the providers' switches say.
type deciderDoer struct{ g *Gate }

func (d deciderDoer) Do(ctx context.Context, p catalog.Provider, req *http.Request) (*http.Response, error) {
	d.g.mu.Lock()
	item := d.g.cfg.Decider.Key
	d.g.mu.Unlock()
	return d.g.send(ctx, p, item, req)
}

// send sends req to p with the key Kura holds in item attached, or as it is
// for a keyless provider. Every address is checked as it is dialled, and no
// redirect is followed.
func (g *Gate) send(ctx context.Context, p catalog.Provider, item string, req *http.Request) (*http.Response, error) {
	ctx = catalog.ContextWithProvider(ctx, p)
	req = req.WithContext(ctx)
	if p.Keyless || g.opts.Kura == nil || item == "" {
		return g.plain.Do(req)
	}
	switch catalog.KeyState(g.opts.Kura.KeyState(item, req.URL.String())) {
	case catalog.KeyStored, catalog.KeyUnbound:
		// an unbound key goes to Kura too: Kura alone decides, and its
		// refusal names the item and the host
		resp, err := g.opts.Kura.Do(ctx, item, req)
		if wire.CodeOf(err) == wire.CodeLocked {
			return nil, lockedProblem()
		}
		return resp, err
	case catalog.KeyLocked:
		return nil, lockedProblem()
	}
	// without a key only what the provider shows anyone can be read
	return g.plain.Do(req)
}

// keyState is what Kura holds for a provider's key.
func (g *Gate) keyState(providerID string) catalog.KeyState {
	if g.opts.Kura == nil {
		return catalog.KeyMissing
	}
	address := ""
	if p, ok := g.table().Find(providerID); ok {
		address = p.BaseURL
	}
	switch state := catalog.KeyState(g.opts.Kura.KeyState(g.keyItem(providerID), address)); state {
	case catalog.KeyStored, catalog.KeyLocked, catalog.KeyUnbound:
		return state
	}
	return catalog.KeyMissing
}

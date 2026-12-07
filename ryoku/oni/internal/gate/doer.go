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

// anthropicHost is where a pass-through Anthropic request goes.
const anthropicHost = "https://api.anthropic.com"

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
	ctx = catalog.ContextWithProvider(ctx, p)
	req = req.WithContext(ctx)
	if p.Keyless || d.g.opts.Kura == nil {
		return d.g.plain.Do(req)
	}
	item := d.g.keyItem(p.ID)
	switch catalog.KeyState(d.g.opts.Kura.KeyState(item)) {
	case catalog.KeyStored:
		resp, err := d.g.opts.Kura.Do(ctx, item, req)
		if wire.CodeOf(err) == wire.CodeLocked {
			return nil, lockedProblem()
		}
		return resp, err
	case catalog.KeyLocked:
		return nil, lockedProblem()
	}
	// without a key only what the provider shows anyone can be read
	return d.g.plain.Do(req)
}

// keyState is what Kura holds for a provider's key.
func (g *Gate) keyState(providerID string) catalog.KeyState {
	if g.opts.Kura == nil {
		return catalog.KeyMissing
	}
	switch state := catalog.KeyState(g.opts.Kura.KeyState(g.keyItem(providerID))); state {
	case catalog.KeyStored, catalog.KeyLocked:
		return state
	}
	return catalog.KeyMissing
}

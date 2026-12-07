package gate

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// Server limits.
const (
	readHeaderTimeout = 10 * time.Second
	idleTimeout       = 60 * time.Second
	// stopGrace is how long answers under way may finish once the Gate is
	// switched off.
	stopGrace = 5 * time.Second
)

// serving is the HTTP server on the listeners the shell handed over.
type serving struct {
	mu        sync.Mutex
	srv       *http.Server
	listeners []net.Listener
	done      chan struct{}
}

// Serve answers on listeners until ctx ends or Stop is called, then closes
// them. The Gate may Serve again afterwards with new listeners, as when it
// is switched back on.
func (g *Gate) Serve(ctx context.Context, listeners ...net.Listener) error {
	if len(listeners) == 0 {
		return errors.New("The Gate has no socket to listen on.")
	}
	srv := &http.Server{
		Handler:           g.handler(),
		ReadHeaderTimeout: readHeaderTimeout,
		IdleTimeout:       idleTimeout,
		MaxHeaderBytes:    maxHeaderBytes,
		BaseContext:       func(net.Listener) context.Context { return g.bg },
	}
	done := make(chan struct{})
	g.serving.mu.Lock()
	if g.serving.srv != nil {
		g.serving.mu.Unlock()
		return errors.New("The Gate is already serving.")
	}
	g.serving.srv, g.serving.listeners, g.serving.done = srv, listeners, done
	g.serving.mu.Unlock()
	g.notifyStatus()

	g.mu.Lock()
	most := g.limits.conns
	g.mu.Unlock()
	errs := make(chan error, len(listeners))
	for _, l := range listeners {
		capped := cappedListener{Listener: l, count: &g.conns, max: most}
		go func() { errs <- srv.Serve(capped) }()
	}
	var err error
	select {
	case <-ctx.Done():
		g.stopServer(srv)
	case <-done:
	case err = <-errs:
		// a server that was stopped also ends here, maybe after a newer one
		// started serving: only this Serve's own server is stopped
		g.stopServer(srv)
	}
	if errors.Is(err, http.ErrServerClosed) {
		err = nil
	}
	return err
}

// Stop stops serving and closes the listeners; answers under way get a
// short grace to finish. It does nothing when the Gate is not serving.
func (g *Gate) Stop() {
	g.stopServer(nil)
}

// stopServer stops the server serving now; given only, it stops it only
// when that is the server serving.
func (g *Gate) stopServer(only *http.Server) {
	g.serving.mu.Lock()
	srv, listeners, done := g.serving.srv, g.serving.listeners, g.serving.done
	if srv == nil || only != nil && srv != only {
		g.serving.mu.Unlock()
		return
	}
	g.serving.srv, g.serving.listeners, g.serving.done = nil, nil, nil
	g.serving.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), stopGrace)
	defer cancel()
	if srv.Shutdown(ctx) != nil {
		_ = srv.Close()
	}
	for _, l := range listeners {
		_ = l.Close()
	}
	close(done)
	g.notifyStatus()
}

// listening says the Gate is serving, and the address of its first IPv4
// listener, or of its first one.
func (g *Gate) listening() (string, bool) {
	g.serving.mu.Lock()
	defer g.serving.mu.Unlock()
	if g.serving.srv == nil {
		return "", false
	}
	address := g.serving.listeners[0].Addr().String()
	for _, l := range g.serving.listeners {
		if tcp, ok := l.Addr().(*net.TCPAddr); ok && tcp.IP.To4() != nil {
			address = tcp.String()
			break
		}
	}
	return address, true
}

// Endpoint is the Gate's base address, like http://127.0.0.1:4102, and
// whether it is serving there now.
func (g *Gate) Endpoint() (string, bool) {
	if address, ok := g.listening(); ok {
		return "http://" + address, true
	}
	g.mu.Lock()
	port := g.cfg.Port
	g.mu.Unlock()
	return "http://" + net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), false
}

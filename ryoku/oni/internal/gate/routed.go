package gate

import (
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"time"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/gate/route"
	"ryoku/oni/internal/gate/savers"
	"ryoku/oni/internal/llm"
)

// Headers every routed answer carries.
const (
	headerModel    = "X-Oni-Model"
	headerProvider = "X-Oni-Provider"
	headerAttempts = "X-Oni-Attempts"
)

// routed answers a request through the router.
func (g *Gate) routed(w http.ResponseWriter, r *http.Request, q request, in *proto.Inbound, plan route.Plan, acct *account) {
	in, sess := g.save(q.header, q.codec, in, q.client.id)
	if sess != nil {
		acct.saved = sess.SavedBytes()
		// a request no provider took keeps none of what it cut
		defer sess.Drop()
	}
	g.mu.Lock()
	plan.Sticky = time.Duration(g.cfg.StickyMinutes) * time.Minute
	g.mu.Unlock()
	plan.Conversation, plan.Client = in.Conversation, q.client.id
	if len(in.Native) > 0 {
		plan.Protocol = in.Kind
	}
	ctx, t, untrack := g.track(r.Context(), &in.Request)
	defer untrack()
	h := &headed{ResponseWriter: w, t: t, sentAt: func() { acct.ttfb = g.now().Sub(acct.started) }}
	out := q.codec.Responder(h, in)

	stream, err := g.router.Stream(ctx, in.Request, plan)
	if err != nil {
		g.fail(r.Context(), out, err, func(p *proto.Problem, closed bool) {
			acct.routed(llm.Final{}, t, nil, p, closed)
		})
		return
	}
	defer stream.Close()
	g.keep(sess)
	for {
		d, err := stream.Next()
		if errors.Is(err, io.EOF) {
			final := stream.Final()
			closed := out.Finish(final) != nil && r.Context().Err() != nil
			acct.routed(final, t, in.Lossy, nil, closed)
			return
		}
		if err != nil {
			g.fail(r.Context(), out, err, func(p *proto.Problem, closed bool) {
				acct.routed(llm.Final{}, t, nil, p, closed)
			})
			return
		}
		if err := out.Delta(d); err != nil {
			// a responder that refuses an answer part, as one past what it
			// may hold, ends the answer; any other error is a client gone
			var p *proto.Problem
			if errors.As(err, &p) && r.Context().Err() == nil {
				_ = out.Fail(*p)
				acct.routed(llm.Final{}, t, nil, p, false)
				return
			}
			acct.routed(llm.Final{}, t, nil, nil, true)
			return
		}
	}
}

// fail ends an answer with the problem err stands for, unless the client
// already went away, and books it.
func (g *Gate) fail(ctx context.Context, out proto.Responder, err error, book func(*proto.Problem, bool)) {
	if ctx.Err() != nil {
		book(nil, true)
		return
	}
	p := g.problemOf(ctx, err)
	_ = out.Fail(*p)
	book(p, false)
}

// nothingOn is the problem of a request made while no provider is
// switched on and no local server answers.
const nothingOn = "No model provider is switched on. Choose one in Oni, under Models."

// problemOf is the problem a client is shown for a routing failure.
func (g *Gate) problemOf(ctx context.Context, err error) *proto.Problem {
	var p *proto.Problem
	if errors.As(err, &p) {
		return p
	}
	var none *llm.NoRoute
	if errors.As(err, &none) {
		message := none.Reason
		if !g.anythingOn(ctx) {
			message = nothingOn
		}
		return &proto.Problem{Status: http.StatusServiceUnavailable, Code: proto.CodeUnavailable, Message: message}
	}
	return &proto.Problem{Status: 502, Code: proto.CodeUpstream, Message: err.Error()}
}

// save passes a request's tool results through the token savers when they
// are on, and decodes the result again, so the neutral request and the
// client's own body carry the same saved results. It returns the request
// as it was and no session when nothing could be saved; a session it
// returns must be kept or dropped.
func (g *Gate) save(header http.Header, codec proto.Codec, in *proto.Inbound, owner string) (*proto.Inbound, *savers.Session) {
	sess := g.saverSession(owner)
	if sess == nil {
		return in, nil
	}
	raw, err := codec.Rewrite(in.Raw, in.Model, sess.ToolResult)
	if err != nil || sess.SavedBytes() == 0 {
		sess.Drop()
		return in, nil
	}
	again, p := codec.Decode(header, raw)
	if p != nil {
		sess.Drop()
		return in, nil
	}
	again.CountOnly = in.CountOnly
	return again, sess
}

// keep writes what a request's savers cut, now that a provider takes it.
// A failed write is told in the daemon's log: the request is already gone,
// and only a later recall of the cut text will miss it.
func (g *Gate) keep(sess *savers.Session) {
	if sess == nil {
		return
	}
	if err := sess.Keep(); err != nil {
		log.Printf("oni gate: a cut tool result was not saved: %v", err)
	}
}

// saverSession is a savers session at the configured level that keeps what
// it cuts for owner, the client that sent the request; nil when the savers
// are off.
func (g *Gate) saverSession(owner string) *savers.Session {
	g.mu.Lock()
	level := g.cfg.Savers
	g.mu.Unlock()
	if level != string(savers.Safe) && level != string(savers.Strong) {
		return nil
	}
	store, err := g.saved.For(owner)
	if err != nil {
		// with no store nothing is cut, since a cut must be recoverable
		return savers.NewSession(savers.Level(level), nil)
	}
	return savers.NewSession(savers.Level(level), store)
}

// headed is the client's response writer, which names the answering model
// in the headers just before they are sent.
type headed struct {
	http.ResponseWriter
	t *tracker
	// sentAt is called once, when the answer starts to leave.
	sentAt func()
	sent   bool
}

func (h *headed) head() {
	if h.sent {
		return
	}
	h.sent = true
	h.sentAt()
	provider, model, attempts, answered := h.t.snapshot()
	header := h.ResponseWriter.Header()
	if answered {
		header.Set(headerModel, provider+"/"+model)
		header.Set(headerProvider, provider)
	}
	header.Set(headerAttempts, strconv.Itoa(attempts))
}

func (h *headed) WriteHeader(status int) {
	h.head()
	h.ResponseWriter.WriteHeader(status)
}

func (h *headed) Write(b []byte) (int, error) {
	h.head()
	return h.ResponseWriter.Write(b)
}

func (h *headed) Flush() {
	h.head()
	if f, ok := h.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (h *headed) Unwrap() http.ResponseWriter { return h.ResponseWriter }

// anythingOn says some remote provider is switched on, or some local
// server that is on answers. A local server is asked only on loopback or
// the local network, never beyond.
func (g *Gate) anythingOn(ctx context.Context) bool {
	g.mu.Lock()
	for _, p := range g.tbl.Providers() {
		if g.enabledLocked(p.ID) {
			g.mu.Unlock()
			return true
		}
	}
	g.mu.Unlock()
	for _, s := range g.probe.Servers(ctx, false) {
		if s.Running && !g.disabled(s.Provider.ID) {
			return true
		}
	}
	return false
}

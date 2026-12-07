package control

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"ryoku/oni/internal/logbook"
	"ryoku/oni/internal/opmux"
	"ryoku/oni/internal/system/assist"
	"ryoku/oni/wire"
)

// mux is the one table of handlers both sockets share; which side may call
// an op is the protocol's table, not the handler's.
type mux struct {
	d        *daemon
	handlers map[string]opmux.Handler
}

func newMux(d *daemon) *mux { return &mux{d: d, handlers: map[string]opmux.Handler{}} }

// Handle registers h for op. Two packages answering one op is a build
// mistake that must not ship.
func (m *mux) Handle(op string, h opmux.Handler) {
	if _, ok := m.handlers[op]; ok {
		panic("onid: op " + op + " is registered twice")
	}
	m.handlers[op] = h
}

// selfRecorded ops write their own log lines.
var selfRecorded = map[string]bool{wire.OpAsk: true, wire.OpAction: true}

// recorded are the ops the request log keeps: what acts on the machine or
// changes Oni. Reads would only fill it with the app's polling.
var recorded = map[string]bool{
	wire.OpTool: true, wire.OpContext: true,
	wire.OpUseHTTP: true, wire.OpUseRun: true, wire.OpUseFill: true,
	wire.OpSettingsPatch: true, wire.OpHistoryClear: true,
	wire.OpChatNew: true, wire.OpChatStop: true, wire.OpChatDelete: true, wire.OpChatPermission: true,
	wire.OpChatSetMode: true, wire.OpChatSetModel: true, wire.OpChatSetOption: true,
	wire.OpHarnessRegister: true, wire.OpHarnessUpdate: true, wire.OpHarnessUnregister: true,
	wire.OpHarnessSelect: true, wire.OpHarnessConnect: true, wire.OpHarnessDisconnect: true,
	wire.OpHarnessRefresh: true, wire.OpHarnessModelSet: true,
	wire.OpSessionOpen: true, wire.OpSessionClose: true,
	wire.OpGateSet: true, wire.OpGateProviderPut: true, wire.OpGateProviderRemove: true,
	wire.OpGateModelFavourite: true, wire.OpGateRoutePut: true, wire.OpGateRouteRemove: true,
	wire.OpGateClientCreate: true, wire.OpGateClientPut: true, wire.OpGateClientRevoke: true,
	wire.OpApprovalsAnswer: true, wire.OpApprovalsGrantRevoke: true, wire.OpRulesSet: true,
	wire.OpKuraLock: true, wire.OpKuraUnlockPrompt: true, wire.OpProwlIndex: true,
}

// request runs one op while relaying its input, cancels and resizes, then
// writes its reply. It reports false when the connection cannot go on.
func (m *mux) request(c *conn, req *wire.Request, size int, frames <-chan frameRead) bool {
	fail := func(err error) bool {
		return c.wc.WriteMessage(wire.FailReply(req.ID, err)) == nil
	}
	if _, known := wire.Ops[req.Op]; !known {
		return fail(wire.NewError(wire.CodeUnsupported, fmt.Sprintf("Oni has no operation called %q.", req.Op)))
	}
	if !wire.Accepts(c.side, req.Op) {
		return fail(wire.NewError(wire.CodeDenied, fmt.Sprintf("The %s socket does not take %q.", c.side, req.Op)))
	}
	if size > wire.RequestCap(req.Op) {
		return fail(wire.NewError(wire.CodeTooLarge, fmt.Sprintf("The %s request is larger than it may be.", req.Op)))
	}
	h := m.handlers[req.Op]
	if h == nil {
		return fail(wire.NewError(wire.CodeUnsupported, fmt.Sprintf("This Oni does not serve %q.", req.Op)))
	}
	if !m.d.on.Load() {
		return fail(wire.NewError(wire.CodeDisabled, disabledSentence))
	}
	if err := m.admitPerson(c, req); err != nil {
		return fail(err)
	}
	who, session, err := m.requester(c, req.Session)
	if err != nil {
		return fail(err)
	}
	if who.Session != "" {
		if err := m.d.joinSession(c, who.Session); err != nil {
			fail(err)
			return false
		}
	}
	m.d.count(&m.d.calls, 1)
	defer m.d.count(&m.d.calls, -1)
	ctx, cancel := context.WithCancelCause(m.d.ctx)
	defer cancel(nil)
	cl := newCall(ctx, cancel, c, req, who, session)
	type outcome struct {
		result any
		err    error
	}
	start := time.Now()
	done := make(chan outcome, 1)
	go func() {
		var o outcome
		defer func() {
			if r := recover(); r != nil {
				o = outcome{err: fmt.Errorf("panic: %v", r)}
			}
			cancel(nil)
			done <- o
		}()
		o.result, o.err = h(cl)
	}()
	broken := false
	for {
		select {
		case o := <-done:
			cl.finish()
			if o.err != nil {
				o.err = m.replyError(req.Op, ctx, o.err)
			}
			m.log(req, who, o.result, o.err, start)
			if o.err == nil {
				m.d.sessionsChanged(c, req, o.result)
				m.d.changedBy(req.Op)
			}
			if broken {
				return false
			}
			if o.err != nil {
				return fail(o.err)
			}
			reply, err := wire.NewReply(req.ID, o.result)
			if err == nil {
				err = c.wc.WriteMessage(reply)
				if wire.CodeOf(err) == wire.CodeTooLarge {
					return fail(err)
				}
			}
			return err == nil
		case fr := <-frames:
			if broken {
				continue
			}
			if fr.err != nil {
				broken = true
				cancel(wire.NewError(wire.CodeCancelled, "The connection closed."))
				continue
			}
			if !cl.relay(fr.f) {
				broken = true
				cancel(wire.NewError(wire.CodeInvalid, "The connection broke the protocol."))
			}
		}
	}
}

// requester names the caller from the kernel and the session table. A
// session token that names no running session is refused rather than
// ignored, so a program cannot shed its session by naming a stale one.
func (m *mux) requester(c *conn, token string) (wire.Requester, *assist.Session, error) {
	who := wire.Requester{Exe: filepath.Base(c.peer.Exe), Pid: c.peer.Pid, Shielded: c.isolated}
	if token == "" {
		who.Via = c.via
		return who, nil, nil
	}
	s, ok := m.d.sessions.Lookup(token)
	if !ok {
		return who, nil, wire.NewError(wire.CodeDenied, "The session this program names is not running.")
	}
	who.Session, who.Harness = s.ID, s.Harness
	who.Shielded = who.Shielded || s.Shielded
	if _, bot := m.d.chats.ChatOfSession(s.ID); bot != "" {
		who.Bot = bot
	}
	m.d.remember(s)
	return who, &s, nil
}

// replyError gives every failure a protocol code. Anything not already
// coded is an internal fault whose detail stays in the daemon's log.
func (m *mux) replyError(op string, ctx context.Context, err error) error {
	if wire.CodeOf(err) != "" {
		return err
	}
	if ctx.Err() != nil && (errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)) {
		if cause := context.Cause(ctx); wire.CodeOf(cause) != "" {
			return cause
		}
		return wire.NewError(wire.CodeCancelled, "The request was cancelled.")
	}
	fmt.Fprintf(m.d.opts.Log, "onid: %s failed: %v\n", op, err)
	return wire.NewError(wire.CodeInternal, "Oni could not finish this request.")
}

// log writes the request log line for ops that keep one.
func (m *mux) log(req *wire.Request, who wire.Requester, result any, err error, start time.Time) {
	if !recorded[req.Op] || selfRecorded[req.Op] {
		return
	}
	r := logbook.Record{
		Time:      start,
		Op:        req.Op,
		Args:      req.Args,
		Requester: who,
		Harness:   who.Harness,
		Ms:        int(time.Since(start).Milliseconds()),
		OK:        err == nil,
	}
	if err != nil {
		r.Error, r.Code = err.Error(), wire.CodeOf(err)
	}
	switch req.Op {
	case wire.OpContext:
		var t wire.Text
		if wire.DecodeArgs(req.Args, &t) == nil {
			r.Request = t.Text
		}
		r.Response = jsonText(result)
	case wire.OpTool:
		r.Response = jsonText(result)
	}
	m.d.record(r)
}

func jsonText(v any) string {
	if v == nil {
		return ""
	}
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

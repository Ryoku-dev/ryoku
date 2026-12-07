package keeper

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"sync"
	"time"

	"ryoku/oni/internal/opmux"
	"ryoku/oni/internal/peer"
	"ryoku/oni/wire"
)

// server is one of the keeper's sockets: who may connect, and the ops it
// answers. A connection carries one request at a time.
type server struct {
	side  wire.Side
	ln    *net.UnixListener
	ops   map[string]opmux.Handler
	admit func(peer.Info) bool
	// opened and closed follow each admitted connection.
	opened, closed func()

	mu    sync.Mutex
	conns map[*net.UnixConn]bool
	wg    sync.WaitGroup
}

// Handle registers h for op.
func (s *server) Handle(op string, h opmux.Handler) { s.ops[op] = h }

// listen makes a socket only this user may connect to. The runtime
// directory is already 0700; the mode is set as well so the socket stays
// private if it is ever moved.
func listen(side wire.Side, path string, admit func(peer.Info) bool) (*server, error) {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("could not clear the old %s socket: %w", side, err)
	}
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, fmt.Errorf("could not open the %s socket: %w", side, err)
	}
	ln.SetUnlinkOnClose(true)
	if err := os.Chmod(path, 0o600); err != nil {
		ln.Close()
		return nil, fmt.Errorf("could not make the %s socket private: %w", side, err)
	}
	return &server{side: side, ln: ln, ops: map[string]opmux.Handler{}, admit: admit, conns: map[*net.UnixConn]bool{}}, nil
}

func (s *server) serve(ctx context.Context) {
	for {
		nc, err := s.ln.AcceptUnix()
		if err != nil {
			return
		}
		s.wg.Add(1)
		go s.handle(ctx, nc)
	}
}

// close stops accepting, closes every connection, which cancels its
// request, and waits for the handlers to return.
func (s *server) close() {
	s.ln.Close()
	s.mu.Lock()
	for nc := range s.conns {
		nc.Close()
	}
	s.mu.Unlock()
	s.wg.Wait()
}

// hiddenSentence answers a program whose file Kura cannot read: one that
// made itself undumpable and dialled without client.Reveal, so nothing
// says which program it is.
const hiddenSentence = "Kura cannot tell which program this is, because the program has made itself unreadable to other programs, so it refused the connection."

func (s *server) handle(ctx context.Context, nc *net.UnixConn) {
	defer s.wg.Done()
	// Everything known of the peer is read here, before the ready byte:
	// the Oni app lets its /proc entry be read only until that byte
	// arrives, and the connection keeps what was read.
	info, err := peer.Of(nc)
	if errors.Is(err, peer.ErrHidden) && info.SameUser() {
		_ = nc.SetWriteDeadline(time.Now().Add(2 * time.Second))
		_ = wire.NewConn(nc).WriteRefusal(wire.NewError(wire.CodeDenied, hiddenSentence))
		nc.Close()
		return
	}
	if err != nil || !s.admit(info) {
		nc.Close()
		return
	}
	s.mu.Lock()
	s.conns[nc] = true
	s.mu.Unlock()
	if s.opened != nil {
		s.opened()
	}
	defer func() {
		s.mu.Lock()
		delete(s.conns, nc)
		s.mu.Unlock()
		nc.Close()
		if s.closed != nil {
			s.closed()
		}
	}()
	wc := wire.NewConn(nc)
	if wc.WriteReady() != nil {
		return
	}
	link := &connection{wc: wc, info: info}
	frames := make(chan frameRead)
	stop := make(chan struct{})
	defer close(stop)
	go readFrames(wc, frames, stop)
	for {
		var fr frameRead
		select {
		case <-ctx.Done():
			return
		case fr = <-frames:
		}
		if fr.err != nil || fr.f.Type != wire.FrameMessage {
			return
		}
		m, err := wire.DecodeMessage(fr.f.Payload)
		if err != nil {
			return
		}
		switch m := m.(type) {
		case *wire.Request:
			if !s.request(ctx, link, m, len(fr.f.Payload), frames) {
				return
			}
		case *wire.Cancel, *wire.Event:
			// late signals for a request that already ended
		default:
			return
		}
	}
}

// frameRead is one frame or the error that ended the connection.
type frameRead struct {
	f   wire.Frame
	err error
}

func readFrames(wc *wire.Conn, out chan<- frameRead, stop <-chan struct{}) {
	for {
		f, err := wc.ReadFrame()
		select {
		case out <- frameRead{f, err}:
		case <-stop:
			return
		}
		if err != nil {
			return
		}
	}
}

// request runs one op while relaying its input, cancels and resizes, then
// writes its reply. It reports false when the connection cannot go on.
func (s *server) request(ctx context.Context, link *connection, req *wire.Request, size int, frames <-chan frameRead) bool {
	fail := func(err error) bool {
		return link.wc.WriteMessage(wire.FailReply(req.ID, err)) == nil
	}
	if size > wire.RequestCap(req.Op) {
		return fail(wire.NewError(wire.CodeTooLarge, fmt.Sprintf("The %s request is larger than it may be.", req.Op)))
	}
	h := s.ops[req.Op]
	if !wire.Accepts(s.side, req.Op) || h == nil {
		return fail(wire.NewError(wire.CodeUnsupported, fmt.Sprintf("The %s socket does not serve %q.", s.side, req.Op)))
	}
	cctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	c := newCall(cctx, cancel, link, req, s.side)
	type outcome struct {
		result any
		err    error
	}
	done := make(chan outcome, 1)
	go func() {
		var o outcome
		defer func() {
			if r := recover(); r != nil {
				o = outcome{err: wire.NewError(wire.CodeInternal, "Kura failed while answering this request.")}
			}
			cancel(nil)
			done <- o
		}()
		o.result, o.err = h(c)
	}()
	broken := false
	for {
		select {
		case o := <-done:
			c.finish()
			if broken {
				return false
			}
			if o.err != nil {
				return fail(replyError(o.err))
			}
			reply, err := wire.NewReply(req.ID, o.result)
			if err == nil {
				err = link.wc.WriteMessage(reply)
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
			if !c.relay(fr.f) {
				broken = true
				cancel(wire.NewError(wire.CodeInvalid, "The connection broke the protocol."))
			}
		}
	}
}

// connection is one admitted peer and what it proved.
type connection struct {
	wc   *wire.Conn
	info peer.Info

	authorized bool
}

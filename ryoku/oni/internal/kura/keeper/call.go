package keeper

import (
	"context"
	"io"
	"sync"

	"ryoku/oni/wire"
)

// call is one request in flight; it implements opmux.Call and also hands
// the run handler the terminal resizes the client sends.
type call struct {
	ctx    context.Context
	cancel context.CancelCauseFunc
	conn   *connection
	req    *wire.Request
	side   wire.Side

	input  chan []byte
	ended  chan struct{}
	endOne sync.Once
	resize chan wire.TTY

	mu       sync.Mutex
	finished bool
}

func newCall(ctx context.Context, cancel context.CancelCauseFunc, conn *connection, req *wire.Request, side wire.Side) *call {
	return &call{
		ctx: ctx, cancel: cancel, conn: conn, req: req, side: side,
		input:  make(chan []byte),
		ended:  make(chan struct{}),
		resize: make(chan wire.TTY, 8),
	}
}

func (c *call) Context() context.Context { return c.ctx }
func (c *call) Op() string               { return c.req.Op }
func (c *call) Side() wire.Side          { return c.side }

func (c *call) Decode(v any) error { return wire.DecodeArgs(c.req.Args, v) }

// Requester is the peer as the kernel names it. On the link side that is
// control; the use ops carry the real requester in their arguments.
func (c *call) Requester() wire.Requester {
	return wire.Requester{Exe: c.conn.info.Exe, Pid: c.conn.info.Pid}
}

func (c *call) Meta() wire.Meta {
	if c.req.Meta == nil {
		return wire.Meta{}
	}
	return *c.req.Meta
}

// write sends a frame for this request unless it has already replied.
func (c *call) write(send func() error) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.finished {
		return io.ErrClosedPipe
	}
	return send()
}

func (c *call) Event(name string, data any) error {
	ev, err := wire.NewEvent(c.req.ID, name, data)
	if err != nil {
		return err
	}
	return c.write(func() error { return c.conn.wc.WriteMessage(ev) })
}

func (c *call) Stdout() io.Writer { return chunkWriter{c, wire.FrameOutput} }
func (c *call) Stderr() io.Writer { return chunkWriter{c, wire.FrameError} }

func (c *call) Stdin() io.Reader { return &stdin{c: c} }

// Resizes are the terminal sizes the client sent while the request ran.
func (c *call) Resizes() <-chan wire.TTY { return c.resize }

func (c *call) finish() {
	c.mu.Lock()
	c.finished = true
	c.mu.Unlock()
}

// relay hands one client frame to the request. It reports false for a
// frame that breaks the protocol.
func (c *call) relay(f wire.Frame) bool {
	switch f.Type {
	case wire.FrameInput:
		select {
		case c.input <- f.Payload:
		case <-c.ended:
		case <-c.ctx.Done():
		}
		return true
	case wire.FrameInputEnd:
		c.endOne.Do(func() { close(c.ended) })
		return true
	case wire.FrameMessage:
		m, err := wire.DecodeMessage(f.Payload)
		if err != nil {
			return false
		}
		switch m := m.(type) {
		case *wire.Cancel:
			if m.ID == c.req.ID {
				c.cancel(wire.NewError(wire.CodeCancelled, "The request was cancelled."))
			}
			return true
		case *wire.Event:
			if m.ID == c.req.ID && m.Event == wire.EventResize {
				var size wire.TTY
				if wire.DecodeArgs(m.Data, &size) == nil {
					select {
					case c.resize <- size:
					default:
					}
				}
			}
			return true
		}
	}
	return false
}

type chunkWriter struct {
	c    *call
	kind wire.FrameType
}

func (w chunkWriter) Write(p []byte) (int, error) {
	if err := w.c.write(func() error { return w.c.conn.wc.WriteChunk(w.kind, p) }); err != nil {
		return 0, err
	}
	return len(p), nil
}

// stdin reads the client's I frames until its C frame.
type stdin struct {
	c   *call
	cur []byte
}

func (r *stdin) Read(p []byte) (int, error) {
	for len(r.cur) == 0 {
		select {
		case b := <-r.c.input:
			r.cur = b
		case <-r.c.ended:
			return 0, io.EOF
		case <-r.c.ctx.Done():
			return 0, context.Cause(r.c.ctx)
		}
	}
	n := copy(p, r.cur)
	r.cur = r.cur[n:]
	return n, nil
}

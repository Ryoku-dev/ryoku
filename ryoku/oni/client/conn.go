package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"ryoku/oni/wire"
)

// cancelGrace is how long a cancelled request may take to send its reply
// before the connection is closed, which cancels it on the server too.
const cancelGrace = 2 * time.Second

// Conn is one connection to an Oni socket. It runs one request at a time.
type Conn struct {
	wc   *wire.Conn
	side wire.Side
	turn chan struct{}

	mu      sync.Mutex
	nextID  uint64
	session string
	meta    *wire.Meta
	broken  error
}

func newConn(wc *wire.Conn, side wire.Side) *Conn {
	c := &Conn{wc: wc, side: side, turn: make(chan struct{}, 1)}
	c.turn <- struct{}{}
	return c
}

// Side returns the side this connection reaches.
func (c *Conn) Side() wire.Side { return c.side }

// Close closes the connection; a running request is cancelled by the server.
func (c *Conn) Close() error {
	c.fail(errors.New("the connection to Oni is closed"))
	return c.wc.Close()
}

// SetSession names the harness session later requests belong to.
func (c *Conn) SetSession(session string) {
	c.mu.Lock()
	c.session = session
	c.mu.Unlock()
}

// SetMeta sets the working directory, terminal and environment later
// requests carry.
func (c *Conn) SetMeta(meta *wire.Meta) {
	c.mu.Lock()
	c.meta = meta
	c.mu.Unlock()
}

func (c *Conn) fail(err error) {
	c.mu.Lock()
	if c.broken == nil {
		c.broken = err
	}
	c.mu.Unlock()
}

func (c *Conn) brokenErr() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.broken
}

// begin waits for this connection's turn and sends the request.
func (c *Conn) begin(ctx context.Context, op string, args any) (uint64, error) {
	if !wire.Accepts(c.side, op) {
		return 0, wire.NewError(wire.CodeUnsupported, fmt.Sprintf("the %s side does not serve %q", c.side, op))
	}
	select {
	case <-ctx.Done():
		return 0, ctx.Err()
	case <-c.turn:
	}
	if err := c.brokenErr(); err != nil {
		c.turn <- struct{}{}
		return 0, err
	}
	c.mu.Lock()
	c.nextID++
	id := c.nextID
	session, meta := c.session, c.meta
	c.mu.Unlock()
	req, err := wire.NewRequest(id, op, args)
	if err == nil {
		req.Session, req.Meta = session, meta
		err = c.wc.WriteMessage(req)
	}
	if err != nil {
		if wire.CodeOf(err) == "" {
			c.fail(err)
			c.wc.Close()
		}
		c.turn <- struct{}{}
		return 0, err
	}
	return id, nil
}

// watch sends a cancel when ctx ends and, after a grace period, closes the
// connection so a server that never answers cannot hold the caller.
func (c *Conn) watch(ctx context.Context, id uint64) (stop func()) {
	done := make(chan struct{})
	exited := make(chan struct{})
	go func() {
		defer close(exited)
		select {
		case <-done:
			return
		case <-ctx.Done():
		}
		_ = c.wc.WriteMessage(&wire.Cancel{ID: id, Cancel: true})
		_ = c.wc.SetReadDeadline(time.Now().Add(cancelGrace))
	}()
	return func() {
		close(done)
		<-exited
	}
}

// Call runs op and decodes its result into result, which may be nil. Events
// the op sends are dropped; an op that streams output needs Stream.
func (c *Conn) Call(ctx context.Context, op string, args, result any) error {
	s := c.Stream(ctx, op, args)
	defer s.Close()
	for {
		part, err := s.Recv()
		if errors.Is(err, io.EOF) {
			return s.Result(result)
		}
		if err != nil {
			return err
		}
		if part.Event == "" {
			s.Close()
			return wire.NewError(wire.CodeInvalid, fmt.Sprintf("%q sent output; it needs a stream", op))
		}
	}
}

// Subscribe streams the named topics and calls fn for each change until ctx
// ends or the server ends the subscription.
func (c *Conn) Subscribe(ctx context.Context, topics []string, fn func(topic string, data json.RawMessage)) error {
	s := c.Stream(ctx, wire.OpSubscribe, wire.SubscribeArgs{Topics: topics})
	defer s.Close()
	for {
		part, err := s.Recv()
		if errors.Is(err, io.EOF) {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return s.Result(nil)
		}
		if err != nil {
			return err
		}
		if part.Event != "" {
			fn(part.Event, part.Data)
		}
	}
}

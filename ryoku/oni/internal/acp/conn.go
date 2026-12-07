package acp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"sync"
)

// MaxLine bounds one JSON-RPC message from an agent. A tool call that
// carries a whole file stays well under it; a line past it ends the
// connection, since nothing after a cut line can be read in step.
const MaxLine = 16 << 20

// Error is a JSON-RPC error, from the agent or for it.
type Error struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

func (e *Error) Error() string {
	return fmt.Sprintf("ACP error %d: %s", e.Code, e.Message)
}

// IsCode reports whether err is a JSON-RPC error with code.
func IsCode(err error, code int) bool {
	var e *Error
	return errors.As(err, &e) && e.Code == code
}

// ErrClosed is the error of a call on a connection that ended.
var ErrClosed = errors.New("the agent connection closed")

// message is any JSON-RPC message; which fields are set says which kind.
type message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *Error          `json:"error,omitempty"`
}

type response struct {
	result json.RawMessage
	err    *Error
}

// Handlers receive what the agent sends on its own. Both run on the read
// loop, in the order the agent sent them, and must not block: a handler
// that has to wait for a person keeps the Incoming and answers it later.
type Handlers struct {
	// Notify receives notifications.
	Notify func(method string, params json.RawMessage)
	// Request receives requests; nil answers every one "method not found".
	Request func(*Incoming)
}

// Conn is one JSON-RPC connection over a line-delimited stream.
type Conn struct {
	w  io.Writer
	h  Handlers
	wm sync.Mutex

	mu    sync.Mutex
	next  int64
	calls map[string]chan response
	err   error
	done  chan struct{}
}

// NewConn serves r and w until r ends or breaks the protocol.
func NewConn(r io.Reader, w io.Writer, h Handlers) *Conn {
	c := &Conn{w: w, h: h, calls: map[string]chan response{}, done: make(chan struct{})}
	go c.read(r)
	return c
}

// Done closes when the connection ends.
func (c *Conn) Done() <-chan struct{} { return c.done }

// Err is why the connection ended, once Done is closed.
func (c *Conn) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err
}

func (c *Conn) read(r io.Reader) {
	br := bufio.NewReaderSize(r, 64<<10)
	var err error
	for {
		var line []byte
		line, err = readLine(br)
		if err != nil {
			break
		}
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		var m message
		if json.Unmarshal(line, &m) != nil {
			err = errors.New("the agent sent a line that is not JSON")
			break
		}
		c.dispatch(&m)
	}
	if errors.Is(err, io.EOF) {
		err = ErrClosed
	}
	c.mu.Lock()
	c.err = err
	calls := c.calls
	c.calls = map[string]chan response{}
	c.mu.Unlock()
	for _, ch := range calls {
		close(ch)
	}
	close(c.done)
}

// readLine reads one line of at most MaxLine bytes.
func readLine(br *bufio.Reader) ([]byte, error) {
	var buf []byte
	for {
		chunk, err := br.ReadSlice('\n')
		buf = append(buf, chunk...)
		if len(buf) > MaxLine {
			return nil, errors.New("the agent sent a message larger than Oni reads")
		}
		switch {
		case err == nil:
			return buf, nil
		case errors.Is(err, bufio.ErrBufferFull):
			continue
		case errors.Is(err, io.EOF) && len(buf) > 0:
			return buf, nil
		default:
			return nil, err
		}
	}
}

func (c *Conn) dispatch(m *message) {
	switch {
	case m.Method != "" && len(m.ID) > 0 && string(m.ID) != "null":
		in := &Incoming{ID: m.ID, Method: m.Method, Params: m.Params, c: c}
		if c.h.Request == nil {
			_ = in.Fail(CodeMethodNotFound, "Oni does not serve "+m.Method+".")
			return
		}
		c.h.Request(in)
	case m.Method != "":
		if c.h.Notify != nil {
			c.h.Notify(m.Method, m.Params)
		}
	case len(m.ID) > 0:
		c.mu.Lock()
		ch := c.calls[string(m.ID)]
		delete(c.calls, string(m.ID))
		c.mu.Unlock()
		if ch != nil {
			ch <- response{result: m.Result, err: m.Error}
		}
	}
}

func (c *Conn) write(m message) error {
	m.JSONRPC = "2.0"
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	c.wm.Lock()
	defer c.wm.Unlock()
	select {
	case <-c.done:
		return ErrClosed
	default:
	}
	_, err = c.w.Write(append(b, '\n'))
	return err
}

// Call sends a request and decodes its result into result, which may be
// nil. A context that ends stops the wait, not the agent's work; an ACP
// turn is stopped with session/cancel.
func (c *Conn) Call(ctx context.Context, method string, params, result any) error {
	raw, err := json.Marshal(params)
	if err != nil {
		return err
	}
	ch := make(chan response, 1)
	c.mu.Lock()
	if c.err != nil {
		c.mu.Unlock()
		return ErrClosed
	}
	c.next++
	id := strconv.FormatInt(c.next, 10)
	c.calls[id] = ch
	c.mu.Unlock()
	forget := func() {
		c.mu.Lock()
		delete(c.calls, id)
		c.mu.Unlock()
	}
	if err := c.write(message{ID: json.RawMessage(id), Method: method, Params: raw}); err != nil {
		forget()
		return err
	}
	select {
	case r, ok := <-ch:
		if !ok {
			return ErrClosed
		}
		if r.err != nil {
			return r.err
		}
		if result == nil || len(r.result) == 0 {
			return nil
		}
		if err := json.Unmarshal(r.result, result); err != nil {
			return fmt.Errorf("the agent answered %s with a result Oni cannot read: %w", method, err)
		}
		return nil
	case <-ctx.Done():
		forget()
		return ctx.Err()
	}
}

// Notify sends a notification.
func (c *Conn) Notify(method string, params any) error {
	raw, err := json.Marshal(params)
	if err != nil {
		return err
	}
	return c.write(message{Method: method, Params: raw})
}

// Incoming is a request from the agent. It is answered exactly once; the
// later answers are dropped.
type Incoming struct {
	ID     json.RawMessage
	Method string
	Params json.RawMessage

	c    *Conn
	once sync.Once
}

// Reply answers the request with result.
func (in *Incoming) Reply(result any) error {
	raw, err := json.Marshal(result)
	if err != nil {
		return err
	}
	err = ErrClosed
	in.once.Do(func() { err = in.c.write(message{ID: in.ID, Result: raw}) })
	return err
}

// Fail answers the request with an error.
func (in *Incoming) Fail(code int, msg string) error {
	err := ErrClosed
	in.once.Do(func() { err = in.c.write(message{ID: in.ID, Error: &Error{Code: code, Message: msg}}) })
	return err
}

// Key is the request's id as text: unique among the agent's open requests.
func (in *Incoming) Key() string { return string(in.ID) }

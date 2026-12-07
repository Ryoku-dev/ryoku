package wire

import (
	"bufio"
	"fmt"
	"net"
	"sync"
	"time"
)

// Conn speaks the framing over one stream connection. Reads belong to one
// goroutine; writes may come from several, since input, cancels and
// resizes race with each other during a stream.
type Conn struct {
	nc  net.Conn
	r   *bufio.Reader
	wmu sync.Mutex
}

// NewConn wraps nc.
func NewConn(nc net.Conn) *Conn {
	return &Conn{nc: nc, r: bufio.NewReaderSize(nc, 32<<10)}
}

// NetConn returns the wrapped connection, for peer checks.
func (c *Conn) NetConn() net.Conn { return c.nc }

// WriteReady tells the client that the peer check passed.
func (c *Conn) WriteReady() error {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	_, err := c.nc.Write([]byte{Ready})
	return err
}

// WriteRefusal tells the client, in place of the ready byte, that the peer
// check failed and why. The connection is of no further use.
func (c *Conn) WriteRefusal(reason *Error) error {
	data, err := Marshal(FailReply(0, reason))
	if err != nil {
		return err
	}
	c.wmu.Lock()
	defer c.wmu.Unlock()
	if _, err := c.nc.Write([]byte{Refused}); err != nil {
		return err
	}
	return WriteFrame(c.nc, FrameMessage, data)
}

// Refusal is a server's word that it will not serve this peer.
type Refusal struct{ Err *Error }

func (r *Refusal) Error() string { return r.Err.Error() }
func (r *Refusal) Unwrap() error { return r.Err }

// ReadReady waits for the server's ready byte. A refusal comes back as a
// *Refusal carrying the server's sentence.
func (c *Conn) ReadReady() error {
	b, err := c.r.ReadByte()
	if err != nil {
		return err
	}
	switch b {
	case Ready:
		return nil
	case Refused:
		m, err := c.ReadMessage()
		if err != nil {
			return err
		}
		if reply, ok := m.(*Reply); ok && reply.Error != nil {
			return &Refusal{Err: reply.Error}
		}
		return NewError(CodeInvalid, "the server refused the connection without saying why")
	}
	return NewError(CodeInvalid, fmt.Sprintf("the server sent %#02x instead of its ready byte", b))
}

// ReadFrame reads the next frame.
func (c *Conn) ReadFrame() (Frame, error) { return ReadFrame(c.r) }

// ReadMessage reads the next frame and decodes it as a message; any other
// frame type is refused.
func (c *Conn) ReadMessage() (Message, error) {
	f, err := c.ReadFrame()
	if err != nil {
		return nil, err
	}
	if f.Type != FrameMessage {
		return nil, NewError(CodeInvalid, fmt.Sprintf("a %c frame arrived where a message was expected", f.Type))
	}
	return DecodeMessage(f.Payload)
}

// WriteMessage encodes m within its cap and writes it as one J frame.
func (c *Conn) WriteMessage(m Message) error {
	data, err := Marshal(m)
	if err != nil {
		return err
	}
	c.wmu.Lock()
	defer c.wmu.Unlock()
	return WriteFrame(c.nc, FrameMessage, data)
}

// WriteChunk writes p as I, O or E frames, split at MaxChunk; an empty p
// writes nothing. FrameInputEnd writes the empty C frame.
func (c *Conn) WriteChunk(kind FrameType, p []byte) error {
	switch kind {
	case FrameInputEnd:
		c.wmu.Lock()
		defer c.wmu.Unlock()
		return WriteFrame(c.nc, FrameInputEnd, nil)
	case FrameInput, FrameOutput, FrameError:
	default:
		return NewError(CodeInvalid, fmt.Sprintf("a %c frame is not a chunk", kind))
	}
	c.wmu.Lock()
	defer c.wmu.Unlock()
	for len(p) > 0 {
		n := min(len(p), MaxChunk)
		if err := WriteFrame(c.nc, kind, p[:n]); err != nil {
			return err
		}
		p = p[n:]
	}
	return nil
}

func (c *Conn) SetDeadline(t time.Time) error      { return c.nc.SetDeadline(t) }
func (c *Conn) SetReadDeadline(t time.Time) error  { return c.nc.SetReadDeadline(t) }
func (c *Conn) SetWriteDeadline(t time.Time) error { return c.nc.SetWriteDeadline(t) }
func (c *Conn) Close() error                       { return c.nc.Close() }

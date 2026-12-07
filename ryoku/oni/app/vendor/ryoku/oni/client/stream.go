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

// Part is one piece of a running request: an event, or a chunk of the
// program's standard output or standard error.
type Part struct {
	Event  string
	Data   json.RawMessage
	Stdout []byte
	Stderr []byte
}

// Stream is one request whose events, output and input travel while it runs.
// Recv drives it; it returns io.EOF once the final reply arrived, and Result
// then reads that reply.
type Stream struct {
	c    *Conn
	ctx  context.Context
	id   uint64
	stop func()

	mu       sync.Mutex
	finished bool
	err      error
	reply    *wire.Reply
}

// Stream sends op with args and returns the running request. A failure to
// send is reported by the first Recv.
func (c *Conn) Stream(ctx context.Context, op string, args any) *Stream {
	s := &Stream{c: c, ctx: ctx}
	id, err := c.begin(ctx, op, args)
	if err != nil {
		s.finished, s.err = true, err
		return s
	}
	s.id = id
	s.stop = c.watch(ctx, id)
	return s
}

// Recv returns the next part, io.EOF after the final reply, or the error
// that broke the connection.
func (s *Stream) Recv() (Part, error) {
	s.mu.Lock()
	finished, err := s.finished, s.err
	s.mu.Unlock()
	if finished {
		if err != nil {
			return Part{}, err
		}
		return Part{}, io.EOF
	}
	f, err := s.c.wc.ReadFrame()
	if err != nil {
		return Part{}, s.broke(err)
	}
	switch f.Type {
	case wire.FrameOutput:
		return Part{Stdout: f.Payload}, nil
	case wire.FrameError:
		return Part{Stderr: f.Payload}, nil
	case wire.FrameMessage:
		m, err := wire.DecodeMessage(f.Payload)
		if err != nil {
			return Part{}, s.broke(err)
		}
		if m.MessageID() != s.id {
			return Part{}, s.broke(wire.NewError(wire.CodeInvalid, fmt.Sprintf("Oni answered request %d while %d was running", m.MessageID(), s.id)))
		}
		switch m := m.(type) {
		case *wire.Event:
			return Part{Event: m.Event, Data: m.Data}, nil
		case *wire.Reply:
			s.finish(m, nil)
			return Part{}, io.EOF
		}
	}
	return Part{}, s.broke(wire.NewError(wire.CodeInvalid, fmt.Sprintf("Oni sent an unexpected %c frame", f.Type)))
}

// broke ends the stream and the connection: after a protocol fault or a read
// error the framing can no longer be trusted.
func (s *Stream) broke(err error) error {
	if s.ctx.Err() != nil {
		err = s.ctx.Err()
	}
	s.c.fail(err)
	s.c.wc.Close()
	s.finish(nil, err)
	return err
}

// finish runs once per stream, whichever of Recv and Close gets there first,
// and only then hands the connection to the next request.
func (s *Stream) finish(reply *wire.Reply, err error) {
	s.mu.Lock()
	if s.finished {
		s.mu.Unlock()
		return
	}
	s.finished, s.reply, s.err = true, reply, err
	s.mu.Unlock()
	s.stop()
	_ = s.c.wc.SetReadDeadline(time.Time{})
	s.c.turn <- struct{}{}
}

// Result decodes the final reply into v, which may be nil. A request the
// caller cancelled reports the context's error.
func (s *Stream) Result(v any) error {
	s.mu.Lock()
	reply, err := s.reply, s.err
	s.mu.Unlock()
	if err != nil {
		return err
	}
	if reply == nil {
		return errors.New("the request has not ended")
	}
	if !reply.OK {
		if reply.Error.Code == wire.CodeCancelled && s.ctx.Err() != nil {
			return s.ctx.Err()
		}
		return reply.Error
	}
	if v == nil {
		return nil
	}
	return wire.DecodeArgs(reply.Result, v)
}

// Wait reads the stream to its end, dropping events and output, and decodes
// the result into v.
func (s *Stream) Wait(v any) error {
	for {
		_, err := s.Recv()
		if errors.Is(err, io.EOF) {
			return s.Result(v)
		}
		if err != nil {
			return err
		}
	}
}

// running holds the lock while a frame for this request is written, so no
// input or signal can land after the reply.
func (s *Stream) running(write func() error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.finished {
		if s.err != nil {
			return s.err
		}
		return errors.New("the request has ended")
	}
	return write()
}

// Send sends a request-side event, such as EventResize with a wire.TTY.
func (s *Stream) Send(event string, data any) error {
	m, err := wire.NewEvent(s.id, event, data)
	if err != nil {
		return err
	}
	return s.running(func() error { return s.c.wc.WriteMessage(m) })
}

// Cancel asks the server to stop the request; Recv still returns its reply.
func (s *Stream) Cancel() error {
	return s.running(func() error {
		return s.c.wc.WriteMessage(&wire.Cancel{ID: s.id, Cancel: true})
	})
}

// Input returns a writer whose writes become I frames and whose Close sends
// the C frame that ends the input.
func (s *Stream) Input() io.WriteCloser { return input{s} }

type input struct{ s *Stream }

func (in input) Write(p []byte) (int, error) {
	err := in.s.running(func() error { return in.s.c.wc.WriteChunk(wire.FrameInput, p) })
	if err != nil {
		return 0, err
	}
	return len(p), nil
}

func (in input) Close() error {
	return in.s.running(func() error { return in.s.c.wc.WriteChunk(wire.FrameInputEnd, nil) })
}

// Close abandons the stream if it is still running; closing the connection
// is how the protocol cancels a request nobody will read.
func (s *Stream) Close() error {
	s.mu.Lock()
	finished := s.finished
	s.mu.Unlock()
	if finished {
		return nil
	}
	err := errors.New("the request was abandoned")
	s.c.fail(err)
	s.c.wc.Close()
	s.finish(nil, err)
	return nil
}

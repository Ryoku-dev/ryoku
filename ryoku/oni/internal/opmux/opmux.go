// Package opmux is the seam between onid's socket servers and the packages
// that answer operations. A package registers a handler per op; the server
// that owns the socket decides who may call it, enforces the size limits and
// carries the streams.
package opmux

import (
	"context"
	"io"

	"ryoku/oni/wire"
)

// Call is one request in flight.
type Call interface {
	// Context ends when the client cancels or goes away.
	Context() context.Context
	// Op is the operation name.
	Op() string
	// Side is the socket the request arrived on.
	Side() wire.Side
	// Decode fills v from the request's arguments, refusing unknown fields.
	Decode(v any) error
	// Requester is who asked, as the kernel and the session table know them.
	Requester() wire.Requester
	// Meta is what the client said about its own surroundings.
	Meta() wire.Meta
	// Event sends a named event before the reply.
	Event(name string, data any) error
	// Stdout and Stderr send output chunks.
	Stdout() io.Writer
	Stderr() io.Writer
	// Stdin reads the client's input chunks until it ends them.
	Stdin() io.Reader
}

// Handler answers one op. The result is marshalled as the reply; a
// *wire.Error is sent as it is, any other error as code "internal" with a
// message that names no internals.
type Handler func(Call) (any, error)

// Registrar is where a package hangs its handlers.
type Registrar interface {
	Handle(op string, h Handler)
}

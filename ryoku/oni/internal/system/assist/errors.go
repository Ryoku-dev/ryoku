package assist

import (
	"context"
	"errors"

	"ryoku/oni/wire"
)

// failure gives err the protocol code that fits it. Every sentence this
// package and the harness package produce is meant for people, so one that
// carries no code is a harness that cannot answer here.
func failure(err error) error {
	var we *wire.Error
	switch {
	case err == nil:
		return nil
	case errors.As(err, &we):
		return err
	case errors.Is(err, context.Canceled):
		return wire.NewError(wire.CodeCancelled, "The request was cancelled.")
	case errors.Is(err, context.DeadlineExceeded):
		return wire.NewError(wire.CodeTimeout, "The harness took too long and was stopped.")
	}
	return wire.NewError(wire.CodeUnavailable, err.Error())
}

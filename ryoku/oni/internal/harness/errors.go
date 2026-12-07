package harness

import (
	"errors"
	"fmt"

	"ryoku/oni/wire"
)

// ErrConflict marks a refusal to touch a file the user changed or that Oni
// does not own. Errors.Is reports it through every wrapper.
var ErrConflict = errors.New("conflict")

// conflictError carries a sentence for people and matches ErrConflict.
type conflictError struct{ msg string }

func (e *conflictError) Error() string        { return e.msg }
func (e *conflictError) Is(target error) bool { return target == ErrConflict }

func conflictf(format string, args ...any) error {
	return &conflictError{fmt.Sprintf(format, args...)}
}

// invalidError is a request that cannot be carried out as given.
type invalidError struct{ msg string }

func (e *invalidError) Error() string { return e.msg }

func invalidf(format string, args ...any) error {
	return &invalidError{fmt.Sprintf(format, args...)}
}

// notFoundError names a harness that is not registered.
type notFoundError struct{ id string }

func (e *notFoundError) Error() string {
	return fmt.Sprintf("There is no harness named %q.", e.id)
}

// unavailableError is a harness that is registered but cannot be used here.
type unavailableError struct{ msg string }

func (e *unavailableError) Error() string { return e.msg }

func unavailablef(format string, args ...any) error {
	return &unavailableError{fmt.Sprintf(format, args...)}
}

// AsWire gives err the protocol code that fits it. Every message here is a
// sentence for people and never carries a token or file content.
func AsWire(err error) error {
	if err == nil {
		return nil
	}
	var we *wire.Error
	var inv *invalidError
	var nf *notFoundError
	var un *unavailableError
	switch {
	case errors.As(err, &we):
		return err
	case errors.Is(err, ErrConflict):
		return wire.NewError(wire.CodeDenied, err.Error())
	case errors.As(err, &inv):
		return wire.NewError(wire.CodeInvalid, err.Error())
	case errors.As(err, &nf):
		return wire.NewError(wire.CodeNotFound, err.Error())
	case errors.As(err, &un):
		return wire.NewError(wire.CodeUnavailable, err.Error())
	}
	return wire.NewError(wire.CodeInternal, err.Error())
}

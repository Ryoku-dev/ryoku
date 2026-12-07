package keeper

import (
	"context"
	"errors"

	"ryoku/oni/internal/kura/store"
	"ryoku/oni/wire"
)

// storeError gives a store refusal its protocol code. The store's sentences
// never hold a value, so they pass on as they are.
func storeError(err error) error {
	if err == nil {
		return nil
	}
	var we *wire.Error
	if errors.As(err, &we) {
		return we
	}
	code := wire.CodeInternal
	switch {
	case errors.Is(err, store.ErrLocked):
		code = wire.CodeLocked
	case errors.Is(err, store.ErrNotFound), errors.Is(err, store.ErrMissing):
		code = wire.CodeNotFound
	case errors.Is(err, store.ErrInvalid), errors.Is(err, store.ErrExists):
		code = wire.CodeInvalid
	case errors.Is(err, store.ErrBusy):
		code = wire.CodeBusy
	case errors.Is(err, store.ErrWrongPassphrase), errors.Is(err, store.ErrWrongCode), errors.Is(err, store.ErrWeakSlot), errors.Is(err, store.ErrPinMismatch):
		code = wire.CodeDenied
	case errors.Is(err, store.ErrNoKeyring), errors.Is(err, store.ErrKeyringMissing), errors.Is(err, store.ErrChanged):
		code = wire.CodeUnavailable
	case errors.Is(err, store.ErrDamaged):
		code = wire.CodeInternal
	default:
		return wire.NewError(wire.CodeInternal, "Kura could not finish the request.")
	}
	return wire.NewError(code, err.Error())
}

// replyError is what a reply carries for err: a protocol error as it is,
// the cause of a context that ended, a store refusal by its code, and
// anything else as an internal failure that names no internals.
func replyError(err error) error {
	var we *wire.Error
	if errors.As(err, &we) && wire.ValidCode(we.Code) {
		return we
	}
	if errors.Is(err, context.Canceled) {
		return wire.NewError(wire.CodeCancelled, "The request was cancelled.")
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return wire.NewError(wire.CodeTimeout, "The request took too long.")
	}
	return storeError(err)
}

// useError is a failure while a value was in use. Every lower-level
// sentence passes through the scrubber of the values involved, and the
// cause of a context the lock ended wins over what it broke.
func useError(ctx context.Context, err error, scrub func(string) string) error {
	if err == nil {
		return nil
	}
	if cause := context.Cause(ctx); cause != nil {
		var we *wire.Error
		if errors.As(cause, &we) {
			return we
		}
	}
	var we *wire.Error
	if errors.As(err, &we) {
		return we
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return replyError(err)
	}
	if isStoreError(err) {
		return storeError(err)
	}
	if scrub == nil {
		return wire.NewError(wire.CodeUnavailable, err.Error())
	}
	return wire.NewError(wire.CodeUnavailable, scrub(err.Error()))
}

func isStoreError(err error) bool {
	for _, target := range []error{store.ErrLocked, store.ErrNotFound, store.ErrMissing, store.ErrInvalid, store.ErrExists,
		store.ErrBusy, store.ErrWrongPassphrase, store.ErrWrongCode, store.ErrWeakSlot, store.ErrNoKeyring,
		store.ErrKeyringMissing, store.ErrChanged, store.ErrDamaged, store.ErrPinMismatch} {
		if errors.Is(err, target) {
			return true
		}
	}
	return false
}

func denied(message string) error { return wire.NewError(wire.CodeDenied, message) }

func invalidArgs(message string) error { return wire.NewError(wire.CodeInvalid, message) }

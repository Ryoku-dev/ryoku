package store

import (
	"errors"
	"fmt"
)

// The store's refusals. The keeper maps them to wire error codes, so each is
// one sentence a person can read, and none ever carries a stored value.
var (
	ErrLocked          = errors.New("Kura is locked.")
	ErrNotFound        = errors.New("Kura holds no such item.")
	ErrExists          = errors.New("A Kura store already exists here.")
	ErrMissing         = errors.New("There is no Kura store here yet.")
	ErrBusy            = errors.New("Another process is using the Kura store.")
	ErrWrongPassphrase = errors.New("The passphrase is not right.")
	ErrWrongCode       = errors.New("The recovery code is not right.")
	ErrNoKeyring       = errors.New("Kura is not set to unlock when you log in.")
	ErrKeyringMissing  = errors.New("The login keyring does not hold Kura's key.")
	ErrDamaged         = errors.New("The Kura store is damaged and cannot be read.")
	ErrWeakSlot        = errors.New("The Kura store asks for a key derivation weaker than Oni accepts, so it was not opened.")
	ErrInvalid         = errors.New("The request is not valid.")
)

// invalidError is a validation refusal: its sentence says what to fix and it
// matches ErrInvalid.
type invalidError struct{ text string }

func (e *invalidError) Error() string        { return e.text }
func (e *invalidError) Is(target error) bool { return target == ErrInvalid }

func invalid(format string, args ...any) error {
	return &invalidError{text: fmt.Sprintf(format, args...)}
}

// notFoundError names what is missing and matches ErrNotFound.
type notFoundError struct{ text string }

func (e *notFoundError) Error() string        { return e.text }
func (e *notFoundError) Is(target error) bool { return target == ErrNotFound }

func notFound(format string, args ...any) error {
	return &notFoundError{text: fmt.Sprintf(format, args...)}
}

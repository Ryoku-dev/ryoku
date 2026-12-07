package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"ryoku/oni/wire"
)

// disabledSentence is matched word for word by the shell, which shows it in
// the bar instead of a generic failure.
const disabledSentence = "Oni is disabled in Ryoku Settings"

// exitCode ends the process with a status and no message: the program the
// verb ran, or the HTTP answer it relayed, already said what happened.
type exitCode int

func (e exitCode) Error() string { return "exit status " + strconv.Itoa(int(e)) }

// usageError is a command line ryoni cannot read.
type usageError struct {
	problem string
	usage   string
}

func (e *usageError) Error() string {
	if e.usage == "help" {
		return e.problem + " Run ryoni help to see every verb."
	}
	return e.problem + " Usage: ryoni " + e.usage
}

func usagef(usage, format string, args ...any) error {
	return &usageError{problem: fmt.Sprintf(format, args...), usage: usage}
}

// sentence is what a person reads after "ryoni:".
func sentence(err error) string {
	switch {
	case wire.CodeOf(err) == wire.CodeDisabled:
		return disabledSentence
	case errors.Is(err, context.Canceled):
		return "The request was cancelled."
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return "Oni closed the connection before it answered."
	}
	if wire.CodeOf(err) == wire.CodeUnavailable {
		if s, ok := startFailure(err.Error()); ok {
			return s
		}
	}
	return err.Error()
}

// startFailure rewords the client's failures to have the shell start onid.
// The client reports them as text around the socket error, so the words
// are what is left to read.
func startFailure(msg string) (string, bool) {
	switch {
	case strings.HasPrefix(msg, "could not start Oni through the Ryoku shell"):
		if strings.Contains(msg, "no such file or directory") || strings.Contains(msg, "connection refused") {
			return "Oni could not be started: the Ryoku shell is not running.", true
		}
		return "Oni could not be started: the Ryoku shell did not answer.", true
	case msg == "the Ryoku shell could not start Oni":
		return "The Ryoku shell could not start Oni.", true
	case msg == "Oni did not start in time":
		return "Oni did not start in time.", true
	}
	return "", false
}

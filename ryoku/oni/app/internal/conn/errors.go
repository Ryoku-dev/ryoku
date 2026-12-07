package conn

import (
	"context"
	"errors"
	"io"
	"strings"

	"ryoku-i18n"
	"ryoku/oni/wire"
)

// notConnected is the answer to an op sent while the link is down. It
// carries the daemon's own code for it, so a caller tells this from a
// refusal the same way on either side of a loss.
func notConnected() error {
	return wire.NewError(wire.CodeUnavailable, i18n.T("Oni is not connected right now."))
}

// say gives a failure the sentence a page can show as it is, and keeps or
// adds the code a caller branches on. What the daemon said is already a
// sentence; what the client and the socket say is not.
func say(err error) error {
	if err == nil {
		return nil
	}
	var told *wire.Error
	if errors.As(err, &told) {
		if told.Code == wire.CodeUnavailable {
			if sentence, ok := startFailure(told.Message); ok {
				return wire.NewError(told.Code, sentence)
			}
		}
		return err
	}
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return wire.NewError(wire.CodeTimeout, i18n.T("Oni did not answer in time."))
	case errors.Is(err, context.Canceled):
		return wire.NewError(wire.CodeCancelled, i18n.T("The request was cancelled."))
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return wire.NewError(wire.CodeUnavailable, i18n.T("Oni closed the connection before it answered."))
	}
	return wire.NewError(wire.CodeUnavailable, i18n.T("The connection to Oni was lost."))
}

// startFailure rewords the client's failures to have the shell start the
// daemon, in the words the ryoni command uses for them. The client reports
// them as text around the socket error, so the words are what is left to read.
func startFailure(message string) (string, bool) {
	switch {
	case strings.HasPrefix(message, "could not start Oni through the Ryoku shell"):
		if strings.Contains(message, "no such file or directory") || strings.Contains(message, "connection refused") {
			return i18n.T("Oni could not be started: the Ryoku shell is not running."), true
		}
		return i18n.T("Oni could not be started: the Ryoku shell did not answer."), true
	case message == "the Ryoku shell could not start Oni":
		return i18n.T("The Ryoku shell could not start Oni."), true
	case message == "Oni did not start in time":
		return i18n.T("Oni did not start in time."), true
	}
	return "", false
}

// problem is the banner's sentence for a dial that failed: what stopped it
// when the client could tell, and that the store keeps trying.
func problem(err error) string {
	var told *wire.Error
	if errors.As(err, &told) {
		if sentence, ok := startFailure(told.Message); ok && told.Code == wire.CodeUnavailable {
			return i18n.Tf("%s Trying again.", sentence)
		}
		// another program on Oni's socket: the client's sentence says so
		if told.Code == wire.CodeDenied {
			return told.Message
		}
	}
	return i18n.T("Oni is not answering. Trying again.")
}

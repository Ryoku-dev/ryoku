package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"strings"

	"ryoku/oni/internal/browser"
	"ryoku/oni/internal/opmux"
	"ryoku/oni/wire"
)

// Env is what one tool request knows about its caller.
type Env struct {
	Authorizer Authorizer
	Requester  wire.Requester
	// Cwd is the caller's working directory. Relative paths are read from it
	// and programs run in it; empty means the caller gave none, and programs
	// run in the daemon's own. A shielded caller sends its workspace.
	Cwd string
	// Hidden are the paths a shielded caller never sees through a tool that
	// reads for it: nothing under them is listed, measured or searched.
	// Unused for a caller outside a shield. exec is not such a tool: the
	// person approves its exact command, and it runs outside the Shield.
	Hidden []string
	// Browser is Oni's own browser; nil when this Oni has none.
	Browser *browser.Manager
	// Chats serves `chat` verbs; nil when this Oni hosts no chats.
	Chats ChatDoor
}

// ChatDoor serves `ryoni tool chat <verb>` (argv after "chat") for a
// harness that runs in one of Oni's chats. It asks its own approvals.
type ChatDoor interface {
	ChatTool(ctx context.Context, who wire.Requester, argv []string) (any, error)
}

// Deps is what the tool op needs from the control role.
type Deps struct {
	Authorizer Authorizer
	// Hidden returns the paths a caller never sees through a tool: the
	// shield's own list, the user's, and for a caller inside a session that
	// session's own hidden list and the other harnesses' state folders.
	Hidden func(requester wire.Requester) []string
	// Browser drives Oni's own browser for `browser` verbs.
	Browser *browser.Manager
	// Chats serves `chat` verbs.
	Chats ChatDoor
}

// env is what Execute needs to know about the caller of one request.
func (d Deps) env(who wire.Requester, cwd string) Env {
	e := Env{Authorizer: d.Authorizer, Requester: who, Cwd: cwd, Browser: d.Browser, Chats: d.Chats}
	if who.Shielded && d.Hidden != nil {
		e.Hidden = d.Hidden(who)
	}
	return e
}

// diagnostics receives the raw system text behind a failure. Callers get a
// fixed sentence instead, since that text names paths and internals.
var diagnostics io.Writer = os.Stderr

// Register answers op tool.
func Register(r opmux.Registrar, deps Deps) {
	r.Handle(wire.OpTool, func(call opmux.Call) (any, error) {
		var args wire.ToolArgs
		if err := call.Decode(&args); err != nil {
			if wire.CodeOf(err) != "" {
				return nil, err
			}
			return nil, invalid("The tool request is not valid.")
		}
		if len(args.Argv) == 0 {
			return nil, invalid("The tool request names no operation.")
		}
		value, err := Execute(call.Context(), args.Argv, deps.env(call.Requester(), call.Meta().Cwd))
		if err != nil {
			return nil, replyError(args.Argv, err)
		}
		raw, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		return wire.ToolResult{Value: raw}, nil
	})
}

// replyError passes on the sentences operations wrote themselves and turns
// every other failure into a fixed sentence for its kind. The raw text goes to
// the daemon's own log, named by the operation words only, since the rest of
// argv may be text the caller typed.
func replyError(argv []string, err error) error {
	if wire.CodeOf(err) != "" {
		return err
	}
	switch {
	case errors.Is(err, context.Canceled):
		return wire.NewError(wire.CodeCancelled, "The tool operation was cancelled.")
	case errors.Is(err, context.DeadlineExceeded):
		return wire.NewError(wire.CodeTimeout, "The tool operation took too long and was stopped.")
	}
	op := strings.Join(argv[:min(2, len(argv))], " ")
	fmt.Fprintf(diagnostics, "onid: tool %s: %v\n", op, err)
	switch {
	case errors.Is(err, fs.ErrNotExist) || errors.Is(err, exec.ErrNotFound):
		return wire.NewError(wire.CodeNotFound, "Something the tool operation needs was not found.")
	case errors.Is(err, fs.ErrPermission):
		return wire.NewError(wire.CodeDenied, "Oni is not allowed to do this here.")
	}
	return wire.NewError(wire.CodeUnavailable, "The tool operation could not be completed. The details are in Oni's own log.")
}

func invalid(message string) error { return wire.NewError(wire.CodeInvalid, message) }

func notFound(message string) error { return wire.NewError(wire.CodeNotFound, message) }

func tooLarge(message string) error { return wire.NewError(wire.CodeTooLarge, message) }

func unavailable(message string) error { return wire.NewError(wire.CodeUnavailable, message) }

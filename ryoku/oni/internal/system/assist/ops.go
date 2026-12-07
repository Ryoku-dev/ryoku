package assist

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"time"

	"ryoku/oni/internal/harness"
	"ryoku/oni/internal/logbook"
	"ryoku/oni/internal/opmux"
	"ryoku/oni/wire"
)

// Register hangs ask, action, session.open, session.close and harness.test
// on r.
func Register(r opmux.Registrar, deps Deps) {
	a := New(deps)
	r.Handle(wire.OpAsk, personOnly(a.handleAsk))
	r.Handle(wire.OpAction, personOnly(a.handleAction))
	r.Handle(wire.OpSessionOpen, personOnly(a.handleSessionOpen))
	r.Handle(wire.OpSessionClose, a.handleSessionClose)
	r.Handle(wire.OpHarnessTest, personOnly(a.handleTest))
}

// fromAgent reports a caller that is a harness: one inside a shield or
// inside a session. The control role fills both from the kernel and the
// session table, never from what the caller says.
func fromAgent(who wire.Requester) bool {
	return who.Shielded || who.Session != ""
}

// personOnly refuses an op that starts a harness when a harness asks for
// it: a shielded harness would otherwise get out of its shield through a
// harness that runs open or may write what its own shield hides.
func personOnly(h opmux.Handler) opmux.Handler {
	return func(c opmux.Call) (any, error) {
		if fromAgent(c.Requester()) {
			return nil, wire.NewError(wire.CodeDenied, "An agent cannot ask Oni to run another agent. Asks come from the person.")
		}
		return h(c)
	}
}

func (a *Assist) handleAsk(c opmux.Call) (any, error) {
	var args wire.Text
	if err := c.Decode(&args); err != nil {
		return nil, err
	}
	if strings.TrimSpace(args.Text) == "" {
		return nil, wire.NewError(wire.CodeInvalid, "Enter a message for Oni.")
	}
	if c.Meta().Remember && a.remember != nil {
		a.remember(args.Text)
	}
	start := time.Now()
	rec, err := harness.Selected()
	var answer string
	if err == nil {
		answer, err = a.ask(c.Context(), rec, args.Text)
	}
	err = failure(err)
	a.log(logbook.Record{
		Op:        wire.OpAsk,
		Requester: c.Requester(),
		Harness:   rec.ID,
		Model:     harness.ModelSettings().Model,
		Request:   args.Text,
		Response:  answer,
	}, start, err)
	if err != nil {
		return nil, err
	}
	return wire.Text{Text: answer}, nil
}

func (a *Assist) handleAction(c opmux.Call) (any, error) {
	var args wire.ActionArgs
	if err := c.Decode(&args); err != nil {
		return nil, err
	}
	start := time.Now()
	text, err := a.action(c.Context(), args.Action)
	err = failure(err)
	selected, _ := harness.Selected()
	a.log(logbook.Record{
		Op:        wire.OpAction,
		Args:      args,
		Requester: c.Requester(),
		Harness:   selected.ID,
		Model:     harness.ModelSettings().Model,
	}, start, err)
	if err != nil {
		return nil, err
	}
	result, err := json.Marshal(text)
	if err != nil {
		return nil, wire.NewError(wire.CodeInternal, "Oni could not encode the action's answer.")
	}
	return wire.ActionResult{Result: result}, nil
}

func (a *Assist) handleSessionOpen(c opmux.Call) (any, error) {
	var args wire.SessionOpenArgs
	if err := c.Decode(&args); err != nil {
		return nil, err
	}
	if args.Unshielded && c.Side() != wire.SideAdmin {
		return nil, wire.NewError(wire.CodeDenied, "Only Oni's own app and ryoni may start a harness without the shield.")
	}
	rec, err := lookupRecord(args.Harness)
	if err != nil {
		return nil, err
	}
	meta := c.Meta()
	if meta.Cwd == "" || !filepath.IsAbs(meta.Cwd) {
		return nil, wire.NewError(wire.CodeInvalid, "A harness session needs the absolute directory it starts in.")
	}
	s, err := a.sessions.Open(rec.ID, OpenOptions{
		Argv:       args.Argv,
		Workspace:  filepath.Clean(meta.Cwd),
		CallerEnv:  meta.Env,
		Unshielded: args.Unshielded,
		Gate:       true,
	})
	if err != nil {
		return nil, failure(err)
	}
	return wire.SessionOpenResult{Session: s.ID, Argv: s.Argv, Env: s.Env, Shielded: s.Shielded}, nil
}

func (a *Assist) handleSessionClose(c opmux.Call) (any, error) {
	var args wire.SessionCloseArgs
	if err := c.Decode(&args); err != nil {
		return nil, err
	}
	if err := a.sessions.Close(args.Session); err != nil {
		return nil, err
	}
	return wire.Empty{}, nil
}

func (a *Assist) handleTest(c opmux.Call) (any, error) {
	var args wire.IDArgs
	if err := c.Decode(&args); err != nil {
		return nil, err
	}
	var rec harness.Record
	var err error
	if id := strings.TrimSpace(args.ID); id != "" {
		rec, err = lookupRecord(id)
	} else {
		rec, err = harness.Selected()
	}
	if err != nil {
		return nil, failure(err)
	}
	return a.Test(c.Context(), rec, func(text string) {
		_ = c.Event(wire.EventStep, wire.Text{Text: text})
	}), nil
}

// lookupRecord finds a registered harness, naming a missing one not_found.
func lookupRecord(id string) (harness.Record, error) {
	list, err := harness.List()
	if err != nil {
		return harness.Record{}, failure(err)
	}
	for _, rec := range list {
		if rec.ID == id {
			return rec, nil
		}
	}
	return harness.Record{}, wire.NewError(wire.CodeNotFound, "There is no harness named \""+id+"\".")
}

// log records one ask or action with how long it took and how it ended.
func (a *Assist) log(r logbook.Record, start time.Time, err error) {
	if a.record == nil {
		return
	}
	r.Time = start
	r.Ms = int(time.Since(start).Milliseconds())
	r.OK = err == nil
	if err != nil {
		r.Error = err.Error()
	}
	a.record(r)
}

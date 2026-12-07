package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"syscall"

	"ryoku/oni/wire"
)

const helperUsage = "helper status | actions | action save (JSON on stdin) | action remove <id> | " +
	"run (JSON on stdin) | cancel <run> | continue <run> [--no-open] | keep (JSON on stdin) | " +
	"excerpts | excerpt remove <id> | models | speak [--voice=ID] [--speed=N] [--no-wait] [--json] [text...] | " +
	"speak stop [run] | voices | voice add <path> | voice remove <id>"

// Exit status of helper run when the person stopped the answer.
const helperCancelledExit = 3

// helperVerb is Oni Helper's: the shell daemon drives the window through it.
func helperVerb(c *cli, args []string) error {
	if len(args) == 0 {
		return usagef(helperUsage, "Name a helper verb.")
	}
	verb, rest := args[0], args[1:]
	switch verb {
	case "speak", "voices", "voice":
		return helperSpeakVerb(c, args)
	case "action":
		return helperActionVerb(c, rest)
	case "excerpt":
		if len(rest) != 2 || rest[0] != "remove" {
			return usagef(helperUsage, "Say helper excerpt remove <id>.")
		}
		return show[wire.Empty](c, wire.SideAdmin, wire.OpHelperExcerptRemove, wire.IDArgs{ID: rest[1]})
	case "cancel":
		if len(rest) != 1 {
			return usagef(helperUsage, "helper cancel takes one run id.")
		}
		return show[wire.Empty](c, wire.SideAdmin, wire.OpHelperCancel, wire.HelperRunRef{Run: rest[0]})
	case "continue":
		return helperContinueVerb(c, rest)
	}
	if err := noArgs(rest, helperUsage); err != nil {
		return err
	}
	switch verb {
	case "status":
		return show[wire.HelperStatus](c, wire.SideAdmin, wire.OpHelperStatus, wire.Empty{})
	case "actions":
		return show[wire.HelperActionsResult](c, wire.SideAdmin, wire.OpHelperActions, wire.Empty{})
	case "excerpts":
		return show[wire.HelperExcerptsResult](c, wire.SideAdmin, wire.OpHelperExcerpts, wire.Empty{})
	case "keep":
		var args wire.HelperKeepArgs
		if err := readObject(c.stdin, maxTextInput+(16<<10), &args, `{"text": "...", "source": {"app": "...", "url": "...", "title": "..."}}`); err != nil {
			return err
		}
		return show[wire.HelperExcerpt](c, wire.SideAdmin, wire.OpHelperKeep, args)
	case "run":
		return helperRunVerb(c)
	case "models":
		return helperModelsVerb(c)
	}
	return usagef(helperUsage, "%q is not a helper verb.", verb)
}

func helperActionVerb(c *cli, args []string) error {
	switch {
	case len(args) == 1 && args[0] == "save":
		var save wire.HelperActionSaveArgs
		if err := readObject(c.stdin, maxTextInput, &save, `{"title": "...", "prompt": "...", "mode": "read|write|both"}`); err != nil {
			return err
		}
		return show[wire.HelperAction](c, wire.SideAdmin, wire.OpHelperActionSave, save)
	case len(args) == 2 && args[0] == "remove":
		return show[wire.Empty](c, wire.SideAdmin, wire.OpHelperActionRemove, wire.IDArgs{ID: args[1]})
	}
	return usagef(helperUsage, "Say helper action save, or helper action remove <id>.")
}

// helperRunVerb starts a run and prints each event as one JSON line until
// it ends: exit 0 when it answered, 3 when stopped, 1 when it failed. A
// signal, or the process going away, stops the run.
func helperRunVerb(c *cli) error {
	var args wire.HelperRunArgs
	if err := readObject(c.stdin, wire.MaxMessage, &args, `{"action": "translate", "text": "...", "language": "French"}`); err != nil {
		return err
	}
	args.Wait = true
	conn, err := c.dial(wire.SideAdmin, wire.Meta{})
	if err != nil {
		return err
	}
	defer conn.Close()
	s := conn.Stream(c.ctx, wire.OpHelperRun, args)
	defer s.Close()
	var last wire.HelperEvent
	for {
		part, err := s.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		if part.Event != wire.TopicHelper {
			continue
		}
		var ev wire.HelperEvent
		if json.Unmarshal(part.Data, &ev) != nil {
			continue
		}
		last = ev
		if err := c.print(ev); err != nil {
			return err
		}
	}
	if err := s.Result(nil); err != nil {
		return err
	}
	switch {
	case last.Kind == wire.HelperEventDone:
		return nil
	case last.Code == wire.CodeCancelled:
		return exitCode(helperCancelledExit)
	case last.Error != "":
		return errors.New(last.Error)
	}
	return errors.New("Oni Helper ended without an answer.")
}

// helperContinueVerb hands the run's thread to a Ryoni chat and opens the
// app on it, unless --no-open.
func helperContinueVerb(c *cli, args []string) error {
	open := true
	var run string
	for _, a := range args {
		switch {
		case a == "--no-open":
			open = false
		case strings.HasPrefix(a, "-") || run != "":
			return usagef(helperUsage, "helper continue takes one run id and maybe --no-open.")
		default:
			run = a
		}
	}
	if run == "" {
		return usagef(helperUsage, "helper continue takes one run id.")
	}
	var res wire.HelperContinueResult
	if err := c.call(wire.SideAdmin, wire.OpHelperContinue, wire.HelperRunRef{Run: run}, &res); err != nil {
		return err
	}
	if err := c.print(res); err != nil {
		return err
	}
	if open {
		if err := openAppOn(res.Chat); err != nil {
			fmt.Fprintln(c.stderr, "ryoni:", sentence(err))
		}
	}
	return nil
}

// openAppOn opens the Ryoni app on a chat.
var openAppOn = func(chat string) error {
	path, err := appBinary()
	if err != nil {
		return err
	}
	cmd := exec.Command(path, "--session", chat)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("Could not open the Oni app: %w", err)
	}
	return cmd.Process.Release()
}

// helperModel is one choice of the helper's model chip.
type helperModel struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Group string `json:"group"`
	Note  string `json:"note"`
}

// helperModelsVerb lists what the helper can answer with: Auto, the Gate's
// routes and the models in use.
func helperModelsVerb(c *cli) error {
	var routes wire.GateRoutesResult
	if err := c.call(wire.SideAdmin, wire.OpGateRoutes, wire.Empty{}, &routes); err != nil {
		return err
	}
	var models wire.GateModelsResult
	if err := c.call(wire.SideAdmin, wire.OpGateModels, wire.GateModelsArgs{Limit: 500}, &models); err != nil {
		return err
	}
	list := []helperModel{{ID: "", Name: "Auto", Group: "auto", Note: "picks by the action"}}
	for _, r := range routes.Routes {
		list = append(list, helperModel{ID: "oni/" + r.ID, Name: r.Name, Group: "route"})
	}
	for _, m := range models.Models {
		if !m.Available {
			continue
		}
		var notes []string
		if m.Class != "" {
			notes = append(notes, m.Class)
		}
		if m.Vision {
			notes = append(notes, "reads pictures")
		}
		if m.Local {
			notes = append(notes, "local")
		}
		name := m.Name
		if name == "" {
			name = m.ID
		}
		list = append(list, helperModel{ID: m.ID, Name: name, Group: m.Provider, Note: strings.Join(notes, " · ")})
	}
	return c.print(list)
}

// readObject reads one JSON object of at most max bytes from r into v,
// refusing fields it does not know; example is shown when it is not one.
func readObject(r io.Reader, max int, v any, example string) error {
	data, err := io.ReadAll(io.LimitReader(r, int64(max)+1))
	if err != nil {
		return err
	}
	if len(data) > max {
		return fmt.Errorf("The input is larger than %d KiB.", max>>10)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(v) != nil || dec.Decode(new(any)) != io.EOF {
		return errors.New("The input must be one JSON object such as " + example + ".")
	}
	return nil
}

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
	"prompt <id> [show | set (template on stdin) | reset] | rules [show | set (Markdown on stdin) | clear] | " +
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
	case "prompt":
		return helperPromptVerb(c, rest)
	case "rules":
		return helperRulesVerb(c, rest)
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

// helperPromptVerb shows a built-in action's prompt, rewrites it from
// stdin or returns it to the default.
func helperPromptVerb(c *cli, args []string) error {
	if len(args) == 0 || len(args) > 2 {
		return usagef(helperUsage, "Say helper prompt <id>, then show, set or reset.")
	}
	id, sub := args[0], "show"
	if len(args) == 2 {
		sub = args[1]
	}
	switch sub {
	case "show":
		var menu wire.HelperActionsResult
		if err := c.call(wire.SideAdmin, wire.OpHelperActions, wire.Empty{}, &menu); err != nil {
			return err
		}
		for _, a := range menu.Actions {
			if a.ID == id && a.Kind == wire.HelperKindBuiltin {
				return c.print(a)
			}
		}
		return fmt.Errorf("Oni Helper has no built-in action %q.", id)
	case "set":
		prompt, err := readPlain(c.stdin, wire.HelperPromptMax)
		if err != nil {
			return err
		}
		return show[wire.HelperAction](c, wire.SideAdmin, wire.OpHelperPromptSet, wire.HelperPromptSetArgs{ID: id, Prompt: prompt})
	case "reset":
		return show[wire.HelperAction](c, wire.SideAdmin, wire.OpHelperPromptReset, wire.HelperPromptResetArgs{ID: id})
	}
	return usagef(helperUsage, "%q is not a helper prompt verb; say show, set or reset.", sub)
}

// helperRulesVerb shows the person's own rules, sets them from stdin or
// clears them.
func helperRulesVerb(c *cli, args []string) error {
	sub := "show"
	switch len(args) {
	case 0:
	case 1:
		sub = args[0]
	default:
		return usagef(helperUsage, "Say helper rules, then show, set or clear.")
	}
	var rules string
	switch sub {
	case "show":
		var got wire.SettingsGetResult
		if err := c.call(wire.SideAdmin, wire.OpSettingsGet, wire.Empty{}, &got); err != nil {
			return err
		}
		if got.Helper.Rules == "" {
			return nil
		}
		_, err := io.WriteString(c.stdout, strings.TrimSuffix(got.Helper.Rules, "\n")+"\n")
		return err
	case "set":
		text, err := readPlain(c.stdin, wire.HelperRulesMax)
		if err != nil {
			return err
		}
		rules = text
	case "clear":
	default:
		return usagef(helperUsage, "%q is not a helper rules verb; say show, set or clear.", sub)
	}
	raw, err := json.Marshal(rules)
	if err != nil {
		return err
	}
	var res wire.SettingsGetResult
	return c.call(wire.SideAdmin, wire.OpSettingsPatch, wire.SettingsPatchArgs{Key: wire.SettingHelperRules, Value: raw}, &res)
}

// readPlain reads all of r as plain text of at most max bytes.
func readPlain(r io.Reader, max int) (string, error) {
	data, err := io.ReadAll(io.LimitReader(r, int64(max)+1))
	if err != nil {
		return "", err
	}
	if len(data) > max {
		return "", fmt.Errorf("That is longer than %d KB. Shorten it and try again.", max>>10)
	}
	return string(data), nil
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

// helperModel is one choice of the helper's model chip. Name is the full
// display name and Provider its provider's; Vision, Tools and Local are
// what the chip draws as badges, so Note only says what they cannot.
type helperModel struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Provider string `json:"provider"`
	Group    string `json:"group"`
	Note     string `json:"note"`
	Vision   bool   `json:"vision"`
	Tools    bool   `json:"tools"`
	Local    bool   `json:"local"`
}

// helperModelsVerb lists what the helper can answer with, in the order a
// person reads it: Auto (the Gate's own routing, the one route shown), the
// models they chose for the helper, then every model that can answer by class.
func helperModelsVerb(c *cli) error {
	var routes wire.GateRoutesResult
	if err := c.call(wire.SideAdmin, wire.OpGateRoutes, wire.Empty{}, &routes); err != nil {
		return err
	}
	var models wire.GateModelsResult
	if err := c.call(wire.SideAdmin, wire.OpGateModels, wire.GateModelsArgs{Limit: 500}, &models); err != nil {
		return err
	}
	var chosen wire.SettingsGetResult
	if err := c.call(wire.SideAdmin, wire.OpSettingsGet, wire.Empty{}, &chosen); err != nil {
		return err
	}
	return c.print(helperModelList(routes.Routes, models.Models, chosen.Helper.ModelQuick, chosen.Helper.ModelAsk))
}

// helperAutoRoute is the route that Auto stands for.
const helperAutoRoute = "oni/auto"

// helperModelList builds the chip's list. Groups: auto, chosen, then light,
// standard and strong. Routes other than Auto stay out unless the person
// chose one, and no row shows a raw id: a model the Gate no longer lists
// shows the part of its id after the provider.
func helperModelList(routes []wire.Route, models []wire.Model, picks ...string) []helperModel {
	list := []helperModel{{ID: "", Name: "Auto", Provider: "Oni", Group: "auto", Note: "Picks a model for each question"}}
	byID := map[string]wire.Model{}
	for _, m := range models {
		byID[m.ID] = m
	}
	taken := map[string]bool{"": true, helperAutoRoute: true}
	for _, id := range picks {
		if taken[id] {
			continue
		}
		taken[id] = true
		if m, ok := byID[id]; ok {
			list = append(list, chipModel(m, "chosen"))
			continue
		}
		name, provider := id, ""
		for _, r := range routes {
			if "oni/"+r.ID == id {
				name, provider = r.Name, "Oni"
			}
		}
		if i := strings.LastIndex(name, "/"); i >= 0 {
			name = name[i+1:]
		}
		list = append(list, helperModel{ID: id, Name: name, Provider: provider, Group: "chosen"})
	}
	for _, class := range []string{"light", "standard", "strong"} {
		for _, m := range models {
			if !m.Available || taken[m.ID] || helperClass(m) != class {
				continue
			}
			list = append(list, chipModel(m, class))
		}
	}
	return list
}

// helperClass is the class a model lists under; one the Gate has not
// classified is Standard.
func helperClass(m wire.Model) string {
	if m.Class == "light" || m.Class == "strong" {
		return m.Class
	}
	return "standard"
}

// chipModel is one model as the chip lists it under group.
func chipModel(m wire.Model, group string) helperModel {
	return helperModel{
		ID: m.ID, Name: modelName(m), Provider: providerName(m), Group: group,
		Vision: m.Vision, Tools: m.Tools && m.ToolsKnown, Local: m.Local,
	}
}

// modelName is the name a person reads for a model: the Gate's display
// name, else its own name, else the part of its id after the provider.
func modelName(m wire.Model) string {
	for _, n := range []string{m.DisplayName, m.Name} {
		if n = strings.TrimSpace(n); n != "" {
			return n
		}
	}
	if i := strings.LastIndex(m.ID, "/"); i >= 0 {
		return m.ID[i+1:]
	}
	return m.ID
}

// providerName is the name a person reads for a model's provider.
func providerName(m wire.Model) string {
	if n := strings.TrimSpace(m.ProviderName); n != "" {
		return n
	}
	return m.Provider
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

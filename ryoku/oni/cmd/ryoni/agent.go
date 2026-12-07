package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"ryoku/oni/internal/system/tools"
	"ryoku/oni/wire"
)

// The verbs here reach only the agent side, so they work inside a shield.

func contextVerb(c *cli, args []string) error {
	if err := noArgs(args, "context < input.json"); err != nil {
		return err
	}
	text, err := readText(c.stdin)
	if err != nil {
		return err
	}
	return show[wire.ContextResult](c, wire.SideAgent, wire.OpContext, wire.Text{Text: text})
}

func askVerb(c *cli, args []string) error {
	var meta wire.Meta
	for _, a := range args {
		if a != "--remember" {
			return usagef("ask [--remember] < input.json", "%q is not an ask option.", a)
		}
		meta.Remember = true
	}
	text, err := readText(c.stdin)
	if err != nil {
		return err
	}
	conn, err := c.dial(wire.SideAgent, meta)
	if err != nil {
		return err
	}
	defer conn.Close()
	var out wire.Text
	if err := conn.Call(c.ctx, wire.OpAsk, wire.Text{Text: text}, &out); err != nil {
		return err
	}
	return c.print(out)
}

// toolVerb prints the operation's own value, the shape harness skills read.
func toolVerb(c *cli, args []string) error {
	if len(args) == 0 {
		return usagef("tool <operation> [args...]", "Name a tool operation.")
	}
	argv, err := tools.ClientArgs(args)
	if args[0] == "chat" {
		argv, err = chatToolArgs(c, args)
	}
	if err != nil {
		return err
	}
	var out wire.ToolResult
	if err := c.call(wire.SideAgent, wire.OpTool, wire.ToolArgs{Argv: argv}, &out); err != nil {
		return err
	}
	value := out.Value
	if len(value) == 0 {
		value = json.RawMessage("null")
	}
	_, err = fmt.Fprintln(c.stdout, string(value))
	return err
}

// kuraVerb lists item names for agents; status, lock and unlock are the
// person's own and go to the admin side.
func kuraVerb(c *cli, args []string) error {
	if len(args) == 0 {
		return show[wire.KuraNamesResult](c, wire.SideAgent, wire.OpKuraNames, wire.Empty{})
	}
	usage := "kura [status | lock | unlock]"
	if err := noArgs(args[1:], usage); err != nil {
		return err
	}
	switch args[0] {
	case "status":
		return show[wire.KuraState](c, wire.SideAdmin, wire.OpKuraState, wire.Empty{})
	case "lock":
		return show[wire.KuraState](c, wire.SideAdmin, wire.OpKuraLock, wire.Empty{})
	case "unlock":
		return show[wire.KuraState](c, wire.SideAdmin, wire.OpKuraUnlockPrompt, wire.Empty{})
	}
	return usagef(usage, "%q is not a kura verb.", args[0])
}

// savedVerb prints the text a token saver cut, as text, for the model.
func savedVerb(c *cli, args []string) error {
	if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
		return usagef("saved <id>", "Name the saved result to read.")
	}
	var out wire.Text
	if err := c.call(wire.SideAgent, wire.OpSavedGet, wire.IDArgs{ID: args[0]}, &out); err != nil {
		return err
	}
	text := out.Text
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	_, err := fmt.Fprint(c.stdout, text)
	return err
}

func fillVerb(c *cli, args []string) error {
	usage := "fill <login> [--field username|password|code|both]"
	fill := wire.UseFillArgs{Field: wire.FieldBoth}
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--field":
			if i+1 >= len(args) {
				return usagef(usage, "--field needs a value.")
			}
			i++
			fill.Field = args[i]
		case strings.HasPrefix(a, "-"):
			return usagef(usage, "%q is not a fill option.", a)
		case fill.Login != "":
			return usagef(usage, "Name one login.")
		default:
			fill.Login = a
		}
	}
	if fill.Login == "" {
		return usagef(usage, "Name the login to type.")
	}
	switch fill.Field {
	case wire.FieldUsername, wire.FieldPassword, wire.FieldCode, wire.FieldBoth:
	default:
		return usagef(usage, "%q is not a field Oni can type.", fill.Field)
	}
	return show[wire.Empty](c, wire.SideAgent, wire.OpUseFill, fill)
}

package main

import (
	"encoding/json"
	"errors"
	"io"
	"strings"

	"ryoku/oni/wire"
)

const gateUsage = "gate status | on | off | providers | routes | clients | usage | test [model] | logins | " +
	"provider put (provider JSON on stdin) | provider remove <id> | login add codex|claude | login remove codex|claude | " +
	"model set <provider/model> [class=light|standard|strong] [tools=yes|no] [vision=yes|no] | model test-tools <provider/model> | " +
	"model favourite <provider/model> on|off | " +
	"decider | decider set (settings JSON on stdin) | decider test [text] | " +
	"local add <address> | local move <id> <address> | local remove <id> | local start | local stop | local download <preset>"

func gateVerb(c *cli, args []string) error {
	if len(args) == 0 {
		return usagef(gateUsage, "Name a gate verb.")
	}
	verb, rest := args[0], args[1:]
	switch verb {
	case "test":
		if len(rest) > 1 {
			return usagef(gateUsage, "Name at most one model.")
		}
		var test wire.GateTestArgs
		if len(rest) == 1 {
			test.Model = rest[0]
		}
		return show[wire.GateTestResult](c, wire.SideAdmin, wire.OpGateTest, test)
	case "model":
		return gateModelVerb(c, rest)
	case "decider":
		return gateDeciderVerb(c, rest)
	case "local":
		return gateLocalVerb(c, rest)
	case "provider":
		return gateProviderVerb(c, rest)
	case "login":
		return gateLoginVerb(c, rest)
	}
	if err := noArgs(rest, gateUsage); err != nil {
		return err
	}
	switch verb {
	case "status":
		return show[wire.GateStatus](c, wire.SideAdmin, wire.OpGateStatus, wire.Empty{})
	case "on", "off":
		on := verb == "on"
		return show[wire.GateStatus](c, wire.SideAdmin, wire.OpGateSet, wire.GateSetArgs{On: &on})
	case "providers":
		return show[wire.GateProvidersResult](c, wire.SideAdmin, wire.OpGateProviders, wire.Empty{})
	case "routes":
		return show[wire.GateRoutesResult](c, wire.SideAdmin, wire.OpGateRoutes, wire.Empty{})
	case "clients":
		return show[wire.GateClientsResult](c, wire.SideAdmin, wire.OpGateClients, wire.Empty{})
	case "usage":
		return show[wire.GateUsageResult](c, wire.SideAdmin, wire.OpGateUsage, wire.GateUsageArgs{})
	case "logins":
		return show[wire.GateLoginsResult](c, wire.SideAdmin, wire.OpGateLogins, wire.Empty{})
	}
	return usagef(gateUsage, "%q is not a gate verb.", verb)
}

// gateModelVerb saves a model's class, tools and vision settings, or tests whether
// it calls tools. What gate model set is not given is cleared.
func gateModelVerb(c *cli, args []string) error {
	if len(args) < 2 {
		return usagef(gateUsage, "Name a model verb and a provider/model.")
	}
	switch args[0] {
	case "set":
		set := wire.GateModelSetArgs{ID: args[1]}
		for _, field := range args[2:] {
			key, value, _ := strings.Cut(field, "=")
			switch key {
			case "class":
				set.Class = value
			case "tools":
				set.Tools = value
			case "vision":
				set.Vision = value
			default:
				return usagef(gateUsage, "%q is not class=..., tools=... or vision=....", field)
			}
		}
		return show[wire.Model](c, wire.SideAdmin, wire.OpGateModelSet, set)
	case "test-tools":
		if err := noArgs(args[2:], gateUsage); err != nil {
			return err
		}
		return show[wire.GateToolsTestResult](c, wire.SideAdmin, wire.OpGateModelTestTools, wire.GateModelTestToolsArgs{ID: args[1]})
	case "favourite":
		if len(args) != 3 || (args[2] != "on" && args[2] != "off") {
			return usagef(gateUsage, "gate model favourite takes a provider/model and on or off.")
		}
		return show[wire.Empty](c, wire.SideAdmin, wire.OpGateModelFavourite, wire.GateModelFavouriteArgs{ID: args[1], On: args[2] == "on"})
	}
	return usagef(gateUsage, "%q is not a model verb.", args[0])
}

// gateProviderVerb saves a provider the person adds, read as one JSON
// object on stdin (its key is the name of a Kura item, never a value), or
// removes one.
func gateProviderVerb(c *cli, args []string) error {
	if len(args) == 0 {
		return usagef(gateUsage, "Name a provider verb.")
	}
	switch args[0] {
	case "put":
		if err := noArgs(args[1:], gateUsage); err != nil {
			return err
		}
		data, err := io.ReadAll(io.LimitReader(c.stdin, maxTextInput+1))
		if err != nil {
			return err
		}
		if len(data) > maxTextInput {
			return errors.New("The input is larger than 64 KiB.")
		}
		var provider wire.Provider
		dec := json.NewDecoder(strings.NewReader(string(data)))
		dec.DisallowUnknownFields()
		if dec.Decode(&provider) != nil || dec.Decode(new(any)) != io.EOF {
			return errors.New(`The input must be one JSON object for a provider, such as {"name": "FreeAI", "baseUrl": "https://api.example.com/v1", "protocol": "chat", "auth": "bearer", "key": "EXAMPLE_KEY"}.`)
		}
		return show[wire.Provider](c, wire.SideAdmin, wire.OpGateProviderPut, wire.GateProviderPutArgs{Provider: provider})
	case "remove":
		if len(args) != 2 {
			return usagef(gateUsage, "gate provider remove takes one provider id.")
		}
		return show[wire.Empty](c, wire.SideAdmin, wire.OpGateProviderRemove, wire.IDArgs{ID: args[1]})
	}
	return usagef(gateUsage, "%q is not a provider verb.", args[0])
}

// gateLoginVerb adds or removes a harness sign-in as a provider: Codex's
// ChatGPT login or Claude Code's Claude login, which the harness keeps.
func gateLoginVerb(c *cli, args []string) error {
	if len(args) != 2 || (args[1] != wire.LoginCodex && args[1] != wire.LoginClaude) {
		return usagef(gateUsage, "gate login takes add or remove, and codex or claude.")
	}
	switch args[0] {
	case "add":
		return show[wire.Provider](c, wire.SideAdmin, wire.OpGateProviderPut, wire.GateProviderPutArgs{Provider: wire.Provider{Kind: wire.ProviderLogin, Login: args[1]}})
	case "remove":
		return show[wire.Empty](c, wire.SideAdmin, wire.OpGateProviderRemove, wire.IDArgs{ID: args[1]})
	}
	return usagef(gateUsage, "%q is not a login verb.", args[0])
}

// gateDeciderVerb shows, saves or tests the decider.
func gateDeciderVerb(c *cli, args []string) error {
	if len(args) == 0 {
		return show[wire.GateDecider](c, wire.SideAdmin, wire.OpGateDecider, wire.Empty{})
	}
	switch args[0] {
	case "set":
		if err := noArgs(args[1:], gateUsage); err != nil {
			return err
		}
		settings, err := readDeciderSettings(c.stdin)
		if err != nil {
			return err
		}
		return show[wire.GateDecider](c, wire.SideAdmin, wire.OpGateDeciderSet, wire.GateDeciderSetArgs{Settings: settings})
	case "test":
		return show[wire.GateDeciderTestResult](c, wire.SideAdmin, wire.OpGateDeciderTest, wire.GateDeciderTestArgs{Text: strings.Join(args[1:], " ")})
	}
	return usagef(gateUsage, "%q is not a decider verb.", args[0])
}

// readDeciderSettings reads the decider settings as one JSON object.
func readDeciderSettings(r io.Reader) (wire.GateDeciderSettings, error) {
	var settings wire.GateDeciderSettings
	data, err := io.ReadAll(io.LimitReader(r, maxTextInput+1))
	if err != nil {
		return settings, err
	}
	if len(data) > maxTextInput {
		return settings, errors.New("The input is larger than 64 KiB.")
	}
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if dec.Decode(&settings) != nil || dec.Decode(new(any)) != io.EOF {
		return settings, errors.New(`The input must be one JSON object of decider settings, such as {"kind": "local", "modelFile": "/path/julia.gguf"}.`)
	}
	return settings, nil
}

// gateLocalVerb lists and unlists llama.cpp servers and runs the local
// decider.
func gateLocalVerb(c *cli, args []string) error {
	if len(args) == 0 {
		return usagef(gateUsage, "Name a local verb.")
	}
	verb, rest := args[0], args[1:]
	want := map[string]int{"add": 1, "move": 2, "remove": 1, "start": 0, "stop": 0, "download": 1}
	n, ok := want[verb]
	if !ok {
		return usagef(gateUsage, "%q is not a local verb.", verb)
	}
	if len(rest) != n {
		return usagef(gateUsage, "gate local %s takes %d word(s).", verb, n)
	}
	switch verb {
	case "add":
		return show[wire.Provider](c, wire.SideAdmin, wire.OpGateLocalPut, wire.GateLocalPutArgs{Server: wire.GateLocalServer{Address: rest[0]}})
	case "move":
		return show[wire.Provider](c, wire.SideAdmin, wire.OpGateLocalPut, wire.GateLocalPutArgs{Server: wire.GateLocalServer{ID: rest[0], Address: rest[1]}})
	case "remove":
		return show[wire.Empty](c, wire.SideAdmin, wire.OpGateLocalRemove, wire.IDArgs{ID: rest[0]})
	case "start":
		return show[wire.GateDecider](c, wire.SideAdmin, wire.OpGateLocalDeciderStart, wire.Empty{})
	case "stop":
		return show[wire.GateDecider](c, wire.SideAdmin, wire.OpGateLocalDeciderStop, wire.Empty{})
	}
	return show[wire.GateDecider](c, wire.SideAdmin, wire.OpGateLocalDeciderDownload, wire.GateLocalDownloadArgs{Preset: rest[0]})
}

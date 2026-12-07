package main

import (
	"fmt"
	"io"
	"runtime/debug"
	"strings"

	"ryoku/oni/internal/harness"
	"ryoku/oni/internal/hook"
	"ryoku/oni/internal/settings"
)

// The verbs here run in this process and never reach onid.

// hookVerb is called by a harness on every prompt: it reads only the
// settings file and the harness's integration files, never stdin, and never
// starts the daemon.
func hookVerb(c *cli, args []string) error {
	reply, err := hook.Output(args, settings.Enabled())
	if err != nil {
		return usagef("harness-hook [claude]", "%s", err.Error())
	}
	if reply == nil {
		return nil
	}
	return c.print(reply)
}

func skillVerb(c *cli, args []string) error {
	if err := noArgs(args, "skill"); err != nil {
		return err
	}
	_, err := fmt.Fprint(c.stdout, harness.Skill)
	return err
}

func versionVerb(c *cli, args []string) error {
	if err := noArgs(args, "version"); err != nil {
		return err
	}
	_, err := fmt.Fprintln(c.stdout, "ryoni", version())
	return err
}

// version is the module version, or the commit it was built from.
func version() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "(unknown build)"
	}
	if v := info.Main.Version; v != "" && v != "(devel)" {
		return v
	}
	var rev, dirty string
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			if s.Value == "true" {
				dirty = "+changes"
			}
		}
	}
	if rev == "" {
		return "(development build)"
	}
	return rev[:min(len(rev), 12)] + dirty
}

func helpVerb(c *cli, _ []string) error {
	writeHelp(c.stdout)
	return nil
}

// helpLines name every verb, one line each.
var helpLines = [][2]string{
	{"Agent verbs (work inside a shield):", ""},
	{"context < input.json", "Local facts and knowledge for {\"text\": ...} on stdin."},
	{"ask [--remember] < input.json", "Ask the selected harness; --remember adds the prompt to the recent asks."},
	{"tool <operation> [args...]", "Run a desktop tool: apps, browser, system, desktop, exec."},
	{"http [--auth ITEM] [-X M] [-H 'N: v']... [--data @file|-|text] URL", "Send an HTTP request with a Kura credential attached."},
	{"run [--env NAME[=ITEM]]... [--env-set SET] [--env-file FILE] [--tty] -- program [args...]", "Run a bound program with Kura variables in its environment."},
	{"fill <login> [--field username|password|code|both]", "Type a Kura login into the focused window once approved."},
	{"kura", "List Kura item names and where each may be used, never values."},
	{"saved <id>", "Print the full tool result a token saver cut."},
	{"User verbs:", ""},
	{"status", "Show Oni, its harness, the Shield, the Gate and Kura."},
	{"on", "Switch Oni on."},
	{"off", "Switch Oni off."},
	{"app [page]", "Open the Oni app, on a page when one is named."},
	{"action < action.json", "Run a desktop action, such as translate or rewrite."},
	{"history [clear]", "List or forget the recent asks."},
	{"harness list", "List the registered harnesses."},
	{"harness register <id> <command> [name] [flags]", "Add a harness to the registry."},
	{"harness unregister <id>", "Remove a harness from the registry."},
	{"harness select <id>", "Make a harness the one asks run on."},
	{"harness connect <id>", "Install Oni's skill and hook into a harness."},
	{"harness disconnect <id>", "Remove Oni's skill, hook and Gate wiring from a harness."},
	{"harness refresh [id]", "Check again what is installed and connected."},
	{"harness test [id]", "Run a short prompt to prove a harness answers."},
	{"harness run <id> [--unshielded] [-- args...]", "Run a harness in an Oni session on this terminal."},
	{"models [harness]", "List the models a harness offers."},
	{"model [set <id>]", "Show or set the model quick asks use."},
	{"setup-prompt [id]", "Print the prompt that sets up a harness by hand."},
	{"gate status", "Show the Gate."},
	{"gate on", "Switch the Gate on."},
	{"gate off", "Switch the Gate off."},
	{"gate providers", "List the model providers the Gate knows."},
	{"gate routes", "List the named routes."},
	{"gate clients", "List the clients allowed to use the Gate."},
	{"gate usage", "Show requests and tokens over the last day."},
	{"gate test [model]", "Send a short prompt through the Gate."},
	{"kura status", "Show whether Kura exists and is locked."},
	{"kura lock", "Lock Kura."},
	{"kura unlock", "Open Kura's unlock window."},
	{"approvals", "List the approvals waiting for an answer."},
	{"log [n]", "Print the last n lines of the request log."},
	{"prowl [index <dir>]", "Show what Prowl has indexed, or index a directory."},
	{"Local verbs:", ""},
	{"harness-hook [claude]", "Print the prompt hook a connected harness calls."},
	{"skill", "Print Oni's skill for harnesses."},
	{"version", "Print the version."},
	{"help", "Print this list."},
}

func writeHelp(w io.Writer) {
	width := 0
	for _, line := range helpLines {
		if line[1] != "" && len(line[0]) <= 48 {
			width = max(width, len(line[0]))
		}
	}
	var b strings.Builder
	b.WriteString("Usage: ryoni <verb> [args...]\n")
	for _, line := range helpLines {
		if line[1] == "" {
			b.WriteString("\n" + line[0] + "\n")
			continue
		}
		fmt.Fprintf(&b, "  ryoni %-*s  %s\n", width, line[0], line[1])
	}
	b.WriteString("\nErrors go to stderr as \"ryoni: <sentence>\" with exit status 1.\n")
	_, _ = io.WriteString(w, b.String())
}

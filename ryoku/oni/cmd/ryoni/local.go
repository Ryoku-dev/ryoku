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
	{"tool <operation> [args...]", "Run a desktop tool: apps, browser, system, desktop, plan, exec, chat."},
	{"tool plan < plan.json", "Run typed desktop steps after one approval."},
	{"tool chat new [--title T] [--harness H] [--mode M] -- <task|->", "From inside a chat, start a child chat with a task once you allow it; its mode is at most this chat's."},
	{"tool chat list | read <id> [--since SEQ] | send <id> -- <text> | wait <id> | stop <id>", "Follow this chat's children, and read its parent and the chats linked into it."},
	{"http [--auth ITEM] [-X M] [-H 'N: v']... [--data @file|-|text] URL", "Send an HTTP request with a Kura credential attached."},
	{"run [--env NAME[=ITEM]]... [--env-set SET] [--env-file FILE] [--tty] -- program [args...]", "Run a bound program with Kura variables in its environment."},
	{"fill <login> [--field username|password|code|both]", "Type a Kura login into the focused window once approved."},
	{"kura", "List Kura item names and where each may be used, never values."},
	{"saved <id>", "Print the full tool result a token saver cut."},
	{"bot report [--title T] [--quiet] [--file PATH]... -- <text|->", "From a bot's run, end the run with a report; --quiet keeps it out of the Inbox."},
	{"bot ask --option A --option B [--recommended N] [--task ID] -- <question>", "From a bot's run, ask the person and park the run until they answer."},
	{"bot task list | add --title T [-- brief] | set <id> --expected-version N [--status S]", "From a bot's run, keep its tasks."},
	{"bot remember | forget -- <fact>", "From a bot's run, add a dated fact to its memory or remove one."},
	{"bot propose schedule|bot -- <json|->", "From a bot's run, propose a schedule or a bot; the person decides."},
	{"bot handoff <helper> [--title T] -- <task>", "From a bot's run, hand a task to one of its helpers."},
	{"User verbs:", ""},
	{"status", "Show Oni, its harness, the Shield, the Gate and Kura."},
	{"on", "Switch Oni on."},
	{"off", "Switch Oni off."},
	{"app [page]", "Open the Oni app, on a page when one is named."},
	{"action < action.json", "Run a desktop action, such as translate or rewrite."},
	{"helper status | actions", "Show whether Oni Helper can answer, and its menu."},
	{"helper run < run.json", "Answer one Oni Helper action through the Gate, printing each event as a JSON line; exit 3 when stopped."},
	{"helper cancel <run> | continue <run> [--no-open]", "Stop an answer, or go on with its thread in a Ryoni chat."},
	{"helper action save < action.json | action remove <id>", "Keep a typed question as a menu row, or remove one."},
	{"helper keep < excerpt.json | excerpts | excerpt remove <id>", "Keep selected text as an excerpt, list them or remove one."},
	{"helper models", "List what Oni Helper can answer with: Auto, the routes and the models in use."},
	{"helper speak [--voice=ID] [--speed=N] [--no-wait] [--json] [text...]", "Read text aloud (words, stdin, or a JSON object with --json), printing each event as a JSON line; exit 3 when stopped."},
	{"helper speak stop [run]", "Stop reading aloud."},
	{"helper voices | voice add <path> | voice remove <id>", "List the read-aloud voices, or add or forget a Piper .onnx voice file."},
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
	{"chat new [--agent] [--harness=ID] [--mode=M] [--temporary]", "Start a chat Oni hosts on a harness."},
	{"chat send <id> [--link=CHAT]... <message...>", "Send a message, with linked chats' summaries, and print the turn as it runs."},
	{"chat fork <id> [--seq=SEQ] [--mode=auto|exact|recap]", "Copy a chat up to a finished turn into a new chat."},
	{"chat log <id> [--since=SEQ]", "Print a chat's transcript."},
	{"chat list | stop | cancel | delete <id>", "List chats, or stop, cancel or delete one."},
	{"chat mode | model <id> <value>", "Set a chat's mode or its harness's model."},
	{"bot list | show <bot>", "List the bots, or show one with its tasks, schedules and runs."},
	{"bot new <name> [--template=ID] [--harness=ID] [--model=M] [--mode=M] [--soul=-|TEXT]", "Make a bot, from a template if named; nothing exists before this."},
	{"bot stop <bot> <run>", "Stop a running or parked run; its task goes back to how it was."},
	{"bot templates", "List the bots to start from; their schedules arrive switched off."},
	{"bot set <bot> < changes.json", "Change a bot's record, folders, tools, Kura items, limits, soul or memory."},
	{"bot pause | resume | delete | restore <bot>", "Pause or resume a bot, delete it, or undo a delete within ten minutes."},
	{"bot copy <bot> [--name=N] | export <bot> <folder> | import <folder>", "Copy a bot, or move one between computers without history or secrets."},
	{"bot start <bot> [--schedule=ID] [-- text|-]", "Start a run now; a schedule's precheck is skipped."},
	{"bot runs [bot] [--status=S] | run <bot> <run>", "List runs with status, duration, tokens and chat, or show one with its report."},
	{"bot tasks <bot> | give <bot> --title=T [-- brief]", "List a bot's tasks, or give it one."},
	{"bot settings | settings set < changes.json", "Show or change what every bot shares: how many run at once, how long runs are kept, whether the shell wakes Oni for them, the paths every bot's Shield hides, and what a new bot starts with."},
	{"bot pause --all | resume --all", "Pause or resume every bot at once."},
	{"bot clear <bot>", "Remove a bot's finished tasks (done or stopped); their runs stay."},
	{"bot schedules [bot] | schedule add|set <bot> < schedule.json | schedule remove <bot> <id>", "List, add, change or remove schedules."},
	{"bot schedule preview <cron>", "Say a schedule in words with its next five fires."},
	{"bot inbox | accept <card> | dismiss <card>", "List the bots' Inbox cards, accept a proposal or mark a card read."},
	{"bot schedule secret <bot> <id>", "Give a webhook schedule a new secret, shown once."},
	{"bot memory add|forget <bot> -- <fact> | memory undo <bot> <change>", "Remember or forget one fact, or undo one listed change of memory."},
	{"bot skills <bot> | skill add <bot> <folder> | skill on|off|remove <bot> <name>", "List, add, switch or remove a bot's skills."},
	{"bot grants <bot> | grant revoke <bot> <grant>", "List the Kura grants a bot holds, or take one back."},
	{"bot dreams new [--bot=ID] [--folder=F] [--month-tokens=N] -- <statement>", "Start a dream: a manager bot that hires helpers and presents what it built."},
	{"bot dreams accept | notes | resume <bot> <task> [-- notes]", "Accept a dream's presentation, send notes, or start its manager again."},
	{"work projects", "List the Git projects you added."},
	{"work add [folder] [--name=NAME]", "Add the Git repository holding a folder as a project."},
	{"work forget <project>", "Forget a project; no file is touched."},
	{"work checkouts <project>", "List a project's checkouts with branch, changes and chats."},
	{"work new <project> <name> [--mode=M] [--branch=B] [--base=REF] [--copy-env]", "Add a worktree in Oni's data folder: new-branch, existing-branch or detached."},
	{"work remove <folder> [--force]", "Remove a worktree; its branch stays."},
	{"work branches [folder] [--project=ID] [--remote] [--query=TEXT]", "List branches, and remote ones when asked."},
	{"work switch <branch> [--path=FOLDER] [--create]", "Switch a checkout to another branch."},
	{"work status [folder] [--base=REF]", "List changed files with their line counts."},
	{"work diff <file> [--path=FOLDER] [--base=REF]", "Print one file's diff as hunks."},
	{"work log [folder] [--limit=N]", "List a checkout's latest commits."},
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
	{"gate provider put", "Save a model provider you add, one JSON object on stdin; its key names a Kura item."},
	{"gate provider remove <id>", "Remove a model provider you added."},
	{"gate model set <provider/model> [class=light|standard|strong] [tools=yes|no]", "Save a model's class and tool support; what is not given is cleared."},
	{"gate model test-tools <provider/model>", "Send one request with a dummy tool and keep whether the model called it, for a day."},
	{"gate model favourite <provider/model> on|off", "Mark a model for automatic routing, or unmark it."},
	{"gate decider", "Show the decision model that refines routing, and why it is or is not used."},
	{"gate decider set", "Save the decider settings, one JSON object on stdin."},
	{"gate decider test [text]", "Judge a text with the rules and the decider, routing nothing."},
	{"gate local add <address>", "List a llama.cpp server, off until switched on."},
	{"gate local move <id> <address>", "Change a listed llama.cpp server's address."},
	{"gate local remove <id>", "Unlist a llama.cpp server."},
	{"gate local start", "Start the local decider now."},
	{"gate local stop", "Stop the local decider."},
	{"gate local download <preset>", "Download a pinned decision model (julia-1-q8 or laya-q8) for the local decider."},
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

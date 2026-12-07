package harness

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"ryoku/oni/internal/acp"
	"ryoku/oni/wire"
)

// A harness that speaks the Agent Client Protocol runs as an ACP agent for
// chats and asks, and reports its real model and thinking choices over it
// instead of Oni scraping its config files. omp and hermes speak it
// natively (`<command> acp`); Claude Code, Codex and pi need an adapter
// program installed beside them, which Oni names but never fetches.

// adapters say what to install for each adapter program a seeded record
// names.
var adapters = map[string]string{
	"claude-agent-acp": "claude-agent-acp comes with Ryoku but is missing. Update or reinstall Ryoku (ryoku update) to run Claude Code over ACP.",
	"codex-acp":        "codex-acp comes with Ryoku but is missing. Update or reinstall Ryoku (ryoku update) to run Codex over ACP.",
	"pi-acp":           "Install pi-acp (npm install -g pi-acp) to run pi over ACP.",
}

// ACPLaunch is how to start a harness as an ACP agent.
type ACPLaunch struct {
	// Argv is the program, found on PATH, and its arguments.
	Argv []string
	// Env are NAME=value entries the agent gets beside the session's.
	Env []string
	// Names are variables the agent gets from the caller's environment.
	Names []string
}

// ACPCommand is rec's ACP command line. It fails with what to install when
// the ACP program is missing, and for a record that does not speak ACP.
func ACPCommand(rec Record) (ACPLaunch, error) {
	if !rec.SpeaksACP() {
		return ACPLaunch{}, invalidf("%s does not speak the Agent Client Protocol; register it with its ACP command or arguments.", rec.Name)
	}
	program := strings.TrimSpace(rec.AcpCommand)
	if program == "" {
		program = rec.Command
	}
	path, err := exec.LookPath(program)
	if err != nil {
		if hint, ok := adapters[program]; ok {
			return ACPLaunch{}, unavailablef("%s", hint)
		}
		return ACPLaunch{}, unavailablef("Install %s, or put it on PATH, to run %s over ACP.", program, rec.Name)
	}
	l := ACPLaunch{Argv: append([]string{path}, rec.AcpArgs...)}
	for _, entry := range rec.AcpEnv {
		if strings.Contains(entry, "=") {
			l.Env = append(l.Env, entry)
		} else {
			l.Names = append(l.Names, entry)
		}
	}
	switch rec.driverName() {
	case DriverOmp:
		// omp grants reads, writes and commands itself unless told to ask
		// first; Oni's chat mode decides from there, so a mode change needs
		// no restart.
		if !slices.Contains(l.Argv, "--approval-mode") && !slices.ContainsFunc(l.Argv, func(a string) bool { return strings.HasPrefix(a, "--approval-mode=") }) {
			l.Argv = append(l.Argv, "--approval-mode", "always-ask")
		}
	case DriverClaude:
		if cli, err := exec.LookPath(rec.Command); err == nil {
			l.Env = append(l.Env, "CLAUDE_CODE_EXECUTABLE="+cli)
		}
	case DriverCodex:
		if cli, err := exec.LookPath(rec.Command); err == nil {
			l.Env = append(l.Env, "CODEX_PATH="+cli)
		}
	}
	return l, nil
}

// ACPState reports whether rec can run over ACP and, when it cannot, what
// to do about it. A record that does not speak ACP is not ready and needs
// no note.
func ACPState(rec Record) (ready bool, note string) {
	if !rec.SpeaksACP() {
		return false, ""
	}
	if _, err := ACPCommand(rec); err != nil {
		return false, err.Error()
	}
	return true, ""
}

var errACPNoConfig = errors.New("ACP session reported no configuration")

// acpConfigOptions starts the harness's ACP agent, completes
// initialization, opens one session in the temporary folder and returns
// its configOptions. The whole process group goes when it returns; the
// picker only reads what the harness offers. A permission request, which a
// fresh session should never send, is cancelled.
func acpConfigOptions(ctx context.Context, l ACPLaunch) ([]acp.ConfigOption, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cmd := exec.Command(l.Argv[0], l.Argv[1:]...)
	cmd.Dir = os.TempDir()
	cmd.Env = append(os.Environ(), l.Env...)
	c, err := acp.Start(cmd, nil)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	if _, err := c.Initialize(ctx); err != nil {
		return nil, err
	}
	s, err := c.NewSession(ctx, os.TempDir())
	if err != nil {
		return nil, err
	}
	if len(s.ConfigOptions) == 0 {
		return nil, errACPNoConfig
	}
	return s.ConfigOptions, nil
}

// acpProvider splits omp/pi's "provider/id" model value into its provider.
func acpProvider(value string) string {
	if i := strings.Index(value, "/"); i > 0 {
		return value[:i]
	}
	return ""
}

// acpModels reads the model and thinking selectors a harness reports over
// ACP.
func acpModels(ctx context.Context, rec Record) (ModelList, error) {
	l, err := ACPCommand(rec)
	if err != nil {
		return ModelList{}, err
	}
	opts, err := acpConfigOptions(ctx, l)
	if errors.Is(err, errACPNoConfig) {
		return ModelList{}, unavailablef("%s reported no model choices over ACP.", rec.Name)
	}
	if err != nil {
		return ModelList{}, unavailablef("Oni could not reach %s over ACP.", rec.Name)
	}
	list := ModelList{Source: SourceACP}
	for _, o := range opts {
		switch {
		case o.Category == acp.CategoryModel || o.ID == "model":
			for _, c := range o.Options {
				list.Models = append(list.Models, wire.ModelOption{ID: c.Value, Name: c.Name, Provider: acpProvider(c.Value), Note: c.Description})
			}
		case o.Category == acp.CategoryThoughtLevel || o.ID == "thinking" || o.ID == "thought_level":
			for _, c := range o.Options {
				list.Thinking = append(list.Thinking, c.Value)
			}
		}
	}
	return list, nil
}

// listModels is a model list over ACP when the harness can give one, else
// from its model command.
func listModels(ctx context.Context, rec Record) (ModelList, error) {
	if ready, _ := ACPState(rec); ready {
		return acpModels(ctx, rec)
	}
	return commandModels(ctx, rec)
}

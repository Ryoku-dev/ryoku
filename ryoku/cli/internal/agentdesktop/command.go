package agentdesktop

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	wm "ryoku-wm"
)

const version = 1

type manifest struct {
	Version    int             `json:"version"`
	Provider   string          `json:"provider,omitempty"`
	Live       bool            `json:"live"`
	Supported  []wm.Capability `json:"capabilities,omitempty"`
	Operations []operation     `json:"operations"`
}

type preview struct {
	Operation string `json:"operation"`
	Label     string `json:"label"`
	Access    string `json:"access"`
	Target    string `json:"target"`
	Detail    string `json:"detail,omitempty"`
	Session   string `json:"session"`
}

func Run(args []string, out io.Writer) error {
	if len(args) == 0 || slices.Contains([]string{"help", "--help", "-h"}, args[0]) {
		_, err := io.WriteString(out, "Usage: ryoku agent manifest|state [windows|workspaces|outputs|keyboard|apps]\n"+
			"       ryoku agent reference [--all] [query]\n"+
			"       ryoku agent search <command or app>\n"+
			"       ryoku agent preview <operation> [args...]\n"+
			"       ryoku agent run [--confirm] <operation> [args...]\n"+
			"       ryoku agent prompt|skill|hook\n"+
			"       ryoku agent mcp                       serve every tool over MCP on stdio\n"+
			"       ryoku agent settings context|mcp|apply|drop|undo|show|open  ask Ryoku Settings; a change waits for your yes\n"+
			"       ryoku agent setup <harness> [--write] register Ryoku's MCP servers with an agent\n"+
			"       ryoku agent config get|set computer-use|web-apps|terminals [true|false]\n"+
			"       ryoku agent stop|resume               take the mouse and keyboard back, or hand them over again\n"+
			"       ryoku agent task pause|resume|cancel|yes|no|status  control Ryoni's computer task\n"+
			"       ryoku agent voice [--json] <words>    run a spoken command\n"+
			"       ryoku agent head start|stop|freeze|go|recalibrate  move the pointer with your head\n"+
			"       ryoku agent key set|clear|status typesafe [--ask]  keep a TypeSafe Jev key in the keyring\n"+
			"       ryoku agent eis [--fd <n>]            give libei clients such as OMP the mouse and keyboard\n"+
			"       ryoku agent caret                     where the focused field's caret is, for the voice typing card\n")
		return err
	}
	adoptSessionEnv()
	switch args[0] {
	case "mcp":
		return serveMCP(os.Stdin, out)
	case "settings":
		return runAsk(args[1:], os.Stdin, out)
	case "setup":
		return runSetup(args[1:], out)
	case "config":
		return runConfig(args[1:])
	case "stop":
		return ownerStop()
	case "resume":
		if err := resumeComputerUse(); err != nil {
			return err
		}
		// the task paused when the owner stopped it carries on too
		if !taskLive() {
			return nil
		}
		if _, err := taskControl("resume", ""); err != nil && !oldOrNoRyoni(err) {
			fmt.Fprintln(os.Stderr, "Ryoni's task did not resume:", err)
		}
		return nil
	case "task":
		return runTask(args[1:], out)
	case "voice":
		return runVoice(args[1:], out)
	case "head":
		return runHead(args[1:], out)
	case "ready":
		if !computerUseEnabled() {
			return nil
		}
		return enableAccessibility()
	case "eis":
		return runEIS(args[1:])
	case "key":
		return runAgentKey(args[1:], os.Stdin, out)
	case "speech":
		return runAgentSpeech(args[1:], out)
	case "caret":
		return runCaret(out)
	}
	encoder := json.NewEncoder(out)
	encoder.SetEscapeHTML(false)
	switch args[0] {
	case "reference":
		return runReference(args[1:], encoder)
	case "prompt", "skill", "hook":
		if len(args) != 1 {
			return fmt.Errorf("agent %s takes no arguments", args[0])
		}
		switch args[0] {
		case "prompt":
			_, err := fmt.Fprintln(out, guide())
			return err
		case "skill":
			_, err := fmt.Fprintf(out, "---\nname: ryoku-desktop\ndescription: Discover and control a local Ryoku desktop through its live CLI catalog.\n---\n\n# Ryoku desktop\n\n%s\n", guide())
			return err
		default:
			return encoder.Encode(map[string]any{"hookSpecificOutput": map[string]string{
				"hookEventName": "SessionStart", "additionalContext": guide(),
			}})
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	client := wm.Open()
	detection := client.Detection()
	switch args[0] {
	case "search":
		terms := args[1:]
		if len(terms) > 0 && terms[0] == "--" {
			terms = terms[1:]
		}
		return searchDesktop(ctx, encoder, client, terms)
	case "manifest":
		if len(args) != 1 {
			return errors.New("agent manifest takes no arguments")
		}
		report, err := liveManifest(ctx, client)
		if err != nil {
			return err
		}
		return encoder.Encode(report)
	case "state":
		if len(args) > 2 {
			return errors.New("agent state takes at most one section")
		}
		section := "all"
		if len(args) == 2 {
			section = args[1]
		}
		if section == "apps" {
			apps, err := desktopApps()
			if err != nil {
				return err
			}
			return encoder.Encode(apps)
		}
		if !detection.Live {
			return wm.ErrNoProvider
		}
		return writeState(ctx, encoder, client, section)
	case "preview", "run":
		if !detection.Live {
			return wm.ErrNoProvider
		}
		return runOperation(ctx, encoder, client, args[0], args[1:])
	default:
		return fmt.Errorf("unknown agent command %q. See ryoku agent --help", args[0])
	}
}

func liveManifest(ctx context.Context, client *wm.Client) (manifest, error) {
	detection := client.Detection()
	report := manifest{Version: version, Provider: detection.Name, Live: detection.Live, Operations: []operation{}}
	if !report.Live {
		return report, nil
	}
	caps, err := client.CapsContext(ctx)
	if err != nil {
		return report, err
	}
	report.Supported = caps.Supports
	for _, op := range catalog {
		if op.available(caps) {
			if op.Arguments == nil {
				op.Arguments = []parameter{}
			}
			report.Operations = append(report.Operations, op)
		}
	}
	return report, nil
}

func (op operation) available(caps wm.Caps) bool {
	if op.program != "" {
		_, err := exec.LookPath(op.program)
		return err == nil
	}
	capability := op.action.Capability()
	return capability == "" || caps.Has(capability)
}

func runOperation(ctx context.Context, encoder *json.Encoder, client *wm.Client, verb string, args []string) error {
	confirmed := verb == "run" && len(args) > 0 && args[0] == "--confirm"
	if confirmed {
		args = args[1:]
	}
	if len(args) == 0 {
		return fmt.Errorf("agent %s requires an operation from agent manifest", verb)
	}
	index := slices.IndexFunc(catalog, func(op operation) bool { return op.ID == args[0] })
	if index < 0 {
		return fmt.Errorf("unknown agent operation %q", args[0])
	}
	op := catalog[index]
	caps, err := client.CapsContext(ctx)
	if err != nil {
		return err
	}
	if !op.available(caps) {
		return fmt.Errorf("%w: %s", wm.ErrUnsupported, op.ID)
	}
	request, argv, err := op.resolve(ctx, client, args[1:])
	if err != nil {
		return err
	}
	fingerprint := sha256.Sum256([]byte(caps.Name + "\x00" + caps.Instance))
	request.Session = fmt.Sprintf("%x", fingerprint[:12])
	if verb == "preview" {
		return encoder.Encode(request)
	}
	if op.Access == confirm && !confirmed {
		return fmt.Errorf("%s needs owner confirmation. Preview it first and run with --confirm after approval", op.Label)
	}
	if op.slow {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.WithoutCancel(ctx), 15*time.Minute)
		defer cancel()
	}
	var result string
	if op.execute != nil {
		result, err = op.execute(ctx, argv)
	} else if op.action != "" {
		result, err = client.ActOutputContext(ctx, op.action, argv...)
	} else {
		result, err = executeCommand(ctx, op.program, append(slices.Clone(op.prefix), argv...), op.Label)
	}
	if err != nil {
		return err
	}
	var value any = result
	if json.Valid([]byte(result)) {
		value = json.RawMessage(result)
	}
	return encoder.Encode(struct {
		Operation string `json:"operation"`
		Target    string `json:"target"`
		Result    any    `json:"result,omitempty"`
	}{op.ID, request.Target, value})
}

func executeCommand(ctx context.Context, program string, args []string, label string) (string, error) {
	output, err := exec.CommandContext(ctx, program, args...).Output()
	if failure, ok := err.(*exec.ExitError); ok {
		if detail := strings.TrimSpace(string(failure.Stderr)); detail != "" {
			err = fmt.Errorf("%s: %s", label, detail)
		}
	}
	return strings.TrimSpace(string(output)), err
}

// taskControl runs computer-control, or computer-status for "status", on
// Ryoni's engine and returns its computerTask.
// A yes or no names the question it answers, so a late one cannot answer the
// next.
func taskControl(action, question string) (any, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	body := map[string]string{"op": "computer-control", "action": action}
	if question != "" {
		body["question"] = question
	}
	if action == "status" {
		body = map[string]string{"op": "computer-status"}
	}
	reply, err := ryoniCall(ctx, body)
	if err != nil {
		return nil, err
	}
	return reply["computerTask"], nil
}

func oldOrNoRyoni(err error) bool {
	return errors.Is(err, errNoRyoni) || strings.Contains(err.Error(), "Unknown Ryoni operation")
}

func runTask(args []string, out io.Writer) error {
	if len(args) < 1 || len(args) > 2 || !slices.Contains([]string{"pause", "resume", "cancel", "yes", "no", "status"}, args[0]) {
		return errors.New("use ryoku agent task pause|resume|cancel|yes|no|status")
	}
	question := ""
	if len(args) == 2 {
		question = args[1]
	}
	task, err := taskControl(args[0], question)
	if errors.Is(err, errNoRyoni) {
		return errors.New("Ryoni is not installed")
	}
	if err != nil && oldOrNoRyoni(err) {
		return errors.New("this Ryoni has no tasks yet: update Ryoni")
	}
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(out)
	encoder.SetEscapeHTML(false)
	return encoder.Encode(task)
}

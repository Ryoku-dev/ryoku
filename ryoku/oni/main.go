package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

const maxInput = 64 * 1024
const maxOutput = 256 * 1024

var errDisabled = errors.New("Oni is disabled in Ryoku Settings")

type request struct {
	Op   string   `json:"op"`
	Args []string `json:"args,omitempty"`
	Text string   `json:"text,omitempty"`
}

type response struct {
	Result json.RawMessage `json:"result,omitempty"`
	Error  string          `json:"error,omitempty"`
}

func decodeBounded(r io.Reader, limit int, dst any) error {
	data, err := io.ReadAll(io.LimitReader(r, int64(limit)+1))
	if err != nil {
		return err
	}
	if len(data) > limit {
		return errors.New("input is too large")
	}
	if !utf8.Valid(data) {
		return errors.New("input is not valid UTF-8")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return errors.New("invalid JSON input")
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return errors.New("invalid JSON input")
	}
	return nil
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "Usage: ryoku-oni context | ask | tool <operation> [args...] | harness list | harness connect <id> | harness disconnect <id> | prowl [index <dir>] | action | models [harness] | log [n]")
	fmt.Fprintln(w, "context and ask read a JSON object containing text on stdin; action reads an action object. Harness setup and prowl are available while Oni is off; other commands require Oni to be enabled.")
	fmt.Fprintln(w, "Tools: apps list, apps find <query>, apps open <desktop-id>, apps close <name-or-desktop-id>, browser open [--browser <desktop-id>] <url>, system memory, system disk, system disk-usage [path], desktop status, exec <program> [args...].")
}

func run(args []string, in io.Reader, out io.Writer) error {
	if len(args) == 0 {
		usage(out)
		return errors.New("missing command")
	}
	if args[0] == "--help" || args[0] == "-h" || args[0] == "help" {
		usage(out)
		return nil
	}
	if args[0] == "harness-hook" {
		if len(args) == 2 && args[1] == "claude" {
			if !oniEnabled() {
				return nil
			}
			home, err := os.UserHomeDir()
			if err != nil || home == "" {
				return nil
			}
			active, err := ClaudeIntegrationState(home)
			if err != nil || !active {
				return nil
			}
			skill, err := filepath.Abs(claudeSkillFile(home).path)
			if err != nil {
				return nil
			}
			if cwd, err := os.Getwd(); err == nil {
				ensureProwlIndex(cwd)
			}
			hint := ""
			if prowlAvailable() {
				hint = prowlHint
			}
			return writeJSON(out, map[string]any{"hookSpecificOutput": map[string]string{
				"hookEventName":     "UserPromptSubmit",
				"additionalContext": "This is Ryoku Linux. For desktop and system requests, use the Ryoku Oni skill at " + skill + " and `ryoku-oni context` for fast local context. Respect the user's authorization and harness permissions; never send credentials or unrelated private data." + hint,
			}})
		}
		if len(args) != 1 {
			return errors.New("invalid hook arguments")
		}
		if !oniEnabled() {
			return writeJSON(out, struct{}{})
		}
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			return writeJSON(out, struct{}{})
		}
		connected, err := codexHookState(home)
		if err != nil || !connected {
			return writeJSON(out, struct{}{})
		}
		intact, err := integrationState(codexSkillFile(home))
		if err != nil || !intact {
			return writeJSON(out, struct{}{})
		}
		skill, err := filepath.Abs(filepath.Join(filepath.Dir(codexHookPath(home)), "ryoku-oni", "skill", "SKILL.md"))
		if err != nil {
			return writeJSON(out, struct{}{})
		}
		if cwd, err := os.Getwd(); err == nil {
			ensureProwlIndex(cwd)
		}
		hint := ""
		if prowlAvailable() {
			hint = prowlHint
		}
		return writeJSON(out, map[string]any{"hookSpecificOutput": map[string]string{
			"hookEventName":     "UserPromptSubmit",
			"additionalContext": "This is Ryoku Linux. For desktop and system requests, use the Ryoku Oni skill at " + skill + " and `ryoku-oni context` for fast local context. Use `ryoku-oni tool apps close <name-or-desktop-id>` to close an app; `ryoku-oni tool exec <program> [args...]` runs as the user after approval or when full access is enabled. Respect the user's authorization and harness permissions; never send credentials or unrelated private data." + hint,
		}})
	}
	if args[0] == "_serve" {
		if len(args) != 1 {
			return errors.New("invalid daemon arguments")
		}
		return serve()
	}
	if args[0] == "prowl" {
		return prowlCommand(args[1:], out)
	}
	if args[0] == "models" {
		return modelsCommand(args[1:], out)
	}
	if args[0] == "log" {
		return oniLogCommand(args[1:], out)
	}
	if args[0] == "skill" {
		fmt.Fprint(out, oniSkill)
		return nil
	}
	if args[0] == "setup-prompt" {
		id := ""
		if len(args) > 1 {
			id = strings.TrimSpace(args[1])
		}
		fmt.Fprint(out, setupPrompt(id))
		return nil
	}
	if args[0] == "model" {
		return modelCommand(args[1:], out)
	}
	if args[0] == "action" {
		if !oniEnabled() {
			return errDisabled
		}
		return actionCommand(in, out)
	}
	if args[0] == "harness" {
		if len(args) < 2 {
			return errors.New("expected harness list, connect, or disconnect")
		}
		result, err := harnessCommand(args[1:])
		if err != nil {
			return err
		}
		return writeJSON(out, result)
	}
	var req request
	switch args[0] {
	case "context", "ask":
		if len(args) != 1 {
			return fmt.Errorf("%s takes no arguments", args[0])
		}
		if !oniEnabled() {
			return errDisabled
		}
		var input struct {
			Text string `json:"text"`
		}
		if err := decodeBounded(in, maxInput, &input); err != nil {
			return err
		}
		if strings.TrimSpace(input.Text) == "" {
			return errors.New("text is required")
		}
		req = request{Op: args[0], Text: input.Text}
	case "tool":
		if len(args) < 2 {
			return errors.New("tool operation is required")
		}
		toolArgs, err := clientToolArgs(args[1:])
		if err != nil {
			return err
		}
		req = request{Op: "tool", Args: toolArgs}
	default:
		return errors.New("unknown command")
	}
	if !oniEnabled() {
		return errDisabled
	}
	result, err := callDaemon(req)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, string(result))
	return err
}

// clientToolArgs resolves paths before sending them to the long-lived daemon.
func clientToolArgs(args []string) ([]string, error) {
	if len(args) < 3 || args[0] != "system" || args[1] != "disk-usage" {
		return args, nil
	}
	index := 2
	if args[index] == "--" {
		index++
	}
	if index != len(args)-1 || args[index] == "" || (index == 2 && strings.HasPrefix(args[index], "-")) {
		return args, nil
	}
	path := args[index]
	if len(path) > 4096 || strings.IndexByte(path, 0) >= 0 {
		return nil, errors.New("invalid disk usage path")
	}
	if filepath.IsAbs(path) {
		return args, nil
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("disk usage path: %w", err)
	}
	if len(absolute) > 4096 {
		return nil, errors.New("invalid disk usage path")
	}
	resolved := append([]string(nil), args...)
	resolved[index] = absolute
	return resolved, nil
}

func writeJSON(w io.Writer, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if len(data) > maxOutput {
		return errors.New("output is too large")
	}
	_, err = fmt.Fprintln(w, string(data))
	return err
}

func main() {
	start := time.Now()
	var inCap cappedTee
	var outCap cappedTee
	outCap.w = os.Stdout
	err := run(os.Args[1:], io.TeeReader(os.Stdin, &inCap), &outCap)
	logOniInvocation(os.Args[1:], start, inCap.String(), outCap.String(), err)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ryoku-oni:", err)
		os.Exit(1)
	}
}

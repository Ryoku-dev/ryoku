package agentdesktop

// `ryoku agent settings` lets Ryoku Settings be asked: a tool server that reads
// and plans, and the verbs Oni Helper runs once the person has decided. The
// rows, the plans and every write live in the open Settings window; this only
// carries them.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	i18n "ryoku-i18n"
)

func settingsClosed() error { return errors.New(i18n.T("Open Settings first.")) }

var askTimeout = 30 * time.Second

// hubSelect names the running Settings to qs, as the shell starts it: by path
// in a checkout, by config name when installed.
func hubSelect() []string {
	if dir := os.Getenv("RYOKU_SHELL_DIR"); dir != "" {
		return []string{"-p", filepath.Join(dir, "..", "hub", "quickshell")}
	}
	return []string{"-c", "hub"}
}

// unanswered is silence after the desk was called: a change may have landed.
func unanswered(function string) error {
	if function == "apply" || function == "undo" {
		return errors.New(i18n.T("Settings did not answer in time. It may have been changed: look at the page before asking again."))
	}
	return errors.New(i18n.T("Settings did not answer in time. Try again."))
}

// askDesk calls one function of the desk in Settings and waits for its answer.
// It asks qs itself: `ryoku-shell ipc call` only reaches the shell's targets.
// `qs ipc` takes arguments only, so they show in the process list: they hold
// search words and planned values, never secrets.
func askDesk(ctx context.Context, function string, args ...string) (map[string]any, error) {
	ctx, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	called := function
	for {
		argv := append(append(hubSelect(), "ipc", "call", "ask", function, "--"), args...)
		out, err := exec.CommandContext(ctx, "qs", argv...).Output()
		// qs may warn on stdout first; the answer is the last line
		lines := strings.Split(strings.TrimSpace(string(out)), "\n")
		var answer map[string]any
		if err != nil || json.Unmarshal([]byte(lines[len(lines)-1]), &answer) != nil {
			if ctx.Err() != nil || function == "job" {
				return nil, unanswered(called)
			}
			return nil, settingsClosed()
		}
		if id, ok := answer["job"].(string); ok {
			function, args = "job", []string{id}
		} else if answer["wait"] != true {
			return answer, nil
		}
		select {
		case <-ctx.Done():
			return nil, unanswered(called)
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func runAsk(args []string, in io.Reader, out io.Writer) error {
	usage := errors.New("usage: ryoku agent settings context|mcp|apply <plan>|drop <plan>|undo <receipt>|open <target>")
	if len(args) == 0 {
		return usage
	}
	verb, args := args[0], args[1:]
	want := 1
	if verb == "context" || verb == "mcp" {
		want = 0
	}
	if len(args) != want {
		return usage
	}
	encoder := json.NewEncoder(out)
	encoder.SetEscapeHTML(false)
	ctx := context.Background()
	switch verb {
	case "context":
		answer, err := askDesk(ctx, "context")
		if err != nil {
			return err
		}
		return encoder.Encode(answer)
	case "mcp":
		info := map[string]any{"name": "ryoku-settings", "title": "Ryoku Settings", "version": "1.0.0"}
		return serveTools(in, out, info, askInstructions(ctx, os.Getenv("RYOKU_ASK_CONTEXT")), askTools())
	case "apply", "undo":
		// a change already sent is finished and reported, not cut off half way
		signal.Ignore(syscall.SIGTERM)
		answer, err := askDesk(ctx, verb, args[0])
		if err != nil {
			answer = map[string]any{"ok": false, "code": "failed", "said": err.Error(), "undo": ""}
		}
		if err := encoder.Encode(answer); err != nil {
			return err
		}
		if answer["ok"] != true {
			return fmt.Errorf("%v", answer["said"])
		}
		return nil
	case "drop":
		// a window that closed took its plans with it
		_, _ = askDesk(ctx, "drop", args[0])
		return nil
	case "open":
		answer, err := askDesk(ctx, "open", args[0])
		if err != nil {
			return err
		}
		if said, ok := answer["error"].(string); ok {
			return errors.New(said)
		}
		return nil
	}
	return usage
}

// askInstructions says what a model would otherwise spend calls finding out.
// given is the context the bubble was opened with; without one the window says.
func askInstructions(ctx context.Context, given string) string {
	var where struct {
		Where string `json:"where"`
		Data  struct {
			Screens []struct {
				N       int    `json:"n"`
				Name    string `json:"name"`
				Model   string `json:"model"`
				Width   int    `json:"width"`
				Height  int    `json:"height"`
				X       int    `json:"x"`
				Y       int    `json:"y"`
				Builtin bool   `json:"builtin"`
			} `json:"screens"`
		} `json:"data"`
	}
	_ = json.Unmarshal([]byte(given), &where)
	if len(where.Data.Screens) == 0 {
		live, err := askDesk(ctx, "context")
		if err != nil {
			return err.Error()
		}
		body, _ := json.Marshal(live)
		_ = json.Unmarshal(body, &where)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "You help the person change Ryoku Settings. Open page: %s.\n", where.Where)
	if len(where.Data.Screens) > 0 {
		b.WriteString("Screens, left to right (\"second screen\" means number 2):\n")
		for _, s := range where.Data.Screens {
			fmt.Fprintf(&b, "%d. %s", s.N, s.Name)
			if s.Model != "" {
				fmt.Fprintf(&b, ", %s", s.Model)
			}
			if s.Builtin {
				b.WriteString(", built-in")
			}
			fmt.Fprintf(&b, ", %dx%d at %d,%d\n", s.Width, s.Height, s.X, s.Y)
		}
	}
	b.WriteString("Steps: call settings_find, then call settings_plan once with everything to change. " +
		"The person sees the plan and says yes or no. If no setting fits, call settings_show with " +
		"the id of the nearest result, then say plainly that there is no such setting. Never say a change was made.")
	return b.String()
}

func askTools() []mcpTool {
	plain := func(value string) map[string]any {
		return map[string]any{"content": text(value), "isError": false}
	}
	// call asks the desk and turns its "error" into a tool error
	call := func(ctx context.Context, function, arg string) (map[string]any, error) {
		answer, err := askDesk(ctx, function, arg)
		if err != nil {
			return nil, err
		}
		if said, ok := answer["error"].(string); ok {
			return nil, errors.New(said)
		}
		return answer, nil
	}
	compact := func(value any) string {
		var b strings.Builder
		encoder := json.NewEncoder(&b)
		encoder.SetEscapeHTML(false)
		_ = encoder.Encode(value)
		return strings.TrimSpace(b.String())
	}
	change := map[string]any{"type": "object", "required": []string{"id", "value"}, "properties": map[string]any{
		"id":    prop("string", "The setting's id from settings_find."),
		"value": map[string]any{"type": []string{"string", "number", "boolean"}, "description": "The new value, as the setting's `takes` lists it."},
	}}
	return []mcpTool{
		{
			Name: "settings_find", Title: "Find settings",
			Description: "Find settings by words. Each hit has its id, its value now and what it takes; change false means it can only be shown.",
			InputSchema: schema([]string{"query"}, map[string]any{"query": prop("string", "A few words, such as `bar second screen`.")}),
			Annotations: hints(true, false),
			answer: func(ctx context.Context, args map[string]any) (map[string]any, error) {
				query, _ := args["query"].(string)
				answer, err := call(ctx, "find", query)
				if err != nil {
					return nil, err
				}
				if hits, _ := answer["hits"].([]any); len(hits) == 0 {
					return plain("Nothing matches. Try other words, or say there is no such setting."), nil
				}
				return plain(compact(answer["hits"])), nil
			},
		},
		{
			Name: "settings_plan", Title: "Plan a change",
			Description: "Show the person a plan of changes. Nothing changes until they say yes. Call once, with every change.",
			InputSchema: schema([]string{"title", "changes"}, map[string]any{
				"title":   prop("string", "What will happen, in plain words, at most 80 characters."),
				"changes": map[string]any{"type": "array", "items": change, "description": "At most 20."},
			}),
			Annotations: hints(true, false),
			answer: func(ctx context.Context, args map[string]any) (map[string]any, error) {
				answer, err := call(ctx, "plan", compact(args))
				if err != nil {
					return nil, err
				}
				if said, ok := answer["say"].(string); ok {
					return plain(said + " Nothing to change."), nil
				}
				result := plain("The plan is shown to the person. Nothing changes until they say yes.")
				result["structuredContent"] = map[string]any{"plan": answer["plan"]}
				return result, nil
			},
		},
		{
			Name: "settings_show", Title: "Show a setting or page",
			Description: "Give the person a way to open one setting or page, for what cannot be changed by a plan.",
			InputSchema: schema([]string{"id"}, map[string]any{"id": prop("string", "A setting's id from settings_find, or a page id such as `bar`.")}),
			Annotations: hints(true, false),
			answer: func(ctx context.Context, args map[string]any) (map[string]any, error) {
				id, _ := args["id"].(string)
				answer, err := call(ctx, "card", id)
				if err != nil {
					return nil, err
				}
				result := plain("The person can now open it.")
				result["structuredContent"] = map[string]any{"show": answer["show"]}
				return result, nil
			},
		},
	}
}

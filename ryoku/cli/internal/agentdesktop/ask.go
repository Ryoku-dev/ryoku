package agentdesktop

// `ryoku agent settings` lets Ryoku Settings be asked: a tool server that reads
// and plans, and the verbs Oni Helper runs once the person has decided. The
// rows, the plans and every write live in the open Settings window; this only
// carries them.

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	i18n "ryoku-i18n"
)

func settingsClosed() error { return errors.New(i18n.T("Open Settings first.")) }

var askTimeout = 30 * time.Second

// a change may have to wait for the person at a password prompt
var askWriteTimeout = 2 * time.Minute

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
	longest := askTimeout
	if function == "apply" || function == "undo" {
		longest = askWriteTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, longest)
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
	usage := errors.New("usage: ryoku agent settings context|mcp|apply <plan>|drop <plan>|undo <receipt>|show <receipt>|open <target>")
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
		var answer map[string]any
		if verb == "apply" {
			answer = askApply(ctx, args[0])
		} else {
			answer = askUndo(ctx, args[0])
		}
		if err := encoder.Encode(answer); err != nil {
			return err
		}
		if answer["ok"] != true {
			return fmt.Errorf("%v", answer["said"])
		}
		return nil
	case "show":
		answer, err := askShow(ctx, args[0])
		if err != nil {
			return err
		}
		return encoder.Encode(answer)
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

func askFailed(err error) map[string]any {
	return map[string]any{"ok": false, "code": "failed", "said": err.Error(), "undo": ""}
}

// askApply does a plan and keeps the way back on disk: Settings is often closed
// right after, and Put back has to work then too.
func askApply(ctx context.Context, plan string) map[string]any {
	answer, err := askDesk(ctx, "apply", plan)
	if err != nil {
		return askFailed(err)
	}
	back, held := answer["back"]
	delete(answer, "back")
	answer["undo"] = ""
	if held {
		if receipt, err := keepReceipt(back); err == nil {
			answer["undo"] = receipt
		}
	}
	return answer
}

// askShow says what putting a change back would do now. It changes nothing and opens nothing.
func askShow(ctx context.Context, receipt string) (map[string]any, error) {
	path, err := receiptPath(receipt)
	if err != nil {
		return nil, err
	}
	back, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.New(i18n.T("This can no longer be put back from here."))
	}
	way, err := askDesk(ctx, "way", string(back))
	if err != nil {
		return nil, err
	}
	rows, held := way["rows"].([]any)
	if !held {
		return nil, fmt.Errorf("%v", way["said"])
	}
	state := "done"
	if len(rows) == 0 && way["note"] == "" {
		state = "back"
	}
	return map[string]any{"id": receipt, "state": state, "way": way}, nil
}

// askUndo puts a change back, opening Settings on its page when it is closed.
// Until it worked, or can never work, the receipt stays good for another try.
func askUndo(ctx context.Context, receipt string) map[string]any {
	path, err := receiptPath(receipt)
	if err != nil {
		return askFailed(err)
	}
	back, err := os.ReadFile(path)
	if err != nil {
		return map[string]any{"ok": false, "code": "gone", "said": i18n.T("This can no longer be put back from here."), "undo": ""}
	}
	if _, err := askDesk(ctx, "context"); err != nil {
		if err := openSettings(ctx, back); err != nil {
			failed := askFailed(err)
			failed["undo"] = receipt
			return failed
		}
	}
	answer, err := askDesk(ctx, "undo", string(back))
	if err != nil {
		answer = askFailed(err)
	}
	answer["undo"] = ""
	if answer["ok"] == true || answer["code"] == "gone" {
		_ = os.Remove(path)
	} else {
		answer["undo"] = receipt
	}
	return answer
}

func openSettings(ctx context.Context, back []byte) error {
	var change struct {
		Page string `json:"page"`
	}
	_ = json.Unmarshal(back, &change)
	if exec.CommandContext(ctx, "ryoku-shell", "hub", "open", change.Page).Run() != nil {
		return settingsClosed()
	}
	for range 100 {
		if _, err := askDesk(ctx, "context"); err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return settingsClosed()
		case <-time.After(100 * time.Millisecond):
		}
	}
	return settingsClosed()
}

const receiptsKept = 20

func receiptPath(id string) (string, error) {
	state := os.Getenv("XDG_STATE_HOME")
	if state == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		state = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(state, "ryoku", "ask-undo", filepath.Base(id)), nil
}

// keepReceipt writes what Put back needs and drops the oldest beyond receiptsKept.
func keepReceipt(back any) (string, error) {
	body, err := json.Marshal(back)
	if err != nil {
		return "", err
	}
	var salt [4]byte
	_, _ = rand.Read(salt[:])
	id := fmt.Sprintf("r_%016x%x", time.Now().UnixNano(), salt)
	path, err := receiptPath(id)
	if err != nil {
		return "", err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, body, 0o600); err != nil {
		return "", err
	}
	// the names start with the time, so they list oldest first
	old, _ := filepath.Glob(filepath.Join(dir, "r_*"))
	for len(old) > receiptsKept {
		_ = os.Remove(old[0])
		old = old[1:]
	}
	return id, nil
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
	if askSmall() {
		b.WriteString("You cannot change settings; the person does that on the page you open for them. " +
			"Steps: call settings_find, then call settings_show with the id of the one that fits best, then say in one sentence " +
			"where it is and what to set it to. Only when no result is what they asked for, say plainly that there is no such setting. " +
			"Never say a change was made.")
		return b.String()
	}
	b.WriteString("Steps: call settings_find, then call settings_plan once with everything they asked for and nothing more. " +
		"The person sees the plan and says yes or no. A result with change false does exist, but the person sets it " +
		"on its page: call settings_show with its id and say where it is, never that it is missing. " +
		"Only when no result is what they asked for, say plainly that there is no such setting; " +
		"use settings_show then only if a result helps with it. Never say a change was made.")
	return b.String()
}

// askSmall: Ryoni says the model runs on this computer or at home. Those are mostly
// small, and a small one plans the wrong setting too often to be let near it.
func askSmall() bool { return os.Getenv("RYOKU_ASK_SMALL") == "1" }

const askPath = "[^\\s:;,!?|'\"`()<>\\[\\]{}]*"

// the start of a longer name is another name
var askLonger = regexp.MustCompile(`^(?:[\w\-\x{c0}-\x{1fff}\x{2070}-\x{2fff}\x{3040}-\x{fefe}]|\.\w)`)
var askNameEnd = regexp.MustCompile(`[\w.\-\x{c0}-\x{1fff}]$`)

// askHomeless is homeless of the Settings desk (desk.js), which says what it leaves alone.
func askHomeless(value, home string) string {
	home = strings.TrimRight(home, "/")
	if len(home) < 2 {
		return value
	}
	found := regexp.MustCompile("(?i)(https?://[^\\s;,!?|'\"`()<>\\[\\]{}=&#]+|~/" + askPath + ")|(" + regexp.QuoteMeta(home) +
		"|/(?:home|media|mnt|users|mail|AccountsService/icons)/" + regexp.QuoteMeta(filepath.Base(home)) + `)(@[\w-]+(?:\.[\w-]+)*)?(/` + askPath + ")?")
	var b strings.Builder
	last := 0
	for _, m := range found.FindAllStringSubmatchIndex(value, -1) {
		if m[4] < 0 || m[8] < 0 && askLonger.MatchString(value[m[1]:]) {
			continue
		}
		b.WriteString(value[last:m[0]])
		last = m[1]
		gone, rest := value[m[4]:m[5]], ""
		if m[8] >= 0 {
			rest = value[m[8]:m[9]]
		}
		if gone == home && !askNameEnd.MatchString(value[:m[0]]) {
			b.WriteString("~" + rest)
		} else {
			b.WriteString(gone[:strings.LastIndex(gone, "/")] + "/~" + askHomeless(rest, home))
		}
	}
	return b.String() + value[last:]
}

func askTools() []mcpTool {
	// a value or a reason can be a path, and the home folder holds the account's name
	home, _ := os.UserHomeDir()
	homeless := func(value string) string { return askHomeless(value, home) }
	plain := func(value string) map[string]any {
		return map[string]any{"content": text(homeless(value)), "isError": false}
	}
	// call asks the desk and turns its "error" into a tool error
	call := func(ctx context.Context, function, arg string) (map[string]any, error) {
		answer, err := askDesk(ctx, function, arg)
		if err != nil {
			return nil, err
		}
		if said, ok := answer["error"].(string); ok {
			return nil, errors.New(homeless(said))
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
	// a weak model that finds nothing keeps searching until its question runs out of
	// calls, so the third search says what an empty hand means
	searches := 0
	enough := func(found string) map[string]any {
		if searches++; searches >= 3 {
			found += "\nStop searching now. If none of the results is what they asked for, there is no such setting: say so."
		}
		return plain(found)
	}
	change := map[string]any{"type": "object", "required": []string{"id", "value"}, "properties": map[string]any{
		"id":    prop("string", "The setting's id from settings_find."),
		"value": map[string]any{"type": []string{"string", "number", "boolean"}, "description": "The new value, as the setting's `takes` lists it."},
	}}
	plan := schema([]string{"changes"}, map[string]any{
		"changes": map[string]any{"type": "array", "items": change, "description": "At most 20."},
	})
	// some models add a title of their own: it is left unread, not refused
	delete(plan, "additionalProperties")
	tools := []mcpTool{
		{
			Name: "settings_find", Title: "Find settings",
			Description: "Find settings by words. Each hit has its id, its value now and what it takes; change false means the person sets it on its page.",
			InputSchema: schema([]string{"query"}, map[string]any{"query": prop("string", "A few English words, such as `bar second screen`.")}),
			Annotations: hints(true, false),
			answer: func(ctx context.Context, args map[string]any) (map[string]any, error) {
				query, _ := args["query"].(string)
				answer, err := call(ctx, "find", query)
				if err != nil {
					return nil, err
				}
				if hits, _ := answer["hits"].([]any); len(hits) == 0 {
					return enough("Nothing matches. Search again with other, plain English words before you say there is no such setting."), nil
				}
				return enough(compact(answer["hits"])), nil
			},
		},
		{
			Name: "settings_plan", Title: "Plan a change",
			Description: "Show the person a plan of changes. Nothing changes until they say yes. Call once, with every change.",
			InputSchema: plan,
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
				if show, ok := answer["show"].(map[string]any); ok && askSmall() {
					show["note"] = i18n.T("This model can show settings, not change them.")
				}
				result := plain("The person can now open it.")
				result["structuredContent"] = map[string]any{"show": answer["show"]}
				return result, nil
			},
		},
	}
	if askSmall() {
		tools = slices.DeleteFunc(tools, func(t mcpTool) bool { return t.Name == "settings_plan" })
	}
	return tools
}

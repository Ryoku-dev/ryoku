package agentdesktop

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeSettings stands a qs on PATH that answers each desk function
// with the given line; a function with no answer fails, as a closed window does.
func fakeSettings(t *testing.T, answers map[string]string) func() string {
	t.Helper()
	dir := t.TempDir()
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"$FAKE/calls\"\n[ -f \"$FAKE/$6\" ] || exit 1\necho ' WARN: a line qs prints first'\ncat \"$FAKE/$6\"\n"
	if err := os.WriteFile(filepath.Join(dir, "qs"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, answer := range answers {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(answer+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("FAKE", dir)
	t.Setenv("RYOKU_SHELL_DIR", "")
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return func() string {
		calls, _ := os.ReadFile(filepath.Join(dir, "calls"))
		return string(calls)
	}
}

func ask(t *testing.T, stdin string, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := runAsk(args, strings.NewReader(stdin), &out)
	return out.String(), err
}

func TestAskSettingsVerbs(t *testing.T) {
	calls := fakeSettings(t, map[string]string{
		"context": `{"where":"Bar","about":"","data":{"page":"bar","screens":[]}}`,
		"apply":   `{"job":"j_1"}`,
		"job":     `{"ok":true,"said":"Bar on DELL changed","undo":"r_1"}`,
		"undo":    `{"ok":true,"said":"Put back","undo":""}`,
		"drop":    `{"ok":true}`,
		"open":    `{"ok":true}`,
	})
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"context"}, `"where":"Bar"`},
		{[]string{"apply", "p_1"}, `"undo":"r_1"`},
		{[]string{"undo", "r_1"}, `"said":"Put back"`},
		{[]string{"drop", "p_1"}, ""},
		{[]string{"open", "bar/show-bar-DP-2"}, ""},
	} {
		out, err := ask(t, "", c.args...)
		if err != nil || !strings.Contains(out, c.want) {
			t.Errorf("%v = %q, %v", c.args, out, err)
		}
	}
	for _, want := range []string{"-c hub ipc call ask apply -- p_1", "ipc call ask job -- j_1", "ipc call ask undo -- r_1", "ipc call ask open -- bar/show-bar-DP-2"} {
		if !strings.Contains(calls(), want) {
			t.Errorf("no call %q in %q", want, calls())
		}
	}
	for _, bad := range [][]string{nil, {"apply"}, {"context", "x"}, {"delete", "x"}} {
		if _, err := ask(t, "", bad...); err == nil {
			t.Errorf("%v was taken", bad)
		}
	}
}

func TestAskSettingsStaleAndGone(t *testing.T) {
	for _, code := range []string{"stale", "gone"} {
		fakeSettings(t, map[string]string{"apply": `{"ok":false,"code":"` + code + `","said":"Nothing was changed.","undo":""}`})
		out, err := ask(t, "", "apply", "p_1")
		if err == nil || !strings.Contains(out, `"code":"`+code+`"`) {
			t.Errorf("%s: %q, %v", code, out, err)
		}
	}
}

func TestAskSettingsNotOpen(t *testing.T) {
	fakeSettings(t, nil)
	if out, err := ask(t, "", "context"); err == nil || out != "" {
		t.Errorf("context: %q, %v", out, err)
	}
	out, err := ask(t, "", "apply", "p_1")
	if err == nil || !strings.Contains(out, "Open Settings first.") || !strings.Contains(out, `"ok":false`) {
		t.Errorf("apply: %q, %v", out, err)
	}
	if _, err := ask(t, "", "drop", "p_1"); err != nil {
		t.Errorf("drop: %v", err)
	}
}

// a transport error is never "gone", and silence after a change was sent says
// the change may have landed
func TestAskSettingsUnanswered(t *testing.T) {
	defer func(was time.Duration) { askTimeout = was }(askTimeout)
	askTimeout = 500 * time.Millisecond
	for name, answers := range map[string]map[string]string{
		"window closed after the send":  {"apply": `{"job":"j_1"}`},
		"still waiting at the deadline": {"apply": `{"job":"j_1"}`, "job": `{"wait":true}`},
	} {
		fakeSettings(t, answers)
		out, err := ask(t, "", "apply", "p_1")
		if err == nil || !strings.Contains(out, `"code":"failed"`) || !strings.Contains(out, "may have been changed") {
			t.Errorf("%s: %q, %v", name, out, err)
		}
	}
	fakeSettings(t, nil)
	if out, _ := ask(t, "", "undo", "r_1"); !strings.Contains(out, `"code":"failed"`) || strings.Contains(out, "may have been") {
		t.Errorf("not open: %q", out)
	}
}

func TestAskSettingsFromACheckout(t *testing.T) {
	calls := fakeSettings(t, map[string]string{"context": `{"where":"Bar"}`})
	t.Setenv("RYOKU_SHELL_DIR", "/src/ryoku/shell")
	if _, err := ask(t, "", "context"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(calls(), "-p /src/ryoku/hub/quickshell ipc call ask context") {
		t.Errorf("calls = %q", calls())
	}
}

// tools runs one MCP session and returns each reply's result by id.
func tools(t *testing.T, requests ...string) map[float64]map[string]any {
	t.Helper()
	out, err := ask(t, strings.Join(requests, "\n")+"\n", "mcp")
	if err != nil {
		t.Fatal(err)
	}
	replies := map[float64]map[string]any{}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		var reply struct {
			ID     float64        `json:"id"`
			Result map[string]any `json:"result"`
		}
		if err := json.Unmarshal([]byte(line), &reply); err != nil {
			t.Fatal(err, line)
		}
		replies[reply.ID] = reply.Result
	}
	return replies
}

func TestAskSettingsTools(t *testing.T) {
	calls := fakeSettings(t, map[string]string{
		"find": `{"hits":[{"id":"bar/show-bar-DP-2","label":"Bar on DELL","change":true,"now":"On"}]}`,
		"plan": `{"plan":{"id":"p_1","title":"Hide the bar","yes":"Change","rows":[],"total":1,"note":"","drawn":false}}`,
		"card": `{"error":"There is no setting ` + "`x`" + `. Search again with settings_find."}`,
	})
	t.Setenv("RYOKU_ASK_CONTEXT", `{"where":"Bar","data":{"screens":[{"n":1,"name":"eDP-1","width":1920,"height":1200,"builtin":true},{"n":2,"name":"DP-2","model":"DELL","width":1920,"height":1080,"x":1920}]}}`)
	got := tools(t,
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"settings_find","arguments":{"query":"bar"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"settings_plan","arguments":{"title":"Hide the bar","changes":[{"id":"bar/show-bar-DP-2","value":"off"}]}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"settings_show","arguments":{"id":"x"}}}`,
	)
	instructions, _ := got[1]["instructions"].(string)
	for _, want := range []string{"Open page: Bar", "2. DP-2, DELL, 1920x1080 at 1920,0", "1. eDP-1, built-in", "Never say a change was made"} {
		if !strings.Contains(instructions, want) {
			t.Errorf("instructions lack %q: %s", want, instructions)
		}
	}
	list, _ := got[2]["tools"].([]any)
	if len(list) != 3 {
		t.Fatalf("tools = %v", list)
	}
	for _, entry := range list {
		tool := entry.(map[string]any)
		if tool["annotations"].(map[string]any)["readOnlyHint"] != true || !strings.HasPrefix(tool["name"].(string), "settings_") {
			t.Errorf("tool = %v", tool)
		}
	}
	found, _ := json.Marshal(got[3])
	if !strings.Contains(string(found), "bar/show-bar-DP-2") || got[3]["isError"] != false {
		t.Errorf("find = %s", found)
	}
	plan, _ := got[4]["structuredContent"].(map[string]any)["plan"].(map[string]any)
	if plan["id"] != "p_1" || got[4]["isError"] != false {
		t.Errorf("plan = %v", got[4])
	}
	if got[5]["isError"] != true {
		t.Errorf("show = %v", got[5])
	}
	if !strings.Contains(calls(), `ipc call ask plan -- {"changes":[{"id":"bar/show-bar-DP-2","value":"off"}],"title":"Hide the bar"}`) {
		t.Errorf("calls = %q", calls())
	}
}

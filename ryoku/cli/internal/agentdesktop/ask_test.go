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
	// never the real one: it would open Settings on the desktop of whoever runs the tests
	if err := os.WriteFile(filepath.Join(dir, "ryoku-shell"), []byte("#!/bin/sh\nexit 1\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_STATE_HOME", t.TempDir())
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
		"job":     `{"ok":true,"said":"Bar on DELL changed"}`,
		"drop":    `{"ok":true}`,
		"open":    `{"ok":true}`,
	})
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"context"}, `"where":"Bar"`},
		{[]string{"apply", "p_1"}, `"undo":""`},
		{[]string{"drop", "p_1"}, ""},
		{[]string{"open", "bar/show-bar-DP-2"}, ""},
	} {
		out, err := ask(t, "", c.args...)
		if err != nil || !strings.Contains(out, c.want) {
			t.Errorf("%v = %q, %v", c.args, out, err)
		}
	}
	for _, want := range []string{"-c hub ipc call ask apply -- p_1", "ipc call ask job -- j_1", "ipc call ask open -- bar/show-bar-DP-2"} {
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
	defer func(was time.Duration) { askWriteTimeout = was }(askWriteTimeout)
	askWriteTimeout = 500 * time.Millisecond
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
		// a title a model adds to its plan is left unread, not refused
		if _, strict := tool["inputSchema"].(map[string]any)["additionalProperties"]; strict == (tool["name"] == "settings_plan") {
			t.Errorf("schema = %v", tool)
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

// Put back has to work after Settings was closed, and more than once if it fails
func TestAskPutBackOutlivesSettings(t *testing.T) {
	calls := fakeSettings(t, map[string]string{
		"apply": `{"ok":true,"said":"Show the dock is now On.","back":{"at":1,"page":"dock","parts":[{"id":"dock/dock-show"}]}}`,
	})
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	out, err := ask(t, "", "apply", "p_1")
	var done struct{ Undo string }
	if err != nil || json.Unmarshal([]byte(out), &done) != nil || !strings.HasPrefix(done.Undo, "r_") || strings.Contains(out, "back") {
		t.Fatalf("%s %v", out, err)
	}
	if info, err := os.Stat(filepath.Join(state, "ryoku", "ask-undo", done.Undo)); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("%v %v", info, err)
	}

	// what a put back would do now is asked of the window, and changes nothing
	fake := os.Getenv("FAKE")
	for desk, want := range map[string]string{
		`{"rows":[{"label":"Dock","from":"On","to":"Off"}],"note":"","warn":false}`: `"state":"done","way":{"note":"","rows":[{`,
		`{"rows":[],"note":"","warn":false}`:                                        `"state":"back"`,
		`{"rows":[],"note":"Changed again since.","warn":false}`:                    `"state":"done"`,
		`{"ok":false,"code":"failed","said":"Not there right now."}`:                "",
	} {
		if err := os.WriteFile(filepath.Join(fake, "way"), []byte(desk), 0o600); err != nil {
			t.Fatal(err)
		}
		if out, err = ask(t, "", "show", done.Undo); (err == nil) != (want != "") || !strings.Contains(out, want) {
			t.Fatalf("show: %s %v", out, err)
		}
	}

	// closed, and it does not open: the receipt is still good
	if out, err = ask(t, "", "undo", done.Undo); err == nil || !strings.Contains(out, `"undo":"`+done.Undo+`"`) {
		t.Fatalf("%s %v", out, err)
	}

	// closed, and opening it brings the desk up on the page of the change
	opener := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"$FAKE/opened\"\nprintf '{\"where\":\"Dock\"}\\n' > \"$FAKE/context\"\nprintf '{\"ok\":true,\"said\":\"Put back\"}\\n' > \"$FAKE/undo\"\n"
	if err := os.WriteFile(filepath.Join(fake, "ryoku-shell"), []byte(opener), 0o700); err != nil {
		t.Fatal(err)
	}
	if out, err = ask(t, "", "undo", done.Undo); err != nil || !strings.Contains(out, `"said":"Put back"`) {
		t.Fatalf("%s %v", out, err)
	}
	if opened, _ := os.ReadFile(filepath.Join(fake, "opened")); string(opened) != "hub open dock\n" {
		t.Errorf("opened %q", opened)
	}
	if !strings.Contains(calls(), `ask undo -- {"at":1,"page":"dock","parts":[{"id":"dock/dock-show"}]}`) {
		t.Errorf("the desk was asked %s", calls())
	}
	if out, _ = ask(t, "", "undo", done.Undo); !strings.Contains(out, `"code":"gone"`) {
		t.Errorf("used twice: %s", out)
	}
	if out, _ = ask(t, "", "undo", "../../secret"); !strings.Contains(out, `"code":"gone"`) {
		t.Errorf("a path was taken: %s", out)
	}
}

func TestAskNamesNoAccountToTheModel(t *testing.T) {
	t.Setenv("HOME", "/home/marta")
	fakeSettings(t, map[string]string{
		"find": `{"hits":[{"id":"a/b","now":"/home/marta/Videos","was":"/run/media/marta/disk"}]}`,
		"plan": `{"error":"open /home/marta/.config/x: permission denied"}`,
	})
	out, err := ask(t, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}
{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"settings_find","arguments":{"query":"videos"}}}
{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"settings_plan","arguments":{"title":"t","changes":[]}}}
`, "mcp")
	if err != nil || strings.Contains(out, "marta") || !strings.Contains(out, "~/Videos") || !strings.Contains(out, "~/.config/x") {
		t.Errorf("%s %v", out, err)
	}
}

func TestAskStopsAnEndlessSearch(t *testing.T) {
	fakeSettings(t, map[string]string{"find": `{"hits":[{"id":"a/b"}]}`, "context": `{"where":"Home","data":{"screens":[]}}`})
	in := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}` + "\n"
	for i := range 3 {
		in += `{"jsonrpc":"2.0","id":` + string(rune('2'+i)) + `,"method":"tools/call","params":{"name":"settings_find","arguments":{"query":"fps"}}}` + "\n"
	}
	out, err := ask(t, in, "mcp")
	if err != nil || strings.Count(out, "Stop searching now") != 1 {
		t.Errorf("%s %v", out, err)
	}
}

func TestAskGivesASmallModelNoPlan(t *testing.T) {
	fakeSettings(t, map[string]string{"context": `{"where":"Bar","data":{}}`})
	t.Setenv("RYOKU_ASK_SMALL", "1")
	got := tools(t,
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
	)
	// not the whole map: Go 1.23, which CI runs, has no JSON for float64 keys
	all, err := json.Marshal([]any{got[1], got[2]})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(all), "settings_plan") || !strings.Contains(string(all), "settings_show") {
		t.Errorf("a small model was offered a plan: %s", all)
	}
}

func TestAskSaysASmallModelOnlyShows(t *testing.T) {
	const said = "This model can show settings, not change them."
	in := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"settings_show","arguments":{"id":"x"}}}`
	for small, want := range map[string]int{"1": 1, "": 0} {
		fakeSettings(t, map[string]string{"card": `{"show":{"title":"Bar","items":[{"label":"Bar","detail":"","target":"bar"}]}}`})
		t.Setenv("RYOKU_ASK_SMALL", small)
		if out, err := ask(t, in, "mcp"); err != nil || !strings.Contains(out, `"target":"bar"`) || strings.Count(out, said) != want {
			t.Errorf("small %q: %s %v", small, out, err)
		}
	}
}

// the same list is in desk.test.mjs
func TestAskHomeless(t *testing.T) {
	for said, clean := range map[string]string{
		"mount /run/media/marta: busy":                                "mount /run/media/~: busy",
		"/run/media/marta":                                            "/run/media/~",
		"It is at /run/media/marta.":                                  "It is at /run/media/~.",
		"open '/mnt/marta' (/media/marta/marta)":                      "open '/mnt/~' (/media/~/marta)",
		"/run/media/martas/x /run/media/marta-2 /run/media/marta.old": "/run/media/martas/x /run/media/marta-2 /run/media/marta.old",
		"marta 1/2":                                                           "marta 1/2",
		"/home/marta/a /home/marta":                                           "~/a ~",
		"~/marta/x ~/Backup/marta ~/media/marta":                              "~/marta/x ~/Backup/marta ~/media/marta",
		"/home/marta/media/marta/x":                                           "~/media/marta/x",
		"https://example.org/home/marta/page":                                 "https://example.org/home/marta/page",
		"https://example.org/?f=/home/marta/x":                                "https://example.org/?f=~/x",
		"file:///home/marta/a":                                                "file://~/a",
		"/usr/share/marta a/marta":                                            "/usr/share/marta a/marta",
		"/home/marta2/x /home/martaé /home/marta.old":                         "/home/marta2/x /home/martaé /home/marta.old",
		"/media/marta@pc /media/marta@pc.lan/x":                               "/media/~ /media/~/x",
		"/run/media/Marta/x /HOME/MARTA/x":                                    "/run/media/~/x /HOME/~/x",
		"/home/marta=1 /home/marta%20 /home/marta# /home/marta* /home/marta&": "~=1 ~%20 ~# ~* ~&",
		"PATH=/home/marta/bin:/home/marta/b…":                                 "PATH=~/bin:~/b…",
		"/home/marta…":                                                        "~…",
		"/.snapshots/3/snapshot/home/marta/x":                                 "/.snapshots/3/snapshot/home/~/x",
		"/run/media/marta/STICK/home/marta/x":                                 "/run/media/~/STICK/home/~/x",
		"/var/home/marta":                                                     "/var/home/~",
	} {
		if got := askHomeless(said, "/home/marta"); got != clean {
			t.Errorf("%q became %q, want %q", said, got, clean)
		}
	}
}

package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// act pins the dialect this Umbriel build accepts: {"cmd":"action",
// "action":<name>} with the action's own fields. 0.1.0 answers the older
// {"cmd":"msg"} envelope with "unknown command: msg", and a wrong action name
// fails silently on a live compositor, so these requests matter.
func TestActTypedRequest(t *testing.T) {
	cases := []struct {
		name   string
		argv   []string
		action string
		fields map[string]any
	}{
		{"focus", []string{"window.focus", "abc"}, "window-focus", map[string]any{"window": "abc"}},
		{"close", []string{"window.close", "abc"}, "window-close", map[string]any{"window": "abc"}},
		{"overview", []string{"overview.toggle"}, "overview-toggle", nil},
		{"output on", []string{"output.enable", "eDP-1", "on"}, "output-enable", map[string]any{"output": "eDP-1"}},
		{"output off", []string{"output.enable", "eDP-1", "off"}, "output-disable", map[string]any{"output": "eDP-1"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got map[string]any
			old := request
			request = func(req any) (json.RawMessage, error) {
				b, err := json.Marshal(req)
				if err != nil {
					t.Fatal(err)
				}
				if err := json.Unmarshal(b, &got); err != nil {
					t.Fatal(err)
				}
				return json.RawMessage(`null`), nil
			}
			defer func() { request = old }()

			if err := runAct(tc.argv); err != nil {
				t.Fatal(err)
			}
			if want := wantAction(tc.action, tc.fields); !reflect.DeepEqual(got, want) {
				t.Fatalf("request = %v, want %v", got, want)
			}
		})
	}
}

func TestTouchpadRestoreAtLoginKeepsTheSavedState(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := touchpadAction([]string{"restore", "login"}); err != nil {
		t.Fatalf("restore login: %v", err)
	}
	if err := touchpadAction([]string{"restore", "sideways"}); err == nil {
		t.Fatal("restore accepted an unknown state")
	}
}

// stubIPC answers queries from a table and records every action request, so the
// fields an action carries can be asserted rather than a packed string.
func stubIPC(t *testing.T, replies map[string]string) *[]map[string]any {
	t.Helper()
	var sent []map[string]any
	old := request
	request = func(req any) (json.RawMessage, error) {
		body, err := json.Marshal(req)
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		if err := json.Unmarshal(body, &m); err != nil {
			t.Fatal(err)
		}
		cmd, _ := m["cmd"].(string)
		if cmd == "action" {
			sent = append(sent, m)
			return json.RawMessage(`null`), nil
		}
		reply, ok := replies[cmd]
		if !ok {
			t.Fatalf("unexpected query %q", cmd)
		}
		return json.RawMessage(reply), nil
	}
	t.Cleanup(func() { request = old })
	return &sent
}

// wantAction is the request an action sends: the typed envelope and its fields.
func wantAction(name string, fields map[string]any) map[string]any {
	req := map[string]any{"cmd": "action", "action": name}
	for k, v := range fields {
		req[k] = v
	}
	return req
}

// ryoku-summon always prefixes its selector, so a provider that compared the
// whole string against window titles would never match and the keybind would
// silently fall through to launching a second instance.
func TestSummonHonoursPrefixedSelectors(t *testing.T) {
	const windows = `[{"id":"1","app_id":"dev.ryoku.ryoport","title":"Ryoport"},
		{"id":"2","app_id":"other","title":"Notes","active":true}]`
	cases := []struct {
		selector string
		window   string
	}{
		{"app-id:dev.ryoku.ryoport", "1"},
		{"title:Ryoport", "1"},
		{"Ryoport", "1"},
		{"app-id:other", "2"},
	}
	for _, tc := range cases {
		t.Run(tc.selector, func(t *testing.T) {
			sent := stubIPC(t, map[string]string{
				"windows":    windows,
				"workspaces": `[{"id":"7","name":"3","index":3,"output":"eDP-1","active":true}]`,
				"outputs":    `[{"name":"eDP-1","focused":true}]`,
			})
			if err := runAct([]string{"window.summon", tc.selector}); err != nil {
				t.Fatal(err)
			}
			want := []map[string]any{
				wantAction("window-focus", map[string]any{"window": tc.window}),
				wantAction("window-move-to-workspace", map[string]any{"workspace": float64(3), "output": "eDP-1"}),
				wantAction("window-focus", map[string]any{"window": tc.window}),
			}
			if !reflect.DeepEqual(*sent, want) {
				t.Fatalf("sent %v, want %v", *sent, want)
			}
		})
	}
}

func TestSummonRejectsAnEmptyOrUnmatchedSelector(t *testing.T) {
	stubIPC(t, map[string]string{
		"windows":    `[{"id":"1","app_id":"a","title":"T"}]`,
		"workspaces": `[{"id":"7","name":"3","index":3,"output":"eDP-1","active":true}]`,
		"outputs":    `[{"name":"eDP-1","focused":true}]`,
	})
	for _, selector := range []string{"", "app-id:", "title:", "app-id:missing"} {
		if err := runAct([]string{"window.summon", selector}); err == nil {
			t.Fatalf("selector %q was accepted", selector)
		}
	}
}

// The action name is built by concatenation, so an unknown direction would name
// an action the compositor does not have.
func TestDirectionalActionsRefuseAnUnknownDirection(t *testing.T) {
	stubIPC(t, nil)
	for _, id := range []string{"output.focusDirection", "window.focusDirection", "window.moveToOutputBy"} {
		for _, dir := range []string{"", "up-left", "left:window-close", "LEFT"} {
			if err := runAct([]string{id, dir}); err == nil {
				t.Fatalf("%s accepted direction %q", id, dir)
			}
		}
		if err := runAct([]string{id, "left"}); err != nil {
			t.Fatalf("%s left: %v", id, err)
		}
	}
}

// A state id is an opaque handle, not the workspace name Umbriel's actions
// take, so moving a window must resolve it the same way focusing one does.
func TestMoveToWorkspaceResolvesTheWorkspaceHandle(t *testing.T) {
	sent := stubIPC(t, map[string]string{
		"workspaces": `[{"id":"abc","name":"4","index":4,"output":"DP-1"}]`,
	})
	if err := runAct([]string{"window.moveToWorkspace", "win-1", "abc"}); err != nil {
		t.Fatal(err)
	}
	want := []map[string]any{
		wantAction("window-focus", map[string]any{"window": "win-1"}),
		wantAction("window-move-to-workspace", map[string]any{"workspace": float64(4), "output": "DP-1"}),
	}
	if !reflect.DeepEqual(*sent, want) {
		t.Fatalf("sent %v, want %v", *sent, want)
	}
	if err := runAct([]string{"window.moveToWorkspace", "win-1", "nope"}); err == nil {
		t.Fatal("an unknown workspace handle was accepted")
	}
}

func TestOutputCycleReportsAnEmptyOutputList(t *testing.T) {
	stubIPC(t, map[string]string{"outputs": `[]`})
	if err := runAct([]string{"output.cycle"}); err == nil {
		t.Fatal("cycling with no outputs reported success")
	}
}

func TestTouchpadStateIgnoresCommentsAndSpacing(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := touchpadAction([]string{"off"}); err != nil {
		t.Fatal(err)
	}
	if err := touchpadAction([]string{"status"}); err != nil {
		t.Fatal(err)
	}
	dir := umbrielConfigDir()
	if err := os.WriteFile(filepath.Join(dir, "touchpad.toml"),
		[]byte("# enabled = false in a comment\n[input.touchpad]\nenabled=false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	old := stdout
	stdout = bufio.NewWriter(&buf)
	if err := touchpadAction([]string{"status"}); err != nil {
		t.Fatal(err)
	}
	stdout.Flush()
	stdout = old
	if got := strings.TrimSpace(buf.String()); got != "off" {
		t.Fatalf("status = %q, want off", got)
	}
}

func TestWorkspaceLayoutSetsTheActiveWorkspace(t *testing.T) {
	replies := map[string]string{
		"workspaces": `[{"id":"abc","name":"4","index":4,"output":"DP-1","active":true},{"id":"def","name":"5","index":5,"output":"DP-1"}]`,
		"outputs":    `[{"name":"DP-1","focused":true}]`,
	}
	for _, argv := range []struct {
		name string
		args []string
	}{
		{"by name", []string{"workspace.layout", "4", "dwindle"}},
		{"by id", []string{"workspace.layout", "abc", "master"}},
		{"empty names the active one", []string{"workspace.layout", "", "scrolling"}},
	} {
		t.Run(argv.name, func(t *testing.T) {
			sent := stubIPC(t, replies)
			if err := runAct(argv.args); err != nil {
				t.Fatal(err)
			}
			want := []map[string]any{
				wantAction("workspace-set-layout", map[string]any{"layout": argv.args[2]}),
			}
			if !reflect.DeepEqual(*sent, want) {
				t.Fatalf("sent %v, want %v", *sent, want)
			}
		})
	}
}

func TestWorkspaceLayoutRefusesWhatUmbrielCannotHonour(t *testing.T) {
	stubIPC(t, map[string]string{
		"workspaces": `[{"id":"abc","name":"4","index":4,"output":"DP-1","active":true},{"id":"def","name":"5","index":5,"output":"DP-1"}]`,
		"outputs":    `[{"name":"DP-1","focused":true}]`,
	})
	if err := runAct([]string{"workspace.layout", "5", "dwindle"}); err == nil {
		t.Fatal("setting a non-active workspace was accepted")
	}
	if err := runAct([]string{"workspace.layout", "4", "monocle"}); err == nil {
		t.Fatal("monocle was accepted")
	}
	if err := runAct([]string{"workspace.layout", "nope", "dwindle"}); err == nil {
		t.Fatal("an unknown workspace was accepted")
	}
}

// Umbriel keeps its loaded pointer while the theme name is unchanged, so a
// recolour must pass through another name and land on the real theme.
func TestCursorReassertReloadsTheResolvedTheme(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	if err := os.MkdirAll(filepath.Join(home, "ryoku"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "ryoku", "desktop.json"), []byte(`{"desktop":{"cursor":{"theme":"DYNAMIC"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var got []string
	old := request
	t.Cleanup(func() { request = old })
	request = func(req any) (json.RawMessage, error) {
		got = append(got, req.(map[string]any)["args"].([]string)[1])
		return nil, nil
	}
	if err := runAct([]string{"cursor.reassert"}); err != nil {
		t.Fatal(err)
	}
	if want := []string{`""`, `"Bibata-Material-Ryoku"`}; !reflect.DeepEqual(got, want) {
		t.Fatalf("themes = %q, want %q", got, want)
	}
}

// window-toggle-fullscreen takes no selector: Umbriel 1.1.0 rejects a window
// field with "unknown field", so window.fullscreen failed on every call. It
// acts on the focused output, which window-focus leaves alone, so a window on
// another display took the toggle meant for it. The window's workspace is
// switched to, the window focused, then the bare toggle is sent.
func TestFullscreenFocusesThenTogglesBare(t *testing.T) {
	sent := stubIPC(t, map[string]string{
		"windows":    `[{"id":"mine","workspace":"ws-1","active":true},{"id":"abc","workspace":"ws-4"}]`,
		"workspaces": `[{"id":"ws-1","index":1,"output":"eDP-1","active":true},{"id":"ws-4","index":1,"output":"DP-2","active":true}]`,
	})
	if err := runAct([]string{"window.fullscreen", "abc"}); err != nil {
		t.Fatal(err)
	}
	want := []map[string]any{
		wantAction("workspace-switch", map[string]any{"workspace": float64(1), "output": "DP-2"}),
		wantAction("window-focus", map[string]any{"window": "abc"}),
		wantAction("window-toggle-fullscreen", nil),
	}
	if !reflect.DeepEqual(*sent, want) {
		t.Fatalf("sent %v, want %v", *sent, want)
	}
}

func TestSetFloatingTogglesOnlyOnAChange(t *testing.T) {
	const windows = `[{"id":"1","floating":true},{"id":"2","floating":false}]`
	cases := []struct {
		argv []string
		want []map[string]any
	}{
		{[]string{"window.setFloating", "1", "on"}, nil},
		{[]string{"window.setFloating", "2", "off"}, nil},
		{[]string{"window.setFloating", "1", "off"}, []map[string]any{wantAction("window-toggle-floating", map[string]any{"window": "1"})}},
		{[]string{"window.setFloating", "2", "on"}, []map[string]any{wantAction("window-toggle-floating", map[string]any{"window": "2"})}},
	}
	for _, tc := range cases {
		sent := stubIPC(t, map[string]string{"windows": windows})
		if err := runAct(tc.argv); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(*sent, tc.want) {
			t.Fatalf("%v sent %v, want %v", tc.argv, *sent, tc.want)
		}
	}
	stubIPC(t, map[string]string{"windows": windows})
	if err := runAct([]string{"window.setFloating", "1", "maybe"}); err == nil {
		t.Fatal("setFloating accepted a state that is not on or off")
	}
	if err := runAct([]string{"window.setFloating", "9", "on"}); err == nil {
		t.Fatal("setFloating accepted an unknown window")
	}
}

// The silent move acts on the focused window only, so the provider focuses the
// target for it and must hand the user's focus back: the window they were in,
// or their workspace when it held none.
func TestMoveToWorkspaceQuietPutsFocusBack(t *testing.T) {
	const workspaces = `[{"id":"ws-1","index":1,"output":"eDP-1","active":true},{"id":"ws-2","index":2,"output":"eDP-1"}]`
	const outputs = `[{"name":"eDP-1","focused":true}]`
	cases := []struct {
		name    string
		windows string
		restore map[string]any
	}{
		{"other window focused", `[{"id":"a","active":true,"focused":true},{"id":"b"}]`,
			wantAction("window-focus", map[string]any{"window": "a"})},
		// "focused" is each workspace's remembered window; refocusing one on
		// another workspace or output would take the user there.
		{"another workspace remembers its own", `[{"id":"a","active":true,"focused":true},{"id":"b"},{"id":"c","focused":true}]`,
			wantAction("window-focus", map[string]any{"window": "a"})},
		{"target focused", `[{"id":"b","active":true}]`,
			wantAction("workspace-switch", map[string]any{"workspace": float64(1), "output": "eDP-1"})},
		{"nothing focused", `[{"id":"a","focused":true},{"id":"b"}]`,
			wantAction("workspace-switch", map[string]any{"workspace": float64(1), "output": "eDP-1"})},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sent := stubIPC(t, map[string]string{"windows": tc.windows, "workspaces": workspaces, "outputs": outputs})
			if err := runAct([]string{"window.moveToWorkspaceQuiet", "b", "ws-2"}); err != nil {
				t.Fatal(err)
			}
			want := []map[string]any{
				wantAction("window-focus", map[string]any{"window": "b"}),
				wantAction("window-move-to-workspace-silent", map[string]any{"workspace": float64(2), "output": "eDP-1"}),
				tc.restore,
			}
			if !reflect.DeepEqual(*sent, want) {
				t.Fatalf("sent %v, want %v", *sent, want)
			}
		})
	}
	stubIPC(t, map[string]string{"windows": `[]`, "workspaces": workspaces, "outputs": outputs})
	if err := runAct([]string{"window.moveToWorkspaceQuiet", "b", "ws-2"}); err == nil {
		t.Fatal("quiet move accepted an unknown window")
	}
}

func TestAppFocusPrefersTheFocusedMatch(t *testing.T) {
	sent := stubIPC(t, map[string]string{"windows": `[{"id":"1","app_id":"Kitty"},{"id":"2","app_id":"kitty","active":true},{"id":"3","app_id":"foot"}]`})
	if err := runAct([]string{"app.focus", "kitty"}); err != nil {
		t.Fatal(err)
	}
	if want := []map[string]any{wantAction("window-focus", map[string]any{"window": "2"})}; !reflect.DeepEqual(*sent, want) {
		t.Fatalf("sent %v, want %v", *sent, want)
	}
	stubIPC(t, map[string]string{"windows": `[]`})
	if err := runAct([]string{"app.focus", "kitty"}); err == nil {
		t.Fatal("app.focus succeeded with no matching window")
	}
}

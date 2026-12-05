package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// act pins the exact dialect this Umbriel build accepts: {"cmd":"msg",
// "arg":"action:args"}, not the typed action request from newer docs. A wrong
// action name fails silently on a live compositor, so these strings matter.
func TestActMsgDialect(t *testing.T) {
	cases := []struct {
		name string
		argv []string
		want string
	}{
		{"focus", []string{"window.focus", "abc"}, "window-focus:abc"},
		{"close", []string{"window.close", "abc"}, "window-close:abc"},
		{"overview", []string{"overview.toggle"}, "overview-toggle"},
		{"output on", []string{"output.enable", "eDP-1", "on"}, "output-enable:eDP-1"},
		{"output off", []string{"output.enable", "eDP-1", "off"}, "output-disable:eDP-1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got string
			old := request
			request = func(req any) (json.RawMessage, error) {
				b, err := json.Marshal(req)
				if err != nil {
					t.Fatal(err)
				}
				var m map[string]any
				if err := json.Unmarshal(b, &m); err != nil {
					t.Fatal(err)
				}
				if m["cmd"] != "msg" {
					t.Fatalf("cmd = %v, want msg", m["cmd"])
				}
				got, _ = m["arg"].(string)
				return json.RawMessage(`null`), nil
			}
			defer func() { request = old }()

			if err := runAct(tc.argv); err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Fatalf("arg = %q, want %q", got, tc.want)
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

// stubIPC answers queries from a table and records every msg the provider sent,
// so an action's whole conversation with the compositor can be asserted.
func stubIPC(t *testing.T, replies map[string]string) *[]string {
	t.Helper()
	var sent []string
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
		if cmd, _ := m["cmd"].(string); cmd == "msg" {
			arg, _ := m["arg"].(string)
			sent = append(sent, arg)
			return json.RawMessage(`null`), nil
		}
		cmd, _ := m["cmd"].(string)
		reply, ok := replies[cmd]
		if !ok {
			t.Fatalf("unexpected query %q", cmd)
		}
		return json.RawMessage(reply), nil
	}
	t.Cleanup(func() { request = old })
	return &sent
}

// ryoku-summon always prefixes its selector, so a provider that compared the
// whole string against window titles would never match and the keybind would
// silently fall through to launching a second instance.
func TestSummonHonoursPrefixedSelectors(t *testing.T) {
	const windows = `[{"id":"1","app_id":"dev.ryoku.ryoport","title":"Ryoport"},
		{"id":"2","app_id":"other","title":"Notes","focused":true}]`
	cases := []struct {
		selector string
		want     string
	}{
		{"app-id:dev.ryoku.ryoport", "window-focus:1"},
		{"title:Ryoport", "window-focus:1"},
		{"Ryoport", "window-focus:1"},
		{"app-id:other", "window-focus:2"},
	}
	for _, tc := range cases {
		t.Run(tc.selector, func(t *testing.T) {
			sent := stubIPC(t, map[string]string{
				"windows":    windows,
				"workspaces": `[{"id":"7","name":"3","output":"eDP-1","active":true}]`,
				"outputs":    `[{"name":"eDP-1","focused":true}]`,
			})
			if err := runAct([]string{"window.summon", tc.selector}); err != nil {
				t.Fatal(err)
			}
			want := []string{tc.want, "window-move-to-workspace:3/eDP-1", tc.want}
			if len(*sent) != len(want) {
				t.Fatalf("sent %v, want %v", *sent, want)
			}
			for i := range want {
				if (*sent)[i] != want[i] {
					t.Fatalf("sent %v, want %v", *sent, want)
				}
			}
		})
	}
}

func TestSummonRejectsAnEmptyOrUnmatchedSelector(t *testing.T) {
	stubIPC(t, map[string]string{
		"windows":    `[{"id":"1","app_id":"a","title":"T"}]`,
		"workspaces": `[{"id":"7","name":"3","output":"eDP-1","active":true}]`,
		"outputs":    `[{"name":"eDP-1","focused":true}]`,
	})
	for _, selector := range []string{"", "app-id:", "title:", "app-id:missing"} {
		if err := runAct([]string{"window.summon", selector}); err == nil {
			t.Fatalf("selector %q was accepted", selector)
		}
	}
}

// The action name is built by concatenation, so an unknown direction would send
// a msg the compositor ignores and a colon would inject an argument into it.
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
		"workspaces": `[{"id":"abc","name":"4","output":"DP-1"}]`,
	})
	if err := runAct([]string{"window.moveToWorkspace", "win-1", "abc"}); err != nil {
		t.Fatal(err)
	}
	want := []string{"window-focus:win-1", "window-move-to-workspace:4/DP-1"}
	for i := range want {
		if (*sent)[i] != want[i] {
			t.Fatalf("sent %v, want %v", *sent, want)
		}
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

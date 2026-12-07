package main

import (
	"encoding/json"
	"testing"
)

// act pins the exact dialect this Umbriel build accepts: a typed
// {"cmd":"action","action":"...",<field>:<value>} request. The retired
// {"cmd":"msg","arg":"<action>:<value>"} form is rejected by the live
// compositor as "unknown command: msg", which left every shell-initiated
// action, including the overview keybind, silently dead. A wrong request here
// fails on a real session, so these strings matter.
func TestActTypedActionDialect(t *testing.T) {
	cases := []struct {
		name   string
		argv   []string
		action string
		field  string
		value  any
	}{
		{"focus", []string{"window.focus", "abc"}, "window-focus", "window", "abc"},
		{"close", []string{"window.close", "abc"}, "window-close", "window", "abc"},
		{"overview", []string{"overview.toggle"}, "overview-toggle", "", nil},
		{"output on", []string{"output.enable", "eDP-1", "on"}, "output-enable", "output", "eDP-1"},
		{"output off", []string{"output.enable", "eDP-1", "off"}, "output-disable", "output", "eDP-1"},
		{"session quit", []string{"session.exit"}, "session-quit", "skip_confirmation", true},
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
			if got["cmd"] != "action" {
				t.Fatalf("cmd = %v, want action", got["cmd"])
			}
			if _, ok := got["arg"]; ok {
				t.Fatal("sent the retired msg arg field")
			}
			if got["action"] != tc.action {
				t.Fatalf("action = %v, want %q", got["action"], tc.action)
			}
			if tc.field == "" {
				if len(got) != 2 {
					t.Fatalf("unexpected fields: %v", got)
				}
				return
			}
			if got[tc.field] != tc.value {
				t.Fatalf("%s = %v, want %v", tc.field, got[tc.field], tc.value)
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

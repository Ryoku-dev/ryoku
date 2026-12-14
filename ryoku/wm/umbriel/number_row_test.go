package main

import (
	"strings"
	"testing"

	wm "ryoku-wm"
)

func TestNumberRowFollowsTheLayout(t *testing.T) {
	body, _ := renderBinds(nil, nil, []customBind{{Keys: "SUPER + eacute", Action: "close"}}, wm.NumberRowFor("fr", ""))
	for _, want := range []string{
		`"Mod+1" = "workspace-switch --index 1"`,
		`"Mod+ampersand" = "workspace-switch --index 1"`,
		`"Mod+Alt+agrave" = { action = "window-move-to-workspace --index 10", repeat = false }`,
		`"Mod+Shift+ampersand" = { action = "window-move-to-workspace-silent --index 1", repeat = false }`,
		`"Mod+minus" = "workspace-switch --index 6"`,
		`"Mod+parenright" = "window-cycle-primary-extent-back"`,
		`"Mod+eacute" = "window-close"`,
	} {
		if strings.Count(body, want+"\n") != 1 {
			t.Errorf("want one %s", want)
		}
	}
	if strings.Count(body, `"Mod+eacute"`) != 1 {
		t.Error("a workspace took the user's own chord")
	}
}

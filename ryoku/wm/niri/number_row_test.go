package main

import (
	"strings"
	"testing"
)

func TestNumberRowFollowsTheLayout(t *testing.T) {
	s := niriStore{
		Input:    Input{KbLayout: "fr"},
		Keybinds: []Keybind{{Keys: "SUPER + eacute", Action: "close"}, {Keys: "CTRL + ALT + 3", Action: "close"}},
	}
	body, _ := genBinds(s)
	for _, want := range []string{
		"    Super+1 { focus-workspace 1; }\n",
		"    Super+ampersand { focus-workspace 1; }\n",
		"    Super+Alt+agrave { move-window-to-workspace 10; }\n",
		"    Super+Shift+ampersand { move-window-to-workspace 1 focus=false; }\n",
		"    Super+minus { focus-workspace 6; }\n",
		"    Super+parenright { switch-preset-column-width-back; }\n",
		"    Super+eacute { close-window; }\n",
		"    Ctrl+Alt+quotedbl { close-window; }\n",
	} {
		if strings.Count(body, want) != 1 {
			t.Errorf("want one %q", strings.TrimSpace(want))
		}
	}
	if strings.Count(body, "Super+eacute ") != 1 {
		t.Error("a workspace took the user's own chord")
	}
	for _, r := range bindRows(s) {
		if r.ID == "resize.shrink" && (r.LayoutChord != "SUPER + parenright" || r.Keys[1] != ")" || r.Default != "SUPER + minus") {
			t.Errorf("shrink row = %+v", r)
		}
	}
}

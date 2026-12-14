package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNumberRowFollowsTheLayout(t *testing.T) {
	o := defaultOverrides()
	o.inputSaved = true
	if us := string(renderRebinds(o)); strings.Contains(us, "ampersand") || strings.Contains(us, "SUPER + 1") {
		t.Fatalf("a QWERTY box had its digits respelled:\n%s", us)
	}
	o.Input.KbLayout = "fr"
	o.KeybindRebinds = map[string]string{"SUPER + ALT + {n}": "SUPER + CTRL + {n}"}
	o.Keybinds = []Keybind{{Keys: "SUPER + eacute", Action: "close"}, {Keys: "CTRL + ALT + 3", Action: "close"}}
	got := string(renderRebinds(o))
	for _, want := range []string{
		`["SUPER + 1"] = "SUPER + ampersand",`,
		`["SUPER + ALT + 1"] = "SUPER + CTRL + ampersand",`,
		`["SUPER + SHIFT + 0"] = "SUPER + SHIFT + agrave",`,
		`["SUPER + 6"] = "SUPER + minus",`,
		`["SUPER + minus"] = "SUPER + parenright",`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s", want)
		}
	}
	if strings.Contains(got, `"SUPER + eacute"`) {
		t.Error("a workspace took the user's own chord")
	}
	if lua := genLua(o, false); !strings.Contains(lua, `hl.bind("CTRL + ALT + quotedbl"`) {
		t.Error("a custom digit shortcut kept a symbol the layout never sends")
	}
}

// A layout set by hand lives in keyboard.lua until Settings saves one.
func TestNumberRowReadsKeyboardLua(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	if err := os.MkdirAll(hyprConfigDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	src := "--     kb_layout  = \"us,ru\"\nhl.config({\n    input = {\n        kb_layout = \"be\",\n        kb_variant = \"\",\n"
	if err := os.WriteFile(filepath.Join(hyprConfigDir(), "keyboard.lua"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := string(renderRebinds(defaultOverrides())); !strings.Contains(got, `["SUPER + 6"] = "SUPER + section",`) {
		t.Errorf("the hand-set layout was not read:\n%s", got)
	}
}

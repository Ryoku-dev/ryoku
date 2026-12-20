package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestNativeLayoutSwitchAndSettings(t *testing.T) {
	prev := niriReleaseBinds
	defer func() { niriReleaseBinds = prev }()
	for _, supported := range []bool{false, true} {
		niriReleaseBinds = func() bool { return supported }
		for _, options := range []string{"grp:alt_shift_toggle", "ctrl:nocaps,grp:alt_shift_toggle", "ctrl:nocaps"} {
			s := defaultStore()
			s.Input.KbLayout = "us,de"
			s.Input.KbVariant = ",nodeadkeys"
			s.Input.KbOptions = options
			opts, selected := splitLayoutToggle(options)
			target := options
			if selected && supported {
				target = opts
			}
			input := string(genSettings(s))
			for _, property := range []string{`layout "us,de"`, `variant ",nodeadkeys"`, "options " + kdlStr(target)} {
				if !strings.Contains(input, property) {
					t.Fatalf("missing %s in generated settings", property)
				}
			}
			binds, report := genBinds(s)
			if strings.Contains(binds, `release { switch-layout "next"; }`) != (selected && supported) {
				t.Fatalf("wrong layout bind for %q, native %v", options, supported)
			}
			warned := false
			for _, msg := range report {
				if msg.Key == "desktop.input.kbOptions" {
					warned = true
				}
			}
			if warned != (selected && !supported) {
				t.Fatalf("missing or spurious warning for %q", options)
			}
			if s.Input.KbOptions != options {
				t.Fatal("modified saved preferences")
			}
		}
	}
}

func TestNativeLayoutSwitchConflict(t *testing.T) {
	prev := niriReleaseBinds
	niriReleaseBinds = func() bool { return true }
	defer func() { niriReleaseBinds = prev }()
	for _, keys := range []string{"Alt+Shift", "Shift+Alt"} {
		s := defaultStore()
		s.Input.KbOptions = "grp:alt_shift_toggle"
		s.Keybinds = []Keybind{{Keys: keys, Action: "exec", Value: "conflict-marker", Release: true}}
		binds, report := genBinds(s)
		rows := bindRows(s)
		if !strings.Contains(binds, `Alt+Shift allow-inhibiting=false allow-when-locked=true { release { switch-layout "next"; }; }`) ||
			strings.Contains(binds, "conflict-marker") || len(report) == 0 || rows[len(rows)-1].Unhonored == "" {
			t.Fatalf("%s lost the layout switch or failed to report the conflict: %v", keys, report)
		}
	}
}

func TestReleaseProbeMatchesSessionBinary(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	socket := fmt.Sprintf("/tmp/niri.wayland-1.%d.sock", os.Getpid())
	if !sameNiriBinary(socket, self) || sameNiriBinary(socket, "/bin/sh") || sameNiriBinary("/tmp/unknown.sock", self) {
		t.Fatal("the installed parser must match the running compositor")
	}
}

package main

import (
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
		out, report := addLayoutSwitchBind("grp:alt_shift_toggle", []outBind{{chord: keys, action: "quit"}}, nil)
		if len(out) != 1 || out[0].action != "quit" || len(report) != 1 {
			t.Fatalf("%s: %v %v", keys, out, report)
		}
	}
}

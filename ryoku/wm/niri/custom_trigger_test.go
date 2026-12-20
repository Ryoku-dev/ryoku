package main

import (
	"os/exec"
	"strings"
	"testing"
)

func TestCustomTriggerPhases(t *testing.T) {
	old := niriReleaseBinds
	defer func() { niriReleaseBinds = old }()
	no := false
	s := niriStore{Keybinds: []Keybind{{Keys: "Ctrl+F12", Action: "exec", Value: "zz-cat-test", Release: true}, {Keys: "Ctrl+F11", Action: "exec", Value: "second", Repeat: &no}}}
	for _, capable := range []bool{false, true} {
		niriReleaseBinds = func() bool { return capable }
		got, report := genBinds(s)
		if strings.Contains(got, "zz-cat-test") != capable || !strings.Contains(got, "Ctrl+F11 repeat=false") {
			t.Fatalf("invalid trigger rendering, release support %v", capable)
		}
		if capable && !strings.Contains(got, `Ctrl+F12 { release { spawn-sh "zz-cat-test"; }; }`) {
			t.Fatal("expected native release")
		}
		if !capable {
			found := false
			for _, r := range report {
				if r.Key == "desktop.keybinds[0]" && strings.Contains(r.Reason, "release") {
					found = true
				}
			}
			if !found {
				t.Fatal("missing release warning")
			}
		}
	}
}

func TestCustomTriggersWithInstalledParser(t *testing.T) {
	bin, err := exec.LookPath("niri")
	if err != nil {
		t.Skip("niri unavailable")
	}
	s := niriStore{Keybinds: []Keybind{
		{Keys: "SUPER", Action: "exec", Value: "ryoku-probe-marker", Release: true},
		{Keys: "ALT + SHIFT", Action: "close", Release: true},
		{Keys: "Shift+Alt", Action: "fullscreen", Release: true},
	}}
	rendered, _ := genBinds(s)
	if niriReleaseBinds() != strings.Contains(rendered, "ryoku-probe-marker") {
		t.Fatal("custom marker presence mismatches parser support")
	}
	if niriReleaseBinds() {
		rows := bindRows(s)
		if r := rows[len(rows)-1]; r.Unhonored == "" {
			t.Fatal("duplicate missing from legend")
		}
	}
	cmd := exec.Command(bin, "validate", "-c", "/dev/stdin")
	cmd.Stdin = strings.NewReader(rendered)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generated hotkeys rejected: %v\n%s", err, out)
	}
}

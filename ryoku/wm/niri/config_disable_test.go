package main

import (
	"slices"
	"testing"
)

// A bind the user switched off must not reach the emitted config, and a family
// switched off must take all ten members with it: the per-member lookup reads
// the concrete chord, so the stored placeholder alone would match none of them.
func TestDisabledBindsAreNotEmitted(t *testing.T) {
	before := emittedChords(niriStore{})
	if len(before) == 0 {
		t.Fatal("no binds emitted from an empty store; the fixture says nothing")
	}

	after := emittedChords(niriStore{KeybindDisabled: []string{"SUPER + Q", "SUPER + {n}"}})
	for _, gone := range []string{"Super+Q", "Super+1", "Super+5", "Super+0"} {
		if slices.Contains(after, gone) {
			t.Errorf("%q survived being switched off", gone)
		}
		if !slices.Contains(before, gone) {
			t.Errorf("%q was not emitted to begin with, so the test proves nothing about it", gone)
		}
	}
	if len(after) >= len(before) {
		t.Errorf("switching binds off emitted %d chords, was %d: nothing was dropped", len(after), len(before))
	}
}

func TestDisabledBindRowCarriesNoEffectiveChord(t *testing.T) {
	s := niriStore{
		KeybindRebinds:  map[string]string{"SUPER + Q": "SUPER + X"},
		KeybindDisabled: []string{"SUPER + Q"},
	}
	for _, row := range bindRows(s) {
		if row.ID != "window.close" {
			continue
		}
		if !row.Disabled {
			t.Fatal("disabled catalogue row was not marked disabled")
		}
		if row.Chord != "" || len(row.Keys) != 0 {
			t.Fatalf("disabled catalogue row still carries chord %q and keys %v", row.Chord, row.Keys)
		}
		if row.Default != "SUPER + Q" {
			t.Fatalf("disabled catalogue row lost its stable default: %q", row.Default)
		}
		return
	}
	t.Fatal("window.close catalogue row missing")
}

// Super+, always opens Ryoku Hub: a disabled-list entry for it is ignored, and
// the row stays live and says it cannot be switched off.
func TestSettingsBindIgnoresDisable(t *testing.T) {
	s := niriStore{KeybindDisabled: []string{"SUPER + comma"}}
	out, _ := resolveBinds(s)
	found := false
	for _, o := range out {
		if o.chord == "Super+comma" {
			found = true
			if want := spawnArgs("ryoku-shell", "hub", "open"); o.action != want {
				t.Errorf("Super+comma runs %q, want %q", o.action, want)
			}
		}
	}
	if !found {
		t.Fatal("Super+comma was switched off")
	}
	for _, row := range bindRows(s) {
		if row.ID == "shell.settings" {
			if row.Disabled || !row.NoDisable || row.Chord != "SUPER + comma" {
				t.Fatalf("settings row: %+v", row)
			}
			return
		}
	}
	t.Fatal("shell.settings row missing")
}

// Super+. runs ryoku-shell subshell-settings and, like Settings, ignores a
// disabled-list entry.
func TestSubshellSettingsBindIgnoresDisable(t *testing.T) {
	s := niriStore{KeybindDisabled: []string{"SUPER + period"}}
	out, _ := resolveBinds(s)
	found := false
	for _, o := range out {
		if o.chord == "Super+period" {
			found = true
			if want := spawnArgs("ryoku-shell", "subshell-settings"); o.action != want {
				t.Errorf("Super+period runs %q, want %q", o.action, want)
			}
		}
	}
	if !found {
		t.Fatal("Super+period was switched off")
	}
	for _, row := range bindRows(s) {
		if row.ID == "shell.subshellSettings" {
			if row.Disabled || !row.NoDisable || row.Chord != "SUPER + period" || row.Unhonored != "" {
				t.Fatalf("subshell settings row: %+v", row)
			}
			return
		}
	}
	t.Fatal("shell.subshellSettings row missing")
}

// Super+Tab goes through ryoku-shell so a selected overview component opens;
// the shell falls back to niri's own overview.
func TestOverviewRoutesThroughShell(t *testing.T) {
	out, _ := resolveBinds(niriStore{})
	for _, o := range out {
		if o.chord == "Super+Tab" {
			if want := spawnArgs("ryoku-shell", "overview"); o.action != want {
				t.Errorf("Super+Tab runs %q, want %q", o.action, want)
			}
			return
		}
	}
	t.Fatal("Super+Tab not emitted")
}

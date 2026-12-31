package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// Leaving a subshell puts the person's own look back, coming back brings the
// subshell's, and what they changed by hand stays.
func TestSwitchingSubshellsIsASwitch(t *testing.T) {
	f, fake := lookFixture(t, `{"windows":{"gapsIn":2,"rounding":16},"mode":"oled","colorscheme":"demo-dusk","fonts":{"ui":"Roboto Condensed"}}`)
	apply := func(id string) {
		t.Helper()
		if err := runInternal([]string{"shells-apply", id}); err != nil {
			t.Fatal(err)
		}
	}
	look := func() []any {
		shell := f.readConfig("shell.json")
		return []any{shell["fontFamily"], getDottedConfig(shell, "theme.theme"), lookAppearance(f)["gapsIn"], lookAppearance(f)["rounding"], fake.mode}
	}
	own := look()
	theirs := []any{"Roboto Condensed", "demo-dusk", float64(2), float64(16), "dark"}

	apply("demo")
	if got := look(); !reflect.DeepEqual(got, theirs) {
		t.Fatalf("after switching to demo: %v", got)
	}
	apply("orpheus")
	if got := look(); !reflect.DeepEqual(got, own) {
		t.Fatalf("after leaving demo: %v, want %v", got, own)
	}
	apply("demo")
	// picking the named preset inside the subshell counts as the subshell's
	if err := runInternal([]string{"shells-apply", "demo", "demo-night"}); err != nil {
		t.Fatal(err)
	}
	// a font changed by hand is the person's
	if err := mutateConfigState(defaultShellConfigPath(), func(state map[string]any) bool {
		state["fontFamily"] = "Inter"
		return true
	}); err != nil {
		t.Fatal(err)
	}
	apply("orpheus")
	want := []any{"Inter", own[1], own[2], own[3], own[4]}
	if got := look(); !reflect.DeepEqual(got, want) {
		t.Fatalf("after leaving demo again: %v, want %v", got, want)
	}
	apply("demo")
	got := look()
	if got[2] != float64(9) || got[4] != "light" || got[1] != "demo-dusk" {
		t.Fatalf("coming back lost the preset picked inside: %v", got)
	}
}

// Someone already inside a subshell when the ledger arrives: with the snapshot
// their own look comes back, without it only what still holds the preset's
// values goes to Ryoku's default.
func TestSwitchLookArrivesInsideASubshell(t *testing.T) {
	for _, snapshot := range []bool{true, false} {
		f, fake := lookFixture(t, `{"windows":{"gapsIn":2,"rounding":16},"mode":"dark"}`)
		own := lookAppearance(f)["gapsIn"]
		apply := func(id string) {
			t.Helper()
			if err := runInternal([]string{"shells-apply", id}); err != nil {
				t.Fatal(err)
			}
		}
		apply("demo")
		if err := os.Remove(switchLookPath()); err != nil {
			t.Fatal(err)
		}
		if !snapshot {
			if err := os.Remove(lookRestorePath()); err != nil {
				t.Fatal(err)
			}
		}
		// picked by hand before the update
		if err := saveLookDesktop(map[string]any{"desktop.appearance.rounding": 3}); err != nil {
			t.Fatal(err)
		}
		if err := runInternal([]string{"shells-sync"}); err != nil {
			t.Fatal(err)
		}
		apply("orpheus")
		gaps, rounding := lookAppearance(f)["gapsIn"], lookAppearance(f)["rounding"]
		if rounding != float64(3) || fake.mode != "smart" && !snapshot {
			t.Fatalf("snapshot %v: rounding %v, mode %s", snapshot, rounding, fake.mode)
		}
		if snapshot && gaps != own || !snapshot && gaps != nil {
			t.Fatalf("snapshot %v: gaps %v, own %v", snapshot, gaps, own)
		}
	}
}

// The first thing after the update can be an apply, before any sync has
// recorded the subshell in use: the person's own look must survive it.
func TestSwitchLookApplyBeforeFirstSync(t *testing.T) {
	for _, first := range [][]string{{"shells-apply", "demo"}, {"look-apply", "demo", "demo-night"}} {
		f, fake := lookFixture(t, `{"windows":{"gapsIn":2},"mode":"oled","wallpaper":"data/wallpapers/night.png"}`)
		own, walls := lookAppearance(f)["gapsIn"], currentWallpapers()
		run := func(args ...string) {
			t.Helper()
			if err := runInternal(args); err != nil {
				t.Fatal(args, err)
			}
		}
		run("shells-apply", "demo")
		if err := os.Remove(switchLookPath()); err != nil {
			t.Fatal(err)
		}
		run(first...)
		run("shells-sync")
		run("shells-apply", "orpheus")
		if got := lookAppearance(f)["gapsIn"]; got != own || fake.mode != "smart" {
			t.Fatalf("%v first: gaps %v mode %s, want %v smart", first, got, fake.mode, own)
		}
		// the fake keeps the all-screens record beside the screen's own
		if got := currentWallpapers()["DP-1"]; first[0] == "shells-apply" && got != walls["DP-1"] {
			t.Fatalf("wallpaper %v, want %v", got, walls["DP-1"])
		}
	}
}

// Settings leaves first, writes the selection and the preset's settings itself,
// commits and then asks for the look: both directions of the dock switch.
func TestSwitchLookFromSettings(t *testing.T) {
	for _, firstDock := range []bool{false, true} {
		f, fake := lookFixture(t, `{"windows":{"gapsIn":2},"mode":"oled"}`)
		f.addShipped("other", defaultPresetTOML("other", ""))
		writeShellTestFile(t, filepath.Join(f.shipped, "subshells", "other", "data", "presets", "other-default.json"),
			`{"components":{},"settings":{"dock.enabled":false}}`, 0o644)
		if firstDock {
			writeShellTestFile(t, filepath.Join(f.shipped, "subshells", "demo", "data", "presets", "demo-default.json"),
				`{"components":{},"settings":{"dock.enabled":false},"system":{"windows":{"gapsIn":2},"mode":"oled"}}`, 0o644)
		}
		own := lookAppearance(f)["gapsIn"]
		run := func(args ...string) {
			t.Helper()
			if err := runInternal(args); err != nil {
				t.Fatal(args, err)
			}
		}
		dock := func() any { return getDottedConfig(f.readConfig("shell.json"), "dock.enabled") }
		run("shells-sync")
		run("shells-apply", "demo")
		run("look-leave", "other", "other-default")
		if err := mutateConfigState(defaultShellConfigPath(), func(state map[string]any) bool {
			state["subshell"], state["barStyle"] = "other", "other"
			setDottedConfig(state, "dock.enabled", false)
			return true
		}); err != nil {
			t.Fatal(err)
		}
		run("shells-sync")
		run("look-apply", "other", "other-default")
		if dock() != false || lookAppearance(f)["gapsIn"] != own || fake.mode != "smart" {
			t.Fatalf("demo off %v: in other dock %v gaps %v mode %s", firstDock, dock(), lookAppearance(f)["gapsIn"], fake.mode)
		}
		run("shells-apply", "orpheus")
		if dock() != nil {
			t.Fatalf("demo off %v: dock %v after leaving, want their own", firstDock, dock())
		}
	}
}

// Undo of a switch in Settings writes the old subshell's values and commits.
// They stay while it is back, and leaving it still returns the person's own.
func TestSwitchLookUndo(t *testing.T) {
	for _, otherDock := range []bool{true, false} {
		f, _ := lookFixture(t, `{"windows":{"gapsIn":2},"mode":"oled"}`)
		f.addShipped("other", defaultPresetTOML("other", ""))
		writeShellTestFile(t, filepath.Join(f.shipped, "subshells", "other", "data", "presets", "other-default.json"),
			fmt.Sprintf(`{"components":{},"settings":{"dock.enabled":%v}}`, otherDock), 0o644)
		writeShellTestFile(t, filepath.Join(f.shipped, "subshells", "demo", "data", "presets", "demo-default.json"),
			`{"components":{},"settings":{"dock.enabled":false},"system":{"windows":{"gapsIn":2},"mode":"oled"}}`, 0o644)
		run := func(args ...string) {
			t.Helper()
			if err := runInternal(args); err != nil {
				t.Fatal(args, err)
			}
		}
		choose := func(id string, dock bool) {
			t.Helper()
			if err := mutateConfigState(defaultShellConfigPath(), func(state map[string]any) bool {
				state["subshell"], state["barStyle"] = id, id
				setDottedConfig(state, "dock.enabled", dock)
				return true
			}); err != nil {
				t.Fatal(err)
			}
		}
		dock := func() any { return getDottedConfig(f.readConfig("shell.json"), "dock.enabled") }
		run("shells-sync")
		run("shells-apply", "demo")
		run("look-leave", "other", "other-default")
		choose("other", otherDock)
		run("shells-sync")
		run("look-apply", "other", "other-default")
		choose("demo", false) // Undo
		run("shells-sync")
		if dock() != false {
			t.Fatalf("other dock %v: dock %v after Undo, want demo's", otherDock, dock())
		}
		run("shells-apply", "orpheus")
		if dock() != nil {
			t.Fatalf("other dock %v: dock %v after leaving, want their own", otherDock, dock())
		}
	}
}

// A subshell updated while in use comes back as the update has it, not as it
// was left.
func TestSwitchLookUpdatedInUse(t *testing.T) {
	f, _ := lookFixture(t, `{"windows":{"gapsIn":2},"mode":"oled"}`)
	run := func(args ...string) {
		t.Helper()
		if err := runInternal(args); err != nil {
			t.Fatal(args, err)
		}
	}
	run("shells-sync")
	run("shells-apply", "demo")
	writeShellTestFile(t, filepath.Join(f.shipped, "subshells", "demo", "data", "presets", "demo-default.json"),
		`{"components":{},"settings":{},"system":{"windows":{"gapsIn":7},"mode":"light"}}`, 0o644)
	run("shells-apply", "orpheus")
	run("shells-apply", "demo")
	if gaps := lookAppearance(f)["gapsIn"]; gaps != float64(7) {
		t.Fatalf("gaps %v after the update, want the new preset's", gaps)
	}
}

// Settings' Undo of the same preset applied again over a changed setup puts
// the changes back, and leaving still returns the person's own.
func TestSwitchLookApplyUndo(t *testing.T) {
	f, fake := lookFixture(t, `{"windows":{"gapsIn":2},"mode":"oled"}`)
	run := func(args ...string) {
		t.Helper()
		if err := runInternal(args); err != nil {
			t.Fatal(args, err)
		}
	}
	run("shells-sync")
	run("shells-apply", "demo")
	if err := writeLookValues(map[string]json.RawMessage{"desktop.appearance.gapsIn": []byte("11"), "mode": []byte(`"light"`)}); err != nil {
		t.Fatal(err)
	}
	run("look-apply", "demo", "demo-default")
	run("look-undo")
	if gaps := lookAppearance(f)["gapsIn"]; gaps != float64(11) || fake.mode != "light" {
		t.Fatalf("after Undo gaps %v mode %s, want the changed setup", gaps, fake.mode)
	}
	run("look-apply", "demo", "demo-default")
	if err := writeLookValues(map[string]json.RawMessage{"desktop.appearance.gapsIn": []byte("13")}); err != nil {
		t.Fatal(err)
	}
	run("look-undo")
	if gaps := lookAppearance(f)["gapsIn"]; gaps != float64(13) || fake.mode != "light" {
		t.Fatalf("Undo after a change by hand: gaps %v mode %s, want 13 and light", gaps, fake.mode)
	}
	run("shells-apply", "orpheus")
	if gaps := lookAppearance(f)["gapsIn"]; gaps != float64(13) {
		t.Fatalf("after leaving gaps %v, want what was set by hand", gaps)
	}
}

// Undo of a switch brings the old subshell back as it was left, also when the
// one switched to had a kept look of its own.
func TestSwitchLookUndoBesideKept(t *testing.T) {
	f, _ := lookFixture(t, `{"windows":{"gapsIn":2},"mode":"oled"}`)
	f.addShipped("other", defaultPresetTOML("other", ""))
	writeShellTestFile(t, filepath.Join(f.shipped, "subshells", "other", "data", "presets", "other-default.json"),
		`{"components":{},"settings":{},"system":{"windows":{"gapsIn":7}}}`, 0o644)
	run := func(args ...string) {
		t.Helper()
		if err := runInternal(args); err != nil {
			t.Fatal(args, err)
		}
	}
	run("shells-sync")
	run("shells-apply", "demo")
	run("shells-apply", "demo", "demo-night")
	run("shells-apply", "other")
	run("look-leave", "demo", "demo-default")
	choose := func(id string) {
		t.Helper()
		if err := mutateConfigState(defaultShellConfigPath(), func(state map[string]any) bool {
			state["subshell"], state["barStyle"] = id, id
			return true
		}); err != nil {
			t.Fatal(err)
		}
	}
	choose("demo")
	run("shells-sync")
	run("look-apply", "demo", "demo-default")
	choose("other") // Undo
	run("shells-sync")
	if gaps := lookAppearance(f)["gapsIn"]; gaps != float64(7) {
		t.Fatalf("after Undo gaps %v, want other's 7", gaps)
	}
}

// One subshell, own dock on: a preset turns it on over a default that had it
// off; after Undo and leaving, the dock is the person's again.
func TestSwitchLookDockUndo(t *testing.T) {
	f, _ := lookFixture(t, `{}`)
	root := filepath.Join(f.shipped, "subshells", "demo", "data", "presets")
	writeShellTestFile(t, filepath.Join(root, "demo-default.json"), `{"components":{},"settings":{"dock.enabled":false}}`, 0o644)
	writeShellTestFile(t, filepath.Join(root, "demo-night.json"), `{"components":{},"settings":{"dock.enabled":true}}`, 0o644)
	run := func(args ...string) {
		t.Helper()
		if err := runInternal(args); err != nil {
			t.Fatal(args, err)
		}
	}
	dock := func(on ...bool) any {
		t.Helper()
		if len(on) > 0 {
			if err := mutateConfigState(defaultShellConfigPath(), func(state map[string]any) bool {
				setDottedConfig(state, "dock.enabled", on[0])
				return true
			}); err != nil {
				t.Fatal(err)
			}
		}
		return getDottedConfig(f.readConfig("shell.json"), "dock.enabled")
	}
	dock(true)
	run("shells-sync")
	run("shells-apply", "demo")
	dock(true) // Settings writes the preset's parts first
	run("look-apply", "demo", "demo-night")
	dock(false) // and Undo writes them back first
	run("look-undo")
	run("shells-apply", "orpheus")
	if dock() != true {
		t.Fatalf("dock %v on Ryoku's own, want it on", dock())
	}
}

// From one subshell to the next, the saved look stays the person's, also when
// the first one is removed while in use, the ledger is broken, or a switch was
// cut off before it wrote everything.
func TestSwitchLookKeepsTheirOwn(t *testing.T) {
	f, fake := lookFixture(t, `{"windows":{"gapsIn":2},"mode":"dark"}`)
	own := lookAppearance(f)["gapsIn"]
	run := func(args ...string) {
		t.Helper()
		if err := runInternal(args); err != nil {
			t.Fatal(err)
		}
	}
	back := func(what string) {
		t.Helper()
		if got := lookAppearance(f)["gapsIn"]; got != own || fake.mode != "smart" {
			t.Fatalf("%s: gaps %v mode %s, want %v smart", what, got, fake.mode, own)
		}
	}
	run("shells-apply", "demo")
	run("shells-apply", "demo")
	run("shells-apply", "orpheus")
	back("twice")

	// cut off after the ledger, before the writes finished
	preset := subshellPreset{}
	beginSwitchLook("demo", true, preset, lookPlan{desktop: map[string]any{"gapsIn": 2}})
	run("shells-sync")
	back("cut off")

	run("shells-apply", "demo")
	if err := os.RemoveAll(filepath.Join(dataHome(), "ryoku", "subshells", "demo")); err != nil {
		t.Fatal(err)
	}
	if err := mutateConfigState(defaultShellConfigPath(), func(state map[string]any) bool {
		state["subshell"] = ""
		return true
	}); err != nil {
		t.Fatal(err)
	}
	run("shells-sync")
	back("removed while in use")

	if err := atomicWrite(switchLookPath(), []byte("{half"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("shells-sync")
	run("shells-apply", "orpheus")
	back("broken ledger")
}

// Settings' preset page writes the selection itself and only commits.
func TestCommittingAnotherSubshellLeavesTheLast(t *testing.T) {
	f, fake := lookFixture(t, `{"windows":{"gapsIn":2},"mode":"dark"}`)
	if err := runInternal([]string{"shells-apply", "demo"}); err != nil {
		t.Fatal(err)
	}
	if err := mutateConfigState(defaultShellConfigPath(), func(state map[string]any) bool {
		state["subshell"] = "orpheus"
		return true
	}); err != nil {
		t.Fatal(err)
	}
	if err := runInternal([]string{"shells-sync"}); err != nil {
		t.Fatal(err)
	}
	if lookAppearance(f)["gapsIn"] != float64(5) || fake.mode != "smart" || lookRestoreExists() {
		t.Fatalf("gaps %v, mode %s, snapshot %v", lookAppearance(f)["gapsIn"], fake.mode, lookRestoreExists())
	}
}

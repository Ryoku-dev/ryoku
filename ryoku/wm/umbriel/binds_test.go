package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	wm "ryoku-wm"
)

func legendRows(t *testing.T, store string) map[string]wm.BindRow {
	t.Helper()
	path := filepath.Join(t.TempDir(), "store.json")
	if err := os.WriteFile(path, []byte(store), 0o644); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	old := stdout
	stdout = bufio.NewWriter(&buf)
	defer func() { stdout = old }()
	if err := runBinds([]string{path}); err != nil {
		t.Fatal(err)
	}
	stdout.Flush()
	var rows []wm.BindRow
	if err := json.Unmarshal(buf.Bytes(), &rows); err != nil {
		t.Fatal(err)
	}
	out := map[string]wm.BindRow{}
	for _, r := range rows {
		out[r.ID] = r
	}
	return out
}

func TestLegendShowsWhatTheCompositorBinds(t *testing.T) {
	rows := legendRows(t, `{}`)
	if r := rows["workspace.focus"]; r.Disabled || r.Unhonored != "" || r.Chord != "SUPER + {n}" {
		t.Fatalf("workspace family with no rebinds: %+v", r)
	}
	if r := rows["mouse.move"]; r.Disabled || r.Unhonored == "" {
		t.Fatalf("a chord Umbriel has no bind for must say so: %+v", r)
	}

	rows = legendRows(t, `{"desktop": {
		"keybindRebinds": {"SUPER + Q": "SUPER + F", "SUPER + {n}": "CTRL + {n}"},
		"keybindDisabled": ["SUPER + F"]}}`)
	if r := rows["window.close"]; r.Chord != "SUPER + F" || r.Unhonored != "" {
		t.Fatalf("a rebind onto a switched-off chord claims it, as on niri: %+v", r)
	}
	if r := rows["window.fullscreen"]; !r.Disabled {
		t.Fatalf("a disabled chord must read disabled: %+v", r)
	}
	if r := rows["workspace.focus"]; r.Chord != "CTRL + {n}" || r.Disabled {
		t.Fatalf("an accepted family rebind must show its new chord: %+v", r)
	}
}

// Super+, always opens Ryoku Hub: a disabled entry for it is ignored by both
// the generated table and the legend.
func TestSettingsBindIgnoresDisable(t *testing.T) {
	store := `{"desktop": {"keybindDisabled": ["SUPER + comma"]}}`
	if r := legendRows(t, store)["shell.settings"]; r.Disabled || !r.NoDisable || r.Chord != "SUPER + comma" {
		t.Fatalf("settings row: %+v", r)
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(store), &parsed); err != nil {
		t.Fatal(err)
	}
	rebinds, disabled, customs, _ := storeBinds(parsed)
	table, _ := renderBinds(rebinds, disabled, customs, wm.NumberRowFor("us", ""))
	if !strings.Contains(table, `"Mod+Comma" = "spawn `+libeiTOML+`ryoku-shell hub open"`) {
		t.Fatalf("Super+, missing from the table:\n%s", table)
	}
}

// Super+. runs ryoku-shell subshell-settings on Umbriel too, and a disabled
// entry for it is ignored like the Settings one.
func TestSubshellSettingsBindIgnoresDisable(t *testing.T) {
	store := `{"desktop": {"keybindDisabled": ["SUPER + period"]}}`
	if r := legendRows(t, store)["shell.subshellSettings"]; r.Disabled || !r.NoDisable || r.Chord != "SUPER + period" || r.Unhonored != "" {
		t.Fatalf("subshell settings row: %+v", r)
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(store), &parsed); err != nil {
		t.Fatal(err)
	}
	rebinds, disabled, customs, _ := storeBinds(parsed)
	table, _ := renderBinds(rebinds, disabled, customs, wm.NumberRowFor("us", ""))
	if !strings.Contains(table, `"Mod+Period" = "spawn `+libeiTOML+`ryoku-shell subshell-settings"`) {
		t.Fatalf("Super+. missing from the table:\n%s", table)
	}
}

// The legend used to re-derive the effective chord from the raw rebind map, so
// it could present a rebind the writer rejected and vary between runs.
func TestLegendAgreesWithTheGeneratedTable(t *testing.T) {
	store := `{"desktop": {"keybindRebinds": {"SUPER + 1": "SUPER + Z", "SUPER + {n}": "CTRL + {n}"}}}`
	first := legendRows(t, store)["workspace.focus"]
	for i := 0; i < 40; i++ {
		row := legendRows(t, store)["workspace.focus"]
		if row.Chord != first.Chord {
			t.Fatalf("legend chord varied between runs: %q then %q", first.Chord, row.Chord)
		}
	}
	if first.Chord != "CTRL + {n}" {
		t.Fatalf("chord = %q, want the accepted family rebind", first.Chord)
	}
	// A source naming one member of a family is refused, so it cannot move one
	// of the ten keys the row stands for and leave the legend lying.
	var parsed map[string]any
	if err := json.Unmarshal([]byte(store), &parsed); err != nil {
		t.Fatal(err)
	}
	rebinds, disabled, customs, _ := storeBinds(parsed)
	table, unhonored := renderBinds(rebinds, disabled, customs, wm.NumberRowFor("us", ""))
	if !strings.Contains(table, `"Ctrl+1" = "workspace-switch --index 1"`) {
		t.Fatalf("the accepted family rebind is not in the table:\n%s", table)
	}
	if strings.Contains(table, `"Mod+Z"`) {
		t.Fatalf("a refused member rebind reached the table:\n%s", table)
	}
	if len(unhonored) != 1 || !strings.Contains(unhonored[0].Key, "SUPER + 1") {
		t.Fatalf("the refused member rebind was not reported: %+v", unhonored)
	}
}

// Every shortcut the other window managers ship works here too, but for the two
// pointer drags Umbriel does by itself.
func TestEveryShippedShortcutIsBound(t *testing.T) {
	rows := legendRows(t, `{}`)
	for _, b := range wm.ShippedBinds() {
		got := rows[b.ID].Unhonored
		if want := unboundReasons[b.ID]; got != want {
			t.Errorf("%s (%s): unhonored %q, want %q", b.ID, b.Chord, got, want)
		}
	}
	table, _ := renderBinds(nil, nil, nil, wm.NumberRowFor("us", ""))
	for _, want := range []string{
		`"Mod+WheelUp" = { action = "workspace-previous", cooldown_ms = 150 }`,
		`"Mod+WheelDown" = { action = "workspace-next", cooldown_ms = 150 }`,
		`index(\"windowClose\")`,
	} {
		if !strings.Contains(table, want) {
			t.Errorf("missing %s", want)
		}
	}
}

// Custom binds from desktop.keybinds list after the catalogue, marked when
// Umbriel cannot express them, so the Hub and Super+K show them as carried over.
func TestLegendListsCustomBinds(t *testing.T) {
	rows := legendRows(t, `{"desktop": {"keybinds": [
		{"keys": "SUPER + Z", "action": "exec", "value": "kitty"},
		{"keys": "SUPER + X", "action": "submap", "value": ""}
	]}}`)
	r := rows["custom.0"]
	if r.Unhonored != "" || r.Chord != "SUPER + Z" || r.Category != "Custom" {
		t.Fatalf("custom exec row: %+v", r)
	}
	if r := rows["custom.1"]; r.Unhonored == "" {
		t.Fatalf("unexpressible custom bind must say why: %+v", r)
	}
}

// The seam asks for the legend with no store path, so the provider must read the
// user's store itself or the Hub shows shipped chords and no custom binds.
func TestLegendReadsTheUserStoreByDefault(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	read := func() map[string]wm.BindRow {
		var buf bytes.Buffer
		old := stdout
		stdout = bufio.NewWriter(&buf)
		defer func() { stdout = old }()
		if err := runBinds(nil); err != nil {
			t.Fatal(err)
		}
		stdout.Flush()
		var rows []wm.BindRow
		if err := json.Unmarshal(buf.Bytes(), &rows); err != nil {
			t.Fatal(err)
		}
		out := map[string]wm.BindRow{}
		for _, r := range rows {
			out[r.ID] = r
		}
		return out
	}
	if r := read()["window.close"]; r.Chord != "SUPER + Q" {
		t.Fatalf("no store yet must read as the shipped chords: %+v", r)
	}
	store := `{"desktop": {"keybindRebinds": {"SUPER + Q": "SUPER + W"},
		"keybinds": [{"keys": "SUPER + slash", "action": "exec", "value": "oni-helper toggle"}]}}`
	if err := os.MkdirAll(filepath.Join(cfg, "ryoku"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg, "ryoku", "desktop.json"), []byte(store), 0o644); err != nil {
		t.Fatal(err)
	}
	rows := read()
	if r := rows["window.close"]; r.Chord != "SUPER + W" {
		t.Fatalf("the user's rebind is missing from the default legend: %+v", r)
	}
	if r := rows["custom.0"]; r.Chord != "SUPER + slash" || r.Unhonored != "" {
		t.Fatalf("the user's custom bind is missing from the default legend: %+v", r)
	}
	// A store that does not parse still leaves the shipped legend, as on niri
	// and Hyprland, not an empty Hub page and Super+K sheet.
	if err := os.WriteFile(filepath.Join(cfg, "ryoku", "desktop.json"), []byte("{ broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := read()["window.close"]; r.Chord != "SUPER + Q" {
		t.Fatalf("a broken store must read as the shipped chords: %+v", r)
	}
}

// The layout cycle bind is Umbriel-only, like Hyprdrive's on Hyprland, so it
// lists after the catalogue with its shipped chord.
func TestLegendListsLayoutCycleBind(t *testing.T) {
	rows := legendRows(t, `{}`)
	r := rows["workspace.cycleLayout"]
	if r.Disabled || r.Unhonored != "" || r.Chord != "SUPER + SHIFT + L" {
		t.Fatalf("cycle layout row: %+v", r)
	}
	table, _ := renderBinds(nil, nil, nil, wm.NumberRowFor("us", ""))
	if !strings.Contains(table, `"Mod+Shift+L" = { action = "workspace-set-layout toggle scrolling dwindle master stacking"`) {
		t.Fatalf("cycle bind missing from the table:\n%s", table)
	}
}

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
	if r := rows["window.close"]; r.Chord != "SUPER + Q" || r.Unhonored == "" {
		t.Fatalf("a rejected rebind must keep the shipped chord and say why: %+v", r)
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
	rebinds, disabled, _ := storeBinds(parsed)
	table, _ := renderBinds(rebinds, disabled)
	if !strings.Contains(table, `"Mod+Comma" = "spawn ryoku-shell hub open"`) {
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
	rebinds, disabled, _ := storeBinds(parsed)
	table, _ := renderBinds(rebinds, disabled)
	if !strings.Contains(table, `"Mod+Period" = "spawn ryoku-shell subshell-settings"`) {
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
	if first.Unhonored != "" {
		t.Fatalf("an accepted family rebind must not mark the row unhonored: %+v", first)
	}
	// A source naming one member of a family is refused, so it cannot move one
	// of the ten keys the row stands for and leave the legend lying.
	var parsed map[string]any
	if err := json.Unmarshal([]byte(store), &parsed); err != nil {
		t.Fatal(err)
	}
	rebinds, disabled, _ := storeBinds(parsed)
	table, unhonored := renderBinds(rebinds, disabled)
	if !strings.Contains(table, `"Ctrl+1" = "workspace-switch 1"`) {
		t.Fatalf("the accepted family rebind is not in the table:\n%s", table)
	}
	if strings.Contains(table, `"Mod+Z"`) {
		t.Fatalf("a refused member rebind reached the table:\n%s", table)
	}
	if len(unhonored) != 1 || !strings.Contains(unhonored[0].Key, "SUPER + 1") {
		t.Fatalf("the refused member rebind was not reported: %+v", unhonored)
	}
}

// A chord Umbriel has no key for is a different refusal from a chord it simply
// does not bind, and the legend has to say which.
func TestLegendSeparatesAnUnusableChordFromAnUnboundOne(t *testing.T) {
	rows := legendRows(t, `{}`)
	if got := rows["mouse.move"].Unhonored; got != "Umbriel has no key for this chord." {
		t.Fatalf("mouse.move reason = %q", got)
	}
	if got := rows["workspace.reorderUp"].Unhonored; got != "Umbriel has no binding for this shortcut." {
		t.Fatalf("workspace.reorderUp reason = %q", got)
	}
}

// Oni System's keyboard chords reach the shell over the same ipc call the other
// compositors use. Its mouse chord names a mouse button Umbriel's keybind table
// cannot spell, and a wrong key name would fail config validation and take the
// session down, so it stays unbound and says why.
func TestOniBinds(t *testing.T) {
	rows := legendRows(t, `{}`)
	for _, id := range []string{"shell.oni", "shell.oniTap"} {
		if r := rows[id]; r.Unhonored != "" || r.Disabled {
			t.Fatalf("%s is not bound: %+v", id, r)
		}
	}
	if got := rows["shell.oniMouse"].Unhonored; got != "Umbriel has no key for this chord." {
		t.Fatalf("shell.oniMouse reason = %q", got)
	}
	table, _ := renderBinds(nil, nil)
	for _, want := range []string{
		`"Mod+Shift+O" = { action = "spawn ryoku-shell ipc call oni open"`,
		`"Alt+Alt_R" = { action = "spawn ryoku-shell ipc call oni tap"`,
	} {
		if !strings.Contains(table, want) {
			t.Fatalf("shipped table missing %q", want)
		}
	}
}

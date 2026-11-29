package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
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

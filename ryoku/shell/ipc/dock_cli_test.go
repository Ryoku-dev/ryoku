package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// dockTestDaemon wires a daemon with a settings store over a temp shell.json,
// so the dock verbs run end-to-end without a live shell.
func dockTestDaemon(t *testing.T) *daemon {
	t.Helper()
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(root, "data"))
	d := &daemon{}
	d.settings = newSettingsStore(filepath.Join(root, "shell.json"))
	return d
}

// TestDockVerbsThroughStore drives the dock verbs and checks the top-level dock
// object round-trips, keeping the shipped fields the CLI does not touch.
func TestDockVerbsThroughStore(t *testing.T) {
	d := dockTestDaemon(t)

	if got := d.dispatch("dock show"); got != "ok" {
		t.Fatalf("dock show: %s", got)
	}
	if got := d.dispatch("dock edge left"); got != "ok" {
		t.Fatalf("dock edge: %s", got)
	}
	if got := d.dispatch("dock autohide off"); got != "ok" {
		t.Fatalf("dock autohide: %s", got)
	}
	if got := d.dispatch("dock pin org.kitty"); got != "ok" {
		t.Fatalf("dock pin: %s", got)
	}
	if got := d.dispatch("dock pin org.kitty"); got != "ok" {
		t.Fatalf("re-pin should be idempotent: %s", got)
	}

	out := d.dispatch("dock list --json")
	var view map[string]any
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("dock list --json did not parse: %v (%s)", err, out)
	}
	if view["enabled"] != true || view["edge"] != "left" || view["autohide"] != false {
		t.Fatalf("dock list = %+v", view)
	}
	pinned := toStringSlice(view["pinned"])
	if len(pinned) != 1 || pinned[0] != "org.kitty" {
		t.Fatalf("pinned = %v, want [org.kitty]", pinned)
	}

	if got := d.dispatch("dock unpin org.kitty"); got != "ok" {
		t.Fatalf("dock unpin: %s", got)
	}
	if got := d.dispatch("dock unpin org.kitty"); !strings.HasPrefix(got, "err dock") {
		t.Fatalf("unpinning a missing app should error, got %s", got)
	}
	if got := d.dispatch("dock edge sideways"); !strings.HasPrefix(got, "err dock") {
		t.Fatalf("bad edge should error, got %s", got)
	}
	for _, command := range []string{"dock", "dock autohide maybe", "dock pin", "dock bogus"} {
		if got := d.dispatch(command); !strings.HasPrefix(got, "err dock") {
			t.Fatalf("dispatch(%q) = %q, want err dock", command, got)
		}
	}
}

// TestDockVerbKeepsNewerDiskEdits writes one dock key while shell.json on disk
// holds a hand edit the store has not loaded yet; the edit must survive.
func TestDockVerbKeepsNewerDiskEdits(t *testing.T) {
	d := dockTestDaemon(t)
	edited := `{"dock":{"windowPreviews":false,"pinned":["org.kitty"],"magnify":true}}`
	if err := os.WriteFile(d.settings.path, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := d.dispatch("dock autohide on"); got != "ok" {
		t.Fatalf("dock autohide: %s", got)
	}
	b, err := os.ReadFile(d.settings.path)
	if err != nil {
		t.Fatal(err)
	}
	var disk map[string]any
	if err := json.Unmarshal(b, &disk); err != nil {
		t.Fatal(err)
	}
	dock, _ := disk["dock"].(map[string]any)
	pinned := toStringSlice(dock["pinned"])
	if dock["autohide"] != true || dock["windowPreviews"] != false || dock["magnify"] != true || len(pinned) != 1 {
		t.Fatalf("dock on disk = %+v, want the hand edit kept and autohide on", dock)
	}
}

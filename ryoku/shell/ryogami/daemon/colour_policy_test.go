package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestColourPolicy(t *testing.T) {
	d := newSettingsDaemon(t)
	for policy, want := range map[string]string{
		"wallpaper": "wallpaper",
		"fixed":     "fixed",
		"ryoku":     "ryoku",
		"off":       "ryoku",
		"":          "ryoku",
	} {
		settingsMu.Lock()
		settingsPending = map[string]interface{}{"theme.policy": policy}
		settingsMu.Unlock()
		if got := colourPolicy(d); got != want {
			t.Errorf("policy %q resolved to %q, want %q", policy, got, want)
		}
	}
}

func TestMigrateColourPolicyKeepsVisibleFamily(t *testing.T) {
	d := newSettingsDaemon(t)
	state := filepath.Join(t.TempDir(), "state")
	t.Setenv("XDG_STATE_HOME", state)

	dir := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "ryoku")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "shell.json"),
		[]byte(`{"theme":{"colours":"ryoku"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ryogami.json"),
		[]byte(`{"theme":{"policy":"wallpaper"}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	d.migrateColourPolicy()

	tree := readJSONFile(t, configPath())
	got, _ := lookupDotted(tree, "theme.policy")
	if got != "ryoku" {
		t.Fatalf("theme.policy = %v, want the colour family already in effect", got)
	}
	if _, err := os.Stat(colourPolicyMarker()); err != nil {
		t.Fatalf("migration marker missing: %v", err)
	}

	// A later choice is authoritative; the marker stops the migration running again.
	setDotted(tree, "theme.policy", "fixed")
	if out, err := json.MarshalIndent(tree, "", "  "); err != nil {
		t.Fatal(err)
	} else if err := settingsAtomicWrite(configPath(), out); err != nil {
		t.Fatal(err)
	}
	settingsMu.Lock()
	settingsPending = map[string]interface{}{"theme.policy": "fixed"}
	settingsMu.Unlock()
	d.migrateColourPolicy()
	settingsMu.Lock()
	settingsPending = map[string]interface{}{}
	settingsMu.Unlock()
	tree = readJSONFile(t, configPath())
	got, _ = lookupDotted(tree, "theme.policy")
	if got != "fixed" {
		t.Fatalf("a second migration overwrote a later choice: %v", got)
	}
}

func TestMigrateColourPolicyEdgeCases(t *testing.T) {
	t.Run("wallpaper in shell.json without ryogami.json creates wallpaper policy", func(t *testing.T) {
		d := newSettingsDaemon(t)
		t.Setenv("XDG_STATE_HOME", filepath.Join(t.TempDir(), "state"))
		dir := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "ryoku")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "shell.json"),
			[]byte(`{"theme":{"colours":"wallpaper"}}`), 0o644); err != nil {
			t.Fatal(err)
		}

		d.migrateColourPolicy()

		tree := readJSONFile(t, configPath())
		got, _ := lookupDotted(tree, "theme.policy")
		if got != "wallpaper" {
			t.Fatalf("theme.policy = %v, want wallpaper", got)
		}
	})

	t.Run("explicit off in ryogami.json stays ryoku even if shell.json says wallpaper", func(t *testing.T) {
		d := newSettingsDaemon(t)
		t.Setenv("XDG_STATE_HOME", filepath.Join(t.TempDir(), "state"))
		dir := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "ryoku")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "shell.json"),
			[]byte(`{"theme":{"colours":"wallpaper"}}`), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "ryogami.json"),
			[]byte(`{"theme":{"policy":"off"}}`), 0o644); err != nil {
			t.Fatal(err)
		}

		d.migrateColourPolicy()

		tree := readJSONFile(t, configPath())
		got, _ := lookupDotted(tree, "theme.policy")
		if got != "ryoku" {
			t.Fatalf("theme.policy = %v, want ryoku", got)
		}
	})

	t.Run("fixed policy stays fixed", func(t *testing.T) {
		d := newSettingsDaemon(t)
		t.Setenv("XDG_STATE_HOME", filepath.Join(t.TempDir(), "state"))
		dir := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "ryoku")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "ryogami.json"),
			[]byte(`{"theme":{"policy":"fixed"}}`), 0o644); err != nil {
			t.Fatal(err)
		}

		d.migrateColourPolicy()

		tree := readJSONFile(t, configPath())
		got, _ := lookupDotted(tree, "theme.policy")
		if got != "fixed" {
			t.Fatalf("theme.policy = %v, want fixed", got)
		}
	})
}

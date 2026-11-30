package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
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

func setupColourMigrationTest(t *testing.T, shellJSON, ryogamiJSON string) *daemon {
	t.Helper()
	d := newSettingsDaemon(t)
	t.Setenv("XDG_STATE_HOME", filepath.Join(t.TempDir(), "state"))
	dir := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "ryoku")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if shellJSON != "" {
		if err := os.WriteFile(filepath.Join(dir, "shell.json"), []byte(shellJSON), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if ryogamiJSON != "" {
		if err := os.WriteFile(filepath.Join(dir, "ryogami.json"), []byte(ryogamiJSON), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return d
}

func readMigratedPolicy(t *testing.T) interface{} {
	t.Helper()
	tree := readJSONFile(t, configPath())
	got, _ := lookupDotted(tree, "theme.policy")
	return got
}

func TestMigrateColourPolicyKeepsVisibleFamily(t *testing.T) {
	d := setupColourMigrationTest(t, `{"theme":{"colours":"ryoku"}}`, `{"theme":{"policy":"wallpaper"}}`)

	d.migrateColourPolicy()

	if got := readMigratedPolicy(t); got != "ryoku" {
		t.Fatalf("theme.policy = %v, want the colour family already in effect", got)
	}
	if _, err := os.Stat(colourPolicyMarker()); err != nil {
		t.Fatalf("migration marker missing: %v", err)
	}

	// A later choice is authoritative; the marker stops the migration running again.
	tree := readJSONFile(t, configPath())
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
	if got := readMigratedPolicy(t); got != "fixed" {
		t.Fatalf("a second migration overwrote a later choice: %v", got)
	}
}

func TestMigrateColourPolicyEdgeCases(t *testing.T) {
	for _, tc := range []struct {
		name        string
		shellJSON   string
		ryogamiJSON string
		want        string
	}{
		{
			name:      "wallpaper in shell.json without ryogami.json creates wallpaper policy",
			shellJSON: `{"theme":{"colours":"wallpaper"}}`,
			want:      "wallpaper",
		},
		{
			name:        "off in ryogami.json preserves wallpaper family from shell.json",
			shellJSON:   `{"theme":{"colours":"wallpaper"}}`,
			ryogamiJSON: `{"theme":{"policy":"off"}}`,
			want:        "wallpaper",
		},
		{
			name:        "off in ryogami.json with ryoku in shell.json becomes ryoku",
			shellJSON:   `{"theme":{"colours":"ryoku"}}`,
			ryogamiJSON: `{"theme":{"policy":"off"}}`,
			want:        "ryoku",
		},
		{
			name:        "fixed policy with wallpaper in shell.json stays fixed",
			shellJSON:   `{"theme":{"colours":"wallpaper"}}`,
			ryogamiJSON: `{"theme":{"policy":"fixed"}}`,
			want:        "fixed",
		},
		{
			name:        "fixed policy with ryoku in shell.json preserves ryoku",
			shellJSON:   `{"theme":{"colours":"ryoku"}}`,
			ryogamiJSON: `{"theme":{"policy":"fixed"}}`,
			want:        "ryoku",
		},
		{
			name:        "non-string policy does not panic and falls back to shell family",
			shellJSON:   `{"theme":{"colours":"wallpaper"}}`,
			ryogamiJSON: `{"theme":{"policy":{"unexpected":true}}}`,
			want:        "wallpaper",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := setupColourMigrationTest(t, tc.shellJSON, tc.ryogamiJSON)
			d.migrateColourPolicy()
			if got := readMigratedPolicy(t); got != tc.want {
				t.Fatalf("theme.policy = %v, want %s", got, tc.want)
			}
		})
	}
}

func TestMigrateColourPolicySkipsMalformedConfig(t *testing.T) {
	raw := "{not valid json"
	d := setupColourMigrationTest(t, `{"theme":{"colours":"wallpaper"}}`, raw)

	d.migrateColourPolicy()

	got, err := os.ReadFile(configPath())
	if err != nil {
		t.Fatalf("read ryogami.json: %v", err)
	}
	if string(got) != raw {
		t.Fatalf("ryogami.json modified: %q, want %q", string(got), raw)
	}
	if _, err := os.Stat(colourPolicyMarker()); !os.IsNotExist(err) {
		t.Fatalf("migration marker should stay absent on malformed config, err=%v", err)
	}
}

func TestMigrateColourPolicyAbortsWhenMarkerCannotStage(t *testing.T) {
	raw := `{"theme":{"policy":"wallpaper"}}`
	d := setupColourMigrationTest(t, `{"theme":{"colours":"ryoku"}}`, raw)

	// Block marker directory creation with a regular file so staging fails.
	stateRoot := os.Getenv("XDG_STATE_HOME")
	if err := os.MkdirAll(stateRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stateRoot, "ryoku"), []byte("blocker"), 0o644); err != nil {
		t.Fatal(err)
	}

	d.migrateColourPolicy()

	got, err := os.ReadFile(configPath())
	if err != nil {
		t.Fatalf("read ryogami.json: %v", err)
	}
	if string(got) != raw {
		t.Fatalf("ryogami.json modified when marker could not stage: %q, want %q", string(got), raw)
	}
}

func TestApplyThemePolicySerializesAndLatestWins(t *testing.T) {
	d := setupColourMigrationTest(t, `{"theme":{"colours":"wallpaper","theme":"Wallpaper"}}`, `{}`)
	t.Cleanup(func() {
		settingsMu.Lock()
		settingsPending = map[string]interface{}{}
		settingsMu.Unlock()
	})

	var mu sync.Mutex
	var log []string
	var active atomic.Int32
	firstStarted := make(chan struct{})
	releaseFirst := make(chan struct{})
	var firstOnce sync.Once

	prevRun := shellCmdRun
	shellCmdRun = func(args ...string) {
		if n := active.Add(1); n > 1 {
			t.Errorf("concurrent shellCmdRun executions = %d, want 1", n)
		}
		defer active.Add(-1)

		cmd := strings.Join(args, " ")
		if cmd == "theme Nord Dark" {
			firstOnce.Do(func() { close(firstStarted) })
			<-releaseFirst
		}

		// Mirror ryoku-shell's synchronous shell.json updates.
		mu.Lock()
		log = append(log, cmd)
		colours, theme := readShellTheme()
		if len(args) == 2 && args[0] == "theme" {
			theme = args[1]
		} else if len(args) == 2 && args[0] == "colours" {
			colours = args[1]
		}
		b, _ := json.Marshal(map[string]interface{}{
			"theme": map[string]string{
				"theme":   theme,
				"colours": colours,
			},
		})
		_ = os.WriteFile(shellPath(), b, 0o644)
		mu.Unlock()
	}
	t.Cleanup(func() { shellCmdRun = prevRun })

	setPolicy := func(p, staticTheme string) {
		settingsMu.Lock()
		settingsPending["theme.policy"] = p
		if staticTheme != "" {
			settingsPending["theme.staticTheme"] = staticTheme
		}
		settingsMu.Unlock()
		d.applyThemePolicy()
	}

	setPolicy("fixed", "Nord Dark")
	<-firstStarted

	// Rapid switches while "theme Nord Dark" is still running must coalesce
	// and never race ahead of it.
	setPolicy("wallpaper", "")
	setPolicy("ryoku", "")
	close(releaseFirst)
	d.waitThemePolicy()

	colours, theme := readShellTheme()
	if theme != "Wallpaper" || colours != "ryoku" {
		t.Fatalf("final shell.json = (theme=%q, colours=%q), want (Wallpaper, ryoku); log=%v", theme, colours, log)
	}
	mu.Lock()
	if len(log) != 3 || log[0] != "theme Nord Dark" || log[1] != "theme Wallpaper" || log[2] != "colours ryoku" {
		mu.Unlock()
		t.Fatalf("unexpected command order: %v, want [theme Nord Dark, theme Wallpaper, colours ryoku]", log)
	}
	log = nil
	mu.Unlock()

	// syncThemePolicy reconciles a drifted shell.json colour mirror through the same worker.
	if err := os.WriteFile(shellPath(), []byte(`{"theme":{"theme":"Wallpaper","colours":"wallpaper"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := d.runAction("syncThemePolicy", nil); err != nil {
		t.Fatalf("syncThemePolicy failed: %v", err)
	}
	colours, _ = readShellTheme()
	if colours != "ryoku" {
		t.Fatalf("after syncThemePolicy, colours = %q, want ryoku", colours)
	}
}

package main

import (
	"encoding/json"
	"errors"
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

func readMigratedStaticTheme(t *testing.T) (string, bool) {
	t.Helper()
	tree := readJSONFile(t, configPath())
	got, exists := lookupDotted(tree, "theme.staticTheme")
	name, _ := got.(string)
	return name, exists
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

// A new desktop follows its wallpaper. One that wore Ryoku's colours while they
// were the default keeps them, even where nothing had written the choice down.
func TestColourPolicyDefaultLeavesDressedDesktops(t *testing.T) {
	d := setupColourMigrationTest(t, "", "")
	d.migrateColourPolicy()
	if got := readMigratedPolicy(t); got != "wallpaper" {
		t.Fatalf("new desktop policy = %v, want wallpaper", got)
	}

	for _, done := range []bool{false, true} {
		for _, stored := range []string{"", `{"launch":{"animation":"rise"}}`} {
			d := setupColourMigrationTest(t, `{"theme":{"colours":"ryoku"}}`, stored)
			if done {
				if err := os.MkdirAll(filepath.Dir(colourPolicyMarker()), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(colourPolicyMarker(), []byte("1\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			d.migrateColourPolicy()
			if got := readMigratedPolicy(t); got != "ryoku" {
				t.Errorf("migrated=%v ryogami.json=%q: policy = %v, want ryoku kept", done, stored, got)
			}
		}
	}
}

func TestMigrateColourPolicyEdgeCases(t *testing.T) {
	for _, tc := range []struct {
		name            string
		shellJSON       string
		ryogamiJSON     string
		want            string
		wantStaticTheme string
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
			name:            "fixed policy with an applied named scheme stays fixed despite ryoku colours",
			shellJSON:       `{"theme":{"colours":"ryoku","theme":"Tokyo Night"}}`,
			ryogamiJSON:     `{"theme":{"policy":"fixed"}}`,
			want:            "fixed",
			wantStaticTheme: "Tokyo Night",
		},
		{
			name:        "fixed policy with ryoku colours and no applied scheme preserves ryoku",
			shellJSON:   `{"theme":{"colours":"ryoku","theme":"Wallpaper"}}`,
			ryogamiJSON: `{"theme":{"policy":"fixed"}}`,
			want:        "ryoku",
		},
		{
			name:            "off policy with an applied scheme keeps the worn palette",
			shellJSON:       `{"theme":{"colours":"ryoku","theme":"Tokyo Night"}}`,
			ryogamiJSON:     `{"theme":{"policy":"off"}}`,
			want:            "fixed",
			wantStaticTheme: "Tokyo Night",
		},
		{
			name:            "off policy with wallpaper colours and an applied scheme becomes fixed",
			shellJSON:       `{"theme":{"colours":"wallpaper","theme":"Tokyo Night"}}`,
			ryogamiJSON:     `{"theme":{"policy":"off"}}`,
			want:            "fixed",
			wantStaticTheme: "Tokyo Night",
		},
		{
			name:        "wallpaper policy with an applied scheme keeps the wallpaper policy",
			shellJSON:   `{"theme":{"colours":"wallpaper","theme":"Tokyo Night"}}`,
			ryogamiJSON: `{"theme":{"policy":"wallpaper"}}`,
			want:        "wallpaper",
		},
		{
			name:            "a stored staticTheme that disagrees with the worn scheme yields to it",
			shellJSON:       `{"theme":{"colours":"ryoku","theme":"Tokyo Night"}}`,
			ryogamiJSON:     `{"theme":{"policy":"off","staticTheme":"Nord Dark"}}`,
			want:            "fixed",
			wantStaticTheme: "Tokyo Night",
		},
		{
			name:            "a stored staticTheme agreeing with the worn scheme is kept",
			shellJSON:       `{"theme":{"colours":"ryoku","theme":"Nord Dark"}}`,
			ryogamiJSON:     `{"theme":{"policy":"fixed","staticTheme":"Nord Dark"}}`,
			want:            "fixed",
			wantStaticTheme: "Nord Dark",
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
			if tc.wantStaticTheme == "" {
				return
			}
			got, exists := readMigratedStaticTheme(t)
			if !exists || got != tc.wantStaticTheme {
				t.Fatalf("theme.staticTheme = %q (exists=%v), want %q", got, exists, tc.wantStaticTheme)
			}
		})
	}
}

// A migration whose marker never landed must not re-derive the policy when
// the migration flag proves its save completed: the saved choice stands, even
// if the mirror moved on in the meantime, and only the marker gets committed.
func TestMigrateColourPolicyRecoversLostMarker(t *testing.T) {
	d := setupColourMigrationTest(t,
		`{"theme":{"theme":"Wallpaper","colours":"ryoku"}}`,
		`{"theme":{"policy":"fixed","staticTheme":"Tokyo Night","policyMigrated":true}}`)

	d.migrateColourPolicy()

	if got := readMigratedPolicy(t); got != "fixed" {
		t.Fatalf("theme.policy = %v, want the saved fixed choice", got)
	}
	if name, exists := readMigratedStaticTheme(t); !exists || name != "Tokyo Night" {
		t.Fatalf("theme.staticTheme = %q (exists=%v), want Tokyo Night", name, exists)
	}
	if _, err := os.Stat(colourPolicyMarker()); err != nil {
		t.Fatalf("migration marker missing after recovery: %v", err)
	}

	// The flag beats a legacy-identical state: the same files without the flag
	// re-derive from the mirror, with it the saved policy stands.
	d = setupColourMigrationTest(t,
		`{"theme":{"colours":"ryoku"}}`,
		`{"theme":{"policy":"wallpaper","policyMigrated":true}}`)
	d.migrateColourPolicy()
	if got := readMigratedPolicy(t); got != "wallpaper" {
		t.Fatalf("theme.policy = %v, want the saved wallpaper choice", got)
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
	shellCmdRun = func(args ...string) error {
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
		return nil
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
	colours, theme = readShellTheme()
	if colours != "ryoku" || theme != "Wallpaper" {
		t.Fatalf("after syncThemePolicy, shell.json = (theme=%q, colours=%q), want (Wallpaper, ryoku)", theme, colours)
	}
}

// The doctor's sync must repair a drifted mirror without applying the policy's
// scheme: a fixed policy with a saved scheme must not flip a shell still
// wearing Wallpaper colours.
func TestSyncThemePolicyRepairsMirrorWithoutApplyingScheme(t *testing.T) {
	d := setupColourMigrationTest(t,
		`{"theme":{"theme":"Wallpaper","colours":"ryoku"}}`,
		`{"theme":{"policy":"fixed","staticTheme":"Nord Dark"}}`)

	var mu sync.Mutex
	var log []string
	prevRun := shellCmdRun
	shellCmdRun = func(args ...string) error {
		mu.Lock()
		log = append(log, strings.Join(args, " "))
		mu.Unlock()
		// Mirror ryoku-shell's synchronous shell.json updates.
		colours, theme := readShellTheme()
		if len(args) == 2 && args[0] == "theme" {
			theme = args[1]
		} else if len(args) == 2 && args[0] == "colours" {
			colours = args[1]
		}
		b, _ := json.Marshal(map[string]interface{}{
			"theme": map[string]string{"theme": theme, "colours": colours},
		})
		_ = os.WriteFile(shellPath(), b, 0o644)
		return nil
	}
	t.Cleanup(func() { shellCmdRun = prevRun })

	if _, err := d.runAction("syncThemePolicy", nil); err != nil {
		t.Fatalf("syncThemePolicy failed: %v", err)
	}
	mu.Lock()
	cmds := append([]string(nil), log...)
	mu.Unlock()
	if len(cmds) != 1 || cmds[0] != "colours wallpaper" {
		t.Fatalf("sync commands = %v, want [colours wallpaper] with no theme write", cmds)
	}
	colours, theme := readShellTheme()
	if colours != "wallpaper" || theme != "Wallpaper" {
		t.Fatalf("shell.json = (theme=%q, colours=%q), want (Wallpaper, wallpaper)", theme, colours)
	}
}

func TestSyncThemePolicyPropagatesShellErrors(t *testing.T) {
	d := setupColourMigrationTest(t, `{"theme":{"colours":"wallpaper","theme":"Wallpaper"}}`, `{}`)
	t.Cleanup(func() {
		settingsMu.Lock()
		settingsPending = map[string]interface{}{}
		settingsMu.Unlock()
	})

	prevRun := shellCmdRun
	shellCmdRun = func(args ...string) error {
		return errors.New("ryoku-shell is not running")
	}
	t.Cleanup(func() { shellCmdRun = prevRun })

	settingsMu.Lock()
	settingsPending["theme.policy"] = "ryoku"
	settingsMu.Unlock()
	if _, err := d.runAction("syncThemePolicy", nil); err == nil || !strings.Contains(err.Error(), "ryoku-shell is not running") {
		t.Fatalf("syncThemePolicy err = %v, want the shell write failure", err)
	}
}

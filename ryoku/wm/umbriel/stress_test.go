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

func TestInputSettingsBoundaries(t *testing.T) {
	cases := []struct {
		name  string
		input map[string]any
		want  []string
	}{
		{"low", map[string]any{
			"sensitivity": -1.0, "accelProfile": "flat", "leftHanded": false,
			"mouseNaturalScroll": false, "middleClickPaste": false,
			"tapToClick": false, "tapAndDrag": false, "disableWhileTyping": false,
			"clickfinger": false, "touchScrollFactor": 0.2, "naturalScroll": false,
			"followMouse": 0.0,
		}, []string{"sensitivity = -1", `accel_profile = "flat"`, `click_method = "button_areas"`, "scroll_factor = 0.2"}},
		{"high", map[string]any{
			"sensitivity": 1.0, "accelProfile": "adaptive", "leftHanded": true,
			"mouseNaturalScroll": true, "middleClickPaste": true,
			"tapToClick": true, "tapAndDrag": true, "disableWhileTyping": true,
			"clickfinger": true, "touchScrollFactor": 3.0, "naturalScroll": true,
			"followMouse": 3.0,
		}, []string{"sensitivity = 1", `accel_profile = "adaptive"`, `click_method = "clickfinger"`, "scroll_factor = 3"}},
		{"unknown profile", map[string]any{"accelProfile": "bogus"}, nil},
		{"wrong types", map[string]any{"sensitivity": "fast", "clickfinger": "yes"}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := map[string]any{"desktop": map[string]any{"input": tc.input}}
			sections, unhonored, mapped := inputSettings(store)
			toml := renderInputToml(sections)
			if strings.Contains(toml, "accel_profile = \"bogus\"") || strings.Contains(toml, "sensitivity = fast") {
				t.Fatalf("invalid value rendered:\n%s", toml)
			}
			if strings.Contains(toml, "[input") && !strings.HasPrefix(toml, "[input") {
				t.Fatalf("malformed TOML:\n%s", toml)
			}
			for _, want := range tc.want {
				if !strings.Contains(toml, want) {
					t.Fatalf("missing %q:\n%s", want, toml)
				}
			}
			_ = unhonored
			_ = mapped
		})
	}
}

func TestWmSettingsBoundaryValues(t *testing.T) {
	store := map[string]any{"wm": map[string]any{"umbriel": map[string]any{
		"warpMouseToFocus":              true,
		"focusFollowsMouseScroll":       10.0,
		"workspaceAutoBackAndForth":     true,
		"modKey":                        "Shift",
		"dndEdgeViewScrollTriggerWidth": 1000.0,
		"dndEdgeViewScrollDelayMs":      10000.0,
		"dndEdgeViewScrollMaxSpeed":     100000.0,
	}}}
	sections, unhonored, mapped := wmSettings(store)
	toml := renderInputToml(sections)
	for _, want := range []string{
		"follows_focus = true", "follows_mouse_max_scroll = 10", "back_and_forth = true",
		`mod_key = "Shift"`, "trigger_zone = 1000", "delay_ms = 10000", "max_speed = 100000",
	} {
		if !strings.Contains(toml, want) {
			t.Fatalf("missing %q:\n%s", want, toml)
		}
	}
	if len(unhonored) != 0 {
		t.Fatalf("unexpected unhonoured rows: %+v", unhonored)
	}
	for key := range store["wm"].(map[string]any)["umbriel"].(map[string]any) {
		if !mapped["wm.umbriel."+key] {
			t.Fatalf("row %q was not consumed", key)
		}
	}
}

func TestMonitorsTomlBoundaries(t *testing.T) {
	layout := []wm.OutputLayout{
		{Name: "eDP-1", Enabled: false},
		{Name: "Virtual-1", Enabled: true, Mode: "1024x768@59940", Scale: 1.25,
			X: -100, Y: 50, Transform: 3, VRR: true,
			Mirror: "eDP-1", ColorMode: "hdr", SdrBrightness: 200},
		{Name: "weird\"name", Enabled: true, Mode: "bad-mode", Scale: 2},
	}
	body := string(monitorsToml(layout))
	for _, want := range []string{
		`[output."eDP-1"]`, "enabled = false",
		`[output."Virtual-1"]`, `mode = "1024x768@59.94"`, "scale = 1.25",
		"position = [-100, 50]", `transform = "270"`,
		`[output."weird\"name"]`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q:\n%s", want, body)
		}
	}
	// Mirror and the malformed mode are reported; HDR, SDR white and VRR
	// are written now.
	if rows := outputsUnhonored(layout); len(rows) != 2 {
		t.Fatalf("expected two unhonoured fields, got %+v", rows)
	}
	for _, want := range []string{`vrr = "always"`, `hdr = "on"`, "sdr_white = 200"} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q:\n%s", want, body)
		}
	}
}

func TestInvalidModeSkipped(t *testing.T) {
	layout := []wm.OutputLayout{{Name: "Virtual-1", Enabled: true, Mode: "bad-mode", Scale: 1}}
	body := string(monitorsToml(layout))
	if strings.Contains(body, "mode =") {
		t.Fatalf("invalid mode was rendered:\n%s", body)
	}
	rows := outputsUnhonored(layout)
	if len(rows) != 1 || rows[0].Key != "output.Virtual-1.mode" {
		t.Fatalf("invalid mode was not reported: %+v", rows)
	}
}

func TestDuplicateOutputNamesWrittenOnce(t *testing.T) {
	layout := []wm.OutputLayout{
		{Name: "Virtual-1", Enabled: true, Scale: 1},
		{Name: "Virtual-1", Enabled: false},
	}
	body := string(monitorsToml(layout))
	if strings.Count(body, `[output."Virtual-1"]`) != 1 {
		t.Fatalf("duplicate table rendered:\n%s", body)
	}
	if len(outputsUnhonored(layout)) != 1 {
		t.Fatalf("duplicate was not reported: %+v", outputsUnhonored(layout))
	}
}

func TestReadStoreErrors(t *testing.T) {
	if _, err := readStore("/definitely/missing/store.json"); err == nil {
		t.Fatal("missing store did not error")
	}
}

func TestSchemaRowsAreConsumed(t *testing.T) {
	raw, err := loadSchemaRows()
	if err != nil {
		t.Fatal(err)
	}
	store := map[string]any{"wm": map[string]any{"umbriel": map[string]any{}}}
	for _, item := range raw {
		var row map[string]any
		if err := json.Unmarshal(item, &row); err != nil {
			t.Fatal(err)
		}
		key, _ := row["key"].(string)
		if key == "" {
			continue
		}
		parts := strings.Split(strings.TrimPrefix(key, "wm.umbriel."), ".")
		node := store["wm"].(map[string]any)["umbriel"].(map[string]any)
		for _, part := range parts[:len(parts)-1] {
			child, ok := node[part].(map[string]any)
			if !ok {
				child = map[string]any{}
				node[part] = child
			}
			node = child
		}
		node[parts[len(parts)-1]] = "test"
	}
	_, _, mapped := renderSettings(store)
	_, _, ksMapped := keysoundsSettings(store)
	for k := range ksMapped {
		mapped[k] = true
	}
	for _, item := range raw {
		var row map[string]any
		if err := json.Unmarshal(item, &row); err != nil {
			t.Fatal(err)
		}
		key, _ := row["key"].(string)
		if key == "" {
			continue
		}
		if !mapped[key] {
			t.Fatalf("schema row %q has no writer", key)
		}
	}
}

// Wrong-typed store values must be dropped, not rendered as bare TOML words
// that break the whole generated config.
func TestWrongTypesAreDropped(t *testing.T) {
	store := map[string]any{"desktop": map[string]any{"input": map[string]any{
		"leftHanded": "yes", "naturalScroll": "maybe", "tapToClick": 5,
		"middleClickPaste": "true", "numlockByDefault": "on",
		"repeatRate": "fast", "kbLayout": 123,
	}, "cursor": map[string]any{"inactiveTimeout": "soon"}},
		"wm": map[string]any{"umbriel": map[string]any{
			"warpMouseToFocus": "yes", "focusFollowsMouseScroll": "x",
			"dndEdgeViewScrollTriggerWidth": "wide", "modKey": 9,
		}}}
	ins, _, _ := inputSettings(store)
	ws, _, _ := wmSettings(store)
	body := renderInputToml(ins) + renderInputToml(ws)
	t.Logf("rendered:\n%s", body)
	// Values that cannot be expressed must not reach the TOML as bare words.
	for _, bad := range []string{"= yes", "= maybe", "= true\n", "= fast", "= soon", "= wide", "= x\n"} {
		if strings.Contains(body, bad) {
			t.Errorf("invalid TOML token rendered: %q in\n%s", bad, body)
		}
	}
}

func TestNormalizeModeRejectsNonFinite(t *testing.T) {
	for _, mode := range []string{"1920x1080@NaN", "1920x1080@+Inf", "1920x1080@Inf", "1920x1080@-Inf"} {
		if got := normalizeMode(mode); got != "" {
			t.Fatalf("normalizeMode(%q) = %q, want empty", mode, got)
		}
	}
}

func TestUnconsumedLeavesReported(t *testing.T) {
	store := map[string]any{"desktop": map[string]any{
		"input":  map[string]any{"swipeInvert": true, "sensitivity": 0.0},
		"cursor": map[string]any{"size": 24.0},
	}}
	mapped := map[string]bool{"desktop.input.sensitivity": true}
	rows := unconsumedLeaves(store, mapped)
	if len(rows) != 2 {
		t.Fatalf("expected 2 unhonoured rows, got %+v", rows)
	}
	keys := map[string]bool{}
	for _, r := range rows {
		keys[r.Key] = true
		if r.Reason == "" {
			t.Fatalf("empty reason for %q", r.Key)
		}
	}
	if !keys["desktop.input.swipeInvert"] || !keys["desktop.cursor.size"] {
		t.Fatalf("missing expected keys: %+v", keys)
	}
}

func TestPreviewDoesNotWrite(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	store := t.TempDir() + "/store.json"
	if err := os.WriteFile(store, []byte(`{"desktop":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := runApply([]string{"--preview", store}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "umbriel", "settings.toml")); !os.IsNotExist(err) {
		t.Fatalf("preview wrote settings.toml: %v", err)
	}
}

func TestResolvedBindsDisabledRebindStaysDisabled(t *testing.T) {
	// The Hub records a disabled chord under its shipped key even after a rebind.
	lines, _, _, _ := resolvedBinds(
		map[string]string{"SUPER + Q": "SUPER + Z"},
		[]string{"SUPER + Q"},
		nil,
	)
	for _, l := range lines {
		if l.chord == "Mod+Z" {
			t.Fatal("disabled rebind target was emitted")
		}
	}
}

func TestResolvedBindsStableCollisionWinner(t *testing.T) {
	rebinds := map[string]string{
		"SUPER + Q": "SUPER + Z",
		"SUPER + W": "SUPER + Z",
	}
	first, _ := renderBinds(rebinds, nil, nil, wm.NumberRowFor("us", ""))
	for i := 0; i < 20; i++ {
		got, _ := renderBinds(rebinds, nil, nil, wm.NumberRowFor("us", ""))
		if got != first {
			t.Fatal("collision winner changed between applies")
		}
	}
}

func TestInvalidKeyNamesRejected(t *testing.T) {
	if _, ok := umbrielChord("SUPER + not-a-key"); ok {
		t.Fatal("hyphenated token accepted as a key")
	}
	for _, good := range []string{"SUPER + KP_End", "XF86AudioMute", "SUPER + equal", "SUPER + bracketleft"} {
		if _, ok := umbrielChord(good); !ok {
			t.Fatalf("valid key %q rejected", good)
		}
	}
}

func TestFlippedTransformNotWritten(t *testing.T) {
	body := string(monitorsToml([]wm.OutputLayout{{Name: "x", Enabled: true, Transform: 5}}))
	if strings.Contains(body, "transform") {
		t.Fatalf("flipped transform written:\n%s", body)
	}
}

// A hand-edited store can carry an empty section name, and slicing it crashed
// the whole apply, so a compositor switch could not be previewed.
func TestUnconsumedLeavesSurvivesAnEmptySectionName(t *testing.T) {
	store := map[string]any{"wm": map[string]any{"": map[string]any{"a": 1.0}}}
	rows := unconsumedLeaves(store, map[string]bool{})
	if len(rows) != 1 || rows[0].Key != "wm." {
		t.Fatalf("rows = %+v, want one row for the empty section", rows)
	}
	if rows[0].Reason == "" {
		t.Fatal("the empty section was reported without a reason")
	}
}

// A literal null decodes to a nil map without an error, which reported every
// setting honoured while writing the shipped defaults over the user's.
func TestReadStoreRejectsANullStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "desktop.json")
	if err := os.WriteFile(path, []byte("null"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := readStore(path); err == nil {
		t.Fatal("a null store was accepted")
	}
}

func TestApplySeedsMissingIncludesWithoutStore(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	store := filepath.Join(home, "ryoku", "desktop.json")
	var buf bytes.Buffer
	old := stdout
	stdout = bufio.NewWriter(&buf)
	defer func() { stdout = old }()
	apply := func(args ...string) wm.ApplyReport {
		t.Helper()
		buf.Reset()
		if err := runApply(args); err != nil {
			t.Fatal(err)
		}
		if err := stdout.Flush(); err != nil {
			t.Fatal(err)
		}
		var report wm.ApplyReport
		if err := json.Unmarshal(buf.Bytes(), &report); err != nil {
			t.Fatal(err)
		}
		return report
	}
	dir := filepath.Join(home, "umbriel")
	if report := apply("--preview", store); len(report.Written) != 0 {
		t.Fatal(report)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("preview wrote config: %v", err)
	}
	if report := apply(store); len(report.Written) != 2 {
		t.Fatal(report)
	}
	for _, file := range []string{"settings.toml", "rebinds.toml"} {
		body, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil || len(body) == 0 {
			t.Fatalf("%s: %v, bytes=%d", file, err, len(body))
		}
	}
	if report := apply(store); len(report.Written) != 0 {
		t.Fatalf("second apply rewrote files: %+v", report)
	}
	settings := filepath.Join(dir, "settings.toml")
	if err := os.WriteFile(settings, []byte("# preserved\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "rebinds.toml")); err != nil {
		t.Fatal(err)
	}
	if report := apply(store); len(report.Written) != 1 || report.Written[0] != "umbriel/rebinds.toml" {
		t.Fatal(report)
	}
	if got, err := os.ReadFile(settings); err != nil || string(got) != "# preserved\n" {
		t.Fatalf("existing settings changed: %q, %v", got, err)
	}
	if _, err := os.Stat(store); !os.IsNotExist(err) {
		t.Fatalf("apply wrote a store: %v", err)
	}
}

func TestApplyRefusesBrokenStore(t *testing.T) {
	for _, kind := range []string{"malformed", "null", "directory", "dangling link", "other missing path"} {
		t.Run(kind, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("XDG_CONFIG_HOME", home)
			t.Setenv("XDG_STATE_HOME", t.TempDir())
			store := filepath.Join(home, "ryoku", "desktop.json")
			if err := os.MkdirAll(filepath.Dir(store), 0o755); err != nil {
				t.Fatal(err)
			}
			var err error
			switch kind {
			case "malformed":
				err = os.WriteFile(store, []byte("{"), 0o644)
			case "null":
				err = os.WriteFile(store, []byte("null"), 0o644)
			case "directory":
				err = os.Mkdir(store, 0o755)
			case "dangling link":
				err = os.Symlink(store+".missing", store)
			case "other missing path":
				store = filepath.Join(home, "backup.json")
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := runApply([]string{store}); err == nil {
				t.Fatalf("accepted %s", kind)
			}
			if _, err := os.Stat(filepath.Join(home, "umbriel")); !os.IsNotExist(err) {
				t.Fatalf("generated defaults over broken store: %v", err)
			}
		})
	}
}

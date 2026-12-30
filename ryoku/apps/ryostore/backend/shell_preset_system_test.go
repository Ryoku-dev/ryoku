package main

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// fakeLook stands in for Ryoku's writers: the Hub's desktop writer and the
// compositor's dry run behind it, ryogami's settings and wallpaper, fontconfig.
type fakeLook struct {
	t         *testing.T
	mode      string
	unhonored map[string]bool
	fonts     map[string]bool
	calls     []string
}

func installFakeLook(t *testing.T) *fakeLook {
	t.Helper()
	fake := &fakeLook{t: t, mode: "smart", unhonored: map[string]bool{}, fonts: map[string]bool{}}
	run, installed := lookRun, lookFontInstalled
	t.Cleanup(func() { lookRun, lookFontInstalled = run, installed })
	lookFontInstalled = func(family string) bool { return fake.fonts[family] }
	lookRun = fake.run
	return fake
}

func (fake *fakeLook) outputsPath() string {
	return filepath.Join(os.Getenv("XDG_CACHE_HOME"), "ryogami", "outputs.json")
}

func (fake *fakeLook) run(name string, args ...string) ([]byte, error) {
	t := fake.t
	call := name + " " + strings.Join(args, " ")
	fake.calls = append(fake.calls, call)
	switch {
	case name == "ryoku-hub" && len(args) == 3 && args[0] == "desktop" && args[1] == "unhonored":
		var draft struct {
			Desktop struct {
				Appearance map[string]any `json:"appearance"`
			} `json:"desktop"`
		}
		if err := json.Unmarshal([]byte(args[2]), &draft); err != nil {
			t.Fatal(err)
		}
		rows := []map[string]string{}
		for leaf := range draft.Desktop.Appearance {
			if fake.unhonored[leaf] {
				rows = append(rows, map[string]string{"key": "desktop.appearance." + leaf, "reason": "cannot"})
			}
		}
		return json.Marshal(rows)
	case name == "ryoku-hub" && len(args) == 3 && args[0] == "desktop" && args[1] == "save":
		return nil, atomicWrite(desktopConfigPath(), []byte(args[2]), 0o644)
	case name == "ryogami" && call == "ryogami settings get theme.mode":
		return json.Marshal(fake.mode)
	case name == "ryogami" && len(args) == 4 && args[0] == "settings" && args[1] == "set" && args[2] == "theme.mode":
		fake.mode = args[3]
		return nil, nil
	case name == "ryogami" && len(args) == 5 && args[0] == "wallpaper" && args[1] == "set" && args[2] == "--screen":
		outputs, err := readConfigState(fake.outputsPath())
		if err != nil {
			t.Fatal(err)
		}
		outputs[args[3]] = map[string]any{"path": args[4]}
		return nil, writeConfigState(fake.outputsPath(), outputs)
	}
	t.Fatalf("unexpected writer call: %s", call)
	return nil, nil
}

const lookDuskScheme = `{"dark":{"mPrimary":"#AA0000","mShadow":"#010203","mSurface":"#101010"},"light":{"mPrimary":"#00AA00","mShadow":"#0a0b0c","mSurface":"#f0f0f0"}}`

// lookFixture ships demo with a default preset carrying system, a second
// preset, a colour scheme and a wallpaper, over a user look to restore.
func lookFixture(t *testing.T, system string) (*shellFixture, *fakeLook) {
	t.Helper()
	f := newShellFixture(t)
	fake := installFakeLook(t)
	f.addShipped("orpheus", shippedTOML("orpheus"))
	f.addShipped("demo", defaultPresetTOML("demo", `
[[provides.preset]]
id = "demo-night"
name = "Night"
file = "data/presets/demo-night.json"

[[provides.colorscheme]]
id = "demo-dusk"
name = "Dusk"
file = "data/colorschemes/demo-dusk.json"
`))
	root := filepath.Join(f.shipped, "subshells", "demo")
	writeShellTestFile(t, filepath.Join(root, "data", "colorschemes", "demo-dusk.json"), lookDuskScheme, 0o644)
	writeShellTestFile(t, filepath.Join(root, "data", "wallpapers", "night.png"), "night pixels", 0o644)
	writeShellTestFile(t, filepath.Join(root, "data", "presets", "demo-default.json"),
		`{"components":{"launcher":"demo-search"},"settings":{},"system":`+system+`}`, 0o644)
	writeShellTestFile(t, filepath.Join(root, "data", "presets", "demo-night.json"),
		`{"components":{},"settings":{},"system":{"windows":{"gapsIn":9},"mode":"light","fonts":{"mono":"Roboto Condensed"}}}`, 0o644)

	f.writeConfig("shell.json", map[string]any{
		"barStyle": "orpheus", "fontFamily": "Geologica",
		"theme": map[string]any{"theme": "Default", "colours": "ryoku"},
	})
	f.writeConfig("launcher.json", map[string]any{"variant": "orpheus"})
	f.writeConfig("desktop.json", map[string]any{
		"desktop": map[string]any{"appearance": map[string]any{"gapsIn": 5, "rounding": 10}},
		"wm":      map[string]any{"other": map[string]any{"keep": true}},
	})
	oldWall := filepath.Join(f.home, "old.png")
	writeShellTestFile(t, oldWall, "old pixels", 0o644)
	writeTestConfig(t, fake.outputsPath(), map[string]any{"DP-1": map[string]any{"path": oldWall}})
	fake.fonts["Roboto Condensed"] = true
	return f, fake
}

const lookFullSystem = `{
	"windows": {"gapsIn": 2, "gapsOut": 4, "rounding": 16, "borderSize": 2,
		"activeBorder": "primary", "inactiveBorder": "#112233",
		"shadow": {"enabled": true, "range": 8, "opacity": 0.5, "color": "shadow"},
		"blur": {"enabled": true, "size": 4, "passes": 2}},
	"fonts": {"ui": "Roboto Condensed", "uiSize": 14, "mono": "Missing Mono", "monoSize": 13},
	"mode": "oled",
	"colorscheme": "demo-dusk",
	"wallpaper": "data/wallpapers/night.png"
}`

func lookAppearance(f *shellFixture) map[string]any {
	desktop, _ := f.readConfig("desktop.json")["desktop"].(map[string]any)
	appearance, _ := desktop["appearance"].(map[string]any)
	return appearance
}

func TestPresetSystemAppliesEveryPartThroughRyokuWriters(t *testing.T) {
	f, fake := lookFixture(t, lookFullSystem)
	if err := applySubshellPreset("demo"); err != nil {
		t.Fatal(err)
	}

	want := map[string]any{
		"gapsIn": float64(2), "gapsOut": float64(4), "rounding": float64(16), "borderSize": float64(2),
		"activeBorder": "#aa0000", "inactiveBorder": "#112233", "borderFollowsPalette": false,
		"shadowEnabled": true, "shadowRange": float64(8), "shadowColor": "#010203",
		"blurEnabled": true, "blurSize": float64(4), "blurPasses": float64(2),
	}
	if got := lookAppearance(f); !reflect.DeepEqual(got, want) {
		t.Fatalf("window look = %v, want %v", got, want)
	}
	if other := f.readConfig("desktop.json")["wm"].(map[string]any)["other"]; other == nil {
		t.Fatal("desktop save dropped the compositor's own namespace")
	}
	shell := f.readConfig("shell.json")
	theme, _ := shell["theme"].(map[string]any)
	if shell["fontFamily"] != "Roboto Condensed" || shell["fontSize"] != float64(14) || theme["theme"] != "demo-dusk" || theme["colours"] != "wallpaper" {
		t.Fatalf("fonts or colours not applied: %v", shell)
	}
	if _, set := shell["terminalFontFamily"]; set {
		t.Fatal("a font that is not installed was applied")
	}
	if shell["barStyle"] != "demo" || f.readConfig("launcher.json")["variant"] != "demo-search" {
		t.Fatal("the shell part of the preset was not applied")
	}
	if fake.mode != "dark" {
		t.Fatalf("oled applied as %q, want dark", fake.mode)
	}
	outputs, _ := readConfigState(fake.outputsPath())
	wall, _ := outputs["*"].(map[string]any)
	placed, _ := wall["path"].(string)
	if raw, err := os.ReadFile(placed); err != nil || string(raw) != "night pixels" || !strings.Contains(placed, filepath.Join("Pictures", "Wallpapers")) {
		t.Fatalf("wallpaper = %q (%v)", placed, err)
	}
	if owner := colorschemeOwner(filepath.Join(dataHome(), "ryoku", "themes", "demo-dusk")); owner != "subshells/demo" {
		t.Fatalf("scheme not in the colour library: owner %q", owner)
	}
	if !lookRestoreExists() {
		t.Fatal("no snapshot kept")
	}
	index := f.readIndex()
	if !index.LookRestore {
		t.Fatal("index does not report the snapshot")
	}
	for _, preset := range indexItem(t, index, "subshells", "demo").Provides[presetKind] {
		want := map[string][]string{"demo-default": presetSystemPartOrder, "demo-night": {"windows", "fonts", "mode"}}[preset.ID]
		if !reflect.DeepEqual(preset.SystemParts, want) {
			t.Fatalf("%s system parts = %v, want %v", preset.ID, preset.SystemParts, want)
		}
	}
}

func TestPresetSystemSecondApplyKeepsFirstSnapshotAndRestoreReturnsEverything(t *testing.T) {
	f, fake := lookFixture(t, lookFullSystem)
	if err := applySubshellPreset("demo"); err != nil {
		t.Fatal(err)
	}
	if err := applyLookPreset("demo", "demo-night", io.Discard); err != nil {
		t.Fatal(err)
	}
	if got := lookAppearance(f)["gapsIn"]; got != float64(9) || fake.mode != "light" {
		t.Fatalf("second preset not applied: gapsIn=%v mode=%s", got, fake.mode)
	}
	snapshot, exists, err := readLookSnapshot()
	if err != nil || !exists {
		t.Fatal(exists, err)
	}
	if snapshot.Preset != "demo-default" || string(snapshot.Values["desktop.appearance.gapsIn"]) != "5" || string(snapshot.Values["mode"]) != `"smart"` {
		t.Fatalf("second apply replaced the first snapshot: %+v", snapshot)
	}
	if string(snapshot.Values["shell.terminalFontFamily"]) != "null" {
		t.Fatalf("second apply did not keep the user's own value of a newly touched key: %s", snapshot.Values["shell.terminalFontFamily"])
	}
	// the snapshot keeps the first theme, the index names the last one applied
	if got, want := f.readIndex().LookApplied, (&lookApplied{Item: "demo", Category: "subshells", Preset: "demo-night"}); got == nil || *got != *want {
		t.Fatalf("lookApplied = %+v, want %+v", got, want)
	}

	if err := runInternal([]string{"look-restore"}); err != nil {
		t.Fatal(err)
	}
	if got, want := lookAppearance(f), map[string]any{"gapsIn": float64(5), "rounding": float64(10)}; !reflect.DeepEqual(got, want) {
		t.Fatalf("window look after restore = %v, want %v", got, want)
	}
	shell := f.readConfig("shell.json")
	theme, _ := shell["theme"].(map[string]any)
	if shell["fontFamily"] != "Geologica" || theme["theme"] != "Default" || theme["colours"] != "ryoku" {
		t.Fatalf("shell look not restored: %v", shell)
	}
	for _, key := range []string{"fontSize", "terminalFontFamily"} {
		if _, set := shell[key]; set {
			t.Fatalf("restore left %s set: %v", key, shell)
		}
	}
	if shell["barStyle"] != "demo" {
		t.Fatal("restore changed the shell selection, which is not part of the look")
	}
	if fake.mode != "smart" {
		t.Fatalf("mode after restore = %q", fake.mode)
	}
	outputs, _ := readConfigState(fake.outputsPath())
	if wall, _ := outputs["DP-1"].(map[string]any); wall["path"] != filepath.Join(f.home, "old.png") {
		t.Fatalf("wallpaper not restored: %v", outputs)
	}
	if lookRestoreExists() {
		t.Fatal("restore kept the snapshot")
	}
	if index := f.readIndex(); index.LookRestore || index.LookApplied != nil {
		t.Fatal("index still reports a snapshot")
	}
	if err := restoreLook(); err == nil {
		t.Fatal("restored with no snapshot")
	}
}

func TestPresetSystemRefusesUnknownKeysAndForeignSchemes(t *testing.T) {
	for name, system := range map[string]string{
		"unknown part":         `{"sound": "loud"}`,
		"unknown window key":   `{"windows": {"gapz": 2}}`,
		"unknown nested key":   `{"windows": {"shadow": {"blur": 2}}}`,
		"foreign colorscheme":  `{"colorscheme": "someone-elses"}`,
		"bad mode":             `{"mode": "sepia"}`,
		"bad colour":           `{"windows": {"activeBorder": "accent"}}`,
		"wallpaper not a file": `{"wallpaper": "data/wallpapers/missing.png"}`,
		"wallpaper escapes":    `{"wallpaper": "../orpheus/item.toml"}`,
		"fractional gap":       `{"windows": {"gapsIn": 2.5}}`,
	} {
		t.Run(name, func(t *testing.T) {
			f, fake := lookFixture(t, system)
			if err := applySubshellPreset("demo"); err == nil {
				t.Fatal("accepted")
			}
			if f.readConfig("shell.json")["barStyle"] != "orpheus" {
				t.Fatal("a refused preset changed the selection")
			}
			if lookRestoreExists() || len(fake.calls) != 0 {
				t.Fatalf("a refused preset touched the look: %v", fake.calls)
			}
		})
	}
}

func TestPresetSystemSkipsKeysTheCompositorCannotExpress(t *testing.T) {
	f, fake := lookFixture(t, `{"windows": {"gapsIn": 3, "blur": {"enabled": true, "size": 4, "passes": 2}}}`)
	fake.unhonored = map[string]bool{"blurEnabled": true, "blurSize": true, "blurPasses": true}
	if err := applySubshellPreset("demo"); err != nil {
		t.Fatal(err)
	}
	if got, want := lookAppearance(f), map[string]any{"gapsIn": float64(3), "rounding": float64(10)}; !reflect.DeepEqual(got, want) {
		t.Fatalf("window look = %v, want %v", got, want)
	}
	snapshot, _, err := readLookSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	if _, kept := snapshot.Values["desktop.appearance.blurEnabled"]; kept || len(snapshot.Values) != 1 {
		t.Fatalf("snapshot holds keys never written: %v", snapshot.Values)
	}
}

func TestLookForgetDropsTheSnapshotWithoutRestoring(t *testing.T) {
	f, fake := lookFixture(t, `{"mode": "light"}`)
	if err := applySubshellPreset("demo"); err != nil {
		t.Fatal(err)
	}
	if err := runInternal([]string{"look-forget"}); err != nil {
		t.Fatal(err)
	}
	if index := f.readIndex(); lookRestoreExists() || index.LookRestore || index.LookApplied != nil || fake.mode != "light" {
		t.Fatalf("forget restored or kept the snapshot: mode=%s", fake.mode)
	}
	if err := runInternal([]string{"look-forget"}); err != nil {
		t.Fatalf("forget with no snapshot: %v", err)
	}
}

// A store item is a packed bundle until its first use, so the wallpaper its
// preset names has to be unpacked before the look is planned.
func TestStoredPresetFindsItsWallpaperBeforeTheFirstUse(t *testing.T) {
	f := newShellFixture(t)
	fake := installFakeLook(t)
	f.writeConfig("shell.json", map[string]any{})
	f.writeConfig("launcher.json", map[string]any{})
	preset := `{"components":{},"settings":{},"system":{"wallpaper":"data/wallpapers/night.png"}}`
	var data any
	if err := json.Unmarshal([]byte(preset), &data); err != nil {
		t.Fatal(err)
	}
	shell := testShellManifest()
	shell.Provides[presetKind] = []ShellContribution{{ID: "demo-default", Name: "Demo", File: "data/presets/demo-default.json", Data: data}}
	entry := f.addCatalogueItem("subshells", "demo", shell, append(defaultShellFiles(),
		shellTestFile{path: "data/presets/demo-default.json", body: preset},
		shellTestFile{path: "data/wallpapers/night.png", body: "night pixels"}), nil)
	if err := installProduct(context.Background(), f.cache(), "subshells", entry); err != nil {
		t.Fatal(err)
	}
	if err := applySubshellPreset("demo"); err != nil {
		t.Fatal(err)
	}
	outputs, _ := readConfigState(fake.outputsPath())
	wall, _ := outputs["*"].(map[string]any)
	placed, _ := wall["path"].(string)
	if raw, err := os.ReadFile(placed); err != nil || string(raw) != "night pixels" {
		t.Fatalf("wallpaper = %q (%v)", placed, err)
	}
}

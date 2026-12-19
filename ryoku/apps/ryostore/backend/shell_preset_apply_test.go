package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// namedPresetFixture ships demo with its default preset and a second, named
// preset carrying parts, settings and a system block, over a user's own look.
func namedPresetFixture(t *testing.T) (*shellFixture, *fakeLook) {
	t.Helper()
	f := newShellFixture(t)
	fake := installFakeLook(t)
	f.addShipped("orpheus", shippedTOML("orpheus"))
	f.addShipped("demo", defaultPresetTOML("demo", `
[[provides.preset]]
id = "demo-manga"
name = "Manga"
file = "data/presets/demo-manga.json"
`))
	root := filepath.Join(f.shipped, "subshells", "demo", "data", "presets")
	writeShellTestFile(t, filepath.Join(root, "demo-default.json"),
		`{"components":{"launcher":"demo-search"},"settings":{"demo.panel.compact":false}}`, 0o644)
	writeShellTestFile(t, filepath.Join(root, "demo-manga.json"),
		`{"components":{"bar":"demo","clipboard":"demo-clip","launcher":"demo-search"},"settings":{"demo.panel.compact":true},
		"system":{"windows":{"gapsIn":7},"mode":"light"}}`, 0o644)
	f.writeConfig("shell.json", map[string]any{"subshell": "orpheus", "barStyle": "orpheus", "unrelated": "keep"})
	f.writeConfig("launcher.json", map[string]any{"variant": "orpheus"})
	f.writeConfig("desktop.json", map[string]any{"desktop": map[string]any{"appearance": map[string]any{"gapsIn": 5}}})
	return f, fake
}

// presetFiles is every config file a preset apply may write, as bytes.
func presetFiles(t *testing.T) map[string]string {
	t.Helper()
	files := map[string]string{}
	for _, path := range []string{defaultShellConfigPath(), defaultLauncherConfigPath(), desktopConfigPath(), lookRestorePath()} {
		raw, err := os.ReadFile(path)
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		files[path] = string(raw)
	}
	return files
}

func TestShellsApplyNamedPresetWritesPartsSettingsAndSystem(t *testing.T) {
	f, fake := namedPresetFixture(t)
	if err := runInternal([]string{"shells-apply", "demo", "demo-manga"}); err != nil {
		t.Fatal(err)
	}
	shell, launcher := f.readConfig("shell.json"), f.readConfig("launcher.json")
	designs, _ := shell["designs"].(map[string]any)
	demo, _ := shell["demo"].(map[string]any)
	panel, _ := demo["panel"].(map[string]any)
	if shell["barStyle"] != "demo" || designs["clipboard"] != "demo-clip" || launcher["variant"] != "demo-search" || panel["compact"] != true {
		t.Fatalf("preset parts or settings not written: shell=%v launcher=%v", shell, launcher)
	}
	// like the Hub, only the complete desktop's own preset records the subshell
	if shell["subshell"] != "orpheus" || shell["unrelated"] != "keep" {
		t.Fatalf("named preset changed what it does not name: %v", shell)
	}
	if got := lookAppearance(f)["gapsIn"]; got != float64(7) || fake.mode != "light" {
		t.Fatalf("system part not applied: gapsIn=%v mode=%s", got, fake.mode)
	}
	snapshot, kept, err := readLookSnapshot()
	if err != nil || !kept {
		t.Fatalf("no snapshot of the user's look (%v)", err)
	}
	if snapshot.Item != "subshells/demo" || snapshot.Preset != "demo-manga" || string(snapshot.Values["desktop.appearance.gapsIn"]) != "5" {
		t.Fatalf("snapshot = %+v", snapshot)
	}
}

func TestShellsApplyDefaultPresetByNameIsTheSubshellApply(t *testing.T) {
	f, _ := namedPresetFixture(t)
	if err := runInternal([]string{"shells-apply", "demo", "demo-default"}); err != nil {
		t.Fatal(err)
	}
	byName := f.readConfig("shell.json")
	f.writeConfig("shell.json", map[string]any{"subshell": "orpheus", "barStyle": "orpheus", "unrelated": "keep"})
	if err := runInternal([]string{"shells-apply", "demo"}); err != nil {
		t.Fatal(err)
	}
	if bare := f.readConfig("shell.json"); !reflect.DeepEqual(byName, bare) || bare["subshell"] != "demo" || bare["barStyle"] != "demo" {
		t.Fatalf("default by name %v, bare apply %v", byName, bare)
	}
}

func TestShellsApplyWithoutPresetKeepsTheDefaultApply(t *testing.T) {
	f, fake := namedPresetFixture(t)
	if err := runInternal([]string{"shells-apply", "demo"}); err != nil {
		t.Fatal(err)
	}
	shell := f.readConfig("shell.json")
	demo, _ := shell["demo"].(map[string]any)
	panel, _ := demo["panel"].(map[string]any)
	if shell["subshell"] != "demo" || shell["barStyle"] != "demo" || panel["compact"] != false || f.readConfig("launcher.json")["variant"] != "demo-search" {
		t.Fatalf("default apply changed: %v", shell)
	}
	if _, set := shell["designs"]; set {
		t.Fatalf("the default apply took the named preset's parts: %v", shell)
	}
	if lookRestoreExists() || len(fake.calls) != 0 || lookAppearance(f)["gapsIn"] != float64(5) {
		t.Fatalf("a default without a system block touched the look: %v", fake.calls)
	}
}

func TestShellsApplyRefusesUnknownPresetOrItemWithoutWriting(t *testing.T) {
	namedPresetFixture(t)
	before := presetFiles(t)
	for _, args := range [][]string{
		{"shells-apply", "demo", "demo-missing"},
		{"shells-apply", "missing", "missing-default"},
		{"shells-apply", "demo", "demo-manga", "extra"},
		{"shells-apply"},
	} {
		if err := runInternal(args); err == nil {
			t.Fatalf("%v accepted", args)
		}
	}
	if after := presetFiles(t); !reflect.DeepEqual(before, after) {
		t.Fatalf("a refused apply wrote:\nbefore %v\nafter  %v", before, after)
	}
}

func TestShellsApplyRefusesABadSystemBlockBeforeAnyPart(t *testing.T) {
	f, _ := namedPresetFixture(t)
	writeShellTestFile(t, filepath.Join(f.shipped, "subshells", "demo", "data", "presets", "demo-manga.json"),
		`{"components":{"bar":"demo"},"settings":{},"system":{"colorscheme":"someone-elses"}}`, 0o644)
	before := presetFiles(t)
	if err := runInternal([]string{"shells-apply", "demo", "demo-manga"}); err == nil {
		t.Fatal("accepted a foreign colour scheme")
	}
	if after := presetFiles(t); !reflect.DeepEqual(before, after) {
		t.Fatal("a refused system block left parts written")
	}
}

func TestPresetMissesPartsOnlyForPartsNothingServes(t *testing.T) {
	namedPresetFixture(t)
	for components, want := range map[string]bool{
		`{"bar":"demo","clipboard":"demo-clip","dock":"ryoku"}`: false,
		`{"clipboard":""}`:               false,
		`{"clipboard":"elsewhere-clip"}`: true,
		`{"bar":"elsewhere"}`:            true,
	} {
		var data any
		if err := json.Unmarshal([]byte(`{"components":`+components+`}`), &data); err != nil {
			t.Fatal(err)
		}
		preset, err := decodeSubshellPreset(ShellContribution{ID: "probe", Data: data})
		if err != nil {
			t.Fatal(err)
		}
		if got, err := presetMissesParts(preset); err != nil || got != want {
			t.Fatalf("%s misses parts = %v (%v), want %v", components, got, err, want)
		}
	}
}

// switching the whole desktop leaves nothing of the subshell it replaces: a kind
// the new default preset names nothing for, still on another store subshell's
// part (0xta's recording island under end-4-PC), goes back to Ryoku's own, in
// shell.json and launcher.json alike. A part of a store item of independent
// components, a part of a subshell shipped with Ryoku, a flat design no item
// provides, and the new subshell's own picks stay.
func TestShellsApplyWholeHandsOtherSubshellsPartsBack(t *testing.T) {
	f := newShellFixture(t)
	f.addShipped("orpheus", shippedTOML("orpheus")+`
[[provides.notification]]
id = "orpheus-card"
name = "Card"
entry = "qml/Scene.qml"
`)
	f.addShipped("demo", defaultPresetTOML("demo", `
[[provides.recording]]
id = "demo-rec"
name = "Rec"
entry = "qml/rec/Main.qml"
`))
	writeShellTestFile(t, filepath.Join(f.shipped, "subshells", "demo", "data", "presets", "demo-default.json"),
		`{"components":{"clipboard":"demo-clip"}}`, 0o644)
	rival := testShellManifest()
	for kind, id := range map[string]string{"launcher": "rival-search", "clipboard": "rival-clip", "recording": "rival-rec", "dock": "rival-dock"} {
		rival.Provides[kind] = []ShellContribution{{ID: id, Name: id, Entry: "qml/Scene.qml"}}
	}
	f.addCatalogueItem("subshells", "rival", rival, defaultShellFiles(), nil)
	kit := testShellManifest()
	kit.ComponentsOnly, kit.StandaloneBar = true, true
	kit.Provides["osd"] = []ShellContribution{{ID: "kit-osd", Name: "OSD", Entry: "qml/Scene.qml"}}
	f.addCatalogueItem("subshells", "kit", kit, defaultShellFiles(), nil)
	provs := []Provider{newShellItemProvider("subshells", f.cache())}
	for _, id := range []string{"rival", "kit"} {
		if err := runInstall(provs, []string{"subshells", id}); err != nil {
			t.Fatalf("install %s: %v", id, err)
		}
	}
	f.writeConfig("shell.json", map[string]any{
		"subshell": "rival", "barStyle": "rival", "unrelated": "keep",
		"designs": map[string]any{"clipboard": "rival-clip", "recording": "rival-rec", "osd": "kit-osd", "notification": "orpheus-card", "polkit": "glass"},
		"dock":    map[string]any{"design": "rival-dock", "enabled": true},
	})
	f.writeConfig("launcher.json", map[string]any{"variant": "rival-search", "columns": float64(8)})
	if err := runInternal([]string{"shells-apply", "demo"}); err != nil {
		t.Fatal(err)
	}
	shell, launcher := f.readConfig("shell.json"), f.readConfig("launcher.json")
	designs, _ := shell["designs"].(map[string]any)
	wantDesigns := map[string]any{"clipboard": "demo-clip", "recording": "ryoku", "osd": "kit-osd", "notification": "orpheus-card", "polkit": "glass"}
	if !reflect.DeepEqual(designs, wantDesigns) {
		t.Fatalf("designs = %v, want %v", designs, wantDesigns)
	}
	if dock, _ := shell["dock"].(map[string]any); dock["design"] != "ryoku" || dock["enabled"] != true {
		t.Fatalf("dock = %v, want Ryoku's design and the switch kept", shell["dock"])
	}
	if _, kept := launcher["variant"]; kept || launcher["columns"] != float64(8) {
		t.Fatalf("launcher = %v, want the rival's variant gone and the rest kept", launcher)
	}
	if shell["subshell"] != "demo" || shell["barStyle"] != "demo" || shell["unrelated"] != "keep" {
		t.Fatalf("shell = %v", shell)
	}

	// a named preset is not a switch: it changes only what it names
	f.writeConfig("shell.json", map[string]any{"designs": map[string]any{"recording": "rival-rec"}})
	writeShellTestFile(t, filepath.Join(f.shipped, "subshells", "demo", "data", "presets", "demo-manga.json"),
		`{"components":{"clipboard":"demo-clip"}}`, 0o644)
	f.addShipped("demo", defaultPresetTOML("demo", `
[[provides.preset]]
id = "demo-manga"
name = "Manga"
file = "data/presets/demo-manga.json"
`))
	if err := runInternal([]string{"shells-apply", "demo", "demo-manga"}); err != nil {
		t.Fatal(err)
	}
	if designs, _ := f.readConfig("shell.json")["designs"].(map[string]any); designs["recording"] != "rival-rec" {
		t.Fatalf("a named preset reset a part it does not name: %v", designs)
	}
}

// Chroma's preset names its desktop widget set. Widgets are switched on per
// widget, not by one setting, so the apply skips that kind and writes the
// rest instead of failing with "cannot be selected", and the preset then
// reads as the one in use.
func TestShellsApplyPresetNamingDesktopWidgetsAppliesTheRest(t *testing.T) {
	f, _ := namedPresetFixture(t)
	writeShellTestFile(t, filepath.Join(f.shipped, "subshells", "demo", "data", "presets", "demo-manga.json"),
		`{"components":{"bar":"demo","launcher":"demo-search","desktopWidgets":"demo-widgets"}}`, 0o644)
	if err := runInternal([]string{"shells-apply", "demo", "demo-manga"}); err != nil {
		t.Fatal(err)
	}
	if shell, launcher := f.readConfig("shell.json"), f.readConfig("launcher.json"); shell["barStyle"] != "demo" || launcher["variant"] != "demo-search" {
		t.Fatalf("preset parts not written: shell=%v launcher=%v", shell, launcher)
	}
	components := map[string]string{"bar": "demo", "launcher": "demo-search", "desktopWidgets": "demo-widgets"}
	if !presetSelected(components, readShellSelections()) {
		t.Fatal("the applied preset does not read as selected")
	}
	// a kind components.json does not know is still refused
	writeShellTestFile(t, filepath.Join(f.shipped, "subshells", "demo", "data", "presets", "demo-manga.json"),
		`{"components":{"launcher":"demo-search","nosuchkind":"x"}}`, 0o644)
	if err := runInternal([]string{"shells-apply", "demo", "demo-manga"}); err == nil {
		t.Fatal("a preset naming an unknown kind applied")
	}
}

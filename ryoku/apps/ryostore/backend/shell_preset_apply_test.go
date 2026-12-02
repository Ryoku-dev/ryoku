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

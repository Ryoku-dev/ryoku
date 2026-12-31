package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

var repoComponentKindsPath = filepath.Join("..", "..", "..", "shell", "quickshell", "shell", "components.json")

// TestMain gives every test the shipped kinds table: a test without a shell
// fixture reads it from a private shell config root.
func TestMain(m *testing.M) {
	code, err := runWithComponentKinds(m)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(code)
}

func runWithComponentKinds(m *testing.M) (int, error) {
	raw, err := os.ReadFile(repoComponentKindsPath)
	if err != nil {
		return 0, err
	}
	root, err := os.MkdirTemp("", "ryostore-kinds-")
	if err != nil {
		return 0, err
	}
	defer os.RemoveAll(root)
	if err := os.WriteFile(filepath.Join(root, "components.json"), raw, 0o644); err != nil {
		return 0, err
	}
	if err := os.Setenv("RYOSTORE_SHIPPED_ROOT", root); err != nil {
		return 0, err
	}
	return m.Run(), nil
}

func repoComponentKinds(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile(repoComponentKindsPath)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestShippedComponentKindsAreValid(t *testing.T) {
	kinds, err := loadComponentKinds()
	if err != nil {
		t.Fatal(err)
	}
	byID := componentKindsByID(kinds)
	families := map[string]bool{}
	for _, kind := range kinds {
		families[kind.Family] = true
	}
	for family := range componentFamilies {
		if !families[family] {
			t.Errorf("no kind of family %s", family)
		}
	}
	// Each surface a kind replaces is one an item may own; recording included.
	for id, surface := range map[string]string{"dock": "dock", "osd": "osd", "notification": "notifications", "recording": "recording", "polkit": "polkit", "cheatsheet": "cheatsheet"} {
		if byID[id].Owns != surface || !shellOwnedSurfaces[surface] {
			t.Errorf("kind %s owns %q, want %q", id, byID[id].Owns, surface)
		}
	}
	if setting, ok := byID["dock"].selection(); !ok || setting.object != "dock" || setting.key != "design" || setting.fallback != "ryoku" {
		t.Fatalf("dock selection = %#v", setting)
	}
	if _, ok := byID["preset"].selection(); ok {
		t.Fatal("a data kind is selectable")
	}
}

func TestContributionsOfUnknownKindsOrFieldsAreRejected(t *testing.T) {
	shell := testShellManifest()
	shell.Provides["nope"] = []ShellContribution{{ID: "demo-nope", Name: "Nope", Entry: "qml/Scene.qml"}}
	if err := validateShellManifest("subshells/demo", shell); err == nil || !strings.Contains(err.Error(), "unknown contribution kind") {
		t.Fatalf("unknown kind accepted: %v", err)
	}
	shell = testShellManifest()
	shell.Provides["bar"] = []ShellContribution{{ID: "demo-bar", Name: "Bar", Entry: "qml/Scene.qml"}}
	if err := validateShellManifest("subshells/demo", shell); err == nil {
		t.Fatal("a bar contribution was accepted")
	}
	shell = testShellManifest()
	shell.Provides["colorscheme"] = []ShellContribution{{ID: "demo-dusk", File: "qml/dusk.json"}}
	if err := validateShellManifest("subshells/demo", shell); err == nil {
		t.Fatal("a data contribution outside data/ was accepted")
	}

	f := newShellFixture(t)
	f.addShipped("surprise", shippedTOML("surprise")+`
[[provides.clipboard]]
id = "surprise-clip"
name = "Clip"
entry = "qml/Scene.qml"
surprise = true
`)
	if _, err := shellItemFromTOML(filepath.Join(f.shipped, "subshells", "surprise", "item.toml"), "subshells", "surprise"); err == nil {
		t.Fatal("accepted an unknown contribution field")
	}
}

// A kind added to components.json is declared, selected, synced and required
// with no kind-specific code: clipboard and cheatsheet are such kinds.
func TestNewKindIsSelectedSyncedAndRequired(t *testing.T) {
	f := newShellFixture(t)
	f.addShipped("orpheus", shippedTOML("orpheus"))
	clippy := testShellManifest()
	clippy.Provides["clipboard"] = []ShellContribution{{ID: "clippy-glass", Name: "Glass", Entry: "qml/Scene.qml", RequiresRuntime: true}}
	clippy.Provides["cheatsheet"] = []ShellContribution{{ID: "clippy-sheet", Name: "Sheet", Entry: "qml/Scene.qml"}}
	installTestShell(t, f, "subshells", "clippy", clippy)
	f.writeConfig("shell.json", map[string]any{"barStyle": "orpheus", "designs": map[string]any{"clipboard": "clippy-glass", "cheatsheet": "clippy-sheet"}})

	result, err := runShellsSync(false)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(result.InUse, []string{"subshells/clippy", "subshells/orpheus"}) || len(result.Problems) != 0 {
		t.Fatalf("in use = %v, problems = %v", result.InUse, result.Problems)
	}
	index := f.readIndex()
	if _, listed := componentKindsByID(index.Kinds)["clipboard"]; !listed {
		t.Fatalf("shells.json kinds = %#v", index.Kinds)
	}
	if !reflect.DeepEqual(index.ActiveOwns, []string{"cheatsheet"}) {
		t.Fatalf("activeOwns = %v", index.ActiveOwns)
	}
	record := indexItem(t, index, "subshells", "clippy")
	rows := record.Provides["clipboard"]
	if !record.InUse || !record.Prepared || !record.RuntimeInUse || len(rows) != 1 || !rows[0].RequiresRuntime ||
		!filepath.IsAbs(rows[0].Entry) || !strings.HasSuffix(rows[0].Entry, "/qml/Scene.qml") {
		t.Fatalf("clipboard record = %#v", record)
	}

	papery := testShellManifest()
	papery.Provides["clipboard"] = []ShellContribution{{ID: "papery-clip", Name: "Paper", Entry: "qml/Scene.qml"}}
	f.addCatalogueItem("subshells", "papery", papery, defaultShellFiles(), nil)
	f.writeConfig("shell.json", map[string]any{"barStyle": "orpheus", "designs": map[string]any{"clipboard": "papery-clip", "overview": "gone-view"}})
	listed, err := runShellsRequire(false, false)
	if err != nil {
		t.Fatal(err)
	}
	want := []shellRequirement{
		{Selection: "designs.clipboard", Value: "papery-clip", Category: "subshells", ID: "papery", Available: true},
		{Selection: "designs.overview", Value: "gone-view"},
	}
	if !reflect.DeepEqual(listed.Missing, want) {
		t.Fatalf("missing = %#v", listed.Missing)
	}
	fixed, err := runShellsRequire(true, true)
	if err != nil {
		t.Fatal(err)
	}
	if got := requirementKeys(fixed.Installed); !reflect.DeepEqual(got, []string{"designs.clipboard=papery-clip"}) {
		t.Fatalf("installed = %v", got)
	}
	if got := requirementKeys(fixed.FellBack); !reflect.DeepEqual(got, []string{"designs.overview=gone-view"}) {
		t.Fatalf("fell back = %v", got)
	}
	designs := f.readConfig("shell.json")["designs"].(map[string]any)
	if designs["clipboard"] != "papery-clip" || designs["overview"] != "ryoku" {
		t.Fatalf("designs = %v", designs)
	}
	if record := indexItem(t, f.readIndex(), "subshells", "papery"); !record.InUse || !record.Prepared || record.RuntimeInUse {
		t.Fatalf("installed clipboard record = %#v", record)
	}
}

func TestRemovingSubshellFallsBackItsSelectedNewKindParts(t *testing.T) {
	f := newShellFixture(t)
	f.writeConfig("shell.json", map[string]any{"barStyle": "orpheus", "designs": map[string]any{"clipboard": "demo-clip", "osd": "elsewhere"}})
	shell := testShellManifest()
	shell.Provides["clipboard"] = []ShellContribution{{ID: "demo-clip", Name: "Clip", Entry: "qml/Scene.qml"}}
	shell.Provides["osd"] = []ShellContribution{{ID: "demo-osd", Name: "OSD", Entry: "qml/Scene.qml"}}
	journal := productTransactionJournal{Category: "subshells", ID: "demo", Operation: "remove", SelectionToken: "removal", PriorReceipt: &Receipt{Shell: &shell}}
	if err := syncProductDerivedState(journal, true); err != nil {
		t.Fatal(err)
	}
	designs := f.readConfig("shell.json")["designs"].(map[string]any)
	if designs["clipboard"] != "ryoku" || designs["osd"] != "elsewhere" {
		t.Fatalf("designs after removal = %v", designs)
	}
	if err := syncProductDerivedState(journal, false); err != nil {
		t.Fatal(err)
	}
	if designs := f.readConfig("shell.json")["designs"].(map[string]any); designs["clipboard"] != "demo-clip" {
		t.Fatalf("designs after rollback = %v", designs)
	}
}

func defaultPresetTOML(id, preset string) string {
	return shippedTOML(id) + fmt.Sprintf(`
[[provides.launcher]]
id = "%[1]s-search"
name = "Search"
entry = "qml/launcher/Main.qml"

[[provides.clipboard]]
id = "%[1]s-clip"
name = "Clip"
entry = "qml/clip/Main.qml"

[[provides.preset]]
id = "%[1]s-default"
name = "Default"
file = "data/presets/%[1]s-default.json"
`, id) + preset
}

func TestSubshellDefaultPresetAppliesComponentsAndSettings(t *testing.T) {
	f := newShellFixture(t)
	f.addShipped("orpheus", shippedTOML("orpheus"))
	f.addShipped("demo", defaultPresetTOML("demo", ""))
	// store presets name their own bar like any other part; applying must accept it
	writeShellTestFile(t, filepath.Join(f.shipped, "subshells", "demo", "data", "presets", "demo-default.json"),
		`{"components":{"bar":"demo","launcher":"demo-search","clipboard":"demo-clip","dock":"ryoku"},"settings":{"demo.panel.compact":true}}`, 0o644)
	f.writeConfig("shell.json", map[string]any{"barStyle": "orpheus", "designs": map[string]any{"osd": "ryoku"}, "unrelated": "keep"})
	f.writeConfig("launcher.json", map[string]any{"variant": "orpheus"})

	if err := applySubshellPreset("demo"); err != nil {
		t.Fatal(err)
	}
	shell, launcher := f.readConfig("shell.json"), f.readConfig("launcher.json")
	designs, _ := shell["designs"].(map[string]any)
	dock, _ := shell["dock"].(map[string]any)
	demo, _ := shell["demo"].(map[string]any)
	panel, _ := demo["panel"].(map[string]any)
	if shell["subshell"] != "demo" || shell["barStyle"] != "demo" || launcher["variant"] != "demo-search" ||
		designs["clipboard"] != "demo-clip" || designs["osd"] != "ryoku" || dock["design"] != "ryoku" ||
		panel["compact"] != true || shell["unrelated"] != "keep" {
		t.Fatalf("preset applied as shell=%v launcher=%v", shell, launcher)
	}
	record := indexItem(t, f.readIndex(), "subshells", "demo")
	if presets := record.Provides["preset"]; len(presets) != 1 || presets[0].Data == nil {
		t.Fatalf("preset not carried inline: %#v", record.Provides)
	}
	if !shellItemActive("subshells", "demo", discoveredShell(t, "demo"), readShellSelections()) {
		t.Fatal("applied preset does not read as active")
	}

	f.addShipped("bad", defaultPresetTOML("bad", ""))
	writeShellTestFile(t, filepath.Join(f.shipped, "subshells", "bad", "data", "presets", "bad-default.json"),
		`{"components":{},"settings":{"theme.mode":"light"}}`, 0o644)
	if err := applySubshellPreset("bad"); err == nil || !strings.Contains(err.Error(), "theme.mode") {
		t.Fatalf("protected preset setting accepted: %v", err)
	}
	if got := f.readConfig("shell.json")["barStyle"]; got != "demo" {
		t.Fatalf("rejected preset changed the bar to %v", got)
	}
}

func discoveredShell(t *testing.T, id string) ShellManifest {
	t.Helper()
	items, _, err := discoverShippedShells()
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		if item.ID == id {
			return item.Shell
		}
	}
	t.Fatalf("no shipped %s", id)
	return ShellManifest{}
}

func TestSubshellColorschemesFollowInstallAndRemove(t *testing.T) {
	f := newShellFixture(t)
	f.addShipped("orpheus", shippedTOML("orpheus"))
	palette := `{"dark":{"mPrimary":"#ff0000"}}`
	var data any
	if err := json.Unmarshal([]byte(palette), &data); err != nil {
		t.Fatal(err)
	}
	shell := testShellManifest()
	shell.Provides["colorscheme"] = []ShellContribution{{ID: "tinted-dusk", Name: "Dusk", File: "data/colorschemes/tinted-dusk.json", Data: data}}
	files := append(defaultShellFiles(), shellTestFile{path: "data/colorschemes/tinted-dusk.json", body: palette})
	entry := f.addCatalogueItem("subshells", "tinted", shell, files, nil)
	library := filepath.Join(dataHome(), "ryoku", "themes")
	writeShellTestFile(t, filepath.Join(library, "mine", "scheme.json"), `{"dark":{}}`, 0o644)

	if err := installProduct(context.Background(), f.cache(), "subshells", entry); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(library, "tinted-dusk", "scheme.json"))
	if err != nil {
		t.Fatal(err)
	}
	var scheme struct {
		Dark map[string]string `json:"dark"`
	}
	if err := json.Unmarshal(raw, &scheme); err != nil || scheme.Dark["mPrimary"] != "#ff0000" {
		t.Fatalf("copied scheme = %s, %v", raw, err)
	}
	if owner := colorschemeOwner(filepath.Join(library, "tinted-dusk")); owner != "subshells/tinted" {
		t.Fatalf("scheme owner = %q", owner)
	}

	if err := newShellItemProvider("subshells", f.cache()).Remove(context.Background(), "tinted"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(library, "tinted-dusk")); !os.IsNotExist(err) {
		t.Fatalf("removal kept the item's scheme: %v", err)
	}
	if _, err := os.Stat(filepath.Join(library, "mine", "scheme.json")); err != nil {
		t.Fatalf("removal touched a scheme the item did not write: %v", err)
	}
}

// A subshell whose bar also stands alone is still a complete desktop: its
// default preset records the subshell, as Use does.
func TestStandaloneBarDefaultPresetSwitches(t *testing.T) {
	f := newShellFixture(t)
	f.addShipped("orpheus", shippedTOML("orpheus"))
	f.addShipped("demo", strings.Replace(defaultPresetTOML("demo", ""), "[shell]\n", "[shell]\nstandaloneBar = true\n", 1))
	writeShellTestFile(t, filepath.Join(f.shipped, "subshells", "demo", "data", "presets", "demo-default.json"),
		`{"components":{"bar":"demo","launcher":"demo-search"}}`, 0o644)
	f.writeConfig("shell.json", map[string]any{"subshell": "orpheus", "barStyle": "orpheus"})
	f.writeConfig("launcher.json", map[string]any{"variant": "orpheus"})

	if err := applyItemPreset("demo", "demo-default", io.Discard); err != nil {
		t.Fatal(err)
	}
	if got := f.readConfig("shell.json")["subshell"]; got != "demo" {
		t.Fatalf("subshell after the default preset = %v, want demo", got)
	}
}

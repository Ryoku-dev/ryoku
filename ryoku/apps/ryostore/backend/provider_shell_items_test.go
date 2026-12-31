package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestShellCatalogMergesShippedAndCatalogueItems(t *testing.T) {
	f := newShellFixture(t)
	f.addShipped("orpheus", shippedTOML("orpheus"))
	python := testShellManifest()
	python.Settings = ShellSettings{IPC: "python", Call: "settings", Args: []string{"general"}}
	python.Provides["dock"] = []ShellContribution{{ID: "python", Name: "Python", Entry: "qml/Scene.qml"}}
	f.addCatalogueItem("subshells", "python", python, defaultShellFiles(), nil)
	f.addCatalogueItem("barstyles", "chroma", testShellManifest(), defaultShellFiles(), nil)
	f.writeConfig("shell.json", map[string]any{"barStyle": "orpheus"})

	items, state, err := newShellItemProvider("subshells", nil).Load(context.Background(), false)
	if err != nil || state.Offline {
		t.Fatalf("Load = %v, offline %v", err, state.Offline)
	}
	byID := map[string]Item{}
	for _, item := range items {
		byID[item.ID] = item
	}
	if len(items) != 2 {
		t.Fatalf("subshells = %#v, want orpheus and python only", items)
	}
	orpheus := byID["orpheus"]
	if !orpheus.Installed || !orpheus.Active || orpheus.Metadata["core"] != true || orpheus.Settings == nil || orpheus.Settings.IPC != "orpheus" {
		t.Fatalf("shipped item = %#v", orpheus)
	}
	listed := byID["python"]
	if listed.Installed || listed.Active || listed.Provides == nil || len((*listed.Provides)["dock"]) != 1 || listed.Settings == nil || listed.Settings.Args[0] != "general" {
		t.Fatalf("catalogue item = %#v", listed)
	}
	bars, _, err := newShellItemProvider("barstyles", nil).Load(context.Background(), false)
	if err != nil || len(bars) != 1 || bars[0].ID != "chroma" {
		t.Fatalf("barstyles = %#v, %v", bars, err)
	}
}

func TestShellRemoveDeletesEverythingAndFallsBackToOrpheus(t *testing.T) {
	f := newShellFixture(t)
	f.addShipped("orpheus", shippedTOML("orpheus"))
	shell := testShellManifest()
	shell.Modules = []string{"pykit"}
	files := append(defaultShellFiles(), shellTestFile{path: "qml/pykit/qmldir", body: "module pykit\n"})
	f.addCatalogueItem("subshells", "python", shell, files, nil)
	provider := newShellItemProvider("subshells", nil)
	if err := provider.Install(context.Background(), "python"); err != nil {
		t.Fatal(err)
	}
	f.writeConfig("shell.json", map[string]any{"barStyle": "python"})
	if _, err := runShellsSync(false); err != nil {
		t.Fatal(err)
	}
	if record := indexItem(t, f.readIndex(), "subshells", "python"); !record.Prepared {
		t.Fatalf("python not unpacked before removal: %#v", record)
	}

	if err := provider.Remove(context.Background(), "orpheus"); err == nil {
		t.Fatal("a shipped subshell was removable")
	}
	if err := provider.Remove(context.Background(), "python"); err != nil {
		t.Fatal(err)
	}
	destination, _, _ := productDestination("subshells", "python")
	for _, gone := range []string{
		filepath.Join(destination, shellBundleName),
		filepath.Join(shellUnpackedRoot(), "subshells", "python"),
		filepath.Join(shellModuleRoot(), "pykit"),
		receiptPath("subshells", "python"),
	} {
		if _, err := os.Lstat(gone); !os.IsNotExist(err) {
			t.Fatalf("%s survived removal: %v", gone, err)
		}
	}
	if style := f.readConfig("shell.json")["barStyle"]; style != shellFallbackID {
		t.Fatalf("barStyle after removal = %v", style)
	}
	index := f.readIndex()
	for _, item := range index.Items {
		if item.ID == "python" {
			t.Fatalf("removed item still indexed: %#v", item)
		}
	}
	if index.Active != shellFallbackID {
		t.Fatalf("index active = %q", index.Active)
	}
}

func TestRemoveSubshellClearsItsBundleAndPartsButKeepsMixedBar(t *testing.T) {
	f := newShellFixture(t)
	f.addShipped("orpheus", shippedTOML("orpheus"))
	shell := testShellManifest()
	shell.Provides["dock"] = []ShellContribution{{ID: "demo-dock", Name: "Demo", Entry: "qml/Scene.qml"}}
	shell.Provides["launcher"] = []ShellContribution{{ID: "demo-search", Name: "Demo", Entry: "qml/Scene.qml"}}
	f.addCatalogueItem("subshells", "demo", shell, defaultShellFiles(), nil)
	provider := newShellItemProvider("subshells", nil)
	if err := provider.Install(context.Background(), "demo"); err != nil {
		t.Fatal(err)
	}
	f.writeConfig("shell.json", map[string]any{"subshell": "demo", "barStyle": "orpheus", "dock": map[string]any{"design": "demo-dock"}})
	f.writeConfig("launcher.json", map[string]any{"variant": "demo-search", "keep": true})
	// A plugin the person installed from inside the subshell goes with it; another
	// subshell's stay.
	community := filepath.Join(dataHome(), "ryoku", "community-parts")
	writeShellTestFile(t, filepath.Join(community, "demo", "parts", "x", "Widget.qml"), "Item {}\n", 0o644)
	writeShellTestFile(t, filepath.Join(community, "other", "index.json"), "{}\n", 0o644)
	if err := provider.Remove(context.Background(), "demo"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(community, "demo")); !os.IsNotExist(err) {
		t.Fatalf("community parts left behind: %v", err)
	}
	if _, err := os.Stat(filepath.Join(community, "other")); err != nil {
		t.Fatalf("another subshell's community parts went too: %v", err)
	}
	got := f.readConfig("shell.json")
	if got["subshell"] != "" || got["barStyle"] != "orpheus" || got["dock"].(map[string]any)["design"] != "ryoku" {
		t.Fatalf("shell selections after removal = %v", got)
	}
	launcher := f.readConfig("launcher.json")
	if launcher["variant"] != "" || launcher["keep"] != true {
		t.Fatalf("launcher selections after removal = %v", launcher)
	}
}

func TestStandaloneBarDoesNotMarkTheFullPresetActive(t *testing.T) {
	f := newShellFixture(t)
	f.addShipped("orpheus", shippedTOML("orpheus"))
	shell := testShellManifest()
	shell.BarEntry, shell.StandaloneBar = "qml/bar.qml", true
	files := append(defaultShellFiles(), shellTestFile{path: "qml/bar.qml", body: "import QtQuick\nItem {}\n"})
	f.addCatalogueItem("subshells", "demo", shell, files, nil)
	provider := newShellItemProvider("subshells", nil)
	if err := provider.Install(context.Background(), "demo"); err != nil {
		t.Fatal(err)
	}
	f.writeConfig("shell.json", map[string]any{"barStyle": "demo"})
	items, _, err := provider.Load(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		if item.ID == "demo" && item.Active {
			t.Fatal("selecting the bar alone marked the full subshell active")
		}
	}
}

func TestSubshellCatalogActivityMatchesTheCompletePreset(t *testing.T) {
	for _, source := range []string{"catalogue", "shipped", "unlisted", "offline", "unavailable", "uncached-manifest"} {
		for _, extras := range []bool{false, true} {
			name := source + "/modular"
			if extras {
				name = source + "/extras"
			}
			t.Run(name, func(t *testing.T) {
				f := newShellFixture(t)
				shell := testShellManifest()
				shell.StandaloneBar = true
				shell.Provides["dock"] = []ShellContribution{{ID: "demo-dock", Name: "Demo dock", Entry: "qml/Scene.qml"}}
				shell.Provides["launcher"] = []ShellContribution{{ID: "demo-search", Name: "Demo search", Entry: "qml/Scene.qml"}}
				shell.Preset = map[string]string{"dock": "demo-dock", "launcher": "demo-search"}
				files := defaultShellFiles()
				if extras {
					shell.BarEntry = "qml/bar.qml"
					files = append(files, shellTestFile{path: "qml/bar.qml", body: "import QtQuick\nItem {}\n"})
				}
				if source == "shipped" {
					metadata := shippedTOML("demo") + `
[shell.preset]
dock = "demo-dock"
launcher = "demo-search"
[[provides.dock]]
id = "demo-dock"
name = "Demo dock"
entry = "qml/Scene.qml"
[[provides.launcher]]
id = "demo-search"
name = "Demo search"
entry = "qml/Scene.qml"
`
					if extras {
						metadata = strings.Replace(metadata, `entry = "qml/Scene.qml"`, "entry = \"qml/Scene.qml\"\nbarEntry = \"qml/bar.qml\"", 1)
					}
					f.addShipped("demo", metadata)
				} else {
					entry := f.addCatalogueItem("subshells", "demo", shell, files, nil)
					if err := installProduct(context.Background(), f.cache(), "subshells", entry); err != nil {
						t.Fatal(err)
					}
					switch source {
					case "unlisted":
						f.dropCatalogueItem("subshells", "demo")
					case "offline":
						if err := os.RemoveAll(f.catalogue); err != nil {
							t.Fatal(err)
						}
					case "uncached-manifest":
						if err := os.Remove(filepath.Join(f.catalogue, entry.Path, entry.Manifest)); err != nil {
							t.Fatal(err)
						}
						if err := os.Remove(filepath.Join(f.cache().dir, entry.Path, entry.Manifest)); err != nil && !os.IsNotExist(err) {
							t.Fatal(err)
						}
					}
				}
				cache := f.cache()
				if source == "unavailable" {
					server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
						w.WriteHeader(http.StatusServiceUnavailable)
					}))
					t.Cleanup(server.Close)
					cache = newSourceCache(server.URL, "", t.TempDir())
				}
				provider := newShellItemProvider("subshells", cache)
				for _, selection := range []struct {
					name, subshell, bar, dock, launcher string
					active                              bool
				}{
					{"complete", "demo", "demo", "demo-dock", "demo-search", true},
					{"mixed-launcher", "demo", "demo", "demo-dock", "foreign-search", false},
					{"mixed-dock", "demo", "demo", "foreign-dock", "demo-search", false},
					{"mixed-bar", "demo", "foreign-bar", "demo-dock", "demo-search", false},
					{"other-subshell", "other", "demo", "demo-dock", "demo-search", false},
					{"legacy-selection", "", "demo", "demo-dock", "demo-search", source == "shipped" && !extras},
				} {
					t.Run(selection.name, func(t *testing.T) {
						f.writeConfig("shell.json", map[string]any{"subshell": selection.subshell, "barStyle": selection.bar, "dock": map[string]any{"design": selection.dock}})
						f.writeConfig("launcher.json", map[string]any{"variant": selection.launcher})
						state := assertShellCatalogActivity(t, provider, "demo", selection.active)
						if (source == "offline" || source == "unavailable") && !state.Offline {
							t.Fatal("unreachable registry did not report offline")
						}
					})
				}
				f.writeConfig("shell.json", map[string]any{"subshell": "demo", "barStyle": "demo", "dock": map[string]any{"design": "foreign-dock"}})
				f.writeConfig("launcher.json", map[string]any{"variant": "foreign-search"})
				if err := applySubshellPreset("demo"); err != nil {
					t.Fatal(err)
				}
				if state := f.readConfig("shell.json"); state["subshell"] != "demo" || state["barStyle"] != "demo" || state["dock"].(map[string]any)["design"] != "demo-dock" {
					t.Fatalf("reapplied shell selections = %v", state)
				}
				if variant := f.readConfig("launcher.json")["variant"]; variant != "demo-search" {
					t.Fatalf("reapplied launcher = %v", variant)
				}
				assertShellCatalogActivity(t, provider, "demo", true)
			})
		}
	}
}

func assertShellCatalogActivity(t *testing.T, provider shellItemProvider, id string, want bool) SourceState {
	t.Helper()
	items, state, err := provider.Load(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		if item.ID == id {
			if !item.Installed || item.Active != want {
				t.Fatalf("%s installed=%v active=%v, want installed=true active=%v", id, item.Installed, item.Active, want)
			}
			return state
		}
	}
	t.Fatalf("catalogue did not list %s", id)
	return SourceState{}
}

func TestBarCatalogActivityIgnoresMixedSubshellParts(t *testing.T) {
	f := newShellFixture(t)
	shell := testShellManifest()
	shell.Provides["launcher"] = []ShellContribution{{ID: "demo-search", Name: "Demo search", Entry: "qml/Scene.qml"}}
	shell.Preset = map[string]string{"launcher": "demo-search"}
	entry := f.addCatalogueItem("barstyles", "demo", shell, defaultShellFiles(), nil)
	if err := installProduct(context.Background(), f.cache(), "barstyles", entry); err != nil {
		t.Fatal(err)
	}
	f.writeConfig("shell.json", map[string]any{"subshell": "another", "barStyle": "demo"})
	f.writeConfig("launcher.json", map[string]any{"variant": "foreign-search"})
	provider := newShellItemProvider("barstyles", f.cache())
	assertShellCatalogActivity(t, provider, "demo", true)
	f.dropCatalogueItem("barstyles", "demo")
	assertShellCatalogActivity(t, provider, "demo", true)
}

func TestStandaloneModularBarDoesNotMarkTheFullPresetActive(t *testing.T) {
	f := newShellFixture(t)
	shell := testShellManifest()
	shell.StandaloneBar = true
	shell.Provides["launcher"] = []ShellContribution{{ID: "demo-search", Name: "Demo search", Entry: "qml/Scene.qml"}}
	shell.Preset = map[string]string{"launcher": "demo-search"}
	entry := f.addCatalogueItem("subshells", "demo", shell, defaultShellFiles(), nil)
	if err := installProduct(context.Background(), f.cache(), "subshells", entry); err != nil {
		t.Fatal(err)
	}
	f.writeConfig("shell.json", map[string]any{"barStyle": "demo"})
	f.writeConfig("launcher.json", map[string]any{"variant": "demo-search"})
	provider := newShellItemProvider("subshells", f.cache())
	assertShellCatalogActivity(t, provider, "demo", false)
	if err := applySubshellPreset("demo"); err != nil {
		t.Fatal(err)
	}
	assertShellCatalogActivity(t, provider, "demo", true)
}

// A parts-only pick and a Store widget go too, not only a subshell's parts.
func TestStorePartsOff(t *testing.T) {
	f := newShellFixture(t)
	f.addShipped("orpheus", shippedTOML("orpheus"))
	shell := testShellManifest()
	shell.Provides["launcher"] = []ShellContribution{{ID: "demo-search", Name: "Demo search", Entry: "qml/Scene.qml"}}
	shell.Provides["desktopWidgets"] = []ShellContribution{{ID: "demo-clock", Name: "Clock", Widget: "qml/Scene.qml",
		RosterRecords: []map[string]any{{"id": "clock", "prefix": "demoClock", "label": "Clock", "kind": "clock", "sizes": []any{}}}}}
	entry := f.addCatalogueItem("barstyles", "demo", shell, defaultShellFiles(), nil)
	if err := installProduct(context.Background(), f.cache(), "barstyles", entry); err != nil {
		t.Fatal(err)
	}
	f.writeConfig("shell.json", map[string]any{"barStyle": "orpheus"})
	f.writeConfig("launcher.json", map[string]any{"variant": "demo-search"})
	f.writeConfig("widgets.json", map[string]any{"demoClockEnabled": true})
	if err := runInternal([]string{"store-parts-off"}); err != nil {
		t.Fatal(err)
	}
	if got := f.readConfig("launcher.json")["variant"]; got == "demo-search" {
		t.Fatalf("the launcher pick stayed")
	}
	if got := f.readConfig("widgets.json")["demoClockEnabled"]; got != false {
		t.Fatalf("the widget stayed: %v", got)
	}
	items, _, err := shellInventory()
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		if item.Source == "store" && item.InUse {
			t.Fatalf("%s/%s is still in use", item.Category, item.ID)
		}
	}
}

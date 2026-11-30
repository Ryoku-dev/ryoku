package main

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func requirementKeys(requirements []shellRequirement) []string {
	keys := []string{}
	for _, requirement := range requirements {
		keys = append(keys, requirement.Selection+"="+requirement.Value)
	}
	return keys
}

func TestShellsRequireListsInstallsAndFallsBack(t *testing.T) {
	f := newShellFixture(t)
	f.addShipped("orpheus", shippedTOML("orpheus"))
	writeShellTestFile(t, f.shipped+"/modules/launcher/catalog.json", `{"version":1,"default":"hero","variants":[]}`, 0o644)
	f.addCatalogueItem("subshells", "python", testShellManifest(), defaultShellFiles(), nil)
	spotlight := testShellManifest()
	spotlight.Provides.Launcher = []ShellLauncherContribution{{ID: "spotlight", Name: "Spotlight", Entry: "qml/Scene.qml"}}
	f.addCatalogueItem("subshells", "iris", spotlight, defaultShellFiles(), func(entry *ProductEntry) {
		entry.DownloadPaused = true
		entry.DownloadPauseReason = "Being reworked."
	})
	kit := testShellManifest()
	kit.Provides.DesktopWidgets = []ShellDesktopWidgetContribution{{
		ID: "kit", Widget: "qml/Scene.qml", Roster: "qml/roster.json",
		RosterRecords: []map[string]any{{"id": "clock", "prefix": "kitClock", "label": "Clock", "kind": "clock", "sizes": []any{}}},
	}}
	f.addCatalogueItem("subshells", "kitbar", kit, defaultShellFiles(), func(entry *ProductEntry) {
		entry.DownloadPaused = true
	})
	f.writeConfig("shell.json", map[string]any{"barStyle": "python", "dock": map[string]any{"design": "gone"}})
	f.writeConfig("launcher.json", map[string]any{"variant": "spotlight"})
	f.writeConfig("widgets.json", map[string]any{"kitClockEnabled": true, "clockEnabled": true})

	listed, err := runShellsRequire(false, false)
	if err != nil {
		t.Fatal(err)
	}
	want := []shellRequirement{
		{Selection: "barStyle", Value: "python", Category: "subshells", ID: "python", Available: true},
		{Selection: "dock.design", Value: "gone"},
		{Selection: "launcher.variant", Value: "spotlight", Category: "subshells", ID: "iris"},
		{Selection: "desktopWidgets", Value: "kit", Category: "subshells", ID: "kitbar"},
	}
	if !reflect.DeepEqual(listed.Missing, want) {
		t.Fatalf("missing = %#v\nwant %#v", listed.Missing, want)
	}
	if len(listed.Installed) != 0 || len(listed.FellBack) != 0 || productInstalled("subshells", "python") {
		t.Fatal("a plain listing changed something")
	}

	fixed, err := runShellsRequire(true, true)
	if err != nil {
		t.Fatal(err)
	}
	if got := requirementKeys(fixed.Installed); !reflect.DeepEqual(got, []string{"barStyle=python"}) {
		t.Fatalf("installed = %v", got)
	}
	if productInstalled("subshells", "iris") || productInstalled("subshells", "kitbar") {
		t.Fatal("a paused item was installed")
	}
	if got := requirementKeys(fixed.FellBack); !reflect.DeepEqual(got, []string{"dock.design=gone", "launcher.variant=spotlight", "desktopWidgets=kit"}) {
		t.Fatalf("fell back = %v", got)
	}
	shell := f.readConfig("shell.json")
	if shell["barStyle"] != "python" || shell["dock"].(map[string]any)["design"] != defaultDockDesign {
		t.Fatalf("shell.json = %v", shell)
	}
	if launcher := f.readConfig("launcher.json"); launcher["variant"] != "hero" {
		t.Fatalf("launcher.json = %v", launcher)
	}
	widgets := f.readConfig("widgets.json")
	if widgets["kitClockEnabled"] != false || widgets["clockEnabled"] != true {
		t.Fatalf("widgets.json = %v", widgets)
	}
	if record := indexItem(t, f.readIndex(), "subshells", "python"); !record.InUse || !record.Prepared {
		t.Fatalf("installed selection is not prepared: %#v", record)
	}

	clean, err := runShellsRequire(false, false)
	if err != nil || len(clean.Missing) != 0 {
		t.Fatalf("after repair missing = %#v, %v", clean.Missing, err)
	}
}

func TestShellsRequireFallsBackBarStyleThatNothingOffers(t *testing.T) {
	f := newShellFixture(t)
	f.addShipped("orpheus", shippedTOML("orpheus"))
	f.writeConfig("shell.json", map[string]any{"barStyle": "vanished"})
	result, err := runShellsRequire(true, true)
	if err != nil {
		t.Fatal(err)
	}
	if got := requirementKeys(result.FellBack); !reflect.DeepEqual(got, []string{"barStyle=vanished"}) {
		t.Fatalf("fell back = %v", got)
	}
	if style := f.readConfig("shell.json")["barStyle"]; style != shellFallbackID {
		t.Fatalf("barStyle = %v", style)
	}
}

func TestMissingSubshellFallsBackWithoutChangingMixedParts(t *testing.T) {
	f := newShellFixture(t)
	f.addShipped("orpheus", shippedTOML("orpheus"))
	f.writeConfig("shell.json", map[string]any{"subshell": "vanished", "barStyle": "orpheus", "dock": map[string]any{"design": "ryoku"}})
	f.writeConfig("launcher.json", map[string]any{"variant": ""})
	result, err := runShellsRequire(false, true)
	if err != nil {
		t.Fatal(err)
	}
	if got := requirementKeys(result.FellBack); !reflect.DeepEqual(got, []string{"subshell=vanished"}) {
		t.Fatalf("fell back = %v", got)
	}
	shell := f.readConfig("shell.json")
	if shell["subshell"] != "" || shell["barStyle"] != "orpheus" || shell["dock"].(map[string]any)["design"] != "ryoku" {
		t.Fatalf("mixed selections = %v", shell)
	}
}

func TestShellsRequireNeverInstallsRetiredOfferings(t *testing.T) {
	for _, id := range []string{"nacre", "obi", "sumi"} {
		for _, cached := range []bool{false, true} {
			name := id + "/live"
			if cached {
				name = id + "/cached"
			}
			t.Run(name, func(t *testing.T) {
				f := newShellFixture(t)
				f.addShipped("orpheus", shippedTOML("orpheus"))
				shell := testShellManifest()
				shell.Provides.Dock = []ShellDockContribution{{ID: id + "-dock", Name: "Old dock", Entry: "qml/Scene.qml"}}
				shell.Provides.Launcher = []ShellLauncherContribution{{ID: id + "-search", Name: "Old search", Entry: "qml/Scene.qml"}}
				f.addCatalogueItem("barstyles", id, shell, defaultShellFiles(), nil)
				if cached {
					for _, category := range []string{"barstyles", "subshells"} {
						if _, _, err := loadProductRegistry(context.Background(), f.cache(), category, false); err != nil {
							t.Fatal(err)
						}
						if err := os.Remove(filepath.Join(f.catalogue, category, "registry.json")); err != nil {
							t.Fatal(err)
						}
					}
				}
				f.writeConfig("shell.json", map[string]any{"barStyle": id, "subshell": id, "dock": map[string]any{"design": id + "-dock"}, "unrelated": "keep"})
				f.writeConfig("launcher.json", map[string]any{"variant": id + "-search", "hiddenApps": []string{"private.desktop"}})
				beforeShell, beforeLauncher := f.readConfig("shell.json"), f.readConfig("launcher.json")
				listed, err := runShellsRequire(false, false)
				if err != nil {
					t.Fatal(err)
				}
				want := []shellRequirement{
					{Selection: "barStyle", Value: id},
					{Selection: "subshell", Value: id},
					{Selection: "dock.design", Value: id + "-dock"},
					{Selection: "launcher.variant", Value: id + "-search"},
				}
				if !reflect.DeepEqual(listed.Missing, want) {
					t.Errorf("retired requirements are still offered: %#v", listed.Missing)
				}
				if !reflect.DeepEqual(f.readConfig("shell.json"), beforeShell) || !reflect.DeepEqual(f.readConfig("launcher.json"), beforeLauncher) {
					t.Fatal("listing requirements changed selections")
				}
				fixed, err := runShellsRequire(true, true)
				if err != nil {
					t.Fatal(err)
				}
				if len(fixed.Installed) != 0 || !reflect.DeepEqual(fixed.FellBack, want) {
					t.Errorf("retired requirement repair = %#v, want no installs and safe fallbacks", fixed)
				}
				destination, _, err := productDestination("barstyles", id)
				if err != nil {
					t.Fatal(err)
				}
				for _, path := range []string{receiptPath("barstyles", id), destination} {
					if _, err := os.Lstat(path); !os.IsNotExist(err) {
						t.Errorf("retired install left state at %s: %v", path, err)
					}
				}
				state, launcher := f.readConfig("shell.json"), f.readConfig("launcher.json")
				if state["barStyle"] != "orpheus" || state["subshell"] != "" || state["dock"].(map[string]any)["design"] != "ryoku" || state["unrelated"] != "keep" || launcher["variant"] != "" || len(launcher["hiddenApps"].([]any)) != 1 {
					t.Errorf("unsafe repair selections: shell=%v launcher=%v", state, launcher)
				}
			})
		}
	}
}

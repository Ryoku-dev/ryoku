package main

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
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
	f.addCatalogueItem("subshells", "python", testShellManifest(), defaultShellFiles(), nil)
	spotlight := testShellManifest()
	spotlight.Provides["launcher"] = []ShellContribution{{ID: "spotlight", Name: "Spotlight", Entry: "qml/Scene.qml"}}
	f.addCatalogueItem("subshells", "iris", spotlight, defaultShellFiles(), func(entry *ProductEntry) {
		entry.DownloadPaused = true
		entry.DownloadPauseReason = "Being reworked."
	})
	kit := testShellManifest()
	kit.Provides["desktopWidgets"] = []ShellContribution{{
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
		{Selection: "launcher.variant", Value: "spotlight", Category: "subshells", ID: "iris", Paused: true},
		{Selection: "desktopWidgets", Value: "kit", Category: "subshells", ID: "kitbar", Paused: true},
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
	if got := requirementKeys(fixed.FellBack); !reflect.DeepEqual(got, []string{"dock.design=gone"}) {
		t.Fatalf("fell back = %v", got)
	}
	// Parts of a listed but paused item keep their selection until it installs.
	if got := requirementKeys(fixed.Kept); !reflect.DeepEqual(got, []string{"launcher.variant=spotlight", "desktopWidgets=kit"}) {
		t.Fatalf("kept = %v", got)
	}
	shell := f.readConfig("shell.json")
	if shell["barStyle"] != "python" || shell["dock"].(map[string]any)["design"] != "ryoku" {
		t.Fatalf("shell.json = %v", shell)
	}
	if launcher := f.readConfig("launcher.json"); launcher["variant"] != "spotlight" {
		t.Fatalf("launcher.json = %v", launcher)
	}
	widgets := f.readConfig("widgets.json")
	if widgets["kitClockEnabled"] != true || widgets["clockEnabled"] != true {
		t.Fatalf("widgets.json = %v", widgets)
	}
	if record := indexItem(t, f.readIndex(), "subshells", "python"); !record.InUse || !record.Prepared {
		t.Fatalf("installed selection is not prepared: %#v", record)
	}

	clean, err := runShellsRequire(false, false)
	if got := requirementKeys(clean.Missing); err != nil || !reflect.DeepEqual(got, []string{"launcher.variant=spotlight", "desktopWidgets=kit"}) {
		t.Fatalf("after repair missing = %v, %v", got, err)
	}
}

func TestPausedWidgetSetKeepsItsSelectionUntilUnpaused(t *testing.T) {
	f := newShellFixture(t)
	f.addShipped("orpheus", shippedTOML("orpheus"))
	kit := testShellManifest()
	kit.Provides["desktopWidgets"] = []ShellContribution{{
		ID: "kit", Widget: "qml/Scene.qml", Roster: "qml/roster.json",
		RosterRecords: []map[string]any{{"id": "clock", "prefix": "kitClock", "label": "Clock", "kind": "clock", "sizes": []any{}}},
	}}
	f.addCatalogueItem("subshells", "kitbar", kit, defaultShellFiles(), func(entry *ProductEntry) {
		entry.DownloadPaused = true
	})
	f.writeConfig("shell.json", map[string]any{"barStyle": "orpheus"})
	f.writeConfig("widgets.json", map[string]any{"outputs": map[string]any{"DP-1": map[string]any{"kitClockEnabled": true}}})

	listed, err := runShellsRequire(false, false)
	if err != nil || len(listed.Missing) != 1 || !listed.Missing[0].Paused {
		t.Fatalf("read-only listing = %#v, %v", listed.Missing, err)
	}

	paused, err := runShellsRequire(true, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(paused.Installed) != 0 || len(paused.FellBack) != 0 || !reflect.DeepEqual(requirementKeys(paused.Kept), []string{"desktopWidgets=kit"}) {
		t.Fatalf("paused run = %#v", paused)
	}
	if got := keptRequirementMessage(paused.Kept[0]); got != "kitbar is paused; keeping desktopWidgets selection until it can be installed" {
		t.Fatalf("kept message = %q", got)
	}
	if productInstalled("subshells", "kitbar") {
		t.Fatal("a paused item was installed")
	}
	output := f.readConfig("widgets.json")["outputs"].(map[string]any)["DP-1"].(map[string]any)
	if output["kitClockEnabled"] != true {
		t.Fatalf("paused widget set was switched off: %v", output)
	}

	f.addCatalogueItem("subshells", "kitbar", kit, defaultShellFiles(), nil)
	unpaused, err := runShellsRequire(true, true)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(requirementKeys(unpaused.Installed), []string{"desktopWidgets=kit"}) || len(unpaused.Kept) != 0 || len(unpaused.FellBack) != 0 {
		t.Fatalf("unpaused run = %#v", unpaused)
	}
	if record := indexItem(t, f.readIndex(), "subshells", "kitbar"); !record.InUse || !record.Prepared {
		t.Fatalf("unpaused widget set is not in use: %#v", record)
	}
}

// A paused bar item cannot install this run, but a later run can, so the
// user's barStyle is kept rather than rewritten to Orpheus, like a paused part.
func TestPausedBarKeepsItsSelectionUntilUnpaused(t *testing.T) {
	f := newShellFixture(t)
	f.addShipped("orpheus", shippedTOML("orpheus"))
	f.addCatalogueItem("subshells", "qsbar", testShellManifest(), defaultShellFiles(), func(entry *ProductEntry) {
		entry.DownloadPaused = true
	})
	f.writeConfig("shell.json", map[string]any{"barStyle": "qsbar", "qsbar": map[string]any{"height": 30}})
	before := f.readConfig("shell.json")

	paused, err := runShellsRequire(true, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(paused.Installed) != 0 || len(paused.FellBack) != 0 || !reflect.DeepEqual(requirementKeys(paused.Kept), []string{"barStyle=qsbar"}) {
		t.Fatalf("paused run = %#v", paused)
	}
	if got := f.readConfig("shell.json"); !reflect.DeepEqual(got, before) {
		t.Fatalf("shell.json = %v, want kept %v", got, before)
	}

	f.addCatalogueItem("subshells", "qsbar", testShellManifest(), defaultShellFiles(), nil)
	unpaused, err := runShellsRequire(true, true)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(requirementKeys(unpaused.Installed), []string{"barStyle=qsbar"}) || len(unpaused.Kept) != 0 || len(unpaused.FellBack) != 0 {
		t.Fatalf("unpaused run = %#v", unpaused)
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
	// a real fallback keeps the old file beside the new one, and names it
	backups, _ := filepath.Glob(defaultShellConfigPath() + ".before-fallback-*")
	if len(backups) != 1 {
		t.Fatalf("backups = %v", backups)
	}
	if result.Backup != backups[0] {
		t.Fatalf("result backup = %q, want %q", result.Backup, backups[0])
	}
	if raw, err := os.ReadFile(backups[0]); err != nil || !strings.Contains(string(raw), `"vanished"`) {
		t.Fatalf("backup = %q, %v", raw, err)
	}
}

// A v1 box had qsbar selected; v2 moved it to the Store. When the catalogue
// cannot be read the bar stays selected for the next run, instead of becoming
// Orpheus for good. A retired bar still falls back.
func TestShellsRequireKeepsBarStyleWhenCatalogueUnreachable(t *testing.T) {
	f := newShellFixture(t)
	f.addShipped("orpheus", shippedTOML("orpheus"))
	if err := os.Remove(filepath.Join(f.catalogue, "subshells", "registry.json")); err != nil {
		t.Fatal(err)
	}
	f.writeConfig("shell.json", map[string]any{"barStyle": "qsbar", "qsbar": map[string]any{"opacity": 0.8}})
	result, err := runShellsRequire(true, true)
	if err != nil {
		t.Fatal(err)
	}
	if got := requirementKeys(result.Kept); !reflect.DeepEqual(got, []string{"barStyle=qsbar"}) || len(result.FellBack) != 0 {
		t.Fatalf("kept = %v, fell back = %v", got, requirementKeys(result.FellBack))
	}
	if style := f.readConfig("shell.json")["barStyle"]; style != "qsbar" {
		t.Fatalf("barStyle = %v", style)
	}
	if got := keptRequirementMessage(result.Kept[0]); got != "keeping barStyle qsbar until it can be installed" {
		t.Fatalf("kept message = %q", got)
	}
	if backups, _ := filepath.Glob(defaultShellConfigPath() + ".before-fallback-*"); len(backups) != 0 {
		t.Fatalf("a kept selection was backed up: %v", backups)
	}

	f.writeConfig("shell.json", map[string]any{"barStyle": "sumi"})
	retired, err := runShellsRequire(true, true)
	if err != nil {
		t.Fatal(err)
	}
	if got := requirementKeys(retired.FellBack); !reflect.DeepEqual(got, []string{"barStyle=sumi"}) {
		t.Fatalf("retired bar fell back = %v", got)
	}
}

func TestShellsRequireKeepsBarStyleWhenInstallFails(t *testing.T) {
	f := newShellFixture(t)
	f.addShipped("orpheus", shippedTOML("orpheus"))
	f.addCatalogueItem("subshells", "qsbar", testShellManifest(), defaultShellFiles(), nil)
	// the published file no longer matches its manifest hash, so the install fails
	writeShellTestFile(t, filepath.Join(f.catalogue, "subshells", "qsbar", "qml", "Scene.qml"), "broken\n", 0o644)
	f.writeConfig("shell.json", map[string]any{"barStyle": "qsbar"})
	result, err := runShellsRequire(true, true)
	if err != nil {
		t.Fatal(err)
	}
	if productInstalled("subshells", "qsbar") {
		t.Fatal("a broken item was installed")
	}
	if got := requirementKeys(result.Kept); !reflect.DeepEqual(got, []string{"barStyle=qsbar"}) || len(result.FellBack) != 0 {
		t.Fatalf("kept = %v, fell back = %v", got, requirementKeys(result.FellBack))
	}
	if style := f.readConfig("shell.json")["barStyle"]; style != "qsbar" {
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
				shell.Provides["dock"] = []ShellContribution{{ID: id + "-dock", Name: "Old dock", Entry: "qml/Scene.qml"}}
				shell.Provides["launcher"] = []ShellContribution{{ID: id + "-search", Name: "Old search", Entry: "qml/Scene.qml"}}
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

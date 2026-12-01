package main

import (
	"context"
	"reflect"
	"testing"
)

// gatedPartsManifest is one item whose dock is written for declaredManager and
// whose desktop widget set runs anywhere, as a faithful port carries both.
func gatedPartsManifest() ShellManifest {
	shell := testShellManifest()
	shell.ComponentsOnly, shell.StandaloneBar = true, true
	shell.Provides["dock"] = []ShellContribution{{
		ID: "portdock", Name: "Port dock", Entry: "qml/Scene.qml",
		WindowManager: declaredManager, Paths: []string{"qml/dock/**"},
	}}
	shell.Provides["desktopWidgets"] = []ShellContribution{{
		ID: "kit", Widget: "qml/Scene.qml", Roster: "qml/roster.json",
		RosterRecords: []map[string]any{{"id": "clock", "prefix": "kitClock", "label": "Clock", "kind": "clock", "sizes": []any{}}},
	}}
	return shell
}

func TestGatedPartFallsBackWhileItsItemInstalls(t *testing.T) {
	stubWindowManager(t, runningManager)
	f := newShellFixture(t)
	f.addShipped("orpheus", shippedTOML("orpheus"))
	f.addCatalogueItem("subshells", "port", gatedPartsManifest(), defaultShellFiles(), nil)
	f.writeConfig("shell.json", map[string]any{"barStyle": "orpheus", "dock": map[string]any{"design": "portdock"}})
	f.writeConfig("widgets.json", map[string]any{"kitClockEnabled": true})

	listed, err := runShellsRequire(false, false)
	if err != nil {
		t.Fatal(err)
	}
	want := []shellRequirement{
		{Selection: "dock.design", Value: "portdock", Category: "subshells", ID: "port"},
		{Selection: "desktopWidgets", Value: "kit", Category: "subshells", ID: "port", Available: true},
	}
	if !reflect.DeepEqual(listed.Missing, want) {
		t.Fatalf("missing = %#v\nwant %#v", listed.Missing, want)
	}

	fixed, err := runShellsRequire(true, true)
	if err != nil {
		t.Fatal(err)
	}
	if got := requirementKeys(fixed.Installed); !reflect.DeepEqual(got, []string{"desktopWidgets=kit"}) {
		t.Fatalf("installed = %v", got)
	}
	// a gated part is not paused: its selection falls back, never kept
	if got := requirementKeys(fixed.FellBack); !reflect.DeepEqual(got, []string{"dock.design=portdock"}) || len(fixed.Kept) != 0 {
		t.Fatalf("fell back = %v, kept = %v", got, requirementKeys(fixed.Kept))
	}
	if dock := f.readConfig("shell.json")["dock"].(map[string]any); dock["design"] != "ryoku" {
		t.Fatalf("dock = %v", dock)
	}
	if f.readConfig("widgets.json")["kitClockEnabled"] != true {
		t.Fatal("the ungated widget set was switched off")
	}
	record := indexItem(t, f.readIndex(), "subshells", "port")
	if !record.InUse || !record.Prepared {
		t.Fatalf("the item serving the widget set is not in use: %#v", record)
	}
	if rows := record.Provides["dock"]; len(rows) != 1 || rows[0].WindowManager != declaredManager {
		t.Fatalf("index dock rows = %#v", rows)
	}
	if rows := record.Provides["desktopWidgets"]; len(rows) != 1 || rows[0].WindowManager != "" {
		t.Fatalf("index widget rows = %#v", rows)
	}

	// Selecting only the gated part never puts the item in use or prepares it.
	f.writeConfig("shell.json", map[string]any{"barStyle": "orpheus", "dock": map[string]any{"design": "portdock"}})
	f.writeConfig("widgets.json", map[string]any{"kitClockEnabled": false})
	if _, err := runShellsSync(true); err != nil {
		t.Fatal(err)
	}
	if record := indexItem(t, f.readIndex(), "subshells", "port"); record.InUse || record.Prepared {
		t.Fatalf("a gated part put its item in use: %#v", record)
	}
	again, err := runShellsRequire(true, true)
	if err != nil {
		t.Fatal(err)
	}
	if got := requirementKeys(again.FellBack); !reflect.DeepEqual(got, []string{"dock.design=portdock"}) {
		t.Fatalf("installed gated part fell back = %v", got)
	}

	// On the window manager it is written for, the same part is served.
	stubWindowManager(t, declaredManager)
	f.writeConfig("shell.json", map[string]any{"barStyle": "orpheus", "dock": map[string]any{"design": "portdock"}})
	served, err := runShellsRequire(false, false)
	if err != nil || len(served.Missing) != 0 {
		t.Fatalf("missing on its own window manager = %#v, %v", served.Missing, err)
	}
}

func TestGatedWidgetSetIsSwitchedOffWhenInstalled(t *testing.T) {
	stubWindowManager(t, declaredManager)
	f := newShellFixture(t)
	f.addShipped("orpheus", shippedTOML("orpheus"))
	shell := gatedPartsManifest()
	shell.Provides["desktopWidgets"][0].WindowManager = declaredManager
	f.addCatalogueItem("subshells", "port", shell, defaultShellFiles(), nil)
	f.writeConfig("shell.json", map[string]any{"barStyle": "orpheus"})
	f.writeConfig("widgets.json", map[string]any{"kitClockEnabled": true})
	if fixed, err := runShellsRequire(true, true); err != nil || !reflect.DeepEqual(requirementKeys(fixed.Installed), []string{"desktopWidgets=kit"}) {
		t.Fatalf("install on its own window manager = %#v, %v", fixed, err)
	}

	// The catalogue no longer lists it, and the desktop moved to another
	// window manager: the installed set is still switched off.
	f.dropCatalogueItem("subshells", "port")
	stubWindowManager(t, runningManager)
	fixed, err := runShellsRequire(true, true)
	if err != nil {
		t.Fatal(err)
	}
	if got := requirementKeys(fixed.FellBack); !reflect.DeepEqual(got, []string{"desktopWidgets=kit"}) {
		t.Fatalf("fell back = %v", got)
	}
	if f.readConfig("widgets.json")["kitClockEnabled"] != false {
		t.Fatal("a gated widget set stayed on")
	}
}

func TestGatedBarFallsBackAndIsNeverInstalledForIt(t *testing.T) {
	stubWindowManager(t, runningManager)
	f := newShellFixture(t)
	f.addShipped("orpheus", shippedTOML("orpheus"))
	shell := gatedPartsManifest()
	shell.BarWindowManager, shell.BarPaths = declaredManager, []string{"qml/Scene.qml"}
	f.addCatalogueItem("subshells", "port", shell, defaultShellFiles(), nil)
	f.writeConfig("shell.json", map[string]any{"barStyle": "port"})

	fixed, err := runShellsRequire(true, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(fixed.Installed) != 0 || !reflect.DeepEqual(requirementKeys(fixed.FellBack), []string{"barStyle=port"}) {
		t.Fatalf("gated bar run = %#v", fixed)
	}
	if bar := f.readConfig("shell.json")["barStyle"]; bar != shellFallbackID {
		t.Fatalf("barStyle = %v", bar)
	}
	if productInstalled("subshells", "port") {
		t.Fatal("an item was installed for a bar that cannot run here")
	}

	// Installed for its widgets, the item still never serves the bar.
	f.writeConfig("widgets.json", map[string]any{"kitClockEnabled": true})
	if fixed, err := runShellsRequire(true, true); err != nil || !reflect.DeepEqual(requirementKeys(fixed.Installed), []string{"desktopWidgets=kit"}) {
		t.Fatalf("widget install = %#v, %v", fixed, err)
	}
	f.writeConfig("shell.json", map[string]any{"barStyle": "port"})
	fixed, err = runShellsRequire(true, true)
	if err != nil || !reflect.DeepEqual(requirementKeys(fixed.FellBack), []string{"barStyle=port"}) {
		t.Fatalf("installed gated bar = %#v, %v", fixed, err)
	}
	index := f.readIndex()
	record := indexItem(t, index, "subshells", "port")
	if record.BarWindowManager != declaredManager || !record.InUse {
		t.Fatalf("index record = %#v", record)
	}
	if index.Active != shellFallbackID {
		t.Fatalf("active = %q", index.Active)
	}
}

func TestCatalogueListsGatedPartsUnavailable(t *testing.T) {
	stubWindowManager(t, runningManager)
	f := newShellFixture(t)
	shell := gatedPartsManifest()
	shell.BarWindowManager = declaredManager
	f.addCatalogueItem("subshells", "port", shell, defaultShellFiles(), nil)

	items, _, err := newShellItemProvider("subshells", nil).Load(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	var port *Item
	for i := range items {
		if items[i].ID == "port" {
			port = &items[i]
		}
	}
	if port == nil {
		t.Fatal("port is not listed")
	}
	if port.Unavailable {
		t.Fatal("part gates made the whole item unavailable")
	}
	reason := partUnavailableReason(declaredManager)
	want := []PartGate{
		{Kind: "bar", ID: "port", RequiredWindowManager: declaredManager, Unavailable: true, UnavailableReason: reason},
		{Kind: "dock", ID: "portdock", RequiredWindowManager: declaredManager, Unavailable: true, UnavailableReason: reason},
	}
	if !reflect.DeepEqual(port.PartGates, want) {
		t.Fatalf("part gates = %#v\nwant %#v", port.PartGates, want)
	}

	stubWindowManager(t, declaredManager)
	items, _, err = newShellItemProvider("subshells", nil).Load(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		for _, gate := range item.PartGates {
			if gate.Unavailable {
				t.Fatalf("gate unavailable on its own window manager: %#v", gate)
			}
		}
	}
}

func TestPartGateValidation(t *testing.T) {
	cases := []struct {
		manager string
		paths   []string
		ok      bool
	}{
		{"", nil, true},
		{declaredManager, nil, true},
		{declaredManager, []string{"qml/bar/**", "qml/Overview.qml"}, true},
		{"", []string{"qml/bar/**"}, false},
		{"Not A Name", nil, false},
		{declaredManager, []string{"../escape"}, false},
		{declaredManager, []string{"/abs/*"}, false},
	}
	for _, c := range cases {
		if got := validPartGate(c.manager, c.paths); got != c.ok {
			t.Errorf("validPartGate(%q, %v) = %v, want %v", c.manager, c.paths, got, c.ok)
		}
	}
}

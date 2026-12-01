package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

const (
	splitWidgetsPart = "desktopWidgets/split-widgets"
	splitDockPart    = "dock/split-dock"
)

// splitShell is a subshell whose bar, widget set and dock each install on
// their own, with a file the bar and the widgets share.
func splitShell() ShellManifest {
	shell := testShellManifest()
	shell.BarEntry = "qml/components/bar/split/Main.qml"
	shell.Provides["desktopWidgets"] = []ShellContribution{{
		ID: "split-widgets", Name: "Split widgets",
		Widget:        "qml/components/desktopWidgets/split-widgets/Widget.qml",
		Roster:        "qml/components/desktopWidgets/split-widgets/roster.json",
		RosterRecords: []map[string]any{{"id": "clock", "prefix": "splitClock", "label": "Clock", "kind": "clock", "sizes": []any{}}},
	}}
	shell.Provides["dock"] = []ShellContribution{{
		ID: "split-dock", Name: "Split dock", Entry: "qml/components/dock/split-dock/Main.qml",
	}}
	return shell
}

func splitFiles() []shellTestFile {
	return []shellTestFile{
		{path: "LICENSE", body: "license\n"},
		{path: "qml/Scene.qml", body: "import QtQuick\nItem {}\n"},
		{path: "qml/shared/Common.qml", body: "import QtQuick\nItem { property int shared: 1 }\n"},
		{path: "qml/components/bar/split/Main.qml", body: "import QtQuick\nItem { Common {} }\n"},
		{path: "qml/components/desktopWidgets/split-widgets/Widget.qml", body: "import QtQuick\nItem { Common {} }\n"},
		{path: "qml/components/desktopWidgets/split-widgets/roster.json", body: "[]\n"},
		{path: "qml/components/dock/split-dock/Main.qml", body: "import QtQuick\nItem {}\n"},
	}
}

func splitParts() map[string]ProductPart {
	return map[string]ProductPart{
		partCore: {Files: []string{"LICENSE"}},
		partBar:  {Files: []string{"qml/components/bar/split/Main.qml", "qml/shared/Common.qml"}},
		splitWidgetsPart: {Files: []string{
			"qml/components/desktopWidgets/split-widgets/Widget.qml",
			"qml/components/desktopWidgets/split-widgets/roster.json",
			"qml/shared/Common.qml",
		}},
		splitDockPart: {Files: []string{"qml/components/dock/split-dock/Main.qml"}},
		partDesktop: {Files: []string{
			"qml/Scene.qml", "qml/components/bar/split/Main.qml",
			"qml/components/desktopWidgets/split-widgets/Widget.qml",
			"qml/components/desktopWidgets/split-widgets/roster.json",
			"qml/components/dock/split-dock/Main.qml", "qml/shared/Common.qml",
		}},
	}
}

// addSplitItem publishes a split subshell at version with the given parts,
// rewriting the manifest the fixture wrote so it carries the part table.
func (f *shellFixture) addSplitItem(id, version string, shell ShellManifest, files []shellTestFile, parts map[string]ProductPart, edit func(*ProductEntry)) ProductEntry {
	f.t.Helper()
	return f.addCatalogueItem("subshells", id, shell, files, func(entry *ProductEntry) {
		manifestPath := filepath.Join(f.catalogue, "subshells", id, "manifest.json")
		raw, err := os.ReadFile(manifestPath)
		if err != nil {
			f.t.Fatal(err)
		}
		var manifest ProductManifest
		if err := json.Unmarshal(raw, &manifest); err != nil {
			f.t.Fatal(err)
		}
		manifest.Version, manifest.Parts = version, parts
		if raw, err = json.Marshal(manifest); err != nil {
			f.t.Fatal(err)
		}
		writeShellTestFile(f.t, manifestPath, string(raw), 0o644)
		entry.Version, entry.ManifestSHA256 = version, testSHA(raw)
		entry.Parts = map[string]ProductPartSummary{}
		for key, part := range parts {
			if key != partCore {
				entry.Parts[key] = ProductPartSummary{Files: len(part.Files) + len(parts[partCore].Files), Name: key}
			}
		}
		entry.Widgets = map[string][]ProductWidgetLabel{"split-widgets": {{ID: "clock", Label: "Clock"}}}
		if edit != nil {
			edit(entry)
		}
	})
}

func receiptMemberPaths(t *testing.T, id string) []string {
	t.Helper()
	receipt, err := readReceipt("subshells", id)
	if err != nil {
		t.Fatal(err)
	}
	paths := []string{}
	for path := range shellBundleMembers(receipt) {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths
}

func installedReceiptParts(t *testing.T, id string) []string {
	t.Helper()
	receipt, err := readReceipt("subshells", id)
	if err != nil {
		t.Fatal(err)
	}
	dst, _, err := productDestination("subshells", id)
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyInstalledReceipt(dst, receipt); err != nil {
		t.Fatalf("installed bundle does not verify: %v", err)
	}
	return receipt.Parts
}

func TestPartInstallPullsCoreAndThePartAndIndexesOnlyIt(t *testing.T) {
	f := newShellFixture(t)
	f.addShipped("orpheus", shippedTOML("orpheus"))
	f.addSplitItem("split", "1.0.0", splitShell(), splitFiles(), splitParts(), nil)
	f.writeConfig("shell.json", map[string]any{"barStyle": "orpheus"})
	f.writeConfig("widgets.json", map[string]any{"splitClockEnabled": true})
	provider := newShellItemProvider("subshells", f.cache())

	if err := provider.InstallParts(context.Background(), "split", []string{splitWidgetsPart}); err != nil {
		t.Fatal(err)
	}
	if got := installedReceiptParts(t, "split"); !reflect.DeepEqual(got, []string{splitWidgetsPart}) {
		t.Fatalf("receipt parts = %v", got)
	}
	want := []string{
		"LICENSE",
		"qml/components/desktopWidgets/split-widgets/Widget.qml",
		"qml/components/desktopWidgets/split-widgets/roster.json",
		"qml/shared/Common.qml",
	}
	if got := receiptMemberPaths(t, "split"); !reflect.DeepEqual(got, want) {
		t.Fatalf("members = %v\nwant %v", got, want)
	}

	record := indexItem(t, f.readIndex(), "subshells", "split")
	if !record.Prepared || !record.InUse {
		t.Fatalf("the switched-on widget set did not prepare its item: %#v", record)
	}
	if record.Entry != "" || record.SubshellEntry != "" || !reflect.DeepEqual(record.Parts, []string{splitWidgetsPart}) {
		t.Fatalf("index offers a bar or desktop that is not installed: %#v", record)
	}
	if _, dock := record.Provides["dock"]; dock || len(record.Provides["desktopWidgets"]) != 1 || record.Provides["desktopWidgets"][0].Widget == "" {
		t.Fatalf("index provides = %#v", record.Provides)
	}

	items, _, err := provider.Load(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		if item.ID != "split" {
			continue
		}
		if !item.Installed || item.Active || !reflect.DeepEqual(item.InstalledParts, []string{splitWidgetsPart}) {
			t.Fatalf("catalogue row = %#v", item)
		}
		if item.Parts[splitWidgetsPart].Files != 4 || len(item.Widgets["split-widgets"]) != 1 {
			t.Fatalf("catalogue row parts = %#v widgets = %#v", item.Parts, item.Widgets)
		}
		return
	}
	t.Fatal("the catalogue does not list the split item")
}

func TestAddingAndRemovingPartsKeepsSharedFiles(t *testing.T) {
	f := newShellFixture(t)
	f.addShipped("orpheus", shippedTOML("orpheus"))
	f.addSplitItem("split", "1.0.0", splitShell(), splitFiles(), splitParts(), nil)
	f.writeConfig("widgets.json", map[string]any{"splitClockEnabled": true})
	ctx := context.Background()
	provider := newShellItemProvider("subshells", f.cache())
	if err := provider.InstallParts(ctx, "split", []string{splitWidgetsPart}); err != nil {
		t.Fatal(err)
	}

	// Adding the bar is one transaction over the same install.
	if err := provider.InstallParts(ctx, "split", []string{partBar}); err != nil {
		t.Fatal(err)
	}
	if got := installedReceiptParts(t, "split"); !reflect.DeepEqual(got, []string{partBar, splitWidgetsPart}) {
		t.Fatalf("parts after adding the bar = %v", got)
	}
	f.writeConfig("shell.json", map[string]any{"barStyle": "split"})
	if _, err := runShellsSync(false); err != nil {
		t.Fatal(err)
	}
	if record := indexItem(t, f.readIndex(), "subshells", "split"); !strings.HasSuffix(record.Entry, "qml/components/bar/split/Main.qml") || record.SubshellEntry != "" {
		t.Fatalf("index bar entry = %q, subshell entry = %q", record.Entry, record.SubshellEntry)
	}

	// Dropping the bar keeps the file the widgets still need, and its
	// selection falls back so nothing installs it again.
	if err := provider.RemoveParts(ctx, "split", []string{partBar}); err != nil {
		t.Fatal(err)
	}
	if got := installedReceiptParts(t, "split"); !reflect.DeepEqual(got, []string{splitWidgetsPart}) {
		t.Fatalf("parts after removing the bar = %v", got)
	}
	members := receiptMemberPaths(t, "split")
	if !contains(members, "qml/shared/Common.qml") || contains(members, "qml/components/bar/split/Main.qml") {
		t.Fatalf("members after removing the bar = %v", members)
	}
	if style := f.readConfig("shell.json")["barStyle"]; style != "orpheus" {
		t.Fatalf("bar style after removing its part = %v", style)
	}
	if record := indexItem(t, f.readIndex(), "subshells", "split"); record.Entry != "" {
		t.Fatalf("index still offers the removed bar: %#v", record)
	}

	// A part that is not installed cannot be removed; the last part removes
	// the item.
	if err := provider.RemoveParts(ctx, "split", []string{splitDockPart}); err == nil || !strings.Contains(err.Error(), "not installed") {
		t.Fatalf("removing an absent part = %v", err)
	}
	if err := provider.RemoveParts(ctx, "split", []string{splitWidgetsPart}); err != nil {
		t.Fatal(err)
	}
	if productInstalled("subshells", "split") {
		t.Fatal("removing the last part left the item installed")
	}
}

func TestWholeInstallKeepsPartsUnderTheDesktop(t *testing.T) {
	f := newShellFixture(t)
	f.addSplitItem("split", "1.0.0", splitShell(), splitFiles(), splitParts(), nil)
	ctx := context.Background()
	provider := newShellItemProvider("subshells", f.cache())
	if err := provider.Install(ctx, "split"); err != nil {
		t.Fatal(err)
	}
	if got := installedReceiptParts(t, "split"); got != nil {
		t.Fatalf("a plain install recorded parts %v", got)
	}
	if err := provider.RemoveParts(ctx, "split", []string{partBar}); err == nil || !strings.Contains(err.Error(), "desktop") {
		t.Fatalf("removing a part under the full desktop = %v", err)
	}
	// Dropping the desktop leaves every other part, without the scene only
	// the desktop needs.
	if err := provider.RemoveParts(ctx, "split", []string{partDesktop}); err != nil {
		t.Fatal(err)
	}
	if got := installedReceiptParts(t, "split"); !reflect.DeepEqual(got, []string{partBar, splitWidgetsPart, splitDockPart}) {
		t.Fatalf("parts after removing the desktop = %v", got)
	}
	if contains(receiptMemberPaths(t, "split"), "qml/Scene.qml") {
		t.Fatal("the desktop-only scene survived")
	}
	// Installing the desktop makes the item whole again.
	if err := provider.InstallParts(ctx, "split", []string{partDesktop}); err != nil {
		t.Fatal(err)
	}
	if got := installedReceiptParts(t, "split"); got != nil {
		t.Fatalf("installing the desktop left parts %v", got)
	}
}

func TestUpdateRefetchesInstalledPartsAndDropsVanishedOnes(t *testing.T) {
	f := newShellFixture(t)
	f.addSplitItem("split", "1.0.0", splitShell(), splitFiles(), splitParts(), nil)
	ctx := context.Background()
	provider := newShellItemProvider("subshells", f.cache())
	if err := provider.InstallParts(ctx, "split", []string{splitWidgetsPart, splitDockPart}); err != nil {
		t.Fatal(err)
	}

	// Version 2 drops the dock and changes the widget.
	shell := splitShell()
	delete(shell.Provides, "dock")
	files := []shellTestFile{}
	for _, file := range splitFiles() {
		switch file.path {
		case "qml/components/dock/split-dock/Main.qml":
			continue
		case "qml/components/desktopWidgets/split-widgets/Widget.qml":
			file.body = "import QtQuick\nItem { Common {} property int v: 2 }\n"
		}
		files = append(files, file)
	}
	parts := splitParts()
	delete(parts, splitDockPart)
	desktop := parts[partDesktop]
	desktop.Files = []string{}
	for _, file := range splitParts()[partDesktop].Files {
		if file != "qml/components/dock/split-dock/Main.qml" {
			desktop.Files = append(desktop.Files, file)
		}
	}
	parts[partDesktop] = desktop
	f.addSplitItem("split", "2.0.0", shell, files, parts, nil)

	// a new run, as `ryostore install` is, reads the republished registry
	if err := newShellItemProvider("subshells", f.cache()).Install(ctx, "split"); err != nil {
		t.Fatal(err)
	}
	receipt, err := readReceipt("subshells", "split")
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Version != "2.0.0" || !reflect.DeepEqual(installedReceiptParts(t, "split"), []string{splitWidgetsPart}) {
		t.Fatalf("updated receipt = %s %v", receipt.Version, receipt.Parts)
	}
	widget := shellBundleMembers(receipt)["qml/components/desktopWidgets/split-widgets/Widget.qml"]
	if widget.SHA256 != testSHA([]byte("import QtQuick\nItem { Common {} property int v: 2 }\n")) {
		t.Fatal("the update kept the old widget")
	}
	if contains(receiptMemberPaths(t, "split"), "qml/components/bar/split/Main.qml") {
		t.Fatal("the update pulled a part that was not installed")
	}
}

func TestManifestWithoutPartsInstallsWhole(t *testing.T) {
	f := newShellFixture(t)
	f.addCatalogueItem("subshells", "plain", splitShell(), splitFiles(), nil)
	provider := newShellItemProvider("subshells", f.cache())
	if err := provider.InstallParts(context.Background(), "plain", []string{partBar}); err != nil {
		t.Fatal(err)
	}
	receipt, err := readReceipt("subshells", "plain")
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Parts != nil || receipt.PartFiles != nil || len(shellBundleMembers(receipt)) != len(splitFiles()) {
		t.Fatalf("an item without parts installed in parts: %#v", receipt)
	}
	if err := provider.RemoveParts(context.Background(), "plain", []string{partBar}); err == nil || !strings.Contains(err.Error(), "not split") {
		t.Fatalf("removing a part of an unsplit item = %v", err)
	}
}

func TestPausedItemRefusesItsParts(t *testing.T) {
	f := newShellFixture(t)
	f.addSplitItem("split", "1.0.0", splitShell(), splitFiles(), splitParts(), func(entry *ProductEntry) {
		entry.DownloadPaused = true
		entry.DownloadPauseReason = "Being reworked."
	})
	err := newShellItemProvider("subshells", f.cache()).InstallParts(context.Background(), "split", []string{splitWidgetsPart})
	if err == nil || productInstalled("subshells", "split") {
		t.Fatalf("a paused item installed a part: %v", err)
	}
}

func TestInterruptedPartTransactionsRollBack(t *testing.T) {
	f := newShellFixture(t)
	f.addSplitItem("split", "1.0.0", splitShell(), splitFiles(), splitParts(), nil)
	ctx := context.Background()
	provider := newShellItemProvider("subshells", f.cache())
	if err := provider.InstallParts(ctx, "split", []string{splitWidgetsPart}); err != nil {
		t.Fatal(err)
	}
	previous := productTransactionCheckpoint
	t.Cleanup(func() { productTransactionCheckpoint = previous })
	productTransactionCheckpoint = func(phase string) error {
		if phase == "install-published" {
			return errProductTransactionInterrupted
		}
		return nil
	}
	if err := installProductParts(ctx, f.cache(), "subshells", f.entries["subshells"][0], []string{partBar}); !errors.Is(err, errProductTransactionInterrupted) {
		t.Fatalf("interrupted add = %v", err)
	}
	productTransactionCheckpoint = previous

	// Recovery, which every transaction runs first, puts the widget install
	// back: its receipt and its bundle.
	if err := recoverStoreTransactions(); err != nil {
		t.Fatal(err)
	}
	if got := installedReceiptParts(t, "split"); !reflect.DeepEqual(got, []string{splitWidgetsPart}) {
		t.Fatalf("parts after recovery = %v", got)
	}
	if err := provider.InstallParts(ctx, "split", []string{partBar}); err != nil {
		t.Fatalf("retry after interruption: %v", err)
	}

	productTransactionCheckpoint = func(phase string) error {
		if phase == "install-receipt" {
			return errProductTransactionInterrupted
		}
		return nil
	}
	if err := removeProductParts(ctx, "", "subshells", "split", []string{partBar}); !errors.Is(err, errProductTransactionInterrupted) {
		t.Fatalf("interrupted removal = %v", err)
	}
	productTransactionCheckpoint = previous
	if err := recoverStoreTransactions(); err != nil {
		t.Fatal(err)
	}
	if got := installedReceiptParts(t, "split"); !reflect.DeepEqual(got, []string{partBar, splitWidgetsPart}) {
		t.Fatalf("parts after an interrupted removal = %v", got)
	}
}

func TestSelectingAMissingBarOrDesktopInstallsThatPart(t *testing.T) {
	f := newShellFixture(t)
	f.addShipped("orpheus", shippedTOML("orpheus"))
	f.addSplitItem("split", "1.0.0", splitShell(), splitFiles(), splitParts(), nil)
	ctx := context.Background()
	if err := newShellItemProvider("subshells", f.cache()).InstallParts(ctx, "split", []string{splitWidgetsPart}); err != nil {
		t.Fatal(err)
	}

	f.writeConfig("shell.json", map[string]any{"barStyle": "split"})
	fixed, err := runShellsRequire(true, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(fixed.Installed) != 1 || fixed.Installed[0].Part != partBar {
		t.Fatalf("installed = %#v", fixed.Installed)
	}
	if got := installedReceiptParts(t, "split"); !reflect.DeepEqual(got, []string{partBar, splitWidgetsPart}) {
		t.Fatalf("parts after selecting the bar = %v", got)
	}
	if style := f.readConfig("shell.json")["barStyle"]; style != "split" {
		t.Fatalf("bar style fell back to %v", style)
	}

	if err := applySubshellPreset("split"); err != nil {
		t.Fatal(err)
	}
	if got := installedReceiptParts(t, "split"); got != nil {
		t.Fatalf("applying the full desktop left parts %v", got)
	}
}

func TestPartFlagsOnTheCommandLine(t *testing.T) {
	f := newShellFixture(t)
	f.addSplitItem("split", "1.0.0", splitShell(), splitFiles(), splitParts(), nil)
	provs := []Provider{newShellItemProvider("subshells", f.cache())}
	if err := runInstall(provs, []string{"subshells", "split", "--part", partBar, "--part", splitDockPart}); err != nil {
		t.Fatal(err)
	}
	if got := installedReceiptParts(t, "split"); !reflect.DeepEqual(got, []string{partBar, splitDockPart}) {
		t.Fatalf("parts = %v", got)
	}
	if err := runInstall(provs, []string{"subshells", "split", "--part", partCore}); err == nil {
		t.Fatal("core installed on its own")
	}
	if err := runRemove(provs, []string{"subshells", "split", "--part", splitDockPart}); err != nil {
		t.Fatal(err)
	}
	if got := installedReceiptParts(t, "split"); !reflect.DeepEqual(got, []string{partBar}) {
		t.Fatalf("parts after remove = %v", got)
	}
}

func TestReceiptPartsValidation(t *testing.T) {
	receipt := Receipt{
		Category: "subshells", ID: "split", Version: "1.0.0", Destination: "ryoku/subshells/split",
		Name: "Split", Shell: func() *ShellManifest { shell := splitShell(); return &shell }(),
		Files: []ReceiptFile{
			{Source: shellBundleName, Destination: shellBundleName, SHA256: testSHA([]byte("b")), Mode: "0644", Size: 1},
			{Source: "LICENSE", Destination: "LICENSE", SHA256: testSHA([]byte("l")), Mode: "0644", Size: 1, ArchiveMember: true},
			{Source: "qml/Scene.qml", Destination: "qml/Scene.qml", SHA256: testSHA([]byte("s")), Mode: "0644", Size: 1, ArchiveMember: true},
		},
		PartFiles: splitParts(),
		Parts:     []string{partBar},
	}
	if err := validateReceipt("subshells", "split", receipt); err == nil || !strings.Contains(err.Error(), "none of its parts") {
		t.Fatalf("a member outside the recorded parts = %v", err)
	}
	receipt.Parts = []string{partDesktop}
	if err := validateReceipt("subshells", "split", receipt); err == nil {
		t.Fatal("a receipt recorded the desktop as a part")
	}
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

// The old extras store states each row's licence; an unknown field would refuse
// the whole category, so docks, launchers and the rest would read as empty.
func TestRegistryEntryCarriesOriginLicenseAndParts(t *testing.T) {
	raw := `{"id":"split","origin":"upstream","license":"GPL-3.0-only","parts":{"bar":{"bytes":3,"files":2,"name":"Bar"}},"widgets":{"split-widgets":[{"id":"clock","label":"Clock","icon":""}]}}`
	var entry ProductEntry
	if err := json.Unmarshal([]byte(raw), &entry); err != nil {
		t.Fatal(err)
	}
	if entry.Origin != "upstream" || entry.License != "GPL-3.0-only" || entry.Parts[partBar].Files != 2 || entry.Widgets["split-widgets"][0].Label != "Clock" {
		t.Fatalf("entry = %#v", entry)
	}
}

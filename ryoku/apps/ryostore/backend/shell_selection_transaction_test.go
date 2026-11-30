package main

import "testing"

func TestSubshellRemovalRollbackRestoresOnlyItsOwnChoices(t *testing.T) {
	f := newShellFixture(t)
	f.writeConfig("shell.json", map[string]any{"subshell": "demo", "barStyle": "demo", "dock": map[string]any{"design": "second-dock"}})
	f.writeConfig("launcher.json", map[string]any{"variant": "demo-search"})
	shell := testShellManifest()
	shell.Provides.Dock = []ShellDockContribution{{ID: "first-dock"}, {ID: "second-dock"}}
	shell.Provides.Launcher = []ShellLauncherContribution{{ID: "demo-search"}}
	journal := productTransactionJournal{Category: "subshells", ID: "demo", Operation: "remove", SelectionToken: "removal", PriorReceipt: &Receipt{Shell: &shell}}
	if err := syncProductDerivedState(journal, true); err != nil {
		t.Fatal(err)
	}
	// A new independent bar choice belongs to the user, even during recovery.
	if err := writeBarStyleSelection(defaultShellConfigPath(), "new-bar"); err != nil {
		t.Fatal(err)
	}
	if err := syncProductDerivedState(journal, false); err != nil {
		t.Fatal(err)
	}
	got := f.readConfig("shell.json")
	if got["subshell"] != "demo" || got["barStyle"] != "new-bar" || got["dock"].(map[string]any)["design"] != "second-dock" {
		t.Fatalf("rollback = %v", got)
	}
	if got := f.readConfig("launcher.json")["variant"]; got != "demo-search" {
		t.Fatalf("launcher after rollback = %v", got)
	}
}

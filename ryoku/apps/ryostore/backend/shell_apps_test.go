package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A declared app gets a launcher entry and runs through `ryostore run`; a bad
// row gets neither, and the entry goes when the app does.
func TestItemAppsGetLauncherEntries(t *testing.T) {
	f := newShellFixture(t)
	f.addShipped("demo", shippedTOML("demo"))
	root := filepath.Join(f.shipped, "subshells", "demo")
	writeShellTestFile(t, filepath.Join(root, "apps", "notes.sh"), "#!/bin/sh\n", 0o755)
	declare := func(body string) {
		writeShellTestFile(t, filepath.Join(root, "data", "apps.json"), body, 0o644)
		if _, err := runShellsSync(false); err != nil {
			t.Fatal(err)
		}
	}
	entry := filepath.Join(dataHome(), "applications", "ryostore-demo_notes.desktop")
	theirs := filepath.Join(dataHome(), "applications", "ryostore-mine.desktop")
	writeShellTestFile(t, theirs, "[Desktop Entry]\nName=Mine\n", 0o644)

	declare(`[{"id":"notes","name":"Notes\nExec=evil","icon":"org.gnome.TextEditor","entry":"apps/notes.sh","args":["open",""]},
		{"id":"../up","name":"Up","entry":"apps/notes.sh"},
		{"id":"flat","name":"Flat","entry":"data/apps.json"},
		{"id":"out","name":"Out","entry":"../../etc/passwd"}]`)
	body, err := os.ReadFile(entry)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Name=NotesExec=evil (", "\nExec=ryostore run demo notes\n", "\nIcon=org.gnome.TextEditor\n"} {
		if !strings.Contains(string(body), want) {
			t.Fatalf("entry lacks %q:\n%s", want, body)
		}
	}
	if found, _ := filepath.Glob(filepath.Join(dataHome(), "applications", "ryostore-demo_*")); len(found) != 1 {
		t.Fatalf("entries %v", found)
	}

	var ran []string
	old := execItemApp
	t.Cleanup(func() { execItemApp = old })
	execItemApp = func(path string, argv []string, _ []string) error { ran = argv; return nil }
	if err := runItemApp([]string{"demo", "notes"}); err != nil {
		t.Fatal(err)
	}
	if len(ran) != 3 || ran[0] != filepath.Join(root, "apps", "notes.sh") || ran[1] != "open" || ran[2] != "" {
		t.Fatalf("ran %q", ran)
	}
	if runItemApp([]string{"demo", "out"}) == nil {
		t.Fatal("ran an app the item does not validly declare")
	}

	declare(`[]`)
	if _, err := os.Stat(entry); !os.IsNotExist(err) {
		t.Fatalf("entry left behind: %v", err)
	}
	if _, err := os.Stat(theirs); err != nil {
		t.Fatalf("removed an entry it did not write: %v", err)
	}
}

package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestAppEntriesRoundTripAndLeaveOtherFilesAlone(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "applications")
	mail := appEntry{ID: "ryoku-entry-mail", Name: "Mail", Command: `xdg-open https://mail.test/a%20b "c%20d" %u`, Icon: "mail"}
	tool := appEntry{ID: "ryoku-entry-tool", Name: `a\b`, Command: "htop", Terminal: true}
	if err := setAppEntries(dir, []appEntry{tool, mail}); err != nil {
		t.Fatal(err)
	}
	got, err := readAppEntries(dir)
	if err != nil || !reflect.DeepEqual(got, []appEntry{tool, mail}) {
		t.Fatalf("entries = %+v, %v", got, err)
	}
	body, _ := os.ReadFile(filepath.Join(dir, "ryoku-entry-mail.desktop"))
	if !strings.Contains(string(body), `Exec=xdg-open https://mail.test/a%%20b "c%20d" %u`) {
		t.Fatalf("desktop file:\n%s", body)
	}

	foreign := filepath.Join(dir, "ryoku-entry-own.desktop")
	if err := os.WriteFile(foreign, []byte("[Desktop Entry]\nName=Own\nExec=own\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := setAppEntries(dir, []appEntry{{ID: "ryoku-entry-own", Name: "x", Command: "y"}}); err == nil {
		t.Fatal("a file Settings did not write was replaced")
	}
	if err := setAppEntries(dir, nil); err != nil {
		t.Fatal(err)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*")); len(left) != 1 || left[0] != foreign {
		t.Fatalf("after removing every entry: %v", left)
	}
}

func TestAppEntriesRefuseUnsafeValues(t *testing.T) {
	for _, bad := range []appEntry{
		{ID: "../evil", Name: "x", Command: "y"},
		{ID: "ryoku-entry-x", Name: "", Command: "y"},
		{ID: "ryoku-entry-x", Name: "x", Command: " "},
		{ID: "ryoku-entry-x", Name: "x\nExec=evil", Command: "y"},
	} {
		dir := t.TempDir()
		if err := setAppEntries(dir, []appEntry{bad}); err == nil {
			t.Fatalf("%+v was accepted", bad)
		}
		if left, _ := os.ReadDir(dir); len(left) != 0 {
			t.Fatalf("%+v wrote %v", bad, left)
		}
	}
}

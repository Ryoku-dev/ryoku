package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestShellDockOptionsAreResolvedOnlyForPreparedItems(t *testing.T) {
	item := shellInventoryItem{Source: "store", Category: "subshells", ID: "paper", Digest: "test", Prepared: true}
	item.Shell.Provides = ShellProvides{"dock": {{ID: "paper", Name: "Paper", Entry: "qml/Dock.qml", Options: "qml/Options.qml"}}}
	row := shellIndexRecord(item).Provides["dock"][0]
	if !filepath.IsAbs(row.Options) || !strings.HasSuffix(row.Options, "/qml/Options.qml") {
		t.Fatalf("unresolved dock options: %#v", row)
	}
	item.Prepared = false
	if row := shellIndexRecord(item).Provides["dock"][0]; row.Options != "" {
		t.Fatalf("packed item exposed executable settings: %#v", row)
	}
}

func TestShellDockOptionsSurviveManifestDecode(t *testing.T) {
	data := `{"dock":[{"id":"paper","name":"Paper","entry":"qml/Dock.qml","options":"qml/Options.qml"}]}`
	var provides ShellProvides
	if err := json.Unmarshal([]byte(data), &provides); err != nil {
		t.Fatal(err)
	}
	roundtrip, err := json.Marshal(provides)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(roundtrip), `"options":"qml/Options.qml"`) {
		t.Fatalf("dock settings were lost: %s", roundtrip)
	}
}

func TestShellDockOptionsRejectUnsafePaths(t *testing.T) {
	for _, path := range []string{"../Options.qml", "/tmp/Options.qml", "qml/../Options.qml", "qml/Options.js", "images/Options.qml"} {
		shell := testShellManifest()
		data := `{"dock":[{"id":"paper","name":"Paper","entry":"qml/Dock.qml","options":` + string(mustJSON(t, path)) + `}]}`
		if err := json.Unmarshal([]byte(data), &shell.Provides); err != nil {
			t.Fatal(err)
		}
		if validateShellManifest("paper", shell) == nil {
			t.Fatalf("accepted unsafe options path %q", path)
		}
	}
}

func mustJSON(t *testing.T, value string) []byte {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestShellIndexSettingsWindowFollowsBarAndDesktopParts(t *testing.T) {
	item := shellInventoryItem{Source: "store", Category: "subshells", ID: "paper", Digest: "test", Prepared: true}
	item.Shell = testShellManifest()
	item.Shell.BarEntry = "qml/bar/Main.qml"
	item.Shell.SettingsWindow = "qml/settings/Main.qml"

	for _, test := range []struct {
		name  string
		parts []string
		want  bool
	}{
		{"whole install", nil, true},
		{"split with the bar", []string{partBar, splitDockPart}, true},
		{"split without the bar", []string{splitDockPart}, false},
	} {
		item.Parts = test.parts
		got := shellIndexRecord(item).SettingsWindow
		if !test.want {
			if got != "" {
				t.Fatalf("%s: settings window = %q, want empty", test.name, got)
			}
			continue
		}
		want := filepath.Join(shellUnpackedDir("subshells", "paper", "test"), "qml", "settings", "Main.qml")
		if got != want {
			t.Fatalf("%s: settings window = %q, want %q", test.name, got, want)
		}
	}

	item.Parts = nil
	item.Prepared = false
	if got := shellIndexRecord(item).SettingsWindow; got != "" {
		t.Fatalf("packed item exposed its settings window: %q", got)
	}
	item.Prepared = true
	item.Shell.SettingsWindow = ""
	raw, err := json.Marshal(shellIndexRecord(item))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "settingsWindow") {
		t.Fatalf("an item without a settings window emitted one: %s", raw)
	}
}

func TestShellManifestSettingsWindowSurvivesDecodeAndRejectsUnsafePaths(t *testing.T) {
	var shell ShellManifest
	if err := json.Unmarshal([]byte(`{"entry":"qml/Scene.qml","settingsWindow":"qml/settings/Main.qml","frameHost":"each"}`), &shell); err != nil {
		t.Fatal(err)
	}
	if shell.SettingsWindow != "qml/settings/Main.qml" {
		t.Fatalf("settings window = %q", shell.SettingsWindow)
	}
	if err := validateShellManifest("paper", shell); err != nil {
		t.Fatalf("rejected a valid settings window: %v", err)
	}
	for _, path := range []string{"../Main.qml", "/tmp/Main.qml", "qml/../Main.qml", "bin/Main.qml"} {
		shell.SettingsWindow = path
		if validateShellManifest("paper", shell) == nil {
			t.Fatalf("accepted unsafe settings window %q", path)
		}
	}
}

package main

import "testing"

func TestFullSubshellOwnershipSettingIsAccepted(t *testing.T) {
	shell := ShellManifest{Entry: "qml/extras.qml", BarEntry: "qml/bar.qml", FrameHost: "each",
		SubshellOwns: []string{"notifications"}, OwnsSetting: map[string]string{"notifications": "fixture.notifications"}}
	if err := validateShellManifest("fixture", shell); err != nil {
		t.Fatalf("full-only ownership setting rejected: %v", err)
	}
	shell.OwnsSetting["dock"] = "fixture.dock"
	if err := validateShellManifest("fixture", shell); err == nil {
		t.Fatal("unowned surface setting accepted")
	}
}

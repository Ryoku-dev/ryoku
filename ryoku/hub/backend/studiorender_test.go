package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStudioLinkedRender(t *testing.T) {
	home := studioCLIHome(t)
	id, _, err := studioCreate("Test", "", false)
	if err != nil {
		t.Fatal(err)
	}
	// Capture the renderer request without running a compositor or publishing.
	t.Setenv("WAYLAND_DISPLAY", "wayland-test")
	t.Setenv("PATH", home)
	if err := os.WriteFile(filepath.Join(home, "qs"), []byte("#!/bin/sh\nprintf '%s' \"$RYOKU_STUDIO_JOB\" > \"$HOME/job\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	request := filepath.Join(home, "job")
	reject := func(reason string, args ...string) {
		t.Helper()
		_, err := studioCommand(args, nil)
		if err == nil || !strings.Contains(err.Error(), reason) {
			t.Errorf("studio %v: want %q, got %v", args, reason, err)
		}
		if _, err := os.Stat(request); !os.IsNotExist(err) {
			t.Fatal("invalid render reached Quickshell")
		}
	}
	reject("Free canvas", "render", id, "print.png", "--linked")
	studioSay(t, "set", id, "card.sticker.enabled=true")
	reject("whole", "render", id, "print.png", "--plane", "sticker", "--linked")
	reject("whole", "render", id, "print.gif", "--linked", "--plane", "art0")
	reject("PNG", "render", id, "print.ryokucard", "--linked")
	reject("usage", "pack", id, "--linked")
	reject("usage", "submit", id, "--linked")

	for _, tc := range []struct {
		args   []string
		linked bool
	}{
		{[]string{"render", id, "print.png", "--linked"}, true},
		{[]string{"render", id, "print.gif", "--front", "--linked"}, true},
		{[]string{"render", id, "print.png", "--front"}, false},
		{[]string{"render", id, "print.gif"}, false},
		{[]string{"render", id, "print.ryokucard"}, false},
		{[]string{"pack", id}, false},
	} {
		_, _ = studioCommand(tc.args, nil) // The stub exits before drawing.
		raw, err := os.ReadFile(request)
		if err != nil {
			t.Fatalf("studio %v: missing job: %v", tc.args, err)
		}
		var job struct{ Linked bool }
		if err := json.Unmarshal(raw, &job); err != nil || job.Linked != tc.linked {
			t.Fatalf("studio %v: linked=%t: %v", tc.args, job.Linked, err)
		}
		if err = os.Remove(request); err != nil {
			t.Fatal(err)
		}
	}

	face := filepath.Join(home, "Face.qml")
	if err = os.WriteFile(face, []byte("import QtQuick\nItem {}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	studioSay(t, "import", id, face)
	studioSay(t, "set", id, "face=Face.qml")
	reject("custom face", "render", id, "print.png", "--linked")
}

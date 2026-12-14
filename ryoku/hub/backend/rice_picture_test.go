package main

import (
	"strings"
	"testing"

	wm "ryoku-wm"
)

func TestEmptyWorkspaceForARicePicture(t *testing.T) {
	at := func(id, output string, windows int, active bool) wm.Workspace {
		return wm.Workspace{ID: id, Output: output, Windows: windows, Active: active}
	}
	for name, tc := range map[string]struct {
		spaces   []wm.Workspace
		from, to string
	}{
		"another one is free":       {[]wm.Workspace{at("1", "A", 2, true), at("2", "A", 1, false), at("3", "A", 0, false)}, "1", "3"},
		"this one is free":          {[]wm.Workspace{at("1", "A", 0, false), at("4", "A", 0, true)}, "4", "4"},
		"free ones on other screen": {[]wm.Workspace{at("1", "A", 1, true), at("7", "B", 0, true)}, "1", "8"},
		"scratchpads do not count":  {[]wm.Workspace{at("1", "A", 1, true), {ID: "-98", Output: "A", Special: true}}, "1", "2"},
	} {
		from, to := emptyWorkspace(wm.Snapshot{FocusedOutput: "A", Workspaces: tc.spaces})
		if from != tc.from || to != tc.to {
			t.Errorf("%s: %q to %q, want %q to %q", name, from, to, tc.from, tc.to)
		}
	}
}

func TestRicePictureNeedsTheRiceWorn(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := ricePicture([]string{"--empty", "moe"}); err == nil || !strings.Contains(err.Error(), "apply this rice first") {
		t.Fatalf("got %v", err)
	}
}

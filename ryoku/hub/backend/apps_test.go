package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCandidateAliasesReportInstalledAlternative(t *testing.T) {
	binDir := t.TempDir()
	path := filepath.Join(binDir, "zen-browser")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir)

	aliases := candidateAliases("zen|zen-browser")
	if len(aliases) != 2 {
		t.Fatalf("aliases = %#v", aliases)
	}
	if aliases[0].Installed {
		t.Fatal("zen unexpectedly reported installed")
	}
	if !aliases[1].Installed {
		t.Fatal("zen-browser was not reported installed")
	}
	cmd, installed := resolveAliases(aliases)
	if !installed || cmd != "zen-browser" {
		t.Fatalf("resolved (%q, %v), want (zen-browser, true)", cmd, installed)
	}
}

// The Hub once called Zen the default browser whenever it was installed, while
// ryoku-app, which actually opens it, starts with Firefox.
func TestBrowserDefaultFollowsRyokuApp(t *testing.T) {
	for _, tc := range []struct {
		installed []string
		want      string
	}{
		{[]string{"firefox", "chromium", "zen-browser"}, "firefox"},
		{[]string{"chromium", "zen-browser"}, "chromium"},
		{[]string{"zen-browser"}, "zen-browser"},
		{nil, "firefox"},
	} {
		binDir := t.TempDir()
		for _, name := range tc.installed {
			if err := os.WriteFile(filepath.Join(binDir, name), []byte("#!/bin/sh\n"), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		t.Setenv("PATH", binDir)
		for _, r := range appRoles() {
			if r.Role == "browser" && r.Fallback != tc.want {
				t.Errorf("installed %v: default %q, want %q", tc.installed, r.Fallback, tc.want)
			}
		}
	}
	script, err := os.ReadFile("../../shell/scripts/ryoku-app")
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, line := range strings.Split(string(script), "\n") {
		if i := strings.Index(line, "command -v "); i >= 0 && strings.Contains(line, "echo") {
			order = append(order, strings.Fields(line[i+len("command -v "):])[0])
		}
	}
	if got := strings.Join(order, "|"); !strings.HasPrefix(got, browserOrder) {
		t.Errorf("ryoku-app tries %q, the Hub assumes %q", got, browserOrder)
	}
}

package main

import (
	"os"
	"path/filepath"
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

func TestBrowserShortcutDefaultsToSystem(t *testing.T) {
	for _, r := range appRoles() {
		if r.Role == "browser" {
			if r.Fallback != "" {
				t.Errorf("default browser is set to a fixed command: %q", r.Fallback)
			}
			return
		}
	}
	t.Fatal("browser role is missing")
}

// a browser picked in Settings becomes what links open in, once, and the
// system browser choice leaves the handlers alone
func TestSavingABrowserSetsTheLinkHandlers(t *testing.T) {
	refusingProvider(t)
	data := t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)
	t.Setenv("XDG_DATA_DIRS", data)
	if err := os.MkdirAll(filepath.Join(data, "applications"), 0o755); err != nil {
		t.Fatal(err)
	}
	entry := "[Desktop Entry]\nExec=brave %U\nMimeType=text/html;x-scheme-handler/https;\n"
	if err := os.WriteFile(filepath.Join(data, "applications", "brave-browser.desktop"), []byte(entry), 0o644); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(t.TempDir(), "xdg-mime.log")
	bin := t.TempDir()
	script := "#!/bin/sh\necho \"$@\" >> " + log + "\n"
	if err := os.WriteFile(filepath.Join(bin, "xdg-mime"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	for _, save := range []string{
		`{"desktop":{"apps":{"browser":"brave"}}}`,
		`{"desktop":{"apps":{"browser":"brave"},"gaps":4}}`,
		`{"desktop":{"apps":{"browser":""}}}`,
	} {
		if err := saveDesktop(save); err != nil {
			t.Fatal(err)
		}
	}
	want := "default brave-browser.desktop x-scheme-handler/http x-scheme-handler/https text/html\n"
	if got := readOrAbsent(log); got != want {
		t.Errorf("xdg-mime calls = %q, want one: %q", got, want)
	}
}

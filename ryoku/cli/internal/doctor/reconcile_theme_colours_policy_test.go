package doctor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setupColourDoctorTest(t *testing.T, withMarker bool) (shellPath, calledPath string) {
	t.Helper()
	root := t.TempDir()
	state := filepath.Join(t.TempDir(), "state")
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("XDG_STATE_HOME", state)
	if withMarker {
		marker := colourPolicyMarker()
		if err := os.MkdirAll(filepath.Dir(marker), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(marker, []byte("1\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	bin := t.TempDir()
	calledPath = filepath.Join(root, "called")

	if err := os.WriteFile(filepath.Join(bin, "ryogami"),
		[]byte("#!/bin/sh\nif [ \"$1\" = \"settings\" ] && [ \"$2\" = \"get\" ]; then\n  printf '\"wallpaper\"'\nelif [ \"$1\" = \"settings\" ] && [ \"$2\" = \"sync-colours\" ]; then\n  printf '%s' \"$*\" > "+calledPath+"\nfi\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	dir := filepath.Join(root, "ryoku")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	shellPath = filepath.Join(dir, "shell.json")
	return shellPath, calledPath
}

func TestReconcileThemeColoursPolicy(t *testing.T) {
	path, called := setupColourDoctorTest(t, true)

	if err := os.WriteFile(path, []byte(`{"theme":{"colours":"ryoku"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := reconcileThemeColoursPolicy(true); got.status != recWouldFix {
		t.Fatalf("check-only status = %v, want would fix", got.status)
	}
	if got := reconcileThemeColoursPolicy(false); got.status != recFixed {
		t.Fatalf("repair status = %v detail = %q", got.status, got.detail)
	}
	args, err := os.ReadFile(called)
	if err != nil || strings.TrimSpace(string(args)) != "settings sync-colours" {
		t.Fatalf("mirror command = %q err = %v", args, err)
	}

	if err := os.WriteFile(path, []byte(`{"theme":{"colours":"wallpaper"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(called); err != nil {
		t.Fatal(err)
	}
	if got := reconcileThemeColoursPolicy(false); got.status != recOK {
		t.Fatalf("agreeing settings status = %v", got.status)
	}
	if _, err := os.Stat(called); !os.IsNotExist(err) {
		t.Errorf("a no-op repair ran a command")
	}
}

func TestReconcileThemeColoursPolicyWaitsForMigration(t *testing.T) {
	path, called := setupColourDoctorTest(t, false)

	if err := os.WriteFile(path, []byte(`{"theme":{"colours":"ryoku"}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	if got := reconcileThemeColoursPolicy(false); got.status != recOK {
		t.Fatalf("status before migration = %v, want ok", got.status)
	}
	if _, err := os.Stat(called); !os.IsNotExist(err) {
		t.Errorf("reconcile ran before migration marker existed")
	}
}

func TestReconcileThemeColoursPolicyTreatsAbsentShellColoursAsWallpaper(t *testing.T) {
	path, called := setupColourDoctorTest(t, true)
	bin := strings.Split(os.Getenv("PATH"), string(os.PathListSeparator))[0]
	if err := os.WriteFile(filepath.Join(bin, "ryogami"),
		[]byte("#!/bin/sh\nif [ \"$1\" = \"settings\" ] && [ \"$2\" = \"get\" ]; then\n  printf '\"wallpaper\"'\nelif [ \"$1\" = \"settings\" ] && [ \"$2\" = \"sync-colours\" ]; then\n  printf '%s' \"$*\" > "+called+"\nfi\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := reconcileThemeColoursPolicy(false); got.status != recOK {
		t.Fatalf("absent theme.colours with wallpaper policy = %v (%q), want ok", got.status, got.detail)
	}
	if _, err := os.Stat(called); !os.IsNotExist(err) {
		t.Errorf("reconcile ran sync-colours on an agreeing default")
	}
}

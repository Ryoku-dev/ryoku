package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ryoku-cli/internal/updater"
	wm "ryoku-wm"
)

func installFakeWmHost(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	logPath := filepath.Join(dir, "calls")
	body := `#!/bin/sh
printf '%s\n' "$*" >> "$RYOKU_HOST_LOG"
case "$2" in
  install-plan)
    if [ "$RYOKU_HOST_AVAILABLE" = "1" ]; then
      echo install
      exit 0
    fi
    [ -n "$RYOKU_HOST_PUBLISHED" ] || exit 3
    printf '%s\n' "$RYOKU_HOST_PUBLISHED"
    ;;
  why)
    if [ -n "$RYOKU_HOST_REASON" ]; then
      printf '%s\n' "$RYOKU_HOST_REASON"
      exit 0
    fi
    exit 3
    ;;
  installed)
    exit 0
    ;;
  *)
    exit 64
    ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "ryoku-host"), []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RYOKU_HOST_LOG", logPath)
	t.Setenv("RYOKU_HOST_PUBLISHED", "")
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return logPath
}

func TestTargetPackageAvailabilityReportsHostReason(t *testing.T) {
	logPath := installFakeWmHost(t)
	reason := "Ryoku's Hyprland needs GCC 15 and Void still ships GCC 14."
	t.Setenv("RYOKU_HOST_AVAILABLE", "0")
	t.Setenv("RYOKU_HOST_REASON", reason)

	_, err := wmSwitchPlan("hyprland", false, false)
	if err == nil {
		t.Fatal("unavailable target was accepted")
	}
	if !strings.Contains(err.Error(), reason) {
		t.Fatalf("refusal = %q, want host reason %q", err, reason)
	}
	calls, readErr := os.ReadFile(logPath)
	if readErr != nil {
		t.Fatal(readErr)
	}
	want := "pkg install-plan ryoku-desktop-hyprland\npkg why ryoku-desktop-hyprland\n"
	if string(calls) != want {
		t.Fatalf("host calls = %q, want %q", calls, want)
	}
}

func TestWmSwitchPackageChecksAndInstallUseHostSeam(t *testing.T) {
	logPath := installFakeWmHost(t)
	t.Setenv("RYOKU_HOST_AVAILABLE", "1")

	plan, err := wmSwitchPlan("niri", false, true)
	if err != nil {
		t.Fatalf("available target refused: %v", err)
	}
	if !packageInstalled("ryoku-desktop-current") {
		t.Fatal("host-installed package was not detected")
	}
	calls, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	wantCalls := "pkg install-plan ryoku-desktop-niri\npkg installed ryoku-desktop-current\n"
	if string(calls) != wantCalls {
		t.Fatalf("host calls = %q, want %q", calls, wantCalls)
	}
	wantInstall := []string{
		"ryoku-host", "pkg", "install", "--overwrite", updater.RyokuOverwriteGlob, "ryoku-desktop-niri",
	}
	if got := wmSwitchInstallArgs("ryoku-desktop-niri", plan); !reflect.DeepEqual(got, wantInstall) {
		t.Fatalf("switch install = %q, want %q", got, wantInstall)
	}
}

func TestWmSwitchRechecksUpdateConsent(t *testing.T) {
	installFakeWmHost(t)
	t.Setenv("RYOKU_HOST_AVAILABLE", "0")
	t.Setenv("RYOKU_HOST_PUBLISHED", "upgrade")
	if _, err := wmSwitchPlan("umbriel", false, false); err == nil || !strings.Contains(err.Error(), "--upgrade") {
		t.Fatalf("full upgrade without explicit consent: %v", err)
	}
	for _, test := range []struct {
		plan  wm.VariantInstall
		allow bool
		flag  string
	}{
		{wm.VariantUpgrade, true, "--upgrade"},
		{wm.VariantRefresh, false, "--refresh"},
		{wm.VariantLocal, false, ""},
	} {
		t.Setenv("RYOKU_HOST_PUBLISHED", string(test.plan))
		plan, err := wmSwitchPlan("umbriel", false, test.allow)
		if err != nil || plan != test.plan {
			t.Fatalf("plan = %q, error = %v, want %q", plan, err, test.plan)
		}
		want := []string{"ryoku-host", "pkg", "install"}
		if test.flag != "" {
			want = append(want, test.flag)
		}
		want = append(want, "--overwrite", updater.RyokuOverwriteGlob, "ryoku-desktop-umbriel")
		if got := wmSwitchInstallArgs("ryoku-desktop-umbriel", plan); !reflect.DeepEqual(got, want) {
			t.Fatalf("switch install = %q, want %q", got, want)
		}
	}
	t.Setenv("RYOKU_HOST_PUBLISHED", "unknown")
	if _, err := wmSwitchPlan("umbriel", false, true); err == nil {
		t.Fatal("accepted an unknown transaction")
	}
}

func TestWmSwitchUsesReadyLocalSessionOffline(t *testing.T) {
	log := installFakeWmHost(t)
	if _, err := wmSwitchPlan("umbriel", true, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(log); !os.IsNotExist(err) {
		t.Fatalf("deployed session queried packages: %v", err)
	}
}

// Every provider the seam knows is offered now that each has a published
// variant package and an official-repository compositor source.
func TestKnownAllProviderIncludesUmbrielWithoutOptIn(t *testing.T) {
	t.Setenv("RYOKU_WM_EXPERIMENTAL", "")
	if !knownProvider("umbriel") {
		t.Fatal("umbriel not offered")
	}
	if !knownAllProvider("umbriel") {
		t.Fatal("umbriel unknown to the all-provider query")
	}
	if !knownAllProvider("niri") || knownAllProvider("nope") {
		t.Fatal("all-provider lookup misclassifies a shipped or unknown name")
	}
}

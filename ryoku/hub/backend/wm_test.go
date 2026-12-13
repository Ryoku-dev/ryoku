package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	wm "ryoku-wm"
)

func TestWMListIncludesUnavailableReason(t *testing.T) {
	providers := wm.Providers()
	if len(providers) < 2 {
		t.Fatalf("need two window-manager providers, got %d", len(providers))
	}
	unavailablePackage := wmPackage(providers[0])
	availablePackage := wmPackage(providers[1])
	const reason = "This desktop is not packaged for this host yet."

	bin := t.TempDir()
	host := `#!/bin/sh
case "$1:$2:$3" in
  "pkg:install-plan:$RYOKU_TEST_AVAILABLE_PACKAGE") echo install ;;
  "pkg:why:$RYOKU_TEST_UNAVAILABLE_PACKAGE") printf '%s\n' "$RYOKU_TEST_UNAVAILABLE_REASON"; exit 0 ;;
  *) exit 1 ;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "ryoku-host"), []byte(host), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Setenv("RYOKU_TEST_AVAILABLE_PACKAGE", availablePackage)
	t.Setenv("RYOKU_TEST_UNAVAILABLE_PACKAGE", unavailablePackage)
	t.Setenv("RYOKU_TEST_UNAVAILABLE_REASON", reason)

	var listErr error
	out := captureStdout(t, func() { listErr = wmList() })
	if listErr != nil {
		t.Fatal(listErr)
	}
	var rows []wmProvider
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("decode wm list: %v\n%s", err, out)
	}

	seenUnavailable := false
	seenAvailable := false
	for _, row := range rows {
		switch row.Package {
		case unavailablePackage:
			seenUnavailable = true
			if row.Available {
				t.Fatalf("unavailable provider %q marked available", row.Name)
			}
			if row.Selectable {
				t.Fatalf("unavailable, undeployed provider %q marked selectable", row.Name)
			}
			if row.Reason != reason {
				t.Fatalf("unavailable provider reason = %q, want %q", row.Reason, reason)
			}
		case availablePackage:
			seenAvailable = true
			if !row.Available {
				t.Fatalf("available provider %q marked unavailable", row.Name)
			}
			if !row.Selectable {
				t.Fatalf("available provider %q marked unselectable", row.Name)
			}
			if row.Reason != "" {
				t.Fatalf("available provider reason = %q, want empty", row.Reason)
			}
		}
	}
	if !seenUnavailable || !seenAvailable {
		t.Fatalf("provider rows missing: unavailable=%t available=%t", seenUnavailable, seenAvailable)
	}
}

func TestWMSelectableAcceptsPackageOrDeployment(t *testing.T) {
	tests := []struct {
		name             string
		packageAvailable bool
		deployed         bool
		want             bool
	}{
		{name: "published package", packageAvailable: true, want: true},
		{name: "checkout deployment", deployed: true, want: true},
		{name: "package and deployment", packageAvailable: true, deployed: true, want: true},
		{name: "neither", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := wmSelectable(tt.packageAvailable, tt.deployed); got != tt.want {
				t.Fatalf("wmSelectable(%t, %t) = %t, want %t", tt.packageAvailable, tt.deployed, got, tt.want)
			}
		})
	}
}

func TestWMListAndPreviewWithoutTargetProvider(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("RYOKU_WM", "")
	for _, key := range wm.SessionHandles() {
		t.Setenv(key, "")
	}
	t.Setenv("XDG_CURRENT_DESKTOP", wm.ProviderHyprland)
	t.Setenv("ACTIVE_PKG", wmPackage(wm.ProviderHyprland))
	t.Setenv("LOCAL_PKG", wmPackage(wm.ProviderNiri))
	t.Setenv("ABSENT_PKG", wmPackage(wm.ProviderUmbriel))
	host := `#!/bin/sh
case "$1:$2:$3" in
  "pkg:installed:$ACTIVE_PKG") exit 0 ;;
  "pkg:install-plan:$ACTIVE_PKG"|"pkg:install-plan:$LOCAL_PKG") echo install ;;
  "pkg:install-plan:$ABSENT_PKG") [ -n "$PLAN" ] && printf '%s\n' "$PLAN" || exit 3 ;;
  *) exit 3 ;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "ryoku-host"), []byte(host), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		plan                       string
		available, requiresUpgrade bool
	}{
		{"upgrade", true, true},
		{"refresh", true, false},
		{"install", true, false},
		{"", false, false},
	} {
		t.Run("plan="+test.plan, func(t *testing.T) {
			t.Setenv("PLAN", test.plan)
			var err error
			out := captureStdout(t, func() { err = runWm([]string{"list"}) })
			if err != nil {
				t.Fatal(err)
			}
			var rows []wmProvider
			if err := json.Unmarshal([]byte(out), &rows); err != nil {
				t.Fatal(err)
			}
			byName := make(map[string]wmProvider)
			for _, row := range rows {
				byName[row.Name] = row
			}
			if row := byName[wm.ProviderHyprland]; !row.Active || !row.Installed {
				t.Fatalf("current desktop = %+v", row)
			}
			if row := byName[wm.ProviderNiri]; row.Active || row.Installed || !row.Available || !row.Selectable || row.RequiresUpgrade {
				t.Fatalf("local package = %+v", row)
			}
			row, ok := byName[wm.ProviderUmbriel]
			if !ok || row.Active || row.Installed || row.Deployed || row.Caps != nil || row.Available != test.available || row.Selectable != test.available || row.RequiresUpgrade != test.requiresUpgrade {
				t.Fatalf("absent provider = %+v", row)
			}
			out = captureStdout(t, func() { err = runWm([]string{"preview", wm.ProviderUmbriel}) })
			if err != nil {
				t.Fatal(err)
			}
			var preview wmPreviewReport
			if err := json.Unmarshal([]byte(out), &preview); err != nil {
				t.Fatal(err)
			}
			if preview.Target != row.Name || preview.Active != wm.ProviderHyprland || preview.Installed || preview.Deployed || preview.Exact || preview.Available != row.Available || preview.Selectable != row.Selectable || preview.RequiresUpgrade != row.RequiresUpgrade {
				t.Fatalf("preview = %+v, list = %+v", preview, row)
			}
		})
	}
}

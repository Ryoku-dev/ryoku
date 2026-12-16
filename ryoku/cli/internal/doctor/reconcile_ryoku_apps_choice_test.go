package doctor

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ryoku-cli/internal/apprelease"
	"ryoku-cli/internal/host"
)

// chooseApps writes Settings' Ryoku apps choices for one test.
func chooseApps(t *testing.T, body string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "apps.json")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RYOKU_APPS_FILE", path)
}

// An app turned off or removed in Settings is a plain OK: doctor never installs
// it, enables its socket or installs RyoManager's renderer over the choice.
func TestDoctorHonoursRyokuAppsChoice(t *testing.T) {
	oldManager, oldInstalled, oldInstall := doctorPackageManager, doctorPackageInstalled, doctorPackageInstall
	oldTunes, oldPort, oldManagerEnsure := ryotunesEnsure, ryoportEnsure, ryomanagerEnsure
	t.Cleanup(func() {
		doctorPackageManager, doctorPackageInstalled, doctorPackageInstall = oldManager, oldInstalled, oldInstall
		ryotunesEnsure, ryoportEnsure, ryomanagerEnsure = oldTunes, oldPort, oldManagerEnsure
	})
	isolateProvisioned(t)
	t.Setenv("HOME", t.TempDir())
	chooseApps(t, `{"ryoport": "removed", "ryotunes": "off", "ryomanager": "off"}`)
	doctorPackageManager = func() (host.PackageManager, error) { return host.Pacman, nil }
	doctorPackageInstalled = func(name string) bool { return name == "ryoku-desktop" }
	doctorPackageInstall = func(...string) int { t.Fatal("doctor installed a package"); return 1 }
	never := func(context.Context) (apprelease.Status, error) {
		t.Fatal("doctor ran the release lane")
		return apprelease.Status{}, nil
	}
	ryotunesEnsure, ryoportEnsure, ryomanagerEnsure = never, never, never

	for name, result := range map[string]recResult{
		"ryoport":    reconcileRyoport(false),
		"ryotunes":   reconcileRyotunes(false),
		"ryomanager": reconcileRyomanagerRenderer(false),
	} {
		if result.status != recOK || !strings.Contains(result.detail, "Settings > Ryoku apps") {
			t.Errorf("%s: %#v", name, result)
		}
	}
}

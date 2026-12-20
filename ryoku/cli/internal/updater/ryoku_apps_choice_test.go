package updater

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ryoku-cli/internal/apprelease"
	"ryoku-cli/internal/ryokumanifest"
)

func chooseApps(t *testing.T, body string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "apps.json")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RYOKU_APPS_FILE", path)
}

// A Ryoku app removed in Settings before the baseline saw it would otherwise
// read as never delivered and come back on the next update.
func TestManifestNeverDeliversARemovedRyokuApp(t *testing.T) {
	chooseApps(t, `{"ryofiles": "removed", "prowl": "off"}`)
	m := &ryokumanifest.Manifest{FirstParty: []string{"ryofiles", "prowl-engine", "ryoku-hub"}}
	plan := PlanManifest(m, map[string]bool{}, m, map[string]bool{"prowl-engine": true})
	if !slices.Equal(plan.Install, []string{"ryoku-hub"}) {
		t.Fatalf("install = %v, want only ryoku-hub", plan.Install)
	}
	if r := Verify(*m, map[string]bool{"ryoku-hub": true}, nil, nil); len(r.Missing) != 0 {
		t.Fatalf("verify counts a removed app missing: %v", r.Missing)
	}
}

func TestOffRyokuAppsAreNotUpdated(t *testing.T) {
	chooseApps(t, `{"ryotunes": "off", "ryoport": "removed", "ryofiles": "off"}`)
	t.Setenv("RYOKU_HOST_PKGMGR", "pacman")
	pointLauncherAt(t, nil)
	oldT, oldTU, oldP, oldPU := checkRyotunesRelease, upgradeRyotunesRelease, checkRyoportRelease, upgradeRyoportRelease
	oldH, oldHU := checkHikariRelease, upgradeHikariRelease
	t.Cleanup(func() {
		checkRyotunesRelease, upgradeRyotunesRelease, checkRyoportRelease, upgradeRyoportRelease = oldT, oldTU, oldP, oldPU
		checkHikariRelease, upgradeHikariRelease = oldH, oldHU
	})
	never := func(context.Context) (apprelease.Status, error) {
		t.Fatal("an app turned off or removed in Settings was checked or upgraded")
		return apprelease.Status{}, nil
	}
	checkRyotunesRelease, upgradeRyotunesRelease, checkRyoportRelease, upgradeRyoportRelease = never, never, never, never
	// Hikari is on here but absent on this box: the lane reads it and moves on.
	absent := func(context.Context) (apprelease.Status, error) { return apprelease.Status{}, nil }
	checkHikariRelease, upgradeHikariRelease = absent, absent
	var r statusReport
	addIndependentAppUpdates(&r)
	upgradeIndependentApps()

	args := strings.Join(systemUpgradeArgs(), " ")
	// removed Ryoport is not ignored: if it was put back by hand it still updates
	if !strings.HasSuffix(args, "--ignore ryotunes,ryofiles") {
		t.Fatalf("system upgrade takes the off apps: %s", args)
	}
}

package updater

import (
	"context"
	"testing"

	"ryoku-cli/internal/apprelease"
)

func TestNativePackageManagersSkipStandaloneAppLanes(t *testing.T) {
	for _, manager := range []string{"dnf", "xbps"} {
		t.Run(manager, func(t *testing.T) {
			oldTunesCheck, oldTunesUpgrade := checkRyotunesRelease, upgradeRyotunesRelease
			oldPortCheck, oldPortUpgrade := checkRyoportRelease, upgradeRyoportRelease
			oldHikariCheck, oldHikariUpgrade := checkHikariRelease, upgradeHikariRelease
			t.Cleanup(func() {
				checkRyotunesRelease, upgradeRyotunesRelease = oldTunesCheck, oldTunesUpgrade
				checkRyoportRelease, upgradeRyoportRelease = oldPortCheck, oldPortUpgrade
				checkHikariRelease, upgradeHikariRelease = oldHikariCheck, oldHikariUpgrade
			})
			t.Setenv("RYOKU_HOST_PKGMGR", manager)
			unexpected := func(context.Context) (apprelease.Status, error) {
				t.Fatal("native repository lane queried or installed a standalone Arch release")
				return apprelease.Status{}, nil
			}
			checkRyotunesRelease, upgradeRyotunesRelease = unexpected, unexpected
			checkRyoportRelease, upgradeRyoportRelease = unexpected, unexpected
			checkHikariRelease, upgradeHikariRelease = unexpected, unexpected

			upgradeIndependentApps()
			report := statusReport{}
			addIndependentAppUpdates(&report)
			if len(report.Updates) != 0 || report.Behind != 0 || report.Available {
				t.Fatalf("standalone lane changed native report: %#v", report)
			}
		})
	}
}

func TestIndependentReleasesRespectSearchChoice(t *testing.T) {
	for _, hidden := range []bool{false, true} {
		t.Run(map[bool]string{false: "shown", true: "hidden"}[hidden], func(t *testing.T) {
			t.Setenv("RYOKU_HOST_PKGMGR", "pacman")
			t.Setenv("HOME", t.TempDir())
			t.Setenv("XDG_DATA_HOME", t.TempDir())
			if hidden {
				v := "{\"hiddenApps\":[\"ryotunes\"]}"
				pointLauncherAt(t, &v)
			} else {
				pointLauncherAt(t, nil)
			}
			oldT, oldTU, oldP, oldPU := checkRyotunesRelease, upgradeRyotunesRelease, checkRyoportRelease, upgradeRyoportRelease
			oldH, oldHU := checkHikariRelease, upgradeHikariRelease
			t.Cleanup(func() {
				checkRyotunesRelease, upgradeRyotunesRelease, checkRyoportRelease, upgradeRyoportRelease = oldT, oldTU, oldP, oldPU
				checkHikariRelease, upgradeHikariRelease = oldH, oldHU
			})
			calls := map[string]int{}
			action := func(id string) func(context.Context) (apprelease.Status, error) {
				return func(context.Context) (apprelease.Status, error) {
					calls[id]++
					return apprelease.Status{Installed: "1.0.1-1", Latest: "2.0.0-1", Available: true}, nil
				}
			}
			checkRyotunesRelease, upgradeRyotunesRelease = action("tunes check"), action("tunes upgrade")
			checkRyoportRelease, upgradeRyoportRelease = action("port check"), action("port upgrade")
			checkHikariRelease, upgradeHikariRelease = action("hikari check"), action("hikari upgrade")
			var r statusReport
			addIndependentAppUpdates(&r)
			upgradeIndependentApps()
			want := 1
			if hidden {
				want = 0
			}
			if calls["tunes check"] != want || calls["tunes upgrade"] != want || calls["port check"] != 1 || calls["port upgrade"] != 1 ||
				calls["hikari check"] != 1 || calls["hikari upgrade"] != 1 || !r.Available || len(r.Updates) != want+2 || r.Updates[len(r.Updates)-1].Name != "hikari" {
				t.Fatalf("actions %+v, report %+v", calls, r)
			}
		})
	}
}

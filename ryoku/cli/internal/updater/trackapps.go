package updater

import (
	"strings"

	"ryoku-cli/internal/host"
	"ryoku-cli/internal/ryokuapps"

	i18n "ryoku-i18n"
)

// appsUpdatedEnv tells deploy.sh that the update running it moves the apps
// itself. An older ryoku does not set it, so there deploy.sh does it.
const appsUpdatedEnv = "RYOKU_UPDATE_APPS"

// UpdateApps moves the installed Ryoku apps a source build does not lay
// itself. A source box never takes the [ryoku] set, so without this Ryofiles
// and Ryoni stay where the switch found them. ryoku-desktop and its parts are
// left alone: the checkout is the desktop there (#1155).
func UpdateApps() {
	if err := repoSync(false); err != nil {
		progress.logf(i18n.T("Could not refresh the package databases: %v"), err)
	} else {
		updateRepoApps()
	}
	upgradeIndependentApps()
}

// updateRepoApps moves one app at a time, so one that fails keeps no other back.
func updateRepoApps() {
	for _, a := range trackApps() {
		switch {
		case a.held || updatePackageManager() == host.Pacman && hasReleaseLane(a.pkg):
		case a.compared < 0:
			if _, err := runRyokuUpgrade([]string{ryokuTarget(a.pkg)}); err != nil {
				progress.logf(i18n.T("Could not update %s: %v"), a.name, err)
				continue
			}
			progress.logf(i18n.T("%s updated to %s"), a.name, a.serves)
		case a.compared > 0:
			progress.detailf(i18n.T("%s stays at %s; this track has the older %s"), a.name, a.have, a.serves)
		default:
			progress.detailf(i18n.T("%s is current (%s)"), a.name, a.have)
		}
	}
}

// hasReleaseLane: upgradeIndependentApps moves the app.
func hasReleaseLane(pkg string) bool {
	for _, lane := range independentReleaseApps() {
		if lane.app.Name == pkg {
			return true
		}
	}
	return false
}

// trackApp is one installed Ryoku app beside what the package source serves.
type trackApp struct {
	name, pkg, have, serves string
	compared                int // < 0: the source has a newer one
	held                    bool
}

func trackApps() (apps []trackApp) {
	repo := repositoryHost()
	for _, app := range ryokuapps.All() {
		if app.Package == "" || app.Package == ryokuDesktopPkg {
			continue
		}
		have, _ := repo.PackageVersion(app.Package)
		if have == "" {
			continue
		}
		serves, _ := repo.RepoTransactionVersion(app.Package)
		if serves == "" {
			continue
		}
		_, held := ryokuapps.Held(app.Package)
		c := repo.CompareVersions(updatePackageManager(), have, serves)
		plain := func(v string) string { return strings.TrimPrefix(v, "0:") } // RPM's empty epoch
		apps = append(apps, trackApp{app.Name, app.Package, plain(have), plain(serves), c, held})
	}
	return apps
}

// sayAppsGoingBack names the apps that are newer here than on the track a
// channel move goes to, before the move takes them down.
func sayAppsGoingBack() {
	for _, a := range trackApps() {
		switch {
		case a.compared <= 0:
		case a.held:
			progress.logf(i18n.T("%s is turned off, so it stays at %s; this track has the older %s"), a.name, a.have, a.serves)
		default:
			progress.logf(i18n.T("%s goes back from %s to %s, the version this track has"), a.name, a.have, a.serves)
		}
	}
}

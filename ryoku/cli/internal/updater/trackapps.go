package updater

import (
	"errors"
	"os"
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
	appsLeft = nil
	os.Unsetenv(listErrorEnv) // said right here
	if busy := clearStalePacmanLock(); busy != nil {
		leaveAppsOnOldList(busy.Error())
	} else if err := repoSync(false); err != nil {
		// The way out of a key this system does not know names a file, so it is
		// said in full; the apps stay on the list they have either way.
		if unknownKey(err) {
			progress.logf("%v", err)
		}
		leaveAppsOnOldList(i18n.T("the package list could not be refreshed"))
	} else {
		updateRepoApps()
	}
	upgradeIndependentApps()
}

// updateRepoApps moves one app at a time, so one that fails keeps no other back.
func updateRepoApps() {
	for _, a := range trackApps() {
		switch {
		case a.held || a.laned():
		case a.compared < 0:
			if _, err := runRyokuUpgrade([]string{ryokuTarget(a.pkg)}); err != nil {
				why := i18n.Tf("%s could not be installed", a.serves)
				var said *transactionError
				var busy packagesBusy
				if errors.As(err, &busy) {
					why = busy.Error()
				} else if errors.As(err, &said) {
					why += " (" + strings.Join(append(said.reasons, said.details...), "; ") + ")"
				}
				leaveApp(a, why)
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

// listErrorEnv carries a failed list refresh across the stage2 handoff.
const listErrorEnv = "RYOKU_UPDATE_LIST_ERROR"

func refreshList() error {
	os.Unsetenv(listErrorEnv)
	err := syncDatabases()
	if err != nil {
		os.Setenv(listErrorEnv, err.Error())
	}
	return err
}

// leaveAppsOnOldList names the apps: nothing is taken from an old list.
func leaveAppsOnOldList(why string) {
	for _, a := range trackApps() {
		if !a.held && !a.laned() {
			leaveApp(a, why)
		}
	}
}

// appLeftID marks an app in the list of what still needs a look after a run.
const appLeftID = "ryoku-app"

// appsLeft is what this run could not move.
var appsLeft []runIssue

func leaveApp(a trackApp, why string) {
	issue := runIssue{ID: appLeftID, Name: a.name, Detail: i18n.Tf("stays at %s, %s", a.have, why)}
	appsLeft = append(appsLeft, issue)
	progress.logf("%s: %s", issue.Name, issue.Detail)
}

func (a trackApp) laned() bool {
	return updatePackageManager() == host.Pacman && hasReleaseLane(a.pkg)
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
		_, held := ryokuapps.Held(app.Package)
		c := 0 // no list, or it is not in there
		if serves != "" {
			c = repo.CompareVersions(updatePackageManager(), have, serves)
		}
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

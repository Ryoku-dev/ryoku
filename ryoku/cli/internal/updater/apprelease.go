package updater

import (
	"context"
	"os"
	"time"

	"ryoku-cli/internal/apprelease"
	"ryoku-cli/internal/host"
	"ryoku-cli/internal/ryokuapps"

	i18n "ryoku-i18n"
)

var (
	checkRyotunesRelease = func(ctx context.Context) (apprelease.Status, error) {
		return apprelease.Ryotunes.OnLine(apprelease.CurrentLine()).Check(ctx)
	}
	upgradeRyotunesRelease = func(ctx context.Context) (apprelease.Status, error) {
		return apprelease.Ryotunes.OnLine(apprelease.CurrentLine()).Upgrade(ctx)
	}
	checkRyoportRelease = func(ctx context.Context) (apprelease.Status, error) {
		return apprelease.Ryoport.OnLine(apprelease.CurrentLine()).Check(ctx)
	}
	upgradeRyoportRelease = func(ctx context.Context) (apprelease.Status, error) {
		return apprelease.Ryoport.OnLine(apprelease.CurrentLine()).Upgrade(ctx)
	}
	checkHikariRelease = func(ctx context.Context) (apprelease.Status, error) {
		return apprelease.Hikari.OnLine(apprelease.CurrentLine()).Check(ctx)
	}
	upgradeHikariRelease = func(ctx context.Context) (apprelease.Status, error) {
		return apprelease.Hikari.OnLine(apprelease.CurrentLine()).Upgrade(ctx)
	}
)

type independentReleaseApp struct {
	app     apprelease.App
	check   func(context.Context) (apprelease.Status, error)
	upgrade func(context.Context) (apprelease.Status, error)
}

func independentReleaseApps() [3]independentReleaseApp {
	return [3]independentReleaseApp{
		{apprelease.Ryotunes, checkRyotunesRelease, upgradeRyotunesRelease},
		{apprelease.Ryoport, checkRyoportRelease, upgradeRyoportRelease},
		{apprelease.Hikari, checkHikariRelease, upgradeHikariRelease},
	}
}

// upgradeIndependentApps follows independently published Arch packages between
// repository imports. Native package managers use their normal Ryoku repository.
func upgradeIndependentApps() {
	if os.Getenv(listErrorEnv) != "" {
		leaveAppsOnOldList(i18n.T("the package list could not be refreshed"))
	}
	if updatePackageManager() != host.Pacman {
		return
	}
	for _, lane := range independentReleaseApps() {
		app := lane.app
		if _, held := ryokuapps.Held(app.Name); held || externalRelease(app.Name) {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		st, err := lane.upgrade(ctx)
		cancel()
		if err == nil && st.Installed != "" {
			if _, err := app.OnLine(apprelease.CurrentLine()).Reconcile(false); err != nil {
				progress.logf(i18n.T("Could not retire the old %s launcher: %v"), app.DisplayName, err)
			}
		}
		switch {
		case err != nil && st.Installed != "":
			leaveApp(trackApp{name: app.DisplayName, have: st.Installed}, err.Error())
		case err != nil:
			progress.logf(i18n.T("Could not update %s: %v"), app.DisplayName, err)
		case st.Installed == "":
		case st.Updated:
			progress.logf(i18n.T("%s updated to %s"), app.DisplayName, st.Latest)
		default:
			progress.detailf(i18n.T("%s is current (%s)"), app.DisplayName, st.Installed)
		}
	}
}

func addIndependentAppUpdates(r *statusReport) {
	if updatePackageManager() != host.Pacman {
		return
	}
	for _, lane := range independentReleaseApps() {
		app := lane.app
		if _, held := ryokuapps.Held(app.Name); held || externalRelease(app.Name) {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		st, err := lane.check(ctx)
		cancel()
		if err != nil || !st.Available {
			continue
		}
		r.Updates = append(r.Updates, updateItem{Name: app.Name, Old: st.Installed, New: st.Latest})
		r.Behind++
		r.Available = true
	}
}

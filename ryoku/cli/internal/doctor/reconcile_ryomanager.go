package doctor

import (
	"context"
	"time"

	"ryoku-cli/internal/apprelease"
	"ryoku-cli/internal/host"
	"ryoku-cli/internal/sys"

	i18n "ryoku-i18n"
)

var (
	ryomanagerRepoVersion = func(checkOnly bool) (string, error) {
		if checkOnly {
			return host.Default().RepoAvailableVersion("ryomanager")
		}
		return host.Default().RepoTransactionVersion("ryomanager")
	}
	ryomanagerEnsure = func(ctx context.Context) (apprelease.Status, error) {
		return apprelease.RyoManager.OnLine(apprelease.CurrentLine()).Ensure(ctx)
	}
)

func reconcileRyomanagerRenderer(checkOnly bool) recResult {
	const minimum = apprelease.RyoManagerNativeVersion
	if res, held := heldAppNote("ryomanager", "RyoManager"); held {
		return res
	}
	manager, err := doctorPackageManager()
	if err != nil || manager != host.Pacman && manager != host.DNF && manager != host.XBPS {
		return noteRes(i18n.T("RyoManager package checks are not available on this host"))
	}
	version, installed := reportPackageVersion("ryomanager")
	if installed && !dottedOlder(upstreamVersion(version), minimum) {
		return okRes(i18n.T("RyoManager %s uses the native interface"), version)
	}
	checkout := sys.ResolveRepo() != ""
	if !checkout && !doctorPackageInstalled("ryoku-desktop") {
		return noteRes(i18n.T("Ryoku does not manage RyoManager on this host"))
	}

	// A plain checkout update on Arch skips the package database refresh.
	// Use the verified app release only when that checkout needs it.
	available, err := ryomanagerRepoVersion(checkOnly)
	lagging := dottedOlder(upstreamVersion(available), minimum)
	useRelease := checkout && manager == host.Pacman && (err != nil || lagging)
	if !useRelease && err != nil {
		return warnRes(i18n.T("could not check the RyoManager package in the Ryoku repository: %v"), err).withFix("ryoku update")
	}
	if !useRelease && lagging {
		return warnRes(i18n.T("the Ryoku repository still offers RyoManager %s. The native interface needs %s or newer"), available, minimum).withFix("ryoku update")
	}
	if checkOnly {
		return wouldRes(i18n.T("install RyoManager %s or newer to open the native interface"), minimum).
			withFix("ryoku doctor --only ryomanager-renderer")
	}
	if useRelease {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		if _, err := ryomanagerEnsure(ctx); err != nil {
			return failRes(i18n.T("could not install RyoManager: %v"), err).withFix("ryoku update")
		}
	} else {
		args := []string{"ryomanager"}
		if manager == host.Pacman {
			// --upgrade on pacman would update the whole system.
			args = []string{"ryoku/ryomanager"}
		} else if installed {
			args = []string{"--upgrade", "ryomanager"}
		}
		if doctorPackageInstall(args...) != host.ExitOK {
			return failRes(i18n.T("could not install the native RyoManager package")).withFix("ryoku update")
		}
	}
	return fixedRes(i18n.T("installed native RyoManager. Close any open RyoManager window and reopen it"))
}

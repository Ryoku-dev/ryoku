package doctor

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"ryoku-cli/internal/apprelease"
	"ryoku-cli/internal/host"
	"ryoku-cli/internal/ryokuapps"
	"ryoku-cli/internal/sys"

	i18n "ryoku-i18n"
)

const (
	ryotunesSocketUnit       = "ryotunesd.socket"
	legacyRyoportDesktopFile = apprelease.LegacyDesktopID
)

var (
	ryotunesEnsure = func(ctx context.Context) (apprelease.Status, error) {
		return apprelease.Ryotunes.OnLine(apprelease.CurrentLine()).Ensure(ctx)
	}
	ryoportEnsure = func(ctx context.Context) (apprelease.Status, error) {
		return apprelease.Ryoport.OnLine(apprelease.CurrentLine()).Ensure(ctx)
	}
	appPackageOwner = func(path string) (string, error) {
		return host.Default().PackageOwner(path)
	}
	ryoportCheckout = func() bool {
		return apprelease.RyoportCheckout()
	}
	ryoportCheckoutVersion = apprelease.CheckoutRyoportVersion
	reconcileAccount       = apprelease.App.Reconcile
)

type appReconcileSpec struct {
	app        apprelease.App
	ensure     func(context.Context) (apprelease.Status, error)
	socketUnit string
}

func reconcileRyotunes(checkOnly bool) recResult {

	return reconcileIndependentApp(appReconcileSpec{
		app: apprelease.Ryotunes.OnLine(apprelease.CurrentLine()), ensure: ryotunesEnsure, socketUnit: ryotunesSocketUnit,
	}, checkOnly)
}

func reconcileRyoport(checkOnly bool) recResult {
	return reconcileIndependentApp(appReconcileSpec{
		app: apprelease.Ryoport.OnLine(apprelease.CurrentLine()), ensure: ryoportEnsure,
	}, checkOnly)
}

func hidLegacyRyoport() bool {
	path := filepath.Join(sys.Xdg("XDG_DATA_HOME", ".local/share"), "applications", legacyRyoportDesktopFile)
	data, err := os.ReadFile(path)
	return err == nil && ryoportDesktopOptedOut(data)
}

func ryoportDesktopOptedOut(data []byte) bool {
	scanner := bufio.NewScanner(bytes.NewReader(data))
	inDesktopEntry := false
	hidden, noDisplay := false, false
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			inDesktopEntry = line == "[Desktop Entry]"
			continue
		}
		if !inDesktopEntry || line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		switch strings.TrimSpace(key) {
		case "Hidden":
			hidden = strings.TrimSpace(value) == "true"
		case "NoDisplay":
			noDisplay = strings.TrimSpace(value) == "true"
		}
	}
	if scanner.Err() != nil {
		return false
	}
	return hidden || noDisplay
}

func reconcileIndependentApp(spec appReconcileSpec, checkOnly bool) recResult {
	if res, held := heldAppNote(spec.app.Name, spec.app.DisplayName); held {
		return res
	}
	manager, err := doctorPackageManager()
	if err != nil || manager != host.Pacman && manager != host.XBPS && manager != host.DNF {
		return noteRes(i18n.T("%s package checks are not available on this host"), spec.app.DisplayName)
	}

	var problems, fixes []string

	packaged := doctorPackageInstalled(spec.app.Name)
	installed := packaged
	checkout := spec.app.Name == apprelease.Ryoport.Name && manager == host.Pacman && ryoportCheckout()
	local := !packaged && checkout && ryoportCheckoutVersion() != ""
	installed = installed || local
	if !checkOnly && installed {
		recordProvisioned(spec.app.Name)
	}
	// An existing hidden entry is a user choice. Record it once, leaving the
	// override in place even when its contents differ from the installer template.
	port := spec.app.Name == apprelease.Ryoport.Name
	optedOut := port && !installed && hidLegacyRyoport()
	recorded := provisioned()[spec.app.Name]
	legacyRemoved := optedOut && !recorded
	maskMissing := port && !installed && checkout && recorded && !optedOut && heldByLegacyOwner(spec.app)
	if legacyRemoved || maskMissing {
		problems = append(problems, i18n.T("the old Ryoport launcher opt-out needs recording"))
		fixes = append(fixes, "ryoku doctor")
	}
	stale := false
	if packaged {
		stale, err = reconcileAccount(spec.app, true)
		if err != nil {
			return failRes(i18n.T("could not check %s launchers: %v"), spec.app.Name, err)
		}
		if stale {
			problems = append(problems, i18n.Tf("an older %s launcher still shadows the package", spec.app.Name))
			fixes = append(fixes, "ryoku doctor")
		}
	}

	installFix := doctorInstallAdvice(spec.app.Name)
	if manager == host.Pacman {
		installFix = "ryoku update"
	}
	managedDesktop := sys.ResolveRepo() != "" || doctorPackageInstalled("ryoku-desktop")
	removed := recorded && !installed || optedOut
	held := !installed && heldByLegacyOwner(spec.app) && !checkout
	missing := managedDesktop && !installed && !removed && !held
	if missing {
		problems = append(problems, i18n.Tf("the %s package is not installed", spec.app.Name))
		fixes = append(fixes, installFix)
	}
	socketMissing := installed && spec.socketUnit != "" && manager != host.XBPS && !userSocketEnabled(spec.socketUnit)
	if socketMissing {
		problems = append(problems, i18n.Tf("the %s socket is not enabled for session activation", spec.socketUnit))
		fixes = append(fixes, "systemctl --user enable --now "+spec.socketUnit)
	}

	if len(problems) == 0 {
		if held {
			return heldNote(spec.app)
		}
		if checkout && removed {
			return okRes(i18n.T("Ryoport was removed by the user"))
		}
		if local {
			return okRes(i18n.T("Ryoport is the verified checkout release"))
		}
		if sys.Exists(spec.app.Binary) {
			if owner, err := appPackageOwner(spec.app.Binary); err != nil || owner != spec.app.Name {
				return warnRes(i18n.T("%s is not owned by the %s package"), spec.app.Binary, spec.app.Name).
					withFix(reinstallAppAdvice(manager, spec.app))
			}
		}
		if manager == host.Pacman {
			if note, ok := appUpdateNote(spec.app); ok {
				return note
			}
		}
		return okRes(i18n.T("%s is the packaged app"), spec.app.Name)
	}
	if checkOnly {
		return wouldRes("%s", strings.Join(problems, "; ")).withFix(strings.Join(fixes, " && "))
	}
	if legacyRemoved {
		recordProvisioned(spec.app.Name)
	}
	if maskMissing {
		if err := apprelease.HideLegacyRyoport(); err != nil {
			return failRes(i18n.T("could not hide the old Ryoport launcher: %v"), err)
		}
	}
	if missing {
		if manager == host.Pacman {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			_, err = spec.ensure(ctx)
			cancel()
		} else {
			err = sys.Sudo("ryoku-host", "pkg", "install", spec.app.Name)
		}
		var heldErr *apprelease.HeldError
		if errors.As(err, &heldErr) {
			return heldNote(spec.app)
		}
		if err != nil {
			return failRes(i18n.T("could not install %s: %v"), spec.app.Name, err).withFix(installFix)
		}
		recordProvisioned(spec.app.Name)
	}
	if stale || missing && doctorPackageInstalled(spec.app.Name) {
		if _, err := reconcileAccount(spec.app, false); err != nil {
			return failRes(i18n.T("could not retire the old %s launcher: %v"), spec.app.Name, err)
		}
	}
	if socketMissing {
		_ = exec.Command("systemctl", "--user", "daemon-reload").Run()
		if err := exec.Command("systemctl", "--user", "enable", "--now", spec.socketUnit).Run(); err != nil {
			return failRes(i18n.T("could not enable %s: %v"), spec.socketUnit, err).
				withFix("systemctl --user enable --now " + spec.socketUnit)
		}
	}
	return fixedRes(i18n.T("%s opens the packaged app (%s)"), spec.app.Name, strings.Join(problems, "; "))
}

// heldAppNote is the plain OK a reconciler reports for a Ryoku app the person
// turned off or removed in Settings: nothing is installed, updated or enabled.
func heldAppNote(pkg, name string) (recResult, bool) {
	switch choice, held := ryokuapps.Held(pkg); {
	case !held:
		return recResult{}, false
	case choice == ryokuapps.Off:
		return okRes(i18n.T("%s is turned off in Settings > Ryoku apps"), name), true
	default:
		return okRes(i18n.T("%s was removed in Settings > Ryoku apps; Ryoku does not put it back"), name), true
	}
}

// heldByLegacyOwner reports an app whose binary still belongs to the older
// package that shipped it, the v1 ryoku-desktop on a box running a newer checkout.
func heldByLegacyOwner(app apprelease.App) bool {
	if app.LegacyOwner == "" {
		return false
	}
	owner, err := appPackageOwner(app.Binary)
	return err == nil && owner == app.LegacyOwner
}

func heldNote(app apprelease.App) recResult {
	return noteRes(i18n.T("%s still comes from the %s package here; the %s package installs once %s stops shipping %s"),
		app.DisplayName, app.LegacyOwner, app.Name, app.LegacyOwner, app.Binary)
}

func reinstallAppAdvice(manager host.PackageManager, app apprelease.App) string {
	switch manager {
	case host.Pacman:
		return "sudo pacman -S --overwrite " + app.Binary + " " + app.Name
	case host.DNF:
		return "sudo dnf reinstall -y " + app.Name
	case host.XBPS:
		return "sudo xbps-install -fy " + app.Name
	default:
		return doctorInstallAdvice(app.Name)
	}
}

func appUpdateNote(app apprelease.App) (recResult, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	st, err := app.Check(ctx)
	if err != nil {
		return noteRes(i18n.T("could not check %s releases: %v"), app.DisplayName, err), true
	}
	if !st.Available {
		return recResult{}, false
	}
	return noteRes(i18n.T("a newer %s (%s) is available; `ryoku update` installs it"), app.DisplayName, st.Latest).
		withFix("ryoku update"), true
}

func userSocketEnabled(unit string) bool {
	out, _ := exec.Command("systemctl", "--user", "is-enabled", unit).Output()
	return strings.TrimSpace(string(out)) == "enabled"
}

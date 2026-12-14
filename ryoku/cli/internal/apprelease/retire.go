package apprelease

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"ryoku-cli/internal/host"
	"ryoku-cli/internal/sys"
)

type packageSource interface {
	PackageManager() (host.PackageManager, error)
	PackageOwner(string) (string, error)
	PackageVersion(string) (string, error)
}

// Reconcile retires only recognized files after a verified package takeover.
// It runs as the account, never as a package helper, and never installs an app.
func (app App) Reconcile(checkOnly bool) (bool, error) {
	if os.Geteuid() == 0 {
		return false, nil
	}
	return app.reconcile(checkOnly, host.Default(), "/")
}

func (app App) reconcile(checkOnly bool, packages packageSource, root string) (bool, error) {
	if err := app.validate(); err != nil {
		return false, err
	}
	data := sys.Xdg("XDG_DATA_HOME", ".local/share")
	dirs := []string{data}
	if local := filepath.Join(sys.Home(), ".local/share"); local != data {
		dirs = append(dirs, local)
	}
	var files []string
	var checkout bool
	var launcher string
	switch app.Name {
	case Ryotunes.Name:
		launcher = "ryotunes.desktop"
		files = legacyTunes(dirs)
	case Ryoport.Name:
		launcher = CheckoutDesktopID
		files = legacyPort(dirs)
		checkout = CheckoutRyoportVersion() != ""
	default:
		return false, fmt.Errorf("unsupported app: %s", app.Name)
	}
	if len(files) == 0 && !checkout {
		return false, nil
	}
	binary := filepath.Join(root, app.Binary)
	desktop := filepath.Join(root, "usr/share/applications", launcher)
	for _, path := range []string{binary, desktop} {
		st, err := os.Lstat(path)
		if err != nil || !st.Mode().IsRegular() || st.Size() == 0 || path == binary && st.Mode().Perm()&0o111 == 0 {
			return false, nil
		}
		if owner, err := packages.PackageOwner(path); err != nil || owner != app.Name {
			return false, nil
		}
	}
	manager, err := packages.PackageManager()
	if err != nil {
		return false, nil
	}
	version, err := packages.PackageVersion(app.Name)
	if err != nil || !app.matchesVersion(manager, version) {
		return false, nil
	}
	if checkOnly {
		return true, nil
	}
	for _, path := range files {
		// Adjacent backups stay on the same filesystem and cannot appear as a
		// second desktop entry. Never overwrite a backup from an earlier run.
		if err := retireFile(path, path+".before-ryoku-package"); err != nil {
			return false, err
		}
	}
	if checkout {
		return true, cleanCheckout(sys.Home(), data, false)
	}
	return true, nil
}

func (app App) matchesVersion(manager host.PackageManager, version string) bool {
	sep := "-"
	switch manager {
	case host.XBPS:
		sep = "_"
	case host.Pacman, host.DNF:
		if app.Epoch != "" {
			var ok bool
			version, ok = strings.CutPrefix(version, app.Epoch+":")
			if !ok {
				return false
			}
		}
	default:
		return false
	}
	pkgver, release, ok := strings.Cut(version, sep)
	if manager == host.DNF {
		release, _, _ = strings.Cut(release, ".")
	}
	// A v1 package is not a takeover of an unstable account's own v2 build.
	if app.Prerelease() && strings.HasPrefix(pkgver, "1.") {
		return false
	}
	return ok && validTag(app, "v"+pkgver) && pkgRelRe.MatchString(release)
}
func retireFile(path, base string) error {
	saved := base
	for n := 1; ; n++ {
		err := os.Link(path, saved)
		if err == nil {
			return os.Remove(path)
		}
		if !errors.Is(err, os.ErrExist) || n > 100 {
			return err
		}
		saved = fmt.Sprintf("%s.%d", base, n)
	}
}

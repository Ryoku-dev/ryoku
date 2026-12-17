package apprelease

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"ryoku-cli/internal/host"
	"ryoku-cli/internal/sys"
)

var checkoutCommands = []string{"ryoport", "ryossh", "ryovm", "ryovm-fetch", "ryovm-mon"}

const checkoutDesktop = "[Desktop Entry]\nType=Application\nName=Ryoport\nGenericName=Fleet Dashboard\nExec=ryoport\nIcon=dev.ryoku.ryoport\nTerminal=false\nCategories=System;\nX-Ryoku-Checkout-Release=true\n"

// RyoportCheckout restricts per-user releases to testing source checkouts.
// A privileged helper never writes release files in a user's home.
func RyoportCheckout() bool {
	return os.Geteuid() != 0 && Ryoport.OnLine(CurrentLine()).Prerelease() && sys.ResolveRepo() != ""
}

const checkoutIcon = "icons/hicolor/scalable/apps/dev.ryoku.ryoport.svg"
const visibleDesktop = checkoutDesktop + "StartupWMClass=dev.ryoku.ryoport\n"
const CheckoutDesktopID = "dev.ryoku.ryoport.desktop"
const LegacyDesktopID = "ryovm.desktop"
const legacyMask = "[Desktop Entry]\nType=Application\nName=Ryoport\nExec=ryoport\nHidden=true\nX-Ryoku-Checkout-Release=true\n"

// CheckoutLauncher returns the launcher ID of an existing older deployment.
func CheckoutLauncher() string {
	if _, err := os.Stat(filepath.Join(sys.Xdg("XDG_DATA_HOME", ".local/share"), "applications", CheckoutDesktopID)); os.IsNotExist(err) && CheckoutRyoportVersion() != "" {
		return LegacyDesktopID
	}
	return CheckoutDesktopID
}

// CheckoutDir is where the per-user Ryoport release lives.
func CheckoutDir() string { return checkoutDir(sys.Home()) }

func checkoutDir(home string) string {
	return filepath.Join(home, ".local/share/ryoku/ryoport-release")
}

func CheckoutRyoportVersion() string {
	return checkoutRyoportVersion(sys.Home())
}

func checkoutRyoportVersion(home string) string {
	dir := checkoutDir(home)
	link, err := os.Readlink(filepath.Join(home, ".local/bin/ryoport"))
	if err != nil || link != filepath.Join(dir, "ryoport") {
		return ""
	}
	info, err := os.Lstat(link)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&0o111 == 0 {
		return ""
	}
	return checkoutReceipt(dir)
}

func checkoutReceipt(dir string) string {
	path := filepath.Join(dir, "version")
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 64 {
		return ""
	}
	body, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	version := strings.TrimSpace(string(body))
	if !Ryoport.matchesVersion(host.Pacman, version) {
		return ""
	}
	return version
}

func installCheckoutRyoport(ctx context.Context, home, archive, version string, explicit bool) error {
	dir := checkoutDir(home)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	binary := filepath.Join(dir, "ryoport")
	icon := filepath.Join(dir, "ryoport.svg")
	receipt := filepath.Join(dir, "version")
	for _, path := range []string{binary, icon, receipt} {
		if info, err := os.Lstat(path); err == nil {
			if !info.Mode().IsRegular() || checkoutReceipt(dir) == "" {
				return fmt.Errorf("unrecognized checkout file: %s", path)
			}
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	program, err := extractCheckoutFile(ctx, dir, archive, "usr/bin/ryoport", 0755)
	if err != nil {
		return err
	}
	defer os.Remove(program)
	image, err := extractCheckoutFile(ctx, dir, archive, "usr/share/"+checkoutIcon, 0644)
	if err != nil {
		return err
	}
	defer os.Remove(image)
	data := sys.Xdg("XDG_DATA_HOME", ".local/share")
	entries := checkoutEntries(home, data)
	previous := legacyPort([]string{data})
	if entry := (checkoutEntry{path: filepath.Join(data, "applications", LegacyDesktopID), body: checkoutDesktop}); entry.owned() {
		previous = append(previous, entry.path)
	}
	pending, err := os.CreateTemp(dir, ".version-")
	if err != nil {
		return err
	}
	defer os.Remove(pending.Name())
	_, err = pending.WriteString(version + "\n")
	if err = errors.Join(err, pending.Close()); err != nil {
		return err
	}
	// Stage the commands and launchers before replacing the working binary.
	// A failed write restores anything already moved out of the way.
	var added []checkoutEntry
	committed := false
	defer func() {
		if !committed {
			for i := len(added) - 1; i >= 0; i-- {
				_ = added[i].remove(true)
			}
		}
	}()
	for _, entry := range entries {
		if entry.owned() {
			continue
		}
		// Automatic upgrades leave user replacements alone. An explicit
		// install may put them aside, restoring them on an explicit removal.
		if !explicit && !slices.Contains(previous, entry.path) {
			if _, err := os.Lstat(entry.path); err == nil {
				if filepath.Base(entry.path) == "ryoport" {
					return fmt.Errorf("a user command already exists at %s", entry.path)
				}
				continue
			}
		}
		if err := entry.put(); err != nil {
			return err
		}
		added = append(added, entry)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.Rename(image, icon); err != nil {
		return err
	}
	if err := os.Rename(program, binary); err != nil {
		return err
	}
	if err := os.Rename(pending.Name(), receipt); err != nil {
		return err
	}
	committed = true
	// Suppress the old generated launcher on uninstall. It is recoverable in
	// the adjacent backup, but is no longer an active account override.
	for _, entry := range added {
		if slices.Contains(previous, entry.path) {
			old := entry.original()
			saved := entry.path + ".before-ryoku-package"
			if err := retireFile(old, saved); err != nil {
				return err
			}
		}
	}
	return nil
}

func extractCheckoutFile(ctx context.Context, dir, archive, member string, mode os.FileMode) (string, error) {
	file, err := os.CreateTemp(dir, ".ryoport-")
	if err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, "bsdtar", "-xOf", archive, member)
	cmd.Stdout = file
	if err = cmd.Run(); err == nil {
		if st, statErr := file.Stat(); statErr != nil {
			err = statErr
		} else if st.Size() == 0 {
			err = errors.New("empty archive member")
		} else {
			err = file.Chmod(mode)
		}
	}
	if err = errors.Join(err, file.Close()); err != nil {
		_ = os.Remove(file.Name())
		return "", fmt.Errorf("extract %s: %w", member, err)
	}
	return file.Name(), nil
}

// Use the canonical launcher ID for search. The v1 desktop still owns the
// system copy of ryovm.desktop, so it needs a user-level mask during the move.
type checkoutEntry struct {
	path, target, body string
}

func checkoutEntries(home, data string) []checkoutEntry {
	var entries []checkoutEntry
	for _, name := range checkoutCommands {
		entries = append(entries, checkoutEntry{path: filepath.Join(home, ".local/bin", name), target: filepath.Join(checkoutDir(home), "ryoport")})
	}
	return append(entries,
		checkoutEntry{path: filepath.Join(data, checkoutIcon), target: filepath.Join(checkoutDir(home), "ryoport.svg")},
		checkoutEntry{path: filepath.Join(data, "applications", CheckoutDesktopID), body: visibleDesktop},
		checkoutEntry{path: filepath.Join(data, "applications", LegacyDesktopID), body: legacyMask})
}

func (entry checkoutEntry) owned() bool {
	if entry.target != "" {
		link, err := os.Readlink(entry.path)
		return err == nil && link == entry.target
	}
	info, err := os.Lstat(entry.path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 4096 {
		return false
	}
	body, err := os.ReadFile(entry.path)
	return err == nil && string(body) == entry.body
}

func (entry checkoutEntry) original() string { return entry.path + ".before-ryoku-ryoport" }

func (entry checkoutEntry) put() error {
	if err := os.MkdirAll(filepath.Dir(entry.path), 0o755); err != nil {
		return err
	}
	if _, err := os.Lstat(entry.original()); !os.IsNotExist(err) {
		return fmt.Errorf("refusing to overwrite a saved file: %s", entry.original())
	}
	saved := false
	if info, err := os.Lstat(entry.path); err == nil {
		if !info.Mode().IsRegular() && info.Mode()&os.ModeSymlink == 0 {
			return fmt.Errorf("unexpected file type: %s", entry.path)
		}
		if err := os.Rename(entry.path, entry.original()); err != nil {
			return err
		}
		saved = true
	} else if !os.IsNotExist(err) {
		return err
	}
	var err error
	if entry.target != "" {
		err = os.Symlink(entry.target, entry.path)
	} else {
		var f *os.File
		if f, err = os.OpenFile(entry.path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644); err == nil {
			_, err = f.WriteString(entry.body)
			err = errors.Join(err, f.Close())
			if err != nil {
				_ = os.Remove(entry.path)
			}
		}
	}
	if err != nil && saved {
		if _, statErr := os.Lstat(entry.path); os.IsNotExist(statErr) {
			err = errors.Join(err, os.Rename(entry.original(), entry.path))
		}
	}
	return err
}

func (entry checkoutEntry) remove(restore bool) error {
	if !entry.owned() {
		return nil
	}
	if err := os.Remove(entry.path); err != nil {
		return err
	}
	if !restore {
		return nil
	}
	if err := os.Rename(entry.original(), entry.path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func RemoveCheckoutRyoport() error {
	return removeCheckoutRyoport(sys.Home(), sys.Xdg("XDG_DATA_HOME", ".local/share"))
}

// UninstallCheckoutRyoport keeps the old system launcher hidden. Doctor
// recognizes this opt-out and will not reinstall an app the user removed.
func UninstallCheckoutRyoport() error {
	if err := RemoveCheckoutRyoport(); err != nil {
		return err
	}
	return HideLegacyRyoport()
}

func HideLegacyRyoport() error {
	path := filepath.Join(sys.Xdg("XDG_DATA_HOME", ".local/share"), "applications", LegacyDesktopID)
	if _, err := os.Lstat(path); err == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = f.WriteString("[Desktop Entry]\nType=Application\nName=Ryoport\nHidden=true\n")
	return errors.Join(err, f.Close())
}

func removeCheckoutRyoport(home, data string) error { return cleanCheckout(home, data, true) }
func cleanCheckout(home, data string, restore bool) error {
	for _, entry := range checkoutEntries(home, data) {
		// Only the former deployment used the visible ryovm.desktop.
		if filepath.Base(entry.path) == LegacyDesktopID && !entry.owned() {
			entry.body = checkoutDesktop
		}
		if err := entry.remove(restore); err != nil {
			return err
		}
	}
	dir := checkoutDir(home)
	for _, name := range []string{"version", "ryoport", "ryoport.svg"} {
		if err := os.Remove(filepath.Join(dir, name)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	if entries, err := os.ReadDir(dir); err == nil && len(entries) == 0 {
		return os.Remove(dir)
	}
	return nil
}

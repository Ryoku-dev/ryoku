package doctor

import (
	"bytes"
	"crypto/sha256"
	"debug/buildinfo"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"ryoku-cli/internal/sys"
	i18n "ryoku-i18n"
)

// Older Hyperion deploys copied five binaries into ~/.local/bin. In particular,
// "ryoni" is also a current launcher, so the name alone proves nothing.
func oniRegular(path string) bool {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Getuid()) {
		return false
	}
	real, err := filepath.EvalSymlinks(path)
	return err == nil && real == path
}

func oniProgram(path, main string) bool {
	if !oniRegular(path) {
		return false
	}
	info, err := buildinfo.ReadFile(path)
	return err == nil && info.Path == main
}

func oniDigest(data []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func oniRead(path string) ([]byte, error) {
	if !oniRegular(path) {
		return nil, fmt.Errorf("cannot verify %s", path)
	}
	if info, err := os.Lstat(path); err != nil || info.Size() > 16<<20 {
		return nil, fmt.Errorf("unexpected size for %s", path)
	}
	return os.ReadFile(path)
}

func oniFiles() []string {
	bin := filepath.Join(sys.Home(), ".local/bin")
	data := sys.Xdg("XDG_DATA_HOME", ".local/share")
	var paths []string
	for name, main := range map[string]string{
		"onid":      "ryoku/oni/cmd/onid",
		"ryoni":     "ryoku/oni/cmd/ryoni",
		"ryoni-app": "ryoku/oni/app/cmd/ryoni-app",
	} {
		path := filepath.Join(bin, name)
		if oniProgram(path, main) {
			paths = append(paths, path)
		}
	}
	for name, usage := range map[string]string{
		"onid-pointer":  "usage: onid-pointer move X Y W H | click X Y W H",
		"onid-keyboard": "usage: onid-keyboard type [-] | key <keysym>",
	} {
		path := filepath.Join(bin, name)
		b, err := oniRead(path)
		if err == nil && bytes.HasPrefix(b, []byte("\x7fELF")) && bytes.Contains(b, []byte(usage)) {
			paths = append(paths, path)
		}
	}
	// Both the original Oni entry and the renamed Ryoni entry used this ID.
	desktop := filepath.Join(data, "applications/dev.ryoku.oni.desktop")
	if b, err := oniRead(desktop); err == nil {
		switch oniDigest(b) {
		case "fa61ecd22e5cb19cdb448834e833c16484a3a0ee7bd55704e832e67bd6e206e0",
			"21ede1d11501d74028a2c3dbbe51e5465f8b58a462eb312b338c85fa93aa6782":
			paths = append(paths, desktop)
		}
	}
	icon := filepath.Join(data, "icons/hicolor/scalable/apps/dev.ryoku.oni.svg")
	if b, err := oniRead(icon); err == nil && oniDigest(b) == "c256188ee1b2744eece0f035a24cba8d1d0c300e2d3a660c683f05d730d6720e" {
		paths = append(paths, icon)
	}
	return paths
}

func reconcileRetiredOni(checkOnly bool) recResult {
	// The standalone installer owns its services and must see its complete
	// inventory before the checkout cleanup can touch any overlapping paths.
	installed, err := retireOniInstall(checkOnly)
	if err != nil {
		return warnRes(i18n.T("Legacy Ryoni installation needs review: %v"), err).
			withFix(i18n.T("Close the old Ryoni app and check its install receipt before retrying ryoku doctor."))
	}
	files := oniFiles()
	edits, review := oniClientEdits()
	if len(files)+len(edits) == 0 && !installed {
		if review != "" {
			return oniReview(review)
		}
		return okRes(i18n.T("No legacy Oni installation found"))
	}
	if checkOnly {
		return wouldRes(i18n.T("Found an earlier Oni or Ryoni installation")).
			withFix(i18n.T("ryoku doctor retires verified legacy files and restores unchanged client settings. Chats and the current Ryoni app stay in place."))
	}
	if len(files)+len(edits) > 0 {
		base := filepath.Join(sys.Xdg("XDG_DATA_HOME", ".local/share"), "ryoku/retired")
		if err := os.MkdirAll(base, 0700); err != nil {
			return failRes(i18n.T("Could not create the Oni archive: %v"), err)
		}
		if real, err := filepath.EvalSymlinks(base); err != nil || real != base {
			return warnRes(i18n.T("Check the Oni archive location before retrying: %s"), base)
		}
		dir, err := os.MkdirTemp(base, "oni-")
		if err != nil {
			return failRes(i18n.T("Could not create the Oni archive: %v"), err)
		}
		for _, edit := range edits {
			if err := edit.restore(dir); err != nil {
				return failRes(i18n.T("Could not restore Oni client settings: %v"), err)
			}
		}
		for _, path := range files {
			if err := moveRetired(path, filepath.Join(dir, filepath.Base(path))); err != nil {
				return failRes(i18n.T("Could not archive a legacy Oni file: %v"), err)
			}
		}
		if review != "" {
			return oniReview(review)
		}
		return fixedRes(i18n.T("Retired legacy Oni and Ryoni files to %s. User data was kept."), dir)
	}
	return fixedRes(i18n.T("Removed the old Oni-based Ryoni installation. User data was kept."))
}

func oniReview(path string) recResult {
	return warnRes(i18n.T("Kept changed or unverifiable Oni client settings at %s"), path).
		withFix(i18n.T("Review the old Oni provider or hook alongside its receipt and backup before removing it."))
}

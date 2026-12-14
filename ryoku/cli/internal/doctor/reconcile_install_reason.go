package doctor

import (
	"slices"
	"strings"

	"ryoku-cli/internal/sys"

	i18n "ryoku-i18n"
)

// ---- reconciler: the desktop's parts are dependencies -----------------------
//
// An installer or a hand-typed pacman -S records a part of the desktop as chosen
// by the user, so it stays behind when the desktop is removed. Only Ryoku's own
// packages that a desktop package requires change. The desktop packages keep
// their reason: ryoku-host marks the chosen window manager explicit on purpose.

const desktopPackage = "ryoku-desktop"

// mismarkedParts reads `pacman -Qi` blocks of explicitly installed packages.
func mismarkedParts(info, ryoku string) []string {
	ours := strings.Fields(ryoku)
	var out []string
	name := ""
	for _, line := range strings.Split(info, "\n") {
		key, value, _ := strings.Cut(line, ":")
		switch strings.TrimSpace(key) {
		case "Name":
			name = strings.TrimSpace(value)
		case "Required By":
			wanted := slices.ContainsFunc(strings.Fields(value), func(by string) bool {
				return strings.HasPrefix(by, desktopPackage)
			})
			if wanted && slices.Contains(ours, name) && !strings.HasPrefix(name, desktopPackage) {
				out = append(out, name)
			}
		}
	}
	return out
}

func reconcileInstallReason(checkOnly bool) recResult {
	if result, ok := pacmanHost(i18n.T("package install reasons")); !ok {
		return result
	}
	ryoku, err := sys.RunOut("pacman", "-Slq", "ryoku")
	if err != nil {
		return okRes(i18n.T("the Ryoku repository is not set up here"))
	}
	info, err := sys.RunOut("env", "LC_ALL=C", "pacman", "-Qei")
	if err != nil {
		return noteRes(i18n.T("could not read install reasons: %v"), err)
	}
	parts := mismarkedParts(info, ryoku)
	if len(parts) == 0 {
		return okRes(i18n.T("the desktop's parts are recorded as dependencies"))
	}
	names := strings.Join(parts, ", ")
	if checkOnly {
		return wouldRes(i18n.T("recorded as chosen by you, though the desktop brought them: %s"), names)
	}
	if err := sys.Run("sudo", append([]string{"pacman", "-D", "--asdeps"}, parts...)...); err != nil {
		return warnRes(i18n.T("could not change the install reason of %s: %v"), names, err)
	}
	return fixedRes(i18n.T("recorded as dependencies of the desktop: %s"), names)
}

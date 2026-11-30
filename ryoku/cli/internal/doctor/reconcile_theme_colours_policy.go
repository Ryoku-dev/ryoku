package doctor

import (
	"encoding/json"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"

	"ryoku-cli/internal/sys"

	i18n "ryoku-i18n"
)

// The colour family has one user choice: theme.policy in Ryogami. shell.json's
// theme.colours is a one-way mirror for file readers, so the mirror follows the
// policy and never writes back. Repairing it cannot change anyone's colours.

func reconcileThemeColoursPolicy(checkOnly bool) recResult {
	marker := filepath.Join(sys.StateDir(), "migrations", "colour-policy-family")
	if !sys.Exists(marker) {
		return okRes(i18n.T("waiting for Ryogami to finish the colour migration"))
	}
	path := filepath.Join(sys.ConfigHome(), "ryoku", "shell.json")
	raw, err := readOptional(path)
	if err != nil {
		return failRes(i18n.T("could not read %s: %v"), path, err)
	}
	if raw == nil {
		return okRes(i18n.T("no shell settings yet"))
	}
	var shell struct {
		Theme struct {
			Colours string `json:"colours"`
		} `json:"theme"`
	}
	if err := json.Unmarshal(raw, &shell); err != nil {
		return warnRes(i18n.T("%s does not parse (%v); the shell falls back to defaults"), path, err)
	}

	out, err := exec.Command("ryogami", "settings", "get", "theme.policy").Output()
	if errors.Is(err, exec.ErrNotFound) {
		return okRes(i18n.T("Ryogami is not installed yet"))
	}
	if err != nil {
		return warnRes(i18n.T("could not ask Ryogami for the colour policy: %v"), err)
	}
	policy := strings.Trim(strings.TrimSpace(string(out)), `"`)
	var want string
	switch policy {
	case "wallpaper", "fixed":
		want = "wallpaper"
	case "ryoku", "off":
		want = "ryoku"
	default:
		return warnRes(i18n.T("unknown colour policy: %s"), policy)
	}
	if shell.Theme.Colours == want {
		return okRes(i18n.T("the colour settings agree"))
	}
	if checkOnly {
		return wouldRes(i18n.T("the colour settings disagree")).
			withFix(i18n.T("ryoku doctor mirrors the colour policy into shell.json"))
	}
	if err := exec.Command("ryoku-shell", "colours", want).Run(); err != nil {
		return warnRes(i18n.T("could not mirror the colour policy: %v"), err)
	}
	return fixedRes(i18n.T("the colour settings now agree"))
}

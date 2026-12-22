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

const colourPolicyMigration = "colour-policy-family"

func colourPolicyMarker() string {
	return filepath.Join(sys.StateDir(), "migrations", colourPolicyMigration)
}

func readShellColours(path string) (colours string, res *recResult) {
	raw, err := readOptional(path)
	if err != nil {
		r := failRes(i18n.T("could not read %s: %v"), path, err)
		return "", &r
	}
	if raw == nil {
		r := okRes(i18n.T("no shell settings yet"))
		return "", &r
	}
	var shell struct {
		Theme struct {
			Colours string `json:"colours"`
		} `json:"theme"`
	}
	if err := json.Unmarshal(raw, &shell); err != nil {
		r := warnRes(i18n.T("%s does not parse (%v); the shell falls back to defaults"), path, err)
		return "", &r
	}
	return shell.Theme.Colours, nil
}

func expectedShellColours() (want string, res *recResult) {
	out, err := exec.Command("ryogami", "settings", "get", "theme.policy").Output()
	if errors.Is(err, exec.ErrNotFound) {
		r := okRes(i18n.T("Ryogami is not installed yet"))
		return "", &r
	}
	if err != nil {
		r := warnRes(i18n.T("could not ask Ryogami for the colour policy: %v"), err)
		return "", &r
	}
	policy := strings.Trim(strings.TrimSpace(string(out)), `"`)
	switch policy {
	case "wallpaper", "fixed":
		return "wallpaper", nil
	case "ryoku", "off":
		return "ryoku", nil
	default:
		r := warnRes(i18n.T("unknown colour policy: %s"), policy)
		return "", &r
	}
}

func reconcileThemeColoursPolicy(checkOnly bool) recResult {
	if !sys.Exists(colourPolicyMarker()) {
		return okRes(i18n.T("waiting for Ryogami to finish the colour migration"))
	}
	current, early := readShellColours(filepath.Join(sys.ConfigHome(), "ryoku", "shell.json"))
	if early != nil {
		return *early
	}
	if current == "" {
		current = "wallpaper"
	}
	want, early := expectedShellColours()
	if early != nil {
		return *early
	}
	if current == want {
		return okRes(i18n.T("the colour settings agree"))
	}
	if checkOnly {
		return wouldRes(i18n.T("the colour settings disagree")).
			withFix(i18n.T("ryoku doctor asks Ryogami to reconcile the colour policy into shell.json"))
	}
	if err := exec.Command("ryogami", "settings", "sync-colours").Run(); err != nil {
		return warnRes(i18n.T("could not mirror the colour policy: %v"), err)
	}
	return fixedRes(i18n.T("the colour settings now agree"))
}

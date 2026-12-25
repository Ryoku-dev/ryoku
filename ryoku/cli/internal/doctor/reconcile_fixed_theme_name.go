package doctor

import (
	"encoding/json"
	"os/exec"
	"path/filepath"

	"ryoku-cli/internal/sys"

	i18n "ryoku-i18n"
)

// A fixed palette only works when its name is one the shell can apply. The
// wallpaper picker once wrote its own preset ids, such as "ayu-mirage", while
// `ryoku-shell theme` accepts catalog names such as "Nord Dark". A stored id
// from that older picker silently applies no palette at all. Report it, but
// never rewrite the value: choosing a different palette would force a colour
// on someone just by running doctor.

func reconcileFixedThemeName(checkOnly bool) recResult {
	path := filepath.Join(sys.ConfigHome(), "ryoku", "ryogami.json")
	raw, err := readOptional(path)
	if err != nil {
		return failRes(i18n.T("could not read %s: %v"), path, err)
	}
	if raw == nil {
		return okRes(i18n.T("no Ryogami settings yet"))
	}
	var cfg struct {
		Theme struct {
			StaticTheme string `json:"staticTheme"`
		} `json:"theme"`
	}
	if parseErr := json.Unmarshal(raw, &cfg); parseErr != nil {
		return warnRes(i18n.T("%s does not parse (%v); Ryogami falls back to defaults"), path, parseErr)
	}
	name := cfg.Theme.StaticTheme
	if name == "" || name == "custom" {
		return okRes(i18n.T("no fixed palette name to check"))
	}
	names, err := shellThemeNames()
	if err != nil {
		return warnRes(i18n.T("could not read the shell's colour schemes (%v)"), err)
	}
	if names[name] {
		return okRes(i18n.T("the fixed palette names a colour scheme the shell can apply"))
	}
	return warnRes(i18n.T("the fixed palette %q is not a colour scheme the shell can apply"), name).
		withFix(i18n.T("choose a palette in Ryoku Settings > Appearance > Style, or in the picker's Fixed palette list"))
}

func shellThemeNames() (map[string]bool, error) {
	out, err := exec.Command("ryoku-shell", "theme", "catalog").Output()
	if err != nil {
		return nil, err
	}
	var cards []struct {
		ID      string `json:"id"`
		Dynamic bool   `json:"dynamic"`
	}
	if err := json.Unmarshal(out, &cards); err != nil {
		return nil, err
	}
	names := make(map[string]bool, len(cards))
	for _, c := range cards {
		if !c.Dynamic && c.ID != "" {
			names[c.ID] = true
		}
	}
	return names, nil
}

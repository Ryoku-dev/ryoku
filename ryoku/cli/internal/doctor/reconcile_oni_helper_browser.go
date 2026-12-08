package doctor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"ryoku-cli/internal/browserext"
	"ryoku-cli/internal/sys"

	i18n "ryoku-i18n"
)

// oniHelperSudo runs the root part of ryoku-host oni-helper; tests stub it.
var oniHelperSudo = sys.Sudo

// oniHelperBrowserWanted reads the switch: Oni on, Oni Helper on, and the
// automatic install not turned off (oni.helper.browserAuto, on by default).
func oniHelperBrowserWanted() bool {
	b, err := os.ReadFile(filepath.Join(sys.ConfigHome(), "ryoku", "shell.json"))
	if err != nil {
		return false
	}
	var doc struct {
		Oni struct {
			On     bool `json:"on"`
			Helper struct {
				On          bool  `json:"on"`
				BrowserAuto *bool `json:"browserAuto"`
			} `json:"helper"`
		} `json:"oni"`
	}
	if json.Unmarshal(b, &doc) != nil {
		return false
	}
	auto := doc.Oni.Helper.BrowserAuto == nil || *doc.Oni.Helper.BrowserAuto
	return doc.Oni.On && doc.Oni.Helper.On && auto
}

// reconcileOniHelperBrowser keeps the browser extension matching Oni Helper's
// switch. While the helper is on, every browser that takes the extension
// automatically has it; while off, whatever the helper added is taken back
// (the shell daemon does both when the switch flips; this repairs a box where
// it could not, or a browser installed later). Zen's signed-xpi entry is the
// theme feature's and is left to reconcileZen.
func reconcileOniHelperBrowser(checkOnly bool) recResult {
	env := doctorBrowserEnv()
	if env.Home == "" {
		return okRes(i18n.T("no HOME"))
	}
	if oniHelperBrowserWanted() {
		return oniHelperBrowserInstall(env, checkOnly)
	}
	return oniHelperBrowserRemove(env, checkOnly)
}

func oniHelperBrowserInstall(env browserext.Env, checkOnly bool) recResult {
	var pending, did, system []string
	for _, b := range browserext.Browsers {
		if !env.Present(b) {
			continue
		}
		if ok, _ := env.Auto(b); !ok || env.Installed(b) {
			continue
		}
		if checkOnly {
			pending = append(pending, b.Name)
			continue
		}
		needs, err := env.InstallUser(b)
		if err != nil {
			return failRes(i18n.T("could not add the Ryoku extension to %s: %v"), b.Name, err)
		}
		if needs {
			system = append(system, b.ID)
		}
		did = append(did, b.Name)
	}
	if len(system) > 0 {
		if err := oniHelperSudo(append([]string{"ryoku-host", "oni-helper", "install", "--system"}, system...)...); err != nil {
			return failRes(i18n.T("could not add the Ryoku extension's browser policy: %v"), err).
				withFix(i18n.T("ryoku doctor"))
		}
	}
	switch {
	case checkOnly && len(pending) > 0:
		return wouldRes(i18n.T("add the Ryoku extension for Oni Helper to: %s"), strings.Join(pending, ", "))
	case len(did) > 0:
		return fixedRes(i18n.T("added the Ryoku extension for Oni Helper to: %s"), strings.Join(did, ", "))
	default:
		return okRes(i18n.T("Oni Helper browser extension in place"))
	}
}

func oniHelperBrowserRemove(env browserext.Env, checkOnly bool) recResult {
	var pending []string
	for _, b := range browserext.Browsers {
		if b.UserExternal == "" {
			continue
		}
		if p := filepath.Join(env.ConfigHome, b.UserExternal, browserext.ChromiumID+".json"); sys.Exists(p) {
			pending = append(pending, b.Name)
		}
	}
	for _, id := range env.UserRecordedBrowsers() {
		if b, ok := browserext.ByID(id); ok && !containsString(pending, b.Name) {
			pending = append(pending, b.Name)
		}
	}
	system := env.RecordedBrowsers()
	for _, id := range system {
		if b, ok := browserext.ByID(id); ok && !containsString(pending, b.Name) {
			pending = append(pending, b.Name)
		}
	}
	if len(pending) == 0 {
		return okRes(i18n.T("Oni Helper is off; no browser extension added"))
	}
	if checkOnly {
		return wouldRes(i18n.T("remove the Oni Helper browser extension from: %s"), strings.Join(pending, ", "))
	}
	for _, b := range browserext.Browsers {
		if err := env.RemoveUser(b); err != nil {
			return failRes("%v", err)
		}
	}
	if len(system) > 0 {
		if err := oniHelperSudo(append([]string{"ryoku-host", "oni-helper", "remove", "--system"}, system...)...); err != nil {
			return failRes(i18n.T("could not remove the Ryoku extension's browser policy: %v"), err).
				withFix(i18n.T("ryoku doctor"))
		}
	}
	return fixedRes(i18n.T("removed the Oni Helper browser extension from: %s"), strings.Join(pending, ", "))
}

package doctor

import (
	"os"
	"strings"

	"ryoku-cli/internal/browserext"

	i18n "ryoku-i18n"
)

// The WebExtension native-messaging host name and the extension ids that may
// talk to it. The Chromium id is fixed by the "key" in manifest.chromium.json.
const (
	browserHostName   = browserext.HostName
	browserFirefoxExt = browserext.FirefoxExtID
	browserChromiumID = browserext.ChromiumID
)

// browserRoot prefixes the system paths the browser reconcilers read and
// write; tests point it at a temporary tree.
var browserRoot = ""

// doctorBrowserEnv is the browser environment of the person running doctor.
func doctorBrowserEnv() browserext.Env {
	env := browserext.DefaultEnv()
	env.Root = browserRoot
	env.Home = homeDir()
	env.ConfigHome = os.Getenv("XDG_CONFIG_HOME")
	env.DataHome = browserDataHome()
	return env.Defaults()
}

// reconcileBrowserTheme installs the native-messaging host so the Ryoku browser
// extension can reach the desktop. It writes a small launcher (execs
// ryoku-shell browser-host) and a host manifest into the native-messaging
// directories of every browser the person has a profile for. No-op when no
// supported browser is present; idempotent, and it never touches a browser's
// own settings. The extension itself is added only by Oni Helper's switch
// (reconcileOniHelperBrowser) or by the theme policy for Zen.
func reconcileBrowserTheme(checkOnly bool) recResult {
	env := doctorBrowserEnv()
	if env.Home == "" {
		return okRes(i18n.T("no HOME"))
	}
	var pending, did []string
	present := false
	for _, b := range browserext.Browsers {
		if !env.UsesProfile(b) {
			continue
		}
		present = true
		stale, _ := env.HostPending(b)
		if len(stale) == 0 {
			continue
		}
		if checkOnly {
			pending = append(pending, b.Name)
			continue
		}
		if _, err := env.EnsureHost(b); err != nil {
			return failRes(i18n.T("could not install the host manifest for %s: %v"), b.Name, err)
		}
		did = append(did, b.Name)
	}

	switch {
	case !present:
		return okRes(i18n.T("no supported browser present"))
	case checkOnly && len(pending) > 0:
		return wouldRes(i18n.T("install the Ryoku browser host for: %s"), strings.Join(pending, ", "))
	case len(did) > 0:
		return fixedRes(i18n.T("installed the browser host for: %s"), strings.Join(did, ", "))
	default:
		return okRes(i18n.T("browser host installed"))
	}
}

func browserDataHome() string {
	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		return d
	}
	if h := homeDir(); h != "" {
		return h + "/.local/share"
	}
	return ""
}

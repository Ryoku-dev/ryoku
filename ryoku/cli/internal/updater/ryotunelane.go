package updater

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// The Ryotunes lane. The Hub's Installed apps page keeps one toggle per app,
// "show in app search", and its off state is the launcher's hidden list in
// ~/.config/ryoku/launcher.json. For Ryotunes the owner's choice carries a
// second meaning: an app that shows is pulled by `ryoku update` with the
// rest of the Ryoku set; an app the user hid updates only from inside itself
// (Settings > Check for new version), on its own release channel.
//
// Ryotunes self-update is never at risk from the channel: the set is built
// without downgrades, so a box that self-updated ahead of the [ryoku] repo
// keeps its newer build either way.

// ryotunesDesktopID is the app's id in the launcher's hidden list: the
// desktop file's name without ".desktop".
const ryotunesDesktopID = "ryotunes"

// ryotunesHidden reports whether the user took Ryotunes out of app search,
// which also takes it out of the Ryoku package lane. A missing or unreadable
// launcher.json reads as shown: the default state of the toggle.
func ryotunesHidden() bool {
	path, err := launcherConfigPath()
	if err != nil {
		return false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var config struct {
		HiddenApps []string `json:"hiddenApps"`
	}
	if err := json.Unmarshal(data, &config); err != nil {
		return false
	}
	for _, id := range config.HiddenApps {
		if id == ryotunesDesktopID {
			return true
		}
	}
	return false
}

// externalRelease reports the packages that update on their own release
// channel instead of the Ryoku lane: Ryotunes, while the user keeps it out
// of app search. Shown, it moves with the set like every other Ryoku package.
func externalRelease(name string) bool {
	return name == "ryotunes" && ryotunesHidden()
}

// launcherConfigPath is where the launcher keeps its own settings, the same
// rule the QML store uses: XDG_CONFIG_HOME, else HOME/.config.
var launcherConfigPath = func() (string, error) {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "ryoku", "launcher.json"), nil
}

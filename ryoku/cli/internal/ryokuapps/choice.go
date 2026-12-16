package ryokuapps

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Choice is what the person decided for one app in Settings > Ryoku apps.
type Choice string

const (
	// On is the default: installed apps show and update with Ryoku.
	On Choice = "on"
	// Off keeps the package but hides the app, stops its background units
	// and leaves it out of every update.
	Off Choice = "off"
	// Removed means the package was taken off, and no update, doctor or
	// deploy run installs it again until it is installed from Settings.
	Removed Choice = "removed"
)

// choicesFile is one small JSON object, app id to choice, that only the root
// helper writes. It is system-wide because packages are: the user lane
// (`ryoku update`, doctor) and the root lane read the same answer.
func choicesFile() string {
	if path := os.Getenv("RYOKU_APPS_FILE"); path != "" {
		return path
	}
	return "/var/lib/ryoku/apps.json"
}

func readChoices() map[string]Choice {
	out := map[string]Choice{}
	data, err := os.ReadFile(choicesFile())
	if err == nil {
		_ = json.Unmarshal(data, &out)
	}
	return out
}

// ChoiceOf is the choice for an app id; an unknown or missing entry is On.
func ChoiceOf(id string) Choice {
	switch c := readChoices()[id]; c {
	case Off, Removed:
		return c
	}
	return On
}

// Held reports whether a package belongs to an app the person turned off or
// removed, so nothing may install or update it. Every update and doctor path
// asks this one question.
func Held(pkg string) (Choice, bool) {
	for _, app := range catalogue {
		if app.Package == pkg && app.CanTurnOff() {
			if c := ChoiceOf(app.ID); c != On {
				return c, true
			}
		}
	}
	return On, false
}

// HeldPackages lists the packages Held answers true for.
func HeldPackages() []string {
	var out []string
	for _, app := range catalogue {
		if _, held := Held(app.Package); held {
			out = append(out, app.Package)
		}
	}
	return out
}

// OffPackages lists the packages of apps turned off, for the upgrade's
// --ignore. A removed app is left out: it is not installed, and if someone
// put it back by hand, ignoring it would leave it on an old version forever.
func OffPackages() []string {
	var out []string
	for _, app := range catalogue {
		if c, held := Held(app.Package); held && c == Off {
			out = append(out, app.Package)
		}
	}
	return out
}

// setChoice records a choice. On drops the entry, so a file of defaults is
// empty. The write is a rename, so a reader never sees half a file.
func setChoice(id string, c Choice) error {
	choices := readChoices()
	if c == On {
		delete(choices, id)
	} else {
		choices[id] = c
	}
	data, err := json.MarshalIndent(choices, "", "  ")
	if err != nil {
		return err
	}
	path := choicesFile()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".apps.json-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

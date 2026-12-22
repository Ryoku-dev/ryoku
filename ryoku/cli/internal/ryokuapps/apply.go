package ryokuapps

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// apply carries an app's choice into this account: Off takes it out of app
// search and stops its user units, On puts both back, and Removed stops the
// units the package left enabled. Root cannot reach a user's launcher or user
// manager, so Settings runs this after the helper.
func apply(app App, systemctl func(args ...string) error) error {
	c := ChoiceOf(app.ID)
	off := c == Off
	var errs []error
	if id := strings.TrimSuffix(app.DesktopID, ".desktop"); id != "" {
		errs = append(errs, setHidden(id, off))
	}
	if c != On && len(app.StopUnits) > 0 {
		err := systemctl(append([]string{"--user", "disable", "--now"}, app.StopUnits...)...)
		// Once the package is gone, systemctl fails when there was nothing to disable.
		if off {
			errs = append(errs, err)
		}
	}
	if c == On && len(app.StartUnits) > 0 {
		errs = append(errs, systemctl(append([]string{"--user", "enable", "--now"}, app.StartUnits...)...))
	}
	return errors.Join(errs...)
}

func systemctl(args ...string) error {
	return exec.Command("systemctl", args...).Run()
}

// setHidden adds or drops one id in the launcher's hidden list, the same list
// the "show in app search" toggle edits, keeping every other setting.
func setHidden(id string, hide bool) error {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		dir = filepath.Join(home, ".config")
	}
	path := filepath.Join(dir, "ryoku", "launcher.json")
	config := map[string]json.RawMessage{}
	if data, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(data, &config); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	var hidden []string
	if raw, ok := config["hiddenApps"]; ok {
		_ = json.Unmarshal(raw, &hidden)
	}
	list := []string{}
	for _, have := range hidden {
		if have != id {
			list = append(list, have)
		}
	}
	if hide {
		list = append(list, id)
	}
	if slices.Contains(hidden, id) == hide {
		return nil
	}
	raw, _ := json.Marshal(list)
	config["hiddenApps"] = raw
	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

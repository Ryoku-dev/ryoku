package main

import (
	"fmt"
	"os"
)

// applySubshellPreset changes only the selections declared by one installed
// subshell. The caller commits the reload after the complete preset is ready.
func applySubshellPreset(id string) error {
	items, _, err := shellInventory()
	if err != nil {
		return err
	}
	for _, item := range items {
		if item.ID == id && item.Category == "subshells" {
			if item.Shell.ComponentsOnly {
				return fmt.Errorf("%s supplies independent components, not a full subshell preset", id)
			}
			if err := validateShellManifest("subshells/"+id, item.Shell); err != nil {
				return err
			}
			return writeSubshellSelections(item)
		}
	}
	return fmt.Errorf("subshell %q is not installed", id)
}

func writeSubshellSelections(item shellInventoryItem) error {
	unlockShell, err := lockConfigFile(defaultShellConfigPath())
	if err != nil {
		return err
	}
	defer unlockShell()
	unlockLauncher, err := lockConfigFile(defaultLauncherConfigPath())
	if err != nil {
		return err
	}
	defer unlockLauncher()

	shell, err := readConfigState(defaultShellConfigPath())
	if err != nil {
		return err
	}
	launcher, err := readConfigState(defaultLauncherConfigPath())
	if err != nil {
		return err
	}
	oldShell, shellErr := os.ReadFile(defaultShellConfigPath())
	oldLauncher, launcherErr := os.ReadFile(defaultLauncherConfigPath())
	if item.Source == "store" {
		if err := prepareShellItem(item, shellItemFilesystemRoot(item)); err != nil {
			return fmt.Errorf("prepare subshell %s: %w", item.ID, err)
		}
	}

	shell["subshell"] = item.ID
	shell["barStyle"] = item.ID
	if id := item.Shell.Preset["dock"]; id != "" {
		dock, _ := shell["dock"].(map[string]any)
		if dock == nil {
			dock = map[string]any{}
			shell["dock"] = dock
		}
		dock["design"] = id
		dock["enabled"] = true
	}
	if id := item.Shell.Preset["launcher"]; id != "" {
		launcher["variant"] = id
		if err := writeConfigState(defaultLauncherConfigPath(), launcher); err != nil {
			return err
		}
	}
	if err := writeConfigState(defaultShellConfigPath(), shell); err != nil {
		return restorePresetConfig(defaultLauncherConfigPath(), oldLauncher, launcherErr, err)
	}
	if _, err := runShellsSync(false); err != nil {
		err = restorePresetConfig(defaultShellConfigPath(), oldShell, shellErr, err)
		return restorePresetConfig(defaultLauncherConfigPath(), oldLauncher, launcherErr, err)
	}
	return nil
}

func restorePresetConfig(path string, old []byte, readErr, cause error) error {
	var err error
	if os.IsNotExist(readErr) {
		err = os.Remove(path)
		if os.IsNotExist(err) {
			err = nil
		}
	} else {
		err = atomicWrite(path, old, 0o644)
	}
	if err != nil {
		return fmt.Errorf("%w; restore previous selection: %v", cause, err)
	}
	return cause
}

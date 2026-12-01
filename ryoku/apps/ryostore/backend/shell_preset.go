package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// presetKind is the data kind whose contributions are presets.
const presetKind = "preset"

// presetProtectedSettings are the shell.json keys a preset never writes:
// palette, light/dark and design live in Settings, and selections go through
// the preset's components. Each kind's own setting is protected too.
var presetProtectedSettings = []string{"theme", "themePalette", "designs", "barStyle", "subshell", "dock.design"}

// subshellPreset is one preset contribution's data: a selection per kind,
// dotted shell.json settings, and the optional system look (windows, fonts,
// light/dark, colours, wallpaper) a theme apply changes.
type subshellPreset struct {
	Components map[string]string `json:"components"`
	Settings   map[string]any    `json:"settings"`
	System     *presetSystem     `json:"system,omitempty"`
}

// decodeSubshellPreset reads one preset contribution strictly: an unknown key
// anywhere, the system block included, is refused.
func decodeSubshellPreset(contribution ShellContribution) (subshellPreset, error) {
	raw, err := json.Marshal(contribution.Data)
	if err != nil {
		return subshellPreset{}, err
	}
	var preset subshellPreset
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&preset); err != nil {
		return subshellPreset{}, fmt.Errorf("preset %s: %w", contribution.ID, err)
	}
	return preset, nil
}

// defaultSubshellPreset is what applying the full subshell id writes: its
// `<id>-default` preset contribution, or else its [shell.preset] table, whose
// dock choice also turns the dock on, as it always has.
func defaultSubshellPreset(id string, shell ShellManifest) (subshellPreset, error) {
	for _, contribution := range shell.Provides[presetKind] {
		if contribution.ID == id+"-default" {
			return decodeSubshellPreset(contribution)
		}
	}
	preset := subshellPreset{Components: shell.Preset, Settings: map[string]any{}}
	if shell.Preset["dock"] != "" {
		preset.Settings["dock.enabled"] = true
	}
	return preset, nil
}

// presetSelected reports whether every component of a preset is selected now.
func presetSelected(components map[string]string, selections shellSelections) bool {
	byID := componentKindsByID(selections.Kinds)
	for kindID, id := range components {
		if kind, known := byID[kindID]; known && id == kind.Builtin {
			id = ""
		}
		if selections.Parts[kindID] != id {
			return false
		}
	}
	return true
}

// applySubshellPreset changes only the selections declared by one installed
// subshell. The caller commits the reload after the complete preset is ready.
// An item installed in parts gets its full desktop first, the same install
// the Hub runs, from the store it came from.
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
			if !item.desktopInstalled() {
				if err := installShellDesktop(item); err != nil {
					return err
				}
				return applySubshellPreset(id)
			}
			if err := validateShellManifest("subshells/"+id, item.Shell); err != nil {
				return err
			}
			if !partWindowManagerGate(item.Shell.BarWindowManager) {
				return fmt.Errorf("subshells/%s: written for %s, not %s",
					id, item.Shell.BarWindowManager, runningWindowManager())
			}
			preset, err := defaultSubshellPreset(item.ID, item.Shell)
			if err != nil {
				return err
			}
			// the system look is checked before any selection moves, so a
			// preset refused for its system block changes nothing
			var plan lookPlan
			if preset.System != nil {
				if plan, err = planLookSystem(item, *preset.System); err != nil {
					return err
				}
			}
			if err := writeSubshellSelections(item, preset); err != nil {
				return err
			}
			if preset.System == nil {
				return nil
			}
			return applyLookPlan(item, id+"-default", plan, os.Stdout)
		}
	}
	return fmt.Errorf("subshell %q is not installed", id)
}

func writeSubshellSelections(item shellInventoryItem, preset subshellPreset) error {
	var kinds []componentKind
	var err error
	if len(preset.Components) > 0 || len(preset.Settings) > 0 {
		if kinds, err = loadComponentKinds(); err != nil {
			return err
		}
	}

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

	states := map[string]map[string]any{}
	for _, path := range []string{defaultShellConfigPath(), defaultLauncherConfigPath()} {
		if states[path], err = readConfigState(path); err != nil {
			return err
		}
	}
	shell := states[defaultShellConfigPath()]
	oldShell, shellErr := os.ReadFile(defaultShellConfigPath())
	oldLauncher, launcherErr := os.ReadFile(defaultLauncherConfigPath())
	if item.Source == "store" {
		if err := prepareShellItem(item, shellItemFilesystemRoot(item)); err != nil {
			return fmt.Errorf("prepare subshell %s: %w", item.ID, err)
		}
	}

	shell["subshell"] = item.ID
	shell["barStyle"] = item.ID
	byID := componentKindsByID(kinds)
	launcherChanged := false
	for kindID, value := range preset.Components {
		kind := byID[kindID]
		setting, selectable := kind.selection()
		if !selectable {
			return fmt.Errorf("%s: preset component %q cannot be selected", item.ID, kindID)
		}
		// a part of the item written for another window manager keeps the
		// current selection, as if the preset did not name it
		if !itemPartRunsHere(item.Shell, kindID, value) {
			continue
		}
		state := states[setting.path()]
		holder := setting.holder(state)
		if holder == nil {
			holder = map[string]any{}
			state[setting.object] = holder
		}
		holder[setting.key] = value
		launcherChanged = launcherChanged || setting.path() == defaultLauncherConfigPath()
	}
	for key, value := range preset.Settings {
		if presetSettingProtected(key, kinds) {
			return fmt.Errorf("%s: a preset may not set %q", item.ID, key)
		}
		setDottedConfig(shell, key, value)
	}
	if launcherChanged {
		if err := writeConfigState(defaultLauncherConfigPath(), states[defaultLauncherConfigPath()]); err != nil {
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

func presetSettingProtected(key string, kinds []componentKind) bool {
	if key == "" || strings.HasPrefix(key, ".") || strings.HasSuffix(key, ".") || strings.Contains(key, "..") {
		return true
	}
	roots := append([]string{}, presetProtectedSettings...)
	for _, kind := range kinds {
		if kind.Select.File == "shell" {
			roots = append(roots, kind.Select.Key)
		}
	}
	for _, root := range roots {
		if key == root || strings.HasPrefix(key, root+".") || strings.HasPrefix(root, key+".") {
			return true
		}
	}
	return false
}

// setDottedConfig writes value at a dotted key, making missing objects and
// replacing anything on the way that is not one.
func setDottedConfig(state map[string]any, key string, value any) {
	parts := strings.Split(key, ".")
	for _, part := range parts[:len(parts)-1] {
		child, ok := state[part].(map[string]any)
		if !ok {
			child = map[string]any{}
			state[part] = child
		}
		state = child
	}
	state[parts[len(parts)-1]] = value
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

// itemPartRunsHere reports whether the item's own kindID contribution id may
// be selected on this window manager; a part the item does not provide is
// left to shells-require.
func itemPartRunsHere(shell ShellManifest, kindID, id string) bool {
	for _, row := range shell.Provides[kindID] {
		if row.ID == id {
			return partWindowManagerGate(row.WindowManager)
		}
	}
	return true
}

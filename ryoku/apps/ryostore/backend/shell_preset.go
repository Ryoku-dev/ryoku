package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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
		kind, known := byID[kindID]
		if _, selectable := kind.selection(); known && !selectable {
			continue
		}
		if known && id == kind.Builtin {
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
			return applyPresetToItem(item, id+"-default", preset, true, false, os.Stdout)
		}
	}
	return fmt.Errorf("subshell %q is not installed", id)
}

// installedPresetItem is the installed item whose presets an apply reads; a
// subshell wins over another category that shares its id.
func installedPresetItem(itemID string) (shellInventoryItem, error) {
	items, _, err := shellInventory()
	if err != nil {
		return shellInventoryItem{}, err
	}
	var item *shellInventoryItem
	for index := range items {
		if items[index].ID != itemID {
			continue
		}
		if item == nil || items[index].Category == "subshells" {
			item = &items[index]
		}
	}
	if item == nil {
		return shellInventoryItem{}, fmt.Errorf("%q is not installed", itemID)
	}
	return *item, nil
}

// itemPreset decodes one of the item's preset contributions.
func itemPreset(item shellInventoryItem, presetID string) (subshellPreset, error) {
	for _, row := range item.Shell.Provides[presetKind] {
		if row.ID == presetID {
			return decodeSubshellPreset(row)
		}
	}
	return subshellPreset{}, fmt.Errorf("%s has no preset %q", item.ID, presetID)
}

// applyItemPreset is `shells-apply <item> <preset>`: one preset of an
// installed item, applied whole the way the Hub's preset Apply does it. The
// full subshell's `<id>-default` also records the subshell, as applying the
// subshell does; any other preset changes only the parts and settings it
// names. Parts that are not installed come through shells-require, then the
// system block goes through the look plan. The caller commits the reload.
func applyItemPreset(itemID, presetID string, out io.Writer) error {
	item, err := installedPresetItem(itemID)
	if err != nil {
		return err
	}
	preset, err := itemPreset(item, presetID)
	if err != nil {
		return err
	}
	if presetID == item.ID+"-default" && item.Category == "subshells" && !item.Shell.ComponentsOnly && !item.Shell.StandaloneBar {
		return applySubshellPreset(item.ID)
	}
	if err := validateShellManifest(item.Category+"/"+item.ID, item.Shell); err != nil {
		return err
	}
	if !partWindowManagerGate(item.Shell.BarWindowManager) {
		return fmt.Errorf("%s/%s: written for %s, not %s",
			item.Category, item.ID, item.Shell.BarWindowManager, runningWindowManager())
	}
	missing, err := presetMissesParts(preset)
	if err != nil {
		return err
	}
	return applyPresetToItem(item, presetID, preset, false, missing, out)
}

// presetMissesParts reports whether a preset names a part neither shipped nor
// installed, which the apply then installs through shells-require.
func presetMissesParts(preset subshellPreset) (bool, error) {
	if len(preset.Components) == 0 {
		return false, nil
	}
	kinds, err := loadComponentKinds()
	if err != nil {
		return false, err
	}
	served, err := loadServedShellSelections()
	if err != nil {
		return false, err
	}
	byID := componentKindsByID(kinds)
	for kindID, value := range preset.Components {
		kind, known := byID[kindID]
		if !known {
			continue
		}
		if kind.Family == "bar" {
			if value != "" && value != kind.Builtin && !served.items[value] {
				return true, nil
			}
			continue
		}
		if !served.servesPart(kind, value) {
			return true, nil
		}
	}
	return false, nil
}

// applyPresetToItem is the one preset apply: the system block is checked
// before any selection moves, so a preset refused for it changes nothing; then
// the parts and settings, the missing parts, and the system look, which keeps
// the user's own look first. whole also records the item as the subshell and
// its bar.
func applyPresetToItem(item shellInventoryItem, presetID string, preset subshellPreset, whole, missing bool, out io.Writer) error {
	// the look plan reads files of the item, and a store item is packed until its first use
	if item.Source == "store" {
		if err := prepareShellItem(item, shellItemFilesystemRoot(item)); err != nil {
			return fmt.Errorf("prepare subshell %s: %w", item.ID, err)
		}
	}
	var plan lookPlan
	if preset.System != nil {
		var err error
		if plan, err = planLookSystem(item, *preset.System); err != nil {
			return err
		}
	}
	// leaving a subshell takes what it set with it, before the next one writes
	var failures []error
	if whole {
		// the ledger never stops a switch
		if err := leaveSwitchLook(item.ID); err != nil {
			fmt.Fprintln(out, err)
		}
	}
	prior := beginSwitchLook(item.ID, whole, preset, plan)
	if err := writeSubshellSelections(item, preset, whole); err != nil {
		return err
	}
	if missing {
		if _, err := runShellsRequire(true, false); err != nil {
			failures = append(failures, fmt.Errorf("install the preset's parts: %w", err))
		}
	}
	if preset.System != nil {
		if err := applyLookPlan(item, presetID, plan, out); err != nil {
			failures = append(failures, err)
		}
	}
	if err := recordSwitchLook(item.ID, whole, prior); err != nil {
		fmt.Fprintln(out, err)
	}
	return errors.Join(failures...)
}

func writeSubshellSelections(item shellInventoryItem, preset subshellPreset, whole bool) error {
	var kinds []componentKind
	var err error
	if whole || len(preset.Components) > 0 || len(preset.Settings) > 0 {
		if kinds, err = loadComponentKinds(); err != nil {
			return err
		}
	}
	var leftovers map[string]map[string]bool
	if whole {
		if leftovers, err = otherSubshellParts(item.ID); err != nil {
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

	if whole {
		shell["subshell"] = item.ID
		shell["barStyle"] = item.ID
	}
	byID := componentKindsByID(kinds)
	launcherChanged := false
	for kindID, value := range preset.Components {
		kind, known := byID[kindID]
		setting, selectable := kind.selection()
		if !known {
			return fmt.Errorf("%s: preset component %q cannot be selected", item.ID, kindID)
		}
		// desktop widgets are switched on per widget, not by one setting; a
		// preset naming its set (Chroma's) applies the rest instead of failing
		if !selectable {
			continue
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
	// a whole switch leaves nothing of the subshell it replaces: a kind the default
	// preset names nothing for, still on another store subshell's part, goes back
	// to Ryoku's own. A part from anywhere else stays the user's pick.
	for _, kind := range kinds {
		if kind.Family == "bar" || len(leftovers[kind.ID]) == 0 {
			continue
		}
		if _, named := preset.Components[kind.ID]; named {
			continue
		}
		setting, selectable := kind.selection()
		if !selectable {
			continue
		}
		holder := setting.holder(states[setting.path()])
		current, _ := holder[setting.key].(string)
		if !leftovers[kind.ID][current] {
			continue
		}
		if kind.Builtin != "" {
			holder[setting.key] = kind.Builtin
		} else {
			delete(holder, setting.key)
		}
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

// otherSubshellParts maps each kind to the contribution ids other store
// subshells than itemID provide: what a whole switch to itemID hands back to
// Ryoku's own when its default preset names nothing in their place. Orpheus and
// Kairos ship with Ryoku, so their parts are Ryoku's own; an item of
// independent components is a source of parts, not a subshell.
func otherSubshellParts(itemID string) (map[string]map[string]bool, error) {
	items, _, err := shellInventory()
	if err != nil {
		return nil, err
	}
	parts := map[string]map[string]bool{}
	for _, other := range items {
		if other.Category != "subshells" || other.Source != "store" || other.ID == itemID || other.Shell.ComponentsOnly {
			continue
		}
		for kind, contributions := range other.Shell.Provides {
			for _, contribution := range contributions {
				if contribution.ID == "" {
					continue
				}
				if parts[kind] == nil {
					parts[kind] = map[string]bool{}
				}
				parts[kind][contribution.ID] = true
			}
		}
	}
	return parts, nil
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

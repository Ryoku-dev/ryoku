package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// A preset's optional `system` block is the rest of an upstream theme: window
// appearance, fonts, light or dark, a colour scheme of the same item and a
// wallpaper. Applying one is the deliberate exception to "a design never
// overrides your colours", so the first apply keeps what it replaces in
// look-restore.json and `ryostore internal look-restore` puts it back.
//
// Every value goes through the writer Ryoku already has for it: window
// appearance through `ryoku-hub desktop save` (the Hub's own desktop.json
// writer, which applies through the window-manager seam), fonts and the colour
// scheme through shell.json (the daemon picks up the file and retunes), light
// or dark through ryogami's settings, the wallpaper through `ryogami wallpaper
// set`. A window key the running compositor cannot express is left out.

// presetSystem is the `system` block. Every key is optional and an unknown key
// anywhere in it is refused when the preset is decoded.
type presetSystem struct {
	Windows     *presetWindows `json:"windows,omitempty"`
	Fonts       *presetFonts   `json:"fonts,omitempty"`
	Mode        *string        `json:"mode,omitempty"`
	Colorscheme *string        `json:"colorscheme,omitempty"`
	Wallpaper   *string        `json:"wallpaper,omitempty"`
}

type presetWindows struct {
	GapsIn         *int          `json:"gapsIn,omitempty"`
	GapsOut        *int          `json:"gapsOut,omitempty"`
	Rounding       *int          `json:"rounding,omitempty"`
	BorderSize     *int          `json:"borderSize,omitempty"`
	ActiveBorder   *string       `json:"activeBorder,omitempty"`
	InactiveBorder *string       `json:"inactiveBorder,omitempty"`
	Shadow         *presetShadow `json:"shadow,omitempty"`
	Blur           *presetBlur   `json:"blur,omitempty"`
}

type presetShadow struct {
	Enabled *bool    `json:"enabled,omitempty"`
	Range   *int     `json:"range,omitempty"`
	Opacity *float64 `json:"opacity,omitempty"`
	Color   *string  `json:"color,omitempty"`
}

type presetBlur struct {
	Enabled *bool `json:"enabled,omitempty"`
	Size    *int  `json:"size,omitempty"`
	Passes  *int  `json:"passes,omitempty"`
}

type presetFonts struct {
	UI       *string  `json:"ui,omitempty"`
	UISize   *float64 `json:"uiSize,omitempty"`
	Mono     *string  `json:"mono,omitempty"`
	MonoSize *float64 `json:"monoSize,omitempty"`
}

// presetSystemPartOrder is the order a preset card names what it changes.
var presetSystemPartOrder = []string{"windows", "fonts", "mode", "colorscheme", "wallpaper"}

// presetPaletteRoles are the palette role names a window colour may use.
var presetPaletteRoles = []string{"primary", "secondary", "tertiary", "surface", "surfaceVariant", "outline", "shadow", "error"}

var presetHexColour = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// presetSystemParts lists the parts a preset's data changes, for the index and
// the catalogue; nil when it has no system block.
func presetSystemParts(data any) []string {
	preset, _ := data.(map[string]any)
	system, _ := preset["system"].(map[string]any)
	var parts []string
	for _, part := range presetSystemPartOrder {
		if _, ok := system[part]; ok {
			parts = append(parts, part)
		}
	}
	return parts
}

// presetSystemPartsByID maps each preset of an item that has a system block to
// the parts it changes.
func presetSystemPartsByID(shell ShellManifest) map[string][]string {
	out := map[string][]string{}
	for _, row := range shell.Provides[presetKind] {
		if parts := presetSystemParts(row.Data); len(parts) > 0 {
			out[row.ID] = parts
		}
	}
	return out
}

func lookRestorePath() string {
	return filepath.Join(storeStateDir(), "look-restore.json")
}

func lookRestoreExists() bool {
	return isRegularFile(lookRestorePath())
}

func desktopConfigPath() string {
	return filepath.Join(configHome(), "ryoku", "desktop.json")
}

// lookRun runs one of Ryoku's own writers; tests replace it.
var lookRun = func(name string, args ...string) ([]byte, error) {
	cmd := exec.Command(name, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		verb := name
		if len(args) > 0 {
			verb += " " + args[0]
		}
		if message := strings.TrimSpace(stderr.String()); message != "" {
			return out, fmt.Errorf("%s: %w: %s", verb, err, message)
		}
		return out, fmt.Errorf("%s: %w", verb, err)
	}
	return out, nil
}

// lookFontInstalled reports whether fontconfig resolves family to itself, not
// to a fallback face; tests replace it or fake fc-match.
var lookFontInstalled = func(family string) bool {
	escaped := strings.NewReplacer(`\`, `\\`, `-`, `\-`, `:`, `\:`, `,`, `\,`).Replace(family)
	out, err := exec.Command("fc-match", "-f", "%{family}", escaped).Output()
	if err != nil {
		return false
	}
	for _, name := range strings.Split(string(out), ",") {
		if strings.EqualFold(strings.TrimSpace(name), family) {
			return true
		}
	}
	return false
}

// lookPlan is a validated system block resolved against this machine: the
// values to write, and what was left out and why.
type lookPlan struct {
	desktop   map[string]any // desktop.json desktop.appearance leaf -> value
	shell     map[string]any // dotted shell.json key -> value
	mode      string
	wallpaper string // the item file, absolute
	scheme    *lookScheme
	fonts     []lookFontInstall // families the item ships, installed on apply
	notes     []string
}

type lookScheme struct {
	id, dir, owner, label string
	data                  any
}

func (plan lookPlan) empty() bool {
	return len(plan.desktop) == 0 && len(plan.shell) == 0 && plan.mode == "" && plan.wallpaper == "" && plan.scheme == nil
}

// planLookSystem validates a system block and resolves it for this machine.
// A malformed block is an error and nothing is written; a part this machine
// cannot take (a font not installed, a key the compositor cannot express) is
// left out.
func planLookSystem(item shellInventoryItem, system presetSystem) (lookPlan, error) {
	owner := item.Category + "/" + item.ID
	plan := lookPlan{desktop: map[string]any{}, shell: map[string]any{}}

	mode := ""
	if system.Mode != nil {
		switch *system.Mode {
		case "dark", "light":
			mode = *system.Mode
		case "oled":
			// Ryoku has no true-black option of its own, so oled is dark
			mode = "dark"
		default:
			return plan, fmt.Errorf("%s: system mode %q is not dark, light or oled", owner, *system.Mode)
		}
		plan.mode = mode
	}

	var schemeData any
	if system.Colorscheme != nil {
		id := *system.Colorscheme
		var found *ShellContribution
		for index, row := range item.Shell.Provides[colorschemeKind] {
			if row.ID == id {
				found = &item.Shell.Provides[colorschemeKind][index]
				break
			}
		}
		if found == nil || !validComponent(id) {
			return plan, fmt.Errorf("%s: colorscheme %q is not one of the item's colour schemes", owner, id)
		}
		palette, ok := found.Data.(map[string]any)
		if !ok || (palette["dark"] == nil && palette["light"] == nil) {
			return plan, fmt.Errorf("%s: colorscheme %q has no dark or light palette", owner, id)
		}
		schemeData = found.Data
		dir := filepath.Join(dataHome(), "ryoku", "themes", id)
		if isRegularFile(filepath.Join(dir, "scheme.json")) && colorschemeOwner(dir) != owner {
			plan.notes = append(plan.notes, fmt.Sprintf("Kept your colours: another colour scheme is already called %q.", id))
		} else {
			label := found.Name
			if label == "" {
				label = id
			}
			plan.scheme = &lookScheme{id: id, dir: dir, owner: owner, label: label, data: found.Data}
			plan.shell["theme.theme"] = id
			plan.shell["theme.colours"] = "wallpaper"
		}
	}

	if system.Wallpaper != nil {
		rel := *system.Wallpaper
		root := shellItemFilesystemRoot(item)
		local := filepath.FromSlash(rel)
		abs := filepath.Join(root, local)
		if !validLocalPath(local) || rejectSymlinkPath(root, local) != nil || !isRegularFile(abs) {
			return plan, fmt.Errorf("%s: wallpaper %q is not a file of the item", owner, rel)
		}
		plan.wallpaper = abs
	}

	if fonts := system.Fonts; fonts != nil {
		for _, size := range []*float64{fonts.UISize, fonts.MonoSize} {
			if size != nil && *size <= 0 {
				return plan, fmt.Errorf("%s: font sizes must be above zero", owner)
			}
		}
		for _, font := range []struct {
			name *string
			key  string
		}{{fonts.UI, "fontFamily"}, {fonts.Mono, "terminalFontFamily"}} {
			if font.name == nil {
				continue
			}
			family := strings.TrimSpace(*font.name)
			if family == "" {
				return plan, fmt.Errorf("%s: a font name is empty", owner)
			}
			if !lookFontInstalled(family) {
				shipped, ships := findShellFont(item.Shell.Fonts, family)
				// an install of some parts may not carry the family's files
				if !ships || !itemCarriesFont(item, shipped) {
					plan.notes = append(plan.notes, fmt.Sprintf("Kept your font: %s is not installed.", family))
					continue
				}
				plan.fonts = append(plan.fonts, lookFontInstall{key: font.key, family: family, font: shipped})
			}
			plan.shell[font.key] = family
		}
		// Ryoku has one text size for apps and terminals, so the interface
		// size is the one that lands; monoSize has nowhere to go
		if fonts.UISize != nil {
			plan.shell["fontSize"] = *fonts.UISize
		}
	}

	if windows := system.Windows; windows != nil {
		if err := planLookWindows(owner, windows, mode, schemeData, &plan); err != nil {
			return plan, err
		}
	}
	return plan, nil
}

func planLookWindows(owner string, windows *presetWindows, mode string, scheme any, plan *lookPlan) error {
	ints := map[string]*int{
		"gapsIn": windows.GapsIn, "gapsOut": windows.GapsOut,
		"rounding": windows.Rounding, "borderSize": windows.BorderSize,
	}
	colours := map[string]*string{"activeBorder": windows.ActiveBorder, "inactiveBorder": windows.InactiveBorder}
	bools := map[string]*bool{}
	if shadow := windows.Shadow; shadow != nil {
		bools["shadowEnabled"] = shadow.Enabled
		ints["shadowRange"] = shadow.Range
		colours["shadowColor"] = shadow.Color
		// Ryoku's shadow is one colour with no opacity of its own, so an
		// opacity is checked and then has nowhere to go
		if shadow.Opacity != nil && (*shadow.Opacity < 0 || *shadow.Opacity > 1) {
			return fmt.Errorf("%s: shadow opacity must be between 0 and 1", owner)
		}
	}
	if blur := windows.Blur; blur != nil {
		bools["blurEnabled"] = blur.Enabled
		ints["blurSize"] = blur.Size
		ints["blurPasses"] = blur.Passes
	}
	for leaf, value := range ints {
		if value == nil {
			continue
		}
		if *value < 0 {
			return fmt.Errorf("%s: window %s must not be negative", owner, leaf)
		}
		plan.desktop[leaf] = *value
	}
	for leaf, value := range bools {
		if value != nil {
			plan.desktop[leaf] = *value
		}
	}
	var palette map[string]string
	for leaf, value := range colours {
		if value == nil {
			continue
		}
		colour := strings.TrimSpace(*value)
		if presetHexColour.MatchString(colour) {
			plan.desktop[leaf] = strings.ToLower(colour)
			continue
		}
		if !presetPaletteRole(colour) {
			return fmt.Errorf("%s: window colour %q is neither a palette role nor #rrggbb", owner, colour)
		}
		if palette == nil {
			palette = lookPalette(scheme, mode)
		}
		hex := palette[colour]
		if !presetHexColour.MatchString(hex) {
			plan.notes = append(plan.notes, fmt.Sprintf("Kept your %s: the palette has no %s colour yet.", leaf, colour))
			continue
		}
		plan.desktop[leaf] = strings.ToLower(hex)
	}
	if _, active := plan.desktop["activeBorder"]; active {
		plan.desktop["borderFollowsPalette"] = false
	} else if _, inactive := plan.desktop["inactiveBorder"]; inactive {
		plan.desktop["borderFollowsPalette"] = false
	}
	if len(plan.desktop) == 0 {
		return nil
	}
	// the running compositor answers for itself which keys it can express
	unhonored, err := lookUnhonored(plan.desktop)
	if err != nil {
		plan.desktop = map[string]any{}
		plan.notes = append(plan.notes, "Kept your window look: no window manager answered.")
		return nil
	}
	for _, key := range unhonored {
		if leaf, ok := strings.CutPrefix(key, "desktop.appearance."); ok {
			delete(plan.desktop, leaf)
		}
	}
	return nil
}

func presetPaletteRole(name string) bool {
	for _, role := range presetPaletteRoles {
		if role == name {
			return true
		}
	}
	return false
}

// lookPalette is the palette window roles resolve against: the item's own
// colour scheme when the preset sets one (the live palette only catches up
// after the apply), else the live palette.
func lookPalette(scheme any, mode string) map[string]string {
	out := map[string]string{}
	if data, ok := scheme.(map[string]any); ok {
		first, second := "dark", "light"
		if mode == "light" {
			first, second = "light", "dark"
		}
		block, _ := data[first].(map[string]any)
		if block == nil {
			block, _ = data[second].(map[string]any)
		}
		for _, role := range presetPaletteRoles {
			if value, ok := block["m"+strings.ToUpper(role[:1])+role[1:]].(string); ok {
				out[role] = value
			}
		}
		return out
	}
	base := os.Getenv("XDG_CACHE_HOME")
	if base == "" {
		base = filepath.Join(os.Getenv("HOME"), ".cache")
	}
	raw, err := os.ReadFile(filepath.Join(base, "ryoku", "colors.json"))
	if err != nil {
		return out
	}
	var live map[string]any
	if json.Unmarshal(raw, &live) != nil {
		return out
	}
	for _, role := range presetPaletteRoles {
		if value, ok := live[role].(string); ok {
			out[role] = value
		}
	}
	return out
}

// lookUnhonored asks the running compositor, through the Hub's desktop writer
// and the window-manager seam, which of these appearance keys it would drop.
func lookUnhonored(appearance map[string]any) ([]string, error) {
	draft, err := json.Marshal(map[string]any{"desktop": map[string]any{"appearance": appearance}})
	if err != nil {
		return nil, err
	}
	out, err := lookRun("ryoku-hub", "desktop", "unhonored", string(draft))
	if err != nil {
		return nil, err
	}
	var rows []struct {
		Key string `json:"key"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(out), &rows); err != nil {
		return nil, fmt.Errorf("read unhonored keys: %w", err)
	}
	keys := make([]string, 0, len(rows))
	for _, row := range rows {
		keys = append(keys, row.Key)
	}
	return keys, nil
}

// lookSnapshot is look-restore.json: the user's own values of everything a
// theme apply changed. Values are keyed "desktop.<path in desktop.json>",
// "shell.<dotted shell.json key>", "mode" and "wallpaper"; null is a key that
// was not set. Item and Preset name the theme that took the snapshot; Current
// is the theme applied last, which is the one in use.
type lookSnapshot struct {
	TakenAt string                     `json:"takenAt"`
	Item    string                     `json:"item"`
	Preset  string                     `json:"preset"`
	Current *lookApplied               `json:"current,omitempty"`
	Values  map[string]json.RawMessage `json:"values"`
}

// lookApplied is the theme preset applied last: the item id and category, and
// the preset contribution id.
type lookApplied struct {
	Item     string `json:"item"`
	Category string `json:"category"`
	Preset   string `json:"preset"`
}

// currentLook is the theme preset applied last, nil when no snapshot is kept.
func currentLook() *lookApplied {
	snapshot, exists, err := readLookSnapshot()
	if err != nil || !exists {
		return nil
	}
	return snapshot.Current
}

func readLookSnapshot() (lookSnapshot, bool, error) {
	var snapshot lookSnapshot
	raw, err := os.ReadFile(lookRestorePath())
	if errors.Is(err, fs.ErrNotExist) {
		return snapshot, false, nil
	}
	if err != nil {
		return snapshot, false, err
	}
	if err := decodeOneJSON(raw, &snapshot); err != nil {
		return snapshot, false, fmt.Errorf("parse look-restore.json: %w", err)
	}
	if snapshot.Values == nil {
		snapshot.Values = map[string]json.RawMessage{}
	}
	return snapshot, true, nil
}

// snapshotLook records the current value of every key the plan writes that the
// snapshot does not hold yet. A second apply keeps the first snapshot, so a
// restore returns to the user's own look, not to the previous theme.
func snapshotLook(item shellInventoryItem, presetID string, plan lookPlan) error {
	snapshot, exists, err := readLookSnapshot()
	if err != nil {
		return err
	}
	if !exists {
		snapshot = lookSnapshot{
			TakenAt: time.Now().UTC().Format(time.RFC3339),
			Item:    item.Category + "/" + item.ID, Preset: presetID,
			Values: map[string]json.RawMessage{},
		}
	}
	snapshot.Current = &lookApplied{Item: item.ID, Category: item.Category, Preset: presetID}
	add := func(key string, value any) error {
		if _, kept := snapshot.Values[key]; kept {
			return nil
		}
		raw, err := json.Marshal(value)
		if err != nil {
			return err
		}
		snapshot.Values[key] = raw
		return nil
	}
	if len(plan.desktop) > 0 {
		desktop, err := readConfigState(desktopConfigPath())
		if err != nil {
			return err
		}
		for leaf := range plan.desktop {
			path := "desktop.appearance." + leaf
			if err := add(path, getDottedConfig(desktop, path)); err != nil {
				return err
			}
		}
	}
	shellKeys := make([]string, 0, len(plan.shell)+1)
	for key := range plan.shell {
		shellKeys = append(shellKeys, key)
	}
	// setting a wallpaper turns the colours back to following it
	if plan.wallpaper != "" {
		shellKeys = append(shellKeys, "theme.theme")
	}
	if len(shellKeys) > 0 {
		shell, err := readConfigState(defaultShellConfigPath())
		if err != nil {
			return err
		}
		for _, key := range shellKeys {
			if err := add("shell."+key, getDottedConfig(shell, key)); err != nil {
				return err
			}
		}
	}
	if plan.mode != "" {
		if _, kept := snapshot.Values["mode"]; !kept {
			out, err := lookRun("ryogami", "settings", "get", "theme.mode")
			if err != nil {
				return err
			}
			var mode string
			if err := json.Unmarshal(bytes.TrimSpace(out), &mode); err != nil {
				return fmt.Errorf("read light or dark: %w", err)
			}
			if err := add("mode", mode); err != nil {
				return err
			}
		}
	}
	if plan.wallpaper != "" {
		if err := add("wallpaper", currentWallpapers()); err != nil {
			return err
		}
	}
	raw, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(lookRestorePath(), append(raw, '\n'), 0o644)
}

// applyLookPlan snapshots, then writes the plan through Ryoku's writers, and
// refreshes the index so the Hub sees the snapshot. Notes go to out.
func applyLookPlan(item shellInventoryItem, presetID string, plan lookPlan, out io.Writer) error {
	for _, note := range plan.notes {
		fmt.Fprintln(out, note)
	}
	// the item's fonts first: a family that does not install keeps the
	// user's font, so it is not in the snapshot either
	installLookFonts(item, &plan, out)
	if plan.empty() {
		return nil
	}
	if err := snapshotLook(item, presetID, plan); err != nil {
		return fmt.Errorf("keep your look before the theme: %w", err)
	}
	// light or dark first, so the palette the rest triggers lands in it
	if plan.mode != "" {
		if _, err := lookRun("ryogami", "settings", "set", "theme.mode", plan.mode); err != nil {
			return err
		}
	}
	// the wallpaper before the colours: setting one re-derives the palette
	if plan.wallpaper != "" {
		dst, err := placeLookWallpaper(item, plan.wallpaper)
		if err != nil {
			return err
		}
		if _, err := lookRun("ryogami", "wallpaper", "set", "--screen", "*", dst); err != nil {
			return err
		}
	}
	if plan.scheme != nil {
		meta := map[string]any{"label": plan.scheme.label, "provider": item.Name, "item": plan.scheme.owner}
		if err := writeShellColorscheme(plan.scheme.dir, plan.scheme.data, meta); err != nil {
			return err
		}
	}
	if len(plan.shell) > 0 {
		err := mutateConfigState(defaultShellConfigPath(), func(state map[string]any) bool {
			for key, value := range plan.shell {
				setDottedConfig(state, key, value)
			}
			return true
		})
		if err != nil {
			return err
		}
	}
	if len(plan.desktop) > 0 {
		values := map[string]any{}
		for leaf, value := range plan.desktop {
			values["desktop.appearance."+leaf] = value
		}
		if err := saveLookDesktop(values); err != nil {
			return err
		}
	}
	_, err := runShellsSync(false)
	return err
}

// saveLookDesktop sets (or, for nil, removes) dotted desktop.json keys and
// hands the whole store to the Hub's writer, which applies it.
func saveLookDesktop(values map[string]any) error {
	desktop, err := readConfigState(desktopConfigPath())
	if err != nil {
		return err
	}
	for key, value := range values {
		if value == nil {
			deleteDottedConfig(desktop, key)
			continue
		}
		setDottedConfig(desktop, key, value)
	}
	raw, err := json.Marshal(desktop)
	if err != nil {
		return err
	}
	_, err = lookRun("ryoku-hub", "desktop", "save", string(raw))
	return err
}

// placeLookWallpaper copies the item's wallpaper into the user's pool, so it
// survives the item's removal and Super+W cycles it like any other.
func placeLookWallpaper(item shellInventoryItem, src string) (string, error) {
	dir := filepath.Join(os.Getenv("HOME"), "Pictures", "Wallpapers")
	switch strings.ToLower(filepath.Ext(src)) {
	case ".mp4", ".webm", ".mkv", ".mov":
		dir = filepath.Join(os.Getenv("HOME"), "Pictures", "livewalls")
	}
	dst := filepath.Join(dir, item.ID+"-"+filepath.Base(src))
	raw, err := os.ReadFile(src)
	if err != nil {
		return "", err
	}
	if current, err := os.ReadFile(dst); err == nil && bytes.Equal(current, raw) {
		return dst, nil
	}
	if err := atomicWrite(dst, raw, 0o644); err != nil {
		return "", err
	}
	return dst, nil
}

// currentWallpapers is each output's wallpaper as ryogami recorded it ("*" for
// every screen), from its output state, else the wallpaper state file.
func currentWallpapers() map[string]string {
	out := map[string]string{}
	cache := ""
	if state, err := readConfigState(filepath.Join(configHome(), "ryoku", "ryogami.json")); err == nil {
		if paths, ok := state["paths"].(map[string]any); ok {
			cache, _ = paths["cache"].(string)
		}
	}
	if strings.HasPrefix(cache, "~/") {
		cache = filepath.Join(os.Getenv("HOME"), cache[2:])
	}
	if cache == "" {
		base := os.Getenv("XDG_CACHE_HOME")
		if base == "" {
			base = filepath.Join(os.Getenv("HOME"), ".cache")
		}
		cache = filepath.Join(base, "ryogami")
	}
	if outputs, err := readConfigState(filepath.Join(cache, "outputs.json")); err == nil {
		for screen, entry := range outputs {
			if record, ok := entry.(map[string]any); ok {
				if path, _ := record["path"].(string); path != "" {
					out[screen] = path
				}
			}
		}
	}
	if len(out) == 0 {
		if raw, err := os.ReadFile(filepath.Join(stateHome(), "ryoku-wallpaper")); err == nil {
			if path := strings.TrimSpace(string(raw)); path != "" {
				out["*"] = path
			}
		}
	}
	return out
}

func getDottedConfig(state map[string]any, key string) any {
	parts := strings.Split(key, ".")
	for _, part := range parts[:len(parts)-1] {
		child, ok := state[part].(map[string]any)
		if !ok {
			return nil
		}
		state = child
	}
	return state[parts[len(parts)-1]]
}

func deleteDottedConfig(state map[string]any, key string) {
	parts := strings.Split(key, ".")
	for _, part := range parts[:len(parts)-1] {
		child, ok := state[part].(map[string]any)
		if !ok {
			return
		}
		state = child
	}
	delete(state, parts[len(parts)-1])
}

// applyLookPreset is the Hub's preset apply: the components and settings are
// the Hub's own writes, and this applies the preset's system block.
func applyLookPreset(itemID, presetID string, out io.Writer) error {
	item, err := installedPresetItem(itemID)
	if err != nil {
		return err
	}
	preset, err := itemPreset(item, presetID)
	if err != nil {
		return err
	}
	if preset.System == nil {
		// nothing of the look to write, but its dock switch is still the subshell's
		prior := beginSwitchLook(item.ID, false, preset, lookPlan{})
		return recordSwitchLook(item.ID, presetID == item.ID+"-default", prior)
	}
	plan, err := planLookSystem(item, *preset.System)
	if err != nil {
		return err
	}
	prior := beginSwitchLook(item.ID, false, preset, plan)
	if err := applyLookPlan(item, presetID, plan, out); err != nil {
		return err
	}
	return recordSwitchLook(item.ID, presetID == item.ID+"-default", prior)
}

// restoreLook writes the snapshot back through the same writers and deletes
// it. A step that fails keeps the snapshot, so the restore can be tried again.
func restoreLook() error {
	snapshot, exists, err := readLookSnapshot()
	if err != nil {
		return err
	}
	if !exists {
		return fmt.Errorf("there is no previous look to restore")
	}
	if err := writeLookValues(snapshot.Values); err != nil {
		return err
	}
	if err := os.Remove(lookRestorePath()); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	_, err = runShellsSync(false)
	return err
}

// writeLookValues writes remembered look values back through Ryoku's writers.
func writeLookValues(values map[string]json.RawMessage) error {
	decode := func(raw json.RawMessage) (any, error) {
		var value any
		err := json.Unmarshal(raw, &value)
		return value, err
	}
	desktop := map[string]any{}
	shell := map[string]any{}
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		value, err := decode(values[key])
		if err != nil {
			return fmt.Errorf("look %s: %w", key, err)
		}
		if rest, ok := strings.CutPrefix(key, "shell."); ok {
			shell[rest] = value
		} else if strings.HasPrefix(key, "desktop.") {
			desktop[key] = value
		}
	}
	if raw, ok := values["mode"]; ok {
		var mode string
		if err := json.Unmarshal(raw, &mode); err != nil {
			return fmt.Errorf("look mode: %w", err)
		}
		if _, err := lookRun("ryogami", "settings", "set", "theme.mode", mode); err != nil {
			return err
		}
	}
	if raw, ok := values["wallpaper"]; ok {
		var walls map[string]string
		if err := json.Unmarshal(raw, &walls); err != nil {
			return fmt.Errorf("look wallpaper: %w", err)
		}
		screens := make([]string, 0, len(walls))
		for screen := range walls {
			if screen != "*" {
				screens = append(screens, screen)
			}
		}
		sort.Strings(screens)
		if _, all := walls["*"]; all {
			screens = append([]string{"*"}, screens...)
		}
		for _, screen := range screens {
			// a wallpaper the user has since deleted cannot come back
			if !isRegularFile(walls[screen]) {
				continue
			}
			if _, err := lookRun("ryogami", "wallpaper", "set", "--screen", screen, walls[screen]); err != nil {
				return err
			}
		}
	}
	if len(shell) > 0 {
		err := mutateConfigState(defaultShellConfigPath(), func(state map[string]any) bool {
			for key, value := range shell {
				if value == nil {
					deleteDottedConfig(state, key)
				} else {
					setDottedConfig(state, key, value)
				}
			}
			return true
		})
		if err != nil {
			return err
		}
	}
	if len(desktop) > 0 {
		if err := saveLookDesktop(desktop); err != nil {
			return err
		}
	}
	return nil
}

// forgetLook drops the snapshot without restoring it: the user picked their own
// colours or fonts by hand, so there is no previous look to return to.
func forgetLook() error {
	err := os.Remove(lookRestorePath())
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = runShellsSync(false)
	return err
}

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
)

// bundledEffectsDir is where the compositor package keeps its effects: under
// /usr/share, which NixOS links into /run/current-system/sw/share.
func bundledEffectsDir() string {
	for _, share := range []string{"/usr/share", "/run/current-system/sw/share"} {
		if dir := filepath.Join(share, "umbriel", "effects"); regularDir(dir) {
			return dir
		}
	}
	return "/usr/share/umbriel/effects"
}

func regularDir(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

var effectKinds = []string{"backdrop", "border", "cursor", "window", "screen", "animation"}

// effect is one preset on disk. Its id is "kind/directory"; the settings store
// its preset name, which can differ from the directory.
type effect struct {
	id, kind, name string
	path           string
	bundled        bool
	// swaps marks a shader that draws the workspace being switched to.
	swaps   bool
	include []string
	preset  map[string]any
	receipt *effectReceipt
}

// installedEffects reads every preset the compositor package and the user's
// own folder hold. A packaged preset wins over a downloaded one of that name,
// because Umbriel refuses a name defined twice.
func installedEffects(bundledDir, userDir string) []effect {
	var out []effect
	seen := map[string]bool{}
	for _, root := range []string{bundledDir, userDir} {
		if root == "" {
			continue
		}
		for _, kind := range effectKinds {
			dirs, _ := os.ReadDir(filepath.Join(root, kind))
			for _, d := range dirs {
				if !d.IsDir() || strings.HasPrefix(d.Name(), ".") {
					continue
				}
				e, err := readEffect(root, kind, d.Name())
				if err != nil || seen[e.name] {
					continue
				}
				seen[e.name] = true
				e.bundled = root == bundledDir
				out = append(out, e)
			}
		}
	}
	return out
}

// readEffect loads <root>/<kind>/<dir>/effect.toml and checks that everything
// it names is a regular file inside root.
func readEffect(root, kind, dir string) (effect, error) {
	e := effect{id: kind + "/" + dir, kind: kind, path: filepath.Join(root, kind, dir, "effect.toml")}
	var source struct {
		Include struct{ Files []string }
		Effects struct {
			Preset map[string]map[string]any
		}
	}
	if !regularFile(e.path) || tooLarge(e.path) {
		return e, fmt.Errorf("%s has no effect.toml", e.id)
	}
	if _, err := toml.DecodeFile(e.path, &source); err != nil {
		return e, fmt.Errorf("%s: %w", e.id, err)
	}
	// Umbriel reads an included file whole, so anything beside the preset and
	// its includes, such as a nested include.optional, would reach the compositor unchecked.
	var tables map[string]any
	_, _ = toml.DecodeFile(e.path, &tables)
	for key := range tables {
		if key != "include" && key != "effects" {
			return e, fmt.Errorf("%s holds %s, which an effect file does not carry", e.id, key)
		}
	}
	if inc, ok := tables["include"].(map[string]any); ok {
		for key := range inc {
			if key != "files" {
				return e, fmt.Errorf("%s holds include.%s, which an effect file does not carry", e.id, key)
			}
		}
	}
	if len(source.Effects.Preset) != 1 {
		return e, fmt.Errorf("%s must define exactly one preset", e.id)
	}
	for name, preset := range source.Effects.Preset {
		e.name, e.preset = name, preset
	}
	if e.preset["kind"] != kind {
		return e, fmt.Errorf("%s is not a %s effect", e.id, kind)
	}
	// A symlinked folder can lead out of root while the path still starts with
	// it, so the resolved path is checked too.
	// within is the effect's own folder for its shaders, since only that folder
	// is installed, and the whole root for a companion it includes.
	resolve := func(name, within string) (string, error) {
		p := filepath.Join(filepath.Dir(e.path), name)
		real, err := filepath.EvalSymlinks(p)
		realWithin, withinErr := filepath.EvalSymlinks(within)
		if filepath.IsAbs(name) || !strings.HasPrefix(p, filepath.Clean(within)+string(filepath.Separator)) || !regularFile(p) ||
			err != nil || withinErr != nil || !strings.HasPrefix(real, realWithin+string(filepath.Separator)) || tooLarge(p) {
			return "", fmt.Errorf("%s names a file it does not come with: %s", e.id, name)
		}
		return p, nil
	}
	// Absolute paths keep working when the preset is written into settings.toml.
	stages := []map[string]any{e.preset}
	switch passes := e.preset["passes"].(type) {
	case []map[string]any:
		stages = append(stages, passes...)
	case []any:
		for _, p := range passes {
			if m, ok := p.(map[string]any); ok {
				stages = append(stages, m)
			}
		}
	}
	shaders := 0
	for _, stage := range stages {
		name, ok := stage["shader"].(string)
		if !ok {
			continue
		}
		p, err := resolve(name, filepath.Dir(e.path))
		if err != nil {
			return e, err
		}
		body, err := os.ReadFile(p)
		if err != nil {
			return e, err
		}
		stage["shader"] = p
		e.swaps = e.swaps || strings.Contains(string(body), "umbriel_sample_incoming")
		shaders++
	}
	if shaders == 0 {
		return e, fmt.Errorf("%s has no shader", e.id)
	}
	for _, name := range source.Include.Files {
		p, err := resolve(name, root)
		// Umbriel reads an included file whole, so only another effect's own
		// file qualifies; readEffect checks that one the same way.
		if err == nil && filepath.Base(p) != "effect.toml" {
			err = fmt.Errorf("%s includes %s, which is not an effect", e.id, name)
		}
		if err == nil && !effectFileOnly(p) {
			err = fmt.Errorf("%s includes %s, which holds more than an effect", e.id, name)
		}
		if err != nil {
			return e, err
		}
		e.include = append(e.include, p)
	}
	e.receipt = readEffectReceipt(filepath.Dir(e.path))
	return e, nil
}

// effectFileOnly reports a file holding only include.files and effects, read
// without following its includes so two effects that name each other end.
func effectFileOnly(path string) bool {
	if !regularFile(path) || tooLarge(path) {
		return false
	}
	var tables map[string]any
	if _, err := toml.DecodeFile(path, &tables); err != nil {
		return false
	}
	for key := range tables {
		if key != "include" && key != "effects" {
			return false
		}
	}
	inc, _ := tables["include"].(map[string]any)
	for key := range inc {
		if key != "files" {
			return false
		}
	}
	return true
}

func regularFile(path string) bool {
	st, err := os.Lstat(path)
	return err == nil && st.Mode().IsRegular()
}

// tooLarge reports a file bigger than any effect file, which readEffect would
// otherwise load whole.
func tooLarge(path string) bool {
	st, err := os.Stat(path)
	return err != nil || st.Size() > effectFileLimit
}

func findEffect(effects []effect, kind, name string) *effect {
	for i := range effects {
		if effects[i].kind == kind && effects[i].name == name {
			return &effects[i]
		}
	}
	return nil
}

// knownEffect reports whether Ryoku ships settings for this preset, rather
// than the user having added it from a repository.
func knownEffect(kind, name string) bool {
	for _, slot := range effectSlots {
		if slot.kind == kind && slices.Contains(slot.presets, name) {
			return true
		}
	}
	return false
}

// slotEffects lists what one setting can use: the presets made for it, in
// order, then anything the user added that draws the same way.
func slotEffects(slot effectSlot, effects []effect, keys map[string]bool) []effect {
	var out []effect
	for _, name := range slot.presets {
		if e := findEffect(effects, slot.kind, name); e != nil && (keys == nil || supportsPreset(keys, slot, name)) {
			out = append(out, *e)
		}
	}
	if keys != nil && !supportsPreset(keys, slot, "") {
		return out
	}
	var added []effect
	for _, e := range effects {
		if e.kind == slot.kind && !knownEffect(e.kind, e.name) && (slot.kind != "animation" || e.swaps == slot.swaps()) {
			added = append(added, e)
		}
	}
	sort.Slice(added, func(i, j int) bool { return added[i].name < added[j].name })
	return append(out, added...)
}

var effectLabels = map[string]string{
	"old-tv": "Old TV", "vhs": "VHS", "liquid-glass": "Liquid Glass",
	"shattered-glass": "Shattered Glass", "workspace_wipe": "Workspace Wipe",
	"workspace-iris": "Workspace Iris", "workspace-burn": "Workspace Burn",
}

func effectLabel(preset string) string {
	if label := effectLabels[preset]; label != "" {
		return label
	}
	return capitalise(strings.NewReplacer("-", " ", "_", " ", ".", " ").Replace(preset))
}

package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"

	wm "ryoku-wm"
)

const effectKeyPrefix = "wm.umbriel.effects."

// effectSlot is one setting that names a preset, and where it is written. The
// two backdrop slots are rules, so they have no table.
type effectSlot struct {
	kind, table, key string
	presets          []string
}

func (s effectSlot) swaps() bool { return s.table == "animation.workspaces" }

var openings = []string{"reveal", "shattered-glass", "old-tv", "vhs"}

var effectSlots = map[string]effectSlot{
	"border":      {"border", "effects", "border", []string{"pulse", "audio"}},
	"window":      {"window", "effects", "window", []string{"scanlines"}},
	"screen":      {"screen", "effects", "screen", []string{"vignette"}},
	"screenCast":  {"screen", "effects", "screen_cast", []string{"vignette"}},
	"cursor":      {"cursor", "effects", "cursor", []string{"glow", "trail", "trail-path"}},
	"backdrop":    {"backdrop", "", "", []string{"glass", "liquid-glass"}},
	"barBackdrop": {"backdrop", "", "", []string{"glass", "liquid-glass"}},
	"open":        {"animation", "animation.windows_in", "effect", openings},
	"close":       {"animation", "animation.windows_out", "effect", openings},
	"move":        {"animation", "animation.windows_move", "effect", []string{"squash"}},
	"workspace":   {"animation", "animation.workspaces", "effect", []string{"workspace_wipe", "workspace-iris", "workspace-burn"}},
	"layers":      {"animation", "animation.layers", "effect", openings},
	"scratchpad":  {"animation", "animation.scratchpad", "effect", openings},
}

// effectSlotOrder is the settings in the order a person meets them.
var effectSlotOrder = []string{
	"backdrop", "barBackdrop", "border", "cursor", "window", "screen", "screenCast",
	"open", "close", "move", "workspace", "layers", "scratchpad",
}

// withInstalledEffects makes each effect row offer what is installed, and
// drops the rows this build or this computer has nothing for.
func withInstalledEffects(rows []json.RawMessage, effects []effect, keys map[string]bool) ([]json.RawMessage, error) {
	glass := len(slotEffects(effectSlots["backdrop"], effects, keys)) > 0
	out := make([]json.RawMessage, 0, len(rows))
	for _, raw := range rows {
		var row map[string]json.RawMessage
		if err := json.Unmarshal(raw, &row); err != nil {
			return nil, err
		}
		var key string
		_ = json.Unmarshal(row["key"], &key)
		suffix, ours := strings.CutPrefix(key, effectKeyPrefix)
		slot, known := effectSlots[suffix]
		if !ours {
			out = append(out, raw)
			continue
		}
		if strings.HasPrefix(suffix, "glass") && !glass {
			continue
		}
		if suffix == "barBackdrop" && keys != nil && !keys["layer_rule[].backdrop_effect"] {
			continue
		}
		if known {
			found := slotEffects(slot, effects, keys)
			if len(found) == 0 {
				continue
			}
			labels := map[string]string{}
			_ = json.Unmarshal(row["optLabels"], &labels)
			opts := []string{""}
			for _, e := range found {
				opts = append(opts, e.name)
				if labels[e.name] == "" {
					labels[e.name] = effectLabel(e.name)
				}
			}
			row["opts"], _ = json.Marshal(opts)
			row["optLabels"], _ = json.Marshal(labels)
			raw, _ = json.Marshal(row)
		}
		out = append(out, raw)
	}
	return out, nil
}

// effectSettings selects the saved effects: scalar settings go into sections,
// rules and changed presets into the returned text. It runs last so workspace
// effects can select the reveal style they need.
func effectSettings(store map[string]any, effects []effect, sections map[string]map[string]string, keys map[string]bool) (string, []wm.Unhonored, map[string]bool) {
	put := func(table, key, value string) {
		if sections[table] == nil {
			sections[table] = map[string]string{}
		}
		sections[table][key] = value
	}
	tuning, unhonored, mapped := readEffectTuning(store)
	var rules strings.Builder
	files := map[string]bool{}
	written := map[string]any{}
	use := func(e *effect) {
		changed := tuning.apply(*e)
		if changed == nil {
			files[e.path] = true
			return
		}
		written[e.name] = changed
		for _, p := range e.include {
			files[p] = true
		}
	}

	for _, key := range effectSlotOrder {
		slot := effectSlots[key]
		storeKey := effectKeyPrefix + key
		v, ok := storeGet(store, storeKey)
		if !ok {
			continue
		}
		mapped[storeKey] = true
		preset, valid := v.(string)
		if !valid {
			unhonored = append(unhonored, wm.Unhonored{Key: storeKey, Reason: "Umbriel needs an effect preset name."})
			continue
		}
		if preset == "" {
			if slot.table == "effects" {
				put(slot.table, slot.key, tomlString(""))
			}
			continue
		}
		var e *effect
		if usable := slotEffects(slot, effects, keys); slices.ContainsFunc(usable, func(u effect) bool { return u.name == preset }) {
			e = findEffect(effects, slot.kind, preset)
		}
		if e == nil {
			// These settings also take a preset or pool the user wrote in user.toml.
			if slot.table == "effects" && !slices.ContainsFunc(effectKinds, func(kind string) bool { return knownEffect(kind, preset) }) {
				put(slot.table, slot.key, tomlString(preset))
			} else if findEffect(effects, slot.kind, preset) != nil && keys != nil && !supportsPreset(keys, slot, preset) {
				unhonored = append(unhonored, wm.Unhonored{Key: storeKey, Reason: "This build of Umbriel cannot use that effect."})
			} else {
				unhonored = append(unhonored, wm.Unhonored{Key: storeKey, Reason: "That effect is not installed for this setting."})
			}
			continue
		}
		use(e)
		switch {
		case key == "barBackdrop":
			fmt.Fprintf(&rules, "[[layer_rule]]\nmatch.namespace = \"^ryoku-bar$\"\nbackdrop_effect = %s\nblur_ignore_alpha = 0.01\n\n", tomlString(preset))
		case key == "backdrop":
			fmt.Fprintf(&rules, "[[window_rule]]\nbackdrop_effect = %s\n\n", tomlString(preset))
		default:
			put(slot.table, slot.key, tomlString(preset))
			if timings, ok := communityTimings[preset]; ok {
				ms := timings[0]
				if key == "close" {
					ms = timings[1]
				}
				// These timings are the starting point the effect ships
				// with. 250 ms is the seeded duration, not a choice; any
				// other saved duration, and any saved easing, stays.
				if ms != "" && (sections[slot.table]["duration_ms"] == "" || sections[slot.table]["duration_ms"] == "250") {
					put(slot.table, "duration_ms", ms)
				}
				if sections[slot.table]["curve"] == "" {
					put(slot.table, "curve", tomlString("linear"))
				}
			}
			if slot.swaps() {
				put(slot.table, "style", tomlString("reveal"))
			}
		}
	}
	for _, name := range ruleBackdrops(store) {
		if keys != nil && !supportsPreset(keys, effectSlots["backdrop"], name) {
			continue
		}
		if e := findEffect(effects, "backdrop", name); e != nil {
			use(e)
		}
	}
	// Umbriel refuses a preset defined twice, and a file included twice. An
	// included file also loads the effects it names, so a file stays in the
	// include list only when nothing it loads is written out or already loaded
	// by another included file. A file another included file already loads is
	// left out.
	byPath := map[string]*effect{}
	for i := range effects {
		byPath[effects[i].path] = &effects[i]
	}
	writeOut := func(e *effect) {
		delete(files, e.path)
		if written[e.name] == nil {
			written[e.name] = e.preset
		}
		for _, p := range e.include {
			files[p] = true
		}
	}
	for {
		changed := false
		paths := make([]string, 0, len(files))
		for path := range files {
			paths = append(paths, path)
		}
		sort.Strings(paths)
		claimed := map[string]bool{}
		for _, path := range paths {
			e := byPath[path]
			if e == nil || !files[path] {
				continue
			}
			loads := includedPresets(path, byPath)
			repeat := false
			for _, inc := range loads {
				child := byPath[inc]
				if claimed[inc] || child != nil && written[child.name] != nil {
					repeat = true
					break
				}
			}
			if repeat {
				writeOut(e)
				changed = true
				continue
			}
			for _, inc := range loads {
				claimed[inc] = true
				if files[inc] {
					delete(files, inc)
					changed = true
				}
			}
		}
		for _, e := range effects {
			if written[e.name] != nil && files[e.path] {
				delete(files, e.path)
				changed = true
			}
		}
		if !changed {
			break
		}
	}
	if len(files) != 0 {
		paths := make([]string, 0, len(files))
		for path := range files {
			paths = append(paths, tomlString(path))
		}
		sort.Strings(paths)
		put("include.optional", "files", "["+strings.Join(paths, ", ")+"]")
	}
	if len(written) != 0 {
		var presets strings.Builder
		if err := toml.NewEncoder(&presets).Encode(map[string]any{"effects": map[string]any{"preset": written}}); err != nil {
			unhonored = append(unhonored, wm.Unhonored{Key: effectKeyPrefix + "glassLook", Reason: err.Error()})
		} else {
			// The scalar effects section may already declare this parent table.
			rules.WriteString(strings.TrimPrefix(presets.String(), "[effects]\n") + "\n")
		}
	}
	return rules.String(), unhonored, mapped
}

// includedPresets lists the effect files path loads through its includes,
// not counting itself. A cycle ends at the file already seen.
func includedPresets(path string, byPath map[string]*effect) []string {
	var out []string
	seen := map[string]bool{path: true}
	var walk func(string)
	walk = func(p string) {
		e := byPath[p]
		if e == nil {
			return
		}
		for _, inc := range e.include {
			if seen[inc] {
				continue
			}
			seen[inc] = true
			out = append(out, inc)
			walk(inc)
		}
	}
	walk(path)
	return out
}

// ruleBackdrops lists the glass presets the user's own window rules name.
func ruleBackdrops(store map[string]any) []string {
	v, _ := storeGet(store, "desktop.windowRules")
	list, _ := v.([]any)
	var out []string
	for _, item := range list {
		rule, _ := item.(map[string]any)
		if name, _ := rule["value"].(string); rule["action"] == glassRule && slices.Contains(effectSlots["backdrop"].presets, name) {
			out = append(out, name)
		}
	}
	return out
}

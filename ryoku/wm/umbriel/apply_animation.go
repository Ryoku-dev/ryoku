package main

import (
	"strconv"
	"strings"

	wm "ryoku-wm"
)

// wobbleSpringCurve is the underdamped spring the neutral wobble toggle
// selects for window moves, standing in for Hyprland's overshooting wobble
// bezier. Damping below 1 overshoots once and settles.
const wobbleSpringCurve = "spring:0.65,160"

// animationSettings maps the neutral animation keys and Umbriel's exclusive
// per-kind animation rows into [animation] and its per-event tables. The
// neutral dimming keys land on the two dimming animations Umbriel has:
// unfocused windows and modal dialogs.
func animationSettings(store map[string]any) (map[string]map[string]string, []wm.Unhonored, map[string]bool) {
	sections := map[string]map[string]string{}
	mapped := map[string]bool{}
	var unhonored []wm.Unhonored

	put := func(table, key, value string) {
		if sections[table] == nil {
			sections[table] = map[string]string{}
		}
		sections[table][key] = value
	}
	value := func(key, table, out, rendered string) {
		if rendered != "" {
			put(table, out, rendered)
		} else {
			unhonored = append(unhonored, wm.Unhonored{Key: key, Reason: "Umbriel cannot express the saved value for this animation setting."})
		}
		mapped[key] = true
	}
	boolKey := func(key, table, out string) {
		if v, ok := storeGet(store, key); ok {
			value(key, table, out, tomlBool(v))
		}
	}
	choice := func(key, table, out string, allowed map[string]string) {
		if v, ok := storeGet(store, key); ok {
			rendered := ""
			if s, isStr := v.(string); isStr {
				if mappedTo, known := allowed[s]; known {
					rendered = tomlString(mappedTo)
				}
			}
			value(key, table, out, rendered)
		}
	}
	textKey := func(key, table, out string) {
		if v, ok := storeGet(store, key); ok {
			rendered := ""
			if s, isStr := v.(string); isStr && s != "" {
				rendered = tomlString(s)
			}
			value(key, table, out, rendered)
		}
	}

	// Neutral keys.
	boolKey("desktop.appearance.animations", "animation", "enabled")
	boolKey("desktop.appearance.animatedBorder", "animation.border", "enabled")
	// Wobble is both halves of the feel: an underdamped spring on window
	// moves (Hyprland's overshooting wobble curve) and Umbriel's elastic
	// drag-sheet physics while a window is dragged. The exclusive physics
	// toggle below overrides the physics half when the user set it
	// explicitly; a seeded false leaf (from an earlier defaults verb)
	// yields to this toggle instead of shadowing it.
	wobbleOn := false
	if v, ok := storeGet(store, "desktop.appearance.wobblyWindows"); ok {
		mapped["desktop.appearance.wobblyWindows"] = true
		if on, isBool := v.(bool); isBool {
			wobbleOn = on
			curve := "easeout"
			if on {
				curve = wobbleSpringCurve
			}
			put("animation.windows_move", "curve", tomlString(curve))
			put("animation.windows_drag", "physics", strconv.FormatBool(on))
		} else {
			unhonored = append(unhonored, wm.Unhonored{Key: "desktop.appearance.wobblyWindows", Reason: "Umbriel cannot express the saved value for this animation setting."})
		}
	}
	if v, ok := storeGet(store, "wm.umbriel.windowsDragPhysics"); ok {
		// A false leaf while wobble is on is the old seeded default, not a
		// choice: the toggle above already wrote the physics half.
		if b, isBool := v.(bool); isBool && !b && wobbleOn {
			mapped["wm.umbriel.windowsDragPhysics"] = true
		} else {
			value("wm.umbriel.windowsDragPhysics", "animation.windows_drag", "physics", tomlBool(v))
		}
	}
	choice("desktop.appearance.windowStyle", "animation.windows_in", "style", map[string]string{
		"pop": "popin", "slide": "slide", "gnomed": "slide", "fade": "fade", "zoom": "zoom",
	})
	choice("desktop.appearance.windowStyle", "animation.windows_out", "style", map[string]string{
		"pop": "popin", "slide": "slide", "gnomed": "slide", "fade": "fade", "zoom": "zoom",
	})
	// windowStyle feeds both tables above; keep the mapped mark from the
	// first choice only once (choice already set it).

	// Dimming. One shared strength drives both shades, as on Hyprland.
	strength := 0.5
	strengthBad := false
	if v, ok := storeGet(store, "desktop.appearance.dimStrength"); ok {
		mapped["desktop.appearance.dimStrength"] = true
		if f, isNum := v.(float64); isNum && f >= 0 && f <= 1 {
			strength = f
		} else {
			strengthBad = true
		}
	}
	dim := func(key, table string, fallback float64) {
		if v, ok := storeGet(store, key); ok {
			mapped[key] = true
			on, isBool := v.(bool)
			switch {
			case !isBool:
				unhonored = append(unhonored, wm.Unhonored{Key: key, Reason: "Umbriel cannot express the saved value for this animation setting."})
			case !on:
				// Off needs no strength, valid or otherwise.
				put(table, "dim", "0")
			case strengthBad:
				unhonored = append(unhonored, wm.Unhonored{Key: "desktop.appearance.dimStrength", Reason: "Umbriel cannot express the saved value for this animation setting."})
			default:
				s := strength
				if _, has := storeGet(store, "desktop.appearance.dimStrength"); !has {
					s = fallback
				}
				put(table, "dim", strconv.FormatFloat(s, 'f', -1, 64))
			}
		}
	}
	dim("desktop.appearance.dimInactive", "animation.dim_unfocused", 0.5)
	dim("desktop.appearance.dimModal", "animation.dialogs", 0.3)

	// Global defaults for every event.
	if v, ok := storeGet(store, "wm.umbriel.animationDurationMs"); ok {
		value("wm.umbriel.animationDurationMs", "animation", "duration_ms", boundedInt(v, 1, 10000))
	}
	textKey("wm.umbriel.animationCurve", "animation", "curve")

	// Per-kind rows. Each kind takes enabled, duration and curve; the kinds
	// with a style or a dim take their own extra field as marked.
	type kind struct {
		store, table string
		style        map[string]string
		scale        bool
		dimField     bool
		extraBool    string // TOML key for an extra bool toggle
		extraText    string // TOML key for an extra free-text field
	}
	kinds := []kind{
		{store: "windowsIn", table: "animation.windows_in", style: map[string]string{
			"popin": "popin", "zoom": "zoom", "slide": "slide", "fade": "fade", "none": "none",
		}, scale: true},
		{store: "windowsOut", table: "animation.windows_out", style: map[string]string{
			"popin": "popin", "zoom": "zoom", "slide": "slide", "fade": "fade",
		}, scale: true},
		{store: "windowsMove", table: "animation.windows_move"},
		{store: "windowsResize", table: "animation.windows_resize"},
		{store: "windowsOpacity", table: "animation.windows_opacity"},
		{store: "workspaces", table: "animation.workspaces", style: map[string]string{
			"slide": "slide", "reveal": "reveal",
		}},
		{store: "overview", table: "animation.overview", extraText: "workspace_curve"},
		{store: "scratchpad", table: "animation.scratchpad", dimField: true, extraBool: "blur"},
		{store: "dialogs", table: "animation.dialogs", dimField: true},
		{store: "border", table: "animation.border"},
		{store: "dimUnfocused", table: "animation.dim_unfocused", dimField: true},
		{store: "layers", table: "animation.layers"},
	}
	// Stores seeded by an earlier defaults verb carry anim curve/style
	// leaves at their seed values, which would shadow the neutral wobble
	// and window-style writers above when this loop overwrites their keys.
	// A leaf still holding its seed value yields to the neutral writer; a
	// value the user actually chose (anything else) still wins.
	neutralWritten := map[string]bool{}
	for table, values := range sections {
		for key := range values {
			neutralWritten[table+"."+key] = true
		}
	}
	guarded := func(storeKey, table, out, rendered, seed string) {
		if seed != "" && neutralWritten[table+"."+out] {
			if raw, ok := storeGet(store, storeKey); ok {
				if s, isStr := raw.(string); isStr && s == seed {
					mapped[storeKey] = true
					return
				}
			}
		}
		value(storeKey, table, out, rendered)
	}
	renderChoice := func(v any, allowed map[string]string) string {
		if s, isStr := v.(string); isStr {
			if mappedTo, known := allowed[s]; known {
				return tomlString(mappedTo)
			}
		}
		return ""
	}
	renderText := func(v any) string {
		if s, isStr := v.(string); isStr && s != "" {
			return tomlString(s)
		}
		return ""
	}
	// A saved draft carries every provider default, so an exclusive leaf
	// still holding its default must not undo a neutral choice (dimming
	// toggles, the animated-border toggle) already written to the same key.
	yieldsToNeutral := func(storeKey, table, out string, seed any) bool {
		if !neutralWritten[table+"."+out] {
			return false
		}
		raw, ok := storeGet(store, storeKey)
		if !ok || raw != seed {
			return false
		}
		mapped[storeKey] = true
		return true
	}
	dimSeed := map[string]any{"dimUnfocused": float64(0), "dialogs": 0.3, "scratchpad": float64(0)}
	for _, k := range kinds {
		base := "wm.umbriel.anim." + k.store
		if !yieldsToNeutral(base+".enabled", k.table, "enabled", true) {
			boolKey(base+".enabled", k.table, "enabled")
		}
		// A spring curve sets its own length, so a duration written beside
		// it is dead config the validator warns about; skip it.
		springCurve := false
		if v, ok := storeGet(store, base+".curve"); ok {
			seed := ""
			if k.store == "windowsMove" {
				seed = "easeout"
			}
			rendered := renderText(v)
			if strings.HasPrefix(strings.TrimSpace(strings.Trim(rendered, `" `)), "spring:") {
				springCurve = true
			}
			guarded(base+".curve", k.table, "curve", rendered, seed)
		}
		if k.store == "windowsMove" && neutralWritten["animation.windows_move.curve"] {
			if current := sections["animation.windows_move"]["curve"]; strings.Contains(current, "spring:") {
				springCurve = true
			}
		}
		if v, ok := storeGet(store, base+".durationMs"); ok {
			if springCurve {
				mapped[base+".durationMs"] = true
			} else {
				value(base+".durationMs", k.table, "duration_ms", boundedInt(v, 1, 10000))
			}
		}
		if k.style != nil {
			if v, ok := storeGet(store, base+".style"); ok {
				seed := ""
				if k.store == "windowsIn" || k.store == "windowsOut" {
					seed = "popin"
				}
				guarded(base+".style", k.table, "style", renderChoice(v, k.style), seed)
			}
		}
		if k.scale {
			if v, ok := storeGet(store, base+".scale"); ok {
				value(base+".scale", k.table, "scale", boundedNumber(v, 0.1, 1))
			}
		}
		if k.dimField {
			if v, ok := storeGet(store, base+".dim"); ok && !yieldsToNeutral(base+".dim", k.table, "dim", dimSeed[k.store]) {
				value(base+".dim", k.table, "dim", boundedNumber(v, 0, 1))
			}
		}
		if k.extraBool != "" {
			boolKey(base+".blur", k.table, k.extraBool)
		}
		if k.extraText != "" {
			textKey(base+".workspaceCurve", k.table, k.extraText)
		}
	}

	return sections, unhonored, mapped
}

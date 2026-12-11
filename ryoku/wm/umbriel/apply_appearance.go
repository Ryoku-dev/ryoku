package main

import (
	"regexp"
	"strconv"
	"strings"

	wm "ryoku-wm"
)

// appearanceSettings maps the neutral appearance store to Umbriel's blur,
// border, corner, shadow and colour config. Keys Umbriel cannot express are
// reported unhonoured with a full sentence and marked consumed, so the
// generic unconsumed report does not repeat them.
func appearanceSettings(store map[string]any) (map[string]map[string]string, []wm.Unhonored, map[string]bool) {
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
			unhonored = append(unhonored, wm.Unhonored{Key: key, Reason: "Umbriel cannot express the saved value for this appearance setting."})
		}
		mapped[key] = true
	}
	intKey := func(key, table, out string, lo, hi int) {
		if v, ok := storeGet(store, key); ok {
			value(key, table, out, boundedInt(v, float64(lo), float64(hi)))
		}
	}
	boolKey := func(key, table, out string) {
		if v, ok := storeGet(store, key); ok {
			value(key, table, out, tomlBool(v))
		}
	}
	unsupported := func(key, reason string) {
		if _, ok := storeGet(store, key); ok {
			unhonored = append(unhonored, wm.Unhonored{Key: key, Reason: reason})
			mapped[key] = true
		}
	}

	// Blur. Vibrancy is a saturation boost on Hyprland; Umbriel's saturation
	// multiplier starts at 1.0, so the boost adds to it.
	boolKey("desktop.appearance.blurEnabled", "appearance.blur", "enabled")
	intKey("desktop.appearance.blurSize", "appearance.blur", "radius", 0, 100)
	intKey("desktop.appearance.blurPasses", "appearance.blur", "passes", 0, 8)
	boolKey("desktop.appearance.blurNewOptimizations", "appearance.blur", "optimized")
	if v, ok := storeGet(store, "desktop.appearance.blurNoise"); ok {
		value("desktop.appearance.blurNoise", "appearance.blur", "noise", boundedNumber(v, 0, 1))
	}
	if v, ok := storeGet(store, "desktop.appearance.blurBrightness"); ok {
		value("desktop.appearance.blurBrightness", "appearance.blur", "brightness", boundedNumber(v, 0, 2))
	}
	if v, ok := storeGet(store, "desktop.appearance.blurContrast"); ok {
		value("desktop.appearance.blurContrast", "appearance.blur", "contrast", boundedNumber(v, 0, 2))
	}
	if v, ok := storeGet(store, "desktop.appearance.blurVibrancy"); ok {
		rendered := ""
		if f, isNum := v.(float64); isNum && f >= 0 && f <= 1 {
			rendered = strconv.FormatFloat(1+f, 'f', -1, 64)
		}
		value("desktop.appearance.blurVibrancy", "appearance.blur", "saturation", rendered)
	}
	unsupported("desktop.appearance.blurIgnoreOpacity", "Umbriel sets the blur alpha cutoff per window rule, so there is no global switch for it.")
	unsupported("desktop.appearance.blurPopups", "Umbriel sets popup blur per window or layer rule, with no global switch.")
	unsupported("desktop.appearance.blurSpecial", "Umbriel has no separate blur for the special workspace.")
	unsupported("desktop.appearance.blurXray", "Umbriel has no Xray see-through blur; a backdrop effect preset is per window rule.")
	unsupported("desktop.appearance.blurVibrancyDarkness", "Umbriel has no vibrancy darkness setting.")

	// Border and corners. The static colours are the pinned-border values;
	// when the border follows the palette, the borderColors act regenerates
	// this same section with the palette colours in their place.
	intKey("desktop.appearance.borderSize", "appearance", "border_width", 0, 100)
	intKey("desktop.appearance.rounding", "appearance", "corner_radius", 0, 100)
	for _, tc := range []struct{ key, out string }{
		{"desktop.appearance.activeBorder", "focused"},
		{"desktop.appearance.inactiveBorder", "unfocused"},
		{"desktop.appearance.shadowColor", "shadow"},
	} {
		if v, ok := storeGet(store, tc.key); ok {
			value(tc.key, colorsTable(tc.out), tc.out, tomlColor(v))
		}
	}
	if _, ok := storeGet(store, "desktop.appearance.borderFollowsPalette"); ok {
		// Gate only: read by the borderColors act, never rendered itself.
		mapped["desktop.appearance.borderFollowsPalette"] = true
	}
	unsupported("desktop.appearance.borderAngleSpeed", "Umbriel border animation has no spin speed setting.")
	unsupported("desktop.appearance.borderPartOfWindow", "Umbriel borders always count in the layout spacing.")
	unsupported("desktop.appearance.roundingPower", "Umbriel corners are a plain radius, with no power curve.")

	// Title bar. The store has one on/off switch; Umbriel's own mode is a
	// larger enum, so the toggle writes the two modes that match it.
	if v, ok := storeGet(store, "desktop.appearance.titleBars"); ok {
		rendered := ""
		if on, isBool := v.(bool); isBool {
			if on {
				rendered = tomlString("on")
			} else {
				rendered = tomlString("off")
			}
		}
		value("desktop.appearance.titleBars", "appearance.title_bar", "mode", rendered)
	}

	// Shadow. Umbriel softness is the range the Hub calls shadow range.
	boolKey("desktop.appearance.shadowEnabled", "appearance.shadow", "enabled")
	intKey("desktop.appearance.shadowRange", "appearance.shadow", "softness", 0, 200)
	intKey("desktop.appearance.shadowOffsetX", "appearance.shadow", "offset_x", -200, 200)
	intKey("desktop.appearance.shadowOffsetY", "appearance.shadow", "offset_y", -200, 200)
	unsupported("desktop.appearance.shadowSpread", "Umbriel shadows have no spread setting.")
	unsupported("desktop.appearance.shadowPower", "Umbriel shadows have no render power setting.")
	unsupported("desktop.appearance.shadowSharp", "Umbriel shadows have no sharpness setting.")
	unsupported("desktop.appearance.shadowScale", "Umbriel shadows have no scale setting.")

	// Fullscreen translucency is all-or-nothing on Umbriel: with opaque
	// fullscreen off, window rules decide each window's opacity.
	if v, ok := storeGet(store, "desktop.appearance.fullscreenOpacity"); ok {
		f, isNum := v.(float64)
		switch {
		case isNum && f == 1:
			put("appearance", "opaque_fullscreen", "true")
		case isNum && f >= 0 && f < 1:
			put("appearance", "opaque_fullscreen", "false")
			unhonored = append(unhonored, wm.Unhonored{Key: "desktop.appearance.fullscreenOpacity", Reason: "Umbriel cannot set one global fullscreen opacity; with opaque fullscreen off, each window rule decides."})
		default:
			unhonored = append(unhonored, wm.Unhonored{Key: "desktop.appearance.fullscreenOpacity", Reason: "Umbriel cannot express the saved value for this appearance setting."})
		}
		mapped["desktop.appearance.fullscreenOpacity"] = true
	}

	if v, ok := storeGet(store, "wm.umbriel.dragOpacity"); ok {
		value("wm.umbriel.dragOpacity", "appearance", "drag_opacity", boundedNumber(v, 0, 1))
	}
	unsupported("desktop.appearance.glowEnabled", "Umbriel window glow is a border effect preset, not a plain setting.")
	unsupported("desktop.appearance.glowRange", "Umbriel window glow is a border effect preset, not a plain setting.")
	unsupported("desktop.appearance.glowColor", "Umbriel window glow is a border effect preset, not a plain setting.")
	unsupported("desktop.appearance.dimAround", "Umbriel has no dim-around setting.")
	unsupported("desktop.appearance.dimSpecial", "Umbriel has no special-workspace dimming setting.")
	return sections, unhonored, mapped
}

// colorsTable is the TOML table border and shadow colours live in.
func colorsTable(role string) string {
	if role == "shadow" {
		return "colors"
	}
	return "colors.border"
}

var hexColorPattern = regexp.MustCompile(`^#?[0-9a-fA-F]{6}([0-9a-fA-F]{2})?$`)

// tomlColor renders a stored #rrggbb or #rrggbbaa colour for Umbriel, adding
// the leading # pickers sometimes drop. Anything else renders empty so the
// caller reports it.
func tomlColor(v any) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	s = strings.TrimSpace(s)
	if !hexColorPattern.MatchString(s) {
		return ""
	}
	if !strings.HasPrefix(s, "#") {
		s = "#" + s
	}
	return tomlString(s)
}

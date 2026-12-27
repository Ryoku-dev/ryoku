package main

import (
	"math"
	"slices"
	"strconv"
	"strings"
)

// configKeysForRules is the installed build's schema. Tests replace it.
var configKeysForRules = effectConfigKeys

// windowRuleAction is one neutral window-rule action and the Umbriel rule
// properties it renders. A nil render result means the action cannot carry
// the saved value; actions with no Umbriel equivalent are absent from the
// table entirely, so the Hub never offers them and a stored rule using one
// is reported instead of silently dropped.
type windowRuleAction struct {
	id     string
	render func(value string) []string
}

func flagProps(spec string) func(string) []string {
	return func(string) []string { return []string{spec} }
}

// parseWxH reads a "WxH" pair tolerating x, ×, * , space and comma
// separators, as the other providers accept. ok is false when either axis
// is missing or unparsable.
func parseWxH(v string) (w, h int, ok bool) {
	s := strings.NewReplacer("×", "x", "*", "x").Replace(strings.TrimSpace(v))
	var parts []string
	if strings.Contains(s, "x") {
		parts = strings.Split(s, "x")
	} else if strings.Contains(s, ",") {
		parts = strings.Split(s, ",")
	} else {
		parts = strings.Fields(s)
	}
	if len(parts) != 2 {
		return 0, 0, false
	}
	w, errW := strconv.Atoi(strings.TrimSpace(parts[0]))
	h, errH := strconv.Atoi(strings.TrimSpace(parts[1]))
	if errW != nil || errH != nil {
		return 0, 0, false
	}
	return w, h, true
}

var windowRuleActions = []windowRuleAction{
	{id: "float", render: flagProps("default_floating = true")},
	{id: "tile", render: flagProps("default_floating = false")},
	{id: "pin", render: flagProps("default_pinned = true")},
	{id: "fullscreen", render: flagProps("default_fullscreen = true")},
	{id: "maximize", render: flagProps("default_maximize = true")},
	{id: "center", render: func(string) []string {
		return []string{
			"default_floating = true",
			`default_position = { anchor = "center" }`,
		}
	}},
	{id: "norounding", render: flagProps("corner_radius = 0")},
	{id: "noborder", render: flagProps("border_width = 0")},
	{id: "noshadow", render: flagProps("shadow = false")},
	{id: "blur", render: flagProps("blur = true")},
	{id: "noblur", render: flagProps("blur = false")},
	{id: glassRule, render: func(v string) []string {
		keys := configKeysForRules()
		// Turning glass off still writes backdrop_effect, which an older
		// build does not have.
		if keys != nil && !keys["window_rule[].backdrop_effect"] {
			return nil
		}
		if v == "off" {
			return []string{`backdrop_effect = "off"`}
		}
		e := findEffect(installedEffects(bundledEffectsDir(), userEffectsDir()), "backdrop", v)
		if e == nil || !knownEffect("backdrop", v) {
			return nil
		}
		if keys != nil && !supportsPreset(keys, effectSlots["backdrop"], v) {
			return nil
		}
		return []string{"backdrop_effect = " + tomlString(v)}
	}},
	{id: "nodim", render: flagProps("dim_behind = 0.0")},
	{id: "nofocus", render: flagProps("default_focused = false")},
	{id: "blockout", render: flagProps("block_capture = true")},
	{id: "opacity", render: func(v string) []string {
		f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < 0 || f > 1 {
			return nil
		}
		return []string{"opacity = " + strconv.FormatFloat(f, 'f', -1, 64)}
	}},
	{id: "workspace", render: func(v string) []string {
		v = strings.TrimSpace(v)
		if v == "" {
			return nil
		}
		if n, err := strconv.Atoi(v); err == nil && n >= 1 && n <= 64 {
			return []string{"default_workspace = " + strconv.Itoa(n)}
		}
		return []string{"default_workspace = " + tomlString(v)}
	}},
	{id: "size", render: func(v string) []string {
		w, h, ok := parseWxH(v)
		if !ok {
			return nil
		}
		var fields []string
		if w > 0 {
			fields = append(fields, "width = "+strconv.Itoa(w))
		}
		if h > 0 {
			fields = append(fields, "height = "+strconv.Itoa(h))
		}
		if len(fields) == 0 {
			return nil
		}
		return []string{"default_floating_size_px = { " + strings.Join(fields, ", ") + " }"}
	}},
	{id: "move", render: func(v string) []string {
		x, y, ok := parseWxH(v)
		if !ok {
			return nil
		}
		return []string{`default_position = { anchor = "top_left", x = ` + strconv.Itoa(x) + ", y = " + strconv.Itoa(y) + " }"}
	}},
	{id: "columnwidth", render: func(v string) []string {
		f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil {
			f = 0.5
		}
		if math.IsNaN(f) || math.IsInf(f, 0) || f < 0.1 || f > 4 {
			return nil
		}
		return []string{"default_scrolling_extent = " + strconv.FormatFloat(f, 'f', -1, 64)}
	}},
}

// glassRule picks the glass behind one app's windows.
const glassRule = "glass"

var windowRuleActionIDs []string

// offeredRuleActions leaves out the glass rule on a build without glass.
func offeredRuleActions(keys map[string]bool) []string {
	if supportsPreset(keys, effectSlots["backdrop"], "") {
		return windowRuleActionIDs
	}
	return slices.DeleteFunc(slices.Clone(windowRuleActionIDs), func(id string) bool { return id == glassRule })
}

func init() {
	for _, a := range windowRuleActions {
		windowRuleActionIDs = append(windowRuleActionIDs, a.id)
	}
}

func lookupWindowRuleAction(id string) (windowRuleAction, bool) {
	for _, a := range windowRuleActions {
		if a.id == id {
			return a, true
		}
	}
	return windowRuleAction{}, false
}

// appOverrideFields are the desktop.appOverrides fields the Umbriel writer
// renders, in Hub catalogue order. It is a superset of niri's: Umbriel rules
// carry a per-window shadow switch niri cannot write from the store.
var appOverrideFields = []string{"opacity", "rounding", "borderSize", "blur", "shadow"}

package main

import (
	"math"
	"strconv"

	wm "ryoku-wm"
)

// wmSettings maps Umbriel's exclusive settings and the neutral focus row into
// its config. Rows without a writer stay unhonoured with a full sentence.
func wmSettings(store map[string]any) (map[string]map[string]string, []wm.Unhonored, map[string]bool) {
	sections := map[string]map[string]string{}
	mapped := map[string]bool{}
	put := func(table, key, value string) {
		if sections[table] == nil {
			sections[table] = map[string]string{}
		}
		sections[table][key] = value
	}
	var unhonored []wm.Unhonored
	// value writes a rendered setting, or reports an invalid saved value.
	value := func(key, table, out, rendered string) {
		if rendered != "" {
			put(table, out, rendered)
		} else {
			unhonored = append(unhonored, wm.Unhonored{Key: key, Reason: "Umbriel cannot express the saved value for this setting."})
		}
		mapped[key] = true
	}

	if v, ok := storeGet(store, "wm.umbriel.warpMouseToFocus"); ok {
		value("wm.umbriel.warpMouseToFocus", "input.cursor", "follows_focus", tomlBool(v))
	}
	if v, ok := storeGet(store, "wm.umbriel.focusFollowsMouseScroll"); ok {
		value("wm.umbriel.focusFollowsMouseScroll", "input.focus", "follows_mouse_max_scroll", boundedNumber(v, 0, 100))
	}
	if v, ok := storeGet(store, "wm.umbriel.workspaceAutoBackAndForth"); ok {
		value("wm.umbriel.workspaceAutoBackAndForth", "workspaces", "back_and_forth", tomlBool(v))
	}
	if v, ok := storeGet(store, "wm.umbriel.modKey"); ok {
		s, _ := v.(string)
		switch s {
		case "Super", "Alt", "Ctrl", "Shift":
			s = tomlString(s)
		default:
			s = ""
		}
		value("wm.umbriel.modKey", "general", "mod_key", s)
	}
	if v, ok := storeGet(store, "wm.umbriel.dndEdgeViewScrollTriggerWidth"); ok {
		value("wm.umbriel.dndEdgeViewScrollTriggerWidth", "input.drag_edge_scroll", "trigger_zone", boundedNumber(v, 1, 1000))
	}
	if v, ok := storeGet(store, "wm.umbriel.dndEdgeViewScrollDelayMs"); ok {
		value("wm.umbriel.dndEdgeViewScrollDelayMs", "input.drag_edge_scroll", "delay_ms", boundedInt(v, 0, 10000))
	}
	if v, ok := storeGet(store, "wm.umbriel.dndEdgeViewScrollMaxSpeed"); ok {
		value("wm.umbriel.dndEdgeViewScrollMaxSpeed", "input.drag_edge_scroll", "max_speed", boundedNumber(v, 1, 100000))
	}

	// 1 follows the pointer; 0 and 2 are click focus, as on niri. Umbriel
	// spells that as its follows_mouse mode: sloppy follows without raising,
	// off never follows. Umbriel has no mode where focus never moves on
	// click, so 3 is reported. A value of the wrong type is reported too: a
	// failed assertion yields 0, which would otherwise be read as click
	// focus and written silently.
	if v, ok := storeGet(store, "desktop.input.followMouse"); ok {
		f, isNum := v.(float64)
		switch {
		case isNum && (f == 0 || f == 1 || f == 2):
			mode := "off"
			if f == 1 {
				mode = "sloppy"
			}
			put("input.focus", "follows_mouse", tomlString(mode))
		default:
			unhonored = append(unhonored, wm.Unhonored{Key: "desktop.input.followMouse", Reason: "Umbriel's focus either follows the pointer or moves to a window you click."})
		}
		mapped["desktop.input.followMouse"] = true
	}

	return sections, unhonored, mapped
}

// boundedNumber renders a number only when it is a finite value in the
// compositor's documented range; otherwise it reports the setting unhonoured.
func boundedNumber(v any, lo, hi float64) string {
	f, ok := v.(float64)
	if !ok || math.IsNaN(f) || math.IsInf(f, 0) || f < lo || f > hi {
		return ""
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

// boundedInt is boundedNumber for a key Umbriel reads as an integer.
func boundedInt(v any, lo, hi float64) string {
	if f, ok := v.(float64); !ok || f != math.Trunc(f) {
		return ""
	}
	return boundedNumber(v, lo, hi)
}

func tomlBool(v any) string {
	if b, ok := v.(bool); ok {
		return strconv.FormatBool(b)
	}
	return ""
}

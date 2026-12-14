package main

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	wm "ryoku-wm"
)

// inputSettings maps the neutral Mouse and touchpad store to Umbriel's input
// config. It returns the TOML fragment, the rows that cannot be honoured, and
// the store keys it consumed so apply does not report them twice.
func inputSettings(store map[string]any) (map[string]map[string]string, []wm.Unhonored, map[string]bool) {
	sections := map[string]map[string]string{}
	mapped := map[string]bool{}
	var unhonored []wm.Unhonored

	put := func(table, key, value string) {
		if sections[table] == nil {
			sections[table] = map[string]string{}
		}
		sections[table][key] = value
	}
	val := func(key string) (any, bool) { return storeGet(store, key) }
	consume := func(key, table, out string, format func(any) string) {
		if v, ok := val(key); ok {
			if rendered := format(v); rendered != "" {
				put(table, out, rendered)
			} else {
				unhonored = append(unhonored, wm.Unhonored{Key: key, Reason: "Umbriel cannot express the saved value for this input setting."})
			}
			mapped[key] = true
		}
	}
	// boundedNum validates an integer setting against the compositor's range.
	boundedNum := func(v any, lo, hi float64) string {
		f, ok := v.(float64)
		if !ok || math.IsNaN(f) || math.IsInf(f, 0) || f != math.Trunc(f) || f < lo || f > hi {
			return ""
		}
		return strconv.Itoa(int(f))
	}
	boolean := func(v any) string {
		if b, ok := v.(bool); ok {
			return strconv.FormatBool(b)
		}
		return ""
	}
	quoted := func(v any) string {
		if s, ok := v.(string); ok {
			return tomlString(s)
		}
		return ""
	}

	// Keyboard. The Hub composes layout, style and options into these three
	// strings; Umbriel accepts them verbatim, including a comma-separated layout
	// list and the grp:* switch option. The repeat and Num Lock rows are plain
	// scalars.
	consume("desktop.input.kbLayout", "input.keyboard", "layout", quoted)
	consume("desktop.input.kbVariant", "input.keyboard", "variant", quoted)
	consume("desktop.input.kbOptions", "input.keyboard", "options", quoted)
	consume("desktop.input.repeatRate", "input.keyboard", "repeat_rate", func(v any) string { return boundedNum(v, 0, 1000) })
	consume("desktop.input.repeatDelay", "input.keyboard", "repeat_delay", func(v any) string { return boundedNum(v, 0, 10000) })
	consume("desktop.input.numlockByDefault", "input.keyboard", "numlock_toggle", boolean)

	// Mouse.
	sensitivity := func(v any) string {
		f, ok := v.(float64)
		if !ok || math.IsNaN(f) || math.IsInf(f, 0) || f < -1 || f > 1 {
			return ""
		}
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	consume("desktop.input.sensitivity", "input.mouse", "sensitivity", sensitivity)
	// The touchpad has its own speed when the store carries one; otherwise
	// it follows the mouse sensitivity, as on niri. A null touch sensitivity
	// is the store's unset marker, so it falls back silently.
	touchSensitivityKey := "desktop.input.sensitivity"
	if v, ok := val("desktop.input.touchSensitivity"); ok && v != nil {
		touchSensitivityKey = "desktop.input.touchSensitivity"
	} else if ok {
		mapped["desktop.input.touchSensitivity"] = true
	}
	consume(touchSensitivityKey, "input.touchpad", "sensitivity", sensitivity)
	if v, ok := val("desktop.input.accelProfile"); ok {
		s, isStr := v.(string)
		if s == "flat" || s == "adaptive" {
			put("input.mouse", "accel_profile", quoted(v))
			put("input.touchpad", "accel_profile", quoted(v))
		} else if !isStr || s != "" {
			unhonored = append(unhonored, wm.Unhonored{Key: "desktop.input.accelProfile", Reason: "Umbriel cannot express the saved acceleration profile."})
		}
		mapped["desktop.input.accelProfile"] = true
	}
	consume("desktop.input.leftHanded", "input.mouse", "left_handed", boolean)
	consume("desktop.input.leftHanded", "input.touchpad", "left_handed", boolean)
	consume("desktop.input.mouseNaturalScroll", "input.mouse", "natural_scroll", boolean)
	consume("desktop.input.middleClickPaste", "input", "middle_click_paste", boolean)

	// Touchpad. The on/off row is driven by the input.touchpad action, which
	// writes touchpad.toml, so apply leaves that key alone.
	consume("desktop.input.tapToClick", "input.touchpad", "tap", boolean)
	consume("desktop.input.tapAndDrag", "input.touchpad", "tap_and_drag", boolean)
	consume("desktop.input.disableWhileTyping", "input.touchpad", "disable_while_typing", boolean)
	consume("desktop.input.mouseScrollFactor", "input.mouse", "scroll_factor", func(v any) string {
		f, ok := v.(float64)
		if !ok || math.IsNaN(f) || math.IsInf(f, 0) || f < 0.1 || f > 10 {
			return ""
		}
		return strconv.FormatFloat(f, 'f', -1, 64)
	})
	consume("desktop.input.touchScrollFactor", "input.touchpad", "scroll_factor", func(v any) string {
		f, ok := v.(float64)
		if !ok || math.IsNaN(f) || math.IsInf(f, 0) || f < 0.1 || f > 10 {
			return ""
		}
		return strconv.FormatFloat(f, 'f', -1, 64)
	})
	if v, ok := val("desktop.input.clickfinger"); ok {
		if b, ok := v.(bool); ok {
			if b {
				put("input.touchpad", "click_method", `"clickfinger"`)
			} else {
				put("input.touchpad", "click_method", `"button_areas"`)
			}
			mapped["desktop.input.clickfinger"] = true
		}
	}

	// Touchpad natural scrolling owns the Umbriel key. A separate gesture invert
	// would need another key, so it is reported unhonoured below.
	consume("desktop.input.naturalScroll", "input.touchpad", "natural_scroll", boolean)

	// Pointer.
	consume("desktop.cursor.hideOnKeyPress", "input.cursor", "hide_when_typing", boolean)
	consume("desktop.cursor.theme", "input.cursor", "theme", func(v any) string {
		s, ok := v.(string)
		if !ok {
			return ""
		}
		return tomlString(wm.ResolveCursorTheme(s))
	})
	consume("desktop.cursor.size", "input.cursor", "size", func(v any) string { return boundedNum(v, 1, 512) })
	if v, ok := val("desktop.cursor.inactiveTimeout"); ok {
		if f, ok := v.(float64); ok && !math.IsNaN(f) && !math.IsInf(f, 0) && f >= 0 && f <= 3600000 {
			put("input.cursor", "hide_timeout_ms", strconv.Itoa(int(f*1000+0.5)))
		} else {
			unhonored = append(unhonored, wm.Unhonored{Key: "desktop.cursor.inactiveTimeout", Reason: "Umbriel cannot express the saved cursor timeout."})
		}
		mapped["desktop.cursor.inactiveTimeout"] = true
	}

	// Exclusive input rows: per-device behaviour, tablet and touch pins, the
	// rest of the cursor and focus tables, and drag behaviour.
	seg := func(allowed ...string) func(any) string {
		return func(v any) string {
			s, ok := v.(string)
			if !ok {
				return ""
			}
			for _, a := range allowed {
				if s == a {
					return tomlString(s)
				}
			}
			return ""
		}
	}
	consume("wm.umbriel.keyboard.trackLayout", "input.keyboard", "track_layout", seg("global", "window"))
	consume("wm.umbriel.touchpad.dragLock", "input.touchpad", "drag_lock", seg("off", "timeout", "sticky"))
	consume("wm.umbriel.touchpad.scrollMethod", "input.touchpad", "scroll_method", seg("two_finger", "edge", "none"))
	consume("wm.umbriel.touchpad.tapButtonMap", "input.touchpad", "tap_button_map", seg("left_right_middle", "left_middle_right"))
	consume("wm.umbriel.touchpad.disableOnExternalMouse", "input.touchpad", "disable_on_external_mouse", boolean)
	consume("wm.umbriel.mouseScrollButtonLock", "input.mouse", "scroll_button_lock", boolean)
	// An empty scroll button means no button scrolling, so it writes nothing
	// rather than an invalid enum.
	if v, ok := val("wm.umbriel.mouseScrollButton"); ok {
		mapped["wm.umbriel.mouseScrollButton"] = true
		if s, isStr := v.(string); isStr && s == "" {
			// Unset by design.
		} else if rendered := seg("MouseLeft", "MouseRight", "MouseMiddle", "MouseBack", "MouseForward")(v); rendered != "" {
			put("input.mouse", "scroll_button", rendered)
		} else {
			unhonored = append(unhonored, wm.Unhonored{Key: "wm.umbriel.mouseScrollButton", Reason: "Umbriel cannot express the saved value for this input setting."})
		}
	}
	consume("wm.umbriel.tabletEnabled", "input.tablet", "enabled", boolean)
	consume("wm.umbriel.tabletMapToOutput", "input.tablet", "map_to_output", quoted)
	consume("wm.umbriel.tabletLeftHanded", "input.tablet", "left_handed", boolean)
	consume("wm.umbriel.touchEnabled", "input.touch", "enabled", boolean)
	consume("wm.umbriel.touchMapToOutput", "input.touch", "map_to_output", quoted)
	consume("wm.umbriel.cursorHardwareCursor", "input.cursor", "hardware_cursor", boolean)
	consume("wm.umbriel.cursorWarpOnOpen", "input.cursor", "warp_on_open", boolean)
	consume("wm.umbriel.cursorHideOnTouch", "input.cursor", "hide_on_touch", boolean)
	consume("wm.umbriel.focusHoverRaises", "input.focus", "hover_raises", boolean)
	consume("wm.umbriel.focusHoverRaiseDelayMs", "input.focus", "hover_raise_delay_ms", func(v any) string { return boundedNum(v, 0, 10000) })
	consume("wm.umbriel.focusRefocusRaises", "input.focus", "refocus_raises", boolean)
	consume("wm.umbriel.dndEdgeScrollEnabled", "input.drag_edge_scroll", "enabled", boolean)
	consume("wm.umbriel.clientWindowDrag", "input", "client_window_drag", boolean)
	consume("wm.umbriel.windowDragToggle", "input", "window_drag_toggle", seg("none", "floating", "pinned"))
	consume("wm.umbriel.modRightDoubleClick", "input", "mod_right_double_click", seg("none", "maximize"))
	consume("wm.umbriel.tiledEdgeResize", "input", "tiled_edge_resize", boolean)
	consume("desktop.appearance.resizeOnBorder", "input", "tiled_edge_resize", boolean)
	consume("wm.umbriel.x11InputAllow", "input", "x11_input_allow", boolean)

	// Touchpad gestures. The Hub list carries the user's rows; the older
	// swipe toggles are the fallback shape when no list is saved, as on
	// Hyprland. Umbriel gestures only switch workspaces or open an
	// overview, so other Hub actions are reported per row.
	setGesture := func(fingers int, direction, action string) {
		word := "three"
		if fingers == 4 {
			word = "four"
		}
		put("input.touchpad.gestures."+word+"_finger", direction, tomlString(action))
	}
	gestureDirs := map[string]bool{"up": true, "down": true, "left": true, "right": true}
	gesturesPresent := false
	if gv, ok := val("desktop.input.gestures"); ok {
		// An empty list falls back to the swipe toggles, as the Hub's own
		// list reader does.
		if l, isList := gv.([]any); !isList || len(l) > 0 {
			gesturesPresent = true
		}
	}
	if gesturesPresent {
		mapped["desktop.input.gestures"] = true
		// The list replaces the swipe toggles, as on Hyprland, so the
		// toggle keys count as consumed by it.
		for _, k := range []string{"desktop.input.workspaceSwipe", "desktop.input.swipeFingers"} {
			if _, ok := val(k); ok {
				mapped[k] = true
			}
		}
		list, isList := storeGetAny(store, "desktop.input.gestures")
		if !isList {
			unhonored = append(unhonored, wm.Unhonored{Key: "desktop.input.gestures", Reason: "A saved gesture list is not one Umbriel can read."})
		}
		if isList {
			gestureActions := map[string]string{
				"workspace": "workspaces", "overview": "overview", "overview_spread": "overview_spread",
			}
			for i, item := range list {
				entry, isMap := item.(map[string]any)
				if !isMap {
					unhonored = append(unhonored, wm.Unhonored{Key: fmt.Sprintf("desktop.input.gestures[%d]", i), Reason: "A saved gesture is not one Umbriel can read."})
					continue
				}
				if off, isBool := entry["enabled"].(bool); isBool && !off {
					continue
				}
				fingers := 0
				if f, isNum := entry["fingers"].(float64); isNum && (f == 3 || f == 4) {
					fingers = int(f)
				}
				direction, _ := entry["direction"].(string)
				action, _ := gestureActions[func() string { s, _ := entry["action"].(string); return s }()]
				dirs := []string{direction}
				switch direction {
				case "horizontal":
					dirs = []string{"left", "right"}
				case "vertical":
					dirs = []string{"up", "down"}
				}
				validDir := true
				for _, d := range dirs {
					if !gestureDirs[d] {
						validDir = false
					}
				}
				if (fingers != 3 && fingers != 4) || !validDir || action == "" {
					unhonored = append(unhonored, wm.Unhonored{Key: fmt.Sprintf("desktop.input.gestures[%d]", i), Reason: "Umbriel touchpad gestures only switch workspaces or open the overview, so this gesture cannot be carried over."})
					continue
				}
				for _, d := range dirs {
					setGesture(fingers, d, action)
				}
			}
		}
	} else if v, ok := val("desktop.input.workspaceSwipe"); ok {
		mapped["desktop.input.workspaceSwipe"] = true
		fingers := 3
		if fv, ok2 := val("desktop.input.swipeFingers"); ok2 {
			mapped["desktop.input.swipeFingers"] = true
			if f, isNum := fv.(float64); isNum && (f == 3 || f == 4) {
				fingers = int(f)
			} else {
				unhonored = append(unhonored, wm.Unhonored{Key: "desktop.input.swipeFingers", Reason: "Umbriel touchpad gestures take three or four fingers."})
			}
		}
		on, isBool := v.(bool)
		if !isBool {
			unhonored = append(unhonored, wm.Unhonored{Key: "desktop.input.workspaceSwipe", Reason: "Umbriel cannot express the saved value for this input setting."})
		} else {
			action := "none"
			if on {
				action = "workspaces"
			}
			for dir := range gestureDirs {
				setGesture(fingers, dir, action)
			}
		}
	}
	for _, tc := range []struct{ key, reason string }{
		{"desktop.input.swipeInvert", "Umbriel gestures follow the fingers, with no separate invert setting."},
		{"desktop.input.swipeCreateNew", "Umbriel dynamic workspaces always offer a trailing empty workspace, with no separate setting."},
		{"desktop.input.swipeDistance", "Umbriel gestures switch on release, with no distance setting."},
	} {
		if _, ok := val(tc.key); ok {
			unhonored = append(unhonored, wm.Unhonored{Key: tc.key, Reason: tc.reason})
			mapped[tc.key] = true
		}
	}

	return sections, unhonored, mapped
}

func storeGetAny(store map[string]any, key string) ([]any, bool) {
	v, ok := storeGet(store, key)
	if !ok {
		return nil, false
	}
	list, isList := v.([]any)
	return list, isList
}

func storeGet(store map[string]any, key string) (any, bool) {
	var cur any = store
	for _, part := range strings.Split(key, ".") {
		obj, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		cur, ok = obj[part]
		if !ok {
			return nil, false
		}
	}
	return cur, true
}

func renderInputToml(sections map[string]map[string]string) string {
	var b strings.Builder
	// The known tables come first in the order the config reads best. Anything
	// a writer adds later follows in sorted order rather than being dropped:
	// a table missing from this list would be reported honoured while nothing
	// was written for it.
	known := []string{
		"input", "input.keyboard", "input.mouse", "input.touchpad",
		"input.touchpad.gestures.three_finger", "input.touchpad.gestures.four_finger",
		"input.cursor", "input.focus", "input.drag_edge_scroll", "input.tablet", "input.touch",
		"general", "workspaces",
		"appearance", "appearance.blur", "appearance.shadow",
		"colors", "colors.border",
		"layout", "layout.struts", "layout.scrolling", "layout.dwindle", "layout.master",
		"layout.tabs", "layout.stacking", "layout.stacking.drop_zone_actions",
		"overview", "overview.spread",
		"animation", "animation.windows_in", "animation.windows_out", "animation.windows_move",
		"animation.windows_resize", "animation.windows_opacity", "animation.workspaces",
		"animation.overview", "animation.scratchpad", "animation.dialogs", "animation.border",
		"animation.dim_unfocused", "animation.layers", "animation.windows_drag",
		"effects", "environment", "screencast",
		"hot_corners.top_left", "hot_corners.top_right", "hot_corners.bottom_left", "hot_corners.bottom_right",
	}
	seen := map[string]bool{}
	tables := make([]string, 0, len(sections))
	for _, table := range known {
		if len(sections[table]) > 0 {
			tables = append(tables, table)
			seen[table] = true
		}
	}
	extra := make([]string, 0, len(sections))
	for table := range sections {
		if !seen[table] && len(sections[table]) > 0 {
			extra = append(extra, table)
		}
	}
	sort.Strings(extra)
	tables = append(tables, extra...)

	for _, table := range tables {
		values := sections[table]
		fmt.Fprintf(&b, "[%s]\n", table)
		keys := make([]string, 0, len(values))
		for k := range values {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Fprintf(&b, "%s = %s\n", k, values[k])
		}
		b.WriteString("\n")
	}
	return b.String()
}

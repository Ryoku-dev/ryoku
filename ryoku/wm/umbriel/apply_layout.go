package main

import (
	"math"
	"strconv"
	"strings"

	wm "ryoku-wm"
)

// layoutSettings maps the neutral layout and gap keys plus Umbriel's
// exclusive layout rows into [layout] and [workspaces]. The neutral layout
// choice (dwindle, master, scrolling) is the same enum Umbriel takes; the
// stacking layout only exists here, as an exclusive row.
func layoutSettings(store map[string]any) (map[string]map[string]string, []wm.Unhonored, map[string]bool) {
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
			unhonored = append(unhonored, wm.Unhonored{Key: key, Reason: "Umbriel cannot express the saved value for this layout setting."})
		}
		mapped[key] = true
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
	floatKey := func(key, table, out string, lo, hi float64) {
		if v, ok := storeGet(store, key); ok {
			value(key, table, out, boundedNumber(v, lo, hi))
		}
	}

	// Neutral: the layout choice and the outer gap. Umbriel has one gap
	// serving both inner and outer spacing, as niri does.
	if v, ok := storeGet(store, "desktop.appearance.layout"); ok {
		rendered := ""
		if s, isStr := v.(string); isStr {
			switch s {
			case "scrolling", "dwindle", "master", "stacking":
				rendered = tomlString(s)
			case "mosaic":
				unhonored = append(unhonored, wm.Unhonored{Key: "desktop.appearance.layout", Reason: "Umbriel has no Mosaic layout."})
				mapped["desktop.appearance.layout"] = true
				rendered = "consumed"
			}
		}
		if rendered == "consumed" {
			// Reported above; nothing written.
		} else {
			value("desktop.appearance.layout", "layout", "mode", rendered)
		}
	}
	intKey("desktop.appearance.gapsOut", "layout", "gap", 0, 500)
	if v, ok := storeGet(store, "desktop.appearance.gapsIn"); ok {
		mapped["desktop.appearance.gapsIn"] = true
		inNum, inOK := v.(float64)
		outNum, outOK := float64(0), false
		if out, hasOut := storeGet(store, "desktop.appearance.gapsOut"); hasOut {
			outNum, outOK = out.(float64)
		}
		switch {
		case !inOK:
			unhonored = append(unhonored, wm.Unhonored{Key: "desktop.appearance.gapsIn", Reason: "Umbriel cannot express the saved value for this layout setting."})
		case !outOK || boundedInt(outNum, 0, 500) == "":
			unhonored = append(unhonored, wm.Unhonored{Key: "desktop.appearance.gapsIn", Reason: "Umbriel has one gap for inner and outer spacing, and the saved outer gap cannot honor this value."})
		case inNum != outNum:
			unhonored = append(unhonored, wm.Unhonored{Key: "desktop.appearance.gapsIn", Reason: "Umbriel has one gap for inner and outer spacing, so only the outer gap applies."})
		}
	}
	// Hyprland-only general keys with no Umbriel counterpart.
	for _, tc := range []struct{ key, reason string }{
		{"desktop.appearance.snapEnabled", "Umbriel windows do not snap to each other."},
		{"desktop.appearance.resizeCorner", "Umbriel has no resize corner setting."},
		{"desktop.appearance.extendBorderGrab", "Umbriel has no border grab extension setting."},
		{"desktop.appearance.hoverIconOnBorder", "Umbriel has no hover icon on borders."},
		{"desktop.appearance.noFocusFallback", "Umbriel always keeps a focus fallback window."},
		{"desktop.appearance.gapsWorkspaces", "Umbriel spacing is the same on every workspace."},
	} {
		if _, ok := storeGet(store, tc.key); ok {
			unhonored = append(unhonored, wm.Unhonored{Key: tc.key, Reason: tc.reason})
			mapped[tc.key] = true
		}
	}

	// Struts reserve room for bars and docks inside the layout.
	for _, edge := range []string{"left", "right", "top", "bottom"} {
		intKey("wm.umbriel.struts."+edge, "layout.struts", edge, -65535, 65535)
	}

	// Scrolling layout.
	choice("wm.umbriel.scrolling.centerFocused", "layout.scrolling", "center_focused", map[string]string{
		"never": "never", "always": "always", "on-overflow": "on_overflow", "on_overflow": "on_overflow",
	})
	boolKey("wm.umbriel.scrolling.centerUnderfullStrip", "layout.scrolling", "center_underfull_strip")
	boolKey("wm.umbriel.scrolling.centerOnOverviewSelect", "layout.scrolling", "center_on_overview_select")
	floatKey("wm.umbriel.scrolling.defaultExtentFraction", "layout.scrolling", "default_extent_fraction", 0.1, 4)
	intKey("wm.umbriel.scrolling.scrollStep", "layout.scrolling", "scroll_step", 1, 1000)

	// Extent presets travel as one comma-separated string, the shape the
	// Hub's preset chips write on niri.
	if v, ok := storeGet(store, "wm.umbriel.extentPresets"); ok {
		rendered := ""
		if s, isStr := v.(string); isStr {
			var parts []string
			valid := true
			for _, tok := range strings.Split(s, ",") {
				tok = strings.TrimSpace(tok)
				f, err := strconv.ParseFloat(tok, 64)
				if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < 0.1 || f > 4 {
					valid = false
					break
				}
				parts = append(parts, strconv.FormatFloat(f, 'f', -1, 64))
			}
			if valid && len(parts) > 0 {
				rendered = "[" + strings.Join(parts, ", ") + "]"
			}
		}
		value("wm.umbriel.extentPresets", "layout", "extent_presets", rendered)
	}

	// Dwindle and master layouts.
	boolKey("wm.umbriel.dwindle.preserveSplit", "layout.dwindle", "preserve_split")
	boolKey("wm.umbriel.dwindle.newTowardCursor", "layout.dwindle", "new_toward_cursor")
	choice("wm.umbriel.master.position", "layout.master", "position", map[string]string{
		"left": "left", "right": "right", "center": "center",
	})
	floatKey("wm.umbriel.master.defaultWidthFraction", "layout.master", "default_width_fraction", 0.1, 0.9)
	boolKey("wm.umbriel.master.newOnTop", "layout.master", "new_on_top")
	boolKey("wm.umbriel.master.newBecomesMaster", "layout.master", "new_becomes_master")

	// All-layout behaviour.
	choice("wm.umbriel.clientMaximize", "layout", "client_maximize", map[string]string{
		"column": "column", "edges": "edges",
	})
	if v, ok := storeGet(store, "wm.umbriel.newExitsFullscreen"); ok {
		rendered := ""
		if s, isStr := v.(string); isStr {
			switch s {
			case "none":
				rendered = "[]"
			case "tiled", "floating", "pinned", "all":
				rendered = "[" + tomlString(s) + "]"
			}
		}
		value("wm.umbriel.newExitsFullscreen", "layout", "new_exits_fullscreen", rendered)
	}

	// Tab groups.
	choice("wm.umbriel.tabs.defaultDisplay", "layout.tabs", "default_display", map[string]string{
		"normal": "normal", "tabbed": "tabbed",
	})
	choice("wm.umbriel.tabs.newTabPosition", "layout.tabs", "new_tab_position", map[string]string{
		"end": "end", "after_active": "after_active", "after-active": "after_active",
	})
	boolKey("wm.umbriel.tabs.wrapFocus", "layout.tabs", "wrap_focus")
	boolKey("wm.umbriel.tabs.scrollSwitchesTabs", "layout.tabs", "scroll_switches_tabs")
	boolKey("wm.umbriel.tabs.middleClickCloses", "layout.tabs", "middle_click_closes")

	// Stacking drop zones (advanced).
	boolKey("wm.umbriel.stacking.dropZones", "layout.stacking", "drop_zones")
	for _, edge := range []string{"top", "bottom", "left", "right", "top_left", "top_right", "bottom_left", "bottom_right"} {
		hubKey := "wm.umbriel.stacking.dropZoneActions." + edge
		choice(hubKey, "layout.stacking.drop_zone_actions", edge, map[string]string{
			"region": "region", "maximize": "maximize", "none": "none",
		})
	}

	// Workspace globals not already written by wmSettings.
	boolKey("wm.umbriel.emptyWorkspaceAboveFirst", "workspaces", "empty_above")
	choice("wm.umbriel.crossOutputSwitch", "workspaces", "cross_output_switch", map[string]string{
		"focus": "focus", "pull": "pull",
	})

	return sections, unhonored, mapped
}

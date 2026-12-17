package main

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/BurntSushi/toml"

	wm "ryoku-wm"
)

// miscSettings maps the session-level neutral keys (environment, default
// apps, autostart) and Umbriel's exclusive general, overview, effects and
// hot-corner rows. Lid events are deliberately not mapped: Ryoku's lid
// ownership lives in ryoku-clamshell through the seam, and a compositor
// lid command would race it.
func miscSettings(store map[string]any) (map[string]map[string]string, []wm.Unhonored, map[string]bool) {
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
			unhonored = append(unhonored, wm.Unhonored{Key: key, Reason: "Umbriel cannot express the saved value for this setting."})
		}
		mapped[key] = true
	}
	boolKey := func(key, table, out string) {
		if v, ok := storeGet(store, key); ok {
			value(key, table, out, tomlBool(v))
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

	// Environment. Umbriel refuses the session's own variables; a blocked or
	// malformed entry is reported and skipped, never written.
	reservedEnv := map[string]bool{
		"WAYLAND_DISPLAY": true, "WAYLAND_SOCKET": true, "DISPLAY": true,
		"UMBRIEL_SOCKET": true, "LIBEI_SOCKET": true, "XDG_CURRENT_DESKTOP": true,
		"XDG_SESSION_DESKTOP": true, "XDG_SESSION_TYPE": true, "UMBRIEL_DINIT_READY_FD": true,
	}
	envName := regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	putEnv := func(name, val string) {
		if sections["environment"] == nil {
			sections["environment"] = map[string]string{}
		}
		sections["environment"][name] = tomlString(val)
	}
	if v, ok := storeGet(store, "desktop.env"); ok {
		mapped["desktop.env"] = true
		if list, isList := v.([]any); isList {
			for i, item := range list {
				entry, isMap := item.(map[string]any)
				if !isMap {
					unhonored = append(unhonored, wm.Unhonored{Key: fmt.Sprintf("desktop.env[%d]", i), Reason: "A saved environment entry is not one Umbriel can read."})
					continue
				}
				name, _ := entry["key"].(string)
				name = strings.TrimSpace(name)
				if name == "" {
					continue
				}
				if !envName.MatchString(name) {
					unhonored = append(unhonored, wm.Unhonored{Key: fmt.Sprintf("desktop.env[%d]", i), Reason: fmt.Sprintf("Umbriel cannot use the environment name %q.", name)})
					continue
				}
				if reservedEnv[name] {
					unhonored = append(unhonored, wm.Unhonored{Key: fmt.Sprintf("desktop.env[%d]", i), Reason: fmt.Sprintf("Umbriel reserves %s for the session itself.", name)})
					continue
				}
				val, isStr := entry["value"].(string)
				if !isStr {
					unhonored = append(unhonored, wm.Unhonored{Key: fmt.Sprintf("desktop.env[%d]", i), Reason: "A saved environment value is not text Umbriel can write."})
					continue
				}
				putEnv(name, val)
			}
		}
	}
	// Default apps publish as BROWSER and TERMINAL, as on the other
	// compositors. The remaining app roles belong to the shell's own
	// default-apps page, so the whole section counts as consumed here.
	if apps, ok := storeGet(store, "desktop.apps"); ok {
		if obj, isMap := apps.(map[string]any); isMap {
			for role := range obj {
				mapped["desktop.apps."+role] = true
			}
		}
		for role, envName := range map[string]string{"browser": "BROWSER", "terminal": "TERMINAL"} {
			if v, ok := storeGet(store, "desktop.apps."+role); ok {
				if s, isStr := v.(string); isStr && strings.TrimSpace(s) != "" {
					if _, exists := sections["environment"][envName]; !exists {
						putEnv(envName, s)
					}
				}
			}
		}
	}

	// Autostart commands start with the session. settings.toml is read after
	// autostart.toml and its list replaces the shipped one, so the shipped
	// session helpers are carried ahead of the user's own commands.
	if v, ok := storeGet(store, "desktop.autostart"); ok {
		mapped["desktop.autostart"] = true
		if list, isList := v.([]any); isList {
			var cmds []string
			helpers := shippedAutostart()
			for i, item := range list {
				entry, isMap := item.(map[string]any)
				if !isMap {
					unhonored = append(unhonored, wm.Unhonored{Key: fmt.Sprintf("desktop.autostart[%d]", i), Reason: "A saved autostart entry is not one Umbriel can read."})
					continue
				}
				if enabled, ok := entry["enabled"].(bool); ok && !enabled {
					continue
				}
				cmd, _ := entry["command"].(string)
				if strings.TrimSpace(cmd) == "" {
					continue
				}
				cmds = append(cmds, tomlString(libeiDefault+cmd))
			}
			if len(cmds) > 0 {
				for i, cmd := range helpers {
					helpers[i] = tomlString(libeiDefault + cmd)
				}
				put("general", "autostart", "["+strings.Join(append(helpers, cmds...), ", ")+"]")
			}
		}
	}

	if _, ok := storeGet(store, "desktop.windows.tameMaximizeOnOpen"); ok {
		unhonored = append(unhonored, wm.Unhonored{Key: "desktop.windows.tameMaximizeOnOpen", Reason: "Umbriel cannot stop a client opening a window maximised, so such windows stay maximised."})
		mapped["desktop.windows.tameMaximizeOnOpen"] = true
	}

	// General and screencast exclusive rows.
	boolKey("wm.umbriel.showCheatsheet", "general", "show_cheatsheet")
	boolKey("wm.umbriel.focusOnActivate", "general", "focus_on_activate")
	boolKey("wm.umbriel.attachModalDialogs", "general", "attach_modal_dialogs")
	boolKey("wm.umbriel.xwayland", "general", "xwayland")
	boolKey("wm.umbriel.xwaylandNativeResolution", "general", "xwayland_native_resolution")
	boolKey("wm.umbriel.xwaylandXsettings", "general", "xwayland_xsettings")
	boolKey("wm.umbriel.screencastDisableDynamicConfirmation", "screencast", "disable_dynamic_confirmation")

	// Overview exclusive rows.
	if v, ok := storeGet(store, "wm.umbriel.overview.zoom"); ok {
		value("wm.umbriel.overview.zoom", "overview", "zoom", boundedNumber(v, 0.1, 0.75))
	}
	boolKey("wm.umbriel.overview.backgroundBlur", "overview", "background_blur")
	boolKey("wm.umbriel.overview.workspaceWallpaper", "overview", "workspace_wallpaper")
	boolKey("wm.umbriel.overview.shortcuts", "overview", "shortcuts")
	boolKey("wm.umbriel.overview.titles", "overview", "titles")
	boolKey("wm.umbriel.overview.closeButtons", "overview", "close_buttons")
	textKey("wm.umbriel.overview.shortcutKeys", "overview", "shortcut_keys")
	if v, ok := storeGet(store, "wm.umbriel.overview.scrollFactorHorizontal"); ok {
		value("wm.umbriel.overview.scrollFactorHorizontal", "overview", "scroll_factor_horizontal", boundedNumber(v, 0.1, 10))
	}
	if v, ok := storeGet(store, "wm.umbriel.overview.scrollFactorVertical"); ok {
		value("wm.umbriel.overview.scrollFactorVertical", "overview", "scroll_factor_vertical", boundedNumber(v, 0.1, 10))
	}
	boolKey("wm.umbriel.overview.spread.allWorkspaces", "overview.spread", "all_workspaces")
	boolKey("wm.umbriel.overview.spread.allOutputs", "overview.spread", "all_outputs")

	// Effect selectors name a preset or pool; empty means none selected,
	// which is a value worth writing, so presence alone writes it.
	for _, tc := range []struct{ key, out string }{
		{"wm.umbriel.effects.border", "border"},
		{"wm.umbriel.effects.window", "window"},
		{"wm.umbriel.effects.screen", "screen"},
		{"wm.umbriel.effects.screenCast", "screen_cast"},
		{"wm.umbriel.effects.cursor", "cursor"},
	} {
		if v, ok := storeGet(store, tc.key); ok {
			mapped[tc.key] = true
			if s, isStr := v.(string); isStr {
				put("effects", tc.out, tomlString(s))
			} else {
				unhonored = append(unhonored, wm.Unhonored{Key: tc.key, Reason: "Umbriel cannot express the saved value for this setting."})
			}
		}
	}
	if v, ok := storeGet(store, "wm.umbriel.effects.maxFps"); ok {
		value("wm.umbriel.effects.maxFps", "effects", "max_fps", boundedInt(v, 0, 240))
	}
	boolKey("wm.umbriel.effects.borderUnfocused", "effects", "border_unfocused")
	boolKey("wm.umbriel.effects.inCapture", "effects", "in_capture")

	// Hot corners: one enabled switch, delay and action per corner.
	for _, corner := range []struct{ store, table string }{
		{"topLeft", "hot_corners.top_left"},
		{"topRight", "hot_corners.top_right"},
		{"bottomLeft", "hot_corners.bottom_left"},
		{"bottomRight", "hot_corners.bottom_right"},
	} {
		base := "wm.umbriel.hotCorners." + corner.store
		boolKey(base+".enabled", corner.table, "enabled")
		if v, ok := storeGet(store, base+".delayMs"); ok {
			value(base+".delayMs", corner.table, "delay_ms", boundedInt(v, 0, 10000))
		}
		// An empty action is the unset corner, worth no line at all.
		if v, ok := storeGet(store, base+".action"); ok {
			mapped[base+".action"] = true
			if s, isStr := v.(string); isStr && strings.TrimSpace(s) != "" {
				put(corner.table, "action", tomlString(s))
			} else if !isStr {
				unhonored = append(unhonored, wm.Unhonored{Key: base + ".action", Reason: "Umbriel cannot express the saved value for this setting."})
			}
		}
	}

	return sections, unhonored, mapped
}

// shippedAutostart is the helper list of the deployed autostart.toml, the file
// the update owns. Missing or unreadable, there is nothing to carry.
func shippedAutostart() []string {
	var file struct {
		General struct {
			Autostart []string `toml:"autostart"`
		} `toml:"general"`
	}
	if _, err := toml.DecodeFile(filepath.Join(umbrielConfigDir(), "autostart.toml"), &file); err != nil {
		return nil
	}
	return file.General.Autostart
}

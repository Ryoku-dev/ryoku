package main

import (
	"strings"

	wm "ryoku-wm"
)

func keysoundsSettings(store map[string]any) (wm.Keysounds, []wm.Unhonored, map[string]bool) {
	settings := wm.DefaultKeysounds()
	mapped := map[string]bool{}
	var unhonored []wm.Unhonored
	bad := func(key, reason string) {
		unhonored = append(unhonored, wm.Unhonored{Key: key, Reason: reason})
	}
	if raw, ok := storeGet(store, "wm.umbriel.keysounds"); ok {
		if _, isMap := raw.(map[string]any); !isMap {
			mapped["wm.umbriel.keysounds"] = true
			bad("wm.umbriel.keysounds", "A saved key sounds section is not one Umbriel can read.")
			return settings, unhonored, mapped
		}
	}
	if v, ok := storeGet(store, "wm.umbriel.keysounds.enabled"); ok {
		mapped["wm.umbriel.keysounds.enabled"] = true
		if b, isBool := v.(bool); isBool {
			settings.Enabled = b
		} else {
			bad("wm.umbriel.keysounds.enabled", "The saved key sounds switch is not on or off.")
		}
	}
	if v, ok := storeGet(store, "wm.umbriel.keysounds.profile"); ok {
		mapped["wm.umbriel.keysounds.profile"] = true
		if s, isStr := v.(string); isStr && strings.TrimSpace(s) != "" {
			settings.Profile = s
		} else {
			bad("wm.umbriel.keysounds.profile", "The saved sound profile is not a profile name.")
		}
	}
	if v, ok := storeGet(store, "wm.umbriel.keysounds.volume"); ok {
		mapped["wm.umbriel.keysounds.volume"] = true
		if f, isNum := v.(float64); isNum && boundedNumber(f, 0, 1) != "" {
			settings.Volume = f
		} else {
			bad("wm.umbriel.keysounds.volume", "Key sound volume is a number from 0 to 1.")
		}
	}
	if v, ok := storeGet(store, "wm.umbriel.keysounds.release"); ok {
		mapped["wm.umbriel.keysounds.release"] = true
		if b, isBool := v.(bool); isBool {
			settings.Release = b
		} else {
			bad("wm.umbriel.keysounds.release", "The saved key release setting is not on or off.")
		}
	}
	return settings, unhonored, mapped
}

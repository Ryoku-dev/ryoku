package main

import (
	"strings"

	wm "ryoku-wm"
)

const clearBlurKey = "desktop.appearance.blurIgnoreOpacity"

// blurCutoff is the window opacity below which the backdrop stays sharp.
// Umbriel's own default of 0.4 would leave clear apps with no blur at all.
func blurCutoff(store map[string]any) string {
	if v, ok := storeGet(store, clearBlurKey); ok && v == false {
		return "0.01"
	}
	return "0"
}

// blurRules renders the blur switches Umbriel only has per window as rules
// that match every window. They come first, so any later rule still wins.
func blurRules(store map[string]any) (string, []wm.Unhonored, map[string]bool) {
	mapped := map[string]bool{}
	var unhonored []wm.Unhonored
	stored := func(key string) (on, ok bool) {
		v, has := storeGet(store, key)
		if !has {
			return false, false
		}
		mapped[key] = true
		if on, ok = v.(bool); !ok {
			unhonored = append(unhonored, wm.Unhonored{Key: key, Reason: "Umbriel cannot express the saved value for this appearance setting."})
		}
		return on, ok
	}
	var every []string
	if _, ok := stored(clearBlurKey); ok {
		every = append(every, "blur_ignore_alpha = "+blurCutoff(store))
	}
	if on, ok := stored("desktop.appearance.blurPopups"); ok {
		every = append(every, "blur_popups = "+tomlBool(on))
	}
	// The cached blur is a blur of the wallpaper alone, which is what seeing
	// through to the wallpaper asks for. Cache the blur off writes
	// appearance.blur.optimized = false, and a rule that turns the cache back
	// on for every window would hide the windows behind.
	xray, xrayStored := stored("desktop.appearance.blurXray")
	cache, cacheStored := stored("desktop.appearance.blurNewOptimizations")
	if xrayStored && xray && !(cacheStored && !cache) {
		every = append(every, "blur_optimized = true")
	}
	var b strings.Builder
	if len(every) > 0 {
		b.WriteString("[[window_rule]]\n" + strings.Join(every, "\n") + "\n\n")
	}
	// Without it, only a floating window can have another window behind it.
	if xrayStored && !xray {
		b.WriteString("[[window_rule]]\nmatch.is_floating = true\nblur_optimized = false\n\n")
	}
	return b.String(), unhonored, mapped
}

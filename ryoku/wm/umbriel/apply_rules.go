package main

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	wm "ryoku-wm"
)

// rulesSettings renders the rule lists into settings.toml after the scalar
// tables: the global opacity rules first, then the user's window rules,
// then per-app look overrides, then layer rules. Later rules win per key,
// so this order matches niri's and a user rule beats the global one.
func rulesSettings(store map[string]any) (string, []wm.Unhonored, map[string]bool) {
	var b strings.Builder
	mapped := map[string]bool{}
	var unhonored []wm.Unhonored

	// Global opacity: a focused rule and an unfocused rule, emitted only
	// for a value strictly between transparent and opaque, as on niri.
	for _, tc := range []struct {
		key   string
		focus bool
		label string
	}{
		{"desktop.appearance.activeOpacity", true, "focused"},
		{"desktop.appearance.inactiveOpacity", false, "unfocused"},
	} {
		if v, ok := storeGet(store, tc.key); ok {
			mapped[tc.key] = true
			if f, isNum := v.(float64); isNum && f >= 0 && f <= 1 {
				if f < 1 {
					fmt.Fprintf(&b, "[[window_rule]]\nmatch.is_focused = %t\nopacity = %s\n\n", tc.focus, strconv.FormatFloat(f, 'f', -1, 64))
				}
			} else {
				unhonored = append(unhonored, wm.Unhonored{Key: tc.key, Reason: "Umbriel cannot express the saved opacity value."})
			}
		}
	}

	// User window rules.
	if v, ok := storeGet(store, "desktop.windowRules"); ok {
		mapped["desktop.windowRules"] = true
		if list, isList := v.([]any); isList {
			for i, item := range list {
				entry, isMap := item.(map[string]any)
				if !isMap {
					unhonored = append(unhonored, wm.Unhonored{Key: fmt.Sprintf("desktop.windowRules[%d]", i), Reason: "A saved window rule is not one Umbriel can read."})
					continue
				}
				actionID, _ := entry["action"].(string)
				actionID = strings.TrimSpace(actionID)
				act, known := lookupWindowRuleAction(actionID)
				if !known {
					unhonored = append(unhonored, wm.Unhonored{Key: fmt.Sprintf("desktop.windowRules[%d]", i), Reason: "Umbriel cannot run this window rule action."})
					continue
				}
				valueStr, _ := entry["value"].(string)
				props := act.render(valueStr)
				if len(props) == 0 {
					unhonored = append(unhonored, wm.Unhonored{Key: fmt.Sprintf("desktop.windowRules[%d]", i), Reason: "Umbriel cannot express this window rule with the saved value."})
					continue
				}
				b.WriteString("[[window_rule]]\n")
				writeRuleMatch(&b, entry)
				for _, p := range props {
					b.WriteString(p + "\n")
				}
				b.WriteString("\n")
			}
		}
	}

	// Per-app look overrides.
	if v, ok := storeGet(store, "desktop.appOverrides"); ok {
		mapped["desktop.appOverrides"] = true
		if list, isList := v.([]any); isList {
			for i, item := range list {
				entry, isMap := item.(map[string]any)
				if !isMap {
					unhonored = append(unhonored, wm.Unhonored{Key: fmt.Sprintf("desktop.appOverrides[%d]", i), Reason: "A saved app look entry is not one Umbriel can read."})
					continue
				}
				var props []string
				var unrendered []string
				if f, isNum := entry["opacity"].(float64); isNum && f >= 0 && f <= 1 {
					props = append(props, "opacity = "+strconv.FormatFloat(f, 'f', -1, 64))
				}
				if f, isNum := entry["rounding"].(float64); isNum && f >= 0 && f == float64(int(f)) {
					props = append(props, "corner_radius = "+strconv.Itoa(int(f)))
				}
				if f, isNum := entry["borderSize"].(float64); isNum && f >= 0 && f == float64(int(f)) {
					props = append(props, "border_width = "+strconv.Itoa(int(f)))
				}
				switch s, _ := entry["blur"].(string); s {
				case "on":
					props = append(props, "blur = true")
				case "off":
					props = append(props, "blur = false")
				}
				switch s, _ := entry["shadow"].(string); s {
				case "on":
					props = append(props, "shadow = true")
				case "off":
					props = append(props, "shadow = false")
				}
				for _, field := range []string{"dim", "anim", "opaque"} {
					if s, isStr := entry[field].(string); isStr && s != "" && s != "inherit" {
						unrendered = append(unrendered, field)
					}
				}
				if len(props) == 0 && len(unrendered) == 0 {
					continue
				}
				if len(unrendered) > 0 {
					unhonored = append(unhonored, wm.Unhonored{
						Key:    fmt.Sprintf("desktop.appOverrides[%d]", i),
						Reason: "These app look settings have no Umbriel equivalent: " + strings.Join(unrendered, ", ") + ". They stay saved for other compositors.",
					})
				}
				if len(props) == 0 {
					continue
				}
				b.WriteString("[[window_rule]]\n")
				writeRuleMatch(&b, entry)
				for _, p := range props {
					b.WriteString(p + "\n")
				}
				b.WriteString("\n")
			}
		}
	}

	// Layer rules from the exclusive store list.
	if v, ok := storeGet(store, "wm.umbriel.layerRules"); ok {
		mapped["wm.umbriel.layerRules"] = true
		if list, isList := v.([]any); isList {
			for i, item := range list {
				entry, isMap := item.(map[string]any)
				if !isMap {
					unhonored = append(unhonored, wm.Unhonored{Key: fmt.Sprintf("wm.umbriel.layerRules[%d]", i), Reason: "A saved layer rule is not one Umbriel can read."})
					continue
				}
				var lines []string
				var unrendered []string
				known := map[string]bool{
					"namespace": true, "layer": true, "atStartup": true,
					"blur": true, "blurPopups": true, "blurIgnoreAlpha": true,
					"blurOptimized": true, "dimBehind": true, "blockOut": true,
				}
				for field := range entry {
					if !known[field] {
						unrendered = append(unrendered, field)
					}
				}
				sort.Strings(unrendered)
				if s, isStr := entry["namespace"].(string); isStr && strings.TrimSpace(s) != "" {
					lines = append(lines, "match.namespace = "+tomlString(s))
				}
				if s, isStr := entry["layer"].(string); isStr {
					switch s {
					case "background", "bottom", "top", "overlay":
						lines = append(lines, "match.layer = "+tomlString(s))
					}
				}
				if on, isBool := entry["atStartup"].(bool); isBool {
					lines = append(lines, "match.at_startup = "+strconv.FormatBool(on))
				}
				// Blur arrives as the niri shape's on/off string or as a
				// bool from a hand-written entry; both mean the same here.
				switch bv := entry["blur"].(type) {
				case bool:
					lines = append(lines, "blur = "+strconv.FormatBool(bv))
				case string:
					switch bv {
					case "on":
						lines = append(lines, "blur = true")
					case "off":
						lines = append(lines, "blur = false")
					}
				}
				if on, isBool := entry["blurPopups"].(bool); isBool {
					lines = append(lines, "blur_popups = "+strconv.FormatBool(on))
				}
				if rendered := boundedNumber(entry["blurIgnoreAlpha"], 0, 1); rendered != "" {
					lines = append(lines, "blur_ignore_alpha = "+rendered)
				}
				if on, isBool := entry["blurOptimized"].(bool); isBool {
					lines = append(lines, "blur_optimized = "+strconv.FormatBool(on))
				}
				if rendered := boundedNumber(entry["dimBehind"], 0, 1); rendered != "" {
					lines = append(lines, "dim_behind = "+rendered)
				}
				if on, isBool := entry["blockOut"].(bool); isBool {
					lines = append(lines, "block_capture = "+strconv.FormatBool(on))
				}
				// Any other field (the niri-shaped opacity, cornerRadius,
				// shadow and babaIsFloat among them) was collected above
				// as unrendered.
				if len(unrendered) > 0 {
					unhonored = append(unhonored, wm.Unhonored{
						Key:    fmt.Sprintf("wm.umbriel.layerRules[%d]", i),
						Reason: "These layer rule settings have no Umbriel equivalent: " + strings.Join(unrendered, ", ") + ".",
					})
				}
				if len(lines) == 0 {
					continue
				}
				b.WriteString("[[layer_rule]]\n")
				for _, l := range lines {
					b.WriteString(l + "\n")
				}
				b.WriteString("\n")
			}
		}
	}

	return b.String(), unhonored, mapped
}

// writeRuleMatch renders the class and title selectors both rule lists
// share. Blank selectors are omitted; a rule with neither matches every
// window, which is a shape the Hub can mean on purpose.
func writeRuleMatch(b *strings.Builder, entry map[string]any) {
	if s, isStr := entry["class"].(string); isStr && strings.TrimSpace(s) != "" {
		b.WriteString("match.app_id = " + tomlString(s) + "\n")
	}
	if s, isStr := entry["title"].(string); isStr && strings.TrimSpace(s) != "" {
		b.WriteString("match.title = " + tomlString(s) + "\n")
	}
}

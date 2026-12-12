package main

import (
	"strings"
	"testing"
)

func TestRulesGlobalOpacityAndUserRules(t *testing.T) {
	store := map[string]any{"desktop": map[string]any{
		"appearance": map[string]any{"activeOpacity": 0.9, "inactiveOpacity": 0.5},
		"windowRules": []any{
			map[string]any{"class": "kitty", "title": "", "action": "float", "value": ""},
			map[string]any{"class": "mpv", "title": "", "action": "opacity", "value": "junk"},
			map[string]any{"class": "", "title": "Picture in picture", "action": "workspace", "value": "3"},
			map[string]any{"class": "xterm", "title": "", "action": "size", "value": "900x600"},
			map[string]any{"class": "xterm", "title": "", "action": "xray", "value": ""},
		},
	}}
	body, unh, mapped := rulesSettings(store)
	for _, want := range []string{
		"[[window_rule]]\nmatch.is_focused = true\nopacity = 0.9",
		"[[window_rule]]\nmatch.is_focused = false\nopacity = 0.5",
		"match.app_id = \"kitty\"\ndefault_floating = true",
		"default_workspace = 3",
		"default_floating_size_px = { width = 900, height = 600 }",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("rules missing %q:\n%s", want, body)
		}
	}
	if len(unh) != 2 || unh[0].Key != "desktop.windowRules[1]" || unh[1].Key != "desktop.windowRules[4]" {
		t.Fatalf("unparsable opacity and unknown action not reported: %+v", unh)
	}
	for _, key := range []string{"desktop.appearance.activeOpacity", "desktop.windowRules"} {
		if !mapped[key] {
			t.Errorf("%s was not consumed", key)
		}
	}
}

func TestRulesAppOverrides(t *testing.T) {
	store := map[string]any{"desktop": map[string]any{
		"appOverrides": []any{
			map[string]any{"class": "kitty", "title": "", "opacity": 0.9, "rounding": 4.0, "borderSize": 0.0, "blur": "off", "shadow": "on", "dim": "inherit", "anim": "off", "opaque": "inherit"},
		},
	}}
	body, unh, _ := rulesSettings(store)
	for _, want := range []string{
		"match.app_id = \"kitty\"",
		"opacity = 0.9", "corner_radius = 4", "border_width = 0",
		"blur = false", "shadow = true",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("override rules missing %q:\n%s", want, body)
		}
	}
	if len(unh) != 1 || !strings.Contains(unh[0].Reason, "anim") {
		t.Fatalf("unrendered field not reported: %+v", unh)
	}
}

func TestRulesLayerRules(t *testing.T) {
	store := map[string]any{"wm": map[string]any{"umbriel": map[string]any{
		"layerRules": []any{
			map[string]any{"namespace": "ryoku-bar", "blur": "on", "blockOut": true, "opacity": 0.9, "babaIsFloat": false},
		},
	}}}
	body, unh, mapped := rulesSettings(store)
	for _, want := range []string{
		"[[layer_rule]]",
		"match.namespace = \"ryoku-bar\"",
		"blur = true",
		"block_capture = true",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("layer rules missing %q:\n%s", want, body)
		}
	}
	if len(unh) != 1 || !strings.Contains(unh[0].Reason, "opacity") {
		t.Fatalf("unrendered layer fields not reported: %+v", unh)
	}
	if !mapped["wm.umbriel.layerRules"] {
		t.Fatal("layerRules was not consumed")
	}
}

func TestWindowRuleActionValues(t *testing.T) {
	cases := []struct {
		action, value, want string
	}{
		{"move", "100x50", `default_position = { anchor = "top_left", x = 100, y = 50 }`},
		{"columnwidth", "junk", "default_scrolling_extent = 0.5"},
		{"center", "", `default_position = { anchor = "center" }`},
		{"workspace", "WEB", `default_workspace = "WEB"`},
	}
	for _, tc := range cases {
		act, ok := lookupWindowRuleAction(tc.action)
		if !ok {
			t.Fatalf("action %s not in table", tc.action)
		}
		props := act.render(tc.value)
		joined := strings.Join(props, "; ")
		if !strings.Contains(joined, tc.want) {
			t.Errorf("%s(%q) = %v, want containing %q", tc.action, tc.value, props, tc.want)
		}
	}
	if act, _ := lookupWindowRuleAction("size"); len(act.render("wide")) != 0 {
		t.Errorf("unparsable size rendered: %v", act.render("wide"))
	}
}

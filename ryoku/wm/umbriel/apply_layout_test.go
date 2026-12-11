package main

import (
	"strings"
	"testing"
)

func TestLayoutMapping(t *testing.T) {
	store := map[string]any{
		"desktop": map[string]any{"appearance": map[string]any{
			"layout": "dwindle", "gapsOut": 6.0, "gapsIn": 6.0,
		}},
		"wm": map[string]any{"umbriel": map[string]any{
			"struts":                   map[string]any{"left": 8.0, "top": -4.0},
			"extentPresets":            "0.25, 0.5, 0.75",
			"scrolling":                map[string]any{"centerFocused": "on-overflow", "defaultExtentFraction": 0.6},
			"master":                   map[string]any{"position": "right", "defaultWidthFraction": 0.6},
			"tabs":                     map[string]any{"defaultDisplay": "tabbed"},
			"stacking":                 map[string]any{"dropZoneActions": map[string]any{"top_left": "maximize"}},
			"emptyWorkspaceAboveFirst": true,
		}},
	}
	sections, unh, _ := layoutSettings(store)
	toml := renderInputToml(sections)
	for _, want := range []string{
		`mode = "dwindle"`, "gap = 6",
		"left = 8", "top = -4",
		"extent_presets = [0.25, 0.5, 0.75]",
		`center_focused = "on_overflow"`, "default_extent_fraction = 0.6",
		`position = "right"`, "default_width_fraction = 0.6",
		`default_display = "tabbed"`,
		`top_left = "maximize"`,
		"empty_above = true",
	} {
		if !strings.Contains(toml, want) {
			t.Errorf("rendered config missing %q:\n%s", want, toml)
		}
	}
	if len(unh) != 0 {
		t.Fatalf("unexpected unhonoured: %+v", unh)
	}
}

func TestLayoutInvalidValuesAreReported(t *testing.T) {
	store := map[string]any{
		"desktop": map[string]any{"appearance": map[string]any{
			"layout": "mosaic", "gapsIn": 2.0, "gapsOut": 4.0,
		}},
		"wm": map[string]any{"umbriel": map[string]any{
			"extentPresets": "wide,dense",
			"scrolling":     map[string]any{"centerFocused": "sometimes"},
		}},
	}
	_, unh, mapped := layoutSettings(store)
	reported := map[string]bool{}
	for _, row := range unh {
		reported[row.Key] = true
	}
	for _, key := range []string{"desktop.appearance.layout", "desktop.appearance.gapsIn",
		"wm.umbriel.extentPresets", "wm.umbriel.scrolling.centerFocused"} {
		if !reported[key] {
			t.Errorf("%s was not reported unhonoured: %+v", key, unh)
		}
		if !mapped[key] {
			t.Errorf("%s was not consumed", key)
		}
	}
}

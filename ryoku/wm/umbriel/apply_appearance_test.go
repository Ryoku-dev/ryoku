package main

import (
	"strings"
	"testing"
)

func TestAppearanceMapping(t *testing.T) {
	store := map[string]any{"desktop": map[string]any{"appearance": map[string]any{
		"blurEnabled": true, "blurSize": 6.0, "blurPasses": 3.0, "blurNoise": 0.05,
		"blurBrightness": 1.1, "blurContrast": 0.8, "blurVibrancy": 0.25,
		"borderSize": 3.0, "rounding": 12.0,
		"activeBorder": "a7c080", "inactiveBorder": "#232a2e",
		"shadowEnabled": true, "shadowRange": 30.0, "shadowColor": "#000000",
		"shadowOffsetX": 4.0, "shadowOffsetY": -2.0,
		"fullscreenOpacity": 1.0,
	}}}
	sections, unh, mapped := appearanceSettings(store)
	toml := renderInputToml(sections)
	for _, want := range []string{
		"enabled = true", "radius = 6", "passes = 3", "noise = 0.05",
		"brightness = 1.1", "contrast = 0.8", "saturation = 1.25",
		"border_width = 3", "corner_radius = 12",
		`focused = "#a7c080"`, `unfocused = "#232a2e"`, `shadow = "#000000"`,
		"softness = 30", "offset_x = 4", "offset_y = -2",
		"opaque_fullscreen = true",
	} {
		if !strings.Contains(toml, want) {
			t.Errorf("rendered config missing %q:\n%s", want, toml)
		}
	}
	if len(unh) != 0 {
		t.Fatalf("unexpected unhonoured: %+v", unh)
	}
	for _, key := range []string{"desktop.appearance.blurEnabled", "desktop.appearance.activeBorder"} {
		if !mapped[key] {
			t.Fatalf("store key %q was not consumed", key)
		}
	}
}

func TestAppearanceTitleBarToggle(t *testing.T) {
	for _, tc := range []struct {
		name string
		on   bool
		want string
	}{
		{"true", true, `mode = "on"`},
		{"false", false, `mode = "off"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := map[string]any{"desktop": map[string]any{"appearance": map[string]any{
				"titleBars": tc.on,
			}}}
			sections, unh, mapped := appearanceSettings(store)
			toml := renderInputToml(sections)
			t.Logf("rendered config:\n%s", toml)
			if !strings.Contains(toml, "[appearance.title_bar]") {
				t.Fatalf("rendered config has no [appearance.title_bar]:\n%s", toml)
			}
			if !strings.Contains(toml, tc.want) {
				t.Errorf("rendered config missing %q:\n%s", tc.want, toml)
			}
			if len(unh) != 0 {
				t.Fatalf("unexpected unhonoured: %+v", unh)
			}
			if !mapped["desktop.appearance.titleBars"] {
				t.Fatal("store key desktop.appearance.titleBars was not consumed")
			}
		})
	}
}

func TestAppearanceInvalidValuesAreReported(t *testing.T) {
	store := map[string]any{"desktop": map[string]any{"appearance": map[string]any{
		"activeBorder": "red", "blurSize": 500.0, "blurVibrancy": 2.0,
		"fullscreenOpacity": 0.5, "snapEnabled": true,
	}}}
	sections, unh, mapped := appearanceSettings(store)
	_, layoutUnh, _ := layoutSettings(store)
	toml := renderInputToml(sections)
	for _, bad := range []string{"red", "500"} {
		if strings.Contains(toml, bad) {
			t.Errorf("invalid value %q reached the TOML:\n%s", bad, toml)
		}
	}
	// A translucent fullscreen choice still writes the bool half.
	if !strings.Contains(toml, "opaque_fullscreen = false") {
		t.Fatalf("fullscreenOpacity 0.5 did not write opaque_fullscreen=false:\n%s", toml)
	}
	reported := map[string]bool{}
	for _, row := range append(unh, layoutUnh...) {
		reported[row.Key] = true
	}
	for _, key := range []string{"desktop.appearance.activeBorder", "desktop.appearance.blurSize",
		"desktop.appearance.blurVibrancy", "desktop.appearance.fullscreenOpacity", "desktop.appearance.snapEnabled"} {
		if !reported[key] {
			t.Errorf("%s was not reported unhonoured: %+v", key, unh)
		}
		if !mapped[key] && key != "desktop.appearance.snapEnabled" {
			t.Errorf("%s was not consumed", key)
		}
	}
}

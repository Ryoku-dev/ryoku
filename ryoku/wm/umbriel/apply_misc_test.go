package main

import (
	"strings"
	"testing"
)

func TestMiscEnvironmentAppsAutostart(t *testing.T) {
	store := map[string]any{"desktop": map[string]any{
		"env": []any{
			map[string]any{"key": "FOO", "value": "bar"},
			map[string]any{"key": "WAYLAND_DISPLAY", "value": "wayland-9"},
			map[string]any{"key": "bad-name", "value": "x"},
			map[string]any{"key": "NUMBER", "value": 3.0},
			map[string]any{"key": "  ", "value": "skipped"},
		},
		"apps": map[string]any{"browser": "helium-browser", "terminal": "kitty", "editor": "code"},
		"autostart": []any{
			map[string]any{"command": "ryoku-shell start"},
			map[string]any{"command": " "},
		},
	}}
	sections, unh, mapped := miscSettings(store)
	toml := renderInputToml(sections)
	for _, want := range []string{
		`FOO = "bar"`, `BROWSER = "helium-browser"`, `TERMINAL = "kitty"`,
		`autostart = ["ryoku-shell start"]`,
	} {
		if !strings.Contains(toml, want) {
			t.Errorf("rendered config missing %q:\n%s", want, toml)
		}
	}
	for _, bad := range []string{"WAYLAND_DISPLAY", "bad-name"} {
		if strings.Contains(toml, bad) {
			t.Errorf("blocked entry %q reached the TOML:\n%s", bad, toml)
		}
	}
	if len(unh) != 3 {
		t.Fatalf("want three reported entries, got %+v", unh)
	}
	for _, key := range []string{"desktop.apps.editor", "desktop.apps.browser", "desktop.autostart", "desktop.env"} {
		if !mapped[key] {
			t.Errorf("%s was not consumed", key)
		}
	}
}

func TestMiscExclusiveRows(t *testing.T) {
	store := map[string]any{"wm": map[string]any{"umbriel": map[string]any{
		"showCheatsheet":                       false,
		"xwayland":                             false,
		"overview":                             map[string]any{"zoom": 0.6, "spread": map[string]any{"allOutputs": false}},
		"effects":                              map[string]any{"border": "pulse", "maxFps": 120.0},
		"hotCorners":                           map[string]any{"topLeft": map[string]any{"enabled": true, "delayMs": 250.0, "action": "overview-toggle"}},
		"screencastDisableDynamicConfirmation": true,
	}}}
	sections, unh, _ := miscSettings(store)
	toml := renderInputToml(sections)
	for _, want := range []string{
		"show_cheatsheet = false", "xwayland = false",
		"zoom = 0.6", "all_outputs = false",
		`border = "pulse"`, "max_fps = 120",
		"enabled = true", "delay_ms = 250", `action = "overview-toggle"`,
		"disable_dynamic_confirmation = true",
	} {
		if !strings.Contains(toml, want) {
			t.Errorf("rendered config missing %q:\n%s", want, toml)
		}
	}
	if len(unh) != 0 {
		t.Fatalf("unexpected unhonoured: %+v", unh)
	}
}

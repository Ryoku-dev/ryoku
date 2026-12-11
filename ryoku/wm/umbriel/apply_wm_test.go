package main

import (
	"strings"
	"testing"
)

func TestWmSettingsMapping(t *testing.T) {
	store := map[string]any{
		"wm": map[string]any{"umbriel": map[string]any{
			"warpMouseToFocus":              true,
			"focusFollowsMouseScroll":       0.5,
			"workspaceAutoBackAndForth":     true,
			"modKey":                        "Alt",
			"dndEdgeViewScrollTriggerWidth": 40.0,
			"dndEdgeViewScrollDelayMs":      150.0,
			"dndEdgeViewScrollMaxSpeed":     1500.0,
		}},
		"desktop": map[string]any{"input": map[string]any{"followMouse": 1.0}},
	}
	sections, unhonored, mapped := wmSettings(store)
	toml := renderInputToml(sections)
	for _, want := range []string{
		"[input.cursor]", "follows_focus = true",
		"[input.focus]", `follows_mouse = "sloppy"`, "follows_mouse_max_scroll = 0.5",
		"[input.drag_edge_scroll]", "trigger_zone = 40", "delay_ms = 150", "max_speed = 1500",
		"[general]", `mod_key = "Alt"`,
		"[workspaces]", "back_and_forth = true",
	} {
		if !strings.Contains(toml, want) {
			t.Fatalf("rendered config missing %q:\n%s", want, toml)
		}
	}
	if len(unhonored) != 0 {
		t.Fatalf("got %d unhonored rows, want 0: %+v", len(unhonored), unhonored)
	}
	if !mapped["wm.umbriel.modKey"] || !mapped["desktop.input.followMouse"] {
		t.Fatalf("store keys were not consumed: %+v", mapped)
	}
}

func TestWmSettingsReportsWhatUmbrielCannotWrite(t *testing.T) {
	for _, tc := range []struct {
		follow  float64
		written string
	}{{0, `follows_mouse = "off"`}, {1, `follows_mouse = "sloppy"`}, {2, `follows_mouse = "off"`}} {
		sections, unhonored, _ := wmSettings(map[string]any{"desktop": map[string]any{"input": map[string]any{"followMouse": tc.follow}}})
		if toml := renderInputToml(sections); !strings.Contains(toml, tc.written) || len(unhonored) != 0 {
			t.Fatalf("followMouse %v: %q, unhonored %+v", tc.follow, toml, unhonored)
		}
	}
	store := map[string]any{
		"wm": map[string]any{"umbriel": map[string]any{
			"modKey":                   "Hyper",
			"dndEdgeViewScrollDelayMs": 1.5,
		}},
		"desktop": map[string]any{"input": map[string]any{"followMouse": 3.0}},
	}
	sections, unhonored, mapped := wmSettings(store)
	if toml := renderInputToml(sections); strings.Contains(toml, "follows_mouse") || strings.Contains(toml, "mod_key") || strings.Contains(toml, "delay_ms") {
		t.Fatalf("wrote a value Umbriel cannot use:\n%s", toml)
	}
	got := map[string]bool{}
	for _, u := range unhonored {
		got[u.Key] = true
	}
	for _, key := range []string{"desktop.input.followMouse", "wm.umbriel.modKey", "wm.umbriel.dndEdgeViewScrollDelayMs"} {
		if !got[key] || !mapped[key] {
			t.Fatalf("%s not reported unhonored: %+v", key, unhonored)
		}
	}
}

func TestForeignSettingsAndMalformedShortcutsAreReportedOnce(t *testing.T) {
	store := map[string]any{"wm": map[string]any{
		"niri":    map[string]any{"a": 1.0, "b": 2.0},
		"umbriel": map[string]any{"unknownKnob": true},
	}}
	rows := unconsumedLeaves(store, map[string]bool{})
	if len(rows) != 2 || rows[0].Key != "wm.niri" || rows[1].Key != "wm.umbriel.unknownKnob" {
		t.Fatalf("want one line for niri and one per Umbriel key, got %+v", rows)
	}
	_, _, _, malformed := storeBinds(map[string]any{"desktop": map[string]any{
		"keybindRebinds":  map[string]any{"SUPER + Q": 5.0},
		"keybindDisabled": []any{true},
	}})
	if len(malformed) != 2 {
		t.Fatalf("malformed shortcuts not reported: %+v", malformed)
	}
}

// A failed type assertion yields 0, which reads as click focus, so a mistyped
// value would be written silently instead of reported.
func TestFollowMouseRejectsAWrongType(t *testing.T) {
	for _, value := range []any{"always", true, nil, []any{1}} {
		store := map[string]any{"desktop": map[string]any{"input": map[string]any{"followMouse": value}}}
		sections, unhonored, mapped := wmSettings(store)
		if len(sections["input.focus"]) != 0 {
			t.Fatalf("followMouse %v wrote %v", value, sections["input.focus"])
		}
		if len(unhonored) != 1 || unhonored[0].Key != "desktop.input.followMouse" {
			t.Fatalf("followMouse %v reported %+v", value, unhonored)
		}
		if !mapped["desktop.input.followMouse"] {
			t.Fatalf("followMouse %v was left for the leaf sweep to report again", value)
		}
	}
}

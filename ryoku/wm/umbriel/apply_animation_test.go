package main

import (
	"strings"
	"testing"
)

func TestAnimationNeutralMapping(t *testing.T) {
	store := map[string]any{"desktop": map[string]any{"appearance": map[string]any{
		"animations": true, "animatedBorder": true, "wobblyWindows": true,
		"windowStyle": "pop", "dimInactive": true, "dimStrength": 0.4, "dimModal": false,
	}}}
	sections, unh, _ := animationSettings(store)
	toml := renderInputToml(sections)
	for _, want := range []string{
		"[animation]\nenabled = true",
		"[animation.border]\nenabled = true",
		"[animation.windows_move]\ncurve = \"spring:0.65,160\"",
		"[animation.windows_drag]\nphysics = true",
		"[animation.windows_in]\nstyle = \"popin\"",
		"[animation.windows_out]\nstyle = \"popin\"",
		"[animation.dim_unfocused]\ndim = 0.4",
		"[animation.dialogs]\ndim = 0",
	} {
		if !strings.Contains(toml, want) {
			t.Errorf("rendered config missing %q:\n%s", want, toml)
		}
	}
	if len(unh) != 0 {
		t.Fatalf("unexpected unhonoured: %+v", unh)
	}
}

func TestAnimationPerKindRows(t *testing.T) {
	store := map[string]any{"wm": map[string]any{"umbriel": map[string]any{
		"animationDurationMs": 400.0,
		"windowsDragPhysics":  true,
		"anim": map[string]any{
			"windowsIn": map[string]any{"enabled": false, "durationMs": 120.0, "style": "zoom", "scale": 0.25},
			"layers":    map[string]any{"enabled": true},
			"dialogs":   map[string]any{"dim": 0.6},
		},
	}}}
	sections, unh, _ := animationSettings(store)
	toml := renderInputToml(sections)
	for _, want := range []string{
		"duration_ms = 400",
		"[animation.windows_in]\nduration_ms = 120\nenabled = false",
		`style = "zoom"`, "scale = 0.25",
		"[animation.layers]\nenabled = true",
		"[animation.dialogs]\ndim = 0.6",
		"[animation.windows_drag]\nphysics = true",
	} {
		if !strings.Contains(toml, want) {
			t.Errorf("rendered config missing %q:\n%s", want, toml)
		}
	}
	if len(unh) != 0 {
		t.Fatalf("unexpected unhonoured: %+v", unh)
	}
}

func TestAnimationInvalidStyleIsReported(t *testing.T) {
	store := map[string]any{
		"desktop": map[string]any{"appearance": map[string]any{"windowStyle": "spin"}},
		"wm": map[string]any{"umbriel": map[string]any{"anim": map[string]any{
			"windowsIn": map[string]any{"style": "explode"},
		}}},
	}
	_, unh, mapped := animationSettings(store)
	reported := map[string]bool{}
	for _, row := range unh {
		reported[row.Key] = true
	}
	for _, key := range []string{"desktop.appearance.windowStyle", "wm.umbriel.anim.windowsIn.style"} {
		if !reported[key] || !mapped[key] {
			t.Errorf("%s not reported+consumed: %+v", key, unh)
		}
	}
}

// Stores the daemon seeded from an earlier defaults verb carry the anim
// curve/style leaves at their seed values. Those seeds must not shadow the
// neutral writers, while a curve the user actually chose still wins.
func TestSeededAnimLeavesDoNotShadowNeutralWriters(t *testing.T) {
	store := map[string]any{
		"desktop": map[string]any{"appearance": map[string]any{
			"wobblyWindows": true, "windowStyle": "slide",
		}},
		"wm": map[string]any{"umbriel": map[string]any{"anim": map[string]any{
			"windowsMove": map[string]any{"curve": "easeout"},
			"windowsIn":   map[string]any{"style": "popin"},
		}}},
	}
	sections, unh, _ := animationSettings(store)
	toml := renderInputToml(sections)
	if !strings.Contains(toml, `curve = "spring:0.65,160"`) {
		t.Fatalf("seeded easeout shadowed the wobble spring:\n%s", toml)
	}
	if !strings.Contains(toml, `style = "slide"`) {
		t.Fatalf("seeded popin shadowed the window style:\n%s", toml)
	}
	if len(unh) != 0 {
		t.Fatalf("unexpected unhonoured: %+v", unh)
	}

	store["wm"].(map[string]any)["umbriel"].(map[string]any)["anim"].(map[string]any)["windowsMove"].(map[string]any)["curve"] = "spring:1,900"
	sections, _, _ = animationSettings(store)
	if toml := renderInputToml(sections); !strings.Contains(toml, `curve = "spring:1,900"`) {
		t.Fatalf("explicit curve lost to the neutral wobble:\n%s", toml)
	}
}

// Wobble drives both halves (move spring and drag physics); the exclusive
// physics toggle overrides the physics half when explicitly on.
func TestWobbleDrivesDragPhysics(t *testing.T) {
	store := map[string]any{"desktop": map[string]any{"appearance": map[string]any{"wobblyWindows": true}}}
	sections, _, _ := animationSettings(store)
	if toml := renderInputToml(sections); !strings.Contains(toml, "physics = true") {
		t.Fatalf("wobble did not enable drag physics:\n%s", toml)
	}
	store["wm"] = map[string]any{"umbriel": map[string]any{"windowsDragPhysics": false}}
	sections, _, _ = animationSettings(store)
	if toml := renderInputToml(sections); !strings.Contains(toml, "physics = true") {
		t.Fatalf("seeded false shadowed the wobble physics:\n%s", toml)
	}
	store["desktop"].(map[string]any)["appearance"].(map[string]any)["wobblyWindows"] = false
	store["wm"].(map[string]any)["umbriel"].(map[string]any)["windowsDragPhysics"] = true
	sections, _, _ = animationSettings(store)
	if toml := renderInputToml(sections); !strings.Contains(toml, "physics = true") {
		t.Fatalf("explicit physics did not win over wobble off:\n%s", toml)
	}
}

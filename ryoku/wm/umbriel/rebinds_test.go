package main

import (
	"strings"
	"testing"

	wm "ryoku-wm"
)

func TestRenderBindsShippedTable(t *testing.T) {
	body, _ := renderBinds(nil, nil, nil, wm.NumberRowFor("us", ""))
	if !strings.HasPrefix(body, "[keybinds]\n") {
		t.Fatalf("missing table header:\n%s", body[:80])
	}
	for _, chord := range []string{`"Mod+Q"`, `"Mod+Shift+P"`, `"Mod+P"`, `"Mod+WheelUp"`, `"Alt+Tab"`} {
		if !strings.Contains(body, chord) {
			t.Fatalf("missing shipped chord %s", chord)
		}
	}
	if strings.Contains(body, "does not generate keybinds") {
		t.Fatal("shipped template was not used")
	}
}

func TestRenderBindsRebindMovesChord(t *testing.T) {
	body, unh := renderBinds(map[string]string{"SUPER + Q": "SUPER + X"}, nil, nil, wm.NumberRowFor("us", ""))
	if !strings.Contains(body, `"Mod+X" = { action = "spawn jq `) {
		t.Fatalf("rebind not rendered:\n%s", body[:400])
	}
	if strings.Contains(body, `"Mod+Q" =`) {
		t.Fatal("old chord still bound")
	}
	if len(unh) != 0 {
		t.Fatalf("unexpected unhonoured: %+v", unh)
	}
}

func TestRenderBindsFamilyRebind(t *testing.T) {
	body, unh := renderBinds(map[string]string{"SUPER + {n}": "CTRL + {n}"}, nil, nil, wm.NumberRowFor("us", ""))
	if !strings.Contains(body, `"Ctrl+1" = "workspace-switch --index 1"`) {
		t.Fatalf("family rebind not rendered:\n%s", body[:400])
	}
	if strings.Contains(body, `"Mod+1" =`) {
		t.Fatal("old family chord still bound")
	}
	if len(unh) != 0 {
		t.Fatalf("unexpected unhonoured: %+v", unh)
	}
}

func TestRenderBindsRejectsDuplicateTargets(t *testing.T) {
	// Two rebinds onto the same target would emit the chord twice, which
	// Umbriel rejects as a redefinition and breaks the whole config.
	body, unh := renderBinds(map[string]string{
		"SUPER + Q": "SUPER + Z",
		"SUPER + W": "SUPER + Z",
	}, nil, nil, wm.NumberRowFor("us", ""))
	if n := strings.Count(body, `"Mod+Z"`); n != 1 {
		t.Fatalf("target chord emitted %d times:\n%s", n, body)
	}
	if len(unh) != 1 {
		t.Fatalf("expected one unhonoured collision, got %+v", unh)
	}
}

func TestRenderBindsPermutationRebindsBothLand(t *testing.T) {
	// The user who swaps two chords: each target is vacated by the other's
	// move, so neither rebind may be reported as colliding with a shipped
	// chord. This is the shape a long-lived store actually carries.
	body, unh := renderBinds(map[string]string{
		"SUPER + A": "SUPER + V",
		"SUPER + V": "SUPER + G",
	}, nil, nil, wm.NumberRowFor("us", ""))
	if !strings.Contains(body, `"Mod+V" = { action = "window-toggle-floating"`) {
		t.Fatalf("permuted float bind missing:\n%s", body[:600])
	}
	if !strings.Contains(body, `"Mod+G" = "spawn ryoku-shell clipboard"`) {
		t.Fatalf("permuted clipboard bind missing:\n%s", body[:600])
	}
	if len(unh) != 0 {
		t.Fatalf("unexpected unhonoured: %+v", unh)
	}
}

func TestRenderBindsRebindOntoSwitchedOffChord(t *testing.T) {
	// A switched-off row frees its chord: a rebind onto it claims it instead
	// of being rejected, matching niri's total-table resolution.
	body, unh := renderBinds(
		map[string]string{"SUPER + Q": "SUPER + C"},
		[]string{"SUPER + C"},
		nil, wm.NumberRowFor("us", ""),
	)
	if !strings.Contains(body, `"Mod+C" = { action = "spawn jq `) {
		t.Fatalf("rebind onto the freed chord not rendered:\n%s", body[:600])
	}
	if strings.Contains(body, `"Mod+Q" =`) {
		t.Fatal("old chord still bound")
	}
	if len(unh) != 0 {
		t.Fatalf("unexpected unhonoured: %+v", unh)
	}
}

func TestRenderBindsSourceSwitchedOffEmitsNothing(t *testing.T) {
	body, _ := renderBinds(map[string]string{"SUPER + Q": "SUPER + Z"}, []string{"SUPER + Q"}, nil, wm.NumberRowFor("us", ""))
	if strings.Contains(body, "Mod+Z") || strings.Contains(body, `"Mod+Q" =`) {
		t.Fatalf("a switched-off bind was emitted:\n%s", body[:600])
	}
}

func TestRenderBindsCustomBindsWinTheirChord(t *testing.T) {
	body, unh := renderBinds(nil, nil, []customBind{
		{Keys: "SUPER + Q", Action: "exec", Value: "kitty"},
		{Keys: "SUPER + Z", Action: "workspace", Value: "3"},
		{Keys: "SUPER + X", Action: "submap", Value: ""},
	}, wm.NumberRowFor("us", ""))
	if !strings.Contains(body, `"Mod+Q" = "spawn kitty"`) {
		t.Fatalf("custom exec bind missing:\n%s", body[:600])
	}
	if strings.Contains(body, "window-close") {
		t.Fatal("custom bind did not displace the static default")
	}
	if !strings.Contains(body, `"Mod+Z" = "workspace-switch --index 3"`) {
		t.Fatalf("custom workspace bind missing:\n%s", body[:600])
	}
	if len(unh) != 1 || unh[0].Key != "desktop.keybinds[2]" {
		t.Fatalf("unexpressible custom bind not reported: %+v", unh)
	}
}

func TestRenderBindsDisabled(t *testing.T) {
	body, _ := renderBinds(nil, []string{"SUPER + Q"}, nil, wm.NumberRowFor("us", ""))
	if strings.Contains(body, `"Mod+Q" =`) {
		t.Fatal("disabled chord still bound")
	}
}

func TestRenderBindsUnhonoured(t *testing.T) {
	// The mouse-button rebind cannot be expressed and is reported. The pin
	// rebind onto Super+Q wins that chord over the static close default,
	// matching niri, so it is honoured rather than reported.
	body, unh := renderBinds(map[string]string{
		"SUPER + Q":         "SUPER + mouse:272",
		"SUPER + SHIFT + P": "SUPER + Q",
	}, nil, nil, wm.NumberRowFor("us", ""))
	if len(unh) != 1 || unh[0].Key != "desktop.keybindRebinds.SUPER + Q" {
		t.Fatalf("expected only the unexpressible rebind reported, got %+v", unh)
	}
	if !strings.Contains(body, `"Mod+Q" = { action = "window-toggle-pinned"`) {
		t.Fatalf("winning rebind missing:\n%s", body[:600])
	}
	if strings.Contains(body, "window-close") {
		t.Fatal("displaced static default still bound")
	}
}

func TestUmbrielChord(t *testing.T) {
	cases := map[string]string{
		"SUPER + Q":           "Mod+Q",
		"SUPER + SHIFT + P":   "Mod+Shift+P",
		"SHIFT + SUPER + L":   "Mod+Shift+L",
		"SUPER + mouse_up":    "Mod+WheelUp",
		"SUPER + comma":       "Mod+Comma",
		"ALT + Tab":           "Alt+Tab",
		"ALT + mouse:273":     "Alt+MouseRight",
		"XF86AudioNext":       "XF86AudioNext",
		"SUPER + bracketleft": "Mod+bracketleft",
	}
	for in, want := range cases {
		got, ok := umbrielChord(in)
		if !ok || got != want {
			t.Fatalf("umbrielChord(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	if _, ok := umbrielChord("SUPER + mouse:272"); ok {
		t.Fatal("mouse drag chord should be unsupported")
	}
}

// Umbriel 1.1 runs keybinds.<chord>.release as the keys are let go. A custom
// bind saved with release must render as a release-only bind, or push to talk
// would fire on the press.
func TestRenderBindsCarriesRelease(t *testing.T) {
	body, unh := renderBinds(nil, nil, []customBind{
		{Keys: "SUPER + F9", Action: "exec", Value: "talk", Release: true},
		{Keys: "SUPER + F10", Action: "exec", Value: "kitty"},
	}, wm.NumberRowFor("us", ""))
	if len(unh) != 0 {
		t.Fatalf("release bind reported: %+v", unh)
	}
	if !strings.Contains(body, `"Mod+F9" = { release = "spawn talk" }`) {
		t.Fatalf("release bind missing:\n%s", body)
	}
	if !strings.Contains(body, `"Mod+F10" = "spawn kitty"`) {
		t.Fatalf("press bind changed:\n%s", body)
	}
}

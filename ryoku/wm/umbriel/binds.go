package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	wm "ryoku-wm"
)

// legendCopy overrides the shared catalogue's wording for rows whose action
// differs on Umbriel. Only the legend text changes; the IDs and chords stay the
// same so rebinds and the other providers are unaffected.
var legendCopy = map[string]struct{ label, hint string }{
	"window.resize":              {"Step window width", "Cycle the window through its preset widths"},
	"workspace.overviewDesktops": {"Next scratchpad window", "Focus the next window the scratchpad shows"},
}

// unboundReasons say why Umbriel registers no chord for a row.
var unboundReasons = map[string]string{
	"mouse.move":        "Umbriel moves a window when you hold the main modifier key and drag.",
	"mouse.resize":      "Umbriel resizes a window when you hold the main modifier key and drag with the right button.",
	"workspace.desktop": "Umbriel has no groups of workspaces to switch between.",
}

// runBinds prints the effective keybind legend: every catalogue row with its
// chord resolved by the same code that writes rebinds.toml. A rebind the writer
// rejected, or a disabled chord, is reported the same way here, so the Hub and
// Super+K show what the compositor actually does.
func runBinds(args []string) error {
	store := map[string]any{}
	if len(args) > 0 {
		s, err := readStore(args[0])
		if err != nil {
			return err
		}
		store = s
	} else if dir := umbrielConfigDir(); dir != "" {
		// The seam asks with no path, as on niri: read the user's store, so the
		// Hub and Super+K see their rebinds and custom binds. A missing or
		// unreadable store leaves the shipped legend, as niri and Hyprland do.
		if s, err := readStore(filepath.Join(filepath.Dir(dir), "ryoku", "desktop.json")); err == nil {
			store = s
		}
	}
	rebinds, disabled, customs, malformed := storeBinds(store)
	_, effective, accepted, unhonored := resolvedBinds(rebinds, disabled, customs)
	// A rejected rebind is recorded under its own source chord and under the
	// first Umbriel chord that source stands for, so a family member rejects
	// with the reason the family row shows.
	reason := map[string]string{}
	for _, u := range append(malformed, unhonored...) {
		from := strings.TrimPrefix(u.Key, "desktop.keybindRebinds.")
		reason[from] = u.Reason
		if src := chordAliases(from); len(src) > 0 {
			reason[src[0]] = u.Reason
		}
	}
	acceptedFrom := make([]string, 0, len(accepted))
	for from := range accepted {
		acceptedFrom = append(acceptedFrom, from)
	}
	sort.Strings(acceptedFrom)

	number := storeNumberRow(store)
	shipped := wm.ShippedBinds()
	rows := make([]wm.BindRow, 0, len(shipped))
	for _, b := range shipped {
		if copy, ok := legendCopy[b.ID]; ok {
			b.Label = copy.label
			b.Hint = copy.hint
		}
		row := wm.BindRow{
			ID: b.ID, Category: b.Category, Label: b.Label, Hint: b.Hint,
			Keys: wm.DisplayKeys(b.Chord), Default: b.Chord, Chord: b.Chord,
			Kind: b.Kind, Rebindable: !b.Locked, Locked: b.Locked, NoDisable: b.NoDisable,
		}
		if chord := number.Shipped(b.Chord); chord != b.Chord {
			row.LayoutChord, row.Chord, row.Keys = chord, chord, wm.DisplayKeys(chord)
		}
		// A family resolves as one row, so its first member speaks for all ten.
		aliases := chordAliases(b.Chord)
		if len(aliases) == 0 {
			row.Rebindable = false
			row.Unhonored = cmp.Or(unboundReasons[b.ID], "Umbriel has no key for this chord.")
			rows = append(rows, row)
			continue
		}
		eff, bound := effective[aliases[0]]
		switch {
		case !bound:
			row.Rebindable = false
			row.Unhonored = cmp.Or(unboundReasons[b.ID], "Umbriel has no binding for this shortcut.")
		case eff == "":
			row.Keys, row.Chord, row.Disabled = nil, "", true
		case eff != aliases[0]:
			// Only an accepted rebind moves the row, so a rejected one can
			// never be presented as effective.
			for _, from := range acceptedFrom {
				if src := chordAliases(from); len(src) > 0 && src[0] == aliases[0] {
					row.Chord, row.Keys = accepted[from], wm.DisplayKeys(accepted[from])
				}
			}
		}
		if r, ok := reason[b.Chord]; ok {
			row.Unhonored = r
		} else if r, ok := reason[aliases[0]]; ok {
			row.Unhonored = r
		}
		rows = append(rows, row)
	}

	// The layout cycle bind is Umbriel-only (Hyprdrive's Super+Shift+L on
	// Hyprland), so it lists after the shared catalogue, before custom
	// binds. It is not rebindable: the catalogue has no row for it.
	if eff, bound := effective["Mod+Shift+L"]; bound {
		row := wm.BindRow{
			ID: "workspace.cycleLayout", Category: "Workspaces",
			Label: "Cycle tiling layout", Hint: "Cycle this workspace through scrolling, split, main and stack layouts",
			Keys: wm.DisplayKeys("SUPER + SHIFT + L"), Default: "SUPER + SHIFT + L", Chord: "SUPER + SHIFT + L",
			Kind: wm.BindWM, Rebindable: false,
		}
		if eff == "" {
			row.Keys, row.Chord = nil, ""
			row.Unhonored = "Another shortcut uses this chord on Umbriel."
		}
		rows = append(rows, row)
	}

	// Custom binds list after the catalogue, as on niri, marked unhonored
	// when Umbriel cannot express the action or the chord, or another bind
	// already claimed the chord.
	reasonByIndex := map[int]string{}
	for _, u := range append(malformed, unhonored...) {
		var idx int
		if _, err := fmt.Sscanf(u.Key, "desktop.keybinds[%d]", &idx); err == nil {
			reasonByIndex[idx] = u.Reason
		}
	}
	for i, k := range customs {
		action, reason := umbrielCustomAction(k)
		if action == "" && reason == "" {
			continue
		}
		chord := strings.TrimSpace(k.Keys)
		row := wm.BindRow{
			ID: fmt.Sprintf("custom.%d", i), Category: "Custom",
			Label: wm.CustomBindLabel(k.Action, k.Value),
			Keys:  wm.DisplayKeys(chord), Default: chord, Chord: chord,
			Kind: wm.BindCustom, Rebindable: false,
		}
		switch {
		case action == "":
			row.Unhonored = reason
		default:
			if _, ok := umbrielChord(chord); !ok {
				row.Unhonored = "Umbriel can't use this key combination."
			}
		}
		if r, ok := reasonByIndex[i]; ok {
			row.Unhonored = r
		}
		rows = append(rows, row)
	}
	return json.NewEncoder(stdout).Encode(rows)
}

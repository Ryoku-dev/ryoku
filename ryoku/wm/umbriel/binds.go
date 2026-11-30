package main

import (
	"encoding/json"
	"strings"

	wm "ryoku-wm"
)

// legendCopy overrides the shared catalogue's wording for rows whose action
// differs on Umbriel. The catalogue's wheel rows are named for workspace
// switching, but on the scrolling layout they step focus through columns,
// matching the user's niri setup. Only the legend text changes; the IDs and
// chords stay the same so rebinds and the other providers are unaffected.
var legendCopy = map[string]struct{ label, hint string }{
	"workspace.prevWheel": {"Focus left, wheel", "Scroll left through columns on the current workspace"},
	"workspace.nextWheel": {"Focus right, wheel", "Scroll right through columns on the current workspace"},
}

// runBinds prints the effective keybind legend: every catalogue row with its
// chord resolved by the same code that writes rebinds.toml. A rebind the writer
// rejected, or a disabled chord, is reported the same way here, so the Hub and
// Super+K show what the compositor actually does.
func runBinds(args []string) error {
	path := ""
	if len(args) > 0 {
		path = args[0]
	}
	store := map[string]any{}
	if path != "" {
		s, err := readStore(path)
		if err != nil {
			return err
		}
		store = s
	}
	rebinds, disabled, _ := storeBinds(store)
	_, effective, unhonored := resolvedBinds(rebinds, disabled)
	reason := map[string]string{}
	for _, u := range unhonored {
		reason[strings.TrimPrefix(u.Key, "desktop.keybindRebinds.")] = u.Reason
	}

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
		// A family resolves as one row, so its first member speaks for all ten.
		aliases := chordAliases(b.Chord)
		eff, bound := "", false
		if len(aliases) > 0 {
			eff, bound = effective[aliases[0]]
		}
		switch {
		case !bound:
			row.Rebindable = false
			row.Unhonored = "Umbriel has no binding for this shortcut."
		case eff == "":
			row.Keys, row.Chord, row.Disabled = nil, "", true
		case eff != aliases[0]:
			for from, to := range rebinds {
				if src := chordAliases(from); len(src) > 0 && src[0] == aliases[0] {
					row.Chord, row.Keys = to, wm.DisplayKeys(to)
				}
			}
		}
		if r, ok := reason[b.Chord]; ok {
			row.Unhonored = r
		}
		rows = append(rows, row)
	}
	return json.NewEncoder(stdout).Encode(rows)
}

package main

import (
	"encoding/json"
	"sort"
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
	rebinds, disabled, malformed := storeBinds(store)
	_, effective, accepted, unhonored := resolvedBinds(rebinds, disabled)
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
		if len(aliases) == 0 {
			row.Rebindable = false
			row.Unhonored = "Umbriel has no key for this chord."
			rows = append(rows, row)
			continue
		}
		eff, bound := effective[aliases[0]]
		acceptedHere := false
		for _, from := range acceptedFrom {
			if src := chordAliases(from); len(src) > 0 && src[0] == aliases[0] {
				acceptedHere = true
				break
			}
		}
		switch {
		case !bound:
			row.Rebindable = false
			row.Unhonored = "Umbriel has no binding for this shortcut."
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
		if !acceptedHere {
			if r, ok := reason[b.Chord]; ok {
				row.Unhonored = r
			} else if r, ok := reason[aliases[0]]; ok {
				row.Unhonored = r
			}
		}
		rows = append(rows, row)
	}
	return json.NewEncoder(stdout).Encode(rows)
}

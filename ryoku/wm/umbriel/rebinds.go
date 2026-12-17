package main

import (
	_ "embed"
	"fmt"
	"sort"
	"strconv"
	"strings"

	wm "ryoku-wm"
)

// The shipped bind table is the template every apply starts from. It is owned
// by the provider, not by the config payload: config.toml includes only the
// generated rebinds.toml, so a rebind cannot leave the old chord active as a
// duplicate the way a second include would.
//
//go:embed binds.toml
var defaultBinds []byte

// libeiGuard leads every bind Umbriel spawns. Umbriel 1.1.0 drops
// LIBEI_SOCKET from the programs it starts and refuses it in [environment],
// so agents there found no input; this puts it back while the session's
// socket is up, keeping a value already set. The command follows verbatim.
const libeiGuard = `[ -S "$XDG_RUNTIME_DIR/ryoku-eis-0" ] && ` + libeiDefault

// libeiDefault leads autostart entries without the socket check: they run
// before the shell has made the socket, so they take the session's value
// as the session environment sets it everywhere else.
const libeiDefault = `export LIBEI_SOCKET="${LIBEI_SOCKET:-ryoku-eis-0}"; `

// familyKeys are the keys a {n} or KP_{n} bind expands to, in catalogue order.
// Umbriel names the number pad by key position rather than digit, so the two
// families use different spellings for the same workspace numbers.
var familyKeys = [10]string{
	"1", "2", "3", "4", "5", "6", "7", "8", "9", "0",
}

var numpadKeys = [10]string{
	"KP_End", "KP_Down", "KP_Next", "KP_Left", "KP_Begin",
	"KP_Right", "KP_Home", "KP_Up", "KP_Prior", "KP_Insert",
}

// validKeyName accepts XKB-style key names (letters, digits and underscores,
// including KP_ and XF86_ families) and rejects tokens that cannot be a key.
func validKeyName(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') || r == '_' {
			continue
		}
		return false
	}
	return true
}

// umbrielChord turns a legend chord into the spelling Umbriel's keybind table
// uses. Only the differences are rewritten; every other key name is already
// the same. A chord Umbriel has no key for reports false.
func umbrielChord(chord string) (string, bool) {
	parts := strings.Split(chord, "+")
	if len(parts) == 0 {
		return "", false
	}
	// Modifiers canonicalise to Mod, Ctrl, Alt, Shift order: the store
	// preserves the order a chord was written in, and Shift+Mod+L must
	// land on the same Umbriel chord as Mod+Shift+L or the two spellings
	// bind twice and the compositor picks one unpredictably.
	modRank := map[string]int{"Mod": 0, "Ctrl": 1, "Alt": 2, "Shift": 3}
	var mods []string
	out := make([]string, 0, len(parts))
	for i, raw := range parts {
		tok := strings.TrimSpace(raw)
		if tok == "" {
			return "", false
		}
		if i < len(parts)-1 {
			switch strings.ToUpper(tok) {
			case "SUPER", "SUPERKEY", "MOD", "WIN", "META", "LOGO":
				mods = append(mods, "Mod")
			case "CTRL", "CONTROL":
				mods = append(mods, "Ctrl")
			case "ALT":
				mods = append(mods, "Alt")
			case "SHIFT":
				mods = append(mods, "Shift")
			default:
				return "", false
			}
			continue
		}
		switch tok {
		case "mouse_up":
			out = append(out, "WheelUp")
		case "mouse_down":
			out = append(out, "WheelDown")
		case "mouse:273":
			out = append(out, "MouseRight")
		case "comma":
			out = append(out, "Comma")
		case "period":
			out = append(out, "Period")
		case "equal", "minus":
			out = append(out, tok)
		default:
			if strings.HasPrefix(tok, "mouse:") || !validKeyName(tok) {
				return "", false
			}
			out = append(out, tok)
		}
	}
	sort.SliceStable(mods, func(i, j int) bool { return modRank[mods[i]] < modRank[mods[j]] })
	seen := map[string]bool{}
	ordered := make([]string, 0, len(mods)+len(out))
	for _, m := range mods {
		if !seen[m] {
			seen[m] = true
			ordered = append(ordered, m)
		}
	}
	ordered = append(ordered, out...)
	return strings.Join(ordered, "+"), true
}

// chordAliases expands one legend chord into the concrete Umbriel chords it
// stands for. A plain chord has one alias; a family has ten.
func chordAliases(chord string) []string {
	chord = strings.TrimSpace(chord)
	if strings.Contains(chord, "KP_{n}") {
		base := strings.ReplaceAll(chord, "KP_{n}", "%s")
		out := make([]string, 0, len(numpadKeys))
		for _, key := range numpadKeys {
			c, ok := umbrielChord(fmt.Sprintf(base, key))
			if ok {
				out = append(out, c)
			}
		}
		return out
	}
	if strings.Contains(chord, "{n}") {
		base := strings.ReplaceAll(chord, "{n}", "%s")
		out := make([]string, 0, len(familyKeys))
		for _, key := range familyKeys {
			c, ok := umbrielChord(fmt.Sprintf(base, key))
			if ok {
				out = append(out, c)
			}
		}
		return out
	}
	c, ok := umbrielChord(chord)
	if !ok {
		return nil
	}
	return []string{c}
}

// bindLine is one rendered line of the generated [keybinds] table.
type bindLine struct {
	chord string
	value string
}

// customBind is one user shortcut from desktop.keybinds, the store list the
// Hub's Shortcuts page writes. Release runs it as the keys are let go, which
// Umbriel renders as a bind with only a release action.
type customBind struct {
	Keys    string
	Action  string
	Value   string
	Release bool
}

// umbrielCustomAction maps a store keybind action onto its Umbriel action
// string, mirroring niri's customAction: exec spawns through the shell, the
// window actions take none, and the workspace actions take a one-based index.
// An unknown action yields a reason so the bind is reported, not dropped; an
// empty exec is degenerate and dropped silently.
func umbrielCustomAction(k customBind) (string, string) {
	switch k.Action {
	case "exec", "":
		if strings.TrimSpace(k.Value) == "" {
			return "", ""
		}
		return "spawn " + strings.TrimSpace(k.Value), ""
	case "close":
		return "window-close", ""
	case "fullscreen":
		return "window-toggle-fullscreen", ""
	case "togglefloating":
		return "window-toggle-floating", ""
	case "workspace":
		if n, ok := workspaceIndex(k.Value); ok {
			return fmt.Sprintf("workspace-switch --index %d", n), ""
		}
		return "", fmt.Sprintf("Umbriel needs a workspace number here, not %q.", k.Value)
	case "movetoworkspace":
		if n, ok := workspaceIndex(k.Value); ok {
			return fmt.Sprintf("window-move-to-workspace --index %d", n), ""
		}
		return "", fmt.Sprintf("Umbriel needs a workspace number here, not %q.", k.Value)
	case "movetoworkspacesilent":
		if n, ok := workspaceIndex(k.Value); ok {
			return fmt.Sprintf("window-move-to-workspace-silent --index %d", n), ""
		}
		return "", fmt.Sprintf("Umbriel needs a workspace number here, not %q.", k.Value)
	}
	return "", "Umbriel can't run this action from a shortcut."
}

// workspaceIndex parses a custom bind's workspace value as a one-based index
// in the range Umbriel's workspace selectors accept.
func workspaceIndex(v string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || n < 1 || n > 64 {
		return 0, false
	}
	return n, true
}

// resolvedBinds applies the store's custom binds, rebinds and disabled list to
// the shipped bind template and returns the effective table, each shipped
// chord's effective chord ("" when unbound), the rebinds it accepted, and the
// rows Umbriel cannot honour. Chords resolve to exactly one winner, custom
// over rebound over static as on niri, so a rebind onto a chord whose own bind
// moved away or was switched off claims it instead of being rejected; a
// rebind that loses its target to an earlier claim is reported rather than
// emitted twice. Both the generated rebinds.toml and the keybind legend are
// built from this one resolution, so a rejected rebind never shows as
// effective in the Hub.
func resolvedBinds(rebinds map[string]string, disabled []string, customs []customBind) ([]bindLine, map[string]string, map[string]string, []wm.Unhonored) {
	// Parse the shipped table the resolution starts from.
	var shipped []bindLine
	base := map[string]bool{}
	closeCheck := strings.Trim(tomlString(wm.ShellCloseCheck), `"`)
	for _, raw := range strings.Split(strings.Replace(string(defaultBinds), "{shellCloseCheck}", closeCheck, 1), "\n") {
		line := strings.TrimSpace(raw)
		if !strings.HasPrefix(line, `"`) {
			continue
		}
		at := strings.Index(line, `" = `)
		if at < 0 {
			continue
		}
		chord := line[1:at]
		shipped = append(shipped, bindLine{chord: chord, value: strings.TrimSpace(line[at+4:])})
		base[chord] = true
	}

	// A bind the user switched off claims nothing, rebound or not, so its
	// chord is free for another bind to take.
	off := map[string]bool{}
	for _, chord := range disabled {
		for _, alias := range chordAliases(chord) {
			off[alias] = true
		}
	}

	claimed := map[string]bool{}
	var lines []bindLine
	var unhonored []wm.Unhonored
	// Priority 1: user custom binds win every chord they take.
	for i, k := range customs {
		action, reason := umbrielCustomAction(k)
		if action == "" {
			if reason != "" {
				unhonored = append(unhonored, wm.Unhonored{Key: fmt.Sprintf("desktop.keybinds[%d]", i), Reason: reason})
			}
			continue
		}
		chord, ok := umbrielChord(strings.TrimSpace(k.Keys))
		if !ok {
			unhonored = append(unhonored, wm.Unhonored{Key: fmt.Sprintf("desktop.keybinds[%d]", i), Reason: "Umbriel can't use this key combination."})
			continue
		}
		if claimed[chord] {
			unhonored = append(unhonored, wm.Unhonored{Key: fmt.Sprintf("desktop.keybinds[%d]", i), Reason: "That chord is already bound by another custom shortcut."})
			continue
		}
		claimed[chord] = true
		value := tomlString(action)
		if k.Release {
			value = "{ release = " + value + " }"
		}
		lines = append(lines, bindLine{chord: chord, value: value})
	}

	accepted := map[string]string{}
	// rebindCandidate is one validated rebind awaiting its claim pass.
	type rebindCandidate struct {
		from, to   string
		froms, tos []string
	}
	var candidates []rebindCandidate
	// The Hub records a rebind over a chord the catalogue ships, which is the
	// only key a legend row is keyed by. A source naming one member of a family
	// would move one of ten keys the row stands for, leaving the legend unable
	// to show what the compositor does, so it is refused rather than applied.
	catalogueChords := map[string]bool{}
	for _, b := range wm.ShippedBinds() {
		catalogueChords[wm.NormChord(b.Chord)] = true
	}
	// Go map order is random; resolve sources in a stable order so two rebinds
	// competing for one target always produce the same winner.
	sources := make([]string, 0, len(rebinds))
	for from := range rebinds {
		sources = append(sources, from)
	}
	sort.Strings(sources)
	for _, from := range sources {
		to := rebinds[from]
		froms, tos := chordAliases(from), chordAliases(to)
		if len(froms) == 0 || len(tos) == 0 || len(froms) != len(tos) {
			unhonored = append(unhonored, wm.Unhonored{Key: "desktop.keybindRebinds." + from, Reason: "Umbriel cannot express this chord, or the new chord does not match the old one's key."})
			continue
		}
		if !catalogueChords[wm.NormChord(from)] {
			unhonored = append(unhonored, wm.Unhonored{Key: "desktop.keybindRebinds." + from, Reason: "A shortcut is rebound as a whole, and this is not one the desktop ships."})
			continue
		}
		// A source that is not shipped cannot be rebound; reject it so it does
		// not reserve a target another rebind needs.
		missing := false
		for _, chord := range froms {
			if !base[chord] {
				missing = true
				break
			}
		}
		if missing {
			unhonored = append(unhonored, wm.Unhonored{Key: "desktop.keybindRebinds." + from, Reason: "The original chord is not bound on Umbriel."})
			continue
		}
		candidates = append(candidates, rebindCandidate{from: from, to: to, froms: froms, tos: tos})
	}
	// Priority 2: rebound defaults claim their targets before the static
	// defaults, so a rebind onto another default's chord wins and the static
	// default drops. A member whose shipped chord was switched off claims
	// nothing. A family is one row in the Hub, so a single lost member
	// rejects the whole rebind rather than remapping the rest.
	remap := map[string]string{}
	for _, c := range candidates {
		type pair struct{ from, to string }
		var pairs []pair
		for i := range c.froms {
			if !off[c.froms[i]] {
				pairs = append(pairs, pair{c.froms[i], c.tos[i]})
			}
		}
		if len(pairs) == 0 {
			continue
		}
		collides := false
		for _, p := range pairs {
			if claimed[p.to] {
				collides = true
				break
			}
		}
		if collides {
			unhonored = append(unhonored, wm.Unhonored{Key: "desktop.keybindRebinds." + c.from, Reason: "That chord is already bound on Umbriel."})
			continue
		}
		for _, p := range pairs {
			remap[p.from] = p.to
			claimed[p.to] = true
		}
		accepted[c.from] = c.to
	}

	// Priority 3: static defaults take what is left. Every shipped chord
	// starts unbound in the legend's view and is filled only when its line
	// is emitted, so a displaced default reads as unbound, not enabled.
	effective := map[string]string{}
	for _, l := range shipped {
		effective[l.chord] = ""
	}
	for _, l := range shipped {
		from := l.chord
		if _, isRebound := remap[from]; isRebound {
			continue
		}
		if off[from] || claimed[from] {
			continue
		}
		claimed[from] = true
		effective[from] = from
		lines = append(lines, l)
	}
	for _, l := range shipped {
		to, isRebound := remap[l.chord]
		if !isRebound {
			continue
		}
		effective[l.chord] = to
		lines = append(lines, bindLine{chord: to, value: l.value})
	}
	sort.Slice(lines, func(i, j int) bool { return lines[i].chord < lines[j].chord })
	return lines, effective, accepted, unhonored
}

// layoutLines adds, for every digit, the symbol that key sends on each layout
// in use, after every other chord has claimed its own. The shipped chord a
// layout moves goes first, so the workspace it shared a key with can take it.
func layoutLines(lines []bindLine, effective map[string]string, number wm.NumberRow) []bindLine {
	claimed := map[string]bool{}
	for _, l := range lines {
		claimed[l.chord] = true
	}
	for i, l := range lines {
		moved, ok := umbrielChord(number.Shipped("SUPER + minus"))
		if ok && l.chord == "Mod+minus" && effective[l.chord] == l.chord && !claimed[moved] {
			lines[i].chord = moved
			claimed[moved] = true
			delete(claimed, l.chord)
		}
	}
	for _, l := range lines {
		for _, alias := range number.Aliases(strings.ReplaceAll(l.chord, "+", " + ")) {
			if chord, ok := umbrielChord(alias); ok && !claimed[chord] {
				claimed[chord] = true
				lines = append(lines, bindLine{chord: chord, value: l.value})
			}
		}
	}
	sort.Slice(lines, func(i, j int) bool { return lines[i].chord < lines[j].chord })
	return lines
}

// storeNumberRow is the top row of the layouts the store asks for.
func storeNumberRow(store map[string]any) wm.NumberRow {
	layout, _ := storeGet(store, "desktop.input.kbLayout")
	variant, _ := storeGet(store, "desktop.input.kbVariant")
	l, _ := layout.(string)
	v, _ := variant.(string)
	return wm.NumberRowFor(l, v)
}

// renderBinds renders the resolved table as a TOML keybind section.
func renderBinds(rebinds map[string]string, disabled []string, customs []customBind, number wm.NumberRow) (string, []wm.Unhonored) {
	lines, effective, _, unhonored := resolvedBinds(rebinds, disabled, customs)
	lines = layoutLines(lines, effective, number)
	// Values are TOML text here, shipped and custom alike, so the guard goes
	// in escaped, right after the action's "spawn ".
	guard := tomlString(libeiGuard)
	guard = guard[1 : len(guard)-1]
	var b strings.Builder
	b.WriteString("[keybinds]\n")
	for _, l := range lines {
		fmt.Fprintf(&b, "%q = %s\n", l.chord, strings.Replace(l.value, `"spawn `, `"spawn `+guard, 1))
	}
	return b.String(), unhonored
}

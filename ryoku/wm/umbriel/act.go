package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	wm "ryoku-wm"
)

// nightLightBackend is the gamma client the night light drives; the capability
// manifest names the same process so a consumer can tell the light is on.
const nightLightBackend = "wlsunset"

func runAct(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("act: missing action id")
	}
	id := wm.Action(args[0])
	rest := args[1:]

	switch id {
	case wm.ActionWindowFocus:
		if len(rest) < 1 {
			return fmt.Errorf("window.focus: missing window id")
		}
		return action("window-focus", windowField(rest[0]))

	case wm.ActionWindowClose:
		if len(rest) < 1 {
			return fmt.Errorf("window.close: missing window id")
		}
		return action("window-close", windowField(rest[0]))

	case wm.ActionWindowFullscreen:
		if len(rest) < 1 {
			return fmt.Errorf("window.fullscreen: missing window id")
		}
		return fullscreen(rest[0])

	case wm.ActionWindowSetFloating:
		if len(rest) != 2 || (rest[1] != "on" && rest[1] != "off") {
			return fmt.Errorf("window.setFloating: expected window id and on or off")
		}
		return setFloating(rest[0], rest[1] == "on")

	case wm.ActionWindowMoveToWorkspaceQuiet:
		if len(rest) < 2 {
			return fmt.Errorf("window.moveToWorkspaceQuiet: missing window id or workspace")
		}
		return moveToWorkspaceQuiet(rest[0], rest[1])

	case wm.ActionAppFocus:
		if len(rest) < 1 {
			return fmt.Errorf("app.focus: missing app id")
		}
		return focusApp(rest[0])

	case wm.ActionWindowFloat:
		if len(rest) < 1 {
			return fmt.Errorf("window.float: missing window id")
		}
		return action("window-toggle-floating", windowField(rest[0]))

	case wm.ActionWorkspaceFocus:
		if len(rest) < 1 {
			return fmt.Errorf("workspace.focus: missing workspace id")
		}
		return focusWorkspace(rest[0])

	case wm.ActionWorkspaceCycle:
		if len(rest) < 1 {
			return fmt.Errorf("workspace.cycle: missing delta")
		}
		n, err := strconv.Atoi(rest[0])
		if err != nil || n == 0 {
			return fmt.Errorf("workspace.cycle: bad delta %q", rest[0])
		}
		raw, err := query("workspaces")
		if err != nil {
			return err
		}
		var ws []uWorkspace
		if err := json.Unmarshal(raw, &ws); err != nil {
			return err
		}
		focus := ""
		rawOut, err := query("outputs")
		if err != nil {
			return err
		}
		var outs []uOutput
		if err := json.Unmarshal(rawOut, &outs); err != nil {
			return err
		}
		for _, o := range outs {
			if o.Focused {
				focus = o.Name
				break
			}
		}
		// Cycle only within the focused output's workspaces. Names repeat
		// across outputs, so a global index can step the wrong screen.
		if focus == "" {
			return fmt.Errorf("workspace.cycle: no focused output")
		}
		mine := make([]uWorkspace, 0, len(ws))
		for _, w := range ws {
			if w.Output == focus {
				mine = append(mine, w)
			}
		}
		at := -1
		for i, w := range mine {
			if w.Active {
				at = i
				break
			}
		}
		if at < 0 {
			return fmt.Errorf("workspace.cycle: no active workspace on the focused output")
		}
		if n < -at || n >= len(mine)-at {
			return fmt.Errorf("workspace.cycle: no workspace %d steps away", n)
		}
		return action("workspace-switch", workspaceField(mine[at+n]))

	case wm.ActionSessionExit:
		return action("session-quit", map[string]any{"skip_confirmation": true})

	case wm.ActionOutputPower:
		if len(rest) < 1 || (rest[0] != "on" && rest[0] != "off") {
			return fmt.Errorf("output.power: expected on|off")
		}
		name := "dpms-on"
		if rest[0] == "off" {
			name = "dpms-off"
		}
		var fields map[string]any
		if len(rest) > 1 {
			fields = outputField(rest[1])
		}
		return action(name, fields)

	case wm.ActionOutputFocusDirection:
		dir, err := direction(id, rest)
		if err != nil {
			return err
		}
		return action("output-focus-"+dir, nil)

	case wm.ActionWindowFocusDirection:
		dir, err := direction(id, rest)
		if err != nil {
			return err
		}
		return action("window-focus-"+dir, nil)

	case wm.ActionWindowMoveToOutputBy:
		dir, err := direction(id, rest)
		if err != nil {
			return err
		}
		return action("window-move-to-output-"+dir, nil)

	case wm.ActionWindowSummon:
		if len(rest) < 1 {
			return fmt.Errorf("window.summon: missing title")
		}
		return summon(rest[0])

	case wm.ActionOverviewToggle:
		return action("overview-toggle", nil)

	case wm.ActionOutputEnable:
		if len(rest) != 2 || (rest[1] != "on" && rest[1] != "off") {
			return fmt.Errorf("output.enable: expected <output> on|off")
		}
		name := "output-enable"
		if rest[1] == "off" {
			name = "output-disable"
		}
		return action(name, outputField(rest[0]))

	case wm.ActionOutputCycle:
		return cycleOutputs()

	case wm.ActionKeyboardCycleLayout:
		return action("keyboard-layout-next", nil)

	case wm.ActionWindowMoveToWorkspace:
		if len(rest) < 2 {
			return fmt.Errorf("window.moveToWorkspace: missing window id or workspace")
		}
		target, err := workspaceRef(rest[1])
		if err != nil {
			return fmt.Errorf("window.moveToWorkspace: %w", err)
		}
		// Umbriel moves the focused window only, so focus the target first.
		if err := action("window-focus", windowField(rest[0])); err != nil {
			return err
		}
		return action("window-move-to-workspace", workspaceField(target))

	case wm.ActionOutputRefresh:
		return refreshOutput(rest)

	case wm.ActionInputTouchpad:
		return touchpadAction(rest)

	case wm.ActionNightLightOn:
		// -T must sit strictly above -t or wlsunset refuses the config; the
		// fixed high keeps the run pinned at the user's temperature.
		return wm.NightlightStart(nightLightBackend, "-t", strconv.Itoa(wm.NightlightTemp(rest)), "-T", "30000")

	case wm.ActionNightLightOff:
		wm.NightlightStop(nightLightBackend)
		return nil

	case wm.ActionBorderColors:
		return borderColors(rest)

	case wm.ActionWorkspaceMoveToOutput:
		if len(rest) < 2 {
			return fmt.Errorf("workspace.moveToOutput: missing workspace id or output")
		}
		target, err := workspaceRef(rest[0])
		if err != nil {
			return fmt.Errorf("workspace.moveToOutput: %w", err)
		}
		fields := workspaceField(target)
		fields["destination"] = rest[1]
		return action("workspace-move-to-output", fields)

	case wm.ActionWorkspaceMoveToOutputBy:
		dir, err := direction(id, rest)
		if err != nil {
			return err
		}
		return action("workspace-move-to-output-"+dir, nil)

	case wm.ActionWorkspaceLayout:
		if len(rest) < 2 {
			return fmt.Errorf("workspace.layout: missing workspace or layout")
		}
		return workspaceLayout(rest[0], rest[1])

	case wm.ActionCursorSet:
		if len(rest) < 2 {
			return fmt.Errorf("cursor.set: missing theme or size")
		}
		return cursorSet(rest[0], rest[1])

	case wm.ActionCursorReassert:
		return cursorReassert()

	default:
		return fmt.Errorf("act %s: not supported by the Umbriel provider", id)
	}
}

// directions are the only values the directional actions accept. The action
// name is built by concatenation, so an unknown direction would name an action
// the compositor does not have.
var directions = map[string]bool{"left": true, "right": true, "up": true, "down": true}

func direction(id wm.Action, rest []string) (string, error) {
	if len(rest) < 1 {
		return "", fmt.Errorf("%s: missing direction", id)
	}
	dir := strings.TrimSpace(rest[0])
	if !directions[dir] {
		return "", fmt.Errorf("%s: direction must be left|right|up|down, got %q", id, rest[0])
	}
	return dir, nil
}

// windowField, outputField and workspaceField are the request fields the
// actions take: Umbriel's action_request names each a caller passes its own
// window, output or workspace, never a packed string.
func windowField(id string) map[string]any { return map[string]any{"window": id} }

func outputField(name string) map[string]any { return map[string]any{"output": name} }

// workspaceField selects a workspace by the one-based index Umbriel reports,
// scoped to its output so a window moves to that output's workspace and not to
// the same index on whichever output happens to be focused. A bare string is
// read as a workspace name, and the default numbered workspaces have none.
func workspaceField(w uWorkspace) map[string]any {
	fields := map[string]any{"workspace": w.Index}
	if w.Output != "" {
		fields["output"] = w.Output
	}
	return fields
}

// workspaceRef resolves the opaque state id to the workspace itself. An action
// takes a selector, not the handle, so every action naming a workspace resolves
// it here rather than passing the id straight through.
func workspaceRef(id string) (uWorkspace, error) {
	raw, err := query("workspaces")
	if err != nil {
		return uWorkspace{}, err
	}
	var ws []uWorkspace
	if err := json.Unmarshal(raw, &ws); err != nil {
		return uWorkspace{}, err
	}
	for _, w := range ws {
		if w.ID == id {
			return w, nil
		}
	}
	return uWorkspace{}, fmt.Errorf("unknown workspace %q", id)
}

// focusedWorkspaceRef is the active workspace on the focused output, the place
// window.summon raises a window onto.
func focusedWorkspaceRef() (uWorkspace, error) {
	raw, err := query("workspaces")
	if err != nil {
		return uWorkspace{}, err
	}
	var ws []uWorkspace
	if err := json.Unmarshal(raw, &ws); err != nil {
		return uWorkspace{}, err
	}
	rawOut, err := query("outputs")
	if err != nil {
		return uWorkspace{}, err
	}
	var outs []uOutput
	if err := json.Unmarshal(rawOut, &outs); err != nil {
		return uWorkspace{}, err
	}
	focus := ""
	for _, o := range outs {
		if o.Focused {
			focus = o.Name
			break
		}
	}
	if focus == "" {
		return uWorkspace{}, fmt.Errorf("no focused output")
	}
	for _, w := range ws {
		if w.Active && w.Output == focus {
			return w, nil
		}
	}
	return uWorkspace{}, fmt.Errorf("no active workspace on the focused output")
}

func focusWorkspace(id string) error {
	target, err := workspaceRef(id)
	if err != nil {
		return fmt.Errorf("workspace.focus: %w", err)
	}
	return action("workspace-switch", workspaceField(target))
}

// touchpadAction implements the Fn touchpad keys and the Hub toggle. The
// intent is persisted in a watched optional include, like niri's config-only
// route, so it survives logout. status prints on|off so a caller can restore
// exactly.
func touchpadAction(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("input.touchpad: expected on|off|toggle|status|restore")
	}
	dir := umbrielConfigDir()
	if dir == "" {
		return fmt.Errorf("input.touchpad: no Umbriel config dir")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	path := filepath.Join(dir, "touchpad.toml")
	current := true
	if body, err := os.ReadFile(path); err == nil {
		current = !touchpadDisabled(body)
	}
	switch args[0] {
	case "status":
		if current {
			fmt.Fprintln(stdout, "on")
		} else {
			fmt.Fprintln(stdout, "off")
		}
		return nil
	case "restore":
		// A caller that saved `status` can pass that value back so a temporary
		// change cannot leave the pad in the wrong state after a restore.
		if len(args) > 1 {
			switch args[1] {
			case "login":
				// The session start re-asserts what touchpad.toml already holds.
				return nil
			case "on":
				current = true
			case "off":
				current = false
			default:
				return fmt.Errorf("input.touchpad: restore state must be on|off, got %q", args[1])
			}
			return writeTouchpad(path, current)
		}
		return nil
	case "on":
		current = true
	case "off":
		current = false
	case "toggle":
		current = !current
	default:
		return fmt.Errorf("input.touchpad: unknown action %q", args[0])
	}
	return writeTouchpad(path, current)
}

func writeTouchpad(path string, enabled bool) error {
	body := fmt.Sprintf("# Written by ryoku wm act input.touchpad. Do not edit.\n[input.touchpad]\nenabled = %t\n", enabled)
	return os.WriteFile(path, []byte(body), 0o644)
}

// touchpadDisabled reads the recorded intent instead of matching a substring,
// so a comment or a differently spaced line cannot decide the pad's state. A
// file with no enabled key means Umbriel's own default, which is on.
func touchpadDisabled(body []byte) bool {
	for _, line := range strings.Split(string(body), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		key, value, ok := strings.Cut(trimmed, "=")
		if ok && strings.TrimSpace(key) == "enabled" {
			return strings.TrimSpace(value) == "false"
		}
	}
	return false
}

// cycleOutputs steps between "all outputs" and "one output", the display
// toggle key's job. It uses Umbriel's logical output actions, not DPMS, so a
// disabled output leaves the desktop layout rather than just going dark.
func cycleOutputs() error {
	raw, err := query("outputs")
	if err != nil {
		return err
	}
	var outs []uOutput
	if err := json.Unmarshal(raw, &outs); err != nil {
		return err
	}
	if len(outs) == 0 {
		return fmt.Errorf("output.cycle: the compositor reports no outputs")
	}
	enabled := 0
	keep := ""
	for _, o := range outs {
		if o.Enabled {
			enabled++
			if keep == "" {
				keep = o.Name
			}
		}
	}
	if enabled <= 1 {
		for _, o := range outs {
			if !o.Enabled {
				if err := action("output-enable", outputField(o.Name)); err != nil {
					return err
				}
			}
		}
		return nil
	}
	for _, o := range outs {
		if o.Enabled && o.Name != keep {
			if err := action("output-disable", outputField(o.Name)); err != nil {
				return err
			}
		}
	}
	return nil
}

// summon raises an already-open window to the current workspace and focuses it.
// ryoku-summon always passes a title: or app-id: selector, and an unprefixed
// one is a title, so all three are honoured here. A selector that reaches the
// compositor verbatim never matches a window and the keybind silently falls
// through to launching a second instance.
func summon(selector string) error {
	value := strings.TrimSpace(selector)
	byAppID := false
	if appID, ok := strings.CutPrefix(value, "app-id:"); ok {
		value, byAppID = appID, true
	} else if title, ok := strings.CutPrefix(value, "title:"); ok {
		value = title
	}
	if value == "" {
		return fmt.Errorf("window.summon: empty window selector")
	}
	raw, err := query("windows")
	if err != nil {
		return err
	}
	var wins []uWindow
	if err := json.Unmarshal(raw, &wins); err != nil {
		return err
	}
	id := ""
	for _, w := range wins {
		match := w.Title == value
		if byAppID {
			match = w.AppID == value
		}
		// Umbriel keeps no focus history, so the focused match is the closest
		// thing to the most recent one.
		if match && (id == "" || w.Focused) {
			id = w.ID
		}
	}
	if id == "" {
		return fmt.Errorf("window.summon: no window matches %q", selector)
	}
	target, err := focusedWorkspaceRef()
	if err != nil {
		return fmt.Errorf("window.summon: %w", err)
	}
	// Umbriel moves the focused window only, and the move can land it without
	// focus, so it is focused on both sides.
	if err := action("window-focus", windowField(id)); err != nil {
		return err
	}
	if err := action("window-move-to-workspace", workspaceField(target)); err != nil {
		return err
	}
	return action("window-focus", windowField(id))
}

func listWindows() ([]uWindow, error) {
	raw, err := query("windows")
	if err != nil {
		return nil, err
	}
	var wins []uWindow
	err = json.Unmarshal(raw, &wins)
	return wins, err
}

// fullscreen toggles one window. window-toggle-fullscreen takes no selector
// (1.1.0 rejects a window field) and acts on the focused output, which
// window-focus does not move, so the window's workspace is switched to first.
func fullscreen(id string) error {
	wins, err := listWindows()
	if err != nil {
		return err
	}
	for _, w := range wins {
		if w.ID != id || w.Workspace == "" {
			continue
		}
		ws, err := workspaceRef(w.Workspace)
		if err != nil {
			return fmt.Errorf("window.fullscreen: %w", err)
		}
		if err := action("workspace-switch", workspaceField(ws)); err != nil {
			return err
		}
	}
	if err := action("window-focus", windowField(id)); err != nil {
		return err
	}
	return action("window-toggle-fullscreen", nil)
}

// setFloating is explicit where window-toggle-floating is not: the toggle is
// sent only when the window's floating state differs from the one asked for.
func setFloating(id string, floating bool) error {
	wins, err := listWindows()
	if err != nil {
		return err
	}
	for _, w := range wins {
		if w.ID == id {
			if w.Floating == floating {
				return nil
			}
			return action("window-toggle-floating", windowField(id))
		}
	}
	return fmt.Errorf("window.setFloating: unknown window %q", id)
}

// moveToWorkspaceQuiet moves a window without the user's focus following it.
// window-move-to-workspace-silent acts on the focused window only, so the
// target is focused for the move and the focus the user had is put back: the
// window they were in, or their workspace when it was empty.
func moveToWorkspaceQuiet(id, wsID string) error {
	target, err := workspaceRef(wsID)
	if err != nil {
		return fmt.Errorf("window.moveToWorkspaceQuiet: %w", err)
	}
	wins, err := listWindows()
	if err != nil {
		return err
	}
	prev, known := "", false
	for _, w := range wins {
		known = known || w.ID == id
		if w.Focused {
			prev = w.ID
		}
	}
	if !known {
		return fmt.Errorf("window.moveToWorkspaceQuiet: unknown window %q", id)
	}
	home, err := focusedWorkspaceRef()
	if err != nil {
		return fmt.Errorf("window.moveToWorkspaceQuiet: %w", err)
	}
	if err := action("window-focus", windowField(id)); err != nil {
		return err
	}
	if err := action("window-move-to-workspace-silent", workspaceField(target)); err != nil {
		return err
	}
	if prev != "" && prev != id {
		return action("window-focus", windowField(prev))
	}
	return action("workspace-switch", workspaceField(home))
}

// focusApp focuses a window of an app the caller launched. Umbriel keeps no
// focus history, so the focused match wins, then the first one listed.
func focusApp(appID string) error {
	wins, err := listWindows()
	if err != nil {
		return err
	}
	id := ""
	for _, w := range wins {
		if strings.EqualFold(w.AppID, appID) && (id == "" || w.Focused) {
			id = w.ID
		}
	}
	if id == "" {
		return fmt.Errorf("app.focus: no window with app id %q", appID)
	}
	return action("window-focus", windowField(id))
}

// refreshOutput picks the advertised mode closest to the requested refresh and
// publishes it through monitors.toml, the file Umbriel watches for layout
// changes. There is no live refresh action in Umbriel 0.1.0's IPC.
func refreshOutput(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("output.refresh: expected <output> <hz>")
	}
	hz, err := strconv.ParseFloat(strings.TrimSpace(args[1]), 64)
	if err != nil || hz <= 0 {
		return fmt.Errorf("output.refresh: bad refresh %q", args[1])
	}
	raw, err := query("outputs")
	if err != nil {
		return err
	}
	var outs []uOutput
	if err := json.Unmarshal(raw, &outs); err != nil {
		return err
	}
	found := false
	layout := make([]wm.OutputLayout, 0, len(outs))
	for _, o := range outs {
		mode := ""
		for _, m := range o.Modes {
			full := fmt.Sprintf("%dx%d", m.Width, m.Height)
			if m.RefreshMHz > 0 {
				full += fmt.Sprintf("@%g", float64(m.RefreshMHz)/1000)
			}
			if m.Current {
				mode = full
			}
		}
		item := wm.OutputLayout{
			Name: o.Name, Enabled: o.Enabled, Mode: mode, Scale: o.Scale,
			X: o.Position.X, Y: o.Position.Y, Transform: transformOf(o.Transform),
		}
		if o.Name == args[0] {
			found = true
			modes := make([]string, 0, len(o.Modes))
			for _, m := range o.Modes {
				full := fmt.Sprintf("%dx%d", m.Width, m.Height)
				if m.RefreshMHz > 0 {
					full += fmt.Sprintf("@%g", float64(m.RefreshMHz)/1000)
				}
				modes = append(modes, full)
			}
			best, ok := wm.ClosestRefreshMode(mode, modes, hz)
			if !ok {
				return fmt.Errorf("output.refresh: output %q has no mode near %g Hz", args[0], hz)
			}
			item.Mode = best
		}
		layout = append(layout, item)
	}
	if !found {
		return fmt.Errorf("output.refresh: output %q does not exist", args[0])
	}
	dir := umbrielConfigDir()
	if dir == "" {
		return fmt.Errorf("output.refresh: no Umbriel config dir")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return atomicWrite(filepath.Join(dir, "monitors.toml"), monitorsToml(layout), 0o644)
}

// borderColors recolours the border from the live palette. When the store
// pins a fixed border colour the act is a no-op, as on the other providers.
// Otherwise the palette colours replace the two border leaves and only
// settings.toml is regenerated; Umbriel watches it and repaints live. A
// colour that is not hex is skipped per role, and both unusable is an error.
func borderColors(rest []string) error {
	if len(rest) < 2 {
		return fmt.Errorf("decoration.borderColors: missing active or inactive colour")
	}
	dir := umbrielConfigDir()
	if dir == "" {
		return fmt.Errorf("decoration.borderColors: no Umbriel config dir")
	}
	storePath := filepath.Join(filepath.Dir(dir), "ryoku", "desktop.json")
	// A store that cannot be read must stop the act: rendering from an
	// empty store would rewrite settings.toml with defaults and lose every
	// unrelated setting the user has.
	store, err := readStore(storePath)
	if err != nil {
		return fmt.Errorf("decoration.borderColors: %w", err)
	}
	if pinned, ok := storeGet(store, "desktop.appearance.borderFollowsPalette"); ok {
		if follows, isBool := pinned.(bool); isBool && !follows {
			return nil
		}
	}
	desktop, ok := store["desktop"].(map[string]any)
	if !ok {
		desktop = map[string]any{}
		store["desktop"] = desktop
	}
	appearance, ok := desktop["appearance"].(map[string]any)
	if !ok {
		appearance = map[string]any{}
		desktop["appearance"] = appearance
	}
	applied := false
	for key, raw := range map[string]string{
		"activeBorder":   rest[0],
		"inactiveBorder": rest[1],
	} {
		if !hexColorPattern.MatchString(strings.TrimSpace(raw)) {
			continue
		}
		value := strings.TrimSpace(raw)
		if !strings.HasPrefix(value, "#") {
			value = "#" + value
		}
		appearance[key] = value
		applied = true
	}
	if !applied {
		return fmt.Errorf("decoration.borderColors: neither colour is a usable hex value")
	}
	body, _, _ := renderSettings(store)
	return writeSettingsFile(body)
}

// cursorSet applies a theme and size as runtime config overrides, the live
// equivalent of the cursor rows apply writes. Overrides last until the
// compositor exits; the durable values stay the store's cursor rows.
func cursorSet(theme, size string) error {
	// Validate first: a bad size must not leave the theme half-applied.
	n, err := strconv.Atoi(strings.TrimSpace(size))
	if err != nil || n < 1 || n > 512 {
		return fmt.Errorf("cursor.set: bad size %q", size)
	}
	if strings.TrimSpace(theme) != "" {
		// config-set parses the value as TOML, so the theme travels encoded.
		if _, err := request(map[string]any{"cmd": "config-set", "args": []string{"input.cursor.theme", tomlString(theme)}}); err != nil {
			return err
		}
	}
	_, err = request(map[string]any{"cmd": "config-set", "args": []string{"input.cursor.size", strconv.Itoa(n)}})
	return err
}

// cursorReassert makes Umbriel re-read recoloured pointer images. It keeps the
// loaded set while the theme name is unchanged, so step through its default.
func cursorReassert() error {
	store, err := readStore(filepath.Join(filepath.Dir(umbrielConfigDir()), "ryoku", "desktop.json"))
	if err != nil {
		return err
	}
	v, _ := storeGet(store, "desktop.cursor.theme")
	theme, _ := v.(string)
	if theme = wm.ResolveCursorTheme(theme); theme == "" {
		return nil
	}
	for _, name := range []string{"", theme} {
		if _, err := request(map[string]any{"cmd": "config-set", "args": []string{"input.cursor.theme", tomlString(name)}}); err != nil {
			return err
		}
	}
	return nil
}

// workspaceLayout sets the tiling layout of one workspace. Umbriel's
// workspace-set-layout action carries no workspace selector (measured: the
// compositor rejects the field), so only the active workspace can be set
// live, which is the one the bar's layout menu names. A different workspace
// is refused honestly instead of stealing focus to reach it.
func workspaceLayout(wsArg, layout string) error {
	switch layout {
	case "scrolling", "dwindle", "master", "stacking":
	default:
		return fmt.Errorf("workspace.layout: Umbriel has no %q layout", layout)
	}
	active, err := focusedWorkspaceRef()
	if err != nil {
		return fmt.Errorf("workspace.layout: %w", err)
	}
	if wsArg == "" || wsArg == active.ID || wsArg == active.Name {
		return action("workspace-set-layout", map[string]any{"layout": layout})
	}
	raw, err := query("workspaces")
	if err != nil {
		return err
	}
	var ws []uWorkspace
	if err := json.Unmarshal(raw, &ws); err != nil {
		return err
	}
	for _, w := range ws {
		if w.ID == wsArg || w.Name == wsArg {
			return fmt.Errorf("workspace.layout: Umbriel sets the layout on the active workspace only")
		}
	}
	return fmt.Errorf("workspace.layout: unknown workspace %q", wsArg)
}

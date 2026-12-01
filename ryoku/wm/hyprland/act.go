package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	wm "ryoku-wm"
)

// One neutral action id in, one Hyprland dispatcher out. The only file allowed
// to spell a dispatcher name, which is what makes the niri provider a sibling
// file rather than a second shell.
//
// Everything speaks the Lua config provider's API, because that is the only
// parser Ryoku ships: `hyprctl dispatch <expr>` evaluates as hl.dispatch(<expr>),
// so a classic `dispatch workspace 9` is a Lua syntax error, and `hyprctl
// keyword` refuses outright ("keyword can't work with non-legacy parsers"). Live
// config changes therefore go through eval and hl.config.
//
// Arity is checked rather than trusted: an action arrives from a keybind or a
// script, and a dispatcher called with an empty selector silently applies to the
// focused window.

func runAct(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("act: missing action id")
	}
	action := wm.Action(args[0])
	rest := args[1:]
	if !live() {
		return fmt.Errorf("act %s: no live Hyprland session", action)
	}

	switch action {
	case wm.ActionWindowFocus:
		id, err := arg(rest, 0, "window id")
		if err != nil {
			return err
		}
		return dispatch(`hl.dsp.focus({ window = ` + luaStr("address:"+id) + ` })`)

	case wm.ActionWindowClose:
		id, err := arg(rest, 0, "window id")
		if err != nil {
			return err
		}
		return dispatch(`hl.dsp.window.close({ window = ` + luaStr("address:"+id) + ` })`)

	case wm.ActionWindowFullscreen:
		id, err := arg(rest, 0, "window id")
		if err != nil {
			return err
		}
		return dispatch(`hl.dsp.window.fullscreen({ window = ` + luaStr("address:"+id) + ` })`)

	case wm.ActionWindowFloat:
		id, err := arg(rest, 0, "window id")
		if err != nil {
			return err
		}
		return dispatch(`hl.dsp.window.float({ action = "toggle", window = ` + luaStr("address:"+id) + ` })`)

	case wm.ActionWindowPlace:
		return placeWindow(rest)

	case wm.ActionWindowMoveToWorkspace:
		id, err := arg(rest, 0, "window id")
		if err != nil {
			return err
		}
		ws, err := arg(rest, 1, "workspace id")
		if err != nil {
			return err
		}
		return dispatch(`hl.dsp.window.move({ workspace = ` + luaStr(ws) + `, window = ` + luaStr("address:"+id) + ` })`)

	case wm.ActionWindowSummon:
		selector, err := arg(rest, 0, "window selector")
		if err != nil {
			return err
		}
		return summon(selector)

	case wm.ActionAppFocus:
		class, err := arg(rest, 0, "app id")
		if err != nil {
			return err
		}
		return dispatch(`hl.dsp.focus({ window = ` + luaStr("class:"+class) + ` })`)

	case wm.ActionWorkspaceFocus:
		ws, err := arg(rest, 0, "workspace id")
		if err != nil {
			return err
		}
		return dispatch(`hl.dsp.focus({ workspace = ` + luaStr(ws) + ` })`)

	case wm.ActionWorkspaceCycle:
		delta, err := arg(rest, 0, "delta")
		if err != nil {
			return err
		}
		n, convErr := strconv.Atoi(delta)
		if convErr != nil {
			return fmt.Errorf("act %s: delta must be an integer, got %q", action, delta)
		}
		// r+N walks relative to the current workspace, the same selector the
		// shipped scroll binds use.
		sel := "r+" + strconv.Itoa(n)
		if n < 0 {
			sel = "r-" + strconv.Itoa(-n)
		}
		return dispatch(`hl.dsp.focus({ workspace = ` + luaStr(sel) + ` })`)

	case wm.ActionWorkspaceMoveToOutput:
		ws, err := arg(rest, 0, "workspace id")
		if err != nil {
			return err
		}
		out, err := arg(rest, 1, "output name")
		if err != nil {
			return err
		}
		return dispatch(`hl.dsp.workspace.move({ workspace = ` + luaStr(ws) + `, monitor = ` + luaStr(out) + ` })`)

	case wm.ActionWorkspaceToggleSpecial:
		name, err := arg(rest, 0, "special workspace name")
		if err != nil {
			return err
		}
		return dispatch(`hl.dsp.workspace.toggle_special(` + luaStr(name) + `)`)

	case wm.ActionWindowHide:
		id, err := arg(rest, 0, "window id or focused")
		if err != nil {
			return err
		}
		if id == "focused" {
			// The workspaces module owns the focused case: a silent move still
			// pulls focus into the scratchpad, so it closes the special
			// workspace again and refocuses where the window came from.
			return evalLua(`require("modules.workspaces").hide()`)
		}
		return dispatch(`hl.dsp.window.move({ workspace = "special:` + scratchName + `", window = ` + luaStr("address:"+id) + `, follow = false })`)

	case wm.ActionSessionExit:
		return dispatch(`hl.dsp.exit()`)

	case wm.ActionOutputPower:
		state, err := arg(rest, 0, "on|off")
		if err != nil {
			return err
		}
		if state != "on" && state != "off" {
			return fmt.Errorf("act %s: state must be on or off, got %q", action, state)
		}
		expr := `hl.dsp.dpms({ action = ` + luaStr(state)
		if len(rest) > 1 && rest[1] != "" {
			expr += `, monitor = ` + luaStr(rest[1])
		}
		return dispatch(expr + ` })`)

	case wm.ActionKeyboardCycleLayout:
		// A top-level hyprctl command, not a keyword, so it works under the Lua
		// parser unchanged. all, so a split or external board cannot drift.
		_, err := ctl("switchxkblayout", "all", "next")
		return err

	case wm.ActionSubmapEnter:
		name, err := arg(rest, 0, "submap name")
		if err != nil {
			return err
		}
		return dispatch(`hl.dsp.submap(` + luaStr(name) + `)`)

	case wm.ActionSubmapReset:
		return dispatch(`hl.dsp.submap("reset")`)

	case wm.ActionConfigReload:
		// config-only leaves monitors alone; a full reload re-applies output
		// config and can black a screen mid-update.
		if len(rest) > 0 && rest[0] == "config-only" {
			_, err := ctl("reload", "config-only")
			return err
		}
		_, err := ctl("reload")
		return err

	case wm.ActionConfigAutoreload:
		state, err := arg(rest, 0, "on|off")
		if err != nil {
			return err
		}
		// The knob is phrased as a disable, so invert here not in every caller.
		disable := "true"
		if state == "on" {
			disable = "false"
		}
		return evalLua(`hl.config({ misc = { disable_autoreload = ` + disable + ` } })`)

	case wm.ActionCursorSet:
		theme, err := arg(rest, 0, "cursor theme")
		if err != nil {
			return err
		}
		size, err := arg(rest, 1, "cursor size")
		if err != nil {
			return err
		}
		_, err = ctl("setcursor", theme, size)
		return err

	case wm.ActionCursorReassert:
		o := loadStore(desktopStorePath())
		_, err := ctl("setcursor", o.Cursor.Theme, strconv.Itoa(o.Cursor.Size))
		return err

	case wm.ActionCursorVisibility:
		state, err := arg(rest, 0, "hidden|visible")
		if err != nil {
			return err
		}
		if state != "hidden" && state != "visible" {
			return fmt.Errorf("act %s: state must be hidden or visible, got %q", action, state)
		}
		previous, err := cursorVisibility()
		if err != nil {
			return err
		}
		invisible := state == "hidden"
		if _, err := fmt.Fprintln(stdout, previous); err != nil {
			return err
		}
		return evalLua(fmt.Sprintf(`hl.config({ cursor = { invisible = %t } })`, invisible))

	case wm.ActionPointerLocate:
		return locatePointer()

	case wm.ActionScreenShader:
		// A shader NAME, not a path: callers must not know the config layout.
		// Empty clears.
		name := ""
		if len(rest) > 0 {
			name = strings.TrimSpace(rest[0])
		}
		return evalLua(`hl.config({ decoration = { screen_shader = ` + luaStr(shaderPath(name)) + ` } })`)

	case wm.ActionFocusFollowsMouse:
		mode, err := arg(rest, 0, "follow mode")
		if err != nil {
			return err
		}
		n, convErr := strconv.Atoi(mode)
		if convErr != nil {
			return fmt.Errorf("act %s: mode must be 0..3, got %q", action, mode)
		}
		// Print the previous mode first so the caller restores it exactly;
		// follow_mouse is a mode, not a flag, so a hardcoded restore would
		// overwrite a deliberate non-default.
		if prev := followMouseMode(); prev != "" {
			fmt.Fprintln(stdout, prev)
		}
		return evalLua(`hl.config({ input = { follow_mouse = ` + strconv.Itoa(n) + ` } })`)

	case wm.ActionWorkspaceLayout:
		ws, err := arg(rest, 0, "workspace id")
		if err != nil {
			return err
		}
		layout, err := arg(rest, 1, "layout name")
		if err != nil {
			return err
		}
		// Hyprland rejects a layout it does not know, and Mosaic exists only
		// while the plugin is in.
		if layout == layoutMosaic {
			if _, loaded := loadedPlugins()["hyprdrive"]; !loaded {
				layout = coreLayout(layout)
			}
		}
		return evalLua(`hl.workspace_rule({ workspace = ` + luaStr(ws) + `, layout = ` + luaStr(layout) + ` })`)

	case wm.ActionBorderColors:
		active, err := arg(rest, 0, "active colour")
		if err != nil {
			return err
		}
		inactive, err := arg(rest, 1, "inactive colour")
		if err != nil {
			return err
		}
		// A fixed border colour is the user's own choice; a wallpaper change must
		// not override it, so the live push is skipped when the store pins the
		// colours. genConfig already keeps col.active_border in settings.lua then.
		if !loadStore(desktopStorePath()).Appearance.BorderFollowsPalette {
			return nil
		}
		return setBorderColors(active, inactive)

	case wm.ActionGameMode:
		state, err := arg(rest, 0, "on|off")
		if err != nil {
			return err
		}
		switch state {
		case "on":
			return evalLua(`dofile(` + luaStr(filepath.Join(hyprModulesDir(), "game_mode.lua")) + `)`)
		case "off":
			// The caller clears the persisted request before restoring defaults.
			_, err := ctl("reload")
			return err
		}
		return fmt.Errorf("act %s: state must be on or off, got %q", action, state)

	case wm.ActionNightLightOn:
		return nightlightStart("hyprsunset", "-t", strconv.Itoa(nightlightTemp(rest)))

	case wm.ActionNightLightOff:
		nightlightStop("hyprsunset")
		return nil

	case wm.ActionInputTouchpad:
		return touchpad(rest)

	case wm.ActionOutputCycle:
		// Super+P's job: ryoku-monitor owns the mirror/extend arrangement and
		// pushes it live, so the seam steps it rather than re-deriving the layout.
		return runMonitor("toggle")

	case wm.ActionOutputEnable:
		conn, err := arg(rest, 0, "connector")
		if err != nil {
			return err
		}
		state, err := arg(rest, 1, "on|off")
		if err != nil {
			return err
		}
		// keyword is rejected by the Lua parser, so a connector is toggled
		// through eval against the hl.monitor API, the same call the display
		// tooling uses. Only `disabled` is sent: hl.monitor copies the output's
		// existing rule and reapplies just the fields it is given, so naming a
		// mode, position or scale here would reset the layout the user set and
		// turn a re-enable into a "preferred mode at auto position" rewrite.
		switch state {
		case "on":
			return evalLua(`hl.monitor({ output = ` + luaStr(conn) + `, disabled = false })`)
		case "off":
			return evalLua(`hl.monitor({ output = ` + luaStr(conn) + `, disabled = true })`)
		}
		return fmt.Errorf("act %s: state must be on or off, got %q", action, state)

	case wm.ActionOutputRefresh:
		conn, err := arg(rest, 0, "connector")
		if err != nil {
			return err
		}
		hzArg, err := arg(rest, 1, "hz")
		if err != nil {
			return err
		}
		hz, err := outputRefreshHz(hzArg)
		if err != nil {
			return err
		}
		monitors, err := readMonitors()
		if err != nil {
			return err
		}
		mode, err := closestOutputMode(monitorOutputs(monitors, true), conn, hz)
		if err != nil {
			return err
		}
		// hl.monitor copies the current rule, so these are the only fields
		// needed to change refresh without touching the layout.
		return evalLua(`hl.monitor({ output = ` + luaStr(conn) + `, mode = ` + luaStr(mode) + ` })`)
	}

	return fmt.Errorf("act: unknown action %q", action)
}

func outputRefreshHz(raw string) (float64, error) {
	hz, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || hz <= 0 || math.IsNaN(hz) || math.IsInf(hz, 0) {
		return 0, fmt.Errorf("act %s: hz must be a positive decimal, got %q", wm.ActionOutputRefresh, raw)
	}
	return hz, nil
}

func closestOutputMode(outputs []wm.Output, connector string, hz float64) (string, error) {
	for _, output := range outputs {
		if output.Name != connector {
			continue
		}
		if mode, ok := wm.ClosestRefreshMode(output.Mode, output.Modes, hz); ok {
			return mode, nil
		}
		return "", fmt.Errorf("act %s: output %q has no advertised mode at its current resolution", wm.ActionOutputRefresh, connector)
	}
	return "", fmt.Errorf("act %s: output %q does not exist", wm.ActionOutputRefresh, connector)
}

// summon raises an already-open window to the current workspace and focuses it.
// Titles remain the default selector for Quickshell surfaces that share one app
// id; native applications can select their stable app id explicitly.
func summon(selector string) error {
	raw, err := query("clients")
	if err != nil {
		return err
	}
	var clients []struct {
		Address      string `json:"address"`
		Class        string `json:"class"`
		InitialClass string `json:"initialClass"`
		Title        string `json:"title"`
		InitialTitle string `json:"initialTitle"`
	}
	if err := json.Unmarshal(raw, &clients); err != nil {
		return err
	}

	value := selector
	byAppID := false
	if appID, ok := strings.CutPrefix(selector, "app-id:"); ok {
		value, byAppID = appID, true
	} else if title, ok := strings.CutPrefix(selector, "title:"); ok {
		value = title
	}
	if value == "" {
		return fmt.Errorf("act %s: empty window selector", wm.ActionWindowSummon)
	}

	addr := ""
	for _, c := range clients {
		if (!byAppID && c.Title == value) || (byAppID && c.Class == value) {
			addr = c.Address
			break
		}
	}
	if addr == "" {
		for _, c := range clients {
			if (!byAppID && c.InitialTitle == value) || (byAppID && c.InitialClass == value) {
				addr = c.Address
				break
			}
		}
	}
	if addr == "" {
		if byAppID {
			return fmt.Errorf("act %s: no window with app id %q", wm.ActionWindowSummon, value)
		}
		return fmt.Errorf("act %s: no window titled %q", wm.ActionWindowSummon, value)
	}
	sel := luaStr("address:" + addr)
	// The active workspace is best effort: a found window is always focused.
	if raw, err := query("activeworkspace"); err == nil {
		var ws struct {
			ID int `json:"id"`
		}
		if json.Unmarshal(raw, &ws) == nil {
			_ = dispatch(`hl.dsp.window.move({ workspace = ` + strconv.Itoa(ws.ID) + `, window = ` + sel + ` })`)
		}
	}
	return dispatch(`hl.dsp.focus({ window = ` + sel + ` })`)
}

// touchpad locks or unlocks every touchpad the FN touchpad key drives. Ported
// from ryoku-cmd-touchpad: the Lua config provider rejects `hyprctl keyword`, so
// device state is flipped through `hyprctl eval` against the same hl.device API
// the config uses, and the intended state is kept in a flag file because
// Hyprland exposes no per-device readback and re-enables every pad on a reload.
func touchpad(args []string) error {
	mode := "toggle"
	if len(args) > 0 && args[0] != "" {
		mode = args[0]
	}
	switch mode {
	case "status":
		if touchpadOff() {
			fmt.Fprintln(stdout, "off")
		} else {
			fmt.Fprintln(stdout, "on")
		}
		return nil
	case "on", "enable":
		return touchpadSet(true)
	case "off", "disable":
		return touchpadSet(false)
	case "toggle":
		if wm.TouchpadToggleIsEcho(time.Now()) {
			return nil
		}
		// A stored off means re-enable; otherwise lock it.
		return touchpadSet(touchpadOff())
	case "restore":
		// Login and reload re-enable every pad (the state is a runtime override,
		// not config), so a stored off is pushed back. A reload stays silent; at
		// login the lock is named once, so a pad left off is never a mystery.
		// The pads' own speed is a runtime override too, so it is pushed back first.
		if names, err := touchpadNames(); err == nil {
			if lua := padSpeedLua(loadStore(desktopStorePath()).Input, names); lua != "" {
				_ = evalLua(lua)
			}
		}
		if !touchpadOff() {
			return nil
		}
		// Best-effort like the ported script: a transient device-list failure at
		// login must not turn an unattended re-assert into an error.
		if found, _ := setPads(false); found && len(args) > 1 && args[1] == "login" {
			touchpadNotify("Touchpad is locked off", "Press the touchpad key (Fn+F10 on most laptops) to turn it back on")
		}
		return nil
	}
	return fmt.Errorf("act input.touchpad: mode must be on|off|toggle|status|restore, got %q", mode)
}

// touchpadSet flips every pad and records the intent, matching the ported
// script: a machine with no touchpad says so instead of claiming a state.
func touchpadSet(enable bool) error {
	found, err := setPads(enable)
	if err != nil {
		return err
	}
	if !found {
		touchpadNotify("Touchpad", "No touchpad found")
		return nil
	}
	if enable {
		_ = os.Remove(touchpadStatePath())
		touchpadNotify("Touchpad", "On")
		return nil
	}
	_ = os.MkdirAll(filepath.Dir(touchpadStatePath()), 0o755)
	_ = os.WriteFile(touchpadStatePath(), nil, 0o644)
	touchpadNotify("Touchpad", "Off")
	return nil
}

// setPads flips every touchpad to enabled. found is false when the machine has
// no touchpad. A single device that refuses is swallowed, so one bad pad does
// not leave the rest half-flipped.
func setPads(enable bool) (found bool, err error) {
	names, err := touchpadNames()
	if err != nil {
		return false, err
	}
	val := "false"
	if enable {
		val = "true"
	}
	for _, name := range names {
		_ = evalLua(`hl.device({ name = ` + luaStr(name) + `, enabled = ` + val + ` })`)
		found = true
	}
	return found, nil
}

// padSpeedLua gives every touchpad its own pointer speed. Hyprland has only the
// global input:sensitivity, so a touchpad speed is a per-device override, which
// needs each pad's name; with none stored the pads follow the global value.
func padSpeedLua(in Input, pads []string) string {
	if in.TouchSensitivity == nil {
		return ""
	}
	var b strings.Builder
	for _, name := range pads {
		fmt.Fprintf(&b, "hl.device({ name = %s, sensitivity = %s })\n", luaStr(name), luaNum(*in.TouchSensitivity))
	}
	return b.String()
}

// touchpadNames lists every touchpad libinput exposes. Its device name carries
// the "touchpad" suffix (asuf1204:00-2808:0201-touchpad), which the
// trackpoint/mouse half lacks, so the name is the filter.
func touchpadNames() ([]string, error) {
	raw, err := query("devices")
	if err != nil {
		return nil, err
	}
	var dev struct {
		Mice []struct {
			Name string `json:"name"`
		} `json:"mice"`
	}
	if err := json.Unmarshal(raw, &dev); err != nil {
		return nil, err
	}
	var names []string
	for _, m := range dev.Mice {
		if strings.Contains(strings.ToLower(m.Name), "touchpad") {
			names = append(names, m.Name)
		}
	}
	return names, nil
}

// touchpadOff reports whether an intended touchpad-off is stored.
func touchpadOff() bool {
	_, err := os.Stat(touchpadStatePath())
	return err == nil
}

// touchpadStatePath is the flag file holding the intended touchpad-off across a
// reload, since Hyprland re-enables every pad when it rereads its config.
func touchpadStatePath() string {
	dir := os.Getenv("XDG_STATE_HOME")
	if dir == "" {
		dir = filepath.Join(os.Getenv("HOME"), ".local", "state")
	}
	return filepath.Join(dir, "ryoku", "touchpad.disabled")
}

// touchpadNotify shows the toast the ported script sent. A var so the pad tests
// stay silent, and a swallowed error so a session with no notify-send is fine.
var touchpadNotify = func(title, body string) {
	_ = exec.Command("notify-send", "-a", "Ryoku", title, body).Run()
}

// eval, not keyword: under the Lua config provider a reload re-runs
// decoration.lua and reverts col.active_border to the login value.
// hypr-colors.lua is updated first so a simultaneous config reload picks up
// the new colours rather than the previous values from decoration.lua.
func setBorderColors(active, inactive string) error {
	var parts []string
	if rgb := hyprRGB(active); rgb != "" {
		parts = append(parts, `["col.active_border"]=`+luaStr(rgb))
	}
	if rgb := hyprRGB(inactive); rgb != "" {
		parts = append(parts, `["col.inactive_border"]=`+luaStr(rgb))
	}
	if len(parts) == 0 {
		return fmt.Errorf("act %s: no usable colour in %q/%q", wm.ActionBorderColors, active, inactive)
	}
	if hyprRGB(active) != "" && hyprRGB(inactive) != "" {
		// A full or unwritable cache directory must not leave the live borders
		// stale; the config reload would pick the cache up on the next write.
		if err := writeHyprColorsLua(active, inactive); err != nil {
			fmt.Fprintf(os.Stderr, "ryoku-wm: %s: %v\n", wm.ActionBorderColors, err)
		}
	}
	return evalLua("hl.config({general={" + strings.Join(parts, ",") + "}})")
}

// writeHyprColorsLua keeps ~/.cache/ryoku/hypr-colors.lua consistent with the
// live border so a config reload (decoration.lua) picks up the right colours
// rather than reverting to the previous session's values. The file is skipped
// when its content already matches, to avoid unnecessary inotify churn.
func writeHyprColorsLua(active, inactive string) error {
	body := []byte(fmt.Sprintf("return {\n    active = %q,\n    inactive = %q,\n}\n", active, inactive))
	path := hyprColorsPath()
	if cur, err := os.ReadFile(path); err == nil && string(cur) == string(body) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create hypr-colors cache dir: %w", err)
	}
	if err := atomicWrite(path, body, 0o644); err != nil {
		return fmt.Errorf("write hypr-colors.lua: %w", err)
	}
	return nil
}

// hyprColorsPath returns the path to hypr-colors.lua inside the Ryoku cache.
func hyprColorsPath() string {
	cache, err := os.UserCacheDir()
	if err != nil {
		cache = filepath.Join(os.Getenv("HOME"), ".cache")
	}
	return filepath.Join(cache, "ryoku", "hypr-colors.lua")
}

// Empty for a non-hex value, so a missing role is skipped not mis-set.
func hyprRGB(hex string) string {
	h := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(h) != 6 {
		return ""
	}
	return "rgb(" + h + ")"
}

// shaderPath turns a shader name into the file the compositor loads. Empty name
// yields an empty string, which clears the shader.
func shaderPath(name string) string {
	if name == "" {
		return ""
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "hypr", "shaders", name+".glsl")
}

// followMouseMode reports the mode the user configured, which is what the
// launcher hands back when it closes. It reads the settings store rather than
// the live option: a prior freeze that never restored (a crash mid-launch)
// leaves follow_mouse at 0 live, and reading that back would "restore" the
// stuck value instead of the user's setting. The store is the durable truth
// and its default matches the shipped input.lua.
func followMouseMode() string {
	return strconv.Itoa(loadStore(desktopStorePath()).Input.FollowMouse)
}

func cursorVisibility() (string, error) {
	out, err := ctl("getoption", "cursor:invisible", "-j")
	if err != nil {
		return "", err
	}
	var option struct {
		Bool bool `json:"bool"`
		Int  int  `json:"int"`
	}
	if err := json.Unmarshal(out, &option); err != nil {
		return "", fmt.Errorf("read cursor visibility: %w", err)
	}
	if option.Bool || option.Int != 0 {
		return "hidden", nil
	}
	return "visible", nil
}

// locatePointer answers where the pointer is. A layer surface Hyprland maps
// under a still pointer gets no pointer enter until the pointer moves, so a
// surface that has to appear beside the pointer asks here instead.
// cursorpos and monitor origins share the global logical space.
func locatePointer() error {
	raw, err := query("cursorpos")
	if err != nil {
		return fmt.Errorf("act %s: %w", wm.ActionPointerLocate, err)
	}
	var cursor struct {
		X float64 `json:"x"`
		Y float64 `json:"y"`
	}
	if err := json.Unmarshal(raw, &cursor); err != nil {
		return fmt.Errorf("act %s: decode cursor position: %w", wm.ActionPointerLocate, err)
	}
	monitors, err := readMonitors()
	if err != nil {
		return fmt.Errorf("act %s: read outputs: %w", wm.ActionPointerLocate, err)
	}
	position, ok := pointerOnMonitor(cursor.X, cursor.Y, monitors)
	if !ok {
		return fmt.Errorf("act %s: the pointer is on no output", wm.ActionPointerLocate)
	}
	out, err := json.Marshal(position)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, string(out))
	return err
}

// pointerOnMonitor finds the output holding a global logical point. A rotated
// output swaps its logical width and height.
func pointerOnMonitor(x, y float64, monitors []hyprMonitor) (wm.PointerPosition, bool) {
	for _, m := range monitors {
		if monitorDisabled(m) || m.Scale <= 0 {
			continue
		}
		width, height := float64(m.Width)/m.Scale, float64(m.Height)/m.Scale
		if m.Transform%2 == 1 {
			width, height = height, width
		}
		localX, localY := x-float64(m.X), y-float64(m.Y)
		if localX >= 0 && localY >= 0 && localX < width && localY < height {
			return wm.PointerPosition{Output: m.Name, X: localX, Y: localY}, true
		}
	}
	return wm.PointerPosition{}, false
}

// placeWindow applies the neutral output-local rectangle without ever falling
// back to the focused window. Hyprland's move coordinates are global logical
// coordinates, so the target output's logical origin is the only conversion.
// Client geometry and monitor origins share that coordinate space; applying the
// output scale again would double-scale a fractional output.
func placeWindow(args []string) error {
	id, x, y, width, height, output, err := windowPlacementArgs(args)
	if err != nil {
		return err
	}

	monitors, err := readMonitors()
	if err != nil {
		return fmt.Errorf("act %s: read outputs: %w", wm.ActionWindowPlace, err)
	}
	var target *hyprMonitor
	for i := range monitors {
		if monitors[i].Name == output {
			target = &monitors[i]
			break
		}
	}
	if target == nil {
		return fmt.Errorf("act %s: output %q does not exist", wm.ActionWindowPlace, output)
	}
	if target.Scale <= 0 {
		return fmt.Errorf("act %s: output %q reported invalid scale %g", wm.ActionWindowPlace, output, target.Scale)
	}

	raw, err := query("clients")
	if err != nil {
		return fmt.Errorf("act %s: read windows: %w", wm.ActionWindowPlace, err)
	}
	var clients []struct {
		Address  string `json:"address"`
		Floating bool   `json:"floating"`
	}
	if err := json.Unmarshal(raw, &clients); err != nil {
		return fmt.Errorf("act %s: decode windows: %w", wm.ActionWindowPlace, err)
	}
	floating, found := false, false
	for _, client := range clients {
		if client.Address == id {
			floating, found = client.Floating, true
			break
		}
	}
	if !found {
		return fmt.Errorf("act %s: window id %q does not exist", wm.ActionWindowPlace, id)
	}

	sel := luaStr("address:" + id)
	if !floating {
		if err := dispatch(`hl.dsp.window.float({ action = "toggle", window = ` + sel + ` })`); err != nil {
			return fmt.Errorf("act %s: make window %q floating: %w", wm.ActionWindowPlace, id, err)
		}
	}
	if err := dispatch(`hl.dsp.window.move({ monitor = ` + luaStr(output) + `, window = ` + sel + ` })`); err != nil {
		return fmt.Errorf("act %s: move window %q to output %q: %w", wm.ActionWindowPlace, id, output, err)
	}
	if err := dispatch(`hl.dsp.window.resize({ x = ` + strconv.Itoa(width) + `, y = ` + strconv.Itoa(height) + `, exact = true, window = ` + sel + ` })`); err != nil {
		return fmt.Errorf("act %s: resize window %q: %w", wm.ActionWindowPlace, id, err)
	}
	globalX, globalY := target.X+x, target.Y+y
	if err := dispatch(`hl.dsp.window.move({ x = ` + strconv.Itoa(globalX) + `, y = ` + strconv.Itoa(globalY) + `, window = ` + sel + ` })`); err != nil {
		return fmt.Errorf("act %s: position window %q: %w", wm.ActionWindowPlace, id, err)
	}
	return nil
}

func windowPlacementArgs(args []string) (id string, x, y, width, height int, output string, err error) {
	id, err = arg(args, 0, "window id")
	if err != nil {
		return
	}
	names := []string{"x", "y", "width", "height"}
	values := []*int{&x, &y, &width, &height}
	for i := range names {
		raw, argErr := arg(args, i+1, names[i])
		if argErr != nil {
			err = argErr
			return
		}
		*values[i], err = strconv.Atoi(raw)
		if err != nil {
			err = fmt.Errorf("act %s: %s must be an integer, got %q", wm.ActionWindowPlace, names[i], raw)
			return
		}
	}
	if width <= 0 || height <= 0 {
		err = fmt.Errorf("act %s: width and height must be positive, got %dx%d", wm.ActionWindowPlace, width, height)
		return
	}
	output, err = arg(args, 5, "output name")
	return
}

// arg names the missing value, so a bad keybind reports it instead of an index.
func arg(args []string, i int, name string) (string, error) {
	if i >= len(args) || strings.TrimSpace(args[i]) == "" {
		return "", fmt.Errorf("act: missing %s", name)
	}
	return args[i], nil
}

// nightlightTemp parses the colour temperature, defaulting to 4000 K and
// clamping to the range the gamma client accepts, so a stray keybind argument
// can never ask for a value it would reject.
func nightlightTemp(args []string) int {
	t := 4000
	if len(args) > 0 {
		if v, err := strconv.Atoi(strings.TrimSpace(args[0])); err == nil {
			t = v
		}
	}
	if t < 1000 {
		t = 1000
	}
	if t > 25000 {
		t = 25000
	}
	return t
}

// nightlightStart replaces any running backend with a fresh one warmed to the
// temperature. The backend is detached (its own session, stdio to /dev/null)
// so it outlives this invocation and holds the gamma until it is killed;
// Hyprland restores the gamma when it goes away.
func nightlightStart(argv ...string) error {
	nightlightStop(argv[0])
	null, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer null.Close()
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = null, null, null
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	// waited on so a warm serve process doesn't keep a zombie
	go func() { _ = cmd.Wait() }()
	return nil
}

// nightlightStop signals every process of this uid whose comm is name, which is
// how nightlight.off stops the backend without a pkill fork. comm truncates at
// 15 characters; the backend name fits, so an exact compare is right.
func nightlightStop(name string) {
	ents, err := os.ReadDir("/proc")
	if err != nil {
		return
	}
	for _, e := range ents {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		b, err := os.ReadFile("/proc/" + e.Name() + "/comm")
		if err != nil {
			continue
		}
		if strings.TrimSpace(string(b)) == name {
			_ = syscall.Kill(pid, syscall.SIGTERM)
		}
	}
}

// scratchName is the special workspace the shipped scratchpad binds use;
// modules/workspaces.lua names it the same way.
const scratchName = "scratch"

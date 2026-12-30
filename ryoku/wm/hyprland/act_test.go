package main

import (
	"bufio"
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	wm "ryoku-wm"
)

// Every action is pinned to the exact hyprctl argv it emits, because the dialect
// is the contract with the compositor and getting it wrong fails silently. The
// classic `dispatch workspace 9` form shipped once and Hyprland's Lua config
// provider rejected all of it: dispatch evaluates its argument as
// hl.dispatch(<expr>), and hyprctl keyword refuses outright under that parser.
func TestActEmitsLuaDialect(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	const addr = "0xdeadbeef"
	cases := []struct {
		name string
		args []string
		want []string
	}{
		{"window focus", []string{"window.focus", addr},
			[]string{"dispatch", `hl.dsp.focus({ window = "address:0xdeadbeef" })`}},
		{"window close", []string{"window.close", addr},
			[]string{"dispatch", `hl.dsp.window.close({ window = "address:0xdeadbeef" })`}},
		{"window float", []string{"window.float", addr},
			[]string{"dispatch", `hl.dsp.window.float({ action = "toggle", window = "address:0xdeadbeef" })`}},
		{"window explicitly float", []string{"window.setFloating", addr, "on"},
			[]string{"dispatch", `hl.dsp.window.float({ action = "on", window = "address:0xdeadbeef" })`}},
		{"window explicitly tile", []string{"window.setFloating", addr, "off"},
			[]string{"dispatch", `hl.dsp.window.float({ action = "off", window = "address:0xdeadbeef" })`}},
		{"window to workspace", []string{"window.moveToWorkspace", addr, "3"},
			[]string{"dispatch", `hl.dsp.window.move({ workspace = "3", window = "address:0xdeadbeef" })`}},
		{"window to workspace without focus", []string{"window.moveToWorkspaceQuiet", addr, "3"},
			[]string{"dispatch", `hl.dsp.window.move({ workspace = "3", window = "address:0xdeadbeef", follow = false })`}},
		{"app focus", []string{"app.focus", "org.quickshell"},
			[]string{"dispatch", `hl.dsp.focus({ window = "class:org.quickshell" })`}},
		{"workspace focus", []string{"workspace.focus", "9"},
			[]string{"dispatch", `hl.dsp.focus({ workspace = "9" })`}},
		{"workspace cycle forward", []string{"workspace.cycle", "1"},
			[]string{"dispatch", `hl.dsp.focus({ workspace = "r+1" })`}},
		{"workspace cycle back", []string{"workspace.cycle", "-2"},
			[]string{"dispatch", `hl.dsp.focus({ workspace = "r-2" })`}},
		{"workspace to output", []string{"workspace.moveToOutput", "9", "eDP-2"},
			[]string{"dispatch", `hl.dsp.workspace.move({ workspace = "9", monitor = "eDP-2" })`}},
		{"special workspace", []string{"workspace.toggleSpecial", "sharebar"},
			[]string{"dispatch", `hl.dsp.workspace.toggle_special("sharebar")`}},
		{"session exit", []string{"session.exit"},
			[]string{"dispatch", `hl.dsp.exit()`}},
		{"output power on", []string{"output.power", "on"},
			[]string{"dispatch", `hl.dsp.dpms({ action = "on" })`}},
		{"output power off", []string{"output.power", "off", "eDP-2"},
			[]string{"dispatch", `hl.dsp.dpms({ action = "off", monitor = "eDP-2" })`}},
		{"output enable on", []string{"output.enable", "DP-1", "on"},
			[]string{"eval", `hl.monitor({ output = "DP-1", disabled = false })`}},
		{"output enable off", []string{"output.enable", "DP-1", "off"},
			[]string{"eval", `hl.monitor({ output = "DP-1", disabled = true })`}},
		{"submap enter", []string{"submap.enter", "resize"},
			[]string{"dispatch", `hl.dsp.submap("resize")`}},
		{"submap reset", []string{"submap.reset"},
			[]string{"dispatch", `hl.dsp.submap("reset")`}},
		// keyword is rejected by the Lua parser, so live config changes are eval.
		{"autoreload off", []string{"config.autoreload", "off"},
			[]string{"eval", `hl.config({ misc = { disable_autoreload = true } })`}},
		{"workspace layout", []string{"workspace.layout", "9", "master"},
			[]string{"eval", `hl.workspace_rule({ workspace = "9", layout = "master" })`}},
		{"border colours", []string{"decoration.borderColors", "#f3701e", "#0e0d0b"},
			[]string{"eval", `local general={["col.active_border"]="rgb(f3701e)",["col.inactive_border"]="rgb(0e0d0b)"}` + groupbarUpdate}},
		{"clear shader", []string{"decoration.screenShader"},
			[]string{"eval", `hl.config({ decoration = { screen_shader = "" } })`}},
		// Top-level hyprctl commands are not keywords and work unchanged.
		{"cursor", []string{"cursor.set", "Bibata-Modern-Ice", "24"},
			[]string{"setcursor", "Bibata-Modern-Ice", "24"}},
		{"keyboard layout", []string{"keyboard.cycleLayout"},
			[]string{"switchxkblayout", "all", "next"}},
		{"reload config only", []string{"config.reload", "config-only"},
			[]string{"reload", "config-only"}},
		// The same shipped Lua module runs live and on config reload.
		{"game mode on", []string{"decoration.gameMode", "on"},
			[]string{"eval", `dofile(` + luaStr(filepath.Join(hyprModulesDir(), "game_mode.lua")) + `)`}},
		{"game mode off", []string{"decoration.gameMode", "off"},
			[]string{"reload"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got []string
			restore := stubCtl(t, func(args ...string) ([]byte, error) {
				got = args
				return nil, nil
			})
			defer restore()
			if err := runAct(tc.args); err != nil {
				t.Fatalf("runAct(%v): %v", tc.args, err)
			}
			if strings.Join(got, "\x00") != strings.Join(tc.want, "\x00") {
				t.Errorf("argv mismatch\n got: %q\nwant: %q", got, tc.want)
			}
		})
	}
}

func TestGroupbarPaletteRefresh(t *testing.T) {
	lua, err := exec.LookPath("lua")
	if err != nil {
		t.Skip("lua is required for the groupbar config fixture")
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	var programs []string
	restore := stubCtl(t, func(args ...string) ([]byte, error) {
		if len(args) != 2 || args[0] != "eval" {
			t.Fatalf("unexpected command %q", args)
		}
		programs = append(programs, args[1])
		return nil, nil
	})
	defer restore()
	if err := runAct([]string{"decoration.borderColors", "#112233", "#445566"}); err != nil {
		t.Fatal(err)
	}
	if err := runAct([]string{"decoration.borderColors"}); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(lua, append([]string{"tests/hyprland-groupbar.lua"}, programs...)...)
	cmd.Dir = "../../.."
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("groupbar config: %v\n%s", err, out)
	}
}

// An explicit on or off must be idempotent: repeating the same request emits the
// same literal, never a toggle. The resume path can re-issue an enable while the
// lock surface is still appearing, and a toggling dispatcher field would flip the
// panel back off and flash the screen after wake (issues #264, #258, #277). The
// dispatcher reads the field named `action`, so the request names its intent.
// Adapted from @Sipper1236's PR #278.
func TestActOutputPowerIsIdempotent(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"on", []string{"output.power", "on"}, `hl.dsp.dpms({ action = "on" })`},
		{"off", []string{"output.power", "off"}, `hl.dsp.dpms({ action = "off" })`},
		{"on with monitor", []string{"output.power", "on", "eDP-2"},
			`hl.dsp.dpms({ action = "on", monitor = "eDP-2" })`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got []string
			restore := stubCtl(t, func(args ...string) ([]byte, error) {
				got = args
				return nil, nil
			})
			defer restore()
			if err := runAct(tc.args); err != nil {
				t.Fatalf("runAct(%v): %v", tc.args, err)
			}
			want := []string{"dispatch", tc.want}
			if strings.Join(got, "\x00") != strings.Join(want, "\x00") {
				t.Errorf("argv mismatch\n got: %q\nwant: %q", got, want)
			}
			got = nil
			if err := runAct(tc.args); err != nil {
				t.Fatalf("repeat runAct(%v): %v", tc.args, err)
			}
			if strings.Join(got, "\x00") != strings.Join(want, "\x00") {
				t.Errorf("repeat argv mismatch\n got: %q\nwant: %q", got, want)
			}
		})
	}
}

// A stored Mosaic choice outlives the plugin, so ryoku-output-tiling can hand
// it back while Hyprdrive is not loaded; Hyprland must get Split then.
func TestActWorkspaceLayoutMosaicNeedsHyprdrive(t *testing.T) {
	for _, tc := range []struct {
		plugins, want string
	}{
		{`[]`, `layout = "dwindle"`},
		{`[{"name":"hyprdrive"}]`, `layout = "mosaic"`},
	} {
		var evals []string
		restore := stubCtl(t, func(args ...string) ([]byte, error) {
			if len(args) > 0 && args[0] == "plugins" {
				return []byte(tc.plugins), nil
			}
			if len(args) == 2 && args[0] == "eval" {
				evals = append(evals, args[1])
			}
			return nil, nil
		})
		err := runAct([]string{"workspace.layout", "3", "mosaic"})
		restore()
		if err != nil {
			t.Fatal(err)
		}
		if len(evals) != 1 || !strings.Contains(evals[0], tc.want) {
			t.Errorf("plugins %s: evaluated %q, want %s", tc.plugins, evals, tc.want)
		}
	}
}

// Re-enabling a connector must not rewrite its layout. hl.monitor copies the
// output's existing rule and reapplies only the fields it is handed, so an
// enable that also named a mode, position or scale would snap the output back
// to "preferred at auto" and throw away the arrangement the user set. The
// enable-on payload therefore carries disabled alone -- the regression this
// pins is a re-enable that clobbered the layout.
func TestActOutputEnablePreservesLayout(t *testing.T) {
	var evals []string
	restore := stubCtl(t, func(args ...string) ([]byte, error) {
		if len(args) == 2 && args[0] == "eval" {
			evals = append(evals, args[1])
		}
		return nil, nil
	})
	defer restore()

	if err := runAct([]string{"output.enable", "DP-1", "on"}); err != nil {
		t.Fatalf("output.enable on: %v", err)
	}
	if len(evals) != 1 {
		t.Fatalf("output.enable on evaluated %d calls, want 1: %q", len(evals), evals)
	}
	got := evals[0]
	if !strings.Contains(got, `output = "DP-1"`) || !strings.Contains(got, "disabled = false") {
		t.Errorf("enable-on payload = %q, want output DP-1 with disabled = false", got)
	}
	for _, field := range []string{"mode", "position", "scale"} {
		if strings.Contains(got, field) {
			t.Errorf("enable-on payload %q sets %q, which would reset the output's layout", got, field)
		}
	}
}

func TestOutputRefreshChoosesCurrentResolution(t *testing.T) {
	outputs := []wm.Output{{
		Name: "eDP-1", Mode: "2560x1600@165.002",
		Modes: []string{"1920x1200@60", "2560x1600@60.001", "2560x1600@165.002"},
	}}
	for _, tc := range []struct {
		name string
		hz   float64
		want string
	}{
		{"exact", 165.002, "2560x1600@165.002"},
		{"nearest", 60, "2560x1600@60.001"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := closestOutputMode(outputs, "eDP-1", tc.hz)
			if err != nil || got != tc.want {
				t.Fatalf("closestOutputMode = %q, %v; want %q", got, err, tc.want)
			}
		})
	}
	if _, err := closestOutputMode([]wm.Output{{
		Name: "eDP-1", Mode: "3840x2160@60", Modes: []string{"2560x1600@60"},
	}}, "eDP-1", 60); err == nil || !strings.Contains(err.Error(), "current resolution") {
		t.Errorf("no-resolution-match error = %v", err)
	}
	if _, err := outputRefreshHz("sixty"); err == nil ||
		!strings.Contains(err.Error(), "positive decimal") {
		t.Errorf("malformed-hz error = %v", err)
	}
	if _, err := closestOutputMode(outputs, "DP-9", 60); err == nil ||
		!strings.Contains(err.Error(), "does not exist") {
		t.Errorf("missing-output error = %v", err)
	}
}

func TestActOutputRefreshPreservesLayout(t *testing.T) {
	var evals []string
	restore := stubCtl(t, func(args ...string) ([]byte, error) {
		switch {
		case len(args) == 3 && args[0] == "monitors" && args[1] == "all":
			return []byte(`[{
				"name":"eDP-1","width":2560,"height":1600,"scale":1.5,
				"refreshRate":165.002,
				"availableModes":["2560x1600@60.001Hz","2560x1600@165.002Hz"]
			}]`), nil
		case len(args) == 2 && args[0] == "eval":
			evals = append(evals, args[1])
		}
		return nil, nil
	})
	defer restore()

	if err := runAct([]string{"output.refresh", "eDP-1", "60"}); err != nil {
		t.Fatal(err)
	}
	want := `hl.monitor({ output = "eDP-1", mode = "2560x1600@60.001" })`
	if len(evals) != 1 || evals[0] != want {
		t.Fatalf("evals = %q, want one %q", evals, want)
	}
	for _, field := range []string{"position", "scale", "transform", "vrr", "disabled"} {
		if strings.Contains(evals[0], field) {
			t.Errorf("refresh payload %q changes %q", evals[0], field)
		}
	}
}

func TestActOutputRefreshRejectsMalformedHzBeforeIPC(t *testing.T) {
	called := false
	restore := stubCtl(t, func(...string) ([]byte, error) {
		called = true
		return nil, nil
	})
	defer restore()
	if err := runAct([]string{"output.refresh", "eDP-1", "sixty"}); err == nil {
		t.Fatal("expected an error for malformed hz")
	}
	if called {
		t.Fatal("malformed hz reached the compositor")
	}
}

// A missing argument must name the value, so a bad keybind is diagnosable, and
// must never reach the compositor with an empty selector (which Hyprland applies
// to the focused window).
func TestActRejectsMissingArgs(t *testing.T) {
	for _, args := range [][]string{
		{"window.focus"},
		{"window.place", "0xabc", "0", "0", "700"},
		{"window.moveToWorkspace", "0xabc"},
		{"workspace.focus"},
		{"workspace.moveToOutput", "9"},
		{"cursor.set", "Bibata"},
		{"cursor.visibility"},
		{"output.power"},
		{"decoration.borderColors", "#112233"},
		{"output.refresh"},
		{"output.refresh", "eDP-1"},
		{"window.summon"},
	} {
		called := false
		restore := stubCtl(t, func(...string) ([]byte, error) {
			called = true
			return nil, nil
		})
		err := runAct(args)
		restore()
		if err == nil {
			t.Errorf("runAct(%v): expected an error", args)
		}
		if called {
			t.Errorf("runAct(%v): reached the compositor despite a missing argument", args)
		}
	}
}

// window.summon raises an already-open window to the current workspace and
// focuses it. Titles remain the default; native apps can use their app id.
func TestActSummonRaisesMatchingWindow(t *testing.T) {
	const clients = `[
		{"address":"0xaaa","class":"other","title":"Other","initialTitle":"Other"},
		{"address":"0xbbb","class":"org.quickshell","title":"Ryoku Hub","initialTitle":"org.quickshell"},
		{"address":"0xccc","class":"org.quickshell","title":"stale","initialTitle":"Ryoku Hub"},
		{"address":"0xddd","class":"dev.ryoku.ryoport","title":"Ryoport","initialTitle":"Ryoport"}
	]`
	const active = `{"id":5}`

	var dispatched [][]string
	restore := stubCtl(t, func(args ...string) ([]byte, error) {
		switch {
		case len(args) == 2 && args[0] == "clients" && args[1] == "-j":
			return []byte(clients), nil
		case len(args) == 2 && args[0] == "activeworkspace" && args[1] == "-j":
			return []byte(active), nil
		case len(args) > 0 && args[0] == "dispatch":
			dispatched = append(dispatched, args)
		}
		return nil, nil
	})
	defer restore()

	if err := runAct([]string{"window.summon", "Ryoku Hub"}); err != nil {
		t.Fatalf("summon: %v", err)
	}
	want := [][]string{
		{"dispatch", `hl.dsp.window.move({ workspace = 5, window = "address:0xbbb" })`},
		{"dispatch", `hl.dsp.focus({ window = "address:0xbbb" })`},
	}
	if len(dispatched) != len(want) {
		t.Fatalf("dispatch count = %d, want %d: %q", len(dispatched), len(want), dispatched)
	}
	for i := range want {
		if strings.Join(dispatched[i], "\x00") != strings.Join(want[i], "\x00") {
			t.Errorf("dispatch %d\n got: %q\nwant: %q", i, dispatched[i], want[i])
		}
	}

	dispatched = nil
	if err := runAct([]string{"window.summon", "app-id:dev.ryoku.ryoport"}); err != nil {
		t.Fatalf("summon by app id: %v", err)
	}
	want = [][]string{
		{"dispatch", `hl.dsp.window.move({ workspace = 5, window = "address:0xddd" })`},
		{"dispatch", `hl.dsp.focus({ window = "address:0xddd" })`},
	}
	if len(dispatched) != len(want) {
		t.Fatalf("app-id dispatch count = %d, want %d: %q", len(dispatched), len(want), dispatched)
	}
	for i := range want {
		if strings.Join(dispatched[i], "\x00") != strings.Join(want[i], "\x00") {
			t.Errorf("app-id dispatch %d\n got: %q\nwant: %q", i, dispatched[i], want[i])
		}
	}

	// A title with no window is an error and never dispatches, so the keybind
	// falls through to launching the app.
	dispatched = nil
	if err := runAct([]string{"window.summon", "Nonexistent"}); err == nil {
		t.Error("summon of an absent title: expected an error")
	}
	if len(dispatched) != 0 {
		t.Errorf("summon of an absent title dispatched %q", dispatched)
	}
}

func TestActRejectsUnknownAction(t *testing.T) {
	restore := stubCtl(t, func(...string) ([]byte, error) { return nil, nil })
	defer restore()
	if err := runAct([]string{"window.teleport"}); err == nil {
		t.Fatal("expected an error for an unknown action")
	}
}

// The touchpad lock flips every pad through hl.device eval and keeps the intent
// in a flag file, because Hyprland re-enables every pad on a reload and exposes
// no per-device readback. Ported from ryoku-cmd-touchpad; the eval string and
// the flag file are the contract, so both are pinned.
func TestActTouchpadFlipsPadsAndTracksState(t *testing.T) {
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	flag := filepath.Join(state, "ryoku", "touchpad.disabled")

	prevNotify := touchpadNotify
	touchpadNotify = func(string, string) {}
	defer func() { touchpadNotify = prevNotify }()

	const devices = `{"mice":[{"name":"synps/2-touchpad"},{"name":"logitech-mouse"}]}`
	var evals []string
	restore := stubCtl(t, func(args ...string) ([]byte, error) {
		if len(args) == 2 && args[0] == "devices" && args[1] == "-j" {
			return []byte(devices), nil
		}
		if len(args) == 2 && args[0] == "eval" {
			evals = append(evals, args[1])
		}
		return nil, nil
	})
	defer restore()

	// off locks only the touchpad, not the mouse, and records the intent.
	evals = nil
	if err := runAct([]string{"input.touchpad", "off"}); err != nil {
		t.Fatalf("off: %v", err)
	}
	wantOff := []string{`hl.device({ name = "synps/2-touchpad", enabled = false })`}
	if strings.Join(evals, "\x00") != strings.Join(wantOff, "\x00") {
		t.Errorf("off evals\n got: %q\nwant: %q", evals, wantOff)
	}
	if _, err := os.Stat(flag); err != nil {
		t.Errorf("off did not write the flag file: %v", err)
	}

	// status reads the flag file, not the compositor.
	var buf bytes.Buffer
	prevOut := stdout
	stdout = bufio.NewWriter(&buf)
	err := runAct([]string{"input.touchpad", "status"})
	stdout.Flush()
	stdout = prevOut
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if strings.TrimSpace(buf.String()) != "off" {
		t.Errorf("status = %q, want off", buf.String())
	}

	// toggle from a stored off re-enables and clears the intent.
	evals = nil
	if err := runAct([]string{"input.touchpad", "toggle"}); err != nil {
		t.Fatalf("toggle: %v", err)
	}
	wantOn := []string{`hl.device({ name = "synps/2-touchpad", enabled = true })`}
	if strings.Join(evals, "\x00") != strings.Join(wantOn, "\x00") {
		t.Errorf("toggle evals\n got: %q\nwant: %q", evals, wantOn)
	}
	if _, err := os.Stat(flag); !os.IsNotExist(err) {
		t.Errorf("toggle did not remove the flag file: %v", err)
	}

	// restore with no stored off is silent and touches nothing.
	evals = nil
	if err := runAct([]string{"input.touchpad", "restore"}); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if len(evals) != 0 {
		t.Errorf("restore with no stored off dispatched %q", evals)
	}
}

// Hyprland has no touchpad-only sensitivity, so a stored touchpad speed is a
// per-pad hl.device override that restore pushes back after every start and
// reload; the mouse is never named, and an unset speed pushes nothing.
func TestActTouchpadRestorePushesPadSpeed(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	store := filepath.Join(cfg, "ryoku", "desktop.json")
	if err := os.MkdirAll(filepath.Dir(store), 0o755); err != nil {
		t.Fatal(err)
	}
	const devices = `{"mice":[{"name":"asuf1209:00-2808:0219-touchpad"},{"name":"logitech-mouse"}]}`
	var evals []string
	restore := stubCtl(t, func(args ...string) ([]byte, error) {
		if len(args) == 2 && args[0] == "devices" && args[1] == "-j" {
			return []byte(devices), nil
		}
		if len(args) == 2 && args[0] == "eval" {
			evals = append(evals, args[1])
		}
		return nil, nil
	})
	defer restore()

	for _, c := range []struct{ body, want string }{
		{`{"desktop":{"input":{"sensitivity":-0.5}}}`, ""},
		{`{"desktop":{"input":{"sensitivity":-0.5,"touchSensitivity":0.35}}}`,
			"hl.device({ name = \"asuf1209:00-2808:0219-touchpad\", sensitivity = 0.35 })\n"},
	} {
		if err := os.WriteFile(store, []byte(c.body), 0o644); err != nil {
			t.Fatal(err)
		}
		evals = nil
		if err := runAct([]string{"input.touchpad", "restore"}); err != nil {
			t.Fatalf("restore: %v", err)
		}
		if got := strings.Join(evals, ""); got != c.want {
			t.Errorf("store %s: evals %q, want %q", c.body, got, c.want)
		}
	}
}

// The freeze hands back the mode the user configured, read from the settings
// store rather than the live option: a previous freeze whose restore was lost
// leaves follow_mouse at 0 live, and reporting that back would "restore" the
// stuck value. The store is the durable truth, and its default matches the
// shipped input.lua.
func TestActFocusFollowsMouseReportsConfiguredMode(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	ryoku := filepath.Join(cfg, "ryoku")
	if err := os.MkdirAll(ryoku, 0o755); err != nil {
		t.Fatal(err)
	}
	store := `{"desktop":{"input":{"followMouse":2}}}`
	if err := os.WriteFile(filepath.Join(ryoku, "desktop.json"), []byte(store), 0o644); err != nil {
		t.Fatal(err)
	}

	var evals []string
	restore := stubCtl(t, func(args ...string) ([]byte, error) {
		if len(args) == 2 && args[0] == "eval" {
			evals = append(evals, args[1])
		}
		// A live getoption answering 0 (a lost restore) must not win: the
		// store's 2 is what the caller gets back.
		if len(args) == 3 && args[0] == "getoption" {
			return []byte(`{"int":0}`), nil
		}
		return nil, nil
	})
	defer restore()

	var buf bytes.Buffer
	prevOut := stdout
	stdout = bufio.NewWriter(&buf)
	err := runAct([]string{"input.focusFollowsMouse", "0"})
	stdout.Flush()
	stdout = prevOut
	if err != nil {
		t.Fatalf("freeze: %v", err)
	}
	if got := strings.TrimSpace(buf.String()); got != "2" {
		t.Errorf("reported previous mode = %q, want the configured 2", got)
	}
	if len(evals) != 1 || !strings.Contains(evals[0], "follow_mouse = 0") {
		t.Errorf("freeze evals = %q, want one follow_mouse = 0 eval", evals)
	}

	// No store at all: the shipped default (1) is reported, never empty, so
	// the caller always has a mode to put back.
	if err := os.Remove(filepath.Join(ryoku, "desktop.json")); err != nil {
		t.Fatal(err)
	}
	buf.Reset()
	stdout = bufio.NewWriter(&buf)
	err = runAct([]string{"input.focusFollowsMouse", "0"})
	stdout.Flush()
	stdout = prevOut
	if err != nil {
		t.Fatalf("freeze without store: %v", err)
	}
	if got := strings.TrimSpace(buf.String()); got != "1" {
		t.Errorf("default reported mode = %q, want 1", got)
	}
}

func TestActCursorVisibilityReportsAndRestoresState(t *testing.T) {
	var evals []string
	optionJSON := `{"bool":true}`
	restore := stubCtl(t, func(args ...string) ([]byte, error) {
		if len(args) == 3 && args[0] == "getoption" && args[1] == "cursor:invisible" {
			return []byte(optionJSON), nil
		}
		if len(args) == 2 && args[0] == "eval" {
			evals = append(evals, args[1])
		}
		return nil, nil
	})
	defer restore()

	var buf bytes.Buffer
	prevOut := stdout
	stdout = bufio.NewWriter(&buf)
	err := runAct([]string{"cursor.visibility", "hidden"})
	stdout.Flush()
	stdout = prevOut
	if err != nil {
		t.Fatalf("hide cursor: %v", err)
	}
	if got := strings.TrimSpace(buf.String()); got != "hidden" {
		t.Errorf("reported previous visibility = %q, want hidden", got)
	}
	if len(evals) != 1 || !strings.Contains(evals[0], "invisible = true") {
		t.Errorf("hide evals = %q, want one invisible = true eval", evals)
	}

	optionJSON = `{"int":0}`
	buf.Reset()
	stdout = bufio.NewWriter(&buf)
	err = runAct([]string{"cursor.visibility", "visible"})
	stdout.Flush()
	stdout = prevOut
	if err != nil {
		t.Fatalf("show cursor: %v", err)
	}
	if got := strings.TrimSpace(buf.String()); got != "visible" {
		t.Errorf("reported previous visibility = %q, want visible", got)
	}
	if len(evals) != 2 || !strings.Contains(evals[1], "invisible = false") {
		t.Errorf("show evals = %q, want invisible = false last", evals)
	}
}

// output.cycle steps the arrangement through ryoku-monitor, so the pin is that
// it execs `ryoku-monitor toggle`.
func TestActOutputCycleRunsMonitorToggle(t *testing.T) {
	dir := t.TempDir()
	argfile := filepath.Join(dir, "args")
	script := "#!/bin/sh\nprintf '%s' \"$*\" > " + argfile + "\n"
	if err := os.WriteFile(filepath.Join(dir, "ryoku-monitor"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	restore := stubCtl(t, func(...string) ([]byte, error) { return nil, nil })
	defer restore()
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err := runAct([]string{"output.cycle"}); err != nil {
		t.Fatalf("output.cycle: %v", err)
	}
	got, err := os.ReadFile(argfile)
	if err != nil {
		t.Fatalf("ryoku-monitor was not run: %v", err)
	}
	if strings.TrimSpace(string(got)) != "toggle" {
		t.Errorf("ryoku-monitor args = %q, want toggle", got)
	}
}

// Placement receives output-local logical pixels. Hyprland's dispatcher takes
// global logical coordinates, so only the output origin is added; fractional
// scale must not be applied a second time.
func TestWindowPlaceConvertsOutputLocalCoordinates(t *testing.T) {
	var dispatches []string
	restore := stubCtl(t, func(args ...string) ([]byte, error) {
		switch {
		case len(args) == 3 && args[0] == "monitors":
			return []byte(`[{"id":2,"name":"DP-2","x":1600,"y":50,"width":2560,"height":1440,"scale":1.5}]`), nil
		case len(args) == 2 && args[0] == "clients":
			return []byte(`[{"address":"0xabc","floating":false}]`), nil
		case len(args) == 2 && args[0] == "dispatch":
			dispatches = append(dispatches, args[1])
			return nil, nil
		default:
			t.Fatalf("unexpected hyprctl args: %q", args)
			return nil, nil
		}
	})
	defer restore()

	if err := runAct([]string{"window.place", "0xabc", "100", "180", "700", "520", "DP-2"}); err != nil {
		t.Fatalf("window.place: %v", err)
	}
	if len(dispatches) != 4 {
		t.Fatalf("dispatch count = %d, want float, output, size, position: %q", len(dispatches), dispatches)
	}
	last := dispatches[len(dispatches)-1]
	if !strings.Contains(last, "x = 1700") || !strings.Contains(last, "y = 230") {
		t.Errorf("position dispatcher = %q, want global logical 1700,230", last)
	}
	if strings.Contains(last, "1750") || strings.Contains(last, "320") {
		t.Errorf("position dispatcher double-applied output scale: %q", last)
	}
}

func TestWindowPlaceRejectsInvalidOutputScaleBeforeMutation(t *testing.T) {
	dispatched := false
	restore := stubCtl(t, func(args ...string) ([]byte, error) {
		if len(args) == 3 && args[0] == "monitors" {
			return []byte(`[{"id":2,"name":"DP-2","scale":0}]`), nil
		}
		dispatched = true
		return nil, nil
	})
	defer restore()

	err := runAct([]string{"window.place", "0xabc", "0", "0", "700", "520", "DP-2"})
	if err == nil || !strings.Contains(err.Error(), "invalid scale") {
		t.Fatalf("window.place invalid scale error = %v", err)
	}
	if dispatched {
		t.Error("window.place mutated the compositor after invalid output geometry")
	}
}

// pointer.locate answers in the output's own logical space: a scaled output
// divides its mode by the scale, a rotated one swaps its sides, and a pointer
// over no output is an error rather than a guess.
func TestPointerLocateReportsOutputLocalLogicalPosition(t *testing.T) {
	monitors := `[{"id":1,"name":"eDP-1","x":0,"y":0,"width":2880,"height":1800,"scale":1.5,"activeWorkspace":{"id":1}},` +
		`{"id":2,"name":"DP-2","x":1920,"y":0,"width":2560,"height":1440,"scale":1,"transform":1,"activeWorkspace":{"id":2}}]`
	for _, tc := range []struct {
		cursor string
		want   string
	}{
		{`{"x":1919,"y":1199}`, `{"output":"eDP-1","x":1919,"y":1199}`},
		{`{"x":2000,"y":2000}`, `{"output":"DP-2","x":80,"y":2000}`},
		{`{"x":1500,"y":1500}`, ""},
	} {
		restore := stubCtl(t, func(args ...string) ([]byte, error) {
			switch args[0] {
			case "cursorpos":
				return []byte(tc.cursor), nil
			case "monitors":
				return []byte(monitors), nil
			}
			t.Fatalf("unexpected hyprctl args: %q", args)
			return nil, nil
		})
		var buf bytes.Buffer
		prevOut := stdout
		stdout = bufio.NewWriter(&buf)
		err := runAct([]string{"pointer.locate"})
		stdout.Flush()
		stdout = prevOut
		restore()
		if tc.want == "" {
			if err == nil {
				t.Errorf("cursor %s: located %q, want an error off every output", tc.cursor, buf.String())
			}
			continue
		}
		if err != nil {
			t.Fatalf("cursor %s: %v", tc.cursor, err)
		}
		if got := strings.TrimSpace(buf.String()); got != tc.want {
			t.Errorf("cursor %s: located %s, want %s", tc.cursor, got, tc.want)
		}
	}
}

// stubCtl swaps the compositor call and satisfies live(), which every action
// checks before dispatching.
func stubCtl(t *testing.T, fn func(...string) ([]byte, error)) func() {
	t.Helper()
	prevCtl, prevQuery := ctl, query
	prevSig := os.Getenv("HYPRLAND_INSTANCE_SIGNATURE")
	prevAlive := aliveCheck
	ctl = fn
	// Reads answer through the same stub with hyprctl's -j argv, so one fake
	// serves both paths.
	query = func(args ...string) ([]byte, error) { return fn(append(args, "-j")...) }
	aliveCheck = func(string) bool { return true }
	os.Setenv("HYPRLAND_INSTANCE_SIGNATURE", "test")
	return func() {
		ctl, query = prevCtl, prevQuery
		aliveCheck = prevAlive
		os.Setenv("HYPRLAND_INSTANCE_SIGNATURE", prevSig)
	}
}

// A palette change recolors the cursor images but the running compositor keeps
// the old theme cached; cursor.reassert must set the store's resolved theme
// (DYNAMIC included) without a settings save.
func TestCursorReassertUsesResolvedStoreTheme(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	store := filepath.Join(dir, "ryoku", "desktop.json")
	if err := os.MkdirAll(filepath.Dir(store), 0o755); err != nil {
		t.Fatal(err)
	}
	body := `{"desktop":{"cursor":{"theme":"DYNAMIC","size":18}}}`
	if err := os.WriteFile(store, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	var got []string
	done := stubCtl(t, func(args ...string) ([]byte, error) {
		got = args
		return nil, nil
	})
	defer done()
	if err := runAct([]string{"cursor.reassert"}); err != nil {
		t.Fatalf("cursor.reassert: %v", err)
	}
	if len(got) < 3 || got[0] != "setcursor" || got[1] == "" || got[1] == "DYNAMIC" || got[2] != "18" {
		t.Fatalf("setcursor args = %v, want a resolved theme at size 18", got)
	}
}

// window.hide stashes a named window in the scratchpad without following it,
// and hands the focused case to the same Lua the Super+H bind runs, which also
// undoes the focus a silent move drags into the special workspace.
func TestActWindowHide(t *testing.T) {
	var dispatched, evaled []string
	restore := stubCtl(t, func(args ...string) ([]byte, error) {
		if len(args) == 2 && args[0] == "dispatch" {
			dispatched = append(dispatched, args[1])
		}
		if len(args) == 2 && args[0] == "eval" {
			evaled = append(evaled, args[1])
		}
		return nil, nil
	})
	defer restore()

	if err := runAct([]string{"window.hide", "0xbbb"}); err != nil {
		t.Fatal(err)
	}
	want := `hl.dsp.window.move({ workspace = "special:scratch", window = "address:0xbbb", follow = false })`
	if len(dispatched) != 1 || dispatched[0] != want {
		t.Errorf("dispatched %q, want %q", dispatched, want)
	}
	if err := runAct([]string{"window.hide", "focused"}); err != nil {
		t.Fatal(err)
	}
	if want := `require("modules.workspaces").hide()`; len(evaled) != 1 || evaled[0] != want {
		t.Errorf("eval calls = %q, want one %q", evaled, want)
	}
	if err := runAct([]string{"window.hide"}); err == nil {
		t.Error("window.hide without a target must fail")
	}
}

// writeHyprColorsLua must emit the exact return table decoration.lua reads.
func TestWriteHyprColorsLua(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))

	if err := writeHyprColorsLua("#ce5e32", "#46433f"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(hyprColorsPath())
	if err != nil {
		t.Fatal(err)
	}
	want := "return {\n    active = \"#ce5e32\",\n    inactive = \"#46433f\",\n}\n"
	if string(got) != want {
		t.Fatalf("hypr-colors.lua =\n%q\nwant:\n%q", string(got), want)
	}

	// A second call with the same content must not rewrite the file.
	info1, _ := os.Stat(hyprColorsPath())
	if err := writeHyprColorsLua("#ce5e32", "#46433f"); err != nil {
		t.Fatal(err)
	}
	info2, _ := os.Stat(hyprColorsPath())
	if !info1.ModTime().Equal(info2.ModTime()) {
		t.Error("writeHyprColorsLua rewrote file with identical content")
	}

	// An unwritable cache path must surface an error rather than silently
	// leaving stale colours on disk for the next compositor reload.
	blocker := filepath.Join(dir, "cache-file")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CACHE_HOME", blocker)
	if err := writeHyprColorsLua("#ce5e32", "#46433f"); err == nil {
		t.Error("writeHyprColorsLua succeeded when cache dir was blocked by a file")
	}
}

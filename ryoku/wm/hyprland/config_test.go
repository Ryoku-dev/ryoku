package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	wm "ryoku-wm"
)

func TestBrowserRoleIsNotSessionBrowser(t *testing.T) {
	o := defaultOverrides()
	o.Apps = map[string]string{"browser": "launcher-browser", "terminal": "foot"}
	o.Env = []EnvVar{{Key: "EDITOR", Value: "vi"}}
	cfg := genLua(o, false)
	if strings.Contains(cfg, `hl.env("BROWSER",`) {
		t.Error("the launcher browser leaked into the session")
	}
	if !strings.Contains(cfg, `hl.env("TERMINAL", "foot")`) || !strings.Contains(cfg, `hl.env("EDITOR", "vi")`) {
		t.Error("the terminal role or an explicit environment variable was lost")
	}
	for _, browser := range []string{"manual-browser --private", ""} {
		o.Env = []EnvVar{{Key: "BROWSER", Value: browser}}
		cfg := genLua(o, false)
		if strings.Count(cfg, `hl.env("BROWSER",`) != 1 || !strings.Contains(cfg, `hl.env("BROWSER", "`+browser+`")`) {
			t.Errorf("BROWSER should be set only to the explicit value %q", browser)
		}
	}
}

// A custom keybind with release mode on must emit the Hyprland release flag, and
// a press keybind must not carry it: this is written into settings.lua, so a
// regression would silently change when shortcuts fire.
func TestGenKeybindReleaseFlag(t *testing.T) {
	press := genKeybind(Keybind{Keys: "SUPER + M", Action: "exec", Value: "kitty"})
	if got, want := press, "hl.bind(\"SUPER + M\", hl.dsp.exec_cmd(\"kitty\"))\n"; got != want {
		t.Fatalf("press bind:\n got %q\nwant %q", got, want)
	}
	release := genKeybind(Keybind{Keys: "SUPER + M", Action: "exec", Value: "kitty", Release: true})
	if got, want := release, "hl.bind(\"SUPER + M\", hl.dsp.exec_cmd(\"kitty\"), { release = true })\n"; got != want {
		t.Fatalf("release bind:\n got %q\nwant %q", got, want)
	}
}

// A custom bind on a number-pad digit binds both keypad faces: the digit for
// NumLock on and its NumLock-off twin, so it fires whichever way NumLock sits,
// the same coverage the shipped families get. A non-numpad chord stays one bind.
func TestGenKeybindNumpadTwin(t *testing.T) {
	got := genKeybind(Keybind{Keys: "SUPER + KP_5", Action: "exec", Value: "kitty"})
	want := "hl.bind(\"SUPER + KP_5\", hl.dsp.exec_cmd(\"kitty\"))\n" +
		"hl.bind(\"SUPER + KP_Begin\", hl.dsp.exec_cmd(\"kitty\"))\n"
	if got != want {
		t.Fatalf("numpad custom bind:\n got %q\nwant %q", got, want)
	}
	if plain := genKeybind(Keybind{Keys: "SUPER + M", Action: "close"}); strings.Count(plain, "hl.bind(") != 1 {
		t.Errorf("non-numpad bind emitted %d lines, want 1: %q", strings.Count(plain, "hl.bind("), plain)
	}
}

// Hyprland's rebind path is a single K() lookup, so a bind rebound onto the
// number pad registers one keysym and fires in one NumLock state only. The legend
// row names that limit rather than leaving the user a chord that half works.
func TestRebindNumpadHint(t *testing.T) {
	o := defaultOverrides()
	o.KeybindRebinds = map[string]string{"SUPER + Q": "SUPER + KP_1"}
	var row wm.BindRow
	for _, r := range buildBindRows(repoModules(), o) {
		if r.ID == "window.close" {
			row = r
			break
		}
	}
	if row.ID == "" {
		t.Fatal("window.close row missing")
	}
	if row.Chord != "SUPER + KP_1" {
		t.Errorf("chord = %q, want SUPER + KP_1", row.Chord)
	}
	if !strings.Contains(row.Hint, "Works with NumLock on") {
		t.Errorf("hint = %q, want it to name the NumLock-on limit", row.Hint)
	}
}

// A family rebind is stored as one {n} entry, but binds.lua looks up each member
// and both number-pad faces through its own K() lookup, so renderRebinds expands
// the placeholder: a digit family into its ten [SUPER + d] entries, a keypad
// family into twenty, the ten KP_ digits and their NumLock-off twins. A
// non-family rebind is left as the single entry it always was.
func TestRenderRebindsExpandsFamily(t *testing.T) {
	digit := string(renderRebinds(Overrides{KeybindRebinds: map[string]string{"SUPER + {n}": "SUPER + CTRL + {n}"}}))
	if n := strings.Count(digit, "] = "); n != 10 {
		t.Errorf("digit family expanded to %d entries, want 10:\n%s", n, digit)
	}
	for _, want := range []string{`["SUPER + 1"] = "SUPER + CTRL + 1"`, `["SUPER + 0"] = "SUPER + CTRL + 0"`} {
		if !strings.Contains(digit, want) {
			t.Errorf("digit family missing entry %s", want)
		}
	}

	kp := string(renderRebinds(Overrides{KeybindRebinds: map[string]string{"SUPER + KP_{n}": "SUPER + ALT + KP_{n}"}}))
	if n := strings.Count(kp, "] = "); n != 20 {
		t.Errorf("keypad family expanded to %d entries, want 20:\n%s", n, kp)
	}
	for _, want := range []string{`["SUPER + KP_1"] = "SUPER + ALT + KP_1"`, `["SUPER + KP_End"] = "SUPER + ALT + KP_End"`} {
		if !strings.Contains(kp, want) {
			t.Errorf("keypad family missing entry %s", want)
		}
	}

	plain := string(renderRebinds(Overrides{KeybindRebinds: map[string]string{"SUPER + Q": "SUPER + X"}}))
	if n := strings.Count(plain, "] = "); n != 1 {
		t.Errorf("plain rebind expanded to %d entries, want 1:\n%s", n, plain)
	}
}

// The shipped input.lua puts keyboard focus under the cursor, and the
// diff-based config must not re-emit that default, or settings.lua would override
// the shipped module with the same value for no reason.
func TestDefaultFollowMouseMatchesShippedInput(t *testing.T) {
	const cursorFocus = 1
	if got := defaultOverrides().Input.FollowMouse; got != cursorFocus {
		t.Fatalf("default input.follow_mouse = %d, want %d", got, cursorFocus)
	}
	inputConfig, err := os.ReadFile(filepath.Join("..", "..", "hyprland", "modules", "input.lua"))
	if err != nil {
		t.Fatalf("read shipped input config: %v", err)
	}
	if !regexp.MustCompile(`(?m)^[[:space:]]*follow_mouse[[:space:]]*=[[:space:]]*1,[[:space:]]*$`).Match(inputConfig) {
		t.Fatal("shipped input.lua must put keyboard focus under the cursor")
	}
	if config := genConfig(defaultOverrides(), false); strings.Contains(config, "follow_mouse =") {
		t.Fatalf("default settings.lua overrides input.lua:\n%s", config)
	}
}

func TestDefaultCursorNoWarpsInShippedInput(t *testing.T) {
	inputPath, err := filepath.Abs(filepath.Join("..", "..", "hyprland", "modules", "input.lua"))
	if err != nil {
		t.Fatalf("resolve shipped input config: %v", err)
	}
	if lua, err := exec.LookPath("lua"); err == nil {
		cmd := exec.Command(lua, "-")
		cmd.Stdin = strings.NewReader(`
local captured
hl = { config = function(cfg) captured = cfg end }
dofile(` + luaStr(inputPath) + `)
assert(type(captured) == "table", "input.lua must pass a table to hl.config")
assert(type(captured.cursor) == "table" and captured.cursor.no_warps == true, "shipped input.lua must set cursor.no_warps = true")
`)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("evaluate shipped input.lua: %v\n%s", err, out)
		}
	} else {
		inputConfig, err := os.ReadFile(inputPath)
		if err != nil {
			t.Fatalf("read shipped input config: %v", err)
		}
		if !regexp.MustCompile(`(?s)\bcursor[[:space:]]*=[[:space:]]*\{[^{}]*\bno_warps[[:space:]]*=[[:space:]]*true\b[^{}]*\}`).Match(inputConfig) {
			t.Fatal("shipped input.lua must set cursor.no_warps = true")
		}
	}
	if config := genConfig(defaultOverrides(), false); strings.Contains(config, "no_warps =") {
		t.Fatalf("default settings.lua overrides cursor.no_warps from input.lua:\n%s", config)
	}
}

func TestGenConfigTiledBlurRule(t *testing.T) {
	const rule = `hl.window_rule({ name = "tiled-blur", match = { float = false }, no_blur = false })`
	tests := []struct {
		name      string
		configure func(*Overrides)
		want      int
	}{
		{name: "default", want: 0},
		{name: "translucent active", configure: func(o *Overrides) {
			o.Appearance.ActiveOpacity = 0.85
		}, want: 1},
		{name: "blur disabled", configure: func(o *Overrides) {
			o.Appearance.ActiveOpacity = 0.85
			o.Appearance.BlurEnabled = false
		}, want: 0},
		{name: "translucent inactive", configure: func(o *Overrides) {
			o.Appearance.InactiveOpacity = 0.8
		}, want: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o := defaultOverrides()
			if tt.configure != nil {
				tt.configure(&o)
			}
			if got := strings.Count(genConfig(o, false), rule); got != tt.want {
				t.Fatalf("tiled blur rule count = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestGenAppOverrideTranslucentBlur(t *testing.T) {
	base := AppOverride{
		Class: "kitty", Opacity: 0.9, Rounding: -1, BorderSize: -1, Blur: "inherit",
	}
	want := `hl.window_rule({ name = "ryoku-app-1", match = { class = "kitty" }, opacity = 0.9, no_blur = false })` + "\n"
	if got := genAppOverride(0, base); got != want {
		t.Fatalf("inherited blur:\n got %q\nwant %q", got, want)
	}

	base.Blur = "off"
	want = `hl.window_rule({ name = "ryoku-app-1", match = { class = "kitty" }, opacity = 0.9, no_blur = true })` + "\n"
	if got := genAppOverride(0, base); got != want {
		t.Fatalf("disabled blur:\n got %q\nwant %q", got, want)
	}
}

// Automatic HDR stays opt-in because a fullscreen browser can make some
// DisplayPort panels lose signal during the mode switch. The base module owns
// the safe default, while the generated user overlay must still be able to
// override it and survive materialization.
func TestAutoHDROffByDefaultAndUserOverlayCanEnable(t *testing.T) {
	if defaultOverrides().Render.AutoHDR {
		t.Fatal("automatic HDR must default off")
	}
	base, err := os.ReadFile(filepath.Join("..", "..", "hyprland", "modules", "render.lua"))
	if err != nil {
		t.Fatalf("read shipped render config: %v", err)
	}
	if !regexp.MustCompile(`(?m)^[[:space:]]*cm_auto_hdr[[:space:]]*=[[:space:]]*0,[[:space:]]*$`).Match(base) {
		t.Fatal("shipped render.lua must disable automatic HDR")
	}
	if !bytes.Contains(schemaRows, []byte(`"wm.hyprland.render.autoHdr"`)) {
		t.Fatal("schema missing automatic HDR control")
	}
	if cfg := genConfig(defaultOverrides(), false); strings.Contains(cfg, "cm_auto_hdr") {
		t.Fatalf("default settings.lua overrides render.lua:\n%s", cfg)
	}
	on := defaultOverrides()
	on.Render.AutoHDR = true
	if cfg := genConfig(on, false); !strings.Contains(cfg, "render = { cm_auto_hdr = 1 }") {
		t.Fatalf("enabled automatic HDR missing from settings.lua:\n%s", cfg)
	}
	if cfg := fullConfigLua(defaultOverrides(), false); !strings.Contains(cfg, "render = { cm_auto_hdr = 0 }") {
		t.Fatalf("preview cannot switch automatic HDR off:\n%s", cfg)
	}
	if cfg := fullConfigLua(on, false); !strings.Contains(cfg, "render = { cm_auto_hdr = 1 }") {
		t.Fatalf("preview cannot switch automatic HDR on:\n%s", cfg)
	}

	config := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("RYOKU_GREETER_NUMLOCK_FILE", filepath.Join(t.TempDir(), "greeter-numlock"))
	store := filepath.Join(config, "ryoku", "desktop.json")
	if err := os.MkdirAll(filepath.Dir(store), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store, []byte(`{"wm":{"hyprland":{"render":{"autoHdr":true}}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	old := stdout
	stdout = bufio.NewWriter(&output)
	t.Cleanup(func() { stdout = old })
	if err := runApply([]string{store}); err != nil {
		t.Fatal(err)
	}
	stdout.Flush()
	for _, path := range []string{
		filepath.Join(config, "hypr", "settings.lua"),
		filepath.Join(config, "ryoku", "user_edits", "hypr", "settings.lua"),
	} {
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read generated %s: %v", path, err)
		}
		if !bytes.Contains(body, []byte("render = { cm_auto_hdr = 1 }")) {
			t.Fatalf("%s cannot force automatic HDR on:\n%s", path, body)
		}
	}
}

// Hyprland tames a maximise-on-open by refusing the client's request outright, a
// catch-all suppress_event rule. This is the whole of the Hyprland side, so it
// is pinned by the exact line and by its presence in the full config when the
// setting is on and its absence when off.
func TestGenTameMaximizeOnOpen(t *testing.T) {
	on := defaultOverrides() // TameMaximizeOnOpen defaults on
	want := `hl.window_rule({ name = "ryoku-tame-maximize-on-open", match = { class = ".*" }, suppress_event = "maximize" })` + "\n"
	if got := genTameMaximizeOnOpen(on); got != want {
		t.Fatalf("rule on:\n got %q\nwant %q", got, want)
	}
	if !strings.Contains(genLua(on, false), "ryoku-tame-maximize-on-open") {
		t.Fatal("the full config must carry the tame rule when the setting is on")
	}

	off := defaultOverrides()
	off.Windows.TameMaximizeOnOpen = false
	if got := genTameMaximizeOnOpen(off); got != "" {
		t.Fatalf("rule off must emit nothing, got %q", got)
	}
	if strings.Contains(genLua(off, false), "suppress_event") {
		t.Fatalf("the full config must carry no suppress rule when the setting is off:\n%s", genLua(off, false))
	}
}

// "DYNAMIC" is a store role, not a theme on disk: the loaded overrides must
// carry the concrete wallpaper-following theme, or settings.lua exports an
// XCURSOR_THEME no loader can open and the pointer falls back to a bitmap.
func TestLoadStoreResolvesDynamicCursor(t *testing.T) {
	dir := t.TempDir()
	store := filepath.Join(dir, "desktop.json")
	body := `{"desktop":{"cursor":{"theme":"DYNAMIC","size":18}}}`
	if err := os.WriteFile(store, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	o := loadStore(store)
	if o.Cursor.Theme != wm.CursorThemeMaterial {
		t.Fatalf("loaded theme = %q, want %q", o.Cursor.Theme, wm.CursorThemeMaterial)
	}
	if cfg := genLua(o, false); !strings.Contains(cfg, `hl.env("XCURSOR_THEME", "`+wm.CursorThemeMaterial+`")`) {
		t.Fatalf("settings.lua does not export the resolved theme:\n%s", cfg)
	}
}

// The border follows the wallpaper unless the user pins a fixed colour. Following
// omits col.active_border from settings.lua so decoration.lua's palette border
// wins, and the live act pushes the palette colours on a wallpaper change. Fixed
// pins the colour in settings.lua and refreshes only group tabs, so a wallpaper change
// never overrides the chosen colour.
func TestBorderFollowsPaletteGatesConfigAndAct(t *testing.T) {
	writeStore := func(t *testing.T, followBorder bool) {
		home := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", home)
		ryoku := filepath.Join(home, "ryoku")
		if err := os.MkdirAll(ryoku, 0o755); err != nil {
			t.Fatal(err)
		}
		store := fmt.Sprintf(`{"desktop":{"appearance":{"borderFollowsPalette":%t}}}`, followBorder)
		if err := os.WriteFile(filepath.Join(ryoku, "desktop.json"), []byte(store), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("following omits the pin and the act applies", func(t *testing.T) {
		writeStore(t, true)
		o := loadStore(desktopStorePath())
		if !borderFollowsPalette(o) {
			t.Fatal("a following border under a wallpaper-driven theme must follow the palette")
		}
		if cfg := genConfig(o, borderFollowsPalette(o)); strings.Contains(cfg, "col.active_border") {
			t.Fatalf("a following border must omit col.active_border\n%s", cfg)
		}
		var got []string
		restore := stubCtl(t, func(args ...string) ([]byte, error) { got = args; return nil, nil })
		defer restore()
		if err := runAct([]string{"decoration.borderColors", "#112233", "#445566"}); err != nil {
			t.Fatal(err)
		}
		if len(got) == 0 || got[0] != "eval" {
			t.Fatalf("a following border must push the palette colours live, got %q", got)
		}
	})

	t.Run("fixed keeps the pin and refreshes only group tabs", func(t *testing.T) {
		writeStore(t, false)
		o := loadStore(desktopStorePath())
		if borderFollowsPalette(o) {
			t.Fatal("a pinned border must not follow the palette")
		}
		if cfg := genConfig(o, borderFollowsPalette(o)); !strings.Contains(cfg, "col.active_border") {
			t.Fatalf("a fixed border must pin col.active_border\n%s", cfg)
		}
		var got []string
		restore := stubCtl(t, func(args ...string) ([]byte, error) { got = args; return nil, nil })
		defer restore()
		if err := runAct([]string{"decoration.borderColors", "#112233", "#445566"}); err != nil {
			t.Fatal(err)
		}
		if len(got) != 2 || got[0] != "eval" || got[1] != "local general=nil"+groupbarUpdate || strings.Contains(got[1], "col.active_border") {
			t.Fatalf("expected only the groupbar refresh, got %q", got)
		}
	})
}

// A second layout's variant rides its own slot of kb_variant (",winkeys"), and
// the switch key stays in kb_options: the Hub writes all three and the config
// has to carry them through untouched.
func TestGenConfigKeepsSecondLayoutVariantSlot(t *testing.T) {
	o := defaultOverrides()
	o.inputSaved = true
	o.Input.KbLayout, o.Input.KbVariant, o.Input.KbOptions = "us,ir", ",winkeys", "grp:alt_shift_toggle"
	cfg := genConfig(o, false)
	for _, want := range []string{`kb_layout = "us,ir"`, `kb_variant = ",winkeys"`, `kb_options = "grp:alt_shift_toggle"`} {
		if !strings.Contains(cfg, want) {
			t.Errorf("settings.lua lacks %s\n%s", want, cfg)
		}
	}
}

// A plugin loaded by hand (a rebuild, the login sync) survives a reload, so a
// Save that turns it off has to unload it or key sounds keep playing (#1148).
func TestApplyUnloadsAPluginTurnedOff(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	config := filepath.Join(home, "config")
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("RYOKU_GREETER_NUMLOCK_FILE", filepath.Join(home, "greeter-numlock"))
	so := filepath.Join(home, ".local", "lib", "hyprland", "plugins", "keysounds.so")
	store := filepath.Join(config, "ryoku", "desktop.json")
	for _, p := range []string{so, store} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(so, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store, []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var unloaded []string
	defer stubCtl(t, func(args ...string) ([]byte, error) {
		switch strings.Join(args, " ") {
		case "plugins list -j":
			return []byte(`[{"name":"keysounds"}]`), nil
		case "plugin unload " + so:
			unloaded = append(unloaded, so)
		}
		return nil, nil
	})()
	old := stdout
	stdout = bufio.NewWriter(io.Discard)
	t.Cleanup(func() { stdout = old })
	if err := runApply([]string{store}); err != nil {
		t.Fatal(err)
	}
	if len(unloaded) != 1 {
		t.Fatalf("keysounds turned off but not unloaded: %v", unloaded)
	}
}

// An import of a niri config can leave niri's key-sound daemon line in the
// shared autostart. Hyprland plays key sounds through its own plugin, whose
// switch never writes the daemon's conf, so settings.lua must not start the
// daemon and must keep the user's own entries.
func TestGenStartHookSkipsNiriKeysoundsDaemon(t *testing.T) {
	o := defaultOverrides()
	o.Autostart = []Autostart{
		{Command: "command -v ryoku-keysounds >/dev/null 2>&1 && ! pgrep -x ryoku-keysounds >/dev/null 2>&1 && ryoku-keysounds"},
		{Command: "ryoku-keysounds"},
		{Command: "kitty"},
	}
	lua := genLua(o, false)
	if strings.Contains(lua, "ryoku-keysounds") {
		t.Fatalf("settings.lua starts the niri key-sound daemon:\n%s", lua)
	}
	if !strings.Contains(lua, `hl.exec_cmd("kitty")`) {
		t.Fatalf("the user's own autostart entry was lost:\n%s", lua)
	}
}

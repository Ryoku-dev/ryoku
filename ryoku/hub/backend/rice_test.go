package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// writeDesktopStore lays flat hypr sections into the namespaced desktop.json the
// store now uses, so a test can keep writing the sections it cares about.
func writeDesktopStore(t *testing.T, flat string) {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(flat), &m); err != nil {
		t.Fatal(err)
	}
	if err := setHyprSections(m); err != nil {
		t.Fatal(err)
	}
}

// A snapshot captures shell.json whole and applies it whole: omit drops only
// the denylisted personal / regional keys (so a new look key travels
// automatically), and a nil-allowlist overlay sets every captured key while
// leaving a key the rice never carried untouched.
func TestShellCaptureOmitsPersonalAndOverlaysWhole(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	p := shellStorePath()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(`{"barStyle":"noctalia","frameBars":{"style":"slate-frame"},"weatherLocation":"Oslo","fontScale":1.3}`), 0o644); err != nil {
		t.Fatal(err)
	}

	// capture: the whole look travels, the personal key is held back.
	look := omit(readJSONMap(p), riceShellOmit)
	if look["barStyle"] != "noctalia" || look["fontScale"] == nil {
		t.Fatalf("omit dropped a look key: %v", look)
	}
	if _, ok := look["weatherLocation"]; ok {
		t.Fatal("omit leaked a personal key")
	}

	// apply onto a recipient: every captured key lands, and a personal key the
	// rice never carried survives.
	recipient := filepath.Join(dir, "recipient.json")
	if err := os.WriteFile(recipient, []byte(`{"barStyle":"caelestia","weatherLocation":"Berlin"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := overlayStore(recipient, look, nil); err != nil {
		t.Fatal(err)
	}
	got := readJSONMap(recipient)
	if got["barStyle"] != "noctalia" {
		t.Fatalf("overlay did not set barStyle: %v", got["barStyle"])
	}
	if got["frameBars"].(map[string]any)["style"] != "slate-frame" {
		t.Fatalf("overlay did not carry frameBars: %v", got["frameBars"])
	}
	if got["weatherLocation"] != "Berlin" {
		t.Fatalf("overlay clobbered a key the rice never carried: %v", got["weatherLocation"])
	}
}

// capture holds back the author's private and behavior-only shell blocks:
// oni (prompt history, fullAccess, harness/model), phone, sounds, batteryAlerts,
// audio and clipboard retention. barStyle, gamebar and notifications are look
// and still travel.
func TestRiceCaptureOmitsPrivateShellBlocks(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	if err := os.MkdirAll(filepath.Join(dir, "ryoku"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeDesktopStore(t, `{"appearance":{"rounding":10}}`)
	store := `{"barStyle":"noctalia","gamebar":{"dim":0.4},"notifications":{"notification_position":"Left"},` +
		`"oni":{"history":["testing hello?"],"fullAccess":true,"harness":"opencode","model":"opencode/big-pickle"},` +
		`"phone":{"enabled":false,"scrcpy":{"wirelessIp":"192.168.1.20"}},"sounds":{"volume":"bell"},` +
		`"batteryAlerts":{"enabled":false},"audio":{"boost":true},"clipboard":{"readPictures":true,"pruneWeekly":true}}`
	if err := os.WriteFile(shellStorePath(), []byte(store), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := captureRice("Private", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"oni", "phone", "sounds", "batteryAlerts", "audio", "clipboard"} {
		if _, ok := r.Look["shell"][k]; ok {
			t.Fatalf("captured shell carries private block %s: %v", k, r.Look["shell"])
		}
	}
	if r.Look["shell"]["barStyle"] != "noctalia" {
		t.Fatalf("capture lost barStyle: %v", r.Look["shell"])
	}
	if gb, ok := r.Look["shell"]["gamebar"].(map[string]any); !ok || gb["dim"] != 0.4 {
		t.Fatalf("capture lost gamebar: %v", r.Look["shell"])
	}
	if _, ok := r.Look["shell"]["notifications"]; !ok {
		t.Fatalf("capture lost notifications look: %v", r.Look["shell"])
	}
}

// a rice saved before the shell filter existed (like store PR 258) carries the
// author's oni history and phone/sounds/batteryAlerts/audio/clipboard settings.
// apply must drop them so the recipient's stay, while barStyle and gamebar land.
func TestRiceApplyDropsPrivateShellBlocks(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(home, "run"))
	t.Setenv("RYOKU_SYSTEM_RICES_DIR", t.TempDir())
	if err := os.MkdirAll(filepath.Join(home, ".config", "ryoku"), 0o755); err != nil {
		t.Fatal(err)
	}
	recipient := `{"barStyle":"orpheus","phone":{"enabled":true},"sounds":{"volume":"chime"},` +
		`"oni":{"history":["mine"]},"clipboard":{"readPictures":false}}`
	if err := os.WriteFile(shellStorePath(), []byte(recipient), 0o644); err != nil {
		t.Fatal(err)
	}
	r := Rice{
		Schema: riceSchema, Slug: "legacy", Name: "Legacy",
		Color: RiceColor{Mode: "wallpaper"},
		Look: map[string]map[string]any{
			"hypr": {}, "launcher": {},
			"shell": {
				"barStyle":      "noctalia",
				"gamebar":       map[string]any{"dim": 0.4},
				"oni":           map[string]any{"history": []any{"testing hello?"}, "fullAccess": true},
				"phone":         map[string]any{"enabled": false},
				"sounds":        map[string]any{"volume": "bell"},
				"batteryAlerts": map[string]any{"enabled": false},
				"audio":         map[string]any{"boost": true},
				"clipboard":     map[string]any{"readPictures": true},
			},
		},
	}
	if err := saveRice(r); err != nil {
		t.Fatal(err)
	}

	origRun, origReload := riceRun, riceReload
	riceRun = func(string, ...string) error { return nil }
	riceReload = func() {}
	t.Cleanup(func() { riceRun, riceReload = origRun, origReload })

	if err := applyRice("legacy", nil); err != nil {
		t.Fatal(err)
	}
	got := readJSONMap(shellStorePath())
	if phone, ok := got["phone"].(map[string]any); !ok || phone["enabled"] != true {
		t.Fatalf("legacy rice turned the recipient's phone off: %v", got["phone"])
	}
	if oni, ok := got["oni"].(map[string]any); !ok || oni["history"].([]any)[0] != "mine" {
		t.Fatalf("legacy rice overwrote the recipient's oni block: %v", got["oni"])
	}
	if sounds, ok := got["sounds"].(map[string]any); !ok || sounds["volume"] != "chime" {
		t.Fatalf("legacy rice overwrote the recipient's sounds: %v", got["sounds"])
	}
	if clip, ok := got["clipboard"].(map[string]any); !ok || clip["readPictures"] != false {
		t.Fatalf("legacy rice overwrote the recipient's clipboard settings: %v", got["clipboard"])
	}
	for _, k := range []string{"batteryAlerts", "audio"} {
		if _, ok := got[k]; ok {
			t.Fatalf("legacy rice injected %s the recipient never had: %v", k, got[k])
		}
	}
	if got["barStyle"] != "noctalia" {
		t.Fatalf("apply lost barStyle: %v", got["barStyle"])
	}
	if gb, ok := got["gamebar"].(map[string]any); !ok || gb["dim"] != 0.4 {
		t.Fatalf("apply lost gamebar: %v", got["gamebar"])
	}
}

// notifications.screen names the reader's own display: a rice carries the rest
// of the notifications block and never that key.
func TestRiceCaptureOmitsNotificationScreen(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	if err := os.MkdirAll(filepath.Join(dir, "ryoku"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeDesktopStore(t, `{"appearance":{"rounding":10}}`)
	store := `{"notifications":{"notification_position":"Left","show_images":true,"screen":"DP-1"}}`
	if err := os.WriteFile(shellStorePath(), []byte(store), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := captureRice("Placed", nil)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"notification_position": "Left", "show_images": true}
	if got := r.Look["shell"]["notifications"]; !reflect.DeepEqual(got, want) {
		t.Fatalf("captured notifications = %v, want %v", got, want)
	}
	mine := readJSONMap(shellStorePath())["notifications"].(map[string]any)
	if mine["screen"] != "DP-1" {
		t.Fatalf("capture changed the author's own setting: %v", mine)
	}
}

// Applying a rice, including one that carries the key, leaves the reader's
// choice as it was, and so does restoring the baseline afterwards.
func TestRiceApplyKeepsNotificationScreen(t *testing.T) {
	cases := []struct {
		name, mine, look string
		want             map[string]any
	}{
		{
			name: "mine stays over the author's",
			mine: `{"notifications":{"notification_position":"Right","screen":"focused"}}`,
			look: `{"notifications":{"notification_position":"Left","screen":"DP-9"}}`,
			want: map[string]any{"notification_position": "Left", "screen": "focused"},
		},
		{
			name: "mine stays when the rice has none",
			mine: `{"notifications":{"notification_position":"Right","screen":"HDMI-A-1"}}`,
			look: `{"notifications":{"notification_position":"Left"}}`,
			want: map[string]any{"notification_position": "Left", "screen": "HDMI-A-1"},
		},
		{
			name: "the author's is not given to a reader with none",
			mine: `{"notifications":{"notification_position":"Right"}}`,
			look: `{"notifications":{"notification_position":"Left","screen":"DP-9"}}`,
			want: map[string]any{"notification_position": "Left"},
		},
		{
			name: "a rice without notifications touches none of them",
			mine: `{"notifications":{"notification_position":"Right","screen":"DP-1"}}`,
			look: `{"barStyle":"noctalia"}`,
			want: map[string]any{"notification_position": "Right", "screen": "DP-1"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
			t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
			t.Setenv("XDG_RUNTIME_DIR", filepath.Join(home, "run"))
			t.Setenv("RYOKU_SYSTEM_RICES_DIR", t.TempDir())
			if err := os.MkdirAll(filepath.Join(home, ".config", "ryoku"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(shellStorePath(), []byte(c.mine), 0o644); err != nil {
				t.Fatal(err)
			}
			var shell map[string]any
			if err := json.Unmarshal([]byte(c.look), &shell); err != nil {
				t.Fatal(err)
			}
			if err := saveRice(Rice{
				Schema: riceSchema, Slug: "placed", Name: "Placed",
				Color: RiceColor{Mode: "wallpaper"},
				Look:  map[string]map[string]any{"hypr": {}, "launcher": {}, "shell": shell},
			}); err != nil {
				t.Fatal(err)
			}
			origRun, origReload := riceRun, riceReload
			riceRun = func(string, ...string) error { return nil }
			riceReload = func() {}
			t.Cleanup(func() { riceRun, riceReload = origRun, origReload })

			if err := applyRice("placed", nil); err != nil {
				t.Fatal(err)
			}
			if got := readJSONMap(shellStorePath())["notifications"]; !reflect.DeepEqual(got, c.want) {
				t.Fatalf("after apply notifications = %v, want %v", got, c.want)
			}
			if err := restoreRice(".baseline"); err != nil {
				t.Fatal(err)
			}
			before := map[string]any{}
			if err := json.Unmarshal([]byte(c.mine), &before); err != nil {
				t.Fatal(err)
			}
			if got := readJSONMap(shellStorePath())["notifications"]; !reflect.DeepEqual(got, before["notifications"]) {
				t.Fatalf("after restore notifications = %v, want %v", got, before["notifications"])
			}
		})
	}
}

// a rice round-trips through save/load, and listRices skips the reserved backup
// slots so they never appear as browsable rices.
func TestSaveLoadListRice(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("RYOKU_SYSTEM_RICES_DIR", t.TempDir())

	r := Rice{
		Schema: riceSchema, Slug: "demo", Name: "Demo", CreatedWith: "0.6.8",
		Color: RiceColor{Mode: "wallpaper"},
		Look:  map[string]map[string]any{"shell": {"frameBars": map[string]any{"style": "ryoku-frame"}}},
	}
	if err := saveRice(r); err != nil {
		t.Fatal(err)
	}
	got, _, err := loadRice("demo")
	if err != nil {
		t.Fatal(err)
	}
	if got.Look["shell"]["frameBars"].(map[string]any)["style"] != "ryoku-frame" {
		t.Fatalf("round-trip lost look: %v", got.Look)
	}

	if err := os.MkdirAll(filepath.Join(ricesDir(), ".baseline"), 0o755); err != nil {
		t.Fatal(err)
	}
	ls := listRices()
	if len(ls) != 1 || ls[0].Slug != "demo" {
		t.Fatalf("listRices = %v, want [demo] (reserved slot skipped)", ls)
	}
}

func writeRiceManifest(t *testing.T, dir string, r Rice) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "rice.json"), mustJSON(r), 0o644); err != nil {
		t.Fatal(err)
	}
}

// The rice every new account starts on has to fit any screen and stand on its
// own: free positions are pixels of the author's display, and a block for
// another bar style is the author's leftovers.
func TestStartingRiceFitsAnyDesktop(t *testing.T) {
	dir := filepath.Join("..", "..", "assets", "rices", "default")
	r, err := loadRiceFrom(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Look["shell"]["barStyle"]; got != "orpheus" {
		t.Errorf("starting bar = %v, want orpheus", got)
	}
	if theme, _ := r.Look["shell"]["theme"].(map[string]any); r.Color.Mode != "wallpaper" || theme["colours"] != "wallpaper" {
		t.Errorf("starting colours = %q / %v, want the wallpaper's", r.Color.Mode, theme["colours"])
	}
	for _, other := range []string{"inir", "python", "nacre", "kairos", "obi", "iris"} {
		if _, ok := r.Look["shell"][other]; ok {
			t.Errorf("starting rice carries settings for %q", other)
		}
	}
	shown := map[string]string{}
	for key, on := range r.Look["widgets"] {
		name, isFlag := strings.CutSuffix(key, "Enabled")
		if !isFlag || on != true {
			continue
		}
		anchor, _ := r.Look["widgets"][name+"Anchor"].(string)
		if anchor == "" || anchor == "free" {
			t.Errorf("%s has no screen-relative place (anchor %q)", name, anchor)
		}
		if other, taken := shown[anchor]; taken {
			t.Errorf("%s and %s share %s", name, other, anchor)
		}
		shown[anchor] = name
	}
	if len(shown) == 0 {
		t.Error("starting desktop shows no widgets")
	}
	for _, asset := range []string{r.Assets.Wallpaper, r.Assets.FastfetchStyle, "preview.png"} {
		if !isFile(filepath.Join(dir, asset)) {
			t.Errorf("missing asset %q", asset)
		}
	}
}

func TestSystemRicesListWithUserOverride(t *testing.T) {
	config := t.TempDir()
	system := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("RYOKU_SYSTEM_RICES_DIR", system)

	writeRiceManifest(t, filepath.Join(system, "default"), Rice{
		Schema: riceSchema, Slug: "default", Name: "Packaged", Look: map[string]map[string]any{},
	})
	writeRiceManifest(t, filepath.Join(system, "system-only"), Rice{
		Schema: riceSchema, Slug: "system-only", Name: "System only", Look: map[string]map[string]any{},
	})
	writeRiceManifest(t, filepath.Join(ricesDir(), "default"), Rice{
		Schema: riceSchema, Slug: "default", Name: "User", Look: map[string]map[string]any{},
	})

	got := listRices()
	if len(got) != 2 {
		t.Fatalf("listRices returned %d entries: %v", len(got), got)
	}
	if got[0].Slug != "default" || got[0].Name != "User" {
		t.Fatalf("user rice did not override packaged slug: %+v", got[0])
	}
	if got[1].Slug != "system-only" {
		t.Fatalf("packaged-only rice missing: %+v", got)
	}
}

func TestApplyingSystemRiceCopiesItToUserStore(t *testing.T) {
	home := t.TempDir()
	system := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(home, "run"))
	t.Setenv("RYOKU_SYSTEM_RICES_DIR", system)

	r := Rice{
		Schema: riceSchema, Slug: "default", Name: "Default",
		Color: RiceColor{Mode: "wallpaper"},
		Assets: RiceAssets{
			FastfetchStyle: "fastfetch.jsonc",
		},
		Look: map[string]map[string]any{
			"hypr":     {},
			"shell":    {"barStyle": "kairos"},
			"launcher": {},
		},
	}
	systemDir := filepath.Join(system, "default")
	writeRiceManifest(t, systemDir, r)
	if err := os.WriteFile(filepath.Join(systemDir, "fastfetch.jsonc"), []byte(`{"modules":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}

	var calls []string
	origRun, origReload := riceRun, riceReload
	riceRun = func(name string, args ...string) error {
		calls = append(calls, strings.Join(append([]string{name}, args...), " "))
		return nil
	}
	riceReload = func() {}
	t.Cleanup(func() { riceRun, riceReload = origRun, origReload })

	if err := applyRice("default", nil); err != nil {
		t.Fatal(err)
	}
	userDir := filepath.Join(ricesDir(), "default")
	if !isFile(filepath.Join(userDir, "rice.json")) || !isFile(filepath.Join(userDir, "fastfetch.jsonc")) {
		t.Fatalf("packaged rice was not copied into %s", userDir)
	}
	requireCall := slices.Index(calls, "ryostore internal shells-require --install")
	commitCall := slices.Index(calls, "ryoku-shell shells commit")
	if requireCall < 0 || commitCall <= requireCall {
		t.Fatalf("rice shell install/commit order is wrong: %v", calls)
	}
	for _, call := range calls {
		if strings.Contains(call, "wallpaper set") {
			t.Fatalf("wallpaper-free packaged rice changed the wallpaper: %v", calls)
		}
	}
}

func TestRiceInputLayerPreservesInstallerKeyboard(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(home, "run"))
	t.Setenv("RYOKU_SYSTEM_RICES_DIR", t.TempDir())
	writeDesktopStore(t, `{"input":{"kbLayout":"gb","kbVariant":"intl","kbOptions":"caps:escape","naturalScroll":false}}`)
	r := Rice{
		Schema: riceSchema, Slug: "portable", Name: "Portable",
		Color: RiceColor{Mode: "wallpaper"},
		Look: map[string]map[string]any{
			"hypr": {}, "shell": {}, "launcher": {},
		},
		Layers: map[string]json.RawMessage{
			"input": json.RawMessage(`{"naturalScroll":true,"tapToClick":true}`),
		},
	}
	if err := saveRice(r); err != nil {
		t.Fatal(err)
	}

	origRun, origReload := riceRun, riceReload
	riceRun = func(string, ...string) error { return nil }
	riceReload = func() {}
	t.Cleanup(func() { riceRun, riceReload = origRun, origReload })

	if err := applyRice("portable", []string{"input"}); err != nil {
		t.Fatal(err)
	}
	input := readHyprSections()["input"].(map[string]any)
	if input["kbLayout"] != "gb" || input["kbVariant"] != "intl" || input["kbOptions"] != "caps:escape" {
		t.Fatalf("portable input layer clobbered installer keyboard fields: %v", input)
	}
	if input["naturalScroll"] != true || input["tapToClick"] != true {
		t.Fatalf("portable input settings did not apply: %v", input)
	}
}

// a rice published with the author's keyboard in the input layer (like the old
// Yuk rice) must not switch the recipient's layout: kbLayout, kbVariant,
// kbOptions and numlockByDefault are ignored at apply, for "input" and "all".
func TestRiceInputLayerDropsKeyboardKeys(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(home, "run"))
	t.Setenv("RYOKU_SYSTEM_RICES_DIR", t.TempDir())
	store := `{"input":{"kbLayout":"it","kbOptions":"","numlockByDefault":true,"naturalScroll":false}}`
	writeDesktopStore(t, store)
	r := Rice{
		Schema: riceSchema, Slug: "yuk", Name: "Yuk",
		Color: RiceColor{Mode: "wallpaper"},
		Look: map[string]map[string]any{
			"hypr": {}, "shell": {}, "launcher": {},
		},
		Layers: map[string]json.RawMessage{
			"input": json.RawMessage(`{"kbLayout":"us,br","kbVariant":"intl","kbOptions":"grp:alt_shift_toggle","numlockByDefault":false,"naturalScroll":true}`),
		},
	}
	if err := saveRice(r); err != nil {
		t.Fatal(err)
	}

	origRun, origReload := riceRun, riceReload
	riceRun = func(string, ...string) error { return nil }
	riceReload = func() {}
	t.Cleanup(func() { riceRun, riceReload = origRun, origReload })

	for _, layers := range [][]string{{"input"}, {"all"}} {
		writeDesktopStore(t, store)
		if err := applyRice("yuk", layers); err != nil {
			t.Fatal(err)
		}
		input := readHyprSections()["input"].(map[string]any)
		if input["kbLayout"] != "it" || input["kbOptions"] != "" || input["numlockByDefault"] != true || input["kbVariant"] != nil {
			t.Fatalf("layers %v: rice overwrote the keyboard: %v", layers, input)
		}
		if input["naturalScroll"] != true {
			t.Fatalf("layers %v: pointer settings did not apply: %v", layers, input)
		}
	}
}

// capture holds the keyboard back like the shell's regional keys, and an input
// section left with only keyboard keys captures no layer at all.
func TestRiceCaptureOmitsKeyboardKeys(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(root, "cache"))
	t.Setenv("RYOKU_SYSTEM_RICES_DIR", t.TempDir())
	if err := os.MkdirAll(filepath.Join(root, "config", "ryoku"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeDesktopStore(t, `{"input":{"kbLayout":"it","kbVariant":"intl","kbOptions":"caps:escape","numlockByDefault":true,"naturalScroll":true}}`)
	r, err := captureRice("Keyboard", []string{"input"})
	if err != nil {
		t.Fatal(err)
	}
	var input map[string]any
	if err := json.Unmarshal(r.Layers["input"], &input); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"kbLayout", "kbVariant", "kbOptions", "numlockByDefault"} {
		if _, ok := input[k]; ok {
			t.Fatalf("captured input layer carries %s: %v", k, input)
		}
	}
	if input["naturalScroll"] != true {
		t.Fatalf("captured input layer lost pointer settings: %v", input)
	}

	writeDesktopStore(t, `{"input":{"kbLayout":"it"}}`)
	r2, err := captureRice("Only Keyboard", []string{"input"})
	if err != nil {
		t.Fatal(err)
	}
	if r2.Layers != nil {
		t.Fatalf("keyboard-only input section captured a layer: %v", r2.Layers)
	}
}

func TestRiceWindowSectionsSelectActiveProvider(t *testing.T) {
	r := Rice{Look: map[string]map[string]any{
		"hypr": {
			"appearance": map[string]any{"rounding": float64(8)},
			"cursor":     map[string]any{"size": float64(24)},
		},
		"wm": {
			"first": map[string]any{
				"appearance": map[string]any{"blurEnabled": false},
				"anim":       map[string]any{"preset": "first"},
			},
			"second": map[string]any{
				"appearance": map[string]any{"blurEnabled": true},
				"frame":      "second",
			},
		},
	}}

	first := riceWindowSections(r, "first")
	firstAppearance := first["appearance"].(map[string]any)
	if firstAppearance["rounding"] != float64(8) || firstAppearance["blurEnabled"] != false {
		t.Fatalf("shared and active sections did not merge: %v", first)
	}
	if _, ok := first["frame"]; ok {
		t.Fatalf("inactive provider section leaked: %v", first)
	}

	second := riceWindowSections(r, "second")
	if second["frame"] != "second" {
		t.Fatalf("active provider section missing: %v", second)
	}
	if _, ok := second["anim"]; ok {
		t.Fatalf("other provider animation leaked: %v", second)
	}
	if second["cursor"].(map[string]any)["size"] != float64(24) {
		t.Fatalf("shared section missing for second provider: %v", second)
	}
}

func TestRiceWindowSectionsLegacyManifestIsUnchanged(t *testing.T) {
	shared := map[string]any{
		"appearance": map[string]any{"rounding": float64(8)},
		"anim":       map[string]any{"speed": float64(4)},
	}
	r := Rice{Look: map[string]map[string]any{"hypr": shared}}
	if got := riceWindowSections(r, "anything"); !reflect.DeepEqual(got, shared) {
		t.Fatalf("legacy rice changed: got %v want %v", got, shared)
	}
}

func TestCaptureRiceFallsBackToOptimizedWallpaper(t *testing.T) {
	root := t.TempDir()
	config := filepath.Join(root, "config")
	state := filepath.Join(root, "state")
	cache := filepath.Join(root, "cache")
	t.Setenv("HOME", root)
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("XDG_STATE_HOME", state)
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv("RYOKU_SYSTEM_RICES_DIR", t.TempDir())
	for _, dir := range []string{filepath.Join(config, "ryoku"), state, filepath.Join(cache, "ryogami"), filepath.Join(root, "walls")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	missing := filepath.Join(root, "walls", "saved.png")
	optimized := filepath.Join(root, "walls", "saved.webp")
	if err := os.WriteFile(optimized, []byte("WEBP"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(state, "ryoku-wallpaper"), []byte(missing+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cache, "ryogami", "outputs.json"),
		[]byte(`{"*":{"type":"static","path":"`+missing+`"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(themeStatePath(), []byte(`{"followWallpaper":true}`), 0o644); err != nil {
		t.Fatal(err)
	}

	rice, err := captureRice("Recovered", nil)
	if err != nil {
		t.Fatal(err)
	}
	if rice.Assets.Wallpaper != "wall.webp" {
		t.Fatalf("wallpaper asset = %q, want wall.webp", rice.Assets.Wallpaper)
	}
	dir := filepath.Join(ricesDir(), "recovered")
	if got, err := os.ReadFile(filepath.Join(dir, "wall.webp")); err != nil || string(got) != "WEBP" {
		t.Fatalf("captured wallpaper = %q, %v", got, err)
	}
	if !isFile(filepath.Join(dir, "preview.png")) {
		t.Fatal("optimized wallpaper preview was not captured")
	}
}

// captureRice pulls the whole shell / launcher look (minus the personal /
// regional denylist), the hypr look sections, and the theme master into look,
// routes behavior keys to layers only when opted in, and records the cursor by
// name. personal keys (weatherLocation) never travel; a plain look key does.
func TestRiceCapture(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	if err := os.MkdirAll(filepath.Join(dir, "ryoku"), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(p, body string) {
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeDesktopStore(t, `{"appearance":{"rounding":10},"cursor":{"theme":"Bibata-Modern-Ice","size":24},"input":{"sensitivity":0.2}}`)
	write(shellStorePath(), `{"frameBars":{"style":"ryoku-frame"},"weatherLocation":"Oslo","sidebarWidth":360}`)
	write(launcherStorePath(), `{"heroStrength":0.5,"showWeather":true}`)
	write(themeStatePath(), `{"followWallpaper":true}`)

	r, err := captureRice("My Rice", nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.Slug != "my-rice" {
		t.Fatalf("slug = %q, want my-rice", r.Slug)
	}
	if r.Look["hypr"]["appearance"] == nil {
		t.Fatal("appearance look missing")
	}
	if _, ok := r.Look["hypr"]["input"]; ok {
		t.Fatal("input leaked into look (it is a behavior layer)")
	}
	if frameBars, ok := r.Look["shell"]["frameBars"].(map[string]any); !ok || frameBars["style"] != "ryoku-frame" {
		t.Fatalf("shell frameBars = %v, want ryoku-frame", r.Look["shell"]["frameBars"])
	}
	if _, ok := r.Look["shell"]["weatherLocation"]; ok {
		t.Fatal("personal key weatherLocation captured")
	}
	if _, ok := r.Look["shell"]["sidebarWidth"]; !ok {
		t.Fatal("a plain look key must travel in the whole-store snapshot")
	}
	if r.Assets.Cursor != "Bibata-Modern-Ice" {
		t.Fatalf("cursor = %q", r.Assets.Cursor)
	}
	if r.Color.Mode != "wallpaper" {
		t.Fatalf("colour mode = %q, want wallpaper", r.Color.Mode)
	}
	if r.Layers != nil {
		t.Fatalf("no layers requested but got %v", r.Layers)
	}

	r2, err := captureRice("With Layer", []string{"input"})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := r2.Layers["input"]; !ok {
		t.Fatalf("input layer not captured: %v", r2.Layers)
	}
}

// applyRice overlays the captured look keys onto the live stores (a key the
// rice never carried survives), flips the colour master for a fixed rice and
// writes its palette, and reloads. restoreRice(".baseline") then reverts every
// store to the pristine pre-apply snapshot.
func TestRiceApplyMergesAndRestoreReverts(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	t.Setenv("HOME", dir)
	if err := os.MkdirAll(filepath.Join(dir, "ryoku"), 0o755); err != nil {
		t.Fatal(err)
	}

	var calls []string
	origRun, origReload := riceRun, riceReload
	riceRun = func(name string, args ...string) error { calls = append(calls, name); return nil }
	riceReload = func() { calls = append(calls, "reload") }
	t.Cleanup(func() { riceRun, riceReload = origRun, origReload })

	w := func(p, body string) {
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeDesktopStore(t, `{"appearance":{"rounding":2},"cursor":{"theme":"Bibata-Modern-Ice","size":24}}`)
	w(shellStorePath(), `{"frameBars":{"style":"slate-frame","rails":{"top":{"size":44}}},"weatherLocation":"Oslo","sidebarWidth":360}`)
	w(launcherStorePath(), `{"heroStrength":0.6}`)
	w(themeStatePath(), `{"followWallpaper":true}`)

	if err := os.MkdirAll(filepath.Join(ricesDir(), "cool"), 0o755); err != nil {
		t.Fatal(err)
	}
	w(filepath.Join(ricesDir(), "cool", "palette.json"), `{"background":"#101010","color4":"#ff8800","foreground":"#eeeeee"}`)
	w(ricePath("cool"), `{"schema":1,"slug":"cool","name":"Cool","color":{"mode":"fixed","palette":"palette.json"},"look":{"hypr":{"appearance":{"rounding":18}},"shell":{"frameBars":{"style":"ryoku-frame","rails":{"top":{"size":38}}}},"launcher":{}}}`)
	if err := applyRice("cool", nil); err != nil {
		t.Fatal(err)
	}
	shell := readJSONMap(shellStorePath())
	frameBars := shell["frameBars"].(map[string]any)
	if frameBars["style"] != "ryoku-frame" {
		t.Fatalf("apply did not set frameBars.style: %v", frameBars["style"])
	}
	if shell["sidebarWidth"] != float64(360) {
		t.Fatal("apply clobbered a personal sidebar value")
	}
	ap := readHyprSections()["appearance"].(map[string]any)
	if ap["rounding"].(float64) != 18 {
		t.Fatalf("apply rounding = %v, want 18", ap["rounding"])
	}
	if loadThemeState().FollowWallpaper {
		t.Fatal("a fixed rice must turn off followWallpaper")
	}
	if !isFile(filepath.Join(dir, "cache", "ryoku", "colors.json")) {
		t.Fatal("fixed palette not written to the ryoku cache")
	}
	reloaded := false
	for _, c := range calls {
		if c == "reload" {
			reloaded = true
		}
	}
	if !reloaded {
		t.Fatalf("apply did not reload; calls = %v", calls)
	}

	if err := restoreRice(".baseline"); err != nil {
		t.Fatal(err)
	}
	shell2 := readJSONMap(shellStorePath())
	frameBars2 := shell2["frameBars"].(map[string]any)
	if frameBars2["style"] != "slate-frame" {
		t.Fatalf("restore did not revert frameBars.style: %v", frameBars2["style"])
	}
	if !loadThemeState().FollowWallpaper {
		t.Fatal("restore did not revert followWallpaper")
	}
}

// themeApps travels with a rice: capture records the author's app-theming
// choice, apply sets it on the recipient, and an older rice (no themeApps key)
// leaves the recipient's own setting alone. themeAppsOn defaults to on when the
// key is absent, so existing installs keep their themed apps.
func TestThemeAppsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	t.Setenv("HOME", dir)
	if err := os.MkdirAll(filepath.Join(dir, "ryoku"), 0o755); err != nil {
		t.Fatal(err)
	}
	origRun, origReload := riceRun, riceReload
	riceRun = daemonRun
	riceReload = func() {}
	t.Cleanup(func() { riceRun, riceReload = origRun, origReload })
	w := func(p, body string) {
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if !themeAppsOn(loadThemeState()) {
		t.Fatal("themeApps absent should read as on")
	}

	// capture with the toggle off records the choice on the rice.
	writeDesktopStore(t, `{"appearance":{"rounding":2}}`)
	w(shellStorePath(), `{"frameBars":{"style":"slate-frame"}}`)
	w(launcherStorePath(), `{}`)
	w(themeStatePath(), `{"followWallpaper":true,"themeApps":false}`)
	r, err := captureRice("Bare", nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.Color.ThemeApps == nil || *r.Color.ThemeApps {
		t.Fatalf("capture did not record themeApps=false: %v", r.Color.ThemeApps)
	}

	// a recipient with the toggle on adopts the rice's off.
	w(themeStatePath(), `{"followWallpaper":true,"themeApps":true}`)
	if err := applyRice("bare", nil); err != nil {
		t.Fatal(err)
	}
	if themeAppsOn(loadThemeState()) {
		t.Fatal("apply did not carry themeApps=false onto the recipient")
	}

	// an older rice without the key must not clear the recipient's setting.
	w(themeStatePath(), `{"followWallpaper":true,"themeApps":true}`)
	if err := os.MkdirAll(filepath.Join(ricesDir(), "legacy"), 0o755); err != nil {
		t.Fatal(err)
	}
	w(ricePath("legacy"), `{"schema":1,"slug":"legacy","name":"Legacy","color":{"mode":"wallpaper"},"look":{"hypr":{},"shell":{},"launcher":{}}}`)
	if err := applyRice("legacy", nil); err != nil {
		t.Fatal(err)
	}
	if !themeAppsOn(loadThemeState()) {
		t.Fatal("a rice without themeApps must not clear the recipient's setting")
	}
}

// riceTouches flags which config stores a rice provides and includes the fixed
// palette outputs and bundled assets; exportRice lays the manifest, a per-store
// configs breakout, and a README into a plain folder.
func TestRiceTouchesAndExport(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)

	r := Rice{
		Schema: riceSchema, Slug: "demo", Name: "Demo", Author: "Ryoku Team",
		CreatedWith: "0.6.8",
		Color:       RiceColor{Mode: "fixed", Palette: "palette.json"},
		Assets:      RiceAssets{Wallpaper: "wall.png"},
		Look:        map[string]map[string]any{"hypr": {"rounding": 3.0}, "shell": {"frameBars": map[string]any{"style": "ryoku-frame"}, "python": map[string]any{"general": map[string]any{"location": map[string]any{"city": "Hometown"}}}}},
	}
	rdir := filepath.Join(ricesDir(), "demo")
	if err := os.MkdirAll(rdir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := saveRice(r); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rdir, "palette.json"), []byte(`{"color0":"#000"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rdir, "wall.png"), []byte("img"), 0o644); err != nil {
		t.Fatal(err)
	}

	touches := riceTouches(r, rdir)
	find := func(sub string) *riceTouch {
		for i := range touches {
			if strings.Contains(touches[i].Path, sub) || strings.Contains(touches[i].Label, sub) {
				return &touches[i]
			}
		}
		return nil
	}
	if h := find("desktop.json"); h == nil || !h.Provided {
		t.Fatalf("desktop.json not reported as provided: %+v", h)
	}
	if l := find("launcher.json"); l == nil || l.Provided {
		t.Fatalf("launcher.json should be present but not provided: %+v", l)
	}
	if find("colors.json") == nil {
		t.Fatal("fixed rice should touch the ryoku palette cache")
	}
	if find("Desktop wallpaper") == nil {
		t.Fatal("bundled wallpaper not reported")
	}

	dest := t.TempDir()
	out, err := exportRice("demo", dest)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"rice.json", "palette.json", "wall.png", "README.txt", filepath.Join("configs", "hypr.json"), filepath.Join("configs", "shell.json")} {
		if !isFile(filepath.Join(out, f)) {
			t.Fatalf("export missing %s", f)
		}
		if b, err := os.ReadFile(filepath.Join(out, f)); err != nil || strings.Contains(string(b), "Hometown") {
			t.Fatalf("%s tells where its author lives (%v)", f, err)
		}
	}
}

// captureRice with "all" pulls every non-empty behavior layer (keybinds
// included) while skipping empty sections, and riceTouches then lists them so
// the setup is fully installable and removable.
func TestCaptureAllLayersAndTouches(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	if err := os.MkdirAll(filepath.Join(dir, "ryoku"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeDesktopStore(t, `{"appearance":{"rounding":0},"keybinds":[{"keys":"SUPER + T","action":"exec","value":"kitty"}],"windowRules":[{"class":"Spotify","action":"float"}],"input":[]}`)
	if err := os.WriteFile(themeStatePath(), []byte(`{"followWallpaper":true}`), 0o644); err != nil {
		t.Fatal(err)
	}

	r, err := captureRice("Full", []string{"all"})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := r.Layers["keybinds"]; !ok {
		t.Fatalf("keybinds not captured by full capture: %v", r.Layers)
	}
	if _, ok := r.Layers["windowRules"]; !ok {
		t.Fatalf("windowRules not captured by full capture: %v", r.Layers)
	}
	if _, ok := r.Layers["input"]; ok {
		t.Fatal("empty input layer should be skipped, not captured")
	}

	touches := riceTouches(r, filepath.Join(ricesDir(), r.Slug))
	hasKeybinds := false
	for _, tc := range touches {
		if tc.Label == "Keybinds" {
			hasKeybinds = true
		}
	}
	if !hasKeybinds {
		t.Fatal("touches list should include the captured Keybinds config")
	}
}

// a rice carrying a square shell shape and a keybinds layer installs both (the
// frame, island and chrome go square alongside the windows, and the keybind
// lands), and restore removes them, so every config round-trips end to end.
func TestSquareShellAndKeybindRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	t.Setenv("HOME", dir)
	if err := os.MkdirAll(filepath.Join(dir, "ryoku"), 0o755); err != nil {
		t.Fatal(err)
	}
	origRun, origReload := riceRun, riceReload
	riceRun = func(name string, args ...string) error { return nil }
	riceReload = func() {}
	t.Cleanup(func() { riceRun, riceReload = origRun, origReload })

	w := func(p, body string) {
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeDesktopStore(t, `{"appearance":{"rounding":12},"keybinds":[]}`)
	w(shellStorePath(), `{"frameBars":{"style":"slate-frame"},"frameRadius":9,"roundness":10,"osdRadius":12}`)
	w(launcherStorePath(), `{}`)
	w(themeStatePath(), `{"followWallpaper":true}`)

	if err := os.MkdirAll(filepath.Join(ricesDir(), "sq"), 0o755); err != nil {
		t.Fatal(err)
	}
	w(ricePath("sq"), `{"schema":1,"slug":"sq","name":"Square","color":{"mode":"wallpaper"},"look":{"hypr":{"appearance":{"rounding":0}},"shell":{"frameRadius":0,"roundness":0,"osdRadius":0},"launcher":{}},"layers":{"keybinds":[{"keys":"SUPER + T","action":"exec","value":"kitty"}]}}`)

	if err := applyRice("sq", []string{"keybinds"}); err != nil {
		t.Fatal(err)
	}
	shell := readJSONMap(shellStorePath())
	for _, k := range []string{"frameRadius", "roundness", "osdRadius"} {
		if v, ok := shell[k].(float64); !ok || v != 0 {
			t.Fatalf("square rice did not set shell %s to 0: %v", k, shell[k])
		}
	}
	ap := readHyprSections()["appearance"].(map[string]any)
	if ap["rounding"].(float64) != 0 {
		t.Fatalf("square rice did not set window rounding to 0: %v", ap["rounding"])
	}
	if kb, _ := readHyprSections()["keybinds"].([]any); len(kb) != 1 {
		t.Fatalf("keybinds layer not installed: %v", readHyprSections()["keybinds"])
	}

	if err := restoreRice(".baseline"); err != nil {
		t.Fatal(err)
	}
	shell2 := readJSONMap(shellStorePath())
	if shell2["frameRadius"].(float64) != 9 {
		t.Fatalf("restore did not revert the frame shape: %v", shell2)
	}
	if kb2, _ := readHyprSections()["keybinds"].([]any); len(kb2) != 0 {
		t.Fatalf("restore did not remove the installed keybind: %v", readHyprSections()["keybinds"])
	}
}

// the widened snapshot: widgets/visualizer/decor travel as whole-store look,
// a decor's picture is bundled and its src rewritten to rice://, the brand
// layer bundles its mark, and a live (video) wallpaper is recorded without
// ever being handed to the tile <Image> as a preview.
func TestCaptureNewStoresDecorsAndLiveWall(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("XDG_STATE_HOME", filepath.Join(dir, "state"))
	t.Setenv("HOME", dir)
	t.Setenv("RYOKU_SYSTEM_RICES_DIR", t.TempDir())
	for _, d := range []string{filepath.Join(dir, "ryoku"), filepath.Join(dir, "state"), filepath.Join(dir, "pics")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	w := func(p, body string) {
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	decorPic := filepath.Join(dir, "pics", "cat.png")
	mark := filepath.Join(dir, "pics", "mark.png")
	clip := filepath.Join(dir, "pics", "wave.mp4")
	w(decorPic, "PNG")
	w(mark, "PNG")
	w(clip, "MP4")
	writeDesktopStore(t, `{"appearance":{"rounding":8}}`)
	w(shellStorePath(), `{"frameBars":{"style":"ryoku-frame"}}`)
	w(launcherStorePath(), `{"bgBlur":0.4,"radius":22}`)
	w(themeStatePath(), `{"followWallpaper":true}`)
	w(widgetsStorePath(), `{"clock24h":true,"clockScale":1.2}`)
	w(visualizerStorePath(), `{"bars":116,"style":"bars"}`)
	w(decorStorePath(), `{"input.touchpad":{"shot":6,"zoom":1,"src":"file://`+decorPic+`"},"input.map":{"shot":10,"src":""}}`)
	w(brandStorePath(), `{"name":"Berserk","markText":"力","markImage":"`+mark+`"}`)
	w(filepath.Join(dir, "state", "ryoku-wallpaper"), clip+"\n")

	r, err := captureRice("Wave", []string{"all"})
	if err != nil {
		t.Fatal(err)
	}
	if r.Look["widgets"]["clock24h"] != true {
		t.Fatalf("widgets look missing: %v", r.Look["widgets"])
	}
	if r.Look["visualizer"]["style"] != "bars" {
		t.Fatalf("visualizer look missing: %v", r.Look["visualizer"])
	}
	if r.Look["launcher"]["bgBlur"] != 0.4 {
		t.Fatalf("launcher bgBlur not captured: %v", r.Look["launcher"])
	}
	tp := r.Look["decor"]["input.touchpad"].(map[string]any)
	src, _ := tp["src"].(string)
	if !strings.HasPrefix(src, "rice://decor-") {
		t.Fatalf("decor src not bundled: %q", src)
	}
	if !isFile(filepath.Join(ricesDir(), "wave", strings.TrimPrefix(src, "rice://"))) {
		t.Fatal("bundled decor picture missing from the rice folder")
	}
	raw, ok := r.Layers["brand"]
	if !ok {
		t.Fatalf("brand layer not captured with all: %v", r.Layers)
	}
	if !strings.Contains(string(raw), "rice://brandmark") {
		t.Fatalf("brand mark not bundled: %s", raw)
	}
	if !isFile(filepath.Join(ricesDir(), "wave", "brandmark.png")) {
		t.Fatal("bundled brand mark missing from the rice folder")
	}
	if r.Assets.Wallpaper != "wall.mp4" {
		t.Fatalf("wallpaper asset = %q, want wall.mp4", r.Assets.Wallpaper)
	}
	es := listRiceEntries()
	if len(es) != 1 || !es[0].Live {
		t.Fatalf("live flag not set: %+v", es)
	}
	if strings.HasSuffix(es[0].Preview, ".mp4") {
		t.Fatalf("a video must never be the tile preview: %q", es[0].Preview)
	}

	// preflight mirrors the same coverage before the save.
	pf := preflightData()
	if pf["live"] != true || pf["decors"] != 2 || pf["widgets"] != true {
		t.Fatalf("preflight = %v", pf)
	}
}

// applying a rice with the widened look writes the new stores, lands decor
// and brand pictures under rice-assets (never pointing into the rices dir),
// routes a video wallpaper to the livewalls pool, and .previous snapshots the
// new stores so restore reverts them.
func TestApplyNewStoresBrandAndVideoWall(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(dir, "state"))
	t.Setenv("HOME", dir)
	if err := os.MkdirAll(filepath.Join(dir, "ryoku"), 0o755); err != nil {
		t.Fatal(err)
	}
	var calls []string
	origRun, origReload := riceRun, riceReload
	riceRun = func(name string, args ...string) error {
		calls = append(calls, name+" "+strings.Join(args, " "))
		return nil
	}
	riceReload = func() {}
	t.Cleanup(func() { riceRun, riceReload = origRun, origReload })

	w := func(p, body string) {
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeDesktopStore(t, `{"appearance":{"rounding":2}}`)
	w(shellStorePath(), `{"frameBars":{"style":"slate-frame"}}`)
	w(launcherStorePath(), `{}`)
	w(themeStatePath(), `{"followWallpaper":true}`)
	w(widgetsStorePath(), `{"clock24h":false}`)
	w(visualizerStorePath(), `{"bars":32}`)
	w(decorStorePath(), `{}`)
	w(brandStorePath(), `{"name":"Old"}`)

	rdir := filepath.Join(ricesDir(), "wave")
	if err := os.MkdirAll(rdir, 0o755); err != nil {
		t.Fatal(err)
	}
	w(filepath.Join(rdir, "wall.mp4"), "MP4")
	w(filepath.Join(rdir, "decor-input-touchpad.png"), "PNG")
	w(filepath.Join(rdir, "brandmark.png"), "PNG")
	w(ricePath("wave"), `{"schema":1,"slug":"wave","name":"Wave",
	  "color":{"mode":"wallpaper"},
	  "assets":{"wallpaper":"wall.mp4"},
	  "look":{"hypr":{"appearance":{"rounding":18}},"shell":{"frameBars":{"style":"ryoku-frame"}},"launcher":{},
	          "widgets":{"clock24h":true},"visualizer":{"bars":116},
	          "decor":{"input.touchpad":{"shot":6,"src":"rice://decor-input-touchpad.png"}}},
	  "layers":{"brand":{"name":"Berserk","markImage":"rice://brandmark.png"}}}`)

	if err := applyRice("wave", []string{"brand"}); err != nil {
		t.Fatal(err)
	}
	if readJSONMap(widgetsStorePath())["clock24h"] != true {
		t.Fatal("widgets look not applied")
	}
	if readJSONMap(visualizerStorePath())["bars"].(float64) != 116 {
		t.Fatal("visualizer look not applied")
	}
	dec := readJSONMap(decorStorePath())["input.touchpad"].(map[string]any)
	src, _ := dec["src"].(string)
	if !strings.HasPrefix(src, "file://"+filepath.Join(dir, "ryoku", "rice-assets", "wave")) {
		t.Fatalf("decor src not rehydrated under rice-assets: %q", src)
	}
	if !isFile(strings.TrimPrefix(src, "file://")) {
		t.Fatal("rehydrated decor picture missing on disk")
	}
	br := readJSONMap(brandStorePath())
	if br["name"] != "Berserk" {
		t.Fatalf("brand layer not applied: %v", br)
	}
	mi, _ := br["markImage"].(string)
	if !strings.HasPrefix(mi, filepath.Join(dir, "ryoku", "rice-assets", "wave")) || !isFile(mi) {
		t.Fatalf("brand mark not rehydrated: %q", mi)
	}
	wantWall := filepath.Join(dir, "Pictures", "livewalls", "wave.mp4")
	found := false
	for _, c := range calls {
		if c == "ryogami wallpaper set --screen * "+wantWall {
			found = true
		}
	}
	if !found || !isFile(wantWall) {
		t.Fatalf("video wall not routed to livewalls; calls=%v", calls)
	}
	if !isFile(filepath.Join(ricesDir(), ".previous", "widgets.json")) {
		t.Fatal(".previous snapshot missing widgets.json")
	}

	// the byte-for-byte restore brings the new stores back too.
	if err := restoreRice(".previous"); err != nil {
		t.Fatal(err)
	}
	if readJSONMap(widgetsStorePath())["clock24h"] != false {
		t.Fatal("restore did not revert widgets.json")
	}
	if readJSONMap(brandStorePath())["name"] != "Old" {
		t.Fatal("restore did not revert brand.json")
	}
}

// setRiceWallpaper accepts a video, swaps out the previous asset file, and an
// import lands an exported folder as a fresh, de-duped local rice without its
// reading matter (configs/, README).
func TestSetWallVideoAndImport(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("XDG_STATE_HOME", filepath.Join(dir, "state"))
	t.Setenv("HOME", dir)
	if err := os.MkdirAll(filepath.Join(dir, "ryoku"), 0o755); err != nil {
		t.Fatal(err)
	}
	w := func(p, body string) {
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(ricesDir(), "demo"), 0o755); err != nil {
		t.Fatal(err)
	}
	w(ricePath("demo"), `{"schema":1,"slug":"demo","name":"Demo","color":{"mode":"wallpaper"},"assets":{"wallpaper":"wall.png"},"look":{}}`)
	w(filepath.Join(ricesDir(), "demo", "wall.png"), "PNG")
	clip := filepath.Join(dir, "clip.mp4")
	w(clip, "MP4")
	if err := setRiceWallpaper("demo", clip); err != nil {
		t.Fatal(err)
	}
	r, _, err := loadRice("demo")
	if err != nil {
		t.Fatal(err)
	}
	if r.Assets.Wallpaper != "wall.mp4" {
		t.Fatalf("wallpaper = %q, want wall.mp4", r.Assets.Wallpaper)
	}
	if isFile(filepath.Join(ricesDir(), "demo", "wall.png")) {
		t.Fatal("stale wall.png left behind after a video setwall")
	}

	// an exported folder: manifest + assets + reading matter.
	exp := filepath.Join(dir, "shared")
	if err := os.MkdirAll(filepath.Join(exp, "configs"), 0o755); err != nil {
		t.Fatal(err)
	}
	w(filepath.Join(exp, "rice.json"), `{"schema":1,"slug":"demo","name":"Demo","color":{"mode":"wallpaper"},"look":{"shell":{"frameBars":{"style":"ryoku-frame"}}}}`)
	w(filepath.Join(exp, "wall.png"), "PNG")
	w(filepath.Join(exp, "README.txt"), "hi")
	w(filepath.Join(exp, "configs", "shell.json"), `{}`)

	nr, err := importRice(exp)
	if err != nil {
		t.Fatal(err)
	}
	if nr.Slug != "demo-2" {
		t.Fatalf("import slug = %q, want demo-2 (de-duped)", nr.Slug)
	}
	idir := filepath.Join(ricesDir(), "demo-2")
	if !isFile(filepath.Join(idir, "wall.png")) {
		t.Fatal("import dropped the wallpaper asset")
	}
	if isFile(filepath.Join(idir, "README.txt")) || isFile(filepath.Join(idir, "configs", "shell.json")) {
		t.Fatal("import copied the export's reading matter")
	}
	if _, _, err := loadRice("demo-2"); err != nil {
		t.Fatalf("imported rice does not load: %v", err)
	}
}

func TestRunRiceRejectsStoreCommands(t *testing.T) {
	for _, command := range []string{"catalog", "install"} {
		err := runRice([]string{command})
		if err == nil || !strings.Contains(err.Error(), "unknown rice subcommand") {
			t.Fatalf("runRice(%q) = %v, want unknown rice subcommand", command, err)
		}
	}
}

// The widened snapshot carries the whole desktop identity: the theme master
// (named scheme, GTK choice), the wallpaper daemon's palette video frame, the
// fastfetch readout with its emblem, and the lock skin. capture bundles each and
// apply lands them all on a recipient whose own machine tuning is left alone.
func TestCaptureAppliesThemeFastfetchAndLock(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "data"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(dir, "state"))
	t.Setenv("HOME", dir)
	origRun, origReload := riceRun, riceReload
	riceRun = daemonRun
	riceReload = func() {}
	t.Cleanup(func() { riceRun, riceReload = origRun, origReload })

	w := func(p, body string) {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// a lock skin the author has installed (a folder with Main.qml); the rice
	// travels its slug, not the files.
	slug := "clockwork/orbital"
	w(filepath.Join(qylockThemesDir(), slug, "Main.qml"), "import QtQuick")
	w(qylockThemePref(), slug+"\n")

	writeDesktopStore(t, `{"appearance":{"rounding":6},"dwindle":{"mfact":0.6}}`)
	w(shellStorePath(), `{"barStyle":"kairos"}`)
	w(launcherStorePath(), `{}`)
	w(themeStatePath(), `{"followWallpaper":false,"scheme":"mono","gtkTheme":"adwaita","themeApps":true}`)
	w(ryogamiStorePath(), `{"matugen":{"videoFrame":4},"resource_tier":"high"}`)
	emblem := filepath.Join(dir, "logo.png")
	w(emblem, "PNG")
	w(fastfetchConfigPath(), `{"logo":{"type":"kitty-direct","source":"`+emblem+`"},"display":{"key":{"width":9}}}`)
	w(filepath.Join(dir, "cache", "ryoku", "colors.json"), `{"background":"#101010"}`)

	r, err := captureRice("Identity", []string{"all"})
	if err != nil {
		t.Fatal(err)
	}
	if r.Look["theme"]["scheme"] != "mono" || r.Look["theme"]["gtkTheme"] != "adwaita" {
		t.Fatalf("theme master not captured: %v", r.Look["theme"])
	}
	if mat, ok := r.Look["ryogami"]["matugen"].(map[string]any); !ok || mat["videoFrame"] != 4.0 {
		t.Fatalf("ryogami palette frame not captured: %v", r.Look["ryogami"])
	}
	if _, ok := r.Look["ryogami"]["resource_tier"]; ok {
		t.Fatal("machine tuning (resource_tier) must not travel")
	}
	rdir := filepath.Join(ricesDir(), r.Slug)
	if r.Assets.FastfetchStyle != "fastfetch.jsonc" || !isFile(filepath.Join(rdir, "fastfetch.jsonc")) {
		t.Fatalf("fastfetch style not bundled: %q", r.Assets.FastfetchStyle)
	}
	if r.Assets.Fastfetch == "" || !isFile(filepath.Join(rdir, r.Assets.Fastfetch)) {
		t.Fatalf("fastfetch emblem not bundled: %q", r.Assets.Fastfetch)
	}
	if r.Assets.Lock != slug {
		t.Fatalf("lock slug = %q, want %q", r.Assets.Lock, slug)
	}

	// a recipient with different everything adopts the rice's identity.
	w(themeStatePath(), `{"followWallpaper":true,"scheme":"light","gtkTheme":"adw"}`)
	w(ryogamiStorePath(), `{"matugen":{"videoFrame":1},"resource_tier":"low"}`)
	w(fastfetchConfigPath(), `{"logo":{"type":"builtin"}}`)
	w(qylockThemePref(), "other/skin\n")

	if err := applyRice(r.Slug, nil); err != nil {
		t.Fatal(err)
	}
	st := loadThemeState()
	if st.Scheme != "mono" || gtkThemeChoice(st) != "adwaita" {
		t.Fatalf("apply did not carry the theme master: %+v", st)
	}
	if readJSONMap(ryogamiStorePath())["matugen"].(map[string]any)["videoFrame"] != 4.0 {
		t.Fatal("apply did not carry the palette frame")
	}
	if readJSONMap(ryogamiStorePath())["resource_tier"] != "low" {
		t.Fatal("apply must not overwrite machine tuning")
	}
	if ff, _ := loadFastfetch(); ff.Logo.Kind != "image" {
		t.Fatalf("apply did not restore the fastfetch emblem: %+v", ff.Logo)
	}
	if readLockPref(qylockThemePref()) != slug {
		t.Fatalf("apply did not set the lock skin: %q", readLockPref(qylockThemePref()))
	}
}

// A rice with the brand layer bundles the custom reload-cover asset the same
// way it bundles the mark: the file is copied into the rice folder and the
// path rewritten to rice://, so the cover travels instead of pointing at a
// file that exists only on the author's disk.
func TestCaptureBundlesReloadCover(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("XDG_STATE_HOME", filepath.Join(dir, "state"))
	t.Setenv("HOME", dir)
	if err := os.MkdirAll(filepath.Join(dir, "ryoku"), 0o755); err != nil {
		t.Fatal(err)
	}
	cover := filepath.Join(dir, "cover.gif")
	if err := os.WriteFile(cover, []byte("GIF89a"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(brandStorePath(), []byte(`{"name":"Berserk","reloadCover":{"path":"`+cover+`","name":"cover.gif","kind":"animated","bytes":6,"enabled":true}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	r, err := captureRice("Cov", []string{"brand"})
	if err != nil {
		t.Fatal(err)
	}
	raw, ok := r.Layers["brand"]
	if !ok {
		t.Fatalf("brand layer not captured: %v", r.Layers)
	}
	var bm map[string]any
	if err := json.Unmarshal(raw, &bm); err != nil {
		t.Fatal(err)
	}
	rc, _ := bm["reloadCover"].(map[string]any)
	if rc == nil {
		t.Fatalf("reloadCover not in captured brand layer: %s", raw)
	}
	if rc["path"] != "rice://reloadcover.gif" {
		t.Fatalf("reloadCover path not bundled to rice://: %v", rc["path"])
	}
	if rc["kind"] != "animated" || rc["enabled"] != true {
		t.Fatalf("reloadCover metadata not preserved: %v", rc)
	}
	if !isFile(filepath.Join(ricesDir(), "cov", "reloadcover.gif")) {
		t.Fatal("bundled reload cover missing from the rice folder")
	}
}

// Applying a rice lands the bundled reload cover under rice-assets and rewrites
// the path to that absolute location (so the renderer's "file://"+path resolves
// on this box); a rice:// asset that is missing, or a foreign absolute path
// that does not resolve here, drops the block so the reload falls back to the
// default cover cleanly instead of a broken one.
func TestRehydrateReloadCoverAsset(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	if err := os.MkdirAll(filepath.Join(dir, "ryoku"), 0o755); err != nil {
		t.Fatal(err)
	}
	riceDir := filepath.Join(dir, "rice")
	if err := os.MkdirAll(riceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(riceDir, "reloadcover.gif"), []byte("GIF89a"), 0o644); err != nil {
		t.Fatal(err)
	}
	present := filepath.Join(dir, "present.gif")
	if err := os.WriteFile(present, []byte("GIF89a"), 0o644); err != nil {
		t.Fatal(err)
	}

	// rice:// reference: copied under rice-assets, path rewritten to it.
	bm := map[string]any{"reloadCover": map[string]any{"path": "rice://reloadcover.gif", "kind": "animated"}}
	rehydrateBrandAssets(riceDir, "cov", bm)
	rc, _ := bm["reloadCover"].(map[string]any)
	if rc == nil {
		t.Fatalf("reloadCover dropped for a valid rice:// asset: %v", bm)
	}
	got, _ := rc["path"].(string)
	wantPrefix := filepath.Join(dir, "ryoku", "rice-assets", "cov")
	if !strings.HasPrefix(got, wantPrefix) || !isFile(got) {
		t.Fatalf("reloadCover not rehydrated under rice-assets: %q", got)
	}

	// rice:// reference whose file is not in the rice folder: dropped.
	bm = map[string]any{"reloadCover": map[string]any{"path": "rice://missing.gif", "kind": "animated"}}
	rehydrateBrandAssets(riceDir, "cov", bm)
	if _, ok := bm["reloadCover"]; ok {
		t.Fatalf("missing rice:// cover not dropped: %v", bm)
	}

	// foreign absolute path that does not resolve on this box: dropped.
	bm = map[string]any{"reloadCover": map[string]any{"path": "/home/someone-else/.local/share/ryoku/reload-cover/x.gif", "kind": "animated"}}
	rehydrateBrandAssets(riceDir, "cov", bm)
	if _, ok := bm["reloadCover"]; ok {
		t.Fatalf("dangling absolute cover not dropped: %v", bm)
	}

	// an absolute path that does resolve here (e.g. a same-box re-apply) is kept.
	bm = map[string]any{"reloadCover": map[string]any{"path": present, "kind": "animated"}}
	rehydrateBrandAssets(riceDir, "cov", bm)
	rc, _ = bm["reloadCover"].(map[string]any)
	if rc == nil || rc["path"] != present {
		t.Fatalf("resolvable absolute cover not kept: %v", bm)
	}
}

// A rice is the whole visual desktop: the plugin roster (per-widget settings
// and placements), the widget stage, the palette engine, and the Profile
// plate's decor all travel, and the picker's look sections arrive as a
// allowlist that holds back the author's hardware (gpuDevice, per-monitor
// clip state) and accounts.
func TestRiceCaptureCarriesEveryVisualStore(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	if err := os.MkdirAll(filepath.Join(dir, "ryoku"), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(p, body string) {
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeDesktopStore(t, `{"appearance":{"rounding":2}}`)
	write(shellStorePath(), `{}`)
	write(launcherStorePath(), `{}`)
	write(themeStatePath(), `{"followWallpaper":true}`)
	write(pluginsStorePath(), `{"demo-calc":{"enabled":true,"host":"desktopWidget","placement":{"desktopWidget":{"x":120,"y":80}},"settings":{"digits":6}}}`)
	write(stageStorePath(), `{"edge":0.15,"quality":"fine"}`)
	write(matugenStorePath(), `{"schemeType":"scheme-vibrant","themeRyokuApps":true}`)
	write(ryogamiStorePath(), `{"transition":{"shader":"morph"},"performance":{"gpuDevice":"uuid:deadbeef"},"monitor":"eDP-1","integrations":[{"name":"wallhaven"}]}`)

	r, err := captureRice("Whole", nil)
	if err != nil {
		t.Fatal(err)
	}
	plugins := r.Look["plugins"]
	calc, _ := plugins["demo-calc"].(map[string]any)
	if calc == nil {
		t.Fatalf("plugin roster not captured: %v", plugins)
	}
	if s, _ := calc["settings"].(map[string]any); s["digits"] != float64(6) {
		t.Fatalf("per-widget plugin settings lost: %v", calc["settings"])
	}
	if r.Look["stage"]["quality"] != "fine" {
		t.Fatalf("stage look not captured: %v", r.Look["stage"])
	}
	if r.Look["matugen"]["schemeType"] != "scheme-vibrant" {
		t.Fatalf("palette engine not captured: %v", r.Look["matugen"])
	}
	ryog := r.Look["ryogami"]
	if ryog["transition"] == nil {
		t.Fatalf("picker transition not captured: %v", ryog)
	}
	if _, ok := ryog["performance"]; ok {
		t.Fatal("the author's gpuDevice must not travel")
	}
	if _, ok := ryog["monitor"]; ok {
		t.Fatal("the author's per-monitor clip state must not travel")
	}
	if _, ok := ryog["integrations"]; ok {
		t.Fatal("external accounts must not travel")
	}
}

// The profile plate's custom hero travels as a bundled asset and lands on the
// recipient's profile store; the shipped-art case needs no bundle because the
// name resolves against ~/Pictures/ryodecors on every box.
func TestRiceProfileHeroRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	origRun, origReload := riceRun, riceReload
	riceRun = func(string, ...string) error { return nil }
	riceReload = func() {}
	t.Cleanup(func() { riceRun, riceReload = origRun, origReload })

	if err := os.MkdirAll(profileHeroDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(profileHeroDir(), "myface.png"), []byte("img"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeDesktopStore(t, `{"appearance":{"rounding":2}}`)
	if err := os.WriteFile(profileConfigPath(), []byte(`{"hero":{"kind":"custom","source":"myface.png","zoom":1.4}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := captureRice("Face", nil)
	if err != nil {
		t.Fatal(err)
	}
	hero, _ := r.Look["profile"]["hero"].(map[string]any)
	if hero["source"] != "profilehero.png" {
		t.Fatalf("custom hero not rebundled as an asset: %v", hero)
	}
	if !isFile(filepath.Join(ricesDir(), "face", "profilehero.png")) {
		t.Fatal("hero image not bundled into the rice")
	}

	// a recipient applies it: the image lands in their profile store and the
	// manifest points at the copy.
	if err := os.Remove(profileConfigPath()); err != nil {
		t.Fatal(err)
	}
	if err := applyRice("face", nil); err != nil {
		t.Fatal(err)
	}
	got := readJSONMap(profileConfigPath())
	gh, _ := got["hero"].(map[string]any)
	if gh["kind"] != "custom" || gh["source"] != "rice-face.png" {
		t.Fatalf("apply did not land the hero: %v", gh)
	}
	if !isFile(filepath.Join(profileHeroDir(), "rice-face.png")) {
		t.Fatal("applied hero image missing from the profile store")
	}
}

// The folder field is free text: a leading ~ is the home, a bare name sits
// under it, and a folder that does not exist yet is created. Refusing all
// three was the top export failure people reported.
func TestExpandUserDest(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	cases := []struct{ in, want string }{
		{"~/rice-out", filepath.Join(home, "rice-out")},
		{"~", filepath.Join(home, "Rices")},
		{"", filepath.Join(home, "Rices")},
		{"rice-out", filepath.Join(home, "rice-out")},
		{"/abs/path", "/abs/path"},
		{"file://" + filepath.Join(home, "x"), filepath.Join(home, "x")},
	}
	for _, c := range cases {
		if got := expandUserDest(c.in); got != c.want {
			t.Errorf("expandUserDest(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// exportRice creates a destination that does not exist yet and accepts the ~
// form, so typing "~/rice-share" into the folder field works.
func TestRiceExportCreatesMissingDest(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	r := Rice{Schema: riceSchema, Slug: "demo", Name: "Demo",
		Look: map[string]map[string]any{"shell": {"frameBars": map[string]any{"style": "ryoku-frame"}}}}
	if err := saveRice(r); err != nil {
		t.Fatal(err)
	}
	out, err := exportRice("demo", "~/rice-share")
	if err != nil {
		t.Fatalf("export to a missing ~ folder: %v", err)
	}
	if want := filepath.Join(dir, "rice-share", "demo"); out != want {
		t.Fatalf("exported to %q, want %q", out, want)
	}
	if !isFile(filepath.Join(out, "rice.json")) {
		t.Fatal("manifest missing from the export")
	}
}

// A desktop that forked its output shows the fork, not the shared values an
// unforked output follows. The capture carries what that desktop showed, so
// the rice lands the same on an output with another name.
func TestRiceCaptureCarriesTheDesktopAsShown(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("XDG_STATE_HOME", filepath.Join(dir, "state"))
	t.Setenv("HOME", dir)
	t.Setenv("RYOKU_SYSTEM_RICES_DIR", t.TempDir())
	if err := os.MkdirAll(filepath.Join(dir, "ryoku"), 0o755); err != nil {
		t.Fatal(err)
	}
	store := `{"clockEnabled":true,"clockX":10,"weatherEnabled":false,"weatherX":5,
	  "monitors":{"eDP-1":{"clockEnabled":false,"weatherEnabled":true,"weatherX":900}}}`
	if err := os.WriteFile(widgetsStorePath(), []byte(store), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := captureRice("Desk", nil)
	if err != nil {
		t.Fatal(err)
	}
	w := r.Look["widgets"]
	if w["clockEnabled"] != false || w["weatherEnabled"] != true || w["weatherX"] != 900.0 {
		t.Fatalf("captured shared values do not show eDP-1's desktop: %v", w)
	}
	if monitors, _ := w["monitors"].(map[string]any); monitors["eDP-1"] == nil {
		t.Fatalf("captured forks lost: %v", w["monitors"])
	}
}

func TestWidgetPrimaryOutputPrefersTheFocusedFork(t *testing.T) {
	focused := func(name string) func() string { return func() string { return name } }
	both := map[string]any{"monitors": map[string]any{"HDMI-A-1": map[string]any{}, "eDP-1": map[string]any{}}}
	if got := widgetPrimaryOutput(both, focused("eDP-1")); got != "eDP-1" {
		t.Fatalf("focused fork not chosen: %q", got)
	}
	if got := widgetPrimaryOutput(both, focused("DP-2")); got != "HDMI-A-1" {
		t.Fatalf("unforked focus did not fall back to the first fork by name: %q", got)
	}
	one := map[string]any{"monitors": map[string]any{"eDP-1": map[string]any{}}}
	if got := widgetPrimaryOutput(one, focused("HDMI-A-1")); got != "eDP-1" {
		t.Fatalf("the only fork was not chosen: %q", got)
	}
}

// Applying a rice leaves exactly its widgets on the desktop: a widget it does
// not switch on goes off, the recipient's forks give way to the rice's, plugin
// widgets it does not carry switch off, and a rice without widgets clears the
// desktop.
func TestRiceApplyLeavesExactlyItsWidgets(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(dir, "state"))
	t.Setenv("HOME", dir)
	if err := os.MkdirAll(filepath.Join(dir, "ryoku"), 0o755); err != nil {
		t.Fatal(err)
	}
	origRun, origReload := riceRun, riceReload
	riceRun = func(string, ...string) error { return nil }
	riceReload = func() {}
	t.Cleanup(func() { riceRun, riceReload = origRun, origReload })
	w := func(p, body string) {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	w(widgetsStorePath(), `{"clockEnabled":true,"calendarEnabled":true,"monitors":{"eDP-1":{"shapeEnabled":true}}}`)
	w(pluginsStorePath(), `{"demo-sticker":{"enabled":true,"host":"desktopWidget","settings":{"size":200}}}`)
	w(ricePath("desk"), `{"schema":1,"slug":"desk","name":"Desk","look":{
	  "widgets":{"weatherEnabled":true,"weatherX":900},
	  "plugins":{"demo-calc":{"enabled":true,"host":"desktopWidget"}}}}`)
	if err := applyRice("desk", nil); err != nil {
		t.Fatal(err)
	}
	got := readJSONMap(widgetsStorePath())
	if got["weatherEnabled"] != true || got["clockEnabled"] != false || got["calendarEnabled"] != false {
		t.Fatalf("desktop widgets after apply: %v", got)
	}
	if monitors, _ := got["monitors"].(map[string]any); len(monitors) != 0 {
		t.Fatalf("the recipient's forks survived the apply: %v", monitors)
	}
	plugins := readJSONMap(pluginsStorePath())
	if sticker, _ := plugins["demo-sticker"].(map[string]any); sticker["enabled"] != false {
		t.Fatalf("a plugin widget the rice lacks stayed on: %v", sticker)
	}
	if calc, _ := plugins["demo-calc"].(map[string]any); calc["enabled"] != true {
		t.Fatalf("the rice's plugin widget did not land: %v", calc)
	}

	w(ricePath("bare"), `{"schema":1,"slug":"bare","name":"Bare","look":{}}`)
	if err := applyRice("bare", nil); err != nil {
		t.Fatal(err)
	}
	if readJSONMap(widgetsStorePath())["weatherEnabled"] != false {
		t.Fatal("a rice without widgets left a widget on the desktop")
	}
}

// A fix to a shipped rice used to stop at boxes that had applied it once: the
// copy in the user's library won forever. Applying now refreshes a copy that
// is still byte-for-byte a packaged version, recorded or legacy, and leaves a
// rice the user saved over, or wrote, alone.
func TestApplyRefreshesOnlyUntouchedPackagedCopies(t *testing.T) {
	dir := t.TempDir()
	system := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("RYOKU_SYSTEM_RICES_DIR", system)
	sum := func(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }
	write := func(p, body string) {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	manifest := func(slug, rev string) string {
		return `{"schema":1,"slug":"` + slug + `","name":"` + rev + `","look":{}}`
	}
	legacy := manifest("old", "shipped-before-records")
	legacyPackagedRices[sum(legacy)] = true
	t.Cleanup(func() { delete(legacyPackagedRices, sum(legacy)) })

	for _, c := range []struct {
		slug, user, record string
		refreshed          bool
	}{
		{"recorded", manifest("recorded", "v1"), sum(manifest("recorded", "v1")), true},
		{"edited", manifest("edited", "mine"), sum(manifest("edited", "v1")), false},
		{"old", legacy, "", true},
		{"own", manifest("own", "mine"), "", false},
	} {
		write(filepath.Join(system, c.slug, "rice.json"), manifest(c.slug, "v2"))
		write(filepath.Join(system, c.slug, "fastfetch.jsonc"), "v2 readout")
		write(ricePath(c.slug), c.user)
		if c.record != "" {
			write(filepath.Join(ricesDir(), c.slug, packagedRiceRecord), c.record+"\n")
		}
		if err := ensureUserRice(c.slug); err != nil {
			t.Fatalf("%s: %v", c.slug, err)
		}
		got, _ := os.ReadFile(ricePath(c.slug))
		if refreshed := string(got) == manifest(c.slug, "v2"); refreshed != c.refreshed {
			t.Fatalf("%s: refreshed=%v, want %v (manifest %s)", c.slug, refreshed, c.refreshed, got)
		}
		if !c.refreshed {
			continue
		}
		readout, _ := os.ReadFile(filepath.Join(ricesDir(), c.slug, "fastfetch.jsonc"))
		record, _ := os.ReadFile(filepath.Join(ricesDir(), c.slug, packagedRiceRecord))
		if string(readout) != "v2 readout" || strings.TrimSpace(string(record)) != sum(manifest(c.slug, "v2")) {
			t.Fatalf("%s: refreshed copy has readout %q and record %q", c.slug, readout, record)
		}
	}
}

// treeBytes reads every file under root, so a test can prove a failed write changed none
func treeBytes(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		files[rel] = string(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// the wallpaper daemon down at the matugen step fails the apply after the shell and
// launcher layers landed; it must roll back, so the Retry keeps the original as .previous
func TestFailedRiceApplyRollsBackAndUndoKeepsTheOriginal(t *testing.T) {
	dir := matugenHome(t)
	t.Setenv("XDG_STATE_HOME", filepath.Join(dir, "state"))
	t.Setenv("RYOKU_SYSTEM_RICES_DIR", t.TempDir())
	daemonDown := true
	origRun, origReload := riceRun, riceReload
	riceRun = func(name string, args ...string) error {
		if name == "ryogami" && daemonDown {
			return fmt.Errorf("ryogami: the daemon is not running")
		}
		return nil
	}
	riceReload = func() {}
	t.Cleanup(func() { riceRun, riceReload = origRun, origReload })

	writeDesktopStore(t, `{"appearance":{"rounding":2}}`)
	writeTestFile(t, shellStorePath(), string(mustJSON(map[string]any{"roundness": 3})))
	writeTestFile(t, launcherStorePath(), string(mustJSON(map[string]any{"radius": 3})))
	writeTestFile(t, themeStatePath(), string(mustJSON(map[string]any{"followWallpaper": true})))
	writeTestFile(t, matugenStorePath(), string(mustJSON(map[string]any{"contrast": 0.4})))
	// the daemon's theme.json lock exists on any box that has run it
	writeTestFile(t, themeStatePath()+".lock", "")
	for _, slot := range []string{".previous", "setup"} {
		if err := os.MkdirAll(filepath.Join(ricesDir(), slot), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// an earlier apply's undo point must outlive a failed apply untouched
	writeTestFile(t, filepath.Join(ricesDir(), ".previous", "launcher.json"), `{"radius":1}`)
	writeTestFile(t, ricePath("setup"), `{"schema":1,"slug":"setup","name":"Setup","color":{"mode":"wallpaper"},
	  "look":{"hypr":{},"shell":{"roundness":12},"launcher":{"radius":16},"visualizer":{"bars":40},
	          "matugen":{"contrast":0.9}}}`)
	before := treeBytes(t, dir)

	if err := applyRice("setup", nil); err == nil || !strings.Contains(err.Error(), "matugen") {
		t.Fatalf("apply with the daemon down = %v, want the matugen step's error", err)
	}
	after := treeBytes(t, dir)
	for path, body := range before {
		if after[path] != body {
			t.Errorf("the failed apply changed %s: %q, was %q", path, after[path], body)
		}
	}
	for path := range after {
		if _, ok := before[path]; !ok {
			t.Errorf("the failed apply left %s behind", path)
		}
	}

	daemonDown = false
	if err := applyRice("setup", nil); err != nil {
		t.Fatal(err)
	}
	if got := readJSONMap(launcherStorePath())["radius"]; got != float64(16) {
		t.Fatalf("the retry did not land: launcher radius %v", got)
	}
	if err := restoreRice(".previous"); err != nil {
		t.Fatal(err)
	}
	undone := treeBytes(t, dir)
	for path, body := range before {
		if !strings.HasPrefix(path, filepath.Join("ryoku", "rices")) && undone[path] != body {
			t.Errorf("undo left %s as %q, the original was %q", path, undone[path], body)
		}
	}
	if isFile(visualizerStorePath()) {
		t.Error("undo kept the visualizer store the apply created")
	}
}

// A capture whose manifest cannot be written (a full disk, here a file-size
// limit the bare first draft fits under) lists no half-made rice and leaves an
// earlier rice of the same name exactly as it was.
func TestFailedRiceCaptureLeavesNoRice(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(root, "cache"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))
	t.Setenv("RYOKU_SYSTEM_RICES_DIR", filepath.Join(root, "system-rices"))
	if err := os.MkdirAll(ryokuConfigDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(themeStatePath(), []byte(`{"followWallpaper":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	// the lock slug is recorded only in the finished manifest, so it alone makes
	// that manifest larger than the bare draft
	if err := os.MkdirAll(filepath.Dir(qylockThemePref()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(qylockThemePref(), []byte(strings.Repeat("s", 400)), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := captureRice("Probe A", nil); err != nil {
		t.Fatal(err)
	}
	earlier, err := os.ReadFile(ricePath("probe-a"))
	if err != nil {
		t.Fatal(err)
	}

	dir := ricesDir()
	aside := dir + ".aside"
	if err := os.Rename(dir, aside); err != nil {
		t.Fatal(err)
	}
	restored := false
	t.Cleanup(func() {
		if restored {
			return
		}
		_ = os.Remove(dir)
		_ = os.Rename(aside, dir)
	})
	if err := os.WriteFile(dir, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	_, errNew := captureRice("Probe B", nil)
	_, errAgain := captureRice("Probe A", nil)
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(aside, dir); err != nil {
		t.Fatal(err)
	}
	restored = true

	if errNew == nil || errAgain == nil {
		t.Fatalf("captures past the size limit succeeded: %v, %v", errNew, errAgain)
	}
	if _, err := os.Stat(filepath.Join(ricesDir(), "probe-b")); !os.IsNotExist(err) {
		t.Errorf("a failed capture left rices/probe-b behind: %v", err)
	}
	if got, _ := os.ReadFile(ricePath("probe-a")); string(got) != string(earlier) {
		t.Errorf("a failed recapture changed the earlier rice:\n%s\nwant\n%s", got, earlier)
	}
	var names []string
	for _, r := range listRices() {
		names = append(names, r.Slug)
	}
	if !reflect.DeepEqual(names, []string{"probe-a"}) {
		t.Errorf("listed rices = %v, want only the earlier probe-a", names)
	}
	entries, _ := os.ReadDir(ricesDir())
	for _, e := range entries {
		if e.Name() != "probe-a" {
			t.Errorf("a failed capture left %s in the rices folder", e.Name())
		}
	}
}

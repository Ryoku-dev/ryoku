package main

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
)

func TestMiscEnvironmentAppsAutostart(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	store := map[string]any{"desktop": map[string]any{
		"env": []any{
			map[string]any{"key": "FOO", "value": "bar"},
			map[string]any{"key": "WAYLAND_DISPLAY", "value": "wayland-9"},
			map[string]any{"key": "bad-name", "value": "x"},
			map[string]any{"key": "NUMBER", "value": 3.0},
			map[string]any{"key": "  ", "value": "skipped"},
		},
		"apps": map[string]any{"browser": "helium-browser", "terminal": "kitty", "editor": "code"},
		"autostart": []any{
			map[string]any{"command": "ryoku-shell start"},
			map[string]any{"command": " "},
		},
	}}
	sections, unh, mapped := miscSettings(store)
	toml := renderInputToml(sections)
	for _, want := range []string{
		`FOO = "bar"`, `TERMINAL = "kitty"`,
		`autostart = ["` + libeiDefaultTOML + `ryoku-shell start"]`,
	} {
		if !strings.Contains(toml, want) {
			t.Errorf("rendered config missing %q:\n%s", want, toml)
		}
	}
	for _, bad := range []string{"WAYLAND_DISPLAY", "bad-name", "BROWSER"} {
		if strings.Contains(toml, bad) {
			t.Errorf("blocked entry %q reached the TOML:\n%s", bad, toml)
		}
	}
	if len(unh) != 3 {
		t.Fatalf("want three reported entries, got %+v", unh)
	}
	for _, key := range []string{"desktop.apps.editor", "desktop.apps.browser", "desktop.autostart", "desktop.env"} {
		if !mapped[key] {
			t.Errorf("%s was not consumed", key)
		}
	}
}

func TestExplicitBrowserEnvironment(t *testing.T) {
	for _, browser := range []string{"manual-browser --private", ""} {
		store := map[string]any{"desktop": map[string]any{
			"apps": map[string]any{"browser": "launcher-browser"},
			"env":  []any{map[string]any{"key": "BROWSER", "value": browser}},
		}}
		sections, _, _ := miscSettings(store)
		if got := sections["environment"]["BROWSER"]; got != tomlString(browser) {
			t.Errorf("BROWSER = %s, want only the explicit value %q", got, browser)
		}
	}
}

func TestMiscExclusiveRows(t *testing.T) {
	store := map[string]any{"wm": map[string]any{"umbriel": map[string]any{
		"showCheatsheet":                       false,
		"xwayland":                             false,
		"overview":                             map[string]any{"zoom": 0.6, "spread": map[string]any{"allOutputs": false}},
		"effects":                              map[string]any{"border": "pulse", "maxFps": 120.0},
		"hotCorners":                           map[string]any{"topLeft": map[string]any{"enabled": true, "delayMs": 250.0, "action": "overview-toggle"}},
		"screencastDisableDynamicConfirmation": true,
	}}}
	sections, unh, _ := miscSettings(store)
	toml := renderInputToml(sections)
	for _, want := range []string{
		"show_cheatsheet = false", "xwayland = false",
		"zoom = 0.6", "all_outputs = false",
		`border = "pulse"`, "max_fps = 120",
		"enabled = true", "delay_ms = 250", `action = "overview-toggle"`,
		"disable_dynamic_confirmation = true",
	} {
		if !strings.Contains(toml, want) {
			t.Errorf("rendered config missing %q:\n%s", want, toml)
		}
	}
	if len(unh) != 0 {
		t.Fatalf("unexpected unhonoured: %+v", unh)
	}
}

// settings.toml replaces the shipped autostart list, so a user's own autostart
// entry used to drop every session helper (keyring, welcome tour, night light).
func TestUserAutostartKeepsTheSessionHelpers(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	if err := os.MkdirAll(filepath.Join(home, "umbriel"), 0o755); err != nil {
		t.Fatal(err)
	}
	shipped := "[general]\nautostart = [\n  # a comment\n  \"ryoku keyring init\",\n  \"helper two\",\n]\n"
	if err := os.WriteFile(filepath.Join(home, "umbriel", "autostart.toml"), []byte(shipped), 0o644); err != nil {
		t.Fatal(err)
	}
	store := map[string]any{"desktop": map[string]any{"autostart": []any{map[string]any{"command": "mine"}}}}
	sections, _, _ := miscSettings(store)
	got := renderInputToml(sections)
	if want := `autostart = ["` + libeiDefaultTOML + `ryoku keyring init", "` + libeiDefaultTOML + `helper two", "` + libeiDefaultTOML + `mine"]`; !strings.Contains(got, want) {
		t.Fatalf("want %s in:\n%s", want, got)
	}
}

// Umbriel runs the per-login helpers the other compositors run. A helper added
// to niri's autostart and not here is a session that misses it on Umbriel.
func TestAutostartCarriesTheSessionHelpers(t *testing.T) {
	var file struct {
		General struct{ Autostart []string } `toml:"general"`
	}
	if _, err := toml.DecodeFile("../../umbriel/autostart.toml", &file); err != nil {
		t.Fatal(err)
	}
	kdl, err := os.ReadFile("../../niri/autostart.kdl")
	if err != nil {
		t.Fatal(err)
	}
	// niri-only: its portal handoff (Umbriel's unit pulls the session in), the
	// touchpad toast (Umbriel's restore login is a no-op) and voxtype, which
	// the shell's service seeds.
	skip := regexp.MustCompile(`ryoku-host session start|input.touchpad restore|voxtype`)
	sh := regexp.MustCompile(`(?m)^spawn-sh-at-startup "(.*)"$`)
	argv := regexp.MustCompile(`(?m)^spawn-at-startup (.*)$`)
	var want []string
	for _, m := range sh.FindAllStringSubmatch(string(kdl), -1) {
		want = append(want, m[1])
	}
	for _, m := range argv.FindAllStringSubmatch(string(kdl), -1) {
		want = append(want, strings.ReplaceAll(m[1], `"`, ""))
	}
	if len(want) < 10 {
		t.Fatalf("read only %d niri helpers", len(want))
	}
	for _, cmd := range want {
		if !skip.MatchString(cmd) && !slices.Contains(file.General.Autostart, cmd) {
			t.Errorf("Umbriel's autostart lacks %q", cmd)
		}
	}
}

// Umbriel drops LIBEI_SOCKET from autostart entries too, and they run at
// login before the shell has made its socket, so each one the provider writes
// takes the session's value whether the socket is there yet or not.
func TestAutostartRestoresLibeiSocket(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	if err := os.MkdirAll(filepath.Join(home, "umbriel"), 0o755); err != nil {
		t.Fatal(err)
	}
	shipped := "[general]\nautostart = [\"helper\"]\n"
	if err := os.WriteFile(filepath.Join(home, "umbriel", "autostart.toml"), []byte(shipped), 0o644); err != nil {
		t.Fatal(err)
	}
	user := `echo "$HOME_X  ${LIBEI_SOCKET:-unset}" && echo 'it''s'`
	store := map[string]any{"desktop": map[string]any{"autostart": []any{map[string]any{"command": user}}}}
	sections, _, _ := miscSettings(store)
	var parsed struct {
		General struct {
			Autostart []string `toml:"autostart"`
		} `toml:"general"`
	}
	if _, err := toml.Decode(renderInputToml(sections), &parsed); err != nil {
		t.Fatal(err)
	}
	if want := []string{libeiDefault + "helper", libeiDefault + user}; !slices.Equal(parsed.General.Autostart, want) {
		t.Fatalf("autostart = %q, want %q", parsed.General.Autostart, want)
	}
	if got := libeiRun(t, parsed.General.Autostart[1], libeiSocket(t)); got != "hx  ryoku-eis-0\nits\n" {
		t.Fatalf("autostart entry printed %q", got)
	}
	if got := libeiRun(t, parsed.General.Autostart[1], t.TempDir()); got != "hx  ryoku-eis-0\nits\n" {
		t.Fatalf("autostart entry before the socket is up printed %q", got)
	}
	if got := libeiRun(t, parsed.General.Autostart[1], t.TempDir(), "LIBEI_SOCKET=other"); got != "hx  other\nits\n" {
		t.Fatalf("autostart entry replaced a set LIBEI_SOCKET: %q", got)
	}
}

package main

import (
	"os"
	"path/filepath"
	"testing"
)

// The default rice's wallpaper lands in the library under its own name. A rice must never
// write over a picture the person already keeps under that name.
func TestRiceWallpaperKeepsItsName(t *testing.T) {
	for _, tc := range []struct{ asset, held, want string }{
		{"wall.webp", "", "look.webp"},
		{"farnese-atlas.webp", "", "farnese-atlas.webp"},
		{"farnese-atlas.webp", "RICE", "farnese-atlas.webp"},
		{"farnese-atlas.webp", "MINE", "look.webp"},
	} {
		dir := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", dir)
		t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
		t.Setenv("XDG_STATE_HOME", filepath.Join(dir, "state"))
		t.Setenv("HOME", dir)
		set := ""
		origRun, origReload := riceRun, riceReload
		riceRun = func(name string, args ...string) error {
			if name == "ryogami" && len(args) > 1 && args[1] == "set" && args[0] == "wallpaper" {
				set = args[len(args)-1]
			}
			return nil
		}
		riceReload = func() {}
		t.Cleanup(func() { riceRun, riceReload = origRun, origReload })
		write := func(p, body string) {
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		write(shellStorePath(), `{}`)
		writeDesktopStore(t, `{}`)
		write(filepath.Join(ricesDir(), "look", tc.asset), "RICE")
		write(ricePath("look"), `{"schema":1,"slug":"look","name":"Look","color":{"mode":"wallpaper"},"assets":{"wallpaper":"`+tc.asset+`"},"look":{}}`)
		mine := filepath.Join(wallpaperDir(), tc.asset)
		if tc.held != "" {
			write(mine, tc.held)
		}
		if err := applyRice("look", nil); err != nil {
			t.Fatal(err)
		}
		if want := filepath.Join(wallpaperDir(), tc.want); set != want {
			t.Errorf("%s over %q: set %s, want %s", tc.asset, tc.held, set, want)
		}
		if got, _ := os.ReadFile(mine); tc.held == "MINE" && string(got) != "MINE" {
			t.Error("the person's own picture was overwritten")
		}
	}
}

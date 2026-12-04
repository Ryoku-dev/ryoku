package ui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/design"
	lithicPalette "github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
)

func TestDesktopDesignSwitchKeepsSelectedPalette(t *testing.T) {
	config := t.TempDir()
	cache := t.TempDir()
	for _, dir := range []string{filepath.Join(config, "ryoku"), filepath.Join(cache, "ryoku")} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(cache, "ryoku", "colors.json"), []byte(`{"surface":"#121212","primary":"#79bbee","onSurface":"#eeeeee"}`), 0600); err != nil {
		t.Fatal(err)
	}
	shell := filepath.Join(config, "ryoku", "shell.json")
	var first lithicPalette.Desktop
	for i, name := range []string{"lithic", "material", "adwaita", "fluent"} {
		if err := os.WriteFile(shell, []byte(`{"theme":{"design":"`+name+`","colours":"wallpaper"}}`), 0600); err != nil {
			t.Fatal(err)
		}
		d := lithicPalette.ReadDesktop(lithicPalette.WithDirs(config, cache, ""), lithicPalette.WithEnv(false))
		want, _ := design.Parse(name)
		if d.Design != want || d.Colours != lithicPalette.Wallpaper {
			t.Fatalf("%s: wrong design or colour selection", name)
		}
		if i == 0 {
			first = d
		} else if d.Palette.Source != first.Palette.Source || d.Palette.Roles["primary"] != first.Palette.Roles["primary"] {
			t.Fatalf("%s changed the selected palette", name)
		}
		p := desktopPalette(d)
		if p.bg != d.Roles.Ground || p.accent != d.Roles.GoldInk {
			t.Fatalf("%s did not use desktop roles", name)
		}
	}
}

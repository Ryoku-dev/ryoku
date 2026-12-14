package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMobileAppearance(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(root, "cache"))
	write := func(path, data string) {
		t.Helper()
		if err := atomicWrite(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if look := mobileLook(); look.Style != "lithic" || !look.Dark {
		t.Fatal(look)
	}
	write(shellStorePath(), `{"theme":{"design":"material","colours":"wallpaper"}}`)
	write(fastfetchPalettePath(), `{"surface":"#eeffff","primary":"#01a2bf"}`)
	if look := mobileLook(); look.Style != "material" || look.Dark || look.Accent != "#01a2bf" {
		t.Fatal(look)
	}
	write(shellStorePath(), `{"theme":{"design":"fluent","colours":"wallpaper"},"themePalette":{"surface":"#000000","primary":"#ff0033"}}`)
	if look := mobileLook(); look.Style != "fluent" || !look.Dark || look.Accent != "#ff0033" {
		t.Fatal(look)
	}
	write(shellStorePath(), `{"theme":{"design":"adwaita","colours":"ryoku"}}`)
	write(filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "ryoku", "matugen.json"), `{"mode":"dark"}`)
	if look := mobileLook(); look.Style != "adwaita" || !look.Dark || look.Accent == "#01a2bf" {
		t.Fatal(look)
	}
}

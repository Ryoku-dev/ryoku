package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPicturesFromUserDirs(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "cfg"))
	t.Setenv("XDG_PICTURES_DIR", "")
	if err := os.MkdirAll(filepath.Join(root, "cfg"), 0o755); err != nil {
		t.Fatal(err)
	}
	pictures := filepath.Join(root, "Pictures")
	for line, want := range map[string]string{
		`XDG_PICTURES_DIR="$HOME/Imagens"`: filepath.Join(root, "Imagens"),
		`XDG_PICTURES_DIR="/data/Bilder/"`: "/data/Bilder",
		`XDG_PICTURES_DIR="$HOME/"`:        pictures,
		`XDG_PICTURES_DIR="Imagens"`:       pictures,
		`#XDG_PICTURES_DIR="/data/Bilder"`: pictures,
	} {
		if err := os.WriteFile(filepath.Join(root, "cfg", "user-dirs.dirs"), []byte(line+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := picturesRoot(); got != want {
			t.Errorf("%s: %q, want %q", line, got, want)
		}
	}
}

func TestEmptyLocalisedFolderDoesNotWin(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("XDG_PICTURES_DIR", filepath.Join(root, "Imagens"))
	local := filepath.Join(root, "Imagens", "Wallpapers")
	english := filepath.Join(root, "Pictures", "Wallpapers")
	for _, dir := range []string{local, english} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	check := func(what, want string) {
		t.Helper()
		if got := picturesSub("Wallpapers"); got != want {
			t.Errorf("%s: %q, want %q", what, got, want)
		}
	}
	check("both empty", local)
	probePNG(t, filepath.Join(english, "mine.png"))
	check("the collection is in ~/Pictures", english)
	probePNG(t, filepath.Join(local, "new.png"))
	check("both stocked", local)
}

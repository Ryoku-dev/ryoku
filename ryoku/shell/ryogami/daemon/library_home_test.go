package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPersonalFolder(t *testing.T) {
	root := t.TempDir()
	mine := filepath.Join(root, "homes", "me")
	if err := os.MkdirAll(filepath.Join(mine, "walls"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", mine)
	t.Setenv("XDG_PICTURES_DIR", "")
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	link := func(name, to string) string {
		p := filepath.Join(root, name)
		if err := os.Symlink(to, p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	for dir, want := range map[string]bool{
		mine:                                true,
		mine + "/":                          true,
		"/":                                 true,
		filepath.Join(root, "homes"):        true,
		link("to-home", mine):               true,
		link("to-homes", root+"/homes"):     true,
		filepath.Join(mine, "walls"):        false,
		link("to-walls", mine+"/walls"):     false,
		filepath.Join(root, "homes", "you"): false,
		filepath.Join(mine, "Pictures"):     true,
		mine + "/Pictures/Wallpapers":       false,
	} {
		if got := personal(dir); got != want {
			t.Errorf("personal(%s) = %v, want %v", dir, got, want)
		}
	}
	t.Setenv("XDG_PICTURES_DIR", filepath.Join(mine, "Imagens"))
	for dir, want := range map[string]bool{
		filepath.Join(mine, "Imagens"): true,
		mine + "/Imagens/Wallpapers":   false,
		mine + "/Pictures":             true,
		mine + "/Pictures/Wallpapers":  false,
	} {
		if got := personal(dir); got != want {
			t.Errorf("localised: personal(%s) = %v, want %v", dir, got, want)
		}
	}
}

// With home or Pictures picked, every screenshot and photo saved there is an
// arrival: none of them may be converted unasked. Pictures/Wallpapers is
// optimised as before. "/" is left to TestPersonalFolder, scanning it here would
// walk this machine.
func TestPickedHomeIsNotOptimised(t *testing.T) {
	for name, c := range map[string]struct {
		pick    func(t *testing.T, root string) (wall, video string)
		convert bool
	}{
		"home": {func(t *testing.T, root string) (string, string) { return root, "" }, false},
		"link to home": {func(t *testing.T, root string) (string, string) {
			link := filepath.Join(t.TempDir(), "me")
			if err := os.Symlink(root, link); err != nil {
				t.Fatal(err)
			}
			return link, ""
		}, false},
		"video folder is home": {func(t *testing.T, root string) (string, string) {
			return filepath.Join(root, "walls"), root
		}, false},
		"Pictures": {func(t *testing.T, root string) (string, string) {
			return filepath.Join(root, "Pictures"), ""
		}, false},
		"Pictures/Wallpapers": {func(t *testing.T, root string) (string, string) {
			return filepath.Join(root, "Pictures", "Wallpapers"), ""
		}, true},
	} {
		t.Run(name, func(t *testing.T) {
			d := startDaemon(t)
			wall, video := c.pick(t, d.root)
			probePNG(t, filepath.Join(wall, "old.png"))
			if video != "" {
				d.setStatus("paths.videoWallpaper", video)
			}
			d.setStatus("paths.wallpaper", wall)
			d.waitForStem(wall, "old", "picked folder")

			shot := filepath.Join(wall, "projects", "shot.png")
			probePNG(t, shot)
			before, err := os.ReadFile(shot)
			if err != nil {
				t.Fatal(err)
			}
			converted := filepath.Join(wall, "projects", "shot.webp")
			if c.convert {
				d.waitFor("the arrival is optimised", func() bool { return fileExists(converted) })
				return
			}
			d.waitForStem(wall, "projects/shot", "arrival listed")
			time.Sleep(3 * time.Second)
			after, err := os.ReadFile(shot)
			if err != nil || !bytes.Equal(before, after) || fileExists(converted) {
				t.Fatalf("a picture saved under home was converted (%v)", err)
			}
		})
	}
}

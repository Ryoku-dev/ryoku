package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Auto-optimise is for new images: what already lies in a folder the person
// picks, or in one that comes back, stays byte for byte.
func TestPickedPicturesAreNotArrivals(t *testing.T) {
	d := startDaemon(t)
	// A clip beside the pictures: the index is then never empty, as on a
	// desktop with livewalls.
	clips := filepath.Join(d.root, "clips")
	if err := os.MkdirAll(clips, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(clips, "loop.mp4"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	d.setStatus("paths.videoWallpaper", clips)
	first, picked := filepath.Join(d.root, "first"), filepath.Join(d.root, "picked")
	probePNG(t, filepath.Join(first, "start.png"))
	mine := filepath.Join(picked, "mine.png")
	probePNG(t, mine)
	before, err := os.ReadFile(mine)
	if err != nil {
		t.Fatal(err)
	}
	untouched := func(when string) {
		t.Helper()
		time.Sleep(2 * time.Second)
		if after, err := os.ReadFile(mine); err != nil || !bytes.Equal(before, after) {
			t.Fatalf("%s: the picture already there was rewritten (%v)", when, err)
		}
	}
	d.setStatus("paths.wallpaper", first)
	d.waitForStem(first, "start", "first folder")
	d.setStatus("paths.wallpaper", picked)
	d.waitForStem(picked, "mine", "picked folder")
	untouched("picked")

	d.rpc("settings.action", map[string]interface{}{"id": "ClearCache"})
	untouched("refreshed")

	if err := os.Rename(picked, picked+".away"); err != nil {
		t.Fatal(err)
	}
	d.waitFor("renamed folder leaves the list", func() bool { return len(d.listedStems(picked)) == 0 })
	if err := os.Rename(picked+".away", picked); err != nil {
		t.Fatal(err)
	}
	d.waitForStem(picked, "mine", "folder renamed back")
	untouched("renamed back")

	probePNG(t, filepath.Join(picked, "new.png"))
	d.waitFor("the arrival is optimised", func() bool { return fileExists(filepath.Join(picked, "new.webp")) })
	untouched("after an arrival")
}

package main

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// Download and sync tools delete the folder and write it anew, people rename it:
// the picker must follow both, with and without a link on the way.
func TestPickedFolderComesBack(t *testing.T) {
	for _, linked := range []bool{false, true} {
		name := "alone"
		if linked {
			name = "linked, video folder beside"
		}
		t.Run(name, func(t *testing.T) {
			d := startDaemon(t)
			d.setStatus("performance.autoOptimizeImages", false)
			dir := filepath.Join(d.root, "walls")
			if linked {
				if err := os.Mkdir(filepath.Join(d.root, "disk"), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(filepath.Join(d.root, "disk"), filepath.Join(d.root, "shelf")); err != nil {
					t.Fatal(err)
				}
				dir = filepath.Join(d.root, "shelf", "walls")
				clips := filepath.Join(d.root, "clips")
				probePNG(t, filepath.Join(clips, "note.png"))
				d.setStatus("paths.videoWallpaper", clips)
			}
			keep := filepath.Join(dir, "keep.png")
			probePNG(t, keep)
			d.setStatus("paths.wallpaper", dir)
			d.waitForStem(dir, "keep", "first wall")
			d.rpc("wall.set_favourite", map[string]interface{}{"key": "keep.png", "favourite": true})

			// Deleted and written again at once: the favourite stays.
			if err := os.RemoveAll(dir); err != nil {
				t.Fatal(err)
			}
			probePNG(t, keep)
			probePNG(t, filepath.Join(dir, "again.png"))
			d.waitForStem(dir, "again", "folder written anew")
			rows, _ := d.rpc("wall.list", map[string]interface{}{"favourites": true})["wallpapers"].([]interface{})
			if len(rows) != 1 {
				t.Fatalf("favourite lost across a quick rewrite: %v", rows)
			}

			// Renamed away: the list empties. Renamed back: it fills again.
			if err := os.Rename(dir, dir+".away"); err != nil {
				t.Fatal(err)
			}
			d.waitFor("renamed folder leaves the list", func() bool { return len(d.listedStems(dir)) == 0 })
			time.Sleep(time.Second)
			if err := os.Rename(dir+".away", dir); err != nil {
				t.Fatal(err)
			}
			d.waitForStem(dir, "keep", "folder renamed back")

			// And the watch is on the folder again.
			probePNG(t, filepath.Join(dir, "later.png"))
			d.waitForStem(dir, "later", "file added later")
		})
	}
}

func TestRootWatchLost(t *testing.T) {
	wds := map[int32]string{1: "/walls", 2: "/walls/sub"}
	for _, c := range []struct {
		wd   int32
		mask uint32
		want bool
	}{
		{1, syscall.IN_DELETE_SELF, true},
		{1, syscall.IN_MOVE_SELF, true},
		{1, syscall.IN_UNMOUNT, true},
		{2, syscall.IN_DELETE_SELF, false},
		{2, syscall.IN_MOVE_SELF, false},
		{1, syscall.IN_CLOSE_WRITE, false},
	} {
		if got := rootWatchLost(wds, []inotifyEvent{{wd: c.wd, mask: c.mask}}); got != c.want {
			t.Errorf("watch %d mask %#x: lost = %v, want %v", c.wd, c.mask, got, c.want)
		}
	}
}

func TestDroppedEventsScan(t *testing.T) {
	if !relevantWatchEvents([]inotifyEvent{{wd: -1, mask: syscall.IN_Q_OVERFLOW}}) {
		t.Fatal("an overflowed queue must lead to a scan")
	}
}

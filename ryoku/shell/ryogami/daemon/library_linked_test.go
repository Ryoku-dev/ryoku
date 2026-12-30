package main

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// A library folder that is a link is scanned and watched, and every path keeps
// the spelling the person picked: records made earlier are compared as strings.
func TestLinkedFolderKeepsItsOwnPaths(t *testing.T) {
	root := t.TempDir()
	target, link := filepath.Join(root, "disk"), filepath.Join(root, "Wallpapers")
	probePNG(t, filepath.Join(target, "sub", "one.png"))
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	var cfg config
	cfg.Paths.Wallpaper = link
	cfg.Paths.VideoWallpaper = link
	cfg.Paths.Cache = filepath.Join(root, "cache")
	d := &daemon{cfg: cfg, store: openStore(cfg.Paths.Cache), events: newEventHub()}
	d.tasks = newTaskRegistry(d)

	d.rescan()
	got := d.store.snapshotEntries()["sub--one.png"].Path
	if want := filepath.Join(link, "sub", "one.png"); got != want {
		t.Fatalf("listed path %q, want %q", got, want)
	}

	fd, wds, err := d.inotifyWatchAll()
	if err != nil {
		t.Fatalf("linked folder not watched: %v", err)
	}
	syscall.Close(fd)
	watched := map[string]bool{}
	for _, p := range wds {
		watched[p] = true
	}
	if !watched[link] || !watched[filepath.Join(link, "sub")] {
		t.Fatalf("watched %v, want the folder and its subfolder under the link", wds)
	}

	before := d.librarySignature()
	probePNG(t, filepath.Join(target, "two.png"))
	if d.librarySignature() == before {
		t.Fatal("polling signature does not see behind the link")
	}
}

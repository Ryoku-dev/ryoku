package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// scanDaemon is a daemon with just what a scan needs, on a folder of one picture.
func scanDaemon(t *testing.T) *daemon {
	t.Helper()
	root := t.TempDir()
	var cfg config
	cfg.Paths.Wallpaper = filepath.Join(root, "a")
	cfg.Paths.VideoWallpaper = cfg.Paths.Wallpaper
	cfg.Paths.Cache = filepath.Join(root, "cache")
	probePNG(t, filepath.Join(cfg.Paths.Wallpaper, "first.png"))
	d := &daemon{cfg: cfg, store: openStore(cfg.Paths.Cache), events: newEventHub(), video: newVideoPlayer()}
	d.tasks = newTaskRegistry(d)
	return d
}

// A scan that unlocks before it stores lets a newer one store first and then
// writes its older result over it. Holding the store shows which happens.
func TestScanStoresUnderItsLock(t *testing.T) {
	d := scanDaemon(t)
	walked := make(chan struct{})
	scanTestHook = func() {
		d.store.mu.Lock()
		close(walked)
	}
	defer func() { scanTestHook = nil }()
	done := make(chan struct{})
	go func() { d.rescan(); close(done) }()
	<-walked
	time.Sleep(200 * time.Millisecond)
	free := d.scanMu.TryLock()
	if free {
		d.scanMu.Unlock()
	}
	d.store.mu.Unlock()
	<-done
	if free {
		t.Fatal("the scan lock was free while the result was still unstored")
	}
}

// Refresh pressed while a scan runs must not leave rows without thumbnails.
func TestRefreshDuringScanKeepsThumbnails(t *testing.T) {
	d := scanDaemon(t)
	walked, release := make(chan struct{}), make(chan struct{})
	var held atomic.Bool
	scanTestHook = func() {
		if held.CompareAndSwap(false, true) {
			close(walked)
			<-release
		}
	}
	defer func() { scanTestHook = nil }()
	first, refresh := make(chan struct{}), make(chan struct{})
	go func() { d.rescan(); close(first) }()
	<-walked
	go func() { d.resetCache(); close(refresh) }()
	time.Sleep(200 * time.Millisecond) // the refresh reaches the lock, or wipes past it
	close(release)
	<-first
	<-refresh
	for key, e := range d.store.snapshotEntries() {
		if !fileExists(e.Thumb) {
			t.Fatalf("%s points at a wiped thumbnail: %q", key, e.Thumb)
		}
	}
}

// A burst of downloads during a scan asks for exactly one more.
func TestRequestScanFolds(t *testing.T) {
	d := scanDaemon(t)
	walked, release := make(chan struct{}), make(chan struct{})
	var scans atomic.Int32
	scanTestHook = func() {
		if scans.Add(1) == 1 {
			close(walked)
			<-release
		}
	}
	defer func() { scanTestHook = nil }()
	go d.rescan()
	<-walked
	for range 20 {
		d.requestScan() // returns although the first scan is held
	}
	close(release)
	// Count only once every waiting scan has run.
	for seen, quiet := int32(0), 0; quiet < 10; time.Sleep(50 * time.Millisecond) {
		if n := scans.Load(); n != seen || !d.scanMu.TryLock() {
			seen, quiet = n, 0
			continue
		}
		d.scanMu.Unlock()
		quiet++
	}
	if n := scans.Load(); n != 2 {
		t.Fatalf("20 requests during a scan ran %d scans in all, want 2", n)
	}
}

// Picking a folder walks it once, not once for the setting and once for the watch.
func TestFolderSwitchScansOnce(t *testing.T) {
	d := startDaemon(t)
	a, b := filepath.Join(d.root, "shelf-a"), filepath.Join(d.root, "shelf-b")
	probePNG(t, filepath.Join(a, "first.png"))
	probePNG(t, filepath.Join(b, "second.png"))
	d.setStatus("performance.autoOptimizeImages", false)
	d.setStatus("paths.wallpaper", a)
	d.waitForStem(a, "first", "first wall")
	time.Sleep(time.Second)

	conn := d.connect()
	defer conn.Close()
	fmt.Fprintln(conn, `{"id":1,"method":"subscribe"}`)
	lines := bufio.NewReader(conn)
	if _, err := lines.ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	d.setStatus("paths.wallpaper", b)
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	scans := 0
	for {
		line, err := lines.ReadString('\n')
		if err != nil {
			break
		}
		var ev event
		if json.Unmarshal([]byte(line), &ev) == nil && ev.Event == "ryogami.wall.cache" {
			scans++
		}
	}
	if scans != 1 {
		t.Fatalf("one folder switch ran %d scans, want 1", scans)
	}
}

// A scan in flight took its snapshot before the rename: stored afterwards, it
// takes the favourite with it.
func TestOptimiseWaitsForARunningScan(t *testing.T) {
	if !haveMagick() {
		t.Skip("magick not installed")
	}
	d := scanDaemon(t)
	d.rescan()
	d.store.mutate("first.png", func(e *Entry) { e.Favourite = 1 })
	walked, release := make(chan struct{}), make(chan struct{})
	var held atomic.Bool
	scanTestHook = func() {
		if held.CompareAndSwap(false, true) {
			close(walked)
			<-release
		}
	}
	defer func() { scanTestHook = nil }()
	scanned, swapped := make(chan struct{}), make(chan string)
	go func() { d.rescan(); close(scanned) }()
	<-walked
	dir := d.cfg.Paths.Wallpaper
	o := NewOptimizer(dir, dir, func(string, map[string]interface{}) {})
	o.repoint, o.scans = d.repointOptimizedWallpaper, &d.scanMu
	go func() {
		swapped <- o.optimizeOne(context.Background(), filepath.Join(dir, "first.png"), 90, resolution{maxW: 1920, maxH: 1080})
	}()
	var outcome string
	select {
	case outcome = <-swapped:
	case <-time.After(3 * time.Second):
	}
	close(release)
	<-scanned
	if outcome == "" {
		outcome = <-swapped
	}
	d.rescan()
	if e, _ := d.store.get("first.webp"); outcome != "ok" || e.Favourite != 1 {
		t.Fatalf("optimise %q: favourite lost: %+v", outcome, d.store.snapshotEntries())
	}
}

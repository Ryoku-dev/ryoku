package main

// Regression tests for the wallpaper library folder: the picker must show the
// person's files in the folder they picked, without a restart.

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func probePNG(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	writeE2EPNG(t, path)
}

// rpc talks JSON-RPC to the live test daemon, like the picker does.
func (d *testDaemon) rpc(method string, params map[string]interface{}) map[string]interface{} {
	d.t.Helper()
	conn := d.connect()
	defer conn.Close()
	raw, _ := json.Marshal(params)
	req, _ := json.Marshal(request{Method: method, Params: raw, ID: 1})
	fmt.Fprintf(conn, "%s\n", req)
	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		d.t.Fatalf("rpc %s: %v", method, err)
	}
	var resp response
	if err := json.Unmarshal([]byte(strings.TrimSpace(line)), &resp); err != nil {
		d.t.Fatalf("rpc %s reply: %v: %q", method, err, line)
	}
	if resp.Error != nil {
		d.t.Fatalf("rpc %s: %s", method, resp.Error.Message)
	}
	m, _ := resp.Result.(map[string]interface{})
	return m
}

func (d *testDaemon) listedPaths() map[string]bool {
	d.t.Helper()
	res := d.rpc("wall.list", map[string]interface{}{})
	out := map[string]bool{}
	rows, _ := res["wallpapers"].([]interface{})
	for _, r := range rows {
		if m, ok := r.(map[string]interface{}); ok {
			if p, ok := m["path"].(string); ok {
				out[filepath.Clean(p)] = true
			}
		}
	}
	return out
}

// waitFor polls fn until it reports done or 25s pass.
func (d *testDaemon) waitFor(what string, fn func() bool) {
	d.t.Helper()
	deadline := time.Now().Add(25 * time.Second)
	for time.Now().Before(deadline) {
		if fn() {
			return
		}
		time.Sleep(300 * time.Millisecond)
	}
	d.t.Fatalf("timeout waiting for %s", what)
}

func (d *testDaemon) setStatus(key string, value interface{}) {
	d.t.Helper()
	d.rpc("settings.set", map[string]interface{}{"values": map[string]interface{}{key: value}})
}

func (d *testDaemon) watchState() string {
	d.t.Helper()
	s, _ := d.rpc("library.status", nil)["state"].(string)
	return s
}

// listedStems reports library entries under dir keyed by the path relative to
// dir with the ending stripped: the auto optimiser may replace an arrival
// (first.png -> first.webp) while the test polls.
func (d *testDaemon) listedStems(dir string) map[string]bool {
	d.t.Helper()
	res := d.rpc("wall.list", nil)
	out := map[string]bool{}
	rows, _ := res["wallpapers"].([]interface{})
	for _, r := range rows {
		m, ok := r.(map[string]interface{})
		if !ok {
			continue
		}
		p, _ := m["path"].(string)
		if p == "" {
			continue
		}
		rel, err := filepath.Rel(dir, filepath.Clean(p))
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}
		out[strings.TrimSuffix(rel, filepath.Ext(rel))] = true
	}
	return out
}

// waitForStem polls until an entry with the given stem ("fresh/deep/nested")
// shows up under dir.
func (d *testDaemon) waitForStem(dir, stem, what string) {
	d.t.Helper()
	d.waitFor(what, func() bool { return d.listedStems(dir)[stem] })
}

// Switching the wallpaper folder while the daemon runs must reach the picker:
// the notification fires before the debounced settings flush, so without a
// forced write-then-reload the library stays on the old folder.
func TestFolderChangeAppliesWithoutRestart(t *testing.T) {
	d := startDaemon(t)
	a := filepath.Join(d.root, "shelf-a")
	b := filepath.Join(d.root, "shelf-b")
	probePNG(t, filepath.Join(a, "first.png"))
	d.setStatus("paths.wallpaper", a)
	d.waitForStem(a, "first", "first wall in shelf-a")
	probePNG(t, filepath.Join(b, "second.png"))
	d.setStatus("paths.wallpaper", b)
	d.waitForStem(b, "second", "first wall in shelf-b")
	if st := d.watchState(); st != "native" {
		t.Fatalf("watch state after folder change = %q, want native", st)
	}
}

// "Optimise" must follow the folder switch: it rewrites what it finds.
func TestOptimiseFollowsTheNewFolder(t *testing.T) {
	d := startDaemon(t)
	a, b := filepath.Join(d.root, "shelf-a"), filepath.Join(d.root, "shelf-b")
	old := filepath.Join(a, "keep.png")
	probePNG(t, old)
	d.setStatus("performance.autoOptimizeImages", false)
	d.setStatus("paths.wallpaper", a)
	d.waitForStem(a, "keep", "wall in shelf-a")
	probePNG(t, filepath.Join(b, "new.png"))
	d.setStatus("paths.wallpaper", b)
	d.waitForStem(b, "new", "wall in shelf-b")
	d.rpc("settings.action", map[string]interface{}{"id": "OptimizeImages"})
	d.waitFor("the new folder optimised", func() bool { return fileExists(filepath.Join(b, "new.webp")) })
	if !fileExists(old) {
		t.Fatal("Optimise rewrote the folder that was left")
	}
}

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	wm "ryoku-wm"
)

func TestOutputLaunchInfoKeepsLogicalDimensions(t *testing.T) {
	prev := outputs
	outputs = &outputCache{
		outs: []wm.Output{{
			Name: "DP-1", X: -1600, Y: 0, Width: 1600, Height: 900,
			Scale: 1.2, Model: "KG272 S",
		}},
		probed: true,
	}
	t.Cleanup(func() { outputs = prev })

	x, y, width, height, scale, model := outputLaunchInfo("DP-1")
	if x != -1600 || y != 0 || width != 1600 || height != 900 {
		t.Fatalf("launch rect = %d,%d %dx%d, want -1600,0 1600x900", x, y, width, height)
	}
	if scale != 1.2 || model != "KG272 S" {
		t.Fatalf("scale=%v model=%q", scale, model)
	}
}

func TestWebPayloadMergesOverridesAndFps(t *testing.T) {
	d := newSettingsDaemon(t)
	cache := t.TempDir()
	d.cfg.Paths.Cache = cache
	d.store = openStore(cache)
	d.workshop = newWorkshopLib(d)
	root := t.TempDir()
	if err := d.persistSetting("paths.steamWorkshop", root); err != nil {
		t.Fatal(err)
	}
	if err := d.persistSetting("weRender.fps", 60); err != nil {
		t.Fatal(err)
	}
	const id = "3388459280"
	dir := filepath.Join(root, id)
	writeWEProject(t, dir, map[string]interface{}{
		"type": "web", "file": "index.html", "title": "Matrix Rain",
		"general": map[string]interface{}{"properties": map[string]interface{}{
			"color": map[string]interface{}{"type": "color", "value": "0 1 0"},
			"speed": map[string]interface{}{"type": "slider", "value": 30},
			"font":  map[string]interface{}{"type": "textinput", "value": "monospace"},
		}},
	})
	touch(t, filepath.Join(dir, "index.html"))
	d.workshop.props.setValue(id, "color", "1 0 0")
	d.workshop.props.setValue(id, "font", "serif")

	var payload struct {
		Properties map[string]map[string]interface{} `json:"properties"`
		General    map[string]interface{}            `json:"general"`
	}
	if err := json.Unmarshal([]byte(d.webPayloadJSON(id, dir)), &payload); err != nil {
		t.Fatalf("payload json: %v", err)
	}
	if got := payload.Properties["color"]["value"]; got != "1 0 0" {
		t.Fatalf("color override = %v", got)
	}
	if got := payload.Properties["speed"]["value"]; got != float64(30) {
		t.Fatalf("speed default = %v", got)
	}
	if got := payload.Properties["font"]["value"]; got != "serif" {
		t.Fatalf("font override = %v", got)
	}
	if got := payload.General["fps"]; got != float64(60) {
		t.Fatalf("general fps = %v", got)
	}
	root, entry, err := webEntry(dir, "index.html")
	if err != nil || root == "" || entry != "index.html" {
		t.Fatalf("webEntry = %q, %q, %v", root, entry, err)
	}
	if _, _, err := webEntry(dir, "../outside.html"); err == nil {
		t.Fatal("webEntry accepted a path outside the item directory")
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatal(err)
	}
}

func TestWebManagerSharesHelperAndRoutesOutputs(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "helper.log")
	script := filepath.Join(dir, "fake-web")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nexec /bin/cat >> \"$FAKE_WEB_LOG\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_WEB_LOG", logPath)
	t.Setenv("PATH", dir)

	m := newWebManager()
	m.bin = script
	m.reap = false // never pkill the user's live helper from a unit test
	defer m.Stop()

	waitLog := func(want string, count int) {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for {
			b, _ := os.ReadFile(logPath)
			if strings.Count(string(b), want) >= count {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("helper log missing %d x %q; got:\n%s", count, want, b)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	helperPID := func() int {
		t.Helper()
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.helper == nil || m.helper.cmd == nil || m.helper.cmd.Process == nil {
			t.Fatal("helper is not running")
		}
		return m.helper.cmd.Process.Pid
	}
	countInLog := func(sub string) int {
		b, _ := os.ReadFile(logPath)
		return strings.Count(string(b), sub)
	}

	props1 := `{"properties":{"a":{"value":1}},"general":{"fps":60}}`
	if err := m.Show("3388459280", "/tmp/item", "index.html", []string{"DP-1", "DP-2"}, props1, "Cover"); err != nil {
		t.Fatalf("Show: %v", err)
	}
	waitLog("VDP-1\t/tmp/item\tindex.html\tCover\t", 1)
	waitLog("VDP-2\t/tmp/item\tindex.html\tCover\t", 1)
	waitLog("PDP-1\t"+props1, 1)
	waitLog("PDP-2\t"+props1, 1)
	pid := helperPID()

	props2 := `{"properties":{"a":{"value":2}},"general":{"fps":60}}`
	if err := m.Show("3388459280", "/tmp/item", "index.html", []string{"DP-1", "DP-2"}, props2, "Cover"); err != nil {
		t.Fatalf("Show update: %v", err)
	}
	waitLog("PDP-1\t"+props2, 1)
	waitLog("PDP-2\t"+props2, 1)
	if got := countInLog("VDP-1\t"); got != 1 {
		t.Fatalf("property update recreated DP-1 view: %d V lines", got)
	}
	if got := countInLog("VDP-2\t"); got != 1 {
		t.Fatalf("property update recreated DP-2 view: %d V lines", got)
	}
	if helperPID() != pid {
		t.Fatal("property update restarted the shared helper")
	}

	props3 := `{"properties":{"a":{"value":3}},"general":{"fps":60}}`
	if err := m.Show("3388459280", "/tmp/item", "other.html", []string{"DP-1"}, props3, "Cover"); err != nil {
		t.Fatalf("Show replace: %v", err)
	}
	waitLog("VDP-1\t/tmp/item\tother.html\tCover\t", 1)
	waitLog("PDP-1\t"+props3, 1)
	if got := countInLog("VDP-2\t"); got != 1 {
		t.Fatalf("changing DP-1 recreated DP-2 view: %d V lines", got)
	}
	if helperPID() != pid {
		t.Fatal("changing one output restarted the shared helper")
	}

	m.StopOutputs([]string{"DP-1"})
	waitLog("RDP-1\n", 1)
	m.mu.Lock()
	_, stillDP2 := m.slots["DP-2"]
	stillHelper := m.helper != nil
	m.mu.Unlock()
	if !stillDP2 || !stillHelper {
		t.Fatalf("after removing DP-1: dp2=%v helper=%v", stillDP2, stillHelper)
	}

	m.StopOutputs([]string{"DP-2"})
	m.mu.Lock()
	remaining := len(m.slots)
	helperGone := m.helper == nil
	m.mu.Unlock()
	if remaining != 0 || !helperGone {
		t.Fatalf("after removing last output: slots=%d helperGone=%v", remaining, helperGone)
	}
}

func TestWebRespawnSurvivesPartialStop(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "helper.log")
	script := filepath.Join(dir, "fake-web")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nexec /bin/cat >> \"$FAKE_WEB_LOG\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_WEB_LOG", logPath)
	t.Setenv("PATH", dir)

	m := newWebManager()
	m.bin = script
	m.reap = false
	defer m.Stop()

	waitFor := func(cond func() bool, what string) {
		t.Helper()
		deadline := time.Now().Add(4 * time.Second)
		for time.Now().Before(deadline) {
			if cond() {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for %s", what)
	}
	countLog := func(sub string) int {
		b, _ := os.ReadFile(logPath)
		return strings.Count(string(b), sub)
	}
	props := `{"properties":{},"general":{"fps":60}}`
	if err := m.Show("3388459280", "/tmp/item", "index.html", []string{"DP-1", "DP-2"}, props, "Cover"); err != nil {
		t.Fatalf("Show: %v", err)
	}
	waitFor(func() bool {
		return countLog("VDP-1\t") >= 1 && countLog("VDP-2\t") >= 1
	}, "initial views")

	m.mu.Lock()
	proc := m.helper.cmd.Process
	m.mu.Unlock()
	if err := proc.Kill(); err != nil {
		t.Fatal(err)
	}
	waitFor(func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return m.helper == nil
	}, "helper exit")
	// Both a stop for an output with no web view and a real partial stop may
	// happen during the respawn delay; the surviving slot must still recover.
	m.StopOutputs([]string{"UNKNOWN"})
	m.StopOutputs([]string{"DP-1"})

	waitFor(func() bool {
		return countLog("VDP-2\t") >= 2
	}, "respawned DP-2 view")
	m.mu.Lock()
	_, dp2 := m.slots["DP-2"]
	_, dp1 := m.slots["DP-1"]
	helperUp := m.helper != nil
	m.mu.Unlock()
	if !dp2 || dp1 || !helperUp {
		t.Fatalf("after respawn: dp2=%v dp1=%v helper=%v", dp2, dp1, helperUp)
	}
	if got := countLog("VDP-1\t"); got != 1 {
		t.Fatalf("removed DP-1 was recreated on respawn: %d V lines", got)
	}
}

package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	wm "ryoku-wm"
)

func TestWePolicyChangePreservesOtherDisplays(t *testing.T) {
	prev := outputs.list()
	t.Cleanup(func() { outputs.set(prev) })
	outputs.set([]wm.Output{{Name: "DP-1"}, {Name: "DP-2"}})
	d := &daemon{}
	enabled := false
	policy := &paperRendererPolicy{TransitionsEnabled: &enabled}
	for _, tc := range []struct {
		targets []string
		all     bool
	}{
		{nil, true}, {[]string{"*"}, true}, {[]string{"DP-2", "DP-1"}, true},
		{[]string{"DP-1"}, false}, {[]string{"DP-2", "DP-2"}, false},
	} {
		req := d.buildWeApply("/we/9", "fill", tc.targets, nil, nil, nil, policy)
		if req.ReplaceAll != tc.all || req.Policy != policy {
			t.Errorf("%v: replace_all=%v, policy=%v", tc.targets, req.ReplaceAll, req.Policy)
		}
	}
	outputs.set(nil)
	if d.buildWeApply("/we/9", "fill", []string{"DP-1"}, nil, nil, nil, policy).ReplaceAll {
		t.Fatal("unknown display list must not clear other outputs")
	}
}

func TestBuildWeApplyManifest(t *testing.T) {
	d := &daemon{}
	props := map[string]interface{}{"tint": "1 0 0"}
	policy := map[string]interface{}{"scene": map[string]interface{}{"fps": 60}}
	req := d.buildWeApply("/we/123", "fit", []string{"DP-1"}, map[string]bool{"DP-1": true}, map[string]int{"DP-1": 40}, props, policy)
	if len(req.Assignments) != 1 {
		t.Fatalf("assignments=%d", len(req.Assignments))
	}
	a := req.Assignments[0]
	if a.Source.Kind != "we" {
		t.Fatalf("kind=%q want we", a.Source.Kind)
	}
	if a.Source.Path != "/we/123" {
		t.Fatalf("path=%q", a.Source.Path)
	}
	if a.Layer != "background" {
		t.Fatalf("layer=%q want background", a.Layer)
	}
	if a.FillMode != "fit" {
		t.Fatalf("fill=%q", a.FillMode)
	}
	if !a.Mute || a.Volume != 40 {
		t.Fatalf("audio mute=%v vol=%d", a.Mute, a.Volume)
	}
	if a.Source.Properties["tint"] != "1 0 0" {
		t.Fatalf("properties not carried: %#v", a.Source.Properties)
	}
	if req.Policy == nil {
		t.Fatalf("policy not carried: %#v", req.Policy)
	}

	b, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"kind":"we"`, `"layer":"background"`, `"path":"/we/123"`, `"properties"`, `"fill_mode":"fit"`, `"policy"`, `"fps":60`} {
		if !strings.Contains(string(b), want) {
			t.Fatalf("manifest %s missing %q", b, want)
		}
	}
}

func TestBuildWeApplyBroadcast(t *testing.T) {
	d := &daemon{}
	req := d.buildWeApply("/we/9", "fill", nil, nil, nil, nil, nil)
	if len(req.Assignments) != 1 {
		t.Fatalf("assignments=%d", len(req.Assignments))
	}
	if got := req.Assignments[0].Outputs; len(got) != 1 || got[0] != "*" {
		t.Fatalf("broadcast outputs=%v want [*]", got)
	}
	if req.Policy != nil {
		t.Fatal("nil policy should be left unset")
	}
	if req.Assignments[0].Source.Properties != nil {
		t.Fatal("empty properties should be omitted")
	}
}

func TestStopTargets(t *testing.T) {
	if stopTargets(nil) != nil {
		t.Fatal("empty outputs should stop all (nil filter)")
	}
	if stopTargets([]string{"*"}) != nil {
		t.Fatal("wildcard should stop all (nil filter)")
	}
	got := stopTargets([]string{"DP-1", "DP-2"})
	if len(got) != 2 || got[0] != "DP-1" || got[1] != "DP-2" {
		t.Fatalf("named outputs=%v", got)
	}
}

func TestWeFillMode(t *testing.T) {
	if weFillMode("cover") != "fill" {
		t.Fatal("unknown fit should map to fill")
	}
	for _, m := range []string{"fill", "fit", "stretch", "center", "tile", "span"} {
		if weFillMode(m) != m {
			t.Fatalf("fit %q not passed through", m)
		}
	}
}

// TestPaperRuntimeIsPrivate: skwd-paper will not bind a socket in a directory
// group or other can open, so a missing one is created private and one an
// earlier daemon left at 0755 is tightened before the renderer starts.
func TestPaperRuntimeIsPrivate(t *testing.T) {
	root := t.TempDir()
	fresh := filepath.Join(root, "fresh", "skwd-paper-v2")
	stale := filepath.Join(root, "stale")
	if err := os.Mkdir(stale, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(stale, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{fresh, stale} {
		if err := preparePaperRuntime(dir); err != nil {
			t.Fatalf("%s: %v", dir, err)
		}
		info, err := os.Stat(dir)
		if err != nil {
			t.Fatal(err)
		}
		if mode := info.Mode().Perm(); mode&0o077 != 0 {
			t.Fatalf("%s mode = %o, want no group or other access", dir, mode)
		}
	}
}

func fakePaper(t *testing.T) {
	t.Helper()
	servePaper(t, func(paperRequest) string { return `"result":{}` })
}

func servePaper(t *testing.T, response func(paperRequest) string) {
	t.Helper()
	sock := filepath.Join(t.TempDir(), "paper.sock")
	t.Setenv("SKWD_PAPER_V2_SOCKET", sock)
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			var req paperRequest
			if line, err := bufio.NewReader(conn).ReadBytes('\n'); err == nil && json.Unmarshal(line, &req) == nil {
				_, _ = fmt.Fprintf(conn, "{\"id\":%d,%s}\n", req.ID, response(req))
			}
			_ = conn.Close()
		}
	}()
}

func TestPartialPolicyRejectionKeepsOtherWallpapers(t *testing.T) {
	applies := make(chan map[string]any, 2)
	servePaper(t, func(req paperRequest) string {
		params := req.Params.(map[string]any)
		applies <- params
		if params["policy"] != nil {
			return `"error":{"code":"apply_rejected","message":"changing renderer policy requires replace_all"}`
		}
		return `"result":{}`
	})
	req := paperApplyRequest{
		Assignments: []paperAssignment{newWeAssignment("/we/9", "fit", []string{"DP-1"}, true, 40, nil)},
		Policy:      map[string]any{"transitions_enabled": false},
	}
	if err := newPaperClient(nil).apply(req); err != nil {
		t.Fatal(err)
	}
	if len(applies) != 2 {
		t.Fatalf("got %d requests, want a retry", len(applies))
	}
	first, second := <-applies, <-applies
	delete(first, "policy")
	if second["replace_all"] != nil || !reflect.DeepEqual(first, second) {
		t.Fatalf("partial retry changed assignments: %v", second)
	}
}

// A Workshop switch reveals the item's still with the picked shader, then
// yields to Paper once the reveal is over.
func TestDriveWERevealsThenYields(t *testing.T) {
	fakePaper(t)
	d, root, _ := newWorkshopScanDaemon(t)
	d.surface = newWallSurface()
	d.video = newVideoPlayer()
	d.paper = newPaperClient(d)
	const id = "3739550943"
	dir := writeWorkshopItem(t, root, id, `{"type":"video","file":"a.mp4","preview":"preview.jpg"}`,
		map[string]string{"a.mp4": "x", "preview.jpg": "x"})
	_, _, frames := d.surface.topic.subscribe()
	next := func() frameEntry {
		t.Helper()
		select {
		case raw := <-frames:
			var f wallFrame
			if err := json.Unmarshal([]byte(raw), &f); err != nil {
				t.Fatal(err)
			}
			return f.Default
		case <-time.After(2 * time.Second):
			t.Fatal("no frame published")
		}
		return frameEntry{}
	}

	tr := &pickedTransition{Name: "skwd", Kind: "skwd", Shader: "liquid-ripple", DurationMs: 100}
	if err := d.driveWE(id, dir, nil, nil, nil, tr); err != nil {
		t.Fatal(err)
	}
	reveal := next()
	picked, _ := reveal.Transition.(map[string]interface{})
	shader, _ := picked["shader"].(string)
	if reveal.Live || shader != "liquid-ripple" || reveal.Path != filepath.Join(dir, "preview.jpg") {
		t.Fatalf("reveal frame = %+v", reveal)
	}
	if yield := next(); !yield.Live || yield.Transition != nil {
		t.Fatalf("yield frame = %+v", yield)
	}

	if err := d.driveWE(id, dir, nil, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	if cut := next(); !cut.Live || cut.Transition != nil {
		t.Fatalf("an untransitioned drive should yield at once: %+v", cut)
	}
}

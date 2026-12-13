package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestZoomRejectsNonFiniteAndTrailingText(t *testing.T) {
	for _, level := range []string{"1.5x", "NaN", "Infinity", "1e999"} {
		if zoomEmittable(Gesture{Action: "cursor_zoom", Mode: "toggle", ZoomLevel: level}) {
			t.Fatalf("accepted %q", level)
		}
	}
}

func TestGenGestureOffByDefault(t *testing.T) {
	if got := genGesture(defaultOverrides()); got != "" {
		t.Fatalf("an untouched store must not emit a gesture:\n%s", got)
	}
}

func TestLegacyWorkspaceSwipeStillEmits(t *testing.T) {
	o := defaultOverrides()
	o.Input.WorkspaceSwipe = true
	o.Input.SwipeFingers = 4
	want := "hl.gesture({ fingers = 4, direction = \"horizontal\", action = \"workspace\" })\n"
	if got := genGesture(o); got != want {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

func TestGestureListReplacesLegacySwipe(t *testing.T) {
	o := defaultOverrides()
	o.Input.WorkspaceSwipe = true
	o.Input.Gestures = []Gesture{
		{Enabled: true, Fingers: 3, Direction: "down", Action: "close"},
	}
	got := genGesture(o)
	if strings.Contains(got, `action = "workspace"`) {
		t.Fatalf("the old toggle must not be added beside the list:\n%s", got)
	}
	if !strings.Contains(got, `direction = "down", action = "close"`) {
		t.Fatalf("missing the list row:\n%s", got)
	}
}

func TestGenGestureEmitsEachEnabledAction(t *testing.T) {
	o := defaultOverrides()
	o.Input.Gestures = []Gesture{
		{Enabled: true, Fingers: 3, Direction: "right", Action: "float", Mode: "tile"},
		{Enabled: true, Fingers: 3, Direction: "horizontal", Action: "workspace"},
		{Enabled: true, Fingers: 4, Direction: "up", Action: "special", WorkspaceName: "scratch"},
		{Enabled: true, Fingers: 3, Direction: "pinch", Action: "cursor_zoom", ZoomLevel: "1.5", Mode: "mult"},
		{Enabled: true, Fingers: 4, Direction: "left", Action: "close"},
		{Enabled: true, Fingers: 4, Direction: "down", Action: "fullscreen", Mode: "maximize"},
		{Enabled: false, Fingers: 3, Direction: "up", Action: "resize"},
		{Enabled: true, Fingers: 3, Direction: "", Action: "move"},
	}
	want := []string{
		`hl.gesture({ fingers = 3, direction = "right", action = "float", mode = "tile" })`,
		`hl.gesture({ fingers = 3, direction = "horizontal", action = "workspace" })`,
		`hl.gesture({ fingers = 4, direction = "up", action = "special", workspace_name = "scratch" })`,
		`hl.gesture({ fingers = 3, direction = "pinch", action = "cursor_zoom", zoom_level = "1.5", mode = "mult" })`,
		`hl.gesture({ fingers = 4, direction = "left", action = "close" })`,
		`hl.gesture({ fingers = 4, direction = "down", action = "fullscreen", mode = "maximize" })`,
	}
	got := strings.Split(strings.TrimRight(genGesture(o), "\n"), "\n")
	if len(got) != len(want) {
		t.Fatalf("got %d lines, want %d:\n%s", len(got), len(want), genGesture(o))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("line %d:\n got: %s\nwant: %s", i, got[i], want[i])
		}
	}
}

func TestThreeFingerAxisDoesNotDropFourFinger(t *testing.T) {
	o := defaultOverrides()
	o.Input.Gestures = []Gesture{
		{Enabled: true, Fingers: 3, Direction: "vertical", Action: "workspace"},
		{Enabled: true, Fingers: 3, Direction: "up", Action: "float", Mode: "toggle"},
		{Enabled: true, Fingers: 4, Direction: "up", Action: "fullscreen", Mode: "maximize"},
		{Enabled: true, Fingers: 4, Direction: "left", Action: "special", WorkspaceName: "scratch"},
		{Enabled: true, Fingers: 3, Direction: "horizontal", Action: "workspace"},
	}
	got := genGesture(o)
	if strings.Contains(got, `direction = "up", action = "float"`) {
		t.Errorf("3-finger up should be dropped behind vertical:\n%s", got)
	}
	for _, want := range []string{
		`fingers = 4, direction = "up", action = "fullscreen"`,
		`fingers = 4, direction = "left", action = "special"`,
		`fingers = 3, direction = "horizontal", action = "workspace"`,
		`fingers = 3, direction = "vertical", action = "workspace"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s\n%s", want, got)
		}
	}
}

func TestGenGestureLiveOmitsZoomLevel(t *testing.T) {
	o := defaultOverrides()
	o.Input.Gestures = []Gesture{
		{Enabled: true, Fingers: 3, Direction: "pinch", Action: "cursor_zoom", ZoomLevel: "1.5", Mode: "live"},
	}
	want := "hl.gesture({ fingers = 3, direction = \"pinch\", action = \"cursor_zoom\", mode = \"live\" })\n"
	if got := genGesture(o); got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func TestGenGestureLiveReplacesRegisteredGesture(t *testing.T) {
	o := defaultOverrides()
	o.Input.Gestures = []Gesture{
		{Enabled: true, Fingers: 3, Direction: "pinch", Action: "cursor_zoom", Mode: "toggle", ZoomLevel: "1.5"},
	}
	got := previewGestures(o, nil)
	cleared := strings.Index(got, `pcall(function() hl.gesture({ fingers = 3, direction = "pinch", action = "unset" }) end)`)
	added := strings.Index(got, `action = "cursor_zoom", zoom_level = "1.5", mode = "toggle"`)
	if cleared < 0 || added < 0 || cleared > added {
		t.Fatalf("preview must clear the pinch before adding the replacement:\n%s", got)
	}
	if strings.Contains(got, `direction = "left"`) {
		t.Fatalf("preview cleared a trigger it is not adding:\n%s", got)
	}
}

func TestGenGestureLiveClearsDisabledAndRetargetedRows(t *testing.T) {
	prev := defaultOverrides()
	prev.Input.Gestures = []Gesture{
		{Enabled: true, Fingers: 3, Direction: "down", Action: "close"},
		{Enabled: true, Fingers: 3, Direction: "up", Action: "float", Mode: "toggle"},
	}
	o := defaultOverrides()
	o.Input.Gestures = []Gesture{
		{Enabled: false, Fingers: 3, Direction: "down", Action: "close"},
		{Enabled: true, Fingers: 4, Direction: "up", Action: "fullscreen", Mode: "maximize"},
	}
	got := previewGestures(o, hubGestureKeys(prev))
	for _, want := range []string{
		`fingers = 3, direction = "down", action = "unset"`,
		`fingers = 3, direction = "up", action = "unset"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("preview left a hub trigger registered, missing %s\n%s", want, got)
		}
	}
	if strings.Contains(got, `direction = "left"`) || strings.Contains(got, `fingers = 4, direction = "down"`) {
		t.Errorf("preview cleared a trigger the hub never registered:\n%s", got)
	}
	if !strings.Contains(got, `fingers = 4, direction = "up", action = "fullscreen", mode = "maximize"`) {
		t.Errorf("preview did not add the remaining gesture:\n%s", got)
	}
	saved := genGesture(o)
	if strings.Contains(saved, "unset") || strings.Contains(saved, `action = "close"`) {
		t.Errorf("saved config must only add the enabled row:\n%s", saved)
	}
}

func TestGenGestureLiveClearsWhenNothingIsConfigured(t *testing.T) {
	prev := defaultOverrides()
	prev.Input.WorkspaceSwipe = true
	got := previewGestures(defaultOverrides(), hubGestureKeys(prev))
	if !strings.Contains(got, `fingers = 3, direction = "horizontal", action = "unset"`) {
		t.Fatalf("an empty draft must clear a swipe the hub had registered:\n%s", got)
	}
	if strings.Contains(got, `direction = "left"`) || strings.Contains(got, `action = "workspace"`) || strings.Contains(got, `action = "close"`) {
		t.Fatalf("an empty draft must not add a gesture or clear one the hub never owned:\n%s", got)
	}
}

func TestGenGestureLiveLeavesCustomGesture(t *testing.T) {
	prev := defaultOverrides()
	prev.Input.Gestures = []Gesture{
		{Enabled: true, Fingers: 3, Direction: "horizontal", Action: "workspace"},
	}
	got := previewGestures(prev, hubGestureKeys(prev))
	if strings.Contains(got, `direction = "left"`) || strings.Contains(got, `direction = "pinch"`) {
		t.Fatalf("a preview of the same list cleared a trigger user.lua may own:\n%s", got)
	}
	if !strings.Contains(got, `direction = "horizontal", action = "unset"`) {
		t.Fatalf("preview must refresh the hub's own swipe:\n%s", got)
	}
	if !strings.Contains(got, `direction = "horizontal", action = "workspace"`) {
		t.Fatalf("preview dropped the hub swipe:\n%s", got)
	}
}

func TestGenGestureSkipsInvalidZoom(t *testing.T) {
	o := defaultOverrides()
	o.Input.Gestures = []Gesture{
		{Enabled: true, Fingers: 3, Direction: "pinch", Action: "cursor_zoom", Mode: "mult", ZoomLevel: "0"},
		{Enabled: true, Fingers: 3, Direction: "pinchin", Action: "cursor_zoom", Mode: "toggle", ZoomLevel: "nope"},
		{Enabled: true, Fingers: 3, Direction: "pinchout", Action: "cursor_zoom", Mode: "toggle", ZoomLevel: "1"},
		{Enabled: true, Fingers: 4, Direction: "pinch", Action: "cursor_zoom", Mode: "mult", ZoomLevel: "0.5"},
	}
	got := genGesture(o)
	if strings.Contains(got, `fingers = 3`) {
		t.Fatalf("invalid zoom must not be written:\n%s", got)
	}
	if !strings.Contains(got, `fingers = 4, direction = "pinch", action = "cursor_zoom", zoom_level = "0.5", mode = "mult"`) {
		t.Fatalf("a usable zoom level must still be written:\n%s", got)
	}
}

func TestGenGestureLiveReadsHubHistory(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	ryoku := filepath.Join(dir, "ryoku")
	if err := os.MkdirAll(ryoku, 0o755); err != nil {
		t.Fatal(err)
	}
	saved := `{"desktop":{"input":{"gestures":[{"enabled":true,"fingers":3,"direction":"down","action":"close"}]}}}`
	if err := os.WriteFile(filepath.Join(ryoku, "desktop.json"), []byte(saved), 0o644); err != nil {
		t.Fatal(err)
	}
	marker := `{"pid":1,"draft":{"desktop":{"input":{"gestures":[{"enabled":true,"fingers":4,"direction":"up","action":"fullscreen","mode":"maximize"}]}}}}`
	if err := os.WriteFile(filepath.Join(ryoku, ".desktop-preview.json"), []byte(marker), 0o600); err != nil {
		t.Fatal(err)
	}
	o := defaultOverrides()
	o.Input.Gestures = []Gesture{
		{Enabled: true, Fingers: 4, Direction: "up", Action: "fullscreen", Mode: "maximize"},
	}
	got := genGestureLive(o)
	for _, want := range []string{
		`fingers = 4, direction = "up", action = "unset"`,
		`fingers = 3, direction = "down", action = "unset"`,
		`fingers = 4, direction = "up", action = "fullscreen", mode = "maximize"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s\n%s", want, got)
		}
	}
	if strings.Contains(got, `direction = "left"`) {
		t.Fatalf("history cleared a trigger neither the saved store nor the preview owned:\n%s", got)
	}
}

func TestGenGestureQuotesWorkspaceNameForLua(t *testing.T) {
	o := defaultOverrides()
	o.Input.Gestures = []Gesture{
		{Enabled: true, Fingers: 4, Direction: "left", Action: "special", WorkspaceName: "a\"b\\c\n\x01"},
	}
	want := "hl.gesture({ fingers = 4, direction = \"left\", action = \"special\", workspace_name = \"a\\\"b\\\\c\\n\\001\" })\n"
	if got := genGesture(o); got != want {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

// Every field a gesture row carries reaches the Lua config through luaStr, so a
// hand-edited value can never break out of its string.
func TestGestureLineQuotesEveryField(t *testing.T) {
	line := gestureLine(Gesture{Enabled: true, Fingers: 3, Direction: "up\u2028\"", Action: "float", Mode: "x\"})"})
	want := `hl.gesture({ fingers = 3, direction = ` + luaStr("up\u2028\"") + `, action = "float", mode = ` + luaStr("x\"})") + ` })` + "\n"
	if line != want {
		t.Fatalf("gestureLine = %q, want %q", line, want)
	}
}

// Volume control keeps one action. One end runs that command when the gesture
// ends, on any direction. Both ends use the direction callback, and only on
// Up and down or Pinch. The mute modes fire when the gesture ends. Hyprland
// never sees the mode as mode =.
func TestGenGestureVolumeControlModes(t *testing.T) {
	o := defaultOverrides()
	o.Input.Gestures = []Gesture{
		{Enabled: true, Fingers: 3, Direction: "up", Action: "volume", Mode: "up"},
		{Enabled: true, Fingers: 3, Direction: "down", Action: "volume", Mode: "down"},
		{Enabled: true, Fingers: 3, Direction: "vertical", Action: "volume", Mode: "up"},
		{Enabled: true, Fingers: 4, Direction: "left", Action: "volume", Mode: "speakers"},
		{Enabled: true, Fingers: 4, Direction: "right", Action: "volume", Mode: "microphone"},
		{Enabled: true, Fingers: 4, Direction: "down", Action: "volume", Mode: "speakers+microphone"},
		{Enabled: true, Fingers: 4, Direction: "up", Action: "volume", Mode: "up"},
		{Enabled: true, Fingers: 4, Direction: "horizontal", Action: "volume", Mode: "up"},
		{Enabled: true, Fingers: 4, Direction: "pinchin", Action: "mute"},
		{Enabled: true, Fingers: 4, Direction: "pinch", Action: "volume", Mode: "down"},
		{Enabled: true, Fingers: 3, Direction: "pinch", Action: "volume"},
		{Enabled: true, Fingers: 3, Direction: "left", Action: "volume", Mode: "both"},
		{Enabled: true, Fingers: 4, Direction: "swipe", Action: "volume", Mode: "toggle-none"},
	}
	got := genGesture(o)
	want := []string{
		`hl.gesture({ fingers = 3, direction = "up", action = ` + volumeUpOnce + ` })`,
		`hl.gesture({ fingers = 3, direction = "down", action = ` + volumeDownOnce + ` })`,
		`hl.gesture({ fingers = 3, direction = "vertical", action = ` + volumeUpOnce + ` })`,
		`hl.gesture({ fingers = 4, direction = "left", action = ` + muteGesture + ` })`,
		`hl.gesture({ fingers = 4, direction = "right", action = ` + micMuteGesture + ` })`,
		`hl.gesture({ fingers = 4, direction = "down", action = ` + bothMuteGesture + ` })`,
		`hl.gesture({ fingers = 4, direction = "up", action = ` + volumeUpOnce + ` })`,
		`hl.gesture({ fingers = 4, direction = "horizontal", action = ` + volumeUpOnce + ` })`,
		`hl.gesture({ fingers = 4, direction = "pinchin", action = ` + muteGesture + ` })`,
		`hl.gesture({ fingers = 4, direction = "pinch", action = ` + volumeDownOnce + ` })`,
		`hl.gesture({ fingers = 3, direction = "pinch", action = { start = ` + volumeGesture + ` } })`,
	}
	lines := strings.Split(strings.TrimRight(got, "\n"), "\n")
	if len(lines) != len(want) {
		t.Fatalf("got %d lines, want %d:\n%s", len(lines), len(want), got)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Errorf("line %d:\n got: %s\nwant: %s", i, lines[i], want[i])
		}
	}
	if strings.Contains(got, "mode =") {
		t.Fatalf("volume control wrote its mode into the Hyprland gesture:\n%s", got)
	}
}

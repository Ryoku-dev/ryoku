package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	wm "ryoku-wm"
)

func TestMonitorOutputsDisabledState(t *testing.T) {
	live := hyprMonitor{Name: "eDP-1", Width: 2560, Height: 1600, Disabled: true, Focused: true}
	live.ActiveWorkspace.ID, live.ActiveWorkspace.Name = 1, "1"
	phantom := hyprMonitor{Name: "HDMI-A-1", Width: 1024, Height: 768, Disabled: true, MirrorOf: "none"}
	mirror := hyprMonitor{Name: "DP-2", Width: 1920, Height: 1080, Disabled: true, MirrorOf: "eDP-1"}
	outputs := monitorOutputs([]hyprMonitor{
		live,
		{Name: "DP-1", Width: 0, Height: 0, Disabled: false},
		phantom,
		mirror,
	}, false)
	if outputs[0].Disabled {
		t.Fatal("an active output Hyprland mis-flagged as disabled was reported off")
	}
	if !outputs[1].Disabled {
		t.Fatal("output without a live mode was reported enabled")
	}
	if !outputs[2].Disabled {
		t.Fatal("a disabled output that keeps its last mode was reported enabled")
	}
	if outputs[3].Disabled {
		t.Fatal("a mirroring output was reported off")
	}
}

func TestMonitorOutputsUseConfiguredVRR(t *testing.T) {
	applied := filepath.Join(t.TempDir(), "monitors-applied.json")
	t.Setenv("RYOKU_MONITORS_APPLIED", applied)
	if err := os.WriteFile(applied, []byte(`{"monitors":[
		{"output":"DP-1","vrr":1},
		{"output":"DP-2","vrr":0}
	]}`), 0o644); err != nil {
		t.Fatal(err)
	}

	outputs := monitorOutputs([]hyprMonitor{
		{Name: "DP-1", Width: 1920, Height: 1080, VRR: false},
		{Name: "DP-2", Width: 1920, Height: 1080, VRR: true},
		{Name: "DP-3", Width: 1920, Height: 1080, VRR: true},
	}, true)
	if !outputs[0].VRR {
		t.Error("saved on mode read back as off while the link was idle")
	}
	if outputs[1].VRR {
		t.Error("saved off mode read back as active live state")
	}
	if !outputs[2].VRR {
		t.Error("output absent from the saved layout did not fall back to live state")
	}
}

// Hyprland reports mirrorOf as the source monitor's numeric ID ("0"), while the
// editor keys its mirror picker by output name and an ID saved into
// monitors.lua can name a different display after a replug.
func TestMonitorOutputsMirrorReadsSourceName(t *testing.T) {
	outputs := monitorOutputs([]hyprMonitor{
		{ID: 0, Name: "HDMI-A-1", Width: 1920, Height: 1080, MirrorOf: "none"},
		{ID: 1, Name: "DP-1", Width: 5120, Height: 1440, MirrorOf: "none"},
		{ID: 2, Name: "DP-2", Width: 1920, Height: 1080, MirrorOf: "0"},
		{ID: 3, Name: "DP-3", Width: 1920, Height: 1080, MirrorOf: "DP-1"},
		{ID: 4, Name: "DP-4", Width: 1920, Height: 1080, MirrorOf: "9"},
	}, true)
	want := []string{"", "", "HDMI-A-1", "DP-1", "9"}
	for i, o := range outputs {
		if o.Mirror != want[i] {
			t.Errorf("%s mirror = %q, want %q", o.Name, o.Mirror, want[i])
		}
	}
}

// Accurate is the edid preset. Folding it into wide would make the Displays
// page show Wide and write Hyprland's BT.2020 preset back on the next Apply.
func TestMonitorOutputsColourModeKeepsEdid(t *testing.T) {
	outputs := monitorOutputs([]hyprMonitor{
		{ID: 0, Name: "eDP-1", ColorManagementPreset: "edid"},
		{ID: 1, Name: "DP-1", ColorManagementPreset: "wide"},
		{ID: 2, Name: "DP-2", ColorManagementPreset: "dcip3"},
	}, true)
	want := []string{"edid", "wide", "wide"}
	if len(outputs) != len(want) {
		t.Fatalf("got %d outputs, want %d", len(outputs), len(want))
	}
	for i, o := range outputs {
		if o.ColorMode != want[i] {
			t.Errorf("%s colour mode = %q, want %q", o.Name, o.ColorMode, want[i])
		}
	}
}

func TestWorkspaceFramesCarryNumericRank(t *testing.T) {
	restore := stubCtl(t, func(args ...string) ([]byte, error) {
		if args[0] != "workspaces" {
			t.Fatalf("unexpected query %v", args)
		}
		return []byte(`[
			{"id":3,"name":"3","monitor":"DP-1"},
			{"id":1,"name":"1","monitor":"DP-1"},
			{"id":2,"name":"2","monitor":"DP-1"}
		]`), nil
	})
	defer restore()
	workspaces := readWorkspaces([]hyprMonitor{{
		Name: "DP-1", ActiveWorkspace: struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
		}{ID: 1, Name: "1"},
	}})
	got := map[string]int{}
	for _, workspace := range workspaces {
		got[workspace.ID] = workspace.Index
	}
	for id, index := range map[string]int{"1": 1, "2": 2, "3": 3} {
		if got[id] != index {
			t.Errorf("workspace %s index = %d, want %d", id, got[id], index)
		}
	}
}

func TestFocusEventsDoNotQueryAndPreserveHistory(t *testing.T) {
	restore := stubCtl(t, func(...string) ([]byte, error) { t.Fatal("focus queried compositor"); return nil, nil })
	defer restore()
	var frames []wm.Frame
	s := newWatchState(func(f wm.Frame) { frames = append(frames, f) }, func(wm.FrameKind) bool { return true })
	if mon, ok := parseFocusedMon("focusedmonv2>>DP-1,1"); !ok || mon != "DP-1" {
		t.Fatalf("focusedmonv2 parsed as %q, %v", mon, ok)
	}
	s.windows = []wm.Window{{ID: "0xa", FocusOrder: 0}, {ID: "0xb", FocusOrder: 1}, {ID: "0xc", FocusOrder: 2}}
	s.publish(wm.Frame{Kind: wm.FrameWindows, Windows: s.windows})
	if s.event("activewindow>>kitty,a title, with commas") != 0 {
		t.Fatal("v1 refreshed")
	}
	if s.event("focusedmon>>DP-1,1") != 0 {
		t.Fatal("focused monitor refreshed full state")
	}
	if s.event("focusedmonv2>>DP-1,1") != 0 {
		t.Fatal("focused monitor v2 refreshed full state")
	}
	if s.event("activewindowv2>>b") != 0 {
		t.Fatal("known focus refreshed")
	}
	if got := []int{s.windows[0].FocusOrder, s.windows[1].FocusOrder, s.windows[2].FocusOrder}; !reflect.DeepEqual(got, []int{1, 0, 2}) {
		t.Fatal(got)
	}
	if frames[0].Windows[0].FocusOrder != 0 {
		t.Fatal("mutated prior frame")
	}
	s.event("activewindowv2>>0xb")
	if len(frames) != 2 {
		t.Fatal("duplicate focus published")
	}
	s.event("activewindowv2>>")
	for _, w := range s.windows {
		if w.FocusOrder == 0 {
			t.Fatal("empty focus retained focused window")
		}
	}
	s.event("activewindowv2>>")
	if len(frames) != 3 {
		t.Fatal("duplicate empty focus published")
	}
	if s.event("activewindowv2>>dead") != refreshWindows {
		t.Fatal("unknown window needs refresh")
	}
}

func TestWindowOpenQueriesOnlyClientsAndWorkspaces(t *testing.T) {
	var calls []string
	restore := stubCtl(t, func(args ...string) ([]byte, error) {
		calls = append(calls, args[0])
		switch args[0] {
		case "workspaces":
			return []byte(`[{"id":1,"name":"1","monitor":"DP-1","windows":1}]`), nil
		case "clients":
			return []byte(`[{"address":"0xa","class":"kitty","pid":4242,"monitor":0,"workspace":{"id":1,"name":"1"},"focusHistoryID":0}]`), nil
		default:
			t.Fatalf("unexpected query %v", args)
			return nil, nil
		}
	})
	defer restore()
	var frames []wm.Frame
	s := newWatchState(func(f wm.Frame) { frames = append(frames, f) }, func(wm.FrameKind) bool { return true })
	s.monitors = []hyprMonitor{{ID: 0, Name: "DP-1"}}
	s.refresh(s.event("openwindow>>a,1,kitty,title") | s.event("activewindowv2>>a"))
	if !reflect.DeepEqual(calls, []string{"workspaces", "clients"}) {
		t.Fatal(calls)
	}
	if len(frames) != 2 || frames[1].Windows[0].Output != "DP-1" || frames[1].Windows[0].Pid != 4242 {
		t.Fatal(frames)
	}
	s.refresh(refreshWindows | refreshWorkspaces)
	if len(frames) != 2 {
		t.Fatal("unchanged state republished")
	}
}

func TestKeyboardAndTopologyRefresh(t *testing.T) {
	var calls []string
	restore := stubCtl(t, func(args ...string) ([]byte, error) {
		calls = append(calls, args[0])
		if args[0] == "devices" {
			return []byte(`{"keyboards":[{"main":true,"active_keymap":"English (UK)","layout":"gb,us"}]}`), nil
		}
		return []byte(`[]`), nil
	})
	defer restore()
	var frames []wm.Frame
	s := newWatchState(func(f wm.Frame) { frames = append(frames, f) }, func(wm.FrameKind) bool { return true })
	s.refresh(s.event("activelayout>>keyboard,English (UK)"))
	if !reflect.DeepEqual(calls, []string{"devices"}) || len(frames) != 1 || frames[0].KeyboardLayout != "English (UK)" {
		t.Fatal(calls, frames)
	}
	for _, event := range []string{"monitoraddedv2>>1,DP-1,test", "monitorremoved>>DP-1", "configreloaded>>"} {
		if s.event(event) != refreshAll {
			t.Fatal(event)
		}
	}
	if s.event("activewindowgarbage>>abc") != 0 {
		t.Fatal("prefix collision")
	}
}

// Hyprland reports the transient "ERROR" active_keymap while a keyboard's xkb
// state is mid-transition (a virtual device flapping, as dictation does), and no
// further activelayout event follows once it settles. Publishing it would latch
// the bar on "ERROR" forever, so a refresh that resolves only to the sentinel
// must publish nothing and leave the last-good layout standing.
func TestKeyboardErrorSentinelIsNotPublished(t *testing.T) {
	restore := stubCtl(t, func(args ...string) ([]byte, error) {
		return []byte(`{"keyboards":[{"main":true,"active_keymap":"ERROR","layout":"us"}]}`), nil
	})
	defer restore()
	var frames []wm.Frame
	s := newWatchState(func(f wm.Frame) { frames = append(frames, f) }, func(wm.FrameKind) bool { return true })
	s.refresh(s.event("activelayout>>keyboard,ERROR"))
	if len(frames) != 0 {
		t.Fatalf("ERROR sentinel published: %+v", frames)
	}
}

// Hyprland's width and height are the mode's pixels; the seam's are the logical
// rectangle the output covers, the space window geometry and an absolute
// pointer use. A quarter-turn lays the output on its side; the mode string
// keeps the physical size for the display editor.
func TestMonitorOutputsReportLogicalSize(t *testing.T) {
	outputs := monitorOutputs([]hyprMonitor{
		{Name: "eDP-1", Width: 2880, Height: 1800, Scale: 1.5, RefreshRate: 120},
		{Name: "DP-1", Width: 2560, Height: 1440, Scale: 1.25, Transform: 1, X: 1920, RefreshRate: 60},
		{Name: "DP-2", Width: 1920, Height: 1080, Scale: 1, Transform: 2, RefreshRate: 60},
		{Name: "DP-3", Width: 1920, Height: 1080},
	}, true)
	want := [][2]int{{1920, 1200}, {1152, 2048}, {1920, 1080}, {1920, 1080}}
	for i, o := range outputs {
		if o.Width != want[i][0] || o.Height != want[i][1] {
			t.Errorf("%s logical size = %dx%d, want %dx%d", o.Name, o.Width, o.Height, want[i][0], want[i][1])
		}
	}
	if outputs[0].Mode != "2880x1800@120" || outputs[1].X != 1920 {
		t.Errorf("eDP-1 mode = %q, DP-1 x = %d; want the physical mode and the logical position kept", outputs[0].Mode, outputs[1].X)
	}
}

// Every Hyprland client carries its place, tiled or floating, so one at the
// layout origin is still placed.
func TestDecodeWindowsMarksPlaced(t *testing.T) {
	wins := decodeWindows([]byte(`[{"address":"0xa","monitor":0,"floating":false,"at":[0,0],"size":[800,600],"workspace":{"id":1,"name":"1"}},{"address":"0xb","monitor":0,"workspace":{"id":1,"name":"1"}}]`), nil)
	if len(wins) != 2 || !wins[0].Placed || wins[0].X != 0 || wins[0].Width != 800 {
		t.Fatalf("tiled window at the origin = %+v, want placed", wins)
	}
	if wins[1].Placed {
		t.Fatalf("a client without a place = %+v, want unplaced", wins[1])
	}
}

func TestBluetoothMediaKeyboardHotplug(t *testing.T) {
	var devices string
	defer stubCtl(t, func(args ...string) ([]byte, error) {
		return []byte(devices), nil
	})()
	var layouts []string
	s := newWatchState(func(f wm.Frame) {
		layouts = append(layouts, f.KeyboardLayout)
	}, func(k wm.FrameKind) bool { return k == wm.FrameKeyboard })

	const other = `{"name":"hotkeys","active_keymap":"English (US)"},`
	const typing = `{"name":"typing","layout":"us,ru","main":true,"active_keymap":"Russian"}`
	const connected = `{"name":"typing","layout":"us,ru","active_keymap":"Russian"},{"name":"airpods-(avrcp)","main":true,"active_keymap":"English (US)"}`
	const switched = `{"name":"typing","layout":"us,ru","active_keymap":"English (US)"},{"name":"airpods-(avrcp)","main":true,"active_keymap":"Russian"}`
	step := func(event, keyboards string, want []string) {
		t.Helper()
		devices = `{"keyboards":[` + other + keyboards + `]}`
		s.refresh(s.event(event))
		t.Logf("%s -> %q", event, layouts)
		if !reflect.DeepEqual(layouts, want) {
			t.Fatalf("published %q, want %q", layouts, want)
		}
	}
	initial := []string{"Russian"}
	step("activelayout>>typing,Russian", typing, initial)
	step("activelayout>>airpods-(avrcp),English (US)", connected, initial)
	step("activelayout>>bluez-5.88-(mcs),English (US)", `{"name":"typing","layout":"us,ru","active_keymap":"Russian"},{"name":"bluez-5.88-(mcs)","main":true,"active_keymap":"English (US)"}`, initial)
	step("activelayout>>typing,Russian", typing, initial)
	step("activelayout>>airpods-(avrcp),English (US)", connected, initial)
	step("activelayout>>typing,English (US)", switched, []string{"Russian", "English (US)"})
	step("activelayout>>typing,Russian", typing, []string{"Russian", "English (US)", "Russian"})
}

func TestKeyboardStartupWithMediaControls(t *testing.T) {
	devices := `{"keyboards":[{"name":"AirPods (AVRCP)-1","main":true,"active_keymap":"English (US)"},{"name":"typing","layout":"us,ru","active_keymap":"Russian"}]}`
	defer stubCtl(t, func(args ...string) ([]byte, error) {
		return []byte(devices), nil
	})()
	active, all, name := readKeyboard("")
	if active != "Russian" || name != "typing" || !reflect.DeepEqual(all, []string{"us", "ru"}) {
		t.Fatal(active, all, name)
	}
	devices = `{"keyboards":[{"name":"airpods-(avrcp)","main":true,"active_keymap":"English (US)"}]}`
	if active, _, _ := readKeyboard(""); active != "" {
		t.Fatal(active)
	}
}

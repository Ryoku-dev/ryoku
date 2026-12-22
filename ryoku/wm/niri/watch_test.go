package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	wm "ryoku-wm"
)

// foldEvents runs one or more niri events through the session fold and returns
// every frame the stream would emit for them, so the wiring between an event
// and the frame a consumer sees is pinned without a compositor or a socket.
func foldEvents(t *testing.T, s *session, wants func(wm.FrameKind) bool, events ...map[string]any) []wm.Frame {
	t.Helper()
	var out []wm.Frame
	emit := func(f wm.Frame) { out = append(out, f) }
	for _, ev := range events {
		for name, body := range ev {
			raw, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			s.apply(name, raw, emit, wants)
		}
	}
	return out
}

func allKinds(wm.FrameKind) bool { return true }

func TestOutputFrameUsesConfiguredVRR(t *testing.T) {
	dir := niriHome(t)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := monitorsKdl([]wm.OutputLayout{
		{Name: "DP-1", Enabled: true, VRR: true},
		{Name: "DP-2", Enabled: true, VRR: false},
	})
	if err := os.WriteFile(filepath.Join(dir, "monitors.kdl"), body, 0o644); err != nil {
		t.Fatal(err)
	}

	configured := configuredNiriVRR()
	active := map[string]string{}
	if !outputFrame(niriOutput{Name: "DP-1"}, "", active, true, configured).VRR {
		t.Error("saved on mode read back as off while the link was idle")
	}
	if outputFrame(niriOutput{Name: "DP-2", VRREnabled: true}, "", active, true, configured).VRR {
		t.Error("saved off mode read back as active live state")
	}
	if !outputFrame(niriOutput{Name: "DP-3", VRREnabled: true}, "", active, true, configured).VRR {
		t.Error("output absent from generated config did not fall back to live state")
	}
}

func TestWorkspaceFrameCarriesPerOutputIndex(t *testing.T) {
	s := &session{workspaces: []niriWorkspace{
		{ID: 20, Idx: 3, Output: "eDP-1"},
		{ID: 2, Idx: 1, Output: "eDP-1"},
		{ID: 10, Idx: 2, Output: "eDP-1"},
	}}
	got := map[string]int{}
	for _, workspace := range s.workspaceFrame() {
		got[workspace.ID] = workspace.Index
	}
	want := map[string]int{"2": 1, "10": 2, "20": 3}
	for id, index := range want {
		if got[id] != index {
			t.Errorf("workspace %s index = %d, want %d", id, got[id], index)
		}
	}
}

// The overview state is what gates the backdrop's blur pass, so the fold must
// carry is_open straight onto a FrameOverview and keep it on the session for a
// later connect replay.
func TestFoldOverviewEmitsFrame(t *testing.T) {
	s := &session{}
	frames := foldEvents(t, s, allKinds,
		map[string]any{"OverviewOpenedOrClosed": map[string]any{"is_open": true}},
		map[string]any{"OverviewOpenedOrClosed": map[string]any{"is_open": false}},
	)
	if len(frames) != 2 {
		t.Fatalf("got %d frames, want 2", len(frames))
	}
	if frames[0].Kind != wm.FrameOverview || !frames[0].OverviewOpen {
		t.Errorf("open frame = %+v, want overview/open", frames[0])
	}
	if frames[1].Kind != wm.FrameOverview || frames[1].OverviewOpen {
		t.Errorf("close frame = %+v, want overview/closed", frames[1])
	}
	if s.overview {
		t.Error("session must hold the latest state (closed)")
	}
}

// A narrowed watch that does not ask for the overview kind must not be sent it,
// the same skip every other kind honours.
func TestFoldOverviewSkippedWhenNotWanted(t *testing.T) {
	s := &session{}
	wants := func(k wm.FrameKind) bool { return k == wm.FrameWindows }
	frames := foldEvents(t, s, wants,
		map[string]any{"OverviewOpenedOrClosed": map[string]any{"is_open": true}},
	)
	if len(frames) != 0 {
		t.Fatalf("got %d frames, want none for a watch that skips overview", len(frames))
	}
	if !s.overview {
		t.Error("the session still tracks overview state even when the frame is skipped")
	}
}

func TestWindowEventCarriesProcessID(t *testing.T) {
	s := &session{}
	frames := foldEvents(t, s, allKinds, map[string]any{
		"WindowOpenedOrChanged": map[string]any{
			"window": map[string]any{
				"id":    7,
				"pid":   4242,
				"title": "Terminal",
			},
		},
	})
	if len(frames) == 0 || len(frames[0].Windows) != 1 || frames[0].Windows[0].Pid != 4242 {
		t.Fatalf("window frames = %+v, want pid 4242", frames)
	}
}

// The shell joins a window's workspace to the active workspace carried by its
// output. WorkspaceActivated must refresh both frames or an empty workspace
// switch leaves the output pointing at the workspace just left.
func TestWorkspaceActivationRefreshesOutputWorkspace(t *testing.T) {
	s := &session{
		outputs: []wm.Output{{Name: "DP-1", ActiveWorkspace: "1"}},
		workspaces: []niriWorkspace{
			{ID: 1, Output: "DP-1", IsActive: true, IsFocused: true},
			{ID: 2, Output: "DP-1"},
		},
	}

	frames := foldEvents(t, s, allKinds, map[string]any{
		"WorkspaceActivated": map[string]any{"id": 2, "focused": true},
	})
	if len(frames) != 3 {
		t.Fatalf("activation frames = %+v, want workspace, output and focus", frames)
	}
	if frames[1].Kind != wm.FrameOutputs || len(frames[1].Outputs) != 1 ||
		frames[1].Outputs[0].ActiveWorkspace != "2" {
		t.Fatalf("output frame = %+v, want active workspace 2", frames[1])
	}
}

// Floating geometry is the persistence source after a native move/resize. niri
// reports it output-local, while wm.Window is globally logical, so the output
// origin is added and a layout delta must publish a fresh window frame.
func TestFloatingLayoutChangePublishesGlobalGeometry(t *testing.T) {
	pos := [2]float64{10, 20}
	s := &session{
		outputs:    []wm.Output{{Name: "DP-2", X: 1600, Y: -40}},
		workspaces: []niriWorkspace{{ID: 3, Output: "DP-2"}},
		windows: []niriWindow{{
			ID:          7,
			WorkspaceID: 3,
			IsFloating:  true,
			Layout: niriWindowLayout{
				TileSize:               [2]float64{400, 300},
				WindowSize:             [2]int{392, 292},
				TilePosInWorkspaceView: &pos,
			},
		}},
	}

	frames := foldEvents(t, s, allKinds, map[string]any{
		"WindowLayoutsChanged": map[string]any{
			"changes": []any{[]any{7, map[string]any{
				"tile_size":                  []float64{701.6, 521.6},
				"window_size":                []int{694, 514},
				"tile_pos_in_workspace_view": []float64{100.4, 180.6},
				"window_offset_in_tile":      []float64{4, 4},
			}}},
		},
	})
	if len(frames) != 1 || frames[0].Kind != wm.FrameWindows || len(frames[0].Windows) != 1 {
		t.Fatalf("layout delta frames = %+v, want one window frame", frames)
	}
	got := frames[0].Windows[0]
	if got.X != 1704 || got.Y != 145 || got.Width != 694 || got.Height != 514 {
		t.Errorf("floating client geometry = (%d,%d %dx%d), want (1704,145 694x514)", got.X, got.Y, got.Width, got.Height)
	}
}

// A window niri places is placed whether it floats or tiles, with the same
// output-origin conversion; a tiled window niri gives no place (26.04 reports
// null for every tiled window) carries its size and no position, and a window
// placed at the layout origin still reads as placed.
func TestWindowFramePlacesOnlyWhatNiriPlaces(t *testing.T) {
	tiled := [2]float64{816, 16}
	corner := [2]float64{0, 0}
	s := &session{
		outputs:    []wm.Output{{Name: "DP-1", X: 0, Y: 0}, {Name: "DP-2", X: 1600, Y: -40}},
		workspaces: []niriWorkspace{{ID: 1, Output: "DP-1"}, {ID: 3, Output: "DP-2"}},
		windows: []niriWindow{
			{ID: 1, WorkspaceID: 3, IsFocused: true, Layout: niriWindowLayout{
				WindowSize: [2]int{768, 968}, TilePosInWorkspaceView: &tiled, WindowOffsetInTile: [2]float64{4, 4},
			}},
			{ID: 2, WorkspaceID: 3, FocusTimestamp: niriTimestamp{Secs: 9}, Layout: niriWindowLayout{
				WindowSize: [2]int{776, 968}, PosInScrollingLayout: &[2]int{2, 1},
			}},
			{ID: 3, WorkspaceID: 1, IsFloating: true, FocusTimestamp: niriTimestamp{Secs: 8}, Layout: niriWindowLayout{
				WindowSize: [2]int{480, 360}, TilePosInWorkspaceView: &corner,
			}},
		},
	}
	got := map[string]wm.Window{}
	for _, w := range s.windowFrame() {
		got[w.ID] = w
	}
	if w := got["1"]; !w.Placed || w.Floating || w.X != 2420 || w.Y != -20 || w.Width != 768 || w.Height != 968 {
		t.Errorf("placed tiled window = %+v, want placed at (2420,-20) 768x968", w)
	}
	if w := got["2"]; w.Placed || w.X != 0 || w.Y != 0 || w.Width != 776 || w.Height != 968 || w.Column != 2 || w.Row != 1 {
		t.Errorf("unplaced tiled window = %+v, want its size, column 2 and no place", w)
	}
	if w := got["3"]; !w.Placed || w.X != 0 || w.Y != 0 {
		t.Errorf("floating window at the origin = %+v, want placed at (0,0)", w)
	}
}

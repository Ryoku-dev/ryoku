package main

import (
	"encoding/json"
	"testing"
)

func TestWallpaperLayoutPersistenceAndOutputIsolation(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	w := newWallSurface()
	left := wallpaperLayout{Mode: "collage", PrimaryID: 1, Gap: 8, Tree: &layoutNode{Type: "split", Direction: "v", Ratio: .4,
		A: &layoutNode{Type: "leaf", ID: 1, Image: "/one.png"}, B: &layoutNode{Type: "leaf", ID: 2, Image: "/two.png"}}}
	right := wallpaperLayout{Mode: "centered", Size: 320, Color: "#112233"}
	if err := w.setLayout("left", left); err != nil {
		t.Fatal(err)
	}
	if err := w.setLayout("right", right); err != nil {
		t.Fatal(err)
	}
	loaded := loadLayouts()
	if loaded["left"].Tree.B.Image != "/two.png" || loaded["right"].Size != 320 {
		t.Fatalf("layouts not retained: %#v", loaded)
	}
	w.showOutput("left", "/new.png", "Cover", nil, false, false, videoClip{})
	var frame wallFrame
	w.mu.Lock()
	wire, err := json.Marshal(wallFrame{Default: w.def, Outputs: w.outputs, Layouts: w.layouts})
	w.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(wire, &frame); err != nil {
		t.Fatal(err)
	}
	if frame.Layouts["left"].Tree.A.Image != "/one.png" || frame.Layouts["right"].Mode != "centered" {
		t.Fatalf("wall switch lost layout: %#v", frame.Layouts)
	}
	left.Mode = "off"
	if err := w.setLayout("left", left); err != nil {
		t.Fatal(err)
	}
	if got := loadLayouts()["left"]; got.Mode != "off" || got.Tree.B.Image != "/two.png" {
		t.Fatalf("disabled layout lost edits: %#v", got)
	}
}

func TestWallpaperLayoutRejectsInvalidTree(t *testing.T) {
	for _, layout := range []wallpaperLayout{
		{Mode: "collage"},
		{Mode: "collage", Tree: &layoutNode{Type: "split", Direction: "v", Ratio: 1, A: &layoutNode{Type: "leaf", ID: 1}, B: &layoutNode{Type: "leaf", ID: 2}}},
		{Mode: "collage", Tree: &layoutNode{Type: "split", Direction: "h", Ratio: .5, A: &layoutNode{Type: "leaf", ID: 1}, B: &layoutNode{Type: "leaf", ID: 1}}},
	} {
		if validateLayout(layout) == nil {
			t.Fatalf("accepted invalid layout: %#v", layout)
		}
	}
}

func TestWallpaperLayoutRPC(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	d := &daemon{surface: newWallSurface()}
	req := &request{ID: 1, Method: "wall.layout.set", Params: json.RawMessage(`{"output":"DP-1","layout":{"mode":"centered","size":240,"shape":"circle","color":"#112233"}}`)}
	if res := d.dispatchRequest(req); res.Error != nil {
		t.Fatal(res.Error.Message)
	}
	req.Method = "wall.layout.get"
	req.Params = json.RawMessage(`{"output":"DP-1"}`)
	res := d.dispatchRequest(req)
	if res.Error != nil {
		t.Fatal(res.Error.Message)
	}
	value := res.Result.(map[string]interface{})["layout"].(wallpaperLayout)
	if value.Mode != "centered" || value.Size != 240 {
		t.Fatalf("unexpected layout: %#v", value)
	}
	req.Method = "wall.layout.set"
	req.Params = json.RawMessage(`{"output":"DP-2","layout":{"mode":"collage","tree":{"t":"split","d":"v","r":2}}}`)
	if res := d.dispatchRequest(req); res.Error == nil {
		t.Fatal("invalid layout accepted")
	}
}

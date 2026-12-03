package ui

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

func TestStoreZoomPlacementKeepsImageEdgesAccessible(t *testing.T) {
	source, viewport := image.Pt(400, 200), image.Pt(202, 202)
	origin, scale, pan := storeZoomPlacement(source, viewport, 1, f32.Pt(200, -200))
	if scale != .5 || origin != f32.Pt(1, 51) || pan != (f32.Point{}) {
		t.Fatalf("fit origin=%v scale=%v pan=%v", origin, scale, pan)
	}
	origin, scale, pan = storeZoomPlacement(source, viewport, 4, f32.Pt(1000, -1000))
	if scale != 2 || pan != f32.Pt(299, -99) || origin != f32.Pt(0, -198) {
		t.Fatalf("zoomed origin=%v scale=%v pan=%v", origin, scale, pan)
	}
	origin, _, pan = storeZoomPlacement(source, viewport, 4, f32.Pt(-1000, 1000))
	if pan != f32.Pt(-299, 99) || origin != f32.Pt(-598, 0) {
		t.Fatalf("opposite edge origin=%v pan=%v", origin, pan)
	}
	_, _, pan = storeZoomPlacement(source, viewport, 1, pan)
	if pan != (f32.Point{}) {
		t.Fatalf("zooming out must recenter: %v", pan)
	}
}

func TestStorePreviewZoomBoundsAndInvalidation(t *testing.T) {
	wake := 0
	v := RyostoreView{invalidate: func() { wake++ }}
	v.adjustPreviewZoom(.5)
	if wake != 0 {
		t.Fatal("zoom below fit should not request another frame")
	}
	v.adjustPreviewZoom(2)
	v.adjustPreviewZoom(4)
	v.adjustPreviewZoom(2)
	if v.previewZoom != 4 || wake != 2 {
		t.Fatalf("zoom=%v invalidations=%d", v.previewZoom, wake)
	}
	v.adjustPreviewZoom(.01)
	if v.previewZoom != 1 || wake != 3 {
		t.Fatalf("zoom=%v invalidations=%d", v.previewZoom, wake)
	}
}

func TestStorePreviewDragAndResizeClamp(t *testing.T) {
	var router input.Router
	var ops op.Ops
	v := RyostoreView{previewZoom: 2, previewCache: map[string]storeCachedPreview{
		storePreviewKey("image", false): {image: paint.NewImageOp(image.NewRGBA(image.Rect(0, 0, 400, 200)))},
	}}
	gtx := layout.Context{Ops: &ops, Source: router.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(202, 202))}
	frame := func() {
		ops.Reset()
		v.zoomPreview(gtx, nil, "image")
		router.Frame(&ops)
	}
	frame()
	router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Position: f32.Pt(100, 100), Buttons: pointer.ButtonPrimary})
	frame()
	router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(180, 150), Buttons: pointer.ButtonPrimary})
	frame()
	if v.previewPan.X <= 0 || v.previewPan.Y != 0 {
		t.Fatalf("drag should move the cropped axis only: %v", v.previewPan)
	}
	gtx.Constraints = layout.Exact(image.Pt(500, 100))
	frame()
	if v.previewPan.X != 0 || v.previewPan.Y != 0 {
		t.Fatalf("resized viewport should clamp to centred image: %v", v.previewPan)
	}
}

func TestEscapeClosesStoreViewerAndResetsZoom(t *testing.T) {
	v := NewRyostoreView(nil, nil)
	v.previewFull, v.previewZoom, v.previewPan = true, 3, f32.Pt(40, 20)
	a := &App{view: viewRyostore, ryostoreView: v, selectedID: "preserved"}
	var router input.Router
	var ops op.Ops
	frame := func() {
		ops.Reset()
		gtx := layout.Context{Ops: &ops, Source: router.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(800, 600))}
		a.shortcuts(gtx)
		router.Frame(&ops)
	}
	frame()
	router.Queue(key.Event{Name: key.NameEscape, State: key.Press})
	frame()
	if v.previewFull || v.previewZoom != 1 || v.previewPan != (f32.Point{}) || a.selectedID != "preserved" {
		t.Fatalf("escape did not close only the viewer: full=%t zoom=%v pan=%v selected=%q", v.previewFull, v.previewZoom, v.previewPan, a.selectedID)
	}
}

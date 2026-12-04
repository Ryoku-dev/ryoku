package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

func TestPreferencesWheelReachesScrollableContent(t *testing.T) {
	a := storefrontFixture(t)
	a.detailList.Axis = layout.Vertical
	var router input.Router
	var ops op.Ops
	frame := func() {
		ops.Reset()
		gtx := layout.Context{Ops: &ops, Source: router.Source(), Now: time.Now(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(600, 240))}
		a.preferences(gtx)
		router.Frame(&ops)
	}
	frame()
	router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(200, 100), Scroll: f32.Pt(0, 400)})
	frame()
	if a.detailList.Position.First == 0 && a.detailList.Position.Offset == 0 {
		t.Fatal("wheel input did not reach the preferences list")
	}
}

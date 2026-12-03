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
	"gioui.org/widget"
)

func TestStoreRowLabelCentersNaturalHeight(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale}}
		row := gtx.Dp(30)
		gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(180), row))
		height := gtx.Dp(13)
		baseline := gtx.Dp(3)
		dims := storeRowLabel(gtx, func(gtx layout.Context) layout.Dimensions {
			if gtx.Constraints.Min.Y != 0 {
				t.Fatalf("scale %v: label forced to row height %d", scale, gtx.Constraints.Min.Y)
			}
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, height), Baseline: baseline}
		})
		wantBaseline := row - (row-height)/2 - height + baseline
		if dims.Size.Y != row || dims.Baseline != wantBaseline {
			t.Fatalf("scale %v: row height/baseline = %d/%d, want %d/%d", scale, dims.Size.Y, dims.Baseline, row, wantBaseline)
		}
	}
}

func TestStoreCategoryLongLabelKeepsRowClickable(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5} {
		var router input.Router
		var ops op.Ops
		var click widget.Clickable
		a := &App{view: viewRyostore, theme: newTheme()}
		a.reducedMotion.Value = true
		frame := func() bool {
			ops.Reset()
			gtx := layout.Context{Ops: &ops, Source: router.Source(), Now: time.Unix(1, 0), Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale}, Constraints: layout.Constraints{Max: image.Pt(int(180*scale), int(200*scale))}}
			clicked := click.Clicked(gtx)
			dims := a.storeCategoryRow(gtx, &click, "long", "A very long category name that must stay on one line", 3, true)
			if dims.Size.Y != gtx.Dp(30) {
				t.Fatalf("scale %v: row height = %d, want %d", scale, dims.Size.Y, gtx.Dp(30))
			}
			router.Frame(&ops)
			return clicked
		}
		frame()
		pos := f32.Pt(30*scale, 15*scale)
		router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Position: pos, Buttons: pointer.ButtonPrimary})
		frame()
		router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: pos})
		if !frame() {
			t.Fatalf("scale %v: category did not accept a click in its row", scale)
		}
	}
}

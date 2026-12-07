package shell

import (
	"image"
	"testing"

	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/protocol"
)

// a page whose List draws the height it is given, or nothing
type listedPage struct {
	env.Page
	height int
}

func (page listedPage) List(gtx layout.Context, _ *env.Env) look.ListDimensions {
	return look.ListDimensions{Dimensions: layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, page.height)}}
}

func TestAnEmptyListLeavesNoVeinAndKeepsTheFootDown(t *testing.T) {
	stage := newStage(t, image.Pt(1440, 900))
	shell, e := stage.shell, stage.shell.environment()
	size := image.Pt(264, 836)
	window, err := headless.NewWindow(size.X, size.Y)
	if err != nil {
		t.Fatalf("headless renderer: %v", err)
	}
	defer window.Release()
	metric := unit.Metric{PxPerDp: 1, PxPerSp: 1}
	geometry := resolveSidebar(layout.Context{Metric: metric}, size, 0)
	if geometry.listVein < 0 {
		t.Fatal("the window leaves the list no room, so there is no vein to look for")
	}

	draw := func(height int) (vein bool, foot image.Rectangle) {
		var bar sidebar
		var ops op.Ops
		var router input.Router
		gtx := layout.Context{Ops: &ops, Now: stage.now, Source: router.Source(), Metric: metric, Constraints: layout.Exact(size)}
		ground := e.Theme.Planes().Side
		paint.Fill(&ops, ground)
		bar.Layout(gtx, shell, e, listedPage{Page: shell.inbox, height: height}, 0)
		router.Frame(&ops)
		if err := window.Frame(&ops); err != nil {
			t.Fatal(err)
		}
		pixels := image.NewRGBA(image.Rectangle{Max: size})
		if err := window.Screenshot(pixels); err != nil {
			t.Fatal(err)
		}
		at := pixels.RGBAAt(size.X/2, geometry.listVein)
		vein = at.R != ground.R || at.G != ground.G || at.B != ground.B
		for _, node := range router.AppendSemantics(nil) {
			// the row itself, not the words drawn inside it
			if bounds := node.Desc.Bounds; node.Desc.Label == look.Title(protocol.TabSettings) && bounds.Dx()*bounds.Dy() > foot.Dx()*foot.Dy() {
				foot = node.Desc.Bounds
			}
		}
		return vein, foot
	}

	if vein, _ := draw(geometry.list.Dy()); !vein {
		t.Fatal("a list that draws rows has no vein over it")
	}
	vein, foot := draw(0)
	if vein {
		t.Error("an empty list still draws its vein between the groups and the foot")
	}
	if foot.Max.Y != size.Y {
		t.Errorf("the foot's Settings stands at %v, want it at the sidebar's foot", foot)
	}
}

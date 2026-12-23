package kit

import (
	"image"
	"image/color"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/design"
)

func TestLiftZoomsInLithicAloneAndRests(t *testing.T) {
	for _, style := range []design.Style{design.Lithic, design.Material} {
		clock, th := newMotionClock(t), designTheme(style)
		var lift Lift
		var zoom float32
		at := func(at time.Duration, hovered bool) {
			clock.frame(at, image.Pt(200, 200), func(gtx layout.Context) {
				lift.Layout(gtx, th, hovered, false, color.NRGBA{R: 200, A: 255}, func(gtx layout.Context, z float32) layout.Dimensions {
					zoom = z
					return layout.Dimensions{Size: image.Pt(100, 100)}
				})
			})
		}
		at(0, false)
		if zoom != 1 || clock.woke() {
			t.Errorf("%s: a tile at rest is not still: zoom %v", style, zoom)
		}
		for ms := 0; ms <= 1500; ms += 16 {
			at(time.Duration(ms)*time.Millisecond, true)
		}
		if want := design.For(style).Size.PictureZoomRatio; zoom != want || clock.woke() {
			t.Errorf("%s: a hovered tile settles at %v, want %v, and asks for no frame", style, zoom, want)
		}
	}
}

func TestEdgeLightFollowsThePointerAndGoesOut(t *testing.T) {
	clock, th := newMotionClock(t), designTheme(design.Lithic)
	var light EdgeLight
	at := func(at time.Duration) {
		clock.frame(at, image.Pt(1000, 1000), func(gtx layout.Context) {
			light.Layout(gtx, th, image.Rect(300, 300, 600, 600), th.Spec().Corner.Pane)
		})
	}
	move := func(x, y float32) {
		clock.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(x, y)})
	}
	at(0)
	move(250, 400)
	for ms := 10; ms < 500; ms += 16 {
		at(time.Duration(ms) * time.Millisecond)
	}
	if !light.over || light.at != f32.Pt(250, 400) || clock.woke() {
		t.Errorf("a pointer within reach does not light the edge and rest: %+v", light)
	}
	move(20, 20)
	at(510 * time.Millisecond)
	if light.over {
		t.Error("a pointer out of reach still lights the edge")
	}
}

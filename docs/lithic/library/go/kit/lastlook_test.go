package kit

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/design"
)

// An overlay that fades out shows its last open look and takes no press.
func TestClosingOverlaysHoldTheirLook(t *testing.T) {
	for _, style := range []design.Style{design.Material, design.Adwaita, design.Fluent} {
		th := designTheme(style)
		var dialog Dialog
		var popover Popover
		var part Click
		laid, clicks := 0, 0
		content := func(gtx layout.Context) layout.Dimensions {
			laid++
			return part.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: image.Pt(200, 100)}
			})
		}
		for name, overlay := range map[string]struct {
			open *bool
			draw layout.Widget
		}{
			"dialog": {&dialog.Open, func(gtx layout.Context) layout.Dimensions { return dialog.Layout(gtx, th, "", content) }},
			"popover": {&popover.Open, func(gtx layout.Context) layout.Dimensions {
				return popover.LayoutIn(gtx, th, func(layout.Context) layout.Dimensions {
					return layout.Dimensions{Size: image.Pt(40, 20)}
				}, content)
			}},
		} {
			harness := newKeyHarness(t, func(gtx layout.Context) {
				if part.Clicked(gtx) {
					clicks++
				}
				overlay.draw(gtx)
			})
			anim.SetReduce(false)
			at := f32.Pt(300, 300)
			if name == "popover" {
				at = f32.Pt(60, 60)
			}
			step := func() {
				harness.now = harness.now.Add(10*time.Millisecond - time.Second)
				harness.frame(nil)
			}
			press := func() {
				harness.router.Queue(
					pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at},
					pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: at},
				)
				step()
				step()
			}
			*overlay.open = true
			harness.settle()
			clicks = 0
			press()
			if clicks != 1 {
				t.Fatalf("%s %s: a press in the open overlay clicked %d times, want 1", style, name, clicks)
			}
			*overlay.open = false
			laid = 0
			step()
			for range 3 {
				press()
			}
			if laid != 0 || clicks != 1 {
				t.Fatalf("%s %s: fading out it laid its content out %d times and clicked %d more", style, name, laid, clicks-1)
			}
			harness.settle()
			if dialog.visible || popover.visible {
				t.Fatalf("%s %s: never left", style, name)
			}
		}
	}
}

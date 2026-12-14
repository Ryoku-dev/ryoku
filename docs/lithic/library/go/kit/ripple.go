package kit

import (
	"image"
	"image/color"
	"math"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// a quick tap still shows its spread before it fades (Ripple.qml)
const rippleHold = 225 * time.Millisecond

// ripple draws Ripple.qml over a part painted in fill: each press of click spreads from the
// pointer and fades once let go. The click's own history is all its state. Only a style with
// look.ripple shows it; held asks for a still full press, as a preview.
func ripple(gtx layout.Context, th *theme.Theme, click *Click, bounds image.Rectangle, c corners, ink, fill color.NRGBA, held bool) {
	if !th.Spec().Look.Ripple || bounds.Empty() {
		return
	}
	motion := th.Spec().Motion
	area := clip.Outline{Path: partPath(gtx, th, bounds, c)}.Op().Push(gtx.Ops)
	defer area.Pop()
	plane := over(fill, under(gtx, th))
	wash := func(strength float32) color.NRGBA {
		return palette.SRGBAlpha(ink, plane, th.Spec().Alpha.PressFill*strength)
	}
	if held || anim.Reduced() && click.Pressed() {
		paint.Fill(gtx.Ops, wash(1))
		return
	}
	if anim.Reduced() {
		return
	}
	for _, press := range click.History() {
		strength := float32(1)
		if !press.End.IsZero() {
			fade := press.End
			if least := press.Start.Add(rippleHold); fade.Before(least) {
				fade = least
			}
			strength = 1 - float32(gtx.Now.Sub(fade))/float32(motion.RippleFade)
			if strength <= 0 {
				continue
			}
			gtx.Execute(op.InvalidateCmd{})
		}
		strength = min(strength, 1)
		grown := float32(1)
		if run := float32(gtx.Now.Sub(press.Start)) / float32(motion.RippleGrow); run < 1 {
			grown = anim.Bezier(motion.Curve, max(run, 0))
			gtx.Execute(op.InvalidateCmd{})
		}
		at := press.Position
		if at == (image.Point{}) {
			at = bounds.Min.Add(bounds.Size().Div(2))
		}
		x := float64(max(at.X-bounds.Min.X, bounds.Max.X-at.X))
		y := float64(max(at.Y-bounds.Min.Y, bounds.Max.Y-at.Y))
		radius := math.Hypot(x, y) * float64(.2+1.05*grown)
		if grown >= 1 {
			paint.Fill(gtx.Ops, wash(strength))
			continue
		}
		// four discs stand in for the gradient's soft rim
		for _, share := range [4]float64{1, .94, .87, .8} {
			r := int(math.Ceil(radius * share))
			paint.FillShape(gtx.Ops, wash(strength/4), clip.Ellipse{Min: at.Sub(image.Pt(r, r)), Max: at.Add(image.Pt(r, r))}.Op(gtx.Ops))
		}
	}
}

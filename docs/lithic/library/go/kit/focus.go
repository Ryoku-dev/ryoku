package kit

import (
	"image"
	"image/color"
	"time"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// transitionValue runs a tint (hover, focus, a colour) between 0 and 1 on the style's curve.
func transitionValue(gtx layout.Context, th *theme.Theme, tween *anim.Tween, on bool, in, out time.Duration) float32 {
	return curveValue(gtx, tween, on, in, out, th.Spec().Motion.CurveTint)
}

// moveValue is transitionValue for a size or a place, which runs on its own curve.
func moveValue(gtx layout.Context, th *theme.Theme, tween *anim.Tween, on bool, in, out time.Duration) float32 {
	return curveValue(gtx, tween, on, in, out, th.Spec().Motion.CurveMove)
}

func curveValue(gtx layout.Context, tween *anim.Tween, on bool, in, out time.Duration, curve [4]float32) float32 {
	tween.Curve = curve
	if on {
		tween.Duration = in
		tween.Set(gtx, 1)
	} else {
		tween.Duration = out
		tween.Set(gtx, 0)
	}
	return tween.Value(gtx)
}

func hoverValue(gtx layout.Context, th *theme.Theme, tween *anim.Tween, hovered bool) float32 {
	return transitionValue(gtx, th, tween, hovered && gtx.Source.Enabled(), th.Motion.HoverIn, th.Motion.HoverOut)
}

func focusValue(gtx layout.Context, th *theme.Theme, tween *anim.Tween, keyboardFocused bool) float32 {
	return transitionValue(gtx, th, tween, keyboardFocused && gtx.Source.Enabled(), th.Motion.FocusIn, th.Motion.FocusOut)
}

// disabledInk fades ink for a disabled control. Gio blends in linear light and
// the Hub (Qt) in sRGB, so the fade is solved with palette.SRGBAlpha over the
// ground to land where Qt's blend does. An ink that is already translucent
// keeps its share: the two alphas multiply. Pass plain inks, never one already
// solved; faintInk carries a faint ink and the disabled fade together.
func disabledInk(gtx layout.Context, th *theme.Theme, ink color.NRGBA) color.NRGBA {
	if !gtx.Source.Enabled() {
		return fadedInk(gtx, th, ink)
	}
	return ink
}

// faintInk is ink at the faint share alpha (a hover, press or hatch wash) over
// under, the plane it lies on, solved with palette.SRGBAlpha so Gio's linear
// blend lands on Qt's sRGB one. A disabled control fades it further.
func faintInk(gtx layout.Context, th *theme.Theme, ink, under color.NRGBA, alpha float32) color.NRGBA {
	if !gtx.Source.Enabled() {
		alpha *= th.Spec().Alpha.Disabled
	}
	return palette.SRGBAlpha(ink, under, alpha)
}

// FocusRingAlpha draws the shared focus ring at alpha around a control of
// bounds and cut: the ring stands a gap outside the control and wears its corner.
func FocusRingAlpha(gtx layout.Context, th *theme.Theme, bounds image.Rectangle, cut int, alpha float32) {
	focusRing(gtx, th, bounds, cutCorners(gtx, th, bounds, cut, cut, cut, cut), alpha)
}

// FocusRing draws the shared focus ring.
func FocusRing(gtx layout.Context, th *theme.Theme, bounds image.Rectangle, cut int) {
	FocusRingAlpha(gtx, th, bounds, cut, 1)
}

// focusRing is FocusRing.qml around a part: its box is outset by the gap and the ring's width,
// and each corner grows with it (focusCutGrow in Lithic); a square corner stays square.
func focusRing(gtx layout.Context, th *theme.Theme, bounds image.Rectangle, c corners, alpha float32) {
	size := &th.Spec().Size
	width := max(1, dp(gtx, size.FocusRingWidth))
	outset := dp(gtx, size.FocusRingGap) + width
	grow := float32(outset)
	if !th.Spec().Round {
		grow = float32(dp(gtx, size.FocusCutGrow))
	}
	for index := range c {
		if c[index] > 0 {
			c[index] += grow
		}
	}
	drawRing(gtx, th, bounds.Inset(-outset), c, width, alpha)
}

// insideRing is the ring of a part that fills its place, as a row, a tab or a menu item: a
// layer style draws it just inside the edge, Lithic outside as everywhere.
func insideRing(gtx layout.Context, th *theme.Theme, bounds image.Rectangle, c corners, alpha float32) {
	if !th.Spec().Look.Layer {
		focusRing(gtx, th, bounds, c, alpha)
		return
	}
	drawRing(gtx, th, bounds, c, max(1, dp(gtx, th.Spec().Size.FocusRingWidth)), alpha)
}

func drawRing(gtx layout.Context, th *theme.Theme, ring image.Rectangle, c corners, width int, alpha float32) {
	if alpha <= 0 {
		return
	}
	ink := palette.WithAlpha(th.R.Fg2, min(alpha, 1))
	if th.Spec().Look.Layer {
		ink = shownAt(gtx, th, th.R.Paint(th.Spec().Paint.Focus), min(alpha, 1))
	}
	strokePart(gtx, th, ring, c, width, ink)
}

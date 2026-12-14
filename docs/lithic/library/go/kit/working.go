package kit

import (
	"image"
	"image/color"
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/spatial"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// Working is the waiting mark: Lithic's chamfered seal that turns while a lobe
// wraps inside it, Material's loading shapes, or a ring (workingface.go). It
// stands still when inactive and under reduced motion.
type Working struct {
	Active bool
	Size   unit.Dp
	// Ink is the lobe and Body the seal; zero means sel on field. A plaque
	// passes its own ink and that ink's hover wash.
	Ink, Body color.NRGBA
}

// workingInks returns a plaque's seal inks: its ink for the lobe, the ink's
// hover wash over the plaque's fill for the body
func workingInks(th *theme.Theme, ink, fill color.NRGBA) (lobe, body color.NRGBA) {
	under := fill
	if under.A < 255 {
		under = th.R.Ground
	}
	return ink, palette.SRGBAlpha(ink, under, th.Spec().Alpha.HoverInk)
}

// A small mark can turn in a list for hours, so it shares one slow clock with the sweeping
// progress bar; a large one is looked at and moves smoothly.
const (
	slowTick   = 80 * time.Millisecond
	smoothTick = 33 * time.Millisecond
)

func workStep(size unit.Dp) time.Duration {
	if size < workingShapesFrom {
		return slowTick
	}
	return smoothTick
}

// workTick asks for the clock's next step and returns the one to draw.
func workTick(gtx layout.Context, step time.Duration) time.Time {
	tick := gtx.Now.Truncate(step)
	gtx.Execute(op.InvalidateCmd{At: tick.Add(step)})
	return tick
}

// Layout requests frames only while Active.
func (working Working) Layout(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	size := working.Size
	if size <= 0 {
		size = unit.Dp(th.Spec().Size.IconPlaqueIcon)
	}
	pixels := max(1, gtx.Dp(size))
	ink, body := working.Ink, working.Body
	if ink.A == 0 {
		ink = th.R.Sel
	}
	if body.A == 0 {
		body = th.R.Field
	}
	ink, body = disabledInk(gtx, th, ink), disabledInk(gtx, th, body)
	if face := th.Spec().Look.Working; face != "seal" {
		turning := working.Active && !anim.Reduced()
		if turning {
			gtx.Now = workTick(gtx, workStep(size))
		}
		if face == "shapes" && size >= workingShapesFrom {
			workingShapes(gtx, th, float32(pixels), ink, turning)
		} else {
			workingRing(gtx, th, float32(pixels), ink, turning)
		}
		return layout.Dimensions{Size: gtx.Constraints.Constrain(image.Pt(pixels, pixels))}
	}
	seal := spatial.StillSeal(float64(pixels))
	if working.Active && !anim.Reduced() && th.Spec().Motion.Seal > 0 {
		gtx.Now = workTick(gtx, workStep(size))
		period := int64(th.Spec().Motion.Seal)
		phase := float64(gtx.Now.UnixNano()%period) / float64(period)
		seal = spatial.SealAt(phase, float64(pixels))
	}
	centre := f32.Pt(float32(pixels)/2, float32(pixels)/2)
	turn := op.Affine(f32.Affine2D{}.Rotate(centre, float32(seal.Turn*math.Pi/180))).Push(gtx.Ops)
	fillSpatial(gtx.Ops, seal.Outline, f32.Point{}, body)
	fillSpatial(gtx.Ops, seal.Lobe, f32.Point{}, ink)
	turn.Pop()
	return layout.Dimensions{Size: gtx.Constraints.Constrain(image.Pt(pixels, pixels))}
}

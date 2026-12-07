package kit

import (
	"image"
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/spatial"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
)

// Working is the waiting seal: a chamfered seal that turns while a lobe wraps
// inside it, one loop per tokens.MotionSeal. It stands still when inactive and
// under reduced motion.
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
	return ink, palette.SRGBAlpha(ink, under, tokens.AlphaHoverInk)
}

// Layout requests frames only while Active.
func (working Working) Layout(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	size := working.Size
	if size <= 0 {
		size = tokens.SizeIconPlaqueIcon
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
	seal := spatial.StillSeal(float64(pixels))
	if working.Active && !anim.Reduced() && tokens.MotionSeal > 0 {
		period := int64(tokens.MotionSeal)
		phase := float64(gtx.Now.UnixNano()%period) / float64(period)
		seal = spatial.SealAt(phase, float64(pixels))
		gtx.Execute(op.InvalidateCmd{})
	}
	centre := f32.Pt(float32(pixels)/2, float32(pixels)/2)
	turn := op.Affine(f32.Affine2D{}.Rotate(centre, float32(seal.Turn*math.Pi/180))).Push(gtx.Ops)
	fillSpatial(gtx.Ops, seal.Outline, f32.Point{}, body)
	fillSpatial(gtx.Ops, seal.Lobe, f32.Point{}, ink)
	turn.Pop()
	return layout.Dimensions{Size: gtx.Constraints.Constrain(image.Pt(pixels, pixels))}
}

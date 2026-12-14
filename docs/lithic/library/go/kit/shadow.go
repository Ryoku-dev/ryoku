package kit

import (
	"image"
	"image/color"
	"math"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/design"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// castShadow lays a style's soft shadow under bounds. Gio has no blur, so it is a stack of
// growing rounded planes whose sum follows the blur's bell curve. Each is worked out in linear
// light, where Gio blends. A style without the shadow draws nothing.
func castShadow(gtx layout.Context, th *theme.Theme, bounds image.Rectangle, c corners, shadow design.Shadow, opacity float32) {
	if shadow.Alpha <= 0 || opacity <= 0 || bounds.Empty() {
		return
	}
	blur, drop := shadow.Blur*pxPerDp(gtx), dp(gtx, shadow.Drop)
	bounds = bounds.Add(image.Pt(0, drop))
	// the part covers what lies further in than its own drop
	reach := blur + min(blur, float32(drop)+1)
	layers := min(max(8, int(blur/2)), 28)
	before, last := 1.0, math.MaxInt
	for layer := range layers {
		outset := blur - reach*float32(layer)/float32(layers-1)
		// one plane a pixel is the finest the eye gets
		step := int(math.Round(float64(outset)))
		if step == last {
			continue
		}
		last = step
		cover := .5 * math.Erfc(float64(outset)/(float64(blur)/2*math.Sqrt2))
		through := math.Pow(1-float64(shadow.Alpha*opacity)*cover, 2.2)
		ink := color.NRGBA{A: uint8(math.Round(255 * (1 - through/before)))}
		if ink.A == 0 {
			continue
		}
		before *= 1 - float64(ink.A)/255
		plane := bounds.Inset(-step)
		grown := c
		for index := range grown {
			grown[index] = min(max(0, grown[index]+float32(step)), halfSide(plane))
		}
		fillPart(gtx, th, plane, grown, ink)
	}
}

package kit

import (
	"image"
	"image/color"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// handleBox is where a layer style's handle stands for position, for its ring.
func handleBox(gtx layout.Context, th *theme.Theme, size image.Point, position float32) image.Rectangle {
	wide, tall := dp(gtx, th.Spec().Size.SliderHandleWidth), min(size.Y, dp(gtx, th.Spec().Size.SliderHandleHeight))
	left := int(position*float32(max(0, size.X-wide)) + .5)
	return image.Rect(left, (size.Y-tall)/2, left+wide, (size.Y+tall)/2)
}

// barFace is Material's slider: two bars that stop short of a tall thin handle, and a dot
// where the range ends.
func (s *Slider) barFace(gtx layout.Context, th *theme.Theme, size image.Point, position, held float32) {
	spec, scale := th.Spec(), pxPerDp(gtx)
	width, middle := float32(size.X), float32(size.Y)/2
	wide := spec.Size.SliderHandleWidth * scale
	at := wide/2 + position*max(0, width-wide)
	gap := wide/2 + spec.Size.SliderGap*scale
	thick := spec.Size.SliderTrack * scale
	outer, inner := min(spec.Corner.Slider*scale, thick/2), spec.Size.SliderInnerCorner*scale
	bar := func(x0, x1 float32, c corners, ink color.NRGBA) {
		box := image.Rect(int(x0+.5), int(middle-thick/2+.5), int(x1+.5), int(middle+thick/2+.5))
		for index := range c {
			c[index] = min(c[index], halfSide(box))
		}
		fillPart(gtx, th, box, c, shown(gtx, th, ink))
	}
	bar(0, at-gap, corners{outer, inner, inner, outer}, th.R.Paint(spec.Paint.SliderFill))
	rest := th.R.Paint(spec.Paint.SliderRest)
	if s.Plane.A != 0 && s.Plane == rest {
		rest = th.R.Edge
	}
	bar(at+gap, width, corners{inner, outer, outer, inner}, rest)
	if stop := spec.Size.SliderStop * scale; stop > 0 && width-at-gap >= thick {
		fillDisc(gtx, width-stop*1.5, middle, stop, shown(gtx, th, th.R.Paint(spec.Paint.SliderStop)))
	}
	handle := lerp32(wide, spec.Size.SliderHandlePress*scale, held)
	tall := min(float32(size.Y), spec.Size.SliderHandleHeight*scale)
	fillRound(gtx, at-handle/2, middle-tall/2, at+handle/2, middle+tall/2, handle/2, shown(gtx, th, th.R.Paint(spec.Paint.SliderHandle)))
}

// sliderRim is how dark a knob's edge is: a white knob is lost on a white card without it.
const sliderRim = .3

// knobFace is the slider of Adwaita and Fluent: a thin track under a round knob.
func (s *Slider) knobFace(gtx layout.Context, th *theme.Theme, size image.Point, position, hover, held float32) {
	spec, scale := th.Spec(), pxPerDp(gtx)
	width, middle := float32(size.X), float32(size.Y)/2
	knob := spec.Size.SliderHandleWidth * scale
	at := knob/2 + position*max(0, width-knob)
	thick := spec.Size.SliderTrack * scale
	radius := spec.Corner.Slider * scale
	fillRound(gtx, 0, middle-thick/2, width, middle+thick/2, radius, shown(gtx, th, th.R.Paint(spec.Paint.SliderRest)))
	fillRound(gtx, 0, middle-thick/2, at, middle+thick/2, radius, shown(gtx, th, th.R.Paint(spec.Paint.SliderFill)))

	face := th.R.Paint(spec.Paint.SliderHandle)
	rim := palette.Mix(face, color.NRGBA{A: 255}, sliderRim)
	if spec.Size.SliderKnobInner > 0 {
		rim = over(th.R.Vein, face)
	}
	line := float32(hairline(gtx, th))
	fillDisc(gtx, at, middle, knob, shown(gtx, th, rim))
	fillDisc(gtx, at, middle, knob-2*line, shown(gtx, th, face))
	if inner := spec.Size.SliderKnobInner * scale; inner > 0 {
		fillDisc(gtx, at, middle, inner*lerp32(1+.17*hover, .83, held), shown(gtx, th, th.R.Paint(spec.Paint.SliderKnob)))
	}
}

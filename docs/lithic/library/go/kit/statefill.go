package kit

import (
	"image/color"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// State colours are mixed as Qt mixes them, in sRGB with their own alpha (palette.Paint), and
// shown turns the result into a colour Gio's linear blend lands in the same place.

// shown is a raw colour ready for Gio over the plane the control stands on, faded while the
// control is disabled.
func shown(gtx layout.Context, th *theme.Theme, raw color.NRGBA) color.NRGBA {
	if gtx.Source.Enabled() {
		return shownAt(gtx, th, raw, 1)
	}
	return fadedInk(gtx, th, raw)
}

// shownAt is raw at a share of its strength over the plane the control stands on.
func shownAt(gtx layout.Context, th *theme.Theme, raw color.NRGBA, share float32) color.NRGBA {
	if raw.A == 255 && share >= 1 {
		return raw
	}
	return palette.SRGBAlpha(raw, under(gtx, th), share)
}

// fadedInk is raw on a disabled control. Qt fades the control as one picture, so a layer style
// gets the mix with its plane, opaque, and the part under it does not show through.
func fadedInk(gtx layout.Context, th *theme.Theme, raw color.NRGBA) color.NRGBA {
	share := th.Spec().Alpha.Disabled
	if !th.Spec().Look.Layer || raw.A == 0 {
		return shownAt(gtx, th, raw, share)
	}
	return over(palette.WithAlpha(raw, share), under(gtx, th))
}

// over is the colour raw shows over an opaque plane.
func over(raw, plane color.NRGBA) color.NRGBA {
	share := float32(raw.A) / 255
	raw.A = 255
	return palette.Mix(plane, raw, share)
}

// stateFill is Lithic.stateFill: a filled part takes a share of its ink, a clear one that
// share alone, and a style that fades (Fluent) gives up a share of itself. hover and press run
// from 0 to 1; the press replaces the hover.
func stateFill(th *theme.Theme, base, ink color.NRGBA, hover, press float32) color.NRGBA {
	spec := th.Spec()
	at := func(filled, clear float32) color.NRGBA {
		switch {
		case base.A == 0:
			return palette.WithAlpha(ink, clear)
		case spec.Look.FillShift == "fade":
			return palette.WithAlpha(base, 1-filled)
		case spec.Look.Layer:
			return palette.Mix(base, ink, filled)
		}
		return palette.Mix(base, color.NRGBA{R: 255, G: 255, B: 255, A: 255}, filled)
	}
	fill := tint(base, at(spec.Alpha.HoverFill, spec.Alpha.HoverInk), hover)
	if spec.Alpha.PressFill > 0 {
		fill = tint(fill, at(spec.Alpha.PressFill, spec.Alpha.PressFill), press)
	}
	return fill
}

// tint runs from one raw colour to another; a clear end lends its alpha and not its black.
func tint(from, to color.NRGBA, amount float32) color.NRGBA {
	if from.A == 0 {
		from = color.NRGBA{R: to.R, G: to.G, B: to.B}
	}
	if to.A == 0 {
		to = color.NRGBA{R: from.R, G: from.G, B: from.B}
	}
	return palette.Mix(from, to, amount)
}

// heldFill is how much of a press the fill itself shows: none where a ripple shows it.
func heldFill(th *theme.Theme, press float32) float32 {
	if th.Spec().Look.Ripple {
		return 0
	}
	return press
}

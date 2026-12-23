package kit

import (
	"image"
	"image/color"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// plaqueColors are a button's colours ready to draw. raw and rawInk are its fill and its ink
// before they are solved for Gio, for the ripple over it.
type plaqueColors struct {
	fill, ink, outline color.NRGBA
	stroke             bool
	raw, rawInk        color.NRGBA
}

// plaquePalette is what each kind is painted in at rest (PlaqueRecipe.qml). An icon with no
// words wears the style's icon ink where it has no fill.
func plaquePalette(th *theme.Theme, kind PlaqueKind, iconOnly bool) plaqueColors {
	ink, named := th.R.Paint, &th.Spec().Paint
	switch kind {
	case PlaqueLine:
		return plaqueColors{fill: ink(named.ButtonLine), ink: ink(named.ButtonLineInk), outline: ink(named.ButtonLineStroke), stroke: true}
	case PlaqueTonal:
		return plaqueColors{fill: ink(named.ButtonTonal), ink: ink(named.ButtonTonalInk)}
	case PlaqueQuiet:
		if iconOnly {
			return plaqueColors{ink: ink(named.IconInk)}
		}
		return plaqueColors{ink: ink(named.ButtonQuietInk)}
	case PlaqueOn:
		// a chosen thing: tinted in Lithic, whose accent fills only the one main action
		if !th.Spec().Round {
			return plaqueColors{fill: th.R.Container, ink: th.R.OnContainer}
		}
		return plaqueColors{fill: th.R.Sel, ink: th.R.OnSel}
	case PlaqueDanger:
		return plaqueColors{fill: th.R.Jasper, ink: palette.InkOn(th.R.Jasper)}
	case PlaqueDangerLine:
		return plaqueColors{ink: th.R.Jasper, outline: th.R.Jasper, stroke: true}
	default:
		return plaqueColors{fill: th.R.Gold, ink: th.R.OnGold}
	}
}

// interactivePlaqueColors are the kind's colours under the pointer and held, hover and press
// from 0 to 1.
func interactivePlaqueColors(gtx layout.Context, th *theme.Theme, kind PlaqueKind, iconOnly bool, hover, press float32) plaqueColors {
	colors := plaquePalette(th, kind, iconOnly)
	if !th.Spec().Look.Layer {
		return cutPlaqueColors(gtx, th, kind, colors, min(hover, 1))
	}
	colors.raw, colors.rawInk = stateFill(th, colors.fill, colors.ink, hover, heldFill(th, press)), colors.ink
	if !gtx.Source.Enabled() && th.Spec().Look.Disabled == "tone" {
		// the fill and the ink go grey apart
		plane := under(gtx, th)
		grey := palette.WithAlpha(th.R.Fg, .1)
		if colors.fill.A > 0 {
			colors.raw = grey
		}
		colors.fill = palette.SRGBAlpha(colors.raw, plane, 1)
		colors.ink = over(palette.WithAlpha(th.R.Fg, th.Spec().Alpha.Disabled), over(colors.raw, plane))
		colors.outline = palette.SRGBAlpha(grey, plane, 1)
		return colors
	}
	colors.fill, colors.ink, colors.outline = shown(gtx, th, colors.raw), shown(gtx, th, colors.ink), shown(gtx, th, colors.outline)
	return colors
}

// cutPlaqueColors is Lithic's: a tonal plaque warms with the ink, a clear one takes a wash of
// it and a filled one of white.
func cutPlaqueColors(gtx layout.Context, th *theme.Theme, kind PlaqueKind, colors plaqueColors, hover float32) plaqueColors {
	alpha := &th.Spec().Alpha
	solved := false
	if colors.fill.A > 0 {
		colors.fill = over(colors.fill, under(gtx, th))
	}
	if hover > 0 {
		switch {
		case kind == PlaqueTonal:
			colors.fill = palette.Mix(colors.fill, th.R.Fg, alpha.HoverPlane*hover)
		case colors.fill.A == 0:
			// solved for Qt's sRGB blend; it carries its own fade
			colors.fill = faintInk(gtx, th, colors.ink, under(gtx, th), alpha.HoverFill*hover)
			solved = true
		default:
			colors.fill = palette.Mix(colors.fill, color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}, alpha.HoverFill*hover)
		}
	}
	if !solved {
		colors.fill = disabledInk(gtx, th, colors.fill)
	}
	colors.ink = disabledInk(gtx, th, colors.ink)
	colors.outline = disabledInk(gtx, th, colors.outline)
	return colors
}

// drawPlate draws a button's plane: its fill, its line and the ripple of a press. held shows a
// still press, for a preview.
func drawPlate(gtx layout.Context, th *theme.Theme, click *Click, bounds image.Rectangle, c corners, colors plaqueColors, held bool) {
	fillPart(gtx, th, bounds, c, colors.fill)
	if colors.stroke {
		strokePart(gtx, th, bounds, c, hairline(gtx, th), colors.outline)
	}
	if gtx.Source.Enabled() {
		ripple(gtx, th, click, bounds, c, colors.rawInk, colors.raw, held)
	}
}

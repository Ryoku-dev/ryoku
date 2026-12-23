package kit

import (
	"image/color"
	"math"
	"testing"

	"gioui.org/io/input"
	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/design"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
)

func washToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func washToSRGB(c float64) float64 {
	if c <= 0.0031308 {
		return c * 12.92
	}
	return 1.055*math.Pow(c, 1/2.4) - 0.055
}

// gioOver is what Gio's renderer lands on: ink blended over under in linear
// light, written back to an sRGB framebuffer.
func gioOver(ink, under color.NRGBA) [3]float64 {
	a := float64(ink.A) / 255
	inks, unders := [3]uint8{ink.R, ink.G, ink.B}, [3]uint8{under.R, under.G, under.B}
	var out [3]float64
	for i := range 3 {
		mixed := a*washToLinear(float64(inks[i])/255) + (1-a)*washToLinear(float64(unders[i])/255)
		out[i] = math.Round(255 * washToSRGB(mixed))
	}
	return out
}

// qtOver is what the Hub's Qt Quick scene lands on: the same blend in sRGB.
func qtOver(ink, under color.NRGBA, a float64) [3]float64 {
	inks, unders := [3]uint8{ink.R, ink.G, ink.B}, [3]uint8{under.R, under.G, under.B}
	var out [3]float64
	for i := range 3 {
		out[i] = math.Round(a*float64(inks[i]) + (1-a)*float64(unders[i]))
	}
	return out
}

func assertQtBlend(t *testing.T, name string, painted, ink, under color.NRGBA, a float64) {
	t.Helper()
	got, want := gioOver(painted, under), qtOver(ink, under, a)
	for i := range 3 {
		if math.Abs(got[i]-want[i]) > 1 {
			t.Errorf("%s: Gio lands on %v, Qt on %v", name, got, want)
			return
		}
	}
}

// A kit hover or press wash, painted by Gio over the plane it lies on, lands
// within one level of Qt's sRGB blend of the same ink at the same alpha.
func TestKitWashesMatchQtBlend(t *testing.T) {
	var router input.Router
	for _, dark := range []bool{true, false} {
		th := theme.New(palette.Signature(dark))
		gtx := layout.Context{Source: router.Source()}
		pane := th.R.Paint(th.Spec().Paint.Pane)
		// a clear plaque's hover over the page
		for _, kind := range []PlaqueKind{PlaqueQuiet, PlaqueLine, PlaqueDangerLine} {
			colors := interactivePlaqueColors(gtx, th, kind, false, 1, 0)
			ink := plaquePalette(th, kind, false).ink
			assertQtBlend(t, "plaque hover", colors.fill, ink, pane, float64(tokens.AlphaHoverFill))
		}
		// a segment's hover over the field track, a hatch over a field, a tab press
		assertQtBlend(t, "segment hover", faintInk(gtx, th, th.R.Fg2, th.R.Field, tokens.AlphaHoverFill), th.R.Fg2, th.R.Field, float64(tokens.AlphaHoverFill))
		assertQtBlend(t, "hatch", faintInk(gtx, th, th.R.Fg, th.R.Field, tokens.AlphaHatch), th.R.Fg, th.R.Field, float64(tokens.AlphaHatch))
		assertQtBlend(t, "row press", faintInk(gtx, th, th.R.Fg, th.R.Ground, tokens.AlphaPressRow), th.R.Fg, th.R.Ground, float64(tokens.AlphaPressRow))
		// a disabled control fades over the page, and a faint wash on it fades further
		disabled := gtx.Disabled()
		assertQtBlend(t, "disabled ink", disabledInk(disabled, th, th.R.Fg), th.R.Fg, pane, float64(tokens.AlphaDisabled))
		assertQtBlend(t, "disabled hover", faintInk(disabled, th, th.R.Fg2, th.R.Field, tokens.AlphaHoverFill), th.R.Fg2, th.R.Field, float64(tokens.AlphaHoverFill*tokens.AlphaDisabled))
		if got := disabledInk(gtx, th, th.R.Fg); got != th.R.Fg {
			t.Errorf("enabled ink changed to %v", got)
		}
	}
}

// Lithic's planes are a ladder of tones, so a chosen row, a hover and a press land on Qt's blend
// over the plane they lie on: solved over the ground they lose half their strength on a card.
func TestLithicWashesMatchQtOnEveryPlane(t *testing.T) {
	for _, dark := range []bool{true, false} {
		th := theme.New(palette.Signature(dark))
		accent, press := float64(th.R.Container.A)/255, .10
		hover := .06
		if !dark {
			hover, press = .07, .12
		}
		named := &th.Spec().Paint
		for name, plane := range map[string]color.NRGBA{"side": th.R.Ground, "page": th.R.Stone2, "card": th.R.Slab, "menu": th.R.Stone4} {
			gtx := within(layout.Context{}, th, plane, false)
			sel := th.R.Container
			sel.A = 255
			wash, _, _ := selectionInks(gtx, th)
			assertQtBlend(t, name+" chosen row", wash, sel, plane, accent)
			assertQtBlend(t, name+" chosen chip", shownAt(gtx, th, rawPaint(th, named.ChipOn), 1), sel, plane, accent)
			assertQtBlend(t, name+" theme.Paint", th.Paint(named.RowOn, plane), sel, plane, accent)
			assertQtBlend(t, name+" hover", washed(gtx, th, palette.Roles.Hover, 1), th.R.Fg, plane, hover)
			assertQtBlend(t, name+" press", washed(gtx, th, palette.Roles.Press, 1), th.R.Fg, plane, press)
		}
	}
}

// A row's plane shows one state, as Lithic's RowPlane does: in Material the ripple is the press,
// so a held row's plane keeps only its hover, and keyboard focus lays the style's focus layer.
// Lithic's plane takes the press itself and has no focus layer.
func TestRowFillLeavesThePressToTheRipple(t *testing.T) {
	th := theme.New(palette.Signature(true))
	ink, clear := th.R.Fg, color.NRGBA{}
	th.Design = design.Material
	alpha := th.Spec().Alpha
	if got, want := rowFill(th, clear, ink, 1, 1, 0), rowFill(th, clear, ink, 1, 0, 0); got != want {
		t.Errorf("material held row = %v, want its hover %v: the ripple shows the press", got, want)
	}
	if got, want := rowFill(th, clear, ink, 0, 0, 1), palette.WithAlpha(ink, alpha.FocusFill); got != want || got.A == 0 {
		t.Errorf("material focused row = %v, want %v", got, want)
	}
	th.Design = design.Lithic
	alpha = th.Spec().Alpha
	if got, want := rowFill(th, clear, ink, 1, 1, 0), palette.WithAlpha(ink, alpha.HoverPlane+alpha.PressRow); got != want {
		t.Errorf("lithic held row = %v, want %v", got, want)
	}
	if got := rowFill(th, clear, ink, 0, 0, 1); got.A != 0 {
		t.Errorf("lithic focused row = %v, want no layer", got)
	}
}

// A chosen row lies on its container, so its hover, press and ripple take that container's ink,
// as Material's state layer takes the content colour; an unset ink is the row's own.
func TestPressPlaneTakesTheInkItIsGiven(t *testing.T) {
	th := theme.New(palette.Signature(true))
	th.Design = design.Material
	var plane PressPlane
	if got, want := plane.ink(th), th.R.Paint(th.Spec().Paint.RowInk); got != want {
		t.Errorf("unset ink = %v, want the row ink %v", got, want)
	}
	chosen := th.R.Paint(th.Spec().Paint.RowOnInk)
	plane.Ink = chosen
	if got := plane.ink(th); got != chosen {
		t.Errorf("ink = %v, want the chosen row's %v", got, chosen)
	}
}

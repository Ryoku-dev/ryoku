package ui

import (
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	lpalette "github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	ltheme "github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

type palette struct {
	bg        color.NRGBA
	rail      color.NRGBA
	surface   color.NRGBA
	surface2  color.NRGBA
	raised    color.NRGBA
	line      color.NRGBA
	strong    color.NRGBA
	bright    color.NRGBA
	cream     color.NRGBA
	subtle    color.NRGBA
	dim       color.NRGBA
	faint     color.NRGBA
	bone      color.NRGBA
	inkOnBone color.NRGBA
	accent    color.NRGBA
	accentInk color.NRGBA
	gold      color.NRGBA
	ok        color.NRGBA
	bad       color.NRGBA
}

var desktop = lpalette.ReadDesktop()
var shapeTheme = ltheme.NewFor(desktop, ltheme.WithShaper(appShaper))
var colors = desktopPalette(desktop)

func desktopPalette(d lpalette.Desktop) palette {
	r := d.Roles
	return palette{
		bg: r.Ground, rail: r.Stone1, surface: r.Stone2, surface2: r.Stone3,
		raised: r.Stone4, line: r.Vein, strong: r.Edge, bright: r.Fg,
		cream: r.Fg, subtle: r.Fg2, dim: r.Fg3, faint: r.Fg3,
		bone: r.Sel, inkOnBone: r.OnSel, accent: r.GoldInk,
		accentInk: r.OnGold, gold: r.Gold, ok: r.Jade, bad: r.Jasper,
	}
}

func setDesktop(d lpalette.Desktop) {
	desktop = d
	colors = desktopPalette(d)
	shapeTheme = ltheme.NewFor(d, ltheme.WithShaper(appShaper))
}

func newTheme() *material.Theme {
	th := material.NewTheme()
	th.Shaper = appShaper
	th.Palette.Bg = colors.bg
	th.Palette.Fg = colors.bright
	th.Palette.ContrastBg = colors.bone
	th.Palette.ContrastFg = selectedInk()
	th.Face = font.Typeface("Geologica")
	th.TextSize = unit.Sp(14)
	return th
}

func withAlpha(c color.NRGBA, alpha uint8) color.NRGBA {
	c.A = alpha
	return c
}

func selectedInk() color.NRGBA {
	return colors.inkOnBone
}

func fill(gtx layout.Context, c color.NRGBA) {
	paint.FillShape(gtx.Ops, c, clip.Rect{Max: gtx.Constraints.Max}.Op())
}

func roundedBackground(gtx layout.Context, bg color.NRGBA, radius unit.Dp, content layout.Widget) layout.Dimensions {
	return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Min
		kit.Fill(gtx, shapeTheme, image.Rectangle{Max: size}, gtx.Dp(radius), bg)
		return layout.Dimensions{Size: size}
	}, content)
}

func boxed(gtx layout.Context, bg color.NRGBA, border color.NRGBA, inset unit.Dp, content layout.Widget) layout.Dimensions {
	return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Min
		bounds := image.Rectangle{Max: size}
		kit.Fill(gtx, shapeTheme, bounds, gtx.Dp(6), bg)
		kit.Stroke(gtx, shapeTheme, bounds, gtx.Dp(6), gtx.Dp(1), border)
		return layout.Dimensions{Size: size}
	}, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(inset).Layout(gtx, content)
	})
}

func outlinedBackground(gtx layout.Context, border color.NRGBA, cut unit.Dp, content layout.Widget) layout.Dimensions {
	return layout.Stack{}.Layout(gtx,
		layout.Stacked(content),
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			size := gtx.Constraints.Min
			kit.Stroke(gtx, shapeTheme, image.Rectangle{Max: size}, gtx.Dp(cut), gtx.Dp(1), border)
			return layout.Dimensions{Size: size}
		}),
	)
}

func label(th *material.Theme, size unit.Sp, text string, c color.NRGBA) material.LabelStyle {
	style := material.Label(th, size, text)
	style.Color = c
	return style
}

func mediumLabel(th *material.Theme, size unit.Sp, text string, c color.NRGBA) material.LabelStyle {
	style := label(th, size, text, c)
	style.Font.Weight = font.Medium
	return style
}

func displayLabel(th *material.Theme, size unit.Sp, text string, c color.NRGBA) material.LabelStyle {
	style := label(th, size, text, c)
	style.Font.Typeface = font.Typeface("Geologica")
	style.Font.Weight = font.Medium
	return style
}

func jpLabel(th *material.Theme, size unit.Sp, text string, c color.NRGBA) material.LabelStyle {
	style := label(th, size, text, c)
	style.Font.Typeface = font.Typeface("Noto Sans CJK JP")
	return style
}

type actionStyle struct {
	theme   *material.Theme
	click   *widget.Clickable
	text    string
	primary bool
	Inset   layout.Inset
}

func button(th *material.Theme, click *widget.Clickable, text string, primary bool) actionStyle {
	return actionStyle{theme: th, click: click, text: text, primary: primary,
		Inset: layout.Inset{Top: 9, Bottom: 9, Left: 15, Right: 15}}
}

func (s actionStyle) Layout(gtx layout.Context) layout.Dimensions {
	bg, ink := colors.surface2, colors.cream
	if s.primary {
		bg, ink = colors.gold, colors.accentInk
	}
	if !gtx.Source.Enabled() {
		bg, ink = withAlpha(bg, 110), withAlpha(ink, 150)
	} else if s.click.Pressed() {
		bg = blendColor(bg, ink, 0.16)
	} else if s.click.Hovered() || gtx.Focused(s.click) {
		bg = blendColor(bg, ink, 0.08)
	}
	return s.click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(s.text).Add(gtx.Ops)
		semantic.EnabledOp(gtx.Source.Enabled()).Add(gtx.Ops)
		return roundedBackground(gtx, bg, 6, func(gtx layout.Context) layout.Dimensions {
			return s.Inset.Layout(gtx, mediumLabel(s.theme, 13, s.text, ink).Layout)
		})
	})
}

func blendColor(a, b color.NRGBA, t float64) color.NRGBA {
	mix := func(x, y uint8) uint8 { return uint8(float64(x)*(1-t) + float64(y)*t) }
	return color.NRGBA{R: mix(a.R, b.R), G: mix(a.G, b.G), B: mix(a.B, b.B), A: 255}
}

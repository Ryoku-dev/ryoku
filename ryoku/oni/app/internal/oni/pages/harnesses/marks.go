package harnesses

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/wire"
)

var (
	iconConnected = kit.Icon(symbols.Link)
	iconWired     = kit.Icon(symbols.DeviceHub)
	iconShielded  = kit.Icon(symbols.VerifiedUser)
)

// oniMark is Oni's sign, set in type as the window's rail sets it.
const oniMark = "鬼"

// sign is one of a harness's three marks at one moment.
type sign struct {
	icon  *widget.Icon
	level level
	words string
}

// signs are the three marks of a harness, in the order they are always
// shown: connected, wired to the Gate, shielded.
func signs(h wire.Harness, shield wire.ShieldState) [3]sign {
	return [3]sign{
		{iconConnected, connectedLevel(h), connectedWords(h)},
		{iconWired, wiredLevel(h), wiredWords(h)},
		{iconShielded, shieldLevel(h, shield), shieldWords(h, shield)},
	}
}

// mark draws one sign and lights it once when its level changes, so a
// connect or a wiring that just landed is seen where it shows.
type mark struct {
	was   level
	seen  bool
	flash anim.Tween
}

// ink is the colour a level is drawn in on a plane whose text is strong.
func levelInk(th *theme.Theme, lv level, strong color.NRGBA) color.NRGBA {
	switch lv {
	case levelOn:
		return strong
	case levelWarn:
		return th.R.Stone(palette.Attention)
	}
	return th.R.Fg3
}

func (m *mark) layout(gtx layout.Context, th *theme.Theme, s sign, side unit.Dp, strong color.NRGBA) layout.Dimensions {
	size := gtx.Dp(side)
	m.flash.Duration, m.flash.Ease = 3*th.Motion.Move, anim.EaseChisel
	if !m.seen {
		m.seen, m.was = true, s.level
		m.flash.Set(gtx, 0)
	}
	if s.level != m.was {
		m.was = s.level
		// lit at once, then it fades: the change is the news
		m.flash = anim.Tween{Duration: 3 * th.Motion.Move, Ease: anim.EaseChisel}
		m.flash.Set(gtx, 1)
		m.flash.Set(gtx, 0)
	}
	bounds := image.Rectangle{Max: image.Pt(size, size)}
	if lit := m.flash.Value(gtx); lit > 0 {
		grow := gtx.Dp(4)
		halo := image.Rect(-grow, -grow, size+grow, size+grow)
		kit.Fill(gtx, th, halo, gtx.Dp(th.Cut.Token), palette.WithAlpha(th.R.Sel, .5*lit))
	}
	glyph(gtx, s.icon, side, levelInk(th, s.level, strong))
	if s.level == levelOff {
		strike(gtx, th, size)
	}
	named(gtx, bounds, s.words, "")
	return layout.Dimensions{Size: bounds.Max}
}

// strike crosses an absent mark with one short stroke, so off reads as off
// by its shape and not only by a fainter ink.
func strike(gtx layout.Context, th *theme.Theme, size int) {
	inset := float32(gtx.Dp(2))
	var path clip.Path
	path.Begin(gtx.Ops)
	path.MoveTo(f32.Pt(inset, float32(size)-inset))
	path.LineTo(f32.Pt(float32(size)-inset, inset))
	paint.FillShape(gtx.Ops, th.R.Fg2, clip.Stroke{Path: path.End(), Width: float32(gtx.Dp(1)) * 1.5}.Op())
}

// seal is Oni's sign on the accent: it marks the harness Oni uses, the one
// live thing among the registered ones.
func seal(gtx layout.Context, th *theme.Theme, side unit.Dp) layout.Dimensions {
	size := gtx.Dp(side)
	bounds := image.Rectangle{Max: image.Pt(size, size)}
	kit.Fill(gtx, th, bounds, max(2, size/6), th.R.Sel)
	style := theme.TextStyle{Face: th.T.Mono.Face, Size: unit.Sp(gtx.Metric.PxToSp(size) * .62)}
	style.Line = style.Size
	material := inkOp(gtx.Ops, th.R.OnSel)
	macro := op.Record(gtx.Ops)
	measure := gtx
	measure.Constraints = layout.Constraints{Max: image.Pt(size*2, size*2)}
	drawn := widget.Label{MaxLines: 1}.Layout(measure, th.Shaper, style.Face, style.Size, oniMark, material)
	call := macro.Stop()
	place(gtx, image.Pt((size-drawn.Size.X)/2, (size-drawn.Size.Y)/2), call)
	named(gtx, bounds, i18n.T("Oni runs its asks on this harness."), "")
	return layout.Dimensions{Size: bounds.Max}
}

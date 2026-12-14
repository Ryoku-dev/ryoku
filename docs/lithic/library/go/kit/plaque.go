package kit

import (
	"image"
	"image/color"
	"time"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// PlaqueKind selects the plaque's semantic surface treatment.
type PlaqueKind uint8

const (
	PlaqueGold PlaqueKind = iota
	PlaqueLine
	PlaqueTonal
	PlaqueQuiet
	PlaqueOn
	PlaqueDanger
	PlaqueDangerLine
)

// Plaque is a labelled action.
type Plaque struct {
	Click
	Kind      PlaqueKind
	Icon      *widget.Icon
	Label     string
	Small     bool
	Busy      bool
	Preview   State
	press     anim.Tween
	hover     anim.Tween
	focus     anim.Tween
	lastWidth int
}

// Clicked reports one activation unless the plaque is busy.
func (p *Plaque) Clicked(gtx layout.Context) bool {
	if !p.Busy {
		return p.Click.Clicked(gtx)
	}
	for p.Click.Clicked(gtx) {
	}
	return false
}

// Layout draws the plaque and its interaction states.
func (p *Plaque) Layout(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	height := unit.Dp(th.Spec().Size.PlaqueHeight)
	side := unit.Dp(th.Spec().Size.PlaqueInset)
	iconSize := unit.Dp(th.Spec().Size.PlaqueIcon)
	gap := unit.Dp(th.Spec().Size.PlaqueGap)
	if p.Small {
		height = unit.Dp(th.Spec().Size.PlaqueHeightSmall)
		side = unit.Dp(th.Spec().Size.PlaqueInsetSmall)
		iconSize = unit.Dp(th.Spec().Size.PlaqueIconSmall)
		gap = unit.Dp(th.Spec().Size.PlaqueGapSmall)
	}

	original := gtx
	interaction := gtx
	if p.Busy {
		interaction = interaction.Disabled()
	}
	h := gtx.Dp(height)
	var corner corners
	dims := p.Click.Layout(interaction, func(gtx layout.Context) layout.Dimensions {
		gtx.Source = original.Source
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(p.Label).Add(gtx.Ops)
		semantic.EnabledOp(original.Source.Enabled() && !p.Busy).Add(gtx.Ops)

		pressed := previewTransition(original, th, &p.press, p.Preview, StatePressed, p.Pressed() && !p.Busy, th.Motion.Press, th.Motion.Press)
		sink := int(float32(dp(gtx, th.Spec().Size.ControlPressSink))*pressed + .5)
		hover := previewTransition(original, th, &p.hover, p.Preview, StateHover, p.Hovered() && !p.Busy, th.Motion.HoverIn, th.Motion.HoverOut)
		colors := interactivePlaqueColors(original, th, p.Kind, false, hover, pressed)

		contentGTX := gtx
		contentGTX.Constraints.Min = image.Point{}
		contentGTX.Constraints.Max.Y = h
		record := op.Record(gtx.Ops)
		content := layout.Inset{Left: side, Right: side}.Layout(contentGTX, func(gtx layout.Context) layout.Dimensions {
			var children [3]layout.FlexChild
			count := 0
			if p.Busy {
				children[count] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					lobe, body := workingInks(th, colors.ink, colors.fill)
					return Working{Active: true, Size: iconSize, Ink: lobe, Body: body}.Layout(gtx, th)
				})
				count++
				children[count] = layout.Rigid(layout.Spacer{Width: gap}.Layout)
				count++
			} else if p.Icon != nil {
				children[count] = layout.Rigid(iconLayout(IconIn(th, p.Icon), iconSize, colors.ink))
				count++
				children[count] = layout.Rigid(layout.Spacer{Width: gap}.Layout)
				count++
			}
			children[count] = layout.Rigid(rawText(th, th.T.Label, colors.ink, p.Label))
			count++
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children[:count]...)
		})
		call := record.Stop()

		desiredWidth := max(content.Size.X, dp(gtx, th.Spec().Size.PlaqueWidthMin))
		if p.Busy && p.lastWidth > 0 {
			desiredWidth = p.lastWidth
		}
		size := constrainSize(gtx, image.Pt(desiredWidth, h))
		if !p.Busy {
			p.lastWidth = size.X
		}
		bounds := image.Rectangle{Max: size}
		corner = even(morphCorner(gtx, th, th.Spec().Corner.Button, th.Spec().Corner.ButtonPress, pressed, bounds))
		drawPlate(gtx, th, &p.Click, bounds, corner, colors, p.Preview == StatePressed)
		offset := op.Offset(image.Pt((size.X-content.Size.X)/2, (size.Y-content.Size.Y)/2+sink)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		offset.Pop()
		return layout.Dimensions{Size: size, Baseline: content.Baseline + (size.Y-content.Size.Y)/2 + sink}
	})
	focus := previewTransition(original, th, &p.focus, p.Preview, StateFocus, original.Focused(&p.Click.Clickable), th.Motion.FocusIn, th.Motion.FocusOut)
	focusRing(original, th, image.Rectangle{Max: dims.Size}, corner, focus)
	return dims
}

func previewTransition(gtx layout.Context, th *theme.Theme, tween *anim.Tween, preview, forced State, active bool, in, out time.Duration) float32 {
	if preview == forced {
		return 1
	}
	if forced == StatePressed {
		return moveValue(gtx, th, tween, active, in, out)
	}
	return transitionValue(gtx, th, tween, active, in, out)
}

func exactContext(gtx layout.Context, size image.Point) layout.Context {
	size = constrainSize(gtx, size)
	gtx.Constraints = layout.Exact(size)
	return gtx
}

func constrainSize(gtx layout.Context, size image.Point) image.Point {
	size.X = min(max(0, size.X), gtx.Constraints.Max.X)
	size.Y = min(max(0, size.Y), gtx.Constraints.Max.Y)
	return size
}

func iconLayout(icon *widget.Icon, size unit.Dp, ink color.NRGBA) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if icon == nil {
			return layout.Dimensions{}
		}
		sz := gtx.Dp(size)
		return icon.Layout(exactContext(gtx, image.Pt(sz, sz)), ink)
	}
}

func lerp32(a, b, t float32) float32 {
	return a + (b-a)*t
}

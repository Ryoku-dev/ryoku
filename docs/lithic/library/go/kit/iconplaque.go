package kit

import (
	"image"
	"image/color"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// IconPlaque is a square icon-only plaque with an accessible description.
type IconPlaque struct {
	Click
	Kind        PlaqueKind
	Icon        *widget.Icon
	Description string
	Small       bool
	Busy        bool
	Notch       color.NRGBA
	Preview     State
	press       anim.Tween
	hover       anim.Tween
	focus       anim.Tween
	feel        ride
}

// Clicked reports one activation unless the plaque is busy.
func (p *IconPlaque) Clicked(gtx layout.Context) bool {
	if !p.Busy {
		return p.Click.Clicked(gtx)
	}
	for p.Click.Clicked(gtx) {
	}
	return false
}

// Layout draws the icon plaque.
func (p *IconPlaque) Layout(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	return p.layoutWith(gtx, th, &p.Click)
}

// layoutWith draws the plaque's look while click owns its interaction, so a
// component can expose that click as its own field.
func (p *IconPlaque) layoutWith(gtx layout.Context, th *theme.Theme, click *Click) layout.Dimensions {
	size := unit.Dp(th.Spec().Size.IconPlaque)
	iconSize := unit.Dp(th.Spec().Size.IconPlaqueIcon)
	if p.Small {
		size = unit.Dp(th.Spec().Size.IconPlaqueSmall)
		iconSize = unit.Dp(th.Spec().Size.IconPlaqueIconSmall)
	}
	pixels := gtx.Dp(size)
	original := gtx
	interaction := gtx
	if p.Busy {
		interaction = interaction.Disabled()
	}
	var corner corners
	dims := click.Layout(interaction, func(gtx layout.Context) layout.Dimensions {
		gtx.Source = original.Source
		semantic.Button.Add(gtx.Ops)
		semantic.DescriptionOp(p.Description).Add(gtx.Ops)
		semantic.EnabledOp(original.Source.Enabled() && !p.Busy).Add(gtx.Ops)
		pressed := previewTransition(original, th, &p.press, p.Preview, StatePressed, click.Pressed() && !p.Busy, th.Motion.Press, th.Motion.Press)
		sink := int(float32(dp(gtx, th.Spec().Size.ControlPressSink))*pressed + .5)
		hover := previewTransition(original, th, &p.hover, p.Preview, StateHover, click.Hovered() && !p.Busy, th.Motion.HoverIn, th.Motion.HoverOut)
		bounds := image.Rectangle{Max: constrainSize(gtx, image.Pt(pixels, pixels))}
		corner = even(morphCorner(gtx, th, th.Spec().Corner.IconButton, th.Spec().Corner.IconButtonPress, pressed, bounds))
		colors := interactivePlaqueColors(original, th, p.Kind, true, hover, pressed)
		ink := colors.ink
		drawPlate(gtx, th, click, bounds, corner, colors, p.Preview == StatePressed)
		is := gtx.Dp(iconSize)
		offset := op.Offset(image.Pt((bounds.Dx()-is)/2, (bounds.Dy()-is)/2+sink)).Push(gtx.Ops)
		if p.Busy {
			lobe, body := workingInks(th, ink, colors.fill)
			Working{Active: true, Size: iconSize, Ink: lobe, Body: body}.Layout(exactContext(gtx, image.Pt(is, is)), th)
		} else if p.Icon != nil {
			factor := iconFactor(original, th, &p.feel, click.Hovered() && !p.Busy || p.Preview == StateHover, click.Pressed() && !p.Busy || p.Preview == StatePressed)
			sized(gtx, image.Pt(is, is), factor, func() { IconIn(th, p.Icon).Layout(exactContext(gtx, image.Pt(is, is)), ink) })
		}
		offset.Pop()
		if p.Notch.A > 0 {
			badgeMark(gtx, th, bounds, is, disabledInk(original, th, p.Notch), 1)
		}
		return layout.Dimensions{Size: bounds.Size()}
	})
	focus := previewTransition(original, th, &p.focus, p.Preview, StateFocus, original.Focused(&click.Clickable), th.Motion.FocusIn, th.Motion.FocusOut)
	focusRing(original, th, image.Rectangle{Max: dims.Size}, corner, focus)
	return dims
}

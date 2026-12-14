package kit

import (
	"image"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

var newAddIcon = Icon(symbols.Add)

// NewPlaque is the rail's sole gold action.
type NewPlaque struct {
	Click
	Preview State

	press, hover, focus anim.Tween
}

// Layout draws expanded or compact New state, changing add to close while open.
func (p *NewPlaque) Layout(gtx layout.Context, th *theme.Theme, compact, open bool) layout.Dimensions {
	width, height := dp(gtx, th.Spec().Size.NewPlaqueWidth), dp(gtx, th.Spec().Size.NewPlaqueHeight)
	iconSize := dp(gtx, th.Spec().Size.NewPlaqueIcon)
	if compact {
		width, height = dp(gtx, th.Spec().Size.NewPlaqueWidthCompact), dp(gtx, th.Spec().Size.NewPlaqueHeightCompact)
		iconSize = dp(gtx, th.Spec().Size.NewPlaqueIconCompact)
	}
	var corner corners
	dimensions := p.Click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp("New").Add(gtx.Ops)
		semantic.EnabledOp(gtx.Source.Enabled()).Add(gtx.Ops)
		press := previewTransition(gtx, th, &p.press, p.Preview, StatePressed, p.Pressed() && gtx.Source.Enabled(), th.Motion.Press, th.Motion.Press)
		sink := int(float32(dp(gtx, th.Spec().Size.ControlPressSink))*press + .5)
		bounds := image.Rectangle{Max: gtx.Constraints.Constrain(image.Pt(width, height))}
		hovered := p.Hovered() || p.Preview == StateHover
		hover := hoverValue(gtx, th, &p.hover, hovered)
		corner = even(morphCorner(gtx, th, th.Spec().Corner.Fab, th.Spec().Corner.FabPress, press, bounds))
		if th.Spec().Look.Layer {
			drawPlate(gtx, th, &p.Click, bounds, corner, interactivePlaqueColors(gtx, th, PlaqueGold, false, hover, press), p.Preview == StatePressed)
		} else {
			fillPart(gtx, th, bounds, corner, palette.Mix(th.R.Gold, th.R.OnGold, th.Spec().Alpha.HoverFill*hover))
		}

		icon := newAddIcon
		if open {
			icon = iconClose
		}
		icon = IconIn(th, icon)
		if compact {
			offset := op.Offset(image.Pt((bounds.Dx()-iconSize)/2, (bounds.Dy()-iconSize)/2+sink)).Push(gtx.Ops)
			icon.Layout(exactContext(gtx, image.Pt(iconSize, iconSize)), th.R.OnGold)
			offset.Pop()
		} else {
			contentContext := exactContext(gtx, bounds.Size())
			offset := op.Offset(image.Pt(0, sink)).Push(gtx.Ops)
			layout.Center.Layout(contentContext, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return icon.Layout(exactContext(gtx, image.Pt(iconSize, iconSize)), th.R.OnGold)
					}),
					layout.Rigid(layout.Spacer{Height: unit.Dp(th.Spec().Size.NewPlaqueLabelGap)}.Layout),
					layout.Rigid(rawText(th, th.T.Label, th.R.OnGold, "New")),
				)
			})
			offset.Pop()
		}
		return layout.Dimensions{Size: bounds.Size()}
	})
	focused := gtx.Focused(&p.Click.Clickable) || p.Preview == StateFocus
	focus := focusValue(gtx, th, &p.focus, focused)
	focusRing(gtx, th, image.Rectangle{Max: dimensions.Size}, corner, focus)
	return dimensions
}

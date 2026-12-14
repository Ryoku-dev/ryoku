package kit

import (
	"image"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

var (
	iconExpandMore = Icon(symbols.ExpandMore)
	iconExpandLess = Icon(symbols.ExpandLess)
)

// SplitPlaque joins a primary action and an independent menu action.
type SplitPlaque struct {
	Main, More           Click
	Kind                 PlaqueKind
	Icon                 *widget.Icon
	Label                string
	Open                 bool
	Preview              State
	mainPress, morePress anim.Tween
	mainHover, moreHover anim.Tween
	mainFocus, moreFocus anim.Tween
}

// MainClicked reports a primary-action activation.
func (s *SplitPlaque) MainClicked(gtx layout.Context) bool { return s.Main.Clicked(gtx) }

// MoreClicked reports a menu-action activation.
func (s *SplitPlaque) MoreClicked(gtx layout.Context) bool { return s.More.Clicked(gtx) }

// Layout draws both independently interactive plaque segments.
func (s *SplitPlaque) Layout(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	corner, size := &th.Spec().Corner, &th.Spec().Size
	height := dp(gtx, size.PlaqueHeight)
	gap := dp(gtx, size.SplitPlaqueGap)
	moreWidth := dp(gtx, size.SplitPlaqueMoreWidth)
	// the corners that face the gap open up while the part is under the pointer or open
	shape := func(bounds image.Rectangle, press, facing float32, right bool) corners {
		outer := partCorner(gtx, th, corner.Button, bounds)
		if !th.Spec().Look.Layer {
			outer = morphCorner(gtx, th, corner.Button, corner.ButtonPress, press, bounds)
		}
		inner := morphCorner(gtx, th, corner.SplitInner, corner.SplitInnerPress, facing, bounds)
		if right {
			return corners{inner, outer, outer, inner}
		}
		return corners{outer, inner, inner, outer}
	}

	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gap}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			var plate corners
			dims := s.Main.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				semantic.Button.Add(gtx.Ops)
				semantic.LabelOp(s.Label).Add(gtx.Ops)
				semantic.EnabledOp(gtx.Source.Enabled()).Add(gtx.Ops)
				pressed := previewTransition(gtx, th, &s.mainPress, s.Preview, StatePressed, s.Main.Pressed(), th.Motion.Press, th.Motion.Press)
				sink := int(float32(dp(gtx, size.ControlPressSink))*pressed + .5)
				hover := previewTransition(gtx, th, &s.mainHover, s.Preview, StateHover, s.Main.Hovered(), th.Motion.HoverIn, th.Motion.HoverOut)
				colors := interactivePlaqueColors(gtx, th, s.Kind, false, hover, pressed)

				contentGTX := gtx
				contentGTX.Constraints.Min = image.Point{}
				contentGTX.Constraints.Max.Y = height
				record := op.Record(gtx.Ops)
				content := layout.Inset{Left: unit.Dp(size.PlaqueInset), Right: unit.Dp(size.PlaqueInset)}.Layout(contentGTX, func(gtx layout.Context) layout.Dimensions {
					var children [3]layout.FlexChild
					count := 0
					if s.Icon != nil {
						children[count] = layout.Rigid(iconLayout(IconIn(th, s.Icon), unit.Dp(size.PlaqueIcon), colors.ink))
						count++
						children[count] = layout.Rigid(layout.Spacer{Width: unit.Dp(size.PlaqueGap)}.Layout)
						count++
					}
					children[count] = layout.Rigid(rawText(th, th.T.Label, colors.ink, s.Label))
					count++
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children[:count]...)
				})
				call := record.Stop()
				face := constrainSize(gtx, image.Pt(content.Size.X, height))
				bounds := image.Rectangle{Max: face}
				plate = shape(bounds, pressed, max(hover, pressed), false)
				drawPlate(gtx, th, &s.Main, bounds, plate, colors, s.Preview == StatePressed)
				offset := op.Offset(image.Pt((face.X-content.Size.X)/2, (height-content.Size.Y)/2+sink)).Push(gtx.Ops)
				call.Add(gtx.Ops)
				offset.Pop()
				return layout.Dimensions{Size: face}
			})
			focus := previewTransition(gtx, th, &s.mainFocus, s.Preview, StateFocus, gtx.Focused(&s.Main.Clickable), th.Motion.FocusIn, th.Motion.FocusOut)
			focusRing(gtx, th, image.Rectangle{Max: dims.Size}, plate, focus)
			return dims
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = moreWidth, moreWidth
			var plate corners
			dims := s.More.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				semantic.Button.Add(gtx.Ops)
				semantic.DescriptionOp("More actions").Add(gtx.Ops)
				semantic.EnabledOp(gtx.Source.Enabled()).Add(gtx.Ops)
				pressed := previewTransition(gtx, th, &s.morePress, s.Preview, StatePressed, s.More.Pressed(), th.Motion.Press, th.Motion.Press)
				sink := int(float32(dp(gtx, size.ControlPressSink))*pressed + .5)
				hover := previewTransition(gtx, th, &s.moreHover, s.Preview, StateHover, s.More.Hovered(), th.Motion.HoverIn, th.Motion.HoverOut)
				colors := interactivePlaqueColors(gtx, th, s.Kind, false, hover, pressed)
				bounds := image.Rect(0, 0, moreWidth, height)
				facing := max(hover, pressed)
				if s.Open {
					facing = 1
				}
				plate = shape(bounds, pressed, facing, true)
				drawPlate(gtx, th, &s.More, bounds, plate, colors, s.Preview == StatePressed)
				arrow := iconExpandMore
				if s.Open {
					arrow = iconExpandLess
				}
				iconSize := dp(gtx, size.IconPlaqueIcon)
				offset := op.Offset(image.Pt((moreWidth-iconSize)/2, (height-iconSize)/2+sink)).Push(gtx.Ops)
				arrow.Layout(exactContext(gtx, image.Pt(iconSize, iconSize)), colors.ink)
				offset.Pop()
				return layout.Dimensions{Size: image.Pt(moreWidth, height)}
			})
			focus := previewTransition(gtx, th, &s.moreFocus, s.Preview, StateFocus, gtx.Focused(&s.More.Clickable), th.Motion.FocusIn, th.Motion.FocusOut)
			focusRing(gtx, th, image.Rectangle{Max: dims.Size}, plate, focus)
			return dims
		}),
	)
}

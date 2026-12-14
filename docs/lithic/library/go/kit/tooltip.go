package kit

import (
	"image"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// Tooltip reveals a short description after sustained pointer hover.
type Tooltip struct {
	Preview State

	tag     struct{}
	hovered bool
	since   time.Time
	shown   bool
	enter   anim.Tween
}

// Layout draws widget in flow and the tooltip in the deferred overlay layer.
func (tooltip *Tooltip) Layout(gtx layout.Context, th *theme.Theme, tip string, widget layout.Widget) layout.Dimensions {
	for {
		value, ok := gtx.Event(pointer.Filter{Target: &tooltip.tag, Kinds: pointer.Enter | pointer.Leave})
		if !ok {
			break
		}
		pointerEvent, ok := value.(pointer.Event)
		if !ok {
			continue
		}
		switch pointerEvent.Kind {
		case pointer.Enter:
			tooltip.hovered = true
			tooltip.since = gtx.Now
		case pointer.Leave:
			tooltip.hovered = false
			tooltip.shown = false
		}
	}

	spec := th.Spec()
	dimensions := widget(gtx)
	semantic.DescriptionOp(tip).Add(gtx.Ops)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	area := clip.Rect{Max: dimensions.Size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &tooltip.tag)
	area.Pop()
	pass.Pop()
	preview := tooltip.Preview == StateHover || tooltip.Preview == StateFocus
	if tip == "" || (!tooltip.hovered && !preview) {
		return dimensions
	}
	readyAt := tooltip.since.Add(spec.Motion.TooltipDelay)
	if !preview && gtx.Now.Before(readyAt) {
		gtx.Execute(op.InvalidateCmd{At: readyAt})
		return dimensions
	}
	if !tooltip.shown {
		tooltip.enter = anim.Tween{Duration: spec.Motion.TooltipIn, Curve: spec.Motion.Curve}
		tooltip.enter.Set(gtx, 0)
		tooltip.enter.Set(gtx, 1)
		tooltip.shown = true
	}
	progress := tooltip.enter.Value(gtx)

	tipContext := gtx
	tipContext.Constraints.Min = image.Point{}
	tipContext.Constraints.Max.X = min(gtx.Constraints.Max.X, dp(gtx, spec.Size.TooltipWidthMax))
	tipRecord := op.Record(gtx.Ops)
	tipDimensions := layout.Inset{
		Top: unit.Dp(spec.Size.TooltipPaddingVertical), Bottom: unit.Dp(spec.Size.TooltipPaddingVertical),
		Left: unit.Dp(spec.Size.TooltipPaddingHorizontal), Right: unit.Dp(spec.Size.TooltipPaddingHorizontal),
	}.Layout(tipContext, func(gtx layout.Context) layout.Dimensions {
		label := Label{Style: th.T.Caption, Color: th.R.Paint(spec.Paint.TooltipInk), MaxLines: 1}
		if spec.Look.Layer {
			// a narrow tip wraps its words
			label.MaxLines = 0
		}
		return label.Layout(gtx, th, tip)
	})
	tipCall := tipRecord.Stop()

	viewport := image.Rect(0, -gtx.Constraints.Max.Y, gtx.Constraints.Max.X, gtx.Constraints.Max.Y)
	if tooltip.Preview != StateRest {
		viewport = image.Rectangle{Max: gtx.Constraints.Max}
	}
	anchor := image.Rectangle{Max: dimensions.Size}
	position := placePopover(viewport, anchor, tipDimensions.Size, dp(gtx, spec.Size.TooltipAnchorGap), 0)
	if !spec.Look.Layer {
		position.Y += int(float32(dp(gtx, spec.Size.TooltipTravel)) * (1 - progress))
	}

	overlay := op.Record(gtx.Ops)
	opacity := paint.PushOpacity(gtx.Ops, progress)
	offset := op.Offset(position).Push(gtx.Ops)
	bounds := image.Rectangle{Max: tipDimensions.Size}
	drawOverlay(gtx, th, bounds, spec.Corner.Tooltip, spec.Paint.Tooltip, spec.Paint.TooltipStroke, spec.Shadow.Tooltip, 1)
	tipCall.Add(gtx.Ops)
	offset.Pop()
	opacity.Pop()
	presentOverlay(gtx, overlay.Stop(), tooltip.Preview != StateRest, gtx.Constraints.Max)
	return dimensions
}

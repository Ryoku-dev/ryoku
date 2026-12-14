package kit

import (
	"image"
	"image/color"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/spatial"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// Dialog is a protected, deferred decision surface. With an Origin it grows
// out of the control that opened it and closes back into it; without one, or
// under reduced motion, it rises in place. In a layer style it fades in while it
// grows a little, whatever opened it.
type Dialog struct {
	Open    bool
	Width   unit.Dp
	Opener  any
	Preview State
	// Origin names the control the dialog grows out of; Gio has no link from
	// focus to a control's place, so the host names it.
	Origin *DialogOrigin

	scrimTag, blockerTag, faceTag int
	enter, grow                   anim.Tween
	morph                         travel
	anchored                      bool
	wasOpen, visible              bool
	closed                        bool
	slabRect                      image.Rectangle
	focusState                    overlayFocus
	focusPending                  bool
	last                          lastLook
}

// DialogOrigin is the control a dialog grows out of: its rectangle in the
// space the dialog lays out in (where Dialog.Layout runs, usually the window),
// its cut in pixels and its fill, transparent for a clear control. Lay the
// control out through Layout, or set Bounds, Cut and Fill by hand for a
// control drawn elsewhere.
type DialogOrigin struct {
	Bounds image.Rectangle
	Cut    int
	Fill   color.NRGBA

	picture op.CallOp
	drawn   time.Time
	hidden  bool
}

// Layout lays the control w out as the origin. at is where the current
// offset lies in the dialog's space. While the dialog has grown out of it the
// control stays hidden in place, still holding its input and focus, and the
// dialog draws its picture over the face as it wipes away.
func (o *DialogOrigin) Layout(gtx layout.Context, at image.Point, cut int, fill color.NRGBA, w layout.Widget) layout.Dimensions {
	record := op.Record(gtx.Ops)
	dimensions := w(gtx)
	call := record.Stop()
	o.Bounds = image.Rectangle{Min: at, Max: at.Add(dimensions.Size)}
	o.Cut, o.Fill, o.picture, o.drawn = cut, fill, call, gtx.Now
	if o.hidden {
		opacity := paint.PushOpacity(gtx.Ops, 0)
		call.Add(gtx.Ops)
		opacity.Pop()
	} else {
		call.Add(gtx.Ops)
	}
	return dimensions
}

// Dismiss closes the dialog and returns focus to its opener.
func (d *Dialog) Dismiss(gtx layout.Context) {
	d.Open = false
	if d.Opener != nil {
		gtx.Execute(key.FocusCmd{Tag: d.Opener})
	}
}

func (d *Dialog) beginExit(gtx layout.Context, th *theme.Theme) {
	d.Dismiss(gtx)
	d.wasOpen = false
	d.startClose(gtx, th)
}

func (d *Dialog) startClose(gtx layout.Context, th *theme.Theme) {
	if d.anchored {
		d.morph.run(gtx, 0, th.Spec().Motion.Morph)
		return
	}
	d.enter.Duration = th.Spec().Motion.DialogOut
	d.enter.Curve = th.Spec().Motion.Curve
	d.enter.Set(gtx, 0)
}

// canGrow reports whether the dialog may grow out of its origin: a control of
// a plaque's scale, not a whole panel
func (d *Dialog) canGrow(gtx layout.Context, th *theme.Theme) bool {
	if d.Origin == nil || d.Preview != StateRest || anim.Reduced() || th.Spec().Look.Layer {
		return false
	}
	bounds := d.Origin.Bounds
	return !bounds.Empty() && bounds.Dx() <= dp(gtx, th.Spec().Size.DialogWidth) && bounds.Dy() <= dp(gtx, th.Spec().Size.PlaqueHeight*4)
}

// Layout draws a title, body, and start-aligned action row above a swallowing scrim.
func (d *Dialog) Layout(gtx layout.Context, th *theme.Theme, title string, body layout.Widget, actions ...layout.Widget) layout.Dimensions {
	window := gtx.Constraints.Max
	spec := th.Spec()
	layered, motion := spec.Look.Layer, &spec.Motion
	opening := d.Open && (!d.wasOpen || !d.visible)
	closing := !d.Open && d.wasOpen
	if opening {
		// reopened while it shuts, so it turns round from where it is
		reopening := d.visible && d.anchored
		d.visible = true
		d.closed = false
		d.focusPending = d.Preview == StateRest
		if !reopening {
			d.anchored = d.canGrow(gtx, th)
			d.morph.snap(0)
		}
		if d.anchored {
			d.morph.run(gtx, 1, th.Spec().Motion.Morph)
		} else {
			d.morph.snap(1)
			d.enter = anim.Tween{Duration: motion.DialogIn, Curve: motion.Curve}
			d.grow = anim.Tween{Duration: motion.DialogIn, Curve: motion.CurveOpen}
			if layered {
				d.enter.Duration, d.enter.Curve = motion.Effects, motion.CurveTint
			}
			d.enter.Set(gtx, 0)
			d.enter.Set(gtx, 1)
			d.grow.Set(gtx, 0)
			d.grow.Set(gtx, 1)
		}
	}
	if closing {
		d.startClose(gtx, th)
		if d.Opener != nil {
			gtx.Execute(key.FocusCmd{Tag: d.Opener})
		}
	}
	d.wasOpen = d.Open
	if !d.visible {
		d.slabRect = image.Rectangle{}
		return layout.Dimensions{Size: window}
	}

	if d.Open {
		for {
			value, ok := gtx.Event(pointer.Filter{Target: &d.scrimTag, Kinds: pointer.Press})
			if !ok {
				break
			}
			press, ok := value.(pointer.Event)
			if ok && !press.Position.Round().In(d.slabRect) {
				d.beginExit(gtx, th)
			}
		}
	} else {
		for {
			if _, ok := gtx.Event(pointer.Filter{Target: &d.blockerTag, Kinds: pointer.Press | pointer.Release}); !ok {
				break
			}
		}
	}
	for {
		if _, ok := gtx.Event(pointer.Filter{Target: &d.faceTag, Kinds: pointer.Press | pointer.Release}); !ok {
			break
		}
	}

	progress := float32(1)
	t := 1.0
	if d.anchored {
		t = d.morph.value(gtx)
	} else {
		progress = d.enter.Value(gtx)
	}
	settled := !d.Open && (d.anchored && t <= 0 && !d.morph.moving() || !d.anchored && progress <= 0)
	if settled && !d.anchored {
		d.visible = false
		d.closed = true
		d.slabRect = image.Rectangle{}
		return layout.Dimensions{Size: window}
	}
	morphing := d.anchored && t < 1
	m := 1.0
	if d.anchored {
		m = morphEase(t)
	}
	if d.Origin != nil {
		// the opener stays hidden in place until the card has come back into it
		d.Origin.hidden = d.anchored && !settled
	}

	margin := dp(gtx, th.Spec().Size.DialogMargin)
	dialogWidth := d.Width
	if dialogWidth <= 0 {
		dialogWidth = unit.Dp(th.Spec().Size.DialogWidth)
	}
	width := min(gtx.Dp(dialogWidth), max(0, window.X-2*margin))
	padding := dp(gtx, th.Spec().Size.DialogPadding)
	innerWidth := max(0, width-2*padding)
	maxInnerHeight := max(0, window.Y-2*margin-2*padding)

	insideContext := overlayContentContext(gtx)
	if layered {
		insideContext = within(insideContext, th, th.R.Paint(spec.Paint.Dialog), false)
	}
	if d.Open {
		d.focusState = overlayFocus{parent: overlayFocusOf(gtx)}
		insideContext.Values[overlayFocusValue] = &d.focusState
	} else if !d.anchored {
		insideContext = insideContext.Disabled()
	}
	insideContext.Constraints.Min = image.Pt(innerWidth, 0)
	insideContext.Constraints.Max = image.Pt(innerWidth, maxInnerHeight)
	// title, body and actions show in turn, clipped at full contrast, never faded
	reveal := func(start float64, w layout.Widget) layout.Widget {
		if !morphing {
			return w
		}
		return func(gtx layout.Context) layout.Dimensions {
			shown := spatial.Revealed(m, start)
			record := op.Record(gtx.Ops)
			dimensions := w(gtx)
			call := record.Stop()
			if height := int(float64(dimensions.Size.Y)*shown + .5); height > 0 {
				area := clip.Rect{Max: image.Pt(dimensions.Size.X, height)}.Push(gtx.Ops)
				offset := op.Offset(image.Pt(0, int(float64(dp(gtx, th.Spec().Size.DialogExitTravel))*(1-shown)+.5))).Push(gtx.Ops)
				call.Add(gtx.Ops)
				offset.Pop()
				area.Pop()
			}
			return dimensions
		}
	}
	titleStyle := th.T.Sentence
	if layered {
		titleStyle = th.T.Section
	}
	children := make([]layout.FlexChild, 0, 5)
	if title != "" {
		children = append(children,
			layout.Rigid(reveal(0.53, func(gtx layout.Context) layout.Dimensions {
				return Label{Style: titleStyle, Color: th.R.Paint(spec.Paint.DialogTitle), MaxLines: 2}.Layout(gtx, th, title)
			})),
			layout.Rigid(layout.Spacer{Height: unit.Dp(th.Spec().Size.DialogTitleGap)}.Layout),
		)
	}
	children = append(children, layout.Rigid(reveal(0.63, body)))
	if len(actions) > 0 {
		children = append(children,
			layout.Rigid(layout.Spacer{Height: unit.Dp(th.Spec().Size.DialogActionsGap)}.Layout),
			layout.Rigid(reveal(0.74, func(gtx layout.Context) layout.Dimensions {
				row := make([]layout.FlexChild, 0, len(actions)*2-1)
				for index, action := range actions {
					if index > 0 {
						row = append(row, layout.Rigid(layout.Spacer{Width: unit.Dp(th.Spec().Size.DialogActionGap)}.Layout))
					}
					row = append(row, layout.Rigid(action))
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Spacing: layout.SpaceStart}.Layout(gtx, row...)
			})),
		)
	}
	inside := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
	var insideDimensions layout.Dimensions
	var insideCall op.CallOp
	if layered {
		insideDimensions, insideCall = d.last.layout(insideContext, d.Open, inside)
	} else {
		insideRecord := op.Record(gtx.Ops)
		insideDimensions = inside(insideContext)
		insideCall = insideRecord.Stop()
	}
	if d.Open {
		// a dialog that opened with nothing inside it focused hands focus to
		// its first control once the content has had a frame to take it; a
		// growing card's controls are not drawn yet, so it waits until it lands
		if d.focusPending && !opening && !morphing {
			d.focusPending = false
			if !d.focusState.within && d.focusState.first != nil {
				gtx.Execute(key.FocusCmd{Tag: d.focusState.first})
			}
		}
		// Escape is read after the content, so an open menu or a Search with
		// text inside the dialog takes it first
		for {
			value, ok := gtx.Event(key.Filter{Name: key.NameEscape})
			if !ok {
				break
			}
			if keyEvent, ok := value.(key.Event); ok && keyEvent.State == key.Press {
				d.beginExit(gtx, th)
			}
		}
	}
	height := min(window.Y-2*margin, insideDimensions.Size.Y+2*padding)
	height = max(0, height)
	x := (window.X - width) / 2
	baseY := (window.Y - height) / 2
	y := baseY
	if !d.anchored && !layered {
		travel := dp(gtx, th.Spec().Size.DialogEnterTravel)
		if !d.Open {
			travel = dp(gtx, th.Spec().Size.DialogExitTravel)
		}
		y += int(float32(travel) * (1 - progress))
	}
	d.slabRect = image.Rect(x, y, x+width, y+height)

	overlay := op.Record(gtx.Ops)
	opacity := paint.PushOpacity(gtx.Ops, min(max(progress, 0), 1))
	overlayBounds := image.Rect(-overlayExtent, -overlayExtent, overlayExtent, overlayExtent)
	if d.Preview != StateRest {
		overlayBounds = image.Rectangle{Max: window}
	}
	catcher := clip.Rect(overlayBounds).Push(gtx.Ops)
	if d.Open {
		event.Op(gtx.Ops, &d.scrimTag)
	} else {
		event.Op(gtx.Ops, &d.blockerTag)
	}
	catcher.Pop()
	scrim := palette.SRGBAlpha(th.R.Scrim, under(gtx, th), 1)
	if d.anchored {
		// the scrim follows the card's progress
		scrimOpacity := paint.PushOpacity(gtx.Ops, float32(0.94*m))
		FillCut(gtx.Ops, overlayBounds, 0, scrim)
		scrimOpacity.Pop()
	} else {
		FillCut(gtx.Ops, overlayBounds, 0, scrim)
	}
	if morphing || settled {
		d.drawFace(gtx, th, m, dp(gtx, spec.Corner.Dialog), insideCall, padding)
	} else {
		offset := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		bounds := image.Rect(0, 0, width, height)
		scale, middle := lerp32(spec.Size.DialogScaleRatio, 1, d.grow.Value(gtx)), f32.Pt(float32(width)/2, float32(height)/2)
		scaled := op.Affine(f32.Affine2D{}.Scale(middle, f32.Pt(scale, scale))).Push(gtx.Ops)
		drawOverlay(gtx, th, bounds, spec.Corner.Dialog, spec.Paint.Dialog, spec.Paint.DialogStroke, spec.Shadow.Dialog, 1)
		contentOffset := op.Offset(image.Pt(padding, padding)).Push(gtx.Ops)
		insideCall.Add(gtx.Ops)
		contentOffset.Pop()
		if layered && !d.Open {
			blockInput(gtx, bounds.Max, &d.blockerTag)
		}
		scaled.Pop()
		offset.Pop()
	}
	opacity.Pop()
	presentOverlay(gtx, overlay.Stop(), d.Preview != StateRest, window)
	if settled {
		// the card is back in the opener: the opener shows again from the next frame
		d.visible = false
		d.closed = true
		d.anchored = false
		d.slabRect = image.Rectangle{}
		if d.Origin != nil {
			d.Origin.hidden = false
		}
		gtx.Execute(op.InvalidateCmd{})
	}
	return layout.Dimensions{Size: window}
}

// drawFace draws the one silhouette between the opener and the card at eased
// progress m: the face, its hairline, the card's content clipped to it and the
// opener's picture wiping away from below. A moving card takes no input.
func (d *Dialog) drawFace(gtx layout.Context, th *theme.Theme, m float64, cut int, content op.CallOp, padding int) {
	origin := d.Origin
	card := d.slabRect
	from := spatial.Face{Box: boxOf(origin.Bounds), Cut: float64(origin.Cut)}
	to := spatial.Face{Box: boxOf(card), Cut: float64(cut)}
	face := spatial.Morph(from, to, m, float64(dp(gtx, th.Spec().Size.MorphBow)))
	path, corner, round := shapeOutline(gtx, th, face.Box, face.Cut, face.Bow, face.Soften)
	fill := origin.Fill
	if fill.A == 0 {
		fill = palette.WithAlpha(th.R.Stone4, 0)
	}
	fillSpatial(gtx.Ops, path, f32.Point{}, palette.Mix(fill, th.R.Stone4, float32(m)))
	innerBox, innerCorners := spatial.Inset(face.Box, corner, float64(max(1, dp(gtx, th.Spec().Size.Hairline))), round)
	inner := spatial.Outline(innerBox, innerCorners, spatial.EvenEdges(face.Bow), face.Soften, round)
	strokeSpatial(gtx.Ops, path, inner, f32.Point{}, palette.WithAlpha(th.R.Vein, float32(m)))

	faceRect := image.Rect(int(face.Left), int(face.Top), int(face.Right+.5), int(face.Bottom+.5))
	area := clip.Rect(faceRect).Push(gtx.Ops)
	offset := op.Offset(card.Min.Add(image.Pt(padding, padding))).Push(gtx.Ops)
	content.Add(gtx.Ops)
	offset.Pop()
	area.Pop()

	if shown := spatial.OpenerShown(m); shown > 0 && origin.drawn.Equal(gtx.Now) {
		bounds := origin.Bounds
		picture := clip.Rect(image.Rect(bounds.Min.X, bounds.Min.Y, bounds.Max.X, bounds.Min.Y+int(float64(bounds.Dy())*shown+.5))).Push(gtx.Ops)
		at := op.Offset(bounds.Min).Push(gtx.Ops)
		origin.picture.Add(gtx.Ops)
		at.Pop()
		picture.Pop()
	}

	blocker := clip.Rect(faceRect).Push(gtx.Ops)
	event.Op(gtx.Ops, &d.faceTag)
	blocker.Pop()
}

func boxOf(rect image.Rectangle) spatial.Box {
	return spatial.Box{Left: float64(rect.Min.X), Top: float64(rect.Min.Y), Right: float64(rect.Max.X), Bottom: float64(rect.Max.Y)}
}

// Closed reports one completed close transition.
func (d *Dialog) Closed() bool {
	if !d.closed {
		return false
	}
	d.closed = false
	return true
}

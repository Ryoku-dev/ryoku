package widgets

import (
	"image"
	"math"
	"os"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
)

// The wheel's step on X11, where every notch arrives as 10 and nothing else
// tells a notch from a glide: 48 dp a notch, the app's own lists' step.
const (
	x11Notch   = 10
	x11NotchDp = 48
	// scrollLimit is any distance a list can still travel.
	scrollLimit = 1 << 30
)

var scrollOnX11 = os.Getenv("WAYLAND_DISPLAY") == ""

// List is a layout.List that moves as far as the rest of the app does for
// the same turn of the wheel or stroke on the touchpad. The window reports a
// wheel or a touchpad in the desktop's units, which are dp, but a bare
// layout.List moves that many pixels, so on a scaled screen it moved less
// than the finger did: 75% of it at 4/3, half of it at 2x. List takes the
// wheel itself and moves PxPerDp pixels for each unit, as the app's Scroller
// does. Its rows keep the input they had: they are laid out over its area,
// so a press and a screen reader's look find a row first.
type List struct {
	layout.List
	tag      struct{}
	fraction float32
}

// ScrollStep is how many pixels a wheel or touchpad report of delta moves a
// list at pixelsPerDp.
func ScrollStep(delta, pixelsPerDp float32) float32 {
	if scrollOnX11 {
		notches := float32(math.Round(float64(delta / x11Notch)))
		if notches != 0 && float32(math.Abs(float64(delta-notches*x11Notch))) <= .5 {
			return notches * x11NotchDp * pixelsPerDp
		}
	}
	return delta * pixelsPerDp
}

// Layout lays the list out as layout.List does.
func (l *List) Layout(gtx layout.Context, count int, element layout.ListElement) layout.Dimensions {
	l.wheel(gtx)
	// the list's own gesture is given no input, so a wheel report is moved
	// here once and not again in pixels; its rows get the window's input back
	source := gtx.Source
	macro := op.Record(gtx.Ops)
	dims := l.List.Layout(gtx.Disabled(), count, func(gtx layout.Context, index int) layout.Dimensions {
		gtx.Source = source
		return element(gtx, index)
	})
	call := macro.Stop()
	// the rows lie inside this area, so the wheel reaches it through them,
	// and what the list cannot take goes on to whatever holds it
	area := clip.Rect(image.Rectangle{Max: dims.Size}).Push(gtx.Ops)
	event.Op(gtx.Ops, &l.tag)
	call.Add(gtx.Ops)
	area.Pop()
	// how far it can go is known only once it is laid out, and the next
	// report is shared out by what is asked for now
	gtx.Event(l.filter(l.reach()))
	return dims
}

// reach is how far the list can still travel each way, as it now lies.
func (l *List) reach() pointer.ScrollRange {
	var reach pointer.ScrollRange
	if l.Position.First > 0 || l.Position.Offset > 0 {
		reach.Min = -scrollLimit
	}
	if l.Position.BeforeEnd {
		reach.Max = scrollLimit
	}
	return reach
}

func (l *List) filter(reach pointer.ScrollRange) pointer.Filter {
	filter := pointer.Filter{Target: &l.tag, Kinds: pointer.Scroll}
	if l.Axis == layout.Horizontal {
		filter.ScrollX = reach
	} else {
		filter.ScrollY = reach
	}
	return filter
}

// wheel moves the list by the wheel and touchpad reports since the last frame.
func (l *List) wheel(gtx layout.Context) {
	// what arrived was shared out by the reach asked for after the last
	// layout; asking with none here adds nothing to it
	filter := l.filter(pointer.ScrollRange{})
	for {
		raw, ok := gtx.Event(filter)
		if !ok {
			return
		}
		e, ok := raw.(pointer.Event)
		if !ok || e.Kind != pointer.Scroll {
			continue
		}
		delta := e.Scroll.Y
		if l.Axis == layout.Horizontal {
			delta = e.Scroll.X
		}
		if delta == 0 {
			continue
		}
		if delta < 0 {
			l.Position.BeforeEnd = true
		}
		total := l.fraction + ScrollStep(delta, gtx.Metric.PxPerDp)
		whole := int(total)
		l.fraction = total - float32(whole)
		l.Position.Offset += whole
	}
}

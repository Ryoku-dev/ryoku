package widgets

import (
	"image"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
)

// originsKey is where a window leaves its Origins for the controls laid out
// inside it. A page that is drawn without a window (a bench, a render) finds
// nothing and its dialogs rise in place.
const originsKey = "oni.origins"

// press is one primary press in the window's space, and the frame that read it.
type press struct {
	at    image.Point
	frame time.Time
	ok    bool
}

// pressed reports a press that starts a click: the mouse's primary button,
// or any touch.
func pressed(e pointer.Event) bool {
	return e.Source != pointer.Mouse || e.Buttons.Contain(pointer.ButtonPrimary)
}

// Origins is the window's half of growing a dialog out of its opener. Gio
// tells a control where a press landed in the control's own space and tells
// nobody where the control is, so the window keeps the last press in its own
// space and each control's own click keeps the same press in its own: the
// difference is where the control stands.
type Origins struct {
	frame uint64
	now   time.Time
	size  image.Point
	last  press
	live  []*Anchor
}

func originsOf(gtx layout.Context) *Origins {
	o, _ := gtx.Values[originsKey].(*Origins)
	return o
}

// Layout draws content, which must be everything the window shows including
// the dialogs, in the space the dialogs lay out in. Over it all lies an
// area that reads the presses and lets them through. Gio lists an area that
// listens for presses as a click target in its semantic tree, so the window
// carries one such target over everything; only Android reads that tree.
func (o *Origins) Layout(gtx layout.Context, content layout.Widget) layout.Dimensions {
	o.frame++
	o.now, o.size = gtx.Now, gtx.Constraints.Max
	o.drain(gtx)

	values := make(map[string]any, len(gtx.Values)+1)
	for key, value := range gtx.Values {
		values[key] = value
	}
	values[originsKey] = o
	inside := gtx
	inside.Values = values
	dimensions := content(inside)
	o.sweep()

	// deferred, so it lies over a dialog's scrim and a press inside a dialog is read too
	record := op.Record(gtx.Ops)
	area := clip.Rect{Max: o.size}.Push(gtx.Ops)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, o)
	pass.Pop()
	area.Pop()
	op.Defer(gtx.Ops, record.Stop())
	return dimensions
}

// drain reads the presses the window's area has been given. It is safe to
// call again within a frame: an event is read once.
func (o *Origins) drain(gtx layout.Context) {
	for {
		value, ok := gtx.Event(pointer.Filter{Target: o, Kinds: pointer.Press})
		if !ok {
			return
		}
		if e, ok := value.(pointer.Event); ok && e.Kind == pointer.Press && pressed(e) {
			o.last = press{at: e.Position.Round(), frame: o.now, ok: true}
		}
	}
}

// sweep lets go of every origin whose control is no longer where the press
// found it: not laid out this frame, another size, or in a window that was
// resized. A dialog that grew out of one then heads for the window's centre.
// An origin stays on the list while it is armed or still easing away.
func (o *Origins) sweep() {
	kept := o.live[:0]
	for _, anchor := range o.live {
		if anchor.armed && (anchor.laid != o.frame || anchor.size != anchor.armSize || o.size != anchor.window) {
			anchor.lose(o.now)
		}
		anchor.origin.Bounds = anchor.rect(o, o.now)
		if anchor.armed || anchor.drift.on {
			kept = append(kept, anchor)
		}
	}
	clear(o.live[len(kept):])
	o.live = kept
}

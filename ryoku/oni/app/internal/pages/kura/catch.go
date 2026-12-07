package kura

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/widget"
)

// catch holds the keyboard for a pane that opens on a field, without
// putting a caret in the field: a caret blinks, and a pane nobody has
// touched must stay still. The first thing typed lands in the field and
// moves the focus there.
type catch struct {
	tag uint8
}

// focus gives the pane the keyboard.
func (c *catch) focus(gtx layout.Context) { gtx.Execute(key.FocusCmd{Tag: &c.tag}) }

// update passes what was typed on to the field, and reports a Return
// pressed before anything was.
func (c *catch) update(gtx layout.Context, into *widget.Editor) (entered bool) {
	for {
		raw, ok := gtx.Event(
			key.FocusFilter{Target: &c.tag},
			key.Filter{Focus: &c.tag, Name: key.NameReturn}, key.Filter{Focus: &c.tag, Name: key.NameEnter},
		)
		if !ok {
			return entered
		}
		switch e := raw.(type) {
		case key.EditEvent:
			into.Insert(e.Text)
			gtx.Execute(key.FocusCmd{Tag: into})
		case key.Event:
			if e.State == key.Press {
				entered = true
			}
		}
	}
}

// add puts the pane's own stop for the keyboard over its area.
func (c *catch) add(gtx layout.Context, size image.Point) {
	area := clip.Rect(image.Rectangle{Max: size}).Push(gtx.Ops)
	event.Op(gtx.Ops, &c.tag)
	area.Pop()
}

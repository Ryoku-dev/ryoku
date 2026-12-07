package models

import (
	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// need is what a form still waits for before its main action can be sent.
// While something is missing the action keeps a visible tonal plate and its
// full-ink label; pressing it takes the reader to the first field that still
// needs input, and one short line beside the form says what is missing.
type need struct {
	pressed bool
}

// reset forgets a press, for when the form opens again.
func (n *need) reset() { n.pressed = false }

// holds reports a press that must wait for input: it moves the keyboard to the
// field that needs it and keeps the line up. missing is empty once the form can
// be sent, and then nothing is held. focus may be nil for a need no text field meets.
func (n *need) holds(gtx layout.Context, missing string, focus func(layout.Context)) bool {
	if missing == "" {
		return false
	}
	n.pressed = true
	if focus != nil {
		focus(gtx)
	}
	return true
}

// said is the line to show: what is missing, once the reader has pressed the
// action, until it is no longer missing.
func (n *need) said(missing string) string {
	if missing == "" {
		n.pressed = false
	}
	if !n.pressed {
		return ""
	}
	return missing
}

// wanted sets the line that says what is missing, in the ink of the form's
// own sentences: it is a step to take, not a failure.
func wanted(gtx layout.Context, th *theme.Theme, words string) layout.Dimensions {
	if words == "" {
		return layout.Dimensions{}
	}
	return wrap(gtx, th, th.T.Detail, th.R.Fg, words)
}

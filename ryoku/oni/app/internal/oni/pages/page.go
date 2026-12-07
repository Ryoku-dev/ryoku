// Package pages defines what a page of the Oni app is and what the window
// hands it each frame. Each page lives in its own directory under this one
// and depends on nothing but this package, conn, widgets and the Lithic kit.
package pages

import (
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/widgets"
)

// Page identifiers, in rail order.
const (
	Overview  = "overview"
	Harnesses = "harnesses"
	Models    = "models"
	Kura      = "kura"
	Approvals = "approvals"
	Activity  = "activity"
	Knowledge = "knowledge"
	Helper    = "helper"
)

// Page is one destination of the rail.
type Page interface {
	// ID is the page's name in a route.
	ID() string
	// Title is the page's name as the reader sees it.
	Title() string
	// Icon is a Material Symbol from the Lithic set, built once and kept.
	Icon() *widget.Icon
	// Layout draws the page in the stage it is given.
	Layout(gtx layout.Context, env *Env) layout.Dimensions
	// Route opens a place inside the page; "" is the page itself.
	Route(sub string)
}

// Filled is a page whose rail tile has a filled icon for when it is the
// current destination.
type Filled interface {
	IconFilled() *widget.Icon
}

// Leaver is a page that holds something it must not keep once it is out of
// sight, such as a revealed secret. The window calls Leave once each time
// the page stops being shown, whatever the reason: another page was chosen,
// Oni was switched off, the link to the daemon was lost, or the window was
// minimised or closed. A place inside the same page is not a leave. The
// call comes on the window's goroutine, before the frame that no longer
// shows the page.
type Leaver interface {
	Leave()
}

// Confirm is a question the window asks before something that cannot be
// taken back.
type Confirm struct {
	Title  string
	Body   string
	Action string
	// Danger words the action as destructive.
	Danger bool
	// Type, when set, is a word the reader types to go ahead.
	Type string
	// Do runs when the reader confirms.
	Do func()
	// From is the control that asked, which the question grows out of when a
	// click on it asked; nil for a question that rises in place. Confirming
	// takes the control's place away from the question, since what is
	// confirmed is usually what removes the control.
	From *widgets.Anchor
}

// Env is what the window hands a page each frame.
type Env struct {
	// Th is the desktop's look right now.
	Th *theme.Theme
	// Conn is the store; Snap is its state for this frame, so every part of
	// a page reads the same moment.
	Conn *conn.Store
	Snap conn.Snapshot
	// Toast shows a short notice at the foot of the window.
	Toast func(text string)
	// Dialog lays a widget over the whole window for this frame: a page
	// keeps its own kit.Dialog and passes its layout here while it is open.
	Dialog func(overlay layout.Widget)
	// Confirm asks before a step that cannot be taken back.
	Confirm func(question Confirm)
	// Choose asks the desktop's file chooser for one file and hands its path
	// to chosen; unavailable runs when no chooser answers. Nil in a window
	// that has none.
	Choose func(title string, chosen func(path string), unavailable func())
	// Navigate opens another page, at sub when it is not empty.
	Navigate func(page, sub string)
	// Now is the time to show; a render pins it.
	Now func() time.Time
	// Reduce is true when the reader asked for less motion.
	Reduce bool
}

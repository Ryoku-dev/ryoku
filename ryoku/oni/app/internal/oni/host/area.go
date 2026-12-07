// Package host sets Oni's pages in the Ryoni window: the Oni place, its
// Overview and Activity under Oni's switch, and Oni's setting pages that
// open from Settings, with their dialogs drawn over the whole window.
package host

import (
	"image"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/pages/registry"
	"ryoku/oni/app/internal/oni/widgets"
)

// Pages are the names of the pages the area lists, in its order; a route
// may name these alone.
func Pages() []string {
	return []string{pages.Overview, pages.Harnesses, pages.Models, pages.Kura, pages.Approvals, pages.Activity, pages.Knowledge, pages.Helper}
}

// Area is the Oni destination of the window, an env.Page.
type Area struct {
	store *conn.Store
	// navigate shows a route of the area through the window's history; nil
	// opens it in place
	navigate func(route string)

	// listed pages first, then the pages only a route opens
	pages   []pages.Page
	listed  int
	current int
	sub     string
	// present is the page the reader has in front of them, or -1: the one a
	// leave is owed to when it stops being shown
	present int

	header   header
	turnOn   kit.Plaque
	confirm  kit.Confirm
	question pages.Confirm
	// the dialogs the page on the stage asked for this frame
	dialogs []layout.Widget

	// Clock is the time the pages show; nil is the frame's own. A still sets
	// the moment its demo data was made for.
	Clock func() time.Time
}

// New makes the area on the store. navigate pushes an Oni route on the
// window's history; the window answers by calling Open.
func New(store *conn.Store, navigate func(route string)) *Area {
	listed := registry.Rail()
	a := &Area{store: store, navigate: navigate, pages: append(listed, registry.Hidden()...), listed: len(listed), present: -1}
	return a
}

// index finds a page by its route name, or -1.
func (a *Area) index(id string) int {
	for index, page := range a.pages {
		if page.ID() == id {
			return index
		}
	}
	return -1
}

// Open shows a route: "page" or "page/sub". An empty route keeps the page
// shown last; a page the area does not have is the overview. The page hears
// its sub-route even when it is already the one shown.
func (a *Area) Open(route string) {
	route = strings.Trim(strings.TrimSpace(route), "/")
	if route == "" {
		return
	}
	id, sub, _ := strings.Cut(route, "/")
	index := a.index(id)
	if index < 0 {
		index, sub = 0, ""
	}
	a.current, a.sub = index, sub
	a.pages[index].Route(sub)
}

// Route is the place the area shows, as Open reads it.
func (a *Area) Route() string {
	if a.sub == "" {
		return a.pages[a.current].ID()
	}
	return a.pages[a.current].ID() + "/" + a.sub
}

// Page is the id of the page the area shows.
func (a *Area) Page() string { return a.pages[a.current].ID() }

// Title names a page of the area by its id, "" for none.
func (a *Area) Title(id string) string {
	if index := a.index(id); index >= 0 {
		return a.pages[index].Title()
	}
	return ""
}

// Waiting is how many approvals wait for the reader.
func (a *Area) Waiting() int { return len(a.store.Snapshot().Pending) }

// show opens a route through the window's history.
func (a *Area) show(route string) {
	if a.navigate != nil {
		a.navigate(route)
		return
	}
	a.Open(route)
}

// CanBack reports whether Escape would leave a place inside the page.
func (a *Area) CanBack() bool { return a.sub != "" }

// Back leaves the place inside the page for the page itself.
func (a *Area) Back() bool {
	if a.sub == "" {
		return false
	}
	a.show(a.Page())
	return true
}

// showing is the page the reader has in front of them while the area is on
// the stage, or -1. A listed page is shown only while the link is up: under
// the off state, the first reach and the banner of a lost link it is not, so
// a secret it holds goes when the daemon behind it does.
func (a *Area) showing(snap conn.Snapshot) int {
	if a.current < a.listed && snap.Phase != conn.Ready {
		return -1
	}
	return a.current
}

// Attend is told each frame, before anything is drawn, whether the area is
// on the stage. The page that stops being shown, for whatever reason, hears
// Leave once.
func (a *Area) Attend(shown bool) {
	now := -1
	if shown {
		now = a.showing(a.store.Snapshot())
	}
	a.attend(now)
}

// Showing is the id of the page in front of the reader as of the last
// Attend, or "" when none is: the page owed a Leave when it goes.
func (a *Area) Showing() string {
	if a.present < 0 {
		return ""
	}
	return a.pages[a.present].ID()
}

// Hide tells the page shown that it is out of sight: the window was
// minimised or closed. The next frame, if one comes, shows it again.
func (a *Area) Hide() { a.attend(-1) }

func (a *Area) attend(now int) {
	if now == a.present {
		return
	}
	if a.present >= 0 {
		if leaver, ok := a.pages[a.present].(pages.Leaver); ok {
			leaver.Leave()
		}
	}
	if now < 0 {
		// a question asked on a page out of sight must not be answered for it
		a.confirm.Dialog.Open, a.question = false, pages.Confirm{}
		a.dialogs = a.dialogs[:0]
	}
	a.present = now
}

// List draws nothing: the Oni place's pages are tabs in its head and its
// setting pages are rows of Settings.
func (a *Area) List(gtx layout.Context, e *env.Env) look.ListDimensions { return look.ListDimensions{} }

// InPlace says whether the page shown is one of the Oni place's own, shown
// under its head, and not one of the setting pages that open from Settings.
func (a *Area) InPlace() bool {
	id := a.pages[a.current].ID()
	return id == pages.Overview || id == pages.Activity || a.current >= a.listed
}

// Content draws the pane: the Oni place's head over its own pages, then the
// page or the state that stands in for it.
func (a *Area) Content(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Theme.Theme
	snap := a.store.Snapshot()
	full := gtx.Constraints.Max
	a.dialogs = a.dialogs[:0]
	if on, changed := a.header.Toggled(); changed {
		a.setOn(e, on)
	}
	if page, ok := a.header.Chosen(); ok {
		a.show(page)
	}
	if a.turnOn.Clicked(gtx) {
		a.setOn(e, true)
	}
	page := a.pages[a.current]
	pageEnv := &pages.Env{
		Th: th, Conn: a.store, Snap: snap, Reduce: anim.Reduced(),
		Toast:   func(text string) { e.Notify(text) },
		Confirm: func(question pages.Confirm) { a.ask(gtx, question) },
		Choose: func(title string, chosen func(path string), unavailable func()) {
			e.ChooseFiles(title, func(paths []string) {
				if len(paths) > 0 {
					chosen(paths[0])
				}
			}, unavailable)
		},
		Dialog: func(overlay layout.Widget) { a.dialogs = append(a.dialogs, overlay) },
		Navigate: func(page, sub string) {
			if sub == "" {
				a.show(page)
			} else {
				a.show(page + "/" + sub)
			}
		},
		Now: func() time.Time {
			if a.Clock != nil {
				return a.Clock()
			}
			return gtx.Now
		},
	}

	size := gtx.Constraints.Max
	on := snap.Phase != conn.Off
	if snap.Switching {
		on = !on
	}
	head := 0
	if a.InPlace() {
		head = a.header.Layout(gtx, e.Theme, page.ID(), on, snap.Switching).Size.Y
	}
	stage := image.Rect(0, head, size.X, size.Y)
	area := clip.Rect(stage).Push(gtx.Ops)
	defer area.Pop()
	offset := op.Offset(stage.Min).Push(gtx.Ops)
	defer offset.Pop()
	gtx.Constraints = layout.Exact(stage.Size())

	// a page off the list (the gallery) needs no daemon, so it shows whatever the link's state
	if a.current < a.listed {
		switch {
		case snap.Phase == conn.Off:
			a.layoutOff(gtx, th, snap.Switching)
			return layout.Dimensions{Size: full}
		case !snap.Loaded:
			layoutReaching(gtx, th, snap)
			return layout.Dimensions{Size: full}
		}
	}
	top := 0
	if snap.Phase == conn.Lost {
		top = layoutBanner(gtx, th, snap.Problem).Size.Y
	}
	move := op.Offset(image.Pt(0, top)).Push(gtx.Ops)
	gtx.Constraints = layout.Exact(image.Pt(stage.Dx(), max(0, stage.Dy()-top)))
	page.Layout(gtx, pageEnv)
	move.Pop()
	return layout.Dimensions{Size: full}
}

func (a *Area) setOn(e *env.Env, on bool) {
	a.store.SetOn(on, func(err error) {
		if err != nil && e.Notify != nil {
			e.Notify(err.Error())
		}
	})
}

// ask opens the question a page asked, grown out of the control that asked
// it when a press did.
func (a *Area) ask(gtx layout.Context, question pages.Confirm) {
	a.question = question
	widgets.Grow(gtx, &a.confirm.Dialog, question.From)
	a.confirm.SetConfirmationText("")
	a.confirm.Dialog.Open = true
	gtx.Execute(op.InvalidateCmd{})
}

// Overlay draws what the page on the stage laid over the window: its
// dialogs, then the question it asked. It reports whether one is open.
func (a *Area) Overlay(gtx layout.Context, e *env.Env) bool {
	th := e.Theme.Theme
	open := len(a.dialogs) > 0
	for _, dialog := range a.dialogs {
		dialog(gtx)
	}
	a.dialogs = a.dialogs[:0]
	q := a.question
	a.confirm.Danger = q.Danger
	if a.confirm.Layout(gtx, th, q.Title, q.Body, q.Action, q.Type) {
		if q.From != nil {
			q.From.Leave(gtx)
		}
		if q.Do != nil {
			q.Do()
		}
	}
	return open || a.confirm.Dialog.Open
}

// Asking is the question shown now and whether one is.
func (a *Area) Asking() (*kit.Dialog, bool) { return &a.confirm.Dialog, a.confirm.Dialog.Open }

// New starts nothing: the area makes no one new thing.
func (a *Area) New(*env.Env) {}

// NewLabel is empty, so the sidebar shows no New plaque for the area.
func (a *Area) NewLabel() string { return "" }

// Name is the destination's name.
func Name() string { return i18n.T("Oni") }

package shell

import (
	"image"
	"strconv"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/demo"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/pages/registry"
	"ryoku/oni/app/internal/oni/widgets"
)

// uiShell is the window's content: the frame, the rail, the header and the
// page on the stage, with what is drawn over them.
type uiShell struct {
	runtime *runtime
	// rail pages first, then the pages only a route opens
	pages   []pages.Page
	listed  int
	current int
	sub     string

	frame  kit.AppFrame
	rail   rail
	header header
	rise   anim.Rise
	// arrived is false until the page on the stage has had its first frame
	arrived bool
	// present is the page the reader has in front of them, or -1: the one a
	// leave is owed to when it stops being shown
	present int

	// origins knows where the window's presses land, so a dialog can grow
	// out of the control that was pressed to open it
	origins  widgets.Origins
	placards kit.Placard
	confirm  kit.Confirm
	question pages.Confirm
	overlays []layout.Widget
	turnOn   kit.Plaque

	windowAction func(system.Action)
	now          time.Time
	// window is the width of the whole window in pixels, as of the last frame
	window int
}

func newShell(r *runtime, route Route) *uiShell {
	rail := registry.Rail()
	s := &uiShell{runtime: r, pages: append(rail, registry.Hidden()...), listed: len(rail), present: -1}
	s.open(route)
	return s
}

// index finds a page by its route name; an unknown name is the overview.
func (s *uiShell) index(id string) int {
	for index, page := range s.pages {
		if page.ID() == id {
			return index
		}
	}
	return 0
}

// open shows a route. The page hears its sub-route even when it is already
// the one on the stage.
func (s *uiShell) open(route Route) {
	index := s.index(route.Page)
	if index != s.current || !s.arrived {
		s.arrived = false
	}
	s.current, s.sub = index, route.Sub
	s.pages[index].Route(route.Sub)
	s.runtime.hub.Invalidate()
}

// takeOpens shows the places later launches asked for, the newest last, and
// reports whether any arrived so the window can come forward.
func (s *uiShell) takeOpens(opens <-chan string) bool {
	took := false
	for {
		select {
		case route := <-opens:
			s.open(ParseRoute(route))
			took = true
		default:
			return took
		}
	}
}

// Route is the place the window shows.
func (s *uiShell) Route() Route {
	return Route{Page: s.pages[s.current].ID(), Sub: s.sub}
}

func (s *uiShell) toast(text string) {
	s.placards.Push(s.now, text, "")
	s.runtime.hub.Invalidate()
}

func (s *uiShell) ask(gtx layout.Context, question pages.Confirm) {
	s.question = question
	widgets.Grow(gtx, &s.confirm.Dialog, question.From)
	s.confirm.SetConfirmationText("")
	s.confirm.Dialog.Open = true
	s.runtime.hub.Invalidate()
}

// dismiss hears the Escape nothing else used: it closes the topmost thing.
func (s *uiShell) dismiss() bool {
	if s.sub != "" {
		s.open(Route{Page: s.pages[s.current].ID()})
		return true
	}
	return false
}

// shortcuts are the keys that work wherever focus is: Ctrl and a digit
// opens the page at that place in the rail.
func (s *uiShell) shortcuts(gtx layout.Context) {
	filters := make([]key.Filter, 0, s.listed)
	for place := 1; place <= min(s.listed, 9); place++ {
		filters = append(filters, key.Filter{Name: key.Name(strconv.Itoa(place)), Required: key.ModShortcut})
	}
	for {
		raw, ok := gtx.Event(asFilters(filters)...)
		if !ok {
			break
		}
		if pressed, ok := raw.(key.Event); ok && pressed.State == key.Press {
			if place, err := strconv.Atoi(string(pressed.Name)); err == nil && place >= 1 && place <= s.listed {
				s.open(Route{Page: s.pages[place-1].ID()})
			}
		}
	}
}

// showing is the page the reader has in front of them in this state, or -1.
// A page of the rail is shown only while the link is up: under the off
// state, the first reach and the banner of a lost link it is not, so a
// secret it holds goes when the daemon behind it does.
func (s *uiShell) showing(snap conn.Snapshot) int {
	if s.current < s.listed && snap.Phase != conn.Ready {
		return -1
	}
	return s.current
}

// attend notes which page is shown now and tells the one that no longer is.
func (s *uiShell) attend(now int) {
	if now == s.present {
		return
	}
	if s.present >= 0 {
		if leaver, ok := s.pages[s.present].(pages.Leaver); ok {
			leaver.Leave()
		}
	}
	s.present = now
}

// Hide tells the page on the stage that it is out of sight: the window was
// minimised or closed. The next frame, if one comes, shows it again.
func (s *uiShell) Hide() { s.attend(-1) }

// Frame draws one frame of the whole window.
func (s *uiShell) Frame(gtx layout.Context) layout.Dimensions {
	r := s.runtime
	s.now = gtx.Now
	s.window = gtx.Constraints.Max.X
	r.wearDesktop()
	r.store.Drain()
	snap := r.store.Snapshot()
	th := r.theme.Theme
	s.shortcuts(gtx)
	if index, ok := s.rail.Chosen(); ok {
		s.open(Route{Page: s.pages[index].ID()})
	}
	if s.rail.HomeChosen() {
		s.open(Route{Page: pages.Overview})
	}
	if s.header.Closed(gtx) && s.windowAction != nil {
		s.windowAction(system.ActionClose)
	}
	if on, changed := s.header.Toggled(); changed {
		s.setOn(on)
	}
	if s.turnOn.Clicked(gtx) {
		s.setOn(true)
	}
	if r.proveKura && snap.Phase == conn.Ready {
		// the demo was asked for an open Kura: this window proves the passphrase as a person would
		r.proveKura = false
		r.store.KuraUnlock(demo.Passphrase, "", nil)
	}
	s.attend(s.showing(snap))

	return s.origins.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return s.layoutWindow(gtx, th, snap)
	})
}

// layoutWindow is the frame, the rail, the work pane and what stands over
// them, in the space the dialogs lay out in.
func (s *uiShell) layoutWindow(gtx layout.Context, th *theme.Theme, snap conn.Snapshot) layout.Dimensions {
	r := s.runtime
	s.overlays = s.overlays[:0]
	env := &pages.Env{
		Th: th, Conn: r.store, Snap: snap,
		Toast: s.toast, Reduce: anim.Reduced(),
		Confirm:  func(question pages.Confirm) { s.ask(gtx, question) },
		Dialog:   func(overlay layout.Widget) { s.overlays = append(s.overlays, overlay) },
		Navigate: func(page, sub string) { s.open(Route{Page: page, Sub: sub}) },
		Now:      func() time.Time { return gtx.Now },
	}
	selected, notch := -1, -1
	if s.current < s.listed {
		selected = s.current
	}
	if len(snap.Pending) > 0 {
		notch = s.index(pages.Approvals)
	}
	return s.frame.Layout(gtx, th, kit.AppFrameContent{
		Rail: func(gtx layout.Context) layout.Dimensions {
			return s.rail.Layout(gtx, th, s.pages[:s.listed], selected, notch, s.frame.Class)
		},
		Work:           func(gtx layout.Context) layout.Dimensions { return s.layoutWork(gtx, th, snap, env) },
		Overlays:       func(gtx layout.Context) layout.Dimensions { return s.layoutOverlays(gtx, th) },
		DismissOverlay: s.dismiss,
	})
}

func (s *uiShell) setOn(on bool) {
	s.runtime.store.SetOn(on, func(err error) {
		if err != nil {
			s.toast(err.Error())
		}
	})
}

// layoutWork is the pane: the header, then the stage with the page or the
// state that stands in for it.
func (s *uiShell) layoutWork(gtx layout.Context, th *theme.Theme, snap conn.Snapshot, env *pages.Env) layout.Dimensions {
	size := gtx.Constraints.Max
	page := s.pages[s.current]
	on := snap.Phase != conn.Off
	if snap.Switching {
		on = !on
	}
	// the overview's own plaques say the same three things right under the header
	head := s.header.Layout(gtx, th, page.Title(), snap, on, snap.Switching, page.ID() != pages.Overview && s.window >= gtx.Dp(stateLineMinWindow))
	ruleX, ruleWidth := widgets.Column(gtx, size.X, 0)
	paint.FillShape(gtx.Ops, th.R.Line(), clip.Rect(image.Rect(ruleX, head.Size.Y-1, ruleX+ruleWidth, head.Size.Y)).Op())

	stage := image.Rect(0, head.Size.Y, size.X, size.Y)
	area := clip.Rect(stage).Push(gtx.Ops)
	defer area.Pop()
	offset := op.Offset(stage.Min).Push(gtx.Ops)
	defer offset.Pop()
	gtx.Constraints = layout.Exact(stage.Size())

	// a page off the rail (the gallery) needs no daemon, so it shows whatever the link's state
	if s.current < s.listed {
		switch {
		case snap.Phase == conn.Off:
			return s.layoutOff(gtx, th, snap.Switching)
		case !snap.Loaded:
			return layoutReaching(gtx, th, snap)
		}
	}
	top := 0
	if snap.Phase == conn.Lost {
		top = layoutBanner(gtx, th, snap.Problem).Size.Y
	}
	if !s.arrived {
		s.arrived = true
		s.rise.Start(gtx)
	}
	opacity, shift := s.rise.Value(gtx)
	fade := paint.PushOpacity(gtx.Ops, opacity)
	defer fade.Pop()
	move := op.Offset(image.Pt(int(shift+.5), top)).Push(gtx.Ops)
	defer move.Pop()
	gtx.Constraints = layout.Exact(image.Pt(stage.Dx(), max(0, stage.Dy()-top)))
	return page.Layout(gtx, env)
}

// layoutOverlays draws what stands over the frame: the pages' dialogs, the
// confirm, then the notices over everything.
func (s *uiShell) layoutOverlays(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	for _, overlay := range s.overlays {
		overlay(gtx)
	}
	q := s.question
	s.confirm.Danger = q.Danger
	if s.confirm.Layout(gtx, th, q.Title, q.Body, q.Action, q.Type) {
		if q.From != nil {
			q.From.Leave(gtx)
		}
		if q.Do != nil {
			q.Do()
		}
	}
	s.placards.Layout(gtx, th)
	return layout.Dimensions{Size: gtx.Constraints.Max}
}

func asFilters(filters []key.Filter) []event.Filter {
	out := make([]event.Filter, len(filters))
	for index, filter := range filters {
		out[index] = filter
	}
	return out
}

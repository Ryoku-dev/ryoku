package shell

import (
	"image"

	"gioui.org/io/semantic"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/protocol"
)

// its empty stretches move the window
type topBar struct {
	move                      kit.Click
	list, back, forward       kit.IconPlaque
	search, settings          kit.IconPlaque
	minimize, maximize, close kit.IconPlaque
	example                   exampleChip
	searchAnchor              image.Rectangle
	searchShown               bool
	searchFocused             bool
}

type barState struct {
	class look.Class
	// false until the preview data answered, the bar then shows only the mark and the window controls
	ready bool
}

// Layout draws the bar over the panes: back and forward, the search that
// reaches everything, and the window's controls. It starts where the rail
// ends, the rail carrying the brand.
func (bar *topBar) Layout(gtx layout.Context, s *uiShell, e *env.Env, state barState) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(look.TopBar))
	gtx.Constraints = layout.Exact(size)
	defer clip.Rect(image.Rectangle{Max: size}).Push(gtx.Ops).Pop()
	th := e.Theme
	bar.handle(gtx, s)

	plaque, top := gtx.Dp(32), (size.Y-gtx.Dp(32))/2
	place := func(x int, button *kit.IconPlaque, enabled bool) {
		look.Place(gtx, image.Rect(x, top, x+plaque, top+plaque), func(gtx layout.Context) layout.Dimensions {
			if !enabled {
				gtx = gtx.Disabled()
			}
			return button.Layout(gtx, th.Theme)
		})
	}
	set := func(button *kit.IconPlaque, description string) {
		button.Kind, button.Small, button.Description = kit.PlaqueQuiet, true, description
	}

	controls := size.X - gtx.Dp(8)
	if !s.decorated {
		set(&bar.close, i18n.T("Close"))
		bar.close.Icon = look.Icon.Close
		set(&bar.maximize, i18n.T("Maximise"))
		bar.maximize.Icon = look.Icon.Fullscreen
		if s.maximized {
			bar.maximize.Icon, bar.maximize.Description = look.Icon.FullscreenExit, i18n.T("Restore")
		}
		set(&bar.minimize, i18n.T("Minimise"))
		bar.minimize.Icon = look.Icon.Minimize
		step := plaque + gtx.Dp(2)
		controls -= 3 * step
		place(controls, &bar.minimize, true)
		place(controls+step, &bar.maximize, true)
		place(controls+2*step, &bar.close, true)
	}
	// the compact window has no rail, so its foot's Settings stands in the bar
	if state.ready && state.class == look.Compact {
		set(&bar.settings, i18n.T("Settings"))
		bar.settings.Icon = look.Icon.Settings
		controls -= plaque + gtx.Dp(8)
		place(controls, &bar.settings, true)
	}
	// the chip stands only over a page whose data comes from the preview daemon
	if s.runtime.sample && state.ready && s.showsSample() {
		controls = bar.example.layout(gtx, s, e, controls-gtx.Dp(13))
	}

	leading := gtx.Dp(8)
	if state.class == look.Compact {
		glyph := gtx.Dp(24)
		look.Place(gtx, image.Rect(gtx.Dp(13), (size.Y-glyph)/2, gtx.Dp(13)+glyph, (size.Y+glyph)/2), look.RyoniMark(th, 24, th.R.Fg))
		leading = gtx.Dp(13) + glyph + gtx.Dp(8)
	}
	searchEnd := leading
	if state.ready {
		leading, searchEnd = bar.layoutControls(gtx, s, e, state, place, set, leading, controls)
	}
	bar.moveRegion(gtx, image.Rect(0, 0, leading, size.Y))
	bar.moveRegion(gtx, image.Rect(searchEnd, 0, controls-gtx.Dp(8), size.Y))
	return layout.Dimensions{Size: size}
}

func (bar *topBar) layoutControls(
	gtx layout.Context,
	s *uiShell,
	e *env.Env,
	state barState,
	place func(int, *kit.IconPlaque, bool),
	set func(*kit.IconPlaque, string),
	x, controls int,
) (int, int) {
	size := gtx.Constraints.Max
	plaque, step := gtx.Dp(32), gtx.Dp(36)
	// the move region ends where the first control begins
	lead := x
	// a page whose list cannot stand beside it raises the list from here
	if state.class != look.Expanded && listedTab(s.router.Tab) {
		set(&bar.list, i18n.T("Show the list")+"  Ctrl B")
		bar.list.Icon = look.Icon.SidebarToggle
		place(x, &bar.list, true)
		x += step
	}
	set(&bar.back, i18n.T("Back")+"  Alt Left")
	bar.back.Icon = look.Icon.Back
	set(&bar.forward, i18n.T("Forward")+"  Alt Right")
	bar.forward.Icon = look.Icon.Forward
	if state.class == look.Compact {
		set(&bar.search, i18n.T("Search"))
		bar.search.Icon = look.Icon.Search
		if !bar.searchShown {
			bar.searchFocused = false
			at := controls - gtx.Dp(8) - plaque
			place(at, &bar.search, true)
			bar.searchAnchor = image.Rect(gtx.Dp(look.Margin), size.Y, size.X-gtx.Dp(look.Margin), size.Y)
			return lead, at + plaque
		}
		field := image.Rect(x, (size.Y-gtx.Dp(34))/2, controls-gtx.Dp(8), (size.Y+gtx.Dp(34))/2)
		bar.layoutSearch(gtx, s, e, field)
		return lead, field.Max.X
	}
	place(x, &bar.back, s.router.CanBack())
	place(x+step, &bar.forward, s.router.CanForward())
	start := x + step + plaque + gtx.Dp(12)
	field := image.Rect(start, (size.Y-gtx.Dp(34))/2, min(start+gtx.Dp(420), controls-gtx.Dp(21)), (size.Y+gtx.Dp(34))/2)
	end := start
	if field.Dx() >= gtx.Dp(160) {
		bar.layoutSearch(gtx, s, e, field)
		end = field.Max.X
	}
	return lead, end
}

// searchHint names what search reaches from where the reader is.
func searchHint(place railPlace) string {
	switch place {
	case placeInbox:
		return i18n.T("Search the inbox, chats and commands")
	case placeOni:
		return i18n.T("Search Oni, chats and commands")
	case placeSettings:
		return i18n.T("Search settings, chats and commands")
	case placeBots:
		return i18n.T("Search bots, schedules and commands")
	}
	return i18n.T("Search chats, projects and commands")
}

func (bar *topBar) layoutSearch(gtx layout.Context, s *uiShell, e *env.Env, field image.Rectangle) {
	bar.searchAnchor = field
	look.Place(gtx, field, func(gtx layout.Context) layout.Dimensions {
		s.palette.search.Placeholder = searchHint(placeOf(s.router.Current()))
		s.palette.search.Hint = i18n.T("Ctrl K")
		return s.palette.search.Layout(gtx, e.Theme.Theme)
	})
	// focus arriving opens the results, focus that's just still there after they closed doesn't
	focused := gtx.Focused(&s.palette.search.Editor)
	if focused && !bar.searchFocused && !s.router.PaletteOpen {
		s.router.OpenPalette()
	}
	bar.searchFocused = focused
}

func (bar *topBar) moveRegion(gtx layout.Context, rectangle image.Rectangle) {
	look.Place(gtx, rectangle, func(gtx layout.Context) layout.Dimensions {
		return bar.move.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			defer clip.Rect(image.Rectangle{Max: gtx.Constraints.Max}).Push(gtx.Ops).Pop()
			system.ActionInputOp(system.ActionMove).Add(gtx.Ops)
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})
	})
}

func (bar *topBar) handle(gtx layout.Context, s *uiShell) {
	toggleMaximise := func() {
		if s.windowAction == nil {
			return
		}
		if s.maximized {
			s.windowAction(system.ActionUnmaximize)
		} else {
			s.windowAction(system.ActionMaximize)
		}
	}
	for {
		click, ok := bar.move.Update(gtx)
		if !ok {
			break
		}
		if click.NumClicks >= 2 {
			toggleMaximise()
		}
	}
	if bar.list.Clicked(gtx) {
		s.toggleSidebar()
	}
	if bar.back.Clicked(gtx) {
		s.router.Back()
	}
	if bar.forward.Clicked(gtx) {
		s.router.Forward()
	}
	if bar.search.Clicked(gtx) {
		bar.searchShown = true
		s.router.OpenPalette()
		s.palette.search.Focus(gtx)
	}
	if bar.settings.Clicked(gtx) {
		s.openSettings("")
	}
	if bar.minimize.Clicked(gtx) && s.windowAction != nil {
		s.windowAction(system.ActionMinimize)
	}
	if bar.maximize.Clicked(gtx) {
		toggleMaximise()
	}
	if bar.close.Clicked(gtx) && s.windowAction != nil {
		s.windowAction(system.ActionClose)
	}
}

// the Example chip says the window shows sample data; pressing it says what that means
type exampleChip struct {
	click kit.Click
	hover anim.Tween
	focus anim.Tween
}

const exampleTrack = 1.2

// lays the chip out ending at right, returning its left edge
func (chip *exampleChip) layout(gtx layout.Context, s *uiShell, e *env.Env, right int) int {
	th := e.Theme
	size := gtx.Constraints.Max
	tag := &chip.click.Clickable
	label := i18n.T("Example data")
	record := op.Record(gtx.Ops)
	free := gtx
	free.Constraints = layout.Constraints{Max: image.Pt(size.X/3, size.Y)}
	words := kit.LayoutSpacedCaps(free, th.Theme, th.T.Group, th.R.Fg2, exampleTrack, label)
	call := record.Stop()
	pad, height := gtx.Dp(8), gtx.Dp(24)
	bounds := image.Rect(right-words.Size.X-2*pad, (size.Y-height)/2, right, (size.Y+height)/2)
	if chip.click.Clicked(gtx) {
		if s.overlay.IsOpen(tag) {
			s.overlay.Close(tag)
		} else {
			// the bar stands at the window's origin, so its coordinates are the window's
			s.overlay.Open(tag, bounds, look.Placement{Frame: true, Width: 360, Align: look.End, Return: tag},
				func(gtx layout.Context) layout.Dimensions {
					return layout.UniformInset(13).Layout(gtx, look.Paragraph(th, th.T.Detail, th.R.Fg,
						i18n.T("These pages show sample data. No model is called and no tokens are used.")))
				})
		}
	}
	look.Place(gtx, bounds, func(gtx layout.Context) layout.Dimensions {
		original := gtx
		chipSize := gtx.Constraints.Max
		dimensions := chip.click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			semantic.Button.Add(gtx.Ops)
			semantic.LabelOp(label).Add(gtx.Ops)
			hover := look.Transition(gtx, &chip.hover, chip.click.Hovered() || s.overlay.IsOpen(tag), th.Motion.HoverIn, th.Motion.HoverOut)
			box := image.Rectangle{Max: chipSize}
			cut := gtx.Dp(th.Cut.Token)
			look.RowWash(gtx, th, box, hover, 0, false)
			kit.Stroke(gtx, th.Theme, box, cut, max(1, gtx.Dp(1)), th.R.Edge)
			offset := op.Offset(image.Pt(pad, (chipSize.Y-words.Size.Y)/2)).Push(gtx.Ops)
			call.Add(gtx.Ops)
			offset.Pop()
			return layout.Dimensions{Size: chipSize}
		})
		focus := look.Transition(original, &chip.focus, original.Focused(tag), th.Motion.FocusIn, th.Motion.FocusOut)
		kit.FocusRingAlpha(original, th.Theme, image.Rectangle{Max: dimensions.Size}, gtx.Dp(th.Cut.Token), focus)
		return dimensions
	})
	return bounds.Min.X
}

// chatsLive reports whether the destination shown is Ask or Agents and onid
// answers for its chats, so what it shows is real.
// showsSample says whether the open page reads the preview daemon. The
// Oni area, the Inbox and the Bots place read onid, and say how their link
// stands themselves; chats and projects read onid while it answers and the
// sample only when it does not.
func (s *uiShell) showsSample() bool {
	switch tab := s.router.Tab; {
	case tab == env.TabOni, tab == protocol.TabInbox, botsTab(tab):
		return false
	case tab == protocol.TabProjects:
		return !s.runtime.store.Snapshot().WorkLive
	}
	return !s.chatsLive()
}

func (s *uiShell) chatsLive() bool {
	tab := s.router.Tab
	return (tab == protocol.TabAsk || tab == protocol.TabAgent) && s.runtime.store.ChatsLive()
}

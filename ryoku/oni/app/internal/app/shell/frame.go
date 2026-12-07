package shell

import (
	"image"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	settingspage "ryoku/oni/app/internal/app/pages/settings"
	"ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/protocol"
)

// ListPane is the width of the list a page keeps beside what it opens.
const ListPane unit.Dp = 296

type sideSheet struct {
	open   bool
	motion anim.Tween
	scrim  kit.Click
}

// railWidth is the rail's width now: open, folded, or between the two.
func (s *uiShell) railWidth(gtx layout.Context, fold float32) int {
	switch s.class {
	case look.Expanded:
		return gtx.Dp(look.SidebarExpanded) + int(float32(gtx.Dp(look.SidebarRail)-gtx.Dp(look.SidebarExpanded))*fold+.5)
	case look.Medium:
		return gtx.Dp(look.SidebarRail)
	}
	return 0
}

// railFullWidth is the window width from which the rail stands open with its
// names beside the glyphs; below it the rail is the narrow one, names under
// the glyphs, so the chat column keeps its room.
const railFullWidth float32 = 1540

// railFolded says whether the rail stands narrow: folded by the reader, or the
// window is narrower than the open rail leaves room for.
func (s *uiShell) railFolded() bool {
	return s.preferences.SidebarFolded || s.widthDp < railFullWidth
}

// listShown says whether the page's list stands in its own pane beside it.
func (s *uiShell) listShown(place Place) bool {
	return s.class == look.Expanded && !s.preferences.SidebarFolded && listedTab(place.Tab)
}

func (s *uiShell) layoutFrame(gtx layout.Context, e *env.Env) {
	th := e.Theme
	size := gtx.Constraints.Max
	gap, top := gtx.Dp(look.Gap), gtx.Dp(look.TopBar)
	bottom := size.Y
	if s.class == look.Compact {
		bottom -= gtx.Dp(look.BottomNav) + gap
	}
	place := s.router.Current()
	page := s.page(place.Tab)
	fold := float32(1)
	switch s.class {
	case look.Expanded:
		fold = frameMotion(gtx, &s.fold, s.railFolded(), th.Motion.Move)
		s.sheet.open = false
	case look.Compact:
		fold = 0
	}
	rail := s.railWidth(gtx, fold)
	listOn, wantPanel, docks := s.panelPlan(e, page, place)
	list := frameMotion(gtx, &s.list, listOn, th.Motion.Move)
	listWidth := int(float32(gtx.Dp(ListPane)+gap)*list + .5)

	panelDp := panelWidthOf(page)
	panel := frameMotion(gtx, &s.panel, wantPanel && docks, th.Motion.Move)
	panelWidth := int(float32(gtx.Dp(panelDp)+gap)*panel + .5)

	contentLeft := 0
	if rail > 0 {
		contentLeft = rail + gap
	}
	listRect := image.Rect(contentLeft, top, contentLeft+gtx.Dp(ListPane), bottom)
	contentLeft += listWidth
	contentRight := max(contentLeft, size.X-panelWidth)
	content := image.Rect(contentLeft, top, contentRight, bottom)

	if rail > 0 {
		s.layoutRail(gtx, e, image.Rect(0, 0, rail, size.Y), fold)
	} else {
		s.rail.updatePeek(gtx, s, e, placeCount)
	}
	if indexed, ok := page.(env.Indexed); ok {
		indexed.ListShown(listOn)
	}
	if listWidth > gap {
		// the list keeps its full width while it slides out, so its rows are revealed and never reflow
		area := clip.Rect(image.Rect(listRect.Min.X, top, listRect.Min.X+listWidth-gap, bottom)).Push(gtx.Ops)
		opacity := paint.PushOpacity(gtx.Ops, list)
		layoutPane(gtx, th, listRect, kit.PaneList, func(gtx layout.Context) layout.Dimensions {
			if list < 1 {
				gtx = gtx.Disabled()
			}
			return s.layoutList(gtx, e, page, place)
		})
		opacity.Pop()
		area.Pop()
	}
	layoutPane(gtx, th, content, kit.PaneWork, func(gtx layout.Context) layout.Dimensions {
		return s.layoutContent(gtx, e, page, place)
	})
	if panelWidth > gap {
		s.layoutDockedPanel(gtx, e, page, image.Rect(contentRight+gap, top, contentRight+gap+gtx.Dp(panelDp), bottom), size.X)
	}
	if wantPanel && !docks {
		s.layoutPanelSheet(gtx, e, page, image.Rect(0, top, size.X, bottom))
	}
	if s.class != look.Expanded && listedTab(place.Tab) {
		s.layoutListSheet(gtx, e, page, place, image.Rect(rail, top, size.X, bottom))
	}
	if s.class == look.Compact {
		bar := image.Rect(gap, bottom+gap, size.X-gap, size.Y-gap)
		look.Place(gtx, bar, func(gtx layout.Context) layout.Dimensions {
			return s.bottom.Layout(gtx, s, e)
		})
	}
	look.Place(gtx, image.Rect(rail, 0, size.X, top), func(gtx layout.Context) layout.Dimensions {
		return s.topBar.Layout(gtx, s, e, barState{class: s.class, ready: true})
	})
}

// layoutRail draws the rail; folding, the open and the folded rail cross
// while the width travels, so nothing on it jumps.
func (s *uiShell) layoutRail(gtx layout.Context, e *env.Env, rectangle image.Rectangle, fold float32) {
	area := clip.Rect(rectangle).Push(gtx.Ops)
	defer area.Pop()
	switch {
	case fold <= 0:
		look.Place(gtx, rectangle, func(gtx layout.Context) layout.Dimensions { return s.rail.Layout(gtx, s, e, false) })
	case fold >= 1:
		look.Place(gtx, rectangle, func(gtx layout.Context) layout.Dimensions { return s.rail.Layout(gtx, s, e, true) })
	default:
		open := paint.PushOpacity(gtx.Ops, 1-fold)
		look.Place(gtx.Disabled(), image.Rect(0, 0, gtx.Dp(look.SidebarExpanded), rectangle.Dy()), func(gtx layout.Context) layout.Dimensions {
			return s.rail.Layout(gtx, s, e, false)
		})
		open.Pop()
		folded := paint.PushOpacity(gtx.Ops, fold)
		look.Place(gtx, rectangle, func(gtx layout.Context) layout.Dimensions { return s.foldedRail.Layout(gtx, s, e, true) })
		folded.Pop()
	}
}

// layoutList is a page's list in its pane, under the list's name.
func (s *uiShell) layoutList(gtx layout.Context, e *env.Env, page env.Page, place Place) layout.Dimensions {
	th := e.Theme
	size := gtx.Constraints.Max
	head := gtx.Dp(look.PlaceBarHeight)
	look.Place(gtx, image.Rect(gtx.Dp(th.Sp.S4), 0, size.X-gtx.Dp(th.Sp.S4), head), func(gtx layout.Context) layout.Dimensions {
		return layout.W.Layout(gtx, kit.RawText(th.Theme, th.T.Title, th.R.Fg, listTitle(place.Tab)))
	})
	body := image.Rect(gtx.Dp(th.Sp.S2), head, size.X-gtx.Dp(th.Sp.S2), size.Y)
	record := op.Record(gtx.Ops)
	dims := look.ListDimensions{}
	look.Place(gtx, body, func(gtx layout.Context) layout.Dimensions {
		dims = page.List(gtx, e)
		return dims.Dimensions
	})
	call := record.Stop()
	// the one selection slab glides under the row that is open
	if dims.HasSelected {
		area := clip.Rect(body).Push(gtx.Ops)
		rectangle := s.listSlab.Rect(gtx, dims.Key, dims.Selected.Add(body.Min), th.Motion.Select)
		look.RowWash(gtx, th, rectangle, 0, 0, true)
		area.Pop()
	}
	call.Add(gtx.Ops)
	return layout.Dimensions{Size: size}
}

// the frame's own motion: its planes travel on OutCubic, as the Hub's do
func frameMotion(gtx layout.Context, tween *anim.Tween, on bool, duration time.Duration) float32 {
	tween.Ease, tween.Duration = anim.EaseOutCubic, duration
	target := float32(0)
	if on {
		target = 1
	}
	tween.Set(gtx, target)
	return tween.Value(gtx)
}

func (s *uiShell) layoutDialogs(gtx layout.Context, e *env.Env) {
	modal := false
	for _, tab := range pageTabs {
		modal = s.page(tab).Overlay(gtx, e) || modal
	}
	// a dialog that closed leaves the keyboard nowhere, so it goes back to where the page is typed into
	if home := s.focusHome(); s.router.Modal && !modal && home != nil {
		gtx.Execute(key.FocusCmd{Tag: home})
	}
	s.router.Modal = modal
}

func layoutPane(gtx layout.Context, th *look.Theme, rectangle image.Rectangle, kind kit.PaneKind, body layout.Widget) {
	if rectangle.Dx() <= 0 || rectangle.Dy() <= 0 {
		return
	}
	look.Place(gtx, rectangle, func(gtx layout.Context) layout.Dimensions {
		return (kit.Pane{Kind: kind}).Layout(gtx, th.Theme, func(gtx layout.Context) layout.Dimensions {
			area := clip.Rect(image.Rectangle{Max: gtx.Constraints.Max}).Push(gtx.Ops)
			defer area.Pop()
			return body(gtx)
		})
	})
}

// layoutContent is the work pane: the head of a place with tabs, or the
// way back of a page opened from Settings, then the page, which rises in
// when it changes while the head stays where it stands.
func (s *uiShell) layoutContent(gtx layout.Context, e *env.Env, page env.Page, place Place) layout.Dimensions {
	size := gtx.Constraints.Max
	head := s.layoutHead(gtx, e, place)
	look.Place(gtx, image.Rect(0, head, size.X, size.Y), func(gtx layout.Context) layout.Dimensions {
		return s.rise.Layout(gtx, e.Theme, place.arrival(), 14, func(gtx layout.Context) layout.Dimensions {
			return page.Content(gtx, e)
		})
	})
	s.placards.Layout(gtx, e.Theme)
	s.runPlacardAction(gtx)
	return layout.Dimensions{Size: size}
}

// layoutHead draws what stands over a page and reports its height: a
// place's name and tabs, or the crumb back to Settings.
func (s *uiShell) layoutHead(gtx layout.Context, e *env.Env, place Place) int {
	th := e.Theme
	at := placeOf(place)
	switch {
	case at == placeWork || at == placeBots:
		tabs := at.tabs()
		if index, ok := s.placeBar.Changed(); ok && index < len(tabs) {
			s.openTab(tabs[index])
			place = s.router.Current()
		}
		labels := make([]string, len(tabs))
		for index, tab := range tabs {
			labels[index] = tab.label
		}
		var trail layout.Widget
		if at == placeBots {
			trail = s.pauseAllBots(gtx, e)
		}
		return s.placeBar.Layout(gtx, th, at.label(), labels, max(0, at.tabIndex(place)), trail).Size.Y
	case at == placeSettings && !(place.Tab == protocol.TabSettings && place.SettingsSection == ""):
		row, part, ok := settingspage.Locate(settingsRoute(place))
		if s.crumbBar.Up(gtx) {
			s.openSettings("")
			return 0
		}
		if !ok {
			return s.crumbBar.LayoutCrumb(gtx, th, placeSettings.label(), s.settingsTitle(place), nil, 0, nil).Size.Y
		}
		if index, changed := s.crumbBar.Changed(); changed && index < len(row.Parts) {
			s.openSettingsRoute(row.Parts[index].Route)
		}
		labels := make([]string, len(row.Parts))
		for index, item := range row.Parts {
			labels[index] = item.Label
		}
		return s.crumbBar.LayoutCrumb(gtx, th, placeSettings.label(), row.Label, labels, part, nil).Size.Y
	}
	return 0
}

// settingsRoute is a page of the Settings place as its rows name it.
func settingsRoute(place Place) string {
	switch place.Tab {
	case protocol.TabSettings:
		if place.SettingsSection == "" {
			return "settings"
		}
		return "settings/" + place.SettingsSection
	case env.TabOni:
		return "oni/" + strings.Trim(place.Oni, "/")
	}
	return place.Tab
}

// settingsTitle names a page of the Settings place.
func (s *uiShell) settingsTitle(place Place) string {
	if row, _, ok := settingspage.Locate(settingsRoute(place)); ok {
		return row.Label
	}
	if place.Tab == env.TabOni {
		return s.oni.Title(oniPage(place.Oni))
	}
	return look.Title(place.Tab)
}

// widthed is a page whose right panel is not the frame's standard width.
type widthed interface {
	PanelWidth() unit.Dp
}

func panelWidthOf(page env.Page) unit.Dp {
	if sized, ok := page.(widthed); ok {
		return sized.PanelWidth()
	}
	return look.Panel
}

// panelPlan says how the window is shared this frame: whether the page's list
// stands in its own pane, whether its panel is wanted, and whether the panel
// docks. A panel that cannot dock beside the list but can without it takes
// the list's room, and the page keeps its own strip of the list in its content.
func (s *uiShell) panelPlan(e *env.Env, page env.Page, place Place) (list, want, docks bool) {
	list = s.listShown(place)
	paneled, ok := page.(env.Paneled)
	if !ok || !paneled.HasPanel(e) || !s.preferences.SidePanelOpen {
		s.sheeted = false
		return list, false, false
	}
	width := panelWidthOf(page)
	docks = panelDockEligible(s.widthDp, s.class, s.railFolded(), list, width)
	if !docks && list && panelDockEligible(s.widthDp, s.class, s.railFolded(), false, width) {
		list, docks = false, true
	}
	s.sheeted = !docks
	return list, true, docks
}

// panelSheet says whether the open panel stands over the page as a sheet, as of the last frame.
func (s *uiShell) panelSheet() bool { return s.sheeted }

func (s *uiShell) layoutDockedPanel(gtx layout.Context, e *env.Env, page env.Page, rectangle image.Rectangle, right int) {
	paneled, ok := page.(env.Paneled)
	if !ok {
		return
	}
	// the panel keeps its full width while the pane unfolds so content is revealed, not reflowed
	area := clip.Rect(image.Rect(rectangle.Min.X, rectangle.Min.Y, right, rectangle.Max.Y)).Push(gtx.Ops)
	layoutPane(gtx, e.Theme, rectangle, kit.PaneWork, func(gtx layout.Context) layout.Dimensions {
		return paneled.Panel(gtx, e)
	})
	area.Pop()
}

func (sheet *sideSheet) layoutScrim(gtx layout.Context, th *look.Theme, region image.Rectangle, progress float32) bool {
	closed := sheet.scrim.Clicked(gtx)
	look.Place(gtx, region, func(gtx layout.Context) layout.Dimensions {
		return sheet.scrim.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			kit.Fill(gtx, th.Theme, image.Rectangle{Max: gtx.Constraints.Max}, 0, palette.WithAlpha(th.R.Scrim, progress))
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})
	})
	return closed
}

// layoutListSheet raises a page's list over it where the window has no
// room to stand it beside: Ctrl B, or the list button of the top bar.
func (s *uiShell) layoutListSheet(gtx layout.Context, e *env.Env, page env.Page, place Place, region image.Rectangle) {
	th := e.Theme
	progress := frameMotion(gtx, &s.sheet.motion, s.sheet.open, th.Motion.Move)
	if progress <= 0 {
		return
	}
	if s.sheet.layoutScrim(gtx, th, region, progress) {
		s.sheet.open = false
	}
	width := min(gtx.Dp(ListPane), region.Dx()-gtx.Dp(34))
	travel := int(float32(gtx.Dp(12)) * (1 - progress))
	rectangle := image.Rect(region.Min.X-travel, region.Min.Y, region.Min.X-travel+width, region.Max.Y)
	opacity := paint.PushOpacity(gtx.Ops, progress)
	layoutPane(gtx, th, rectangle, kit.PaneWork, func(gtx layout.Context) layout.Dimensions {
		if !s.sheet.open {
			gtx = gtx.Disabled()
		}
		return s.layoutList(gtx, e, page, place)
	})
	opacity.Pop()
}

func (s *uiShell) layoutPanelSheet(gtx layout.Context, e *env.Env, page env.Page, region image.Rectangle) {
	paneled, ok := page.(env.Paneled)
	if !ok {
		return
	}
	th := e.Theme
	if s.panelScrim.layoutScrim(gtx, th, region, 1) {
		s.preferences.SidePanelOpen = false
	}
	width := min(gtx.Dp(panelWidthOf(page)), region.Dx()-gtx.Dp(34))
	rectangle := image.Rect(region.Max.X-width, region.Min.Y, region.Max.X, region.Max.Y)
	layoutPane(gtx, th, rectangle, kit.PaneWork, func(gtx layout.Context) layout.Dimensions {
		return paneled.Panel(gtx, e)
	})
}

// layoutNotReady is the window before the preview data answered: a moment
// at start, or a try again should it stop answering.
func (s *uiShell) layoutNotReady(gtx layout.Context, e *env.Env) {
	th := e.Theme
	size := gtx.Constraints.Max
	margin, top := gtx.Dp(look.Margin), gtx.Dp(look.TopBar)
	if s.retry.Clicked(gtx) {
		s.runtime.client.Reconnect()
	}
	layoutPane(gtx, th, image.Rect(margin, top, size.X-margin, size.Y-margin), kit.PanePage, func(gtx layout.Context) layout.Dimensions {
		empty := kit.Empty{Icon: look.Icon.Ask, Title: i18n.T("Opening Ryoni"), Body: i18n.T("Your sessions appear in a moment.")}
		if e.Snapshot().Connection == state.Unreachable {
			s.retry.Kind, s.retry.Label = kit.PlaqueGold, i18n.T("Try again")
			empty = kit.Empty{
				Icon: look.Icon.Warning, Title: i18n.T("The preview data did not answer"),
				Body: i18n.T("Ryoni shows its pages on sample data, and that stopped answering."), Actions: []*kit.Plaque{&s.retry},
			}
		}
		return empty.Layout(gtx, th.Theme)
	})
	look.Place(gtx, image.Rect(0, 0, size.X, top), func(gtx layout.Context) layout.Dimensions {
		return s.topBar.Layout(gtx, s, e, barState{class: s.class})
	})
}

// bottomBar is the rail of the compact window: the five places along its foot.
type bottomBar struct {
	tiles [len(railPlaces)]navRow
	slab  look.Selection
}

func (bar *bottomBar) Layout(gtx layout.Context, s *uiShell, e *env.Env) layout.Dimensions {
	th := e.Theme
	size := gtx.Constraints.Max
	active := placeOf(s.router.Current())
	inset, gap := gtx.Dp(4), gtx.Dp(4)
	width := (size.X - 2*inset - (len(railPlaces)-1)*gap) / len(railPlaces)
	height := gtx.Dp(52)
	rect := func(index int) image.Rectangle {
		x := inset + index*(width+gap)
		return image.Rect(x, (size.Y-height)/2, x+width, (size.Y+height)/2)
	}
	for index, place := range railPlaces {
		if bar.tiles[index].click.Clicked(gtx) {
			s.openPlace(place)
		}
		if place == active {
			kit.Fill(gtx, th.Theme, bar.slab.Rect(gtx, place.label(), rect(index), th.Motion.Select), gtx.Dp(th.Cut.Mid), th.R.Container)
		}
	}
	for index, place := range railPlaces {
		tile := &bar.tiles[index]
		count := 0
		if place == placeInbox {
			count = s.router.Inbox
		}
		look.Place(gtx, rect(index), func(gtx layout.Context) layout.Dimensions {
			original := gtx
			dimensions := tile.click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				semantic.Button.Add(gtx.Ops)
				semantic.LabelOp(place.label()).Add(gtx.Ops)
				semantic.SelectedOp(place == active).Add(gtx.Ops)
				drawRailRow(gtx, th, tile, place, true, place == active, count)
				return layout.Dimensions{Size: gtx.Constraints.Max}
			})
			focus := look.Transition(original, &tile.focus, original.Focused(&tile.click.Clickable), th.Motion.FocusIn, th.Motion.FocusOut)
			kit.FocusRingAlpha(original, th.Theme, image.Rectangle{Max: dimensions.Size}, gtx.Dp(th.Cut.Mid), focus)
			return dimensions
		})
	}
	return layout.Dimensions{Size: size}
}

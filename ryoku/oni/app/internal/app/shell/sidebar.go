package shell

import (
	"image"
	"image/color"
	"strconv"
	"time"

	"gioui.org/gesture"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/protocol"
)

// the sidebar's groups, in the order they stand; More is a disclosure, the others are heads
type navGroup uint8

const (
	groupTalk navGroup = iota
	groupCode
	groupTeams
	groupMore
)

const headedGroups = 3

func (group navGroup) label() string {
	switch group {
	case groupTalk:
		return i18n.T("Talk")
	case groupCode:
		return i18n.T("Code")
	case groupTeams:
		return i18n.T("Teams")
	}
	return i18n.T("More")
}

type destination struct {
	tab      string
	label    string
	shortcut string
	group    navGroup
	icon     *widget.Icon
	// drawn while the destination is current
	fill *widget.Icon
}

// the destination's glyph, filled while it is current
func (item destination) glyph(current bool) *widget.Icon {
	if current {
		return item.fill
	}
	return item.icon
}

// where search says the destination is: under its group, or Rashin's own for those under More
func (item destination) crumb() string {
	if item.group == groupMore {
		return look.Crumb(i18n.T("Rashin"), item.label)
	}
	return look.Crumb(item.group.label(), item.label)
}

const destinationCount = 11

// every destination in navTabs' order, the ones Ctrl 1 to 9 reach first
func destinations() [destinationCount]destination {
	return [destinationCount]destination{
		{protocol.TabAsk, i18n.T("Ask"), "Ctrl 1", groupTalk, look.Icon.Ask, look.IconFill.Ask},
		{protocol.TabAgent, i18n.T("Agents"), "Ctrl 2", groupTalk, look.Icon.Agents, look.IconFill.Agents},
		{protocol.TabProjects, i18n.T("Projects"), "Ctrl 3", groupCode, look.Icon.Projects, look.IconFill.Projects},
		{protocol.TabIndex, i18n.T("Index"), "Ctrl 4", groupCode, look.Icon.Index, look.IconFill.Index},
		{protocol.TabInbox, i18n.T("Inbox"), "Ctrl 5", groupTeams, look.Icon.Inbox, look.IconFill.Inbox},
		{protocol.TabTeams, i18n.T("Teams"), "Ctrl 6", groupTeams, look.Icon.Teams, look.IconFill.Teams},
		{protocol.TabWork, i18n.T("Work"), "Ctrl 7", groupTeams, look.Icon.Tasks, look.IconFill.Tasks},
		{protocol.TabRoutines, i18n.T("Routines"), "Ctrl 8", groupTeams, look.Icon.Routine, look.IconFill.Routine},
		{protocol.TabDreams, i18n.T("Dreams"), "Ctrl 9", groupTeams, look.Icon.Dreams, look.IconFill.Dreams},
		{protocol.TabVault, i18n.T("Vault"), "", groupMore, look.Icon.Vault, look.IconFill.Vault},
		{protocol.TabActivity, i18n.T("Activity"), "", groupMore, look.Icon.Activity, look.IconFill.Activity},
	}
}

// the destinations under More, the last ones in the list
const moreFirst, moreCount = 9, 2

func inMore(tab string) bool {
	for _, item := range navTabs[moreFirst:] {
		if item == tab {
			return true
		}
	}
	return false
}

// the tree's foot, under its vein
var sidebarUtilities = [...]string{protocol.TabMemory, protocol.TabLearning, protocol.TabSettings}

func utilityIcon(tab string) *widget.Icon {
	switch tab {
	case protocol.TabLearning:
		return look.Icon.Skills
	case protocol.TabSettings:
		return look.Icon.Settings
	}
	return look.Icon.Memory
}

func utilityShortcut(tab string) string {
	if tab == protocol.TabSettings {
		return "Ctrl ,"
	}
	return ""
}

const (
	sideInset  unit.Dp = 8
	sideRow    unit.Dp = 36
	sideRowGap unit.Dp = 2
	sideHead   unit.Dp = 28
	sideFresh  unit.Dp = 32
	headTrack          = 1.4
)

type navRow struct {
	click kit.Click
	hover anim.Tween
	press anim.Tween
	focus anim.Tween
}

type navContent struct {
	icon  *widget.Icon
	label string
	// what a screen reader says when the label alone would be ambiguous
	name     string
	shortcut string
	// zero draws no number
	count         int
	current, slab bool
}

type sidebar struct {
	freshPlaque kit.Plaque
	freshIcon   kit.IconPlaque
	rows        [destinationCount]navRow
	more        navRow
	moreOpen    bool
	moreMotion  anim.Tween
	// the destination the sidebar last showed, so arriving under More opens it
	shown     string
	foot      [len(sidebarUtilities)]navRow
	peekTag   struct{}
	peekTab   string
	peekSince time.Time
	slab      look.Selection
	// how far a sidebar taller than the window is scrolled
	scroll   int
	scroller gesture.Scroll
}

type sidebarLayout struct {
	fresh image.Rectangle
	heads [headedGroups]image.Rectangle
	rows  [destinationCount]image.Rectangle
	more  image.Rectangle
	// where Vault and Activity unfold, its height following the disclosure
	under image.Rectangle
	list  image.Rectangle
	// the veins over the list and over the foot, -1 when there is none
	listVein, footVein int
	foot               [len(sidebarUtilities)]image.Rectangle
	// the whole column's height, more than the window's when the foot had to follow the stack
	height int
}

func (geometry *sidebarLayout) shift(dy int) {
	move := image.Pt(0, dy)
	geometry.fresh, geometry.more, geometry.under, geometry.list = geometry.fresh.Add(move), geometry.more.Add(move), geometry.under.Add(move), geometry.list.Add(move)
	for index := range geometry.heads {
		if !geometry.heads[index].Empty() {
			geometry.heads[index] = geometry.heads[index].Add(move)
		}
	}
	for index := range geometry.rows {
		geometry.rows[index] = geometry.rows[index].Add(move)
	}
	for index := range geometry.foot {
		geometry.foot[index] = geometry.foot[index].Add(move)
	}
	geometry.footVein += dy
	if geometry.listVein >= 0 {
		geometry.listVein += dy
	}
}

// unfold is how far More stands open
func resolveSidebar(gtx layout.Context, size image.Point, unfold float32) sidebarLayout {
	inset, row, gap, head := gtx.Dp(sideInset), gtx.Dp(sideRow), gtx.Dp(sideRowGap), gtx.Dp(sideHead)
	width := max(0, size.X-2*inset)
	full := gtx.Dp(look.SidebarExpanded) - 2*inset
	var resolved sidebarLayout
	y := gtx.Dp(4)
	resolved.fresh = image.Rect(inset, y, inset+width, y+gtx.Dp(sideFresh))
	y = resolved.fresh.Max.Y + gtx.Dp(8)
	group := navGroup(headedGroups)
	items := destinations()
	for index, item := range items[:moreFirst] {
		if item.group != group {
			group = item.group
			resolved.heads[group] = image.Rect(inset, y, inset+width, y+head)
			y += head
		}
		resolved.rows[index] = image.Rect(inset, y, inset+width, y+row)
		y += row + gap
	}
	y += gtx.Dp(4)
	resolved.more = image.Rect(inset, y, inset+width, y+row)
	y += row + gap
	open := y
	for index := moreFirst; index < destinationCount; index++ {
		resolved.rows[index] = image.Rect(inset, y, inset+width, y+row)
		y += row + gap
	}
	y = open + int(float32(y-open)*unfold+.5)
	resolved.under = image.Rect(inset, open, inset+width, y)

	footHeight := len(resolved.foot)*(row+gap) - gap
	resolved.height = size.Y
	footTop := size.Y - footHeight
	// a window too short for the stack and the foot keeps the foot under the stack and lets the column scroll
	if y+2*gtx.Dp(8)+footHeight > size.Y {
		footTop = y + 2*gtx.Dp(8)
		resolved.height = footTop + footHeight
	}
	for index := range resolved.foot {
		top := footTop + index*(row+gap)
		resolved.foot[index] = image.Rect(inset, top, inset+width, top+row)
	}
	resolved.footVein = resolved.foot[0].Min.Y - gtx.Dp(8)
	resolved.listVein = y + gtx.Dp(8)
	listTop := resolved.listVein + gtx.Dp(8)
	// the list keeps its open width while the pane folds so rows clip instead of reflowing
	resolved.list = image.Rect(inset, listTop, inset+full, max(listTop, resolved.footVein-gtx.Dp(8)))
	if resolved.list.Dy() < row {
		resolved.list.Max.Y, resolved.listVein = resolved.list.Min.Y, -1
	}
	return resolved
}

// page fills the list, the New plaque speaks for the destination the list belongs to
func (bar *sidebar) Layout(gtx layout.Context, s *uiShell, e *env.Env, page env.Page, fold float32) layout.Dimensions {
	size := gtx.Constraints.Max
	th := e.Theme
	current := s.workspacePlace().Tab
	if current != bar.shown {
		bar.shown = current
		if inMore(current) {
			bar.moreOpen = true
		}
	}
	bar.handle(gtx, s, e)
	unfold := frameMotion(gtx, &bar.moreMotion, bar.moreOpen, th.Motion.HubUnfold)
	geometry := resolveSidebar(gtx, size, unfold)
	area := clip.Rect(image.Rectangle{Max: size}).Push(gtx.Ops)
	defer area.Pop()
	overflow := geometry.height - size.Y
	if overflow > 0 {
		bar.scroller.Add(gtx.Ops)
		bar.scroll += bar.scroller.Update(gtx.Metric, gtx.Source, gtx.Now, gesture.Vertical,
			pointer.ScrollRange{}, pointer.ScrollRange{Min: -bar.scroll, Max: overflow - bar.scroll})
	}
	bar.scroll = min(max(bar.scroll, 0), max(overflow, 0))
	geometry.shift(-bar.scroll)

	listCall, list := bar.recordList(gtx, e, page, geometry.list, fold)
	bar.layoutSlab(gtx, th, current, geometry, list, fold, unfold)
	bar.layoutNew(gtx, s, e, geometry.fresh, fold)
	bar.layoutHeads(gtx, th, geometry, fold)

	onList := list.HasSelected && fold < 1
	items := destinations()
	peekTab, peekTitle, peekShortcut := "", "", ""
	for index, item := range items[:moreFirst] {
		bar.layoutDestination(gtx, th, s, index, item, geometry.rows[index], fold, current, onList)
	}
	moreHolds := inMore(current) && unfold < 1
	moreIcon := look.Icon.ExpandMore
	if bar.moreOpen {
		moreIcon = look.Icon.ExpandLess
	}
	bar.layoutRow(gtx, th, &bar.more, geometry.more, fold, navContent{
		icon: moreIcon, label: i18n.T("More"), name: i18n.T("More destinations"), current: moreHolds, slab: moreHolds && !onList,
	})
	if unfold > 0 {
		area := clip.Rect(geometry.under).Push(gtx.Ops)
		opacity := paint.PushOpacity(gtx.Ops, unfold)
		child := gtx
		if !bar.moreOpen {
			child = child.Disabled()
		}
		for index := moreFirst; index < destinationCount; index++ {
			bar.layoutDestination(child, th, s, index, items[index], geometry.rows[index], fold, current, onList)
		}
		opacity.Pop()
		area.Pop()
	}
	for index, item := range items {
		if (index < moreFirst || unfold >= 1) && bar.rows[index].click.Hovered() {
			peekTab, peekTitle, peekShortcut = item.tab, item.label, item.shortcut
		}
	}
	if bar.more.click.Hovered() {
		peekTab, peekTitle = "more", i18n.T("More")
	}
	if fold < 1 {
		inset := gtx.Dp(sideInset)
		// a page that keeps its list in its own pane draws nothing here, and a vein over nothing reads as a gap
		if geometry.listVein >= 0 && list.Size.Y > 0 {
			opacity := paint.PushOpacity(gtx.Ops, 1-fold)
			look.FillRect(gtx, image.Rect(inset, geometry.listVein, size.X-inset, geometry.listVein+max(1, gtx.Dp(1))), th.R.Line())
			opacity.Pop()
		}
		opacity := paint.PushOpacity(gtx.Ops, 1-fold)
		offset := op.Offset(geometry.list.Min).Push(gtx.Ops)
		area := clip.Rect(image.Rectangle{Max: geometry.list.Size()}).Push(gtx.Ops)
		listCall.Add(gtx.Ops)
		area.Pop()
		offset.Pop()
		opacity.Pop()
	}

	bar.layoutFoot(gtx, s, e, geometry, fold, onList)
	for index, tab := range sidebarUtilities {
		if bar.foot[index].click.Hovered() {
			peekTab, peekTitle, peekShortcut = tab, look.Title(tab), utilityShortcut(tab)
		}
	}
	// labels stand beside the icons while the sidebar is open, so only the rail names what is under the pointer
	if fold < 1 || s.router.Modal {
		peekTab = ""
	}
	bar.updatePeek(gtx, s, e, peekTab, peekTitle, peekShortcut)
	return layout.Dimensions{Size: size}
}

func (bar *sidebar) layoutDestination(gtx layout.Context, th *look.Theme, s *uiShell, index int, item destination, rectangle image.Rectangle, fold float32, current string, onList bool) {
	selected := current == item.tab
	content := navContent{
		icon: item.glyph(selected), label: item.label, shortcut: item.shortcut,
		current: selected, slab: selected && !onList,
	}
	switch item.tab {
	case protocol.TabAgent:
		content.count = s.router.NeedsYou
	case protocol.TabInbox:
		content.count = s.router.Inbox
	}
	bar.layoutRow(gtx, th, &bar.rows[index], rectangle, fold, content)
}

// group heads in spaced capitals over their rows; the rail keeps their room so the groups still stand apart
func (bar *sidebar) layoutHeads(gtx layout.Context, th *look.Theme, geometry sidebarLayout, fold float32) {
	if fold >= 1 {
		return
	}
	opacity := paint.PushOpacity(gtx.Ops, 1-fold)
	defer opacity.Pop()
	line := gtx.Sp(th.T.Group.Line)
	for group, rectangle := range geometry.heads {
		if rectangle.Empty() {
			continue
		}
		text := gtx
		text.Constraints = layout.Constraints{Max: image.Pt(max(0, rectangle.Dx()-2*gtx.Dp(look.SideInset)), line)}
		offset := op.Offset(image.Pt(rectangle.Min.X+gtx.Dp(look.SideInset), rectangle.Max.Y-line-gtx.Dp(6))).Push(gtx.Ops)
		kit.LayoutSpacedCaps(text, th.Theme, th.T.Group, th.R.Fg3, headTrack, navGroup(group).label())
		offset.Pop()
	}
}

func (bar *sidebar) layoutFoot(gtx layout.Context, s *uiShell, e *env.Env, geometry sidebarLayout, fold float32, onList bool) {
	th := e.Theme
	inset := gtx.Dp(sideInset)
	look.FillRect(gtx, image.Rect(inset, geometry.footVein, gtx.Constraints.Max.X-inset, geometry.footVein+max(1, gtx.Dp(1))), th.R.Line())
	current := s.workspacePlace().Tab
	for index, tab := range sidebarUtilities {
		selected := current == tab
		bar.layoutRow(gtx, th, &bar.foot[index], geometry.foot[index], fold, navContent{
			icon: utilityIcon(tab), label: look.Title(tab), shortcut: utilityShortcut(tab),
			current: selected, slab: selected && !onList,
		})
	}
}

func (bar *sidebar) handle(gtx layout.Context, s *uiShell, e *env.Env) {
	if bar.freshPlaque.Clicked(gtx) || bar.freshIcon.Clicked(gtx) {
		s.newCurrent(e)
	}
	if bar.more.click.Clicked(gtx) {
		bar.moreOpen = !bar.moreOpen
	}
	for index, tab := range navTabs {
		if bar.rows[index].click.Clicked(gtx) {
			s.openDestination(tab)
		}
	}
	for index, tab := range sidebarUtilities {
		if !bar.foot[index].click.Clicked(gtx) {
			continue
		}
		if tab == protocol.TabSettings {
			s.openSettings("")
		} else {
			s.openDestination(tab)
		}
	}
}

func (bar *sidebar) layoutNew(gtx layout.Context, s *uiShell, e *env.Env, rectangle image.Rectangle, fold float32) {
	label := s.page(s.listTab).NewLabel()
	if label == "" {
		return
	}
	look.Place(gtx, rectangle, func(gtx layout.Context) layout.Dimensions {
		if fold >= 1 {
			bar.freshIcon.Kind, bar.freshIcon.Small = kit.PlaqueLine, true
			bar.freshIcon.Icon, bar.freshIcon.Description = look.Icon.Add, label
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return bar.freshIcon.Layout(gtx, e.Theme.Theme)
			})
		}
		bar.freshPlaque.Kind, bar.freshPlaque.Small = kit.PlaqueLine, true
		bar.freshPlaque.Icon, bar.freshPlaque.Label = look.Icon.Add, label
		return bar.freshPlaque.Layout(gtx, e.Theme.Theme)
	})
}

// the rail's rows have no words, so resting on one names it beside the rail
func (bar *sidebar) updatePeek(gtx layout.Context, s *uiShell, e *env.Env, tab, title, shortcut string) {
	if tab == "" || !gtx.Source.Enabled() {
		bar.peekTab = ""
		s.overlay.Close(&bar.peekTag)
		return
	}
	if tab != bar.peekTab {
		bar.peekTab, bar.peekSince = tab, gtx.Now
		s.overlay.Close(&bar.peekTag)
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(480 * time.Millisecond)})
		return
	}
	if gtx.Now.Sub(bar.peekSince) < 480*time.Millisecond {
		return
	}
	x := gtx.Dp(look.Margin) + gtx.Constraints.Max.X + gtx.Dp(4)
	y := e.Overlays.Pointer().Y
	s.overlay.Open(&bar.peekTag, image.Rect(x, y, x, y), look.Placement{Passive: true, Frame: true}, func(gtx layout.Context) layout.Dimensions {
		th := e.Theme
		children := []layout.FlexChild{layout.Rigid(kit.RawText(th.Theme, th.T.Label, th.R.Fg, title))}
		if shortcut != "" {
			children = append(children,
				layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
				layout.Rigid(kit.RawText(th.Theme, th.T.Caption, th.R.Fg3, shortcut)),
			)
		}
		return layout.Inset{Left: th.Sp.S1, Right: th.Sp.S1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
		})
	})
}

// laid out without drawing first, the slab under it needs the selected row's place
func (bar *sidebar) recordList(
	gtx layout.Context,
	e *env.Env,
	page env.Page,
	rectangle image.Rectangle,
	fold float32,
) (op.CallOp, look.ListDimensions) {
	if fold >= 1 || rectangle.Dy() <= 0 {
		return op.CallOp{}, look.ListDimensions{}
	}
	record := op.Record(gtx.Ops)
	child := gtx
	child.Constraints = layout.Exact(rectangle.Size())
	if fold > 0 {
		child = child.Disabled()
	}
	dimensions := page.List(child, e)
	return record.Stop(), dimensions
}

func (bar *sidebar) layoutSlab(gtx layout.Context, th *look.Theme, tab string, geometry sidebarLayout, list look.ListDimensions, fold, unfold float32) {
	key, target, inList := tab, image.Rectangle{}, false
	switch {
	case list.HasSelected && fold < 1:
		key, target, inList = "row:"+list.Key, list.Selected.Add(geometry.list.Min), true
	case standaloneTab(tab):
		for index, item := range sidebarUtilities {
			if item == tab {
				target = geometry.foot[index]
			}
		}
	case inMore(tab) && unfold < 1:
		key, target = "more", geometry.more
	default:
		for index, item := range navTabs {
			if item == tab {
				target = geometry.rows[index]
			}
		}
	}
	if target.Empty() {
		bar.slab = look.Selection{}
		return
	}
	rectangle := bar.slab.Rect(gtx, key, target, th.Motion.Select)
	// a row's slab is clipped with its list, but one travelling in from a destination has to cross the list's edge
	if inList && !bar.slab.Moving() {
		area := clip.Rect(geometry.list).Push(gtx.Ops)
		defer area.Pop()
	}
	look.RowWash(gtx, th, rectangle, 0, 0, true)
}

func (bar *sidebar) layoutRow(
	gtx layout.Context,
	th *look.Theme,
	row *navRow,
	rectangle image.Rectangle,
	fold float32,
	content navContent,
) {
	if rectangle.Dx() <= 0 {
		return
	}
	look.Place(gtx, rectangle, func(gtx layout.Context) layout.Dimensions {
		original := gtx
		dimensions := row.click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			semantic.Button.Add(gtx.Ops)
			name := content.name
			if name == "" {
				name = content.label
			}
			semantic.LabelOp(name).Add(gtx.Ops)
			semantic.SelectedOp(content.current).Add(gtx.Ops)
			drawNavRow(gtx, th, row, fold, content)
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})
		focus := look.Transition(original, &row.focus, original.Focused(&row.click.Clickable), th.Motion.FocusIn, th.Motion.FocusOut)
		kit.FocusRingAlpha(original, th.Theme, image.Rectangle{Max: dimensions.Size}, gtx.Dp(th.Cut.Small), focus)
		return dimensions
	})
}

func drawNavRow(gtx layout.Context, th *look.Theme, row *navRow, fold float32, content navContent) {
	size := gtx.Constraints.Max
	bounds := image.Rectangle{Max: size}
	hovered := row.click.Hovered() && gtx.Source.Enabled()
	hover := look.Transition(gtx, &row.hover, hovered, th.Motion.HoverIn, th.Motion.HoverOut)
	press := look.Transition(gtx, &row.press, row.click.Pressed(), th.Motion.Press, th.Motion.Press)
	ink := palette.Mix(th.R.Fg2, th.R.Fg, hover)
	mark := ink
	if content.slab {
		ink, _ = look.RowInk(th, true)
		mark = th.R.Sel
	} else if content.current {
		ink, mark = th.R.Fg, th.R.Sel
	}
	look.RowWash(gtx, th, bounds, hover, press, false)

	glyph := gtx.Dp(20)
	rail := gtx.Dp(look.SidebarRail) - 2*gtx.Dp(sideInset)
	x := gtx.Dp(look.SideInset) + int(float32((rail-glyph)/2-gtx.Dp(look.SideInset))*fold+.5)
	look.PlaceIcon(gtx, content.icon, image.Pt(x, (size.Y-glyph)/2), 20, mark)
	if content.count > 0 && fold >= 1 {
		kit.ToneMark(gtx, th.Theme, bounds, palette.Attention)
	}
	if fold >= 1 {
		return
	}
	opacity := paint.PushOpacity(gtx.Ops, 1-fold)
	defer opacity.Pop()
	width := gtx.Dp(look.SidebarExpanded) - 2*gtx.Dp(sideInset)
	trailing := gtx.Dp(look.SideInset)
	switch {
	case content.count > 0:
		trailing += drawTrailingText(gtx, th, width, strconv.Itoa(content.count), th.R.Fg2, 1)
	case content.shortcut != "" && hover > 0:
		trailing += drawTrailingText(gtx, th, width, content.shortcut, th.R.Fg3, hover)
	}
	left := gtx.Dp(look.SideInset) + glyph + gtx.Dp(13)
	label := gtx
	label.Constraints = layout.Exact(image.Pt(max(0, width-left-trailing), size.Y))
	offset := op.Offset(image.Pt(left, 0)).Push(gtx.Ops)
	layout.W.Layout(label, kit.RawText(th.Theme, look.NavText(th, content.current), ink, content.label))
	offset.Pop()
}

// a row's quiet trailing words at the open sidebar's right edge, returning the room they take
func drawTrailingText(gtx layout.Context, th *look.Theme, width int, value string, ink color.NRGBA, alpha float32) int {
	size := gtx.Constraints.Max
	record := op.Record(gtx.Ops)
	measure := gtx
	measure.Constraints = layout.Constraints{Max: image.Pt(width/2, size.Y)}
	dimensions := kit.RawText(th.Theme, th.T.Caption, ink, value)(measure)
	call := record.Stop()
	opacity := paint.PushOpacity(gtx.Ops, alpha)
	offset := op.Offset(image.Pt(width-gtx.Dp(look.SideInset)-dimensions.Size.X, (size.Y-dimensions.Size.Y)/2)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	offset.Pop()
	opacity.Pop()
	return dimensions.Size.X + gtx.Dp(8)
}

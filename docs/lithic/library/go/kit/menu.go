package kit

import (
	"image"
	"image/color"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

var iconMenuCheck = Icon(symbols.Check)

// MenuItem describes one command, disabled command, danger command, or divider.
// A checked item shows a trailing check in place of its shortcut.
type MenuItem struct {
	Icon            *widget.Icon
	Label, Shortcut string
	Checked         bool
	Danger          bool
	Disabled        bool
	Divider         bool
	Preview         State
}

// Menu is a cut command list with latched item activation. Inside a popover
// it takes keyboard focus on its current choice, or first enabled item; Up and
// Down move it, wrapping and skipping dividers and disabled items, Home and
// End go to the ends, Page Up and Down move a viewport, and Return, Enter
// or Space chooses through the item's click. Escape closes the popover.
type Menu struct {
	Preview State

	clicks              []Click
	disabled, divider   []bool
	pending             []bool
	hover, press, focus []anim.Tween
	start               int
	list                layout.List
	rail                ScrollRail
	offsets             []int
	viewport            int
	visibleRows         int
	scrollTag           int
	// openedFromKeys says whether the host opened the menu from the keys;
	// quiet is one more than the item a pointer-opened menu focused, which
	// shows no keyboard ring until a key moves focus
	openedFromKeys bool
	quiet          int
}

// menuMove returns the item a navigation key lands on from item from, among
// count items of which enabled reports the choosable ones.
func menuMove(count int, enabled func(int) bool, from int, name key.Name) (int, bool) {
	step := 1
	switch name {
	case key.NameHome:
		from, step = -1, 1
	case key.NameEnd:
		from, step = count, -1
	case key.NameUpArrow:
		step = -1
	case key.NameDownArrow:
	default:
		return from, false
	}
	wrap := name == key.NameUpArrow || name == key.NameDownArrow
	next := from
	for range count {
		next += step
		if wrap {
			next = (next%count + count) % count
		}
		if next < 0 || next >= count {
			break
		}
		if enabled(next) {
			return next, true
		}
	}
	return from, false
}

// menuStart returns the item keyboard focus starts on: start when it is
// choosable, otherwise the first choosable item.
func menuStart(count int, enabled func(int) bool, start int) (int, bool) {
	if start >= 0 && start < count && enabled(start) {
		return start, true
	}
	return menuMove(count, enabled, -1, key.NameHome)
}

func (m *Menu) enabled(index int) bool {
	return index >= 0 && index < len(m.clicks) && !m.disabled[index] && !m.divider[index]
}

// FocusItem moves keyboard focus to item index, or to the first enabled item
// when index cannot take it, for a host that opens the menu from the keys;
// the item shows the keyboard ring.
func (m *Menu) FocusItem(gtx layout.Context, index int) {
	m.focusStart(gtx, index, true)
}

func (m *Menu) focusStart(gtx layout.Context, index int, fromKeys bool) {
	if next, ok := menuStart(len(m.clicks), m.enabled, index); ok {
		m.quiet = 0
		if !fromKeys {
			m.quiet = next + 1
		}
		m.reveal(next)
		gtx.Execute(key.FocusCmd{Tag: &m.clicks[next].Clickable})
	}
}

func (m *Menu) handleKeys(gtx layout.Context) {
	overlay := overlayFocusOf(gtx)
	if overlay != nil && overlay.idle {
		m.focusStart(gtx, m.start, m.openedFromKeys)
	}
	for index := range m.clicks {
		if gtx.Focused(&m.clicks[index].Clickable) {
			m.handleItemKeys(gtx, index)
		}
	}
}

func (m *Menu) handleItemKeys(gtx layout.Context, index int) {
	tag := &m.clicks[index].Clickable
	for {
		value, ok := gtx.Event(
			key.Filter{Focus: tag, Name: key.NameUpArrow},
			key.Filter{Focus: tag, Name: key.NameDownArrow},
			key.Filter{Focus: tag, Name: key.NameHome},
			key.Filter{Focus: tag, Name: key.NameEnd},
			key.Filter{Focus: tag, Name: key.NamePageUp},
			key.Filter{Focus: tag, Name: key.NamePageDown},
		)
		if !ok {
			break
		}
		pressed, ok := value.(key.Event)
		if !ok || pressed.State != key.Press {
			continue
		}
		next, moves := menuMove(len(m.clicks), m.enabled, index, pressed.Name)
		if pressed.Name == key.NamePageUp || pressed.Name == key.NamePageDown {
			delta := m.visibleRows
			if pressed.Name == key.NamePageUp {
				delta = -delta
			}
			next, moves = menuPage(len(m.clicks), m.enabled, index, delta)
		}
		if moves {
			m.quiet = 0
			m.reveal(next)
			gtx.Execute(key.FocusCmd{Tag: &m.clicks[next].Clickable})
		}
	}
}

func menuPage(count int, enabled func(int) bool, from, delta int) (int, bool) {
	if count == 0 {
		return from, false
	}
	target := max(0, min(count-1, from+delta))
	step := 1
	if delta < 0 {
		step = -1
	}
	for next := target; next >= 0 && next < count; next += step {
		if enabled(next) {
			return next, true
		}
	}
	for next := target - step; next >= 0 && next < count; next -= step {
		if enabled(next) {
			return next, true
		}
	}
	return from, false
}

func (m *Menu) reveal(index int) {
	if index < 0 || index+1 >= len(m.offsets) || m.viewport <= 0 {
		return
	}
	first := max(0, min(m.list.Position.First, len(m.offsets)-2))
	top := m.offsets[first] + m.list.Position.Offset
	switch {
	case m.offsets[index] < top:
		m.list.ScrollTo(index)
	case m.offsets[index+1] > top+m.viewport:
		m.list.ScrollTo(index)
		m.list.Position.Offset = min(0, m.offsets[index+1]-m.offsets[index]-m.viewport)
	}
}

func (m *Menu) prepare(items []MenuItem) {
	if len(m.clicks) != len(items) {
		clicks := make([]Click, len(items))
		copy(clicks, m.clicks)
		m.clicks = clicks
	}
	if len(m.disabled) != len(items) {
		m.disabled = make([]bool, len(items))
	}
	if len(m.divider) != len(items) {
		m.divider = make([]bool, len(items))
	}
	if len(m.pending) != len(items) {
		m.pending = make([]bool, len(items))
	}
	if len(m.hover) != len(items) {
		hover := make([]anim.Tween, len(items))
		copy(hover, m.hover)
		m.hover = hover
	}
	if len(m.press) != len(items) {
		press := make([]anim.Tween, len(items))
		copy(press, m.press)
		m.press = press
	}
	if len(m.focus) != len(items) {
		focus := make([]anim.Tween, len(items))
		copy(focus, m.focus)
		m.focus = focus
	}
	for index, item := range items {
		m.disabled[index] = item.Disabled
		m.divider[index] = item.Divider
		if item.Disabled || item.Divider {
			m.pending[index] = false
		}
	}
}

// Layout draws the menu and its items.
func (m *Menu) Layout(gtx layout.Context, th *theme.Theme, items []MenuItem) layout.Dimensions {
	m.prepare(items)
	for index := range m.clicks {
		if m.enabled(index) && (m.visible(index) || gtx.Focused(&m.clicks[index].Clickable)) && m.clicks[index].Clicked(gtx) {
			m.pending[index] = true
		}
	}
	m.start = 0
	for index, item := range items {
		if item.Checked && !item.Disabled && !item.Divider {
			m.start = index
			break
		}
	}
	padding := dp(gtx, th.Spec().Size.MenuPaddingVertical)
	rowHeight := max(1, dp(gtx, th.Spec().Size.MenuItem))
	if len(m.offsets) != len(items)+1 {
		m.offsets = make([]int, len(items)+1)
	}
	m.offsets[0] = 0
	spec := th.Spec()
	layered, gap := spec.Look.Layer, dp(gtx, spec.Size.MenuItemGap)
	for index, item := range items {
		height := rowHeight
		if item.Divider {
			height = 2*gtx.Dp(th.Sp.S2) + hairline(gtx, th)
		}
		if index > 0 {
			height += gap
		}
		m.offsets[index+1] = m.offsets[index] + height
	}
	height := min(gtx.Constraints.Max.Y, 2*padding+min(m.offsets[len(items)], dp(gtx, spec.Size.MenuVisibleItemsCount*(spec.Size.MenuItem+spec.Size.MenuItemGap))))
	height = max(0, height)
	previousViewport := m.viewport
	m.viewport = max(0, height-2*padding)
	m.visibleRows = max(1, m.viewport/rowHeight)
	m.handleKeys(gtx)
	// Focus stays in the overlay when the pointer scrolls its row out of view.
	for index := range m.clicks {
		tag := &m.clicks[index].Clickable
		if gtx.Focused(tag) {
			if previousViewport != m.viewport {
				m.reveal(index)
			}
			// Key-only handlers must not invalidate Gio's implicit semantic root.
			area := clip.Rect(image.Rectangle{Max: gtx.Constraints.Max}).Push(gtx.Ops)
			event.Op(gtx.Ops, tag)
			area.Pop()
			noteOverlayFocus(gtx, tag)
		}
	}
	width := menuWidth(gtx, th, items)
	gtx.Constraints.Min.X = width
	gtx.Constraints.Max.X = width
	gtx.Constraints.Min.Y = height
	gtx.Constraints.Max.Y = height

	face, outside := th.R.Paint(spec.Paint.Menu), gtx
	if layered {
		gtx = within(gtx, th, face, false)
	}
	content := op.Record(gtx.Ops)
	for {
		if _, ok := gtx.Event(pointer.Filter{Target: &m.scrollTag, Kinds: pointer.Scroll, ScrollX: pointer.ScrollRange{Min: -overlayExtent, Max: overlayExtent}, ScrollY: pointer.ScrollRange{Min: -overlayExtent, Max: overlayExtent}}); !ok {
			break
		}
	}
	scrollArea := clip.Rect(image.Rectangle{Max: gtx.Constraints.Max}).Push(gtx.Ops)
	event.Op(gtx.Ops, &m.scrollTag)
	scrollArea.Pop()
	dimensions := layout.Inset{Top: unit.Dp(th.Spec().Size.MenuPaddingVertical), Bottom: unit.Dp(th.Spec().Size.MenuPaddingVertical)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		m.list.Axis = layout.Vertical
		m.list.Gap = gap
		m.list.Layout(gtx, len(items), func(gtx layout.Context, index int) layout.Dimensions {
			item := items[index]
			corner := menuItemCorners(gtx, th, index == 0, index == len(items)-1, item.Checked)
			if m.enabled(index) {
				// Register the destination's keys in the same frame as a lazy focus jump.
				m.handleItemKeys(gtx, index)
			}
			if item.Divider {
				return layout.Inset{Top: th.Sp.S2, Bottom: th.Sp.S2, Left: unit.Dp(th.Spec().Size.MenuDividerInset), Right: unit.Dp(th.Spec().Size.MenuDividerInset)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					width := gtx.Constraints.Max.X
					height := max(1, dp(gtx, th.Spec().Size.Hairline))
					FillCut(gtx.Ops, image.Rect(0, 0, width, height), 0, th.R.Vein)
					return layout.Dimensions{Size: image.Pt(width, height)}
				})
			}
			row := func(gtx layout.Context) layout.Dimensions {
				height := dp(gtx, th.Spec().Size.MenuItem)
				gtx.Constraints.Min.Y = height
				gtx.Constraints.Max.Y = height
				preview := item.Preview
				if preview == StateRest {
					preview = m.Preview
				}
				hovered := m.clicks[index].Hovered() || preview == StateHover
				pressed := m.clicks[index].Pressed() || preview == StatePressed
				hover := hoverValue(gtx, th, &m.hover[index], hovered && !item.Disabled)
				press := transitionValue(gtx, th, &m.press[index], pressed && !item.Disabled, th.Motion.Press, th.Motion.Press)
				// inset inside the menu's cut, so nothing square sits behind a cut control
				plane := menuRowPlane(gtx, th, gtx.Constraints.Max.X, height)
				base := th.R.Paint(spec.Paint.MenuOn)
				amount := max(spec.Alpha.HoverPlane*hover, spec.Alpha.PressRow*heldFill(th, press))
				if preview == StatePressed {
					amount = spec.Alpha.PressRow
				}
				switch {
				case layered:
					fill := base
					if !item.Checked {
						fill = palette.WithAlpha(th.R.Fg, amount)
					} else if amount > 0 {
						fill = palette.Mix(base, th.R.Fg, amount)
					}
					fillPart(gtx, th, plane, corner, shown(gtx, th, fill))
					ripple(gtx, th, &m.clicks[index], plane, corner, th.R.Fg, fill, false)
				default:
					if item.Checked {
						wash, _, _ := selectionInks(gtx, th)
						fillPart(gtx, th, plane, corner, wash)
					}
					if amount > 0 {
						fill := palette.Mix(th.R.Stone4, th.R.Fg, amount)
						if item.Checked {
							fill = faintInk(gtx, th, th.R.Fg, th.R.Stone4, amount)
						}
						fillPart(gtx, th, plane, corner, fill)
					}
				}
				semantic.Button.Add(gtx.Ops)
				semantic.LabelOp(item.Label).Add(gtx.Ops)
				semantic.SelectedOp(item.Checked).Add(gtx.Ops)
				semantic.EnabledOp(!item.Disabled).Add(gtx.Ops)
				return layout.Inset{Left: unit.Dp(th.Spec().Size.MenuInset), Right: unit.Dp(th.Spec().Size.MenuInset)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return centerY(gtx, func(gtx layout.Context) layout.Dimensions {
						ink := th.R.Fg
						if item.Danger {
							ink = th.R.Jasper
						}
						if item.Disabled {
							ink = th.R.Fg3
						} else if item.Checked && !item.Danger {
							_, ink, _ = selectionInks(gtx, th)
							if layered {
								ink = th.R.Paint(spec.Paint.MenuOnInk)
							}
						}
						iconInk := ink
						if layered && ink == th.R.Fg {
							iconInk = th.R.Fg2
						}
						children := make([]layout.FlexChild, 0, 4)
						if item.Icon != nil {
							children = append(children,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									size := dp(gtx, th.Spec().Size.MenuIcon)
									gtx.Constraints = layout.Exact(image.Pt(size, size))
									return IconIn(th, item.Icon).Layout(gtx, iconInk)
								}),
								layout.Rigid(layout.Spacer{Width: unit.Dp(th.Spec().Size.MenuIconGap)}.Layout),
							)
						}
						children = append(children, layout.Flexed(1, menuText(th, th.T.Label, ink, item.Label)))
						switch {
						case item.Checked:
							children = append(children,
								layout.Rigid(layout.Spacer{Width: unit.Dp(th.Spec().Size.MenuShortcutGap)}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									size := dp(gtx, th.Spec().Size.MenuIcon)
									gtx.Constraints = layout.Exact(image.Pt(size, size))
									return IconIn(th, iconMenuCheck).Layout(gtx, ink)
								}),
							)
						case item.Shortcut != "":
							children = append(children,
								layout.Rigid(layout.Spacer{Width: unit.Dp(th.Spec().Size.MenuShortcutGap)}.Layout),
								layout.Rigid(menuText(th, th.T.MonoSm, th.R.Fg3, item.Shortcut)),
							)
						}
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
					})
				})
			}
			var dims layout.Dimensions
			if item.Disabled {
				dims = m.clicks[index].Layout(gtx.Disabled(), row)
			} else {
				dims = m.clicks[index].Layout(gtx, row)
			}
			preview := item.Preview
			if preview == StateRest {
				preview = m.Preview
			}
			focused := (gtx.Focused(&m.clicks[index].Clickable) && m.quiet != index+1) || preview == StateFocus
			focus := focusValue(gtx, th, &m.focus[index], focused && !item.Disabled)
			insideRing(gtx, th, menuRowPlane(gtx, th, dims.Size.X, dims.Size.Y), corner, focus)
			return dims
		})
		m.rail.Layout(gtx, th, &m.list, len(items))
		return layout.Dimensions{Size: gtx.Constraints.Max}
	})
	contentCall := content.Stop()

	overlay := op.Record(gtx.Ops)
	bounds := image.Rectangle{Max: dimensions.Size}
	corner := drawOverlay(outside, th, bounds, spec.Corner.Menu, spec.Paint.Menu, spec.Paint.MenuStroke, spec.Shadow.Menu, 1)
	area := clip.Outline{Path: partPath(gtx, th, bounds, corner)}.Op().Push(gtx.Ops)
	contentCall.Add(gtx.Ops)
	area.Pop()
	presentOverlay(gtx, overlay.Stop(), m.Preview != StateRest, dimensions.Size)
	return dimensions
}

func menuWidth(gtx layout.Context, th *theme.Theme, items []MenuItem) int {
	maximum := min(dp(gtx, th.Spec().Size.MenuWidthMax), gtx.Constraints.Max.X)
	minimum := min(dp(gtx, th.Spec().Size.MenuWidthMin), maximum)
	widest := minimum
	// A long menu uses its bounded width without shaping off-screen labels.
	if float32(len(items)) > th.Spec().Size.MenuVisibleItemsCount {
		return maximum
	}
	var operations op.Ops
	for _, item := range items {
		if item.Divider {
			continue
		}
		fixed := dp(gtx, 2*th.Spec().Size.MenuInset)
		if item.Icon != nil {
			fixed += dp(gtx, th.Spec().Size.MenuIcon+th.Spec().Size.MenuIconGap)
		}
		if item.Checked {
			fixed += dp(gtx, th.Spec().Size.MenuShortcutGap+th.Spec().Size.MenuIcon)
		} else if item.Shortcut != "" {
			measure := gtx
			measure.Constraints.Min = image.Point{}
			measure.Constraints.Max.X = max(0, maximum-fixed-dp(gtx, th.Spec().Size.MenuShortcutGap))
			operations.Reset()
			measure.Ops = &operations
			dims := Label{Style: th.T.MonoSm, Color: th.R.Fg3, MaxLines: 1}.Layout(measure, th, item.Shortcut)
			fixed += dp(gtx, th.Spec().Size.MenuShortcutGap) + dims.Size.X
		}
		measure := gtx
		measure.Constraints.Min = image.Point{}
		measure.Constraints.Max.X = max(0, maximum-fixed)
		operations.Reset()
		measure.Ops = &operations
		dims := Label{Style: th.T.Label, Color: th.R.Fg, MaxLines: 1}.Layout(measure, th, item.Label)
		widest = max(widest, min(maximum, fixed+dims.Size.X))
	}
	return widest
}

func menuText(th *theme.Theme, style theme.TextStyle, ink color.NRGBA, value string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		height := gtx.Constraints.Max.Y
		reference := trackedLine(gtx, th, style, 0, "H", false)
		baseline := (height-reference.ascent-reference.descent)/2 + reference.ascent
		record := op.Record(gtx.Ops)
		dimensions := rawText(th, style, ink, value)(gtx)
		call := record.Stop()
		offset := op.Offset(image.Pt(0, baseline-(dimensions.Size.Y-dimensions.Baseline))).Push(gtx.Ops)
		call.Add(gtx.Ops)
		offset.Pop()
		return layout.Dimensions{Size: image.Pt(dimensions.Size.X, height), Baseline: height - baseline}
	}
}

func (m *Menu) visible(index int) bool {
	return index >= m.list.Position.First && index < m.list.Position.First+m.list.Position.Count
}

// Clicked returns the activated item index.
func (m *Menu) Clicked(gtx layout.Context) (int, bool) {
	for index := range m.clicks {
		if m.pending[index] {
			m.pending[index] = false
			return index, true
		}
		if m.enabled(index) && (m.visible(index) || gtx.Focused(&m.clicks[index].Clickable)) && m.clicks[index].Clicked(gtx) {
			return index, true
		}
	}
	return 0, false
}

func centerY(gtx layout.Context, widget layout.Widget) layout.Dimensions {
	original := gtx.Constraints
	gtx.Constraints.Min.Y = 0
	record := op.Record(gtx.Ops)
	dimensions := widget(gtx)
	call := record.Stop()
	size := original.Constrain(image.Pt(dimensions.Size.X, max(original.Min.Y, dimensions.Size.Y)))
	y := (size.Y - dimensions.Size.Y) / 2
	offset := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	offset.Pop()
	return layout.Dimensions{Size: size, Baseline: dimensions.Baseline + size.Y - dimensions.Size.Y - y}
}

// menuRowPlane is a row's plane, inset inside the menu
func menuRowPlane(gtx layout.Context, th *theme.Theme, width, height int) image.Rectangle {
	inset := dp(gtx, th.Spec().Size.MenuItemInset)
	return image.Rect(inset, 0, max(inset, width-inset), height)
}

// menuItemCorners are an item's corners: the first and the last follow the menu's own, and the
// current choice stands out all round.
func menuItemCorners(gtx layout.Context, th *theme.Theme, first, last, checked bool) corners {
	row := menuRowPlane(gtx, th, gtx.Constraints.Max.X, dp(gtx, th.Spec().Size.MenuItem))
	edge := partCorner(gtx, th, th.Spec().Corner.MenuItemEdge, row)
	c := even(partCorner(gtx, th, th.Spec().Corner.MenuItem, row))
	if first || checked {
		c[0], c[1] = edge, edge
	}
	if last || checked {
		c[2], c[3] = edge, edge
	}
	return c
}

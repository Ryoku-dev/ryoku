package chats

import (
	"image"
	"image/color"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/pages/chatpanel"
	"ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/protocol"
)

const (
	rowHeight  unit.Dp = 60
	headHeight unit.Dp = 32
	indent     unit.Dp = 22
	foldWidth  unit.Dp = 44
)

// chatList is the list pane's body under the frame's "Chats": the filter,
// then the groups with their rows.
type chatList struct {
	filter kit.Segmented
	scroll layout.List
	folded map[string]bool
	rows   map[string]*listRow
	menu   kit.Menu
	// chats taken away with Undo still possible
	hidden map[string]bool
	// the row a drag lifted, which dims in the list while it travels
	dragging string
	dragged  chatpanel.Dragged
	// a row was picked this frame, for a list raised over the chat to close
	navigated bool
	// where the selected row stood this frame, for the frame's selection slab
	selected image.Rectangle
	found    bool
}

type listRow struct {
	click kit.Click
	fold  kit.Click
	drag  widget.Draggable
	menu  struct{}
	armed bool
	hover look.Hover
	press anim.Tween
	// the children's fold turns on a spring
	chevron look.Morph
}

func (l *chatList) row(id string) *listRow {
	if l.rows == nil {
		l.rows = make(map[string]*listRow)
		l.folded = make(map[string]bool)
	}
	row := l.rows[id]
	if row == nil {
		row = &listRow{}
		row.drag.Type = chatpanel.ChatMime
		l.rows[id] = row
	}
	return row
}

func (l *chatList) hide(id string) {
	if l.hidden == nil {
		l.hidden = make(map[string]bool)
	}
	l.hidden[id] = true
}

func (l *chatList) unhide(id string) { delete(l.hidden, id) }

// the list without the chats taken away for the Undo moment, and without
// temporary ones other than the one open: they are not kept
func (l *chatList) snapshot(snapshot state.Snapshot, selected string) state.Snapshot {
	order := make([]string, 0, len(snapshot.Order))
	for _, id := range snapshot.Order {
		if l.hidden[id] || snapshot.Sessions[id].Temporary && id != selected {
			continue
		}
		order = append(order, id)
	}
	snapshot.Order = order
	return snapshot
}

// List draws the list pane's body.
func (p *Page) List(gtx layout.Context, e *env.Env) look.ListDimensions {
	return p.list.layout(gtx, e, p)
}

type listItem struct {
	head  group
	empty bool
	row   *entry
}

func (l *chatList) items(t tree) []listItem {
	var items []listItem
	shown := t.shown(filter(l.filter.Selected))
	for _, at := range shown {
		rows := t.groups[at]
		if len(rows) == 0 && len(shown) > 1 {
			continue
		}
		items = append(items, listItem{head: at})
		if len(rows) == 0 {
			items = append(items, listItem{head: at, empty: true})
		}
		for index := range rows {
			items = append(items, listItem{row: &rows[index]})
		}
	}
	return items
}

func (l *chatList) layout(gtx layout.Context, e *env.Env, p *Page) look.ListDimensions {
	th := e.Theme
	snapshot := l.snapshot(e.Snapshot(), p.selected)
	t := buildTree(snapshot, l.folded)
	l.filter.Labels = []string{
		i18n.T("All"),
		strings.TrimSpace(i18n.T("Needs you") + " " + countWord(t.counts[groupNeeds])),
		strings.TrimSpace(i18n.T("Running") + " " + countWord(t.counts[groupRunning])),
	}
	l.scroll.Axis = layout.Vertical
	size := gtx.Constraints.Max
	filterHeight := gtx.Dp(48)
	look.Place(gtx, image.Rect(0, 0, size.X, filterHeight), func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Inset{Left: th.Sp.S1, Right: th.Sp.S1, Bottom: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return l.filter.Layout(gtx, th.Theme)
		})
	})
	l.filter.Changed()
	items := l.items(t)
	l.found = false
	l.dragging, l.dragged = "", chatpanel.Dragged{}
	body := image.Rect(0, filterHeight, size.X, size.Y)
	look.Place(gtx, body, func(gtx layout.Context) layout.Dimensions {
		if len(items) == 0 {
			return layout.Inset{Top: th.Sp.S4, Left: th.Sp.S3, Right: th.Sp.S3}.Layout(gtx,
				kit.Text(th.Theme, th.T.Caption, th.R.Fg3, i18n.T("Chats you start are kept here, sorted by what they need from you.")))
		}
		return l.scroll.Layout(gtx, len(items), func(gtx layout.Context, index int) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			item := items[index]
			switch {
			case item.row == nil && item.empty:
				return layout.Inset{Left: th.Sp.S3, Bottom: th.Sp.S3}.Layout(gtx, kit.Text(th.Theme, th.T.Caption, th.R.Fg3, emptyWords(item.head)))
			case item.row == nil:
				return l.layoutHead(gtx, th, item.head)
			}
			return l.layoutRow(gtx, e, p, snapshot, *item.row, filterHeight)
		})
	})
	dims := look.ListDimensions{Dimensions: layout.Dimensions{Size: size}}
	if l.found {
		dims.Key = p.selected
	}
	return dims
}

func countWord(n int) string {
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}

func emptyWords(at group) string {
	switch at {
	case groupNeeds:
		return i18n.T("Nothing waits for you.")
	case groupRunning:
		return i18n.T("Nothing is running.")
	}
	return ""
}

func (l *chatList) layoutHead(gtx layout.Context, th *look.Theme, at group) layout.Dimensions {
	ink := th.R.Fg3
	if at == groupNeeds {
		ink = th.R.Amber
	}
	height := gtx.Dp(headHeight)
	return layout.Inset{Left: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = height
		return layout.SW.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: th.Sp.S1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return kit.LayoutSpacedCaps(gtx, th.Theme, th.T.Caption, ink, .06, at.label())
			})
		})
	})
}

func (l *chatList) layoutRow(gtx layout.Context, e *env.Env, p *Page, snapshot state.Snapshot, item entry, top int) layout.Dimensions {
	th := e.Theme
	info := item.info
	row := l.row(info.ID)
	if row.click.Clicked(gtx) {
		e.Navigate(protocol.TabAgent, info.ID)
		l.navigated = true
	}
	if row.fold.Clicked(gtx) {
		l.folded[info.ID] = !l.folded[info.ID]
	}
	l.menuEvents(gtx, e, p, row, info)
	if mime, requested := row.drag.Update(gtx); requested {
		row.drag.Offer(gtx, mime, chatReader(info.ID))
	}
	if row.drag.Dragging() {
		l.dragging, l.dragged = info.ID, chatpanel.Dragged{ID: info.ID, Title: chatTitle(info)}
	}
	width, height := gtx.Constraints.Max.X, gtx.Dp(rowHeight)
	left := gtx.Dp(indent) * item.depth
	foldW := 0
	if item.kids > 0 {
		foldW = gtx.Dp(foldWidth)
	}
	main := image.Rect(left, 0, width-foldW, height)
	kind := tileOf(snapshot, info)
	facts := rowFacts(e, snapshot, info)

	// the row under the drag dims while its ghost travels, so the reader sees what moves
	if l.dragging == info.ID {
		defer dim(gtx, .45)()
	}
	// the drag watches the whole row and lets presses through to the click above it
	offset := op.Offset(main.Min).Push(gtx.Ops)
	sized := func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: main.Size()} }
	row.drag.Layout(gtx, sized, func(gtx layout.Context) layout.Dimensions {
		return chatpanel.Ghost(gtx, th, kind.icon(), kind.tone(), chatTitle(info), facts)
	})
	pass := pointer.PassOp{}.Push(gtx.Ops)
	_, hover := row.hover.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions {
		return row.click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			semantic.LabelOp(chatTitle(info) + ", " + facts).Add(gtx.Ops)
			return layout.Dimensions{Size: main.Size()}
		})
	})
	area := clip.Rect{Max: main.Size()}.Push(gtx.Ops)
	event.Op(gtx.Ops, &row.menu)
	area.Pop()
	pass.Pop()
	offset.Pop()

	selected := info.ID == p.selected
	press := look.Transition(gtx, &row.press, row.click.Pressed(), th.Motion.Press, th.Motion.Press)
	// the list draws its own selection: a row's place in a scrolled, folding tree is only known here
	look.RowWash(gtx, th, image.Rect(left, 0, width, height), hover, press, selected)
	if selected {
		l.found = true
	}
	titleInk, quiet := look.RowInk(th, selected)
	look.Place(gtx, image.Rect(left+gtx.Dp(th.Sp.S2), 0, width-foldW-gtx.Dp(th.Sp.S3), height), func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return tile(gtx, th, kind, 32) }),
			layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = 0
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								switch info.Rel {
								case protocol.RelFork:
									return layout.Inset{Right: th.Sp.S1}.Layout(gtx, look.IconWidget(look.Icon.Fork, 14, quiet))
								case protocol.RelChild:
									return layout.Inset{Right: th.Sp.S1}.Layout(gtx, look.IconWidget(iconChild, 14, quiet))
								}
								return layout.Dimensions{}
							}),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								return kit.Label{Style: th.T.Label, Color: titleInk, MaxLines: 1}.Layout(gtx, th.Theme, chatTitle(info))
							}),
						)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return kit.Label{Style: th.T.Caption, Color: quiet, MaxLines: 1}.Layout(gtx, th.Theme, facts)
					}),
				)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if item.kids > 0 {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: th.Sp.S2}.Layout(gtx, kit.RawText(th.Theme, th.T.Caption, quiet, endWord(snapshot, info, gtx.Now)))
			}),
		)
	})
	if item.kids > 0 {
		l.layoutFold(gtx, th, row, item, image.Rect(width-foldW, 0, width, height), quiet)
	}
	if running(info) && !anim.Reduced() {
		// a running chat says when its words change, once a minute is enough for an age
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Truncate(time.Minute).Add(time.Minute)})
	}
	return layout.Dimensions{Size: image.Pt(width, height)}
}

// the parent's end: how many children, and the chevron that folds them
func (l *chatList) layoutFold(gtx layout.Context, th *look.Theme, row *listRow, item entry, at image.Rectangle, ink color.NRGBA) {
	look.Place(gtx, at, func(gtx layout.Context) layout.Dimensions {
		return row.fold.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			label := i18n.T("Show the chats it started")
			if item.open {
				label = i18n.T("Hide the chats it started")
			}
			semantic.LabelOp(label).Add(gtx.Ops)
			gtx.Constraints.Min = gtx.Constraints.Max
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				glyph := look.Icon.ExpandMore
				if !item.open {
					glyph = look.Icon.ChevronRight
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(kit.RawText(th.Theme, th.T.Caption, ink, strconv.Itoa(item.kids))),
					layout.Rigid(layout.Spacer{Width: th.Sp.S1}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return row.chevron.Layout(gtx, th, glyph, ink, 16) }),
				)
			})
		})
	})
}

// a press of the second button opens the row's menu where it was pressed, on release
func (l *chatList) menuEvents(gtx layout.Context, e *env.Env, p *Page, row *listRow, info protocol.SessionInfo) {
	for {
		raw, ok := gtx.Event(pointer.Filter{Target: &row.menu, Kinds: pointer.Press | pointer.Release | pointer.Cancel})
		if !ok {
			return
		}
		pointed, ok := raw.(pointer.Event)
		if !ok {
			continue
		}
		switch pointed.Kind {
		case pointer.Press:
			row.armed = pointed.Buttons == pointer.ButtonSecondary
		case pointer.Cancel:
			row.armed = false
		case pointer.Release:
			if row.armed {
				row.armed = false
				l.openMenu(e, p, info)
			}
		}
	}
}

func (l *chatList) openMenu(e *env.Env, p *Page, info protocol.SessionInfo) {
	items := append([]kit.MenuItem(nil), menuItems...)
	items[menuFork].Disabled = info.Turns == 0 || info.Temporary
	items[menuLink].Disabled = p.selected == "" || p.selected == info.ID
	items[menuStop].Disabled = !busy(info)
	tag := &l.menu
	e.Overlays.OpenAt(tag, e.Overlays.Pointer(), func(gtx layout.Context) layout.Dimensions {
		dims := l.menu.Layout(gtx, e.Theme.Theme, items)
		if item, ok := l.menu.Clicked(gtx); ok {
			e.Overlays.Close(tag)
			p.act(e, info, item)
		}
		return dims
	})
}

// tile is a row's leading tile; a question shows a question mark, which no glyph of the set draws
func tile(gtx layout.Context, th *look.Theme, kind tileKind, size unit.Dp) layout.Dimensions {
	if kind != tileQuestion {
		return chatpanel.Tile(gtx, th, kind.icon(), kind.tone(), size)
	}
	side := gtx.Dp(size)
	bounds := image.Rect(0, 0, side, side)
	kit.Fill(gtx, th.Theme, bounds, gtx.Dp(th.Cut.Small), th.R.Stone3)
	gtx.Constraints = layout.Exact(bounds.Max)
	return layout.Center.Layout(gtx, kit.RawText(th.Theme, th.T.Label, th.R.Stone(palette.Attention), "?"))
}

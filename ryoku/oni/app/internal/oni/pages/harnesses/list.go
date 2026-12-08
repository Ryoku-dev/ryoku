package harnesses

import (
	"image"

	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

var (
	iconRefresh = kit.Icon(symbols.Refresh)
	iconAdd     = kit.Icon(symbols.Add)
	iconBrowser = kit.Icon(symbols.DesktopWindows)
	iconOpens   = kit.Icon(symbols.ChevronRight)
)

const (
	rowHeight = unit.Dp(62)
	rowGap    = unit.Dp(4)
	// rowBleed is the room the list keeps around its rows, so a row's
	// focus ring is drawn whole
	rowBleed = unit.Dp(4)
)

type rowState struct {
	kit.Click
	hover, focus anim.Tween
	marks        [3]mark
	// enter carries a row that was just registered into the list
	enter anim.Tween
	fresh bool
}

// listPane is the index of the page: every registered harness with its
// three marks, and the way to register another at its foot.
type listPane struct {
	rows   map[string]*rowState
	list   widgets.List
	rail   kit.ScrollRail
	slide  anim.Tween
	shown  bool
	primed bool

	refresh kit.IconPlaque
	add     widgets.Opener
	// browser opens Browser use in the work pane.
	browser kit.Plaque
	// start opens the harness the first step is about, in a window too
	// narrow to show it beside the list
	start kit.Plaque
}

func (l *listPane) row(id string) *rowState {
	if l.rows == nil {
		l.rows = map[string]*rowState{}
	}
	state := l.rows[id]
	if state == nil {
		// a row that appears after the first frame was registered just now
		state = &rowState{fresh: l.primed}
		l.rows[id] = state
	}
	return state
}

// update takes presses and the arrow keys. A press or an arrow shows the
// harness in the work pane; the arrows carry the keyboard focus with them.
func (p *Page) updateList(gtx layout.Context) {
	l := &p.pane
	list := p.reg.list
	for index, h := range list {
		state := l.row(h.ID)
		if state.Clicked(gtx) {
			p.show(h.ID)
			p.detail = true
			// the pressed row takes the keyboard, so the arrows go on from it
			gtx.Execute(key.FocusCmd{Tag: &state.Clickable})
		}
		tag := &state.Clickable
		for {
			raw, ok := gtx.Event(
				key.Filter{Focus: tag, Name: key.NameUpArrow}, key.Filter{Focus: tag, Name: key.NameDownArrow},
				key.Filter{Focus: tag, Name: key.NameHome}, key.Filter{Focus: tag, Name: key.NameEnd},
			)
			if !ok {
				break
			}
			pressed, isKey := raw.(key.Event)
			if !isKey || pressed.State != key.Press {
				continue
			}
			to := index
			switch pressed.Name {
			case key.NameUpArrow:
				to = max(index-1, 0)
			case key.NameDownArrow:
				to = min(index+1, len(list)-1)
			case key.NameHome:
				to = 0
			case key.NameEnd:
				to = len(list) - 1
			}
			if to == index {
				continue
			}
			p.show(list[to].ID)
			gtx.Execute(key.FocusCmd{Tag: &l.row(list[to].ID).Clickable})
			if first := l.list.Position.First; to < first || to >= first+l.list.Position.Count-1 {
				l.list.ScrollTo(to)
			}
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	l.primed = true
}

func (p *Page) layoutList(gtx layout.Context, env *pages.Env) layout.Dimensions {
	th, l := env.Th, &p.pane
	size := gtx.Constraints.Max
	p.updateList(gtx)
	if l.refresh.Clicked(gtx) {
		p.check(env.Conn, everyone)
	}
	if l.add.Clicked(gtx) {
		p.add.show(&l.add.Clickable)
		widgets.Grow(gtx, &p.add.dialog, l.add.Anchor())
	}

	if l.browser.Clicked(gtx) {
		p.showBrowser, p.detail = true, true
	}

	top := gtx.Dp(th.Sp.S4)
	headHeight := gtx.Dp(32)
	count, countDims := record(gtx, caps(th, th.R.Fg2, i18n.Tf("%d registered", len(p.reg.list))))
	place(gtx, image.Pt(gtx.Dp(16), top+(headHeight-countDims.Size.Y)/2), count)
	checking := p.reg.slot(everyone, slotCheck)
	l.refresh.Kind, l.refresh.Small, l.refresh.Icon = kit.PlaqueQuiet, true, iconRefresh
	l.refresh.Description, l.refresh.Busy = i18n.T("Check every harness again"), checking.busy
	refresh, refreshDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return l.refresh.Layout(gtx, th) })
	place(gtx, image.Pt(size.X-refreshDims.Size.X, top+(headHeight-refreshDims.Size.Y)/2), refresh)

	bottom := size.Y - gtx.Dp(th.Sp.S4)
	l.add.Kind, l.add.Icon, l.add.Label = kit.PlaqueTonal, iconAdd, i18n.T("Add a harness")
	add, addDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = size.X
		return l.add.Layout(gtx, th)
	})
	bottom -= addDims.Size.Y
	place(gtx, image.Pt(0, bottom), add)
	bottom -= gtx.Dp(th.Sp.S2)
	l.browser.Kind, l.browser.Icon, l.browser.Label = kit.PlaqueLine, iconBrowser, i18n.T("Browser use")
	if p.showBrowser && p.detailVisible() {
		l.browser.Kind = kit.PlaqueTonal
	}
	browser, browserDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = size.X
		return l.browser.Layout(gtx, th)
	})
	bottom -= browserDims.Size.Y
	place(gtx, image.Pt(0, bottom), browser)
	bottom -= gtx.Dp(th.Sp.S3)
	if checking.failure != "" {
		note, noteDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = size.X
			return prose(th, th.T.Detail, th.R.Jasper, checking.failure)(gtx)
		})
		bottom -= noteDims.Size.Y
		place(gtx, image.Pt(gtx.Dp(4), bottom), note)
		bottom -= gtx.Dp(th.Sp.S2)
	}

	bleed := gtx.Dp(rowBleed)
	// what to do first, while nothing is connected and the detail that says so is not beside the list
	hintTop := top + headHeight + gtx.Dp(th.Sp.S2)
	hint, hintDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return p.layoutFirstStep(gtx, env, size.X) })
	place(gtx, image.Pt(0, hintTop), hint)
	rowsTop := hintTop - bleed
	if hintDims.Size.Y > 0 {
		rowsTop += hintDims.Size.Y + gtx.Dp(th.Sp.S2)
	}
	at(gtx, image.Pt(-bleed, rowsTop), image.Pt(size.X+2*bleed, bottom-rowsTop), func(gtx layout.Context) layout.Dimensions {
		return p.layoutRows(gtx, env)
	})
	return layout.Dimensions{Size: size}
}

// layoutRows draws the scrolling rows over the one selection wash that
// glides between them.
func (p *Page) layoutRows(gtx layout.Context, env *pages.Env) layout.Dimensions {
	th, l := env.Th, &p.pane
	size := gtx.Constraints.Max
	list := p.reg.list
	l.list.Axis = layout.Vertical
	height, between, bleed := gtx.Dp(rowHeight), gtx.Dp(rowGap), gtx.Dp(rowBleed)
	width := size.X - 2*bleed
	area := clip.Rect(image.Rectangle{Max: size}).Push(gtx.Ops)
	defer area.Pop()

	macro := op.Record(gtx.Ops)
	l.list.Layout(gtx, len(list), func(gtx layout.Context, index int) layout.Dimensions {
		at(gtx, image.Pt(bleed, bleed), image.Pt(width, height), func(gtx layout.Context) layout.Dimensions {
			return p.layoutRow(gtx, env, list[index], l.row(list[index].ID))
		})
		return layout.Dimensions{Size: image.Pt(size.X, height+between)}
	})
	rows := macro.Stop()

	// a row is marked as the one shown only while its detail is on screen
	selected := -1
	if p.detailVisible() && !p.showBrowser {
		selected = p.reg.index(p.current)
	}
	if selected >= 0 {
		if !l.shown {
			l.slide = anim.Tween{}
		}
		l.slide.Duration, l.slide.Ease = th.Motion.Select, anim.EaseChisel
		l.slide.Set(gtx, float32(selected*(height+between)))
		scrolled := l.list.Position.First*(height+between) + l.list.Position.Offset
		y := int(l.slide.Value(gtx)+.5) - scrolled + bleed
		kit.Fill(gtx, th, image.Rect(bleed, y, bleed+width, y+height), rowCut(gtx, th), th.R.Select())
	}
	l.shown = selected >= 0
	rows.Add(gtx.Ops)
	l.rail.Layout(gtx, th, &l.list.List, len(list))
	return layout.Dimensions{Size: size}
}

// rowCut is the corner of a list row: square in Lithic, as its lists are,
// and the design's own in a round one.
func rowCut(gtx layout.Context, th *theme.Theme) int {
	if th.Design.Profile().Round {
		return gtx.Dp(th.Cut.Small)
	}
	return 0
}

func (p *Page) layoutRow(gtx layout.Context, env *pages.Env, h wire.Harness, state *rowState) layout.Dimensions {
	th := env.Th
	size := gtx.Constraints.Max
	bounds := image.Rectangle{Max: size}
	cut := rowCut(gtx, th)
	selected := h.ID == p.current && p.detailVisible() && !p.showBrowser
	status := rowStatus(h, env.Snap.Status.Shield)

	state.enter.Duration, state.enter.Ease = th.Motion.Move, anim.EaseChisel
	if state.fresh {
		state.fresh = false
		state.enter.Set(gtx, 0)
	}
	state.enter.Set(gtx, 1)
	arrived := state.enter.Value(gtx)
	if arrived < 1 {
		defer paint.PushOpacity(gtx.Ops, arrived).Pop()
		defer op.Offset(image.Pt(int(float32(gtx.Dp(16))*(arrived-1)), 0)).Push(gtx.Ops).Pop()
	}

	dims := state.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(h.Name).Add(gtx.Ops)
		semantic.SelectedOp(selected).Add(gtx.Ops)
		semantic.DescriptionOp(status).Add(gtx.Ops)
		if hover := hoverValue(gtx, th, &state.hover, state.Hovered()); hover > 0 {
			ink := th.R.Hover()
			if state.Pressed() {
				ink = th.R.Press()
			}
			kit.Fill(gtx, th, bounds, cut, withAlpha(ink, hover))
		}
		kit.ToneMark(gtx, th, bounds, tone(h))

		strong, quiet := th.R.Fg, th.R.Fg2
		if selected && th.R.OnContainer.A != 0 {
			// text on the selection wash takes the ink made for it, all of it
			strong = th.R.OnContainer
			quiet = strong
		}
		left, right := gtx.Dp(16), gtx.Dp(12)
		side, between := unit.Dp(18), gtx.Dp(8)
		x := size.X - right
		if !p.wide {
			// the list is the whole page here: a row says it opens its detail
			chevron := gtx.Dp(20)
			offset := op.Offset(image.Pt(x-chevron, (size.Y-chevron)/2)).Push(gtx.Ops)
			glyph(gtx, iconOpens, 20, quiet)
			offset.Pop()
			x -= chevron + between
		}
		marks := signs(h, env.Snap.Status.Shield)
		for index := len(marks) - 1; index >= 0; index-- {
			x -= gtx.Dp(side)
			offset := op.Offset(image.Pt(x, (size.Y-gtx.Dp(side))/2)).Push(gtx.Ops)
			state.marks[index].layout(gtx, th, marks[index], side, strong)
			offset.Pop()
			x -= between
		}

		room := x - left
		sealSide := unit.Dp(18)
		if h.ID == p.reg.chosen {
			room -= gtx.Dp(sealSide) + between
		}
		name, nameDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = max(0, room)
			return line(th, th.T.Row, strong, h.Name)(gtx)
		})
		facts, factsDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = max(0, x-left)
			return line(th, mono(th, 11), quiet, rowFacts(h))(gtx)
		})
		// the state in words: the icons are the quick read, this is the sure one
		words, wordsDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = max(0, x-left)
			return line(th, th.T.Detail, quiet, status)(gtx)
		})
		inner := gtx.Dp(2)
		block := nameDims.Size.Y + inner + factsDims.Size.Y + inner + wordsDims.Size.Y
		y := (size.Y - block) / 2
		place(gtx, image.Pt(left, y), name)
		if h.ID == p.reg.chosen {
			offset := op.Offset(image.Pt(left+nameDims.Size.X+between, y+(nameDims.Size.Y-gtx.Dp(sealSide))/2)).Push(gtx.Ops)
			seal(gtx, th, sealSide)
			offset.Pop()
		}
		place(gtx, image.Pt(left, y+nameDims.Size.Y+inner), facts)
		place(gtx, image.Pt(left, y+nameDims.Size.Y+inner+factsDims.Size.Y+inner), words)
		return layout.Dimensions{Size: size}
	})
	kit.FocusRingAlpha(gtx, th, bounds, cut, focusValue(gtx, th, &state.focus, gtx.Focused(&state.Clickable)))
	return dims
}

// rowFacts is a row's second line: the driver and the version found. What
// is not found is said in the line below it.
func rowFacts(h wire.Harness) string {
	if !h.Installed || h.Version == "" {
		return h.Driver
	}
	return h.Driver + "  " + h.Version
}

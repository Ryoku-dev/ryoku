package models

import (
	"image"

	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/app/internal/oni/widgets"
)

// rowGap is the space between two rows of a list pane, in dp.
const rowGap = 2

type rowState struct {
	click        kit.Click
	hover, focus anim.Tween
	enter        arrival
	arriving     bool
}

// rowList is a list pane's rows: flat on the pane, one of them chosen, with
// one selection wash that travels between them. Every row is a Tab stop;
// from a row the arrows, Home and End move the choice and the focus.
type rowList struct {
	list widgets.List
	rail kit.ScrollRail
	rows []rowState

	wash      anim.Tween
	washReady bool
	chosen    int
	chose     bool
	reveal    int
	revealing bool
	focus     int
	focusing  bool
	// byKey marks a choice the arrows made, which a list in a dialog only walks
	byKey bool

	// Heads names the group a row opens: Heads[i], when it is not empty, is
	// set over row i. Nil means the rows stand in one run.
	Heads []string
	tops  []int
}

// headHeight is a group head's height in dp.
const headHeight = 30

func (l *rowList) head(index int) string {
	if index < len(l.Heads) {
		return l.Heads[index]
	}
	return ""
}

// Chosen reports one change of the chosen row, by pointer or by key.
func (l *rowList) Chosen() (int, bool) {
	chose := l.chose
	l.chose = false
	return l.chosen, chose
}

// Arrive plays the entrance of the row at index the next time it is drawn.
func (l *rowList) Arrive(index int) {
	l.ensure(index + 1)
	l.rows[index].arriving = true
}

// Reveal scrolls the row at index into view on the next frame.
func (l *rowList) Reveal(index int) { l.reveal, l.revealing = index, true }

// Focus hands the keyboard to the row at index on the next frame.
func (l *rowList) Focus(index int) { l.focus, l.focusing = index, true }

func (l *rowList) ensure(count int) {
	for len(l.rows) < count {
		l.rows = append(l.rows, rowState{})
	}
}

// Layout draws count rows of one height in the pane it is given. row draws
// the row at index and names it for a screen reader.
func (l *rowList) Layout(gtx layout.Context, th *theme.Theme, count, selected int, rowHeight unit.Dp, row func(gtx layout.Context, index int, chosen bool) layout.Dimensions) layout.Dimensions {
	l.ensure(count)
	l.rows = l.rows[:count]
	l.list.Axis = layout.Vertical
	size := gtx.Constraints.Max
	height := gtx.Dp(rowHeight)
	step := height + gtx.Dp(rowGap)
	headed := gtx.Dp(headHeight)
	// tops[i] is where item i begins, its head included; one more entry closes the run
	l.tops = l.tops[:0]
	run := 0
	for index := range count {
		l.tops = append(l.tops, run)
		if l.head(index) != "" {
			run += headed
		}
		run += step
	}
	l.tops = append(l.tops, run)
	rowTop := func(index int) int {
		if l.head(index) != "" {
			return l.tops[index] + headed
		}
		return l.tops[index]
	}

	for index := range l.rows {
		state := &l.rows[index]
		if state.click.Clicked(gtx) {
			l.chosen, l.chose, l.byKey = index, true, false
		}
		for {
			tag := &state.click.Clickable
			event, ok := gtx.Event(
				key.Filter{Focus: tag, Name: key.NameUpArrow}, key.Filter{Focus: tag, Name: key.NameDownArrow},
				key.Filter{Focus: tag, Name: key.NameHome}, key.Filter{Focus: tag, Name: key.NameEnd},
			)
			if !ok {
				break
			}
			pressed, ok := event.(key.Event)
			if !ok || pressed.State != key.Press {
				continue
			}
			next := index
			switch pressed.Name {
			case key.NameUpArrow:
				next = max(0, index-1)
			case key.NameDownArrow:
				next = min(count-1, index+1)
			case key.NameHome:
				next = 0
			case key.NameEnd:
				next = count - 1
			}
			if next != index {
				l.chosen, l.chose, l.byKey = next, true, true
				l.Reveal(next)
				l.Focus(next)
			}
		}
	}
	scrolled := 0
	if first := l.list.Position.First; first >= 0 && first < len(l.tops) {
		scrolled = l.tops[first] + l.list.Position.Offset
	}
	if l.revealing && l.reveal >= 0 && l.reveal < count {
		top := scrolled
		switch {
		case l.tops[l.reveal] < top:
			top = l.tops[l.reveal]
		case rowTop(l.reveal)+height > top+size.Y:
			top = rowTop(l.reveal) + height - size.Y
		}
		first := 0
		for first+1 < count && l.tops[first+1] <= top {
			first++
		}
		l.list.Position.First, l.list.Position.Offset, l.list.Position.BeforeEnd = first, top-l.tops[first], true
		scrolled = top
	}
	l.revealing = false
	if l.focusing && l.focus >= 0 && l.focus < count {
		gtx.Execute(key.FocusCmd{Tag: &l.rows[l.focus].click.Clickable})
	}
	l.focusing = false

	washInk := selectionWash(th)
	cut := rowCut(gtx, th)
	gtx.Constraints = layout.Exact(size)
	// the rail rides the pane's edge, so the rows and the wash stop short of it
	lane := gtx.Dp(th.Sp.S2)
	rowsGtx := gtx
	rowsGtx.Constraints = layout.Exact(image.Pt(max(0, size.X-lane), size.Y))
	rows, _ := rec(rowsGtx, func(gtx layout.Context) layout.Dimensions {
		return l.list.Layout(gtx, count, func(gtx layout.Context, index int) layout.Dimensions {
			state := &l.rows[index]
			width := gtx.Constraints.Max.X
			bounds := image.Rect(0, 0, width, height)
			lead := 0
			if head := l.head(index); head != "" {
				lead = headed
				call, dims := rec(gtx, func(gtx layout.Context) layout.Dimensions { return caps(gtx, th, th.R.Fg2, head) })
				at(gtx, image.Pt(gtx.Dp(th.Sp.S3), lead-dims.Size.Y-gtx.Dp(6)), call)
			}
			under := op.Offset(image.Pt(0, lead)).Push(gtx.Ops)
			if state.arriving {
				state.arriving = false
				state.enter.start(gtx, th)
			}
			done := state.enter.push(gtx)
			rowGtx := gtx
			rowGtx.Constraints = layout.Exact(bounds.Size())
			state.click.Layout(rowGtx, func(gtx layout.Context) layout.Dimensions {
				semantic.Button.Add(gtx.Ops)
				semantic.SelectedOp(index == selected).Add(gtx.Ops)
				hover := ease(gtx, th, &state.hover, state.click.Hovered() && index != selected)
				if hover > 0 {
					kit.Fill(gtx, th, bounds, cut, palette.WithAlpha(th.R.Hover(), hover))
				}
				if state.click.Pressed() {
					kit.Fill(gtx, th, bounds, cut, th.R.Press())
				}
				row(gtx, index, index == selected)
				return layout.Dimensions{Size: bounds.Size()}
			})
			state.focus.Duration, state.focus.Ease = th.Motion.FocusIn, anim.EaseChisel
			focused := float32(0)
			if gtx.Focused(&state.click.Clickable) {
				focused = 1
			}
			state.focus.Set(gtx, focused)
			if ring := state.focus.Value(gtx); ring > 0 {
				// inside the row: the list clips at its own edge, where a ring outside would be cut
				kit.Stroke(gtx, th, bounds, cut, px(gtx), palette.WithAlpha(th.R.Fg2, ring))
			}
			done()
			under.Pop()
			return layout.Dimensions{Size: image.Pt(width, lead+step)}
		})
	})

	if selected >= 0 && selected < count {
		l.wash.Duration, l.wash.Ease = th.Motion.Move, anim.EaseOutCubic
		target := float32(rowTop(selected))
		if !l.washReady {
			l.wash = anim.Tween{Duration: th.Motion.Move, Ease: anim.EaseOutCubic}
			l.washReady = true
		}
		l.wash.Set(gtx, target)
		// read after the rows are laid out, so the wash scrolls in the same frame as they do
		if first := l.list.Position.First; first >= 0 && first < len(l.tops) {
			scrolled = l.tops[first] + l.list.Position.Offset
		}
		y := int(l.wash.Value(gtx)+.5) - scrolled
		area := clip.Rect(image.Rectangle{Max: size}).Push(gtx.Ops)
		kit.Fill(gtx, th, image.Rect(0, y, size.X-lane, y+height), cut, washInk)
		area.Pop()
	} else {
		l.washReady = false
	}
	rows.Add(gtx.Ops)
	l.rail.Layout(gtx, th, &l.list.List, count)
	return layout.Dimensions{Size: size}
}

// ease runs a hover wash in and out on the kit's hover durations.
func ease(gtx layout.Context, th *theme.Theme, tween *anim.Tween, on bool) float32 {
	tween.Ease = anim.EaseChisel
	if on && gtx.Source.Enabled() {
		tween.Set(gtx, 1)
		tween.Duration = th.Motion.HoverIn
	} else {
		tween.Set(gtx, 0)
		tween.Duration = th.Motion.HoverOut
	}
	return tween.Value(gtx)
}

// scroller is a work pane's scrolling column: its parts one under another
// with the kit's scroll rail at the edge.
type scroller struct {
	list widgets.List
	rail kit.ScrollRail
}

func (s *scroller) Layout(gtx layout.Context, th *theme.Theme, gap unit.Dp, parts ...layout.Widget) layout.Dimensions {
	s.list.Axis = layout.Vertical
	size := gtx.Constraints.Max
	gtx.Constraints = layout.Exact(size)
	// the rail rides the pane's edge, so the column stops short of it
	lane := gtx.Dp(th.Sp.S3)
	s.list.Layout(gtx, len(parts), func(gtx layout.Context, index int) layout.Dimensions {
		gtx.Constraints = layout.Constraints{Min: image.Pt(size.X-lane, 0), Max: image.Pt(size.X-lane, gtx.Constraints.Max.Y)}
		dims := parts[index](gtx)
		foot := gtx.Dp(gap)
		if index == len(parts)-1 {
			foot = gtx.Dp(th.Sp.S4)
		}
		return layout.Dimensions{Size: image.Pt(size.X, dims.Size.Y+foot)}
	})
	s.rail.Layout(gtx, th, &s.list.List, len(parts))
	return layout.Dimensions{Size: size}
}

// top scrolls the column back to its start, for when what it shows changes.
func (s *scroller) top() { s.list.Position = layout.Position{BeforeEnd: true} }

// split stands a list pane beside a work pane with a hairline between
// them. A stage too narrow for both shows the work pane when one row is
// open and the list otherwise.
type split struct {
	back kit.Plaque
	// open says the reader went from the list into a row, which is what a
	// narrow stage shows the work pane for.
	open bool
}

// narrowSplit is the width under which the two panes no longer stand side by side.
// A list pane needs about 300 dp before a row's second line and its state
// both fit, so a compact window goes list first, then the row.
const narrowSplit = 720

func (s *split) Layout(gtx layout.Context, th *theme.Theme, back string, list, work layout.Widget) layout.Dimensions {
	size := gtx.Constraints.Max
	if size.X < gtx.Dp(narrowSplit) {
		if !s.open {
			return sized(gtx, image.Rectangle{Max: size}, list)
		}
		s.back.Kind, s.back.Small, s.back.Icon, s.back.Label = kit.PlaqueQuiet, true, iconBack, back
		if s.back.Clicked(gtx) {
			s.open = false
		}
		call, dims := rec(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Point{}
			return s.back.Layout(gtx, th)
		})
		at(gtx, image.Point{}, call)
		top := dims.Size.Y + gtx.Dp(th.Sp.S2)
		sized(gtx, image.Rect(0, top, size.X, size.Y), work)
		return layout.Dimensions{Size: size}
	}
	listWidth := min(max(size.X*34/100, gtx.Dp(232)), gtx.Dp(340))
	gap := gtx.Dp(th.Sp.S3)
	sized(gtx, image.Rect(0, 0, listWidth, size.Y), list)
	rule := listWidth + gap
	hair(gtx, th, image.Rect(rule, 0, rule+px(gtx), size.Y))
	sized(gtx, image.Rect(rule+px(gtx)+gap, 0, size.X, size.Y), work)
	return layout.Dimensions{Size: size}
}

// offsetOp is a pushed offset that pops itself, for one-line placements.
func offsetBy(gtx layout.Context, point image.Point, w layout.Widget) layout.Dimensions {
	stack := op.Offset(point).Push(gtx.Ops)
	dims := w(gtx)
	stack.Pop()
	return dims
}

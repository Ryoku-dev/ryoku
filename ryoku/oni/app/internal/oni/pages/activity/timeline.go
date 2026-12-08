package activity

import (
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
)

// timeline is the list: the feed's entries as rows under day heads, newest
// first, with the keys that walk it and the mark that says more arrived.
type timeline struct {
	list widgets.List
	rail kit.ScrollRail

	rows   []row
	states map[string]*rowState
	// built is the feed's revision the rows were made from, and day the
	// date they were made on: "Today" moves at midnight.
	built int
	day   string

	names names
	zone  *time.Location

	// cursor is the row the keys act on. keys is true while the keyboard
	// moved it last, which is when its ring shows.
	cursor                 int
	focused, keys, clicked bool
	// want is a row to bring into view, or -1.
	want    int
	heights map[int]int

	marker   kit.Plaque
	markerIn anim.Tween
	again    kit.Plaque
	clear    kit.Plaque
	next     kit.Plaque
	// swap fades the list in when the filter or the search changed.
	swap    anim.Tween
	swapped string

	// pick is a filter the list asks the page to choose, or -1; reset asks
	// it to show everything again and goTo names a page to open.
	pick  int
	reset bool
	goTo  string
}

func newTimeline() timeline {
	return timeline{list: widgets.List{List: layout.List{Axis: layout.Vertical}}, states: map[string]*rowState{}, cursor: -1, want: -1, pick: -1, built: -1}
}

// atTop reports whether the reader looks at the newest entry.
func (t *timeline) atTop() bool {
	return t.list.Position.First == 0 && t.list.Position.Offset == 0
}

// state finds what a row keeps between frames; a row seen for the first
// time stands, unless the feed said it just arrived.
func (t *timeline) state(gtx layout.Context, key string) *rowState {
	st := t.states[key]
	if st == nil {
		st = &rowState{}
		st.arrive.Set(gtx, 1)
		t.states[key] = st
	}
	return st
}

// rebuild makes the rows again when the feed or the day moved, keeps the
// cursor on its row and starts the arrival of what just joined.
func (t *timeline) rebuild(gtx layout.Context, env *pages.Env, f *feed) {
	now := env.Now()
	day := now.Format("2006-01-02")
	t.names, t.zone = pages.HarnessNames(env.Snap.Harnesses), now.Location()
	if f.revision == t.built && day == t.day {
		return
	}
	held := ""
	if t.cursor >= 0 && t.cursor < len(t.rows) {
		held = t.rows[t.cursor].key
	}
	fold := f.filter == filterAll && f.query == ""
	t.rows = build(f.entries, t.zone, fold, f.more)
	t.built, t.day = f.revision, day

	arrived := make(map[string]bool, len(f.arrived))
	for _, id := range f.arrived {
		arrived[id] = true
	}
	f.arrived = nil
	keep := make(map[string]bool, len(t.rows))
	t.cursor = -1
	for index, r := range t.rows {
		keep[r.key] = true
		if r.key == held {
			t.cursor = index
		}
		if r.kind == rowEntry && arrived[r.key] && t.states[r.key] == nil {
			st := &rowState{}
			st.arrive = anim.Tween{Duration: env.Th.Motion.Move, Ease: anim.EaseChisel}
			st.arrive.Set(gtx, 0)
			st.arrive.Set(gtx, 1)
			st.lit = anim.Tween{Duration: 4 * env.Th.Motion.Move, Ease: anim.EaseChisel}
			st.lit.Set(gtx, 1)
			st.lit.Set(gtx, 0)
			t.states[r.key] = st
		}
	}
	for key := range t.states {
		if !keep[key] {
			delete(t.states, key)
		}
	}
}

// step moves the cursor by rows, over the day heads.
func (t *timeline) step(by int) {
	if len(t.rows) == 0 {
		return
	}
	at := t.cursor
	if at < 0 {
		at = -1
		if by < 0 {
			at = len(t.rows)
		}
	}
	direction := 1
	if by < 0 {
		direction, by = -1, -by
	}
	for ; by > 0; by-- {
		next := at + direction
		for next >= 0 && next < len(t.rows) && t.rows[next].kind == rowDay {
			next += direction
		}
		if next < 0 || next >= len(t.rows) {
			break
		}
		at = next
	}
	if at >= 0 && at < len(t.rows) && t.rows[at].kind != rowDay {
		t.cursor, t.want, t.keys = at, at, true
	}
}

// keysIn reads the keys while the list has the focus.
func (t *timeline) keysIn(gtx layout.Context) {
	filters := []event.Filter{key.FocusFilter{Target: t}}
	names := []key.Name{key.NameUpArrow, key.NameDownArrow, key.NameHome, key.NameEnd, key.NamePageUp, key.NamePageDown, key.NameReturn, key.NameEnter, key.NameSpace}
	if t.cursor >= 0 && t.cursor < len(t.rows) {
		if st := t.states[t.rows[t.cursor].key]; st != nil && st.open {
			// only an open row asks for Escape, so the key still closes what is above the page
			names = append(names, key.NameEscape)
		}
	}
	for _, name := range names {
		filters = append(filters, key.Filter{Focus: t, Name: name})
	}
	for {
		raw, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		switch e := raw.(type) {
		case key.FocusEvent:
			t.focused = e.Focus
			if e.Focus {
				t.keys = !t.clicked
				if t.cursor < 0 {
					t.step(1)
					t.keys = !t.clicked
				}
			}
			t.clicked = false
		case key.Event:
			if e.State != key.Press {
				continue
			}
			switch e.Name {
			case key.NameUpArrow:
				t.step(-1)
			case key.NameDownArrow:
				t.step(1)
			case key.NamePageUp:
				t.step(-8)
			case key.NamePageDown:
				t.step(8)
			case key.NameHome:
				t.cursor = -1
				t.step(1)
			case key.NameEnd:
				t.cursor = -1
				t.step(-1)
			case key.NameReturn, key.NameEnter, key.NameSpace:
				if t.cursor >= 0 && t.cursor < len(t.rows) {
					if st := t.states[t.rows[t.cursor].key]; st != nil {
						st.open = !st.open
						t.want, t.keys = t.cursor, true
					}
				}
			case key.NameEscape:
				if st := t.states[t.rows[t.cursor].key]; st != nil {
					st.open = false
				}
			}
			gtx.Execute(op.InvalidateCmd{})
		}
	}
}

// reveal scrolls the wanted row into view using the heights the last
// layout measured, and keeps asking until it stands whole.
func (t *timeline) reveal(gtx layout.Context, viewport int) {
	if t.want < 0 || t.want >= len(t.rows) {
		t.want = -1
		return
	}
	pos := &t.list.Position
	switch {
	case t.want < pos.First, t.want == pos.First && pos.Offset > 0:
		pos.First, pos.Offset = t.want, 0
		// a day's first row comes with its head
		if t.want > 0 && t.rows[t.want-1].kind == rowDay {
			pos.First = t.want - 1
		}
	case t.want >= pos.First+pos.Count:
		pos.First, pos.Offset = max(0, t.want-1), 0
	default:
		y := -pos.Offset
		for index := pos.First; index < t.want; index++ {
			y += t.heights[index]
		}
		if over := y + t.heights[t.want] - viewport; over > 0 && t.heights[t.want] <= viewport {
			pos.Offset += over
		} else {
			t.want = -1
			return
		}
	}
	gtx.Execute(op.InvalidateCmd{})
}

// layout draws the list in the pane it is given; the rows stand in a column
// of the given width, side in from the left.
func (t *timeline) layout(gtx layout.Context, env *pages.Env, f *feed, side, column int) layout.Dimensions {
	th := env.Th
	size := gtx.Constraints.Max
	gtx.Constraints = layout.Exact(size)
	t.rebuild(gtx, env, f)
	if t.marker.Clicked(gtx) {
		f.release()
		t.list.Position = layout.Position{}
		t.rebuild(gtx, env, f)
	}
	if t.again.Clicked(gtx) {
		f.retry(env)
	}
	if t.clear.Clicked(gtx) {
		t.reset = true
	}
	if t.next.Clicked(gtx) {
		t.goTo = t.nextPage(env, f)
	}

	// the list is one stop for Tab; its keys are asked for before its rows so their areas lie over this one
	focus := clip.Rect(image.Rectangle{Max: size}).Push(gtx.Ops)
	event.Op(gtx.Ops, t)
	focus.Pop()
	t.keysIn(gtx)

	view := f.filterKey()
	t.swap.Duration, t.swap.Ease = th.Motion.Move, anim.EaseChisel
	if view != t.swapped {
		if t.swapped != "" {
			t.swap = anim.Tween{Duration: th.Motion.Move, Ease: anim.EaseChisel}
			t.swap.Set(gtx, .3)
		}
		t.swapped = view
	}
	t.swap.Set(gtx, 1)
	fade := paint.PushOpacity(gtx.Ops, t.swap.Value(gtx))
	defer fade.Pop()

	if len(t.rows) == 0 {
		offset := op.Offset(image.Pt(side, 0)).Push(gtx.Ops)
		gtx.Constraints = layout.Exact(image.Pt(column, size.Y))
		t.layoutBlank(gtx, env, f)
		offset.Pop()
		return layout.Dimensions{Size: size}
	}

	c := columns(gtx, th, column)
	if t.heights == nil {
		t.heights = map[int]int{}
	}
	clear(t.heights)
	note := f.filter == filterKura && f.sealed
	t.list.Layout(gtx, len(t.rows)+1, func(gtx layout.Context, index int) layout.Dimensions {
		offset := op.Offset(image.Pt(side, 0)).Push(gtx.Ops)
		defer offset.Pop()
		gtx.Constraints = layout.Constraints{Min: image.Pt(column, 0), Max: image.Pt(column, 1<<20)}
		height := 0
		if index == 0 && note {
			height = t.layoutSealed(gtx, env).Size.Y + gtx.Dp(th.Sp.S3)
			shift := op.Offset(image.Pt(0, height)).Push(gtx.Ops)
			defer shift.Pop()
		}
		switch {
		case index == len(t.rows):
			height += t.layoutEnd(gtx, env, f, c).Size.Y
		case t.rows[index].kind == rowDay:
			height += layoutDay(gtx, th, t.rows[index], env.Now(), index == 0).Size.Y
		default:
			height += t.layoutRow(gtx, env, index, t.rows[index], c).Size.Y
		}
		t.heights[index] = height
		return layout.Dimensions{Size: image.Pt(size.X, height)}
	})
	t.rail.Layout(gtx, th, &t.list.List, len(t.rows)+1)
	t.reveal(gtx, size.Y)

	if pos := t.list.Position; f.more && pos.First+pos.Count >= len(t.rows)-4 {
		f.extend(env)
	}
	if t.atTop() && len(f.held) > 0 && !t.rail.Dragging() {
		// the reader came back to the top: what waited comes in
		f.release()
		gtx.Execute(op.InvalidateCmd{})
	}
	t.layoutMarker(gtx, th, len(f.held), side, column)
	return layout.Dimensions{Size: size}
}

// filterKey names the feed's view, to tell when it changed.
func (f *feed) filterKey() string { return filters[f.filter].id + "\x00" + f.query }

// layoutDay heads a day: its name, a rule, and the date with how many
// entries it holds.
func layoutDay(gtx layout.Context, th *theme.Theme, r row, now time.Time, first bool) layout.Dimensions {
	width := gtx.Constraints.Max.X
	top := gtx.Dp(th.Sp.S4)
	if first {
		top = gtx.Dp(th.Sp.S1)
	}
	name, nameDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		return line(gtx, th, th.T.Title, th.R.Fg, dayName(r.day, now))
	})
	trailing := ""
	if sameDay(r.day, now) || sameDay(r.day, now.AddDate(0, 0, -1)) {
		trailing = r.day.Format("Mon 2 Jan")
	}
	if r.count > 0 {
		count := i18n.Tf("%d entries", r.count)
		if r.count == 1 {
			count = i18n.T("1 entry")
		}
		trailing = strings.TrimPrefix(trailing+"  ·  "+count, "  ·  ")
	}
	end, endDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return caps(gtx, th, th.R.Fg2, trailing) })
	height := max(nameDims.Size.Y, endDims.Size.Y)
	place(gtx, image.Pt(0, top+(height-nameDims.Size.Y)/2), name)
	stop := width
	if trailing != "" {
		stop = width - endDims.Size.X
		place(gtx, image.Pt(stop, top+(height-endDims.Size.Y)/2), end)
		stop -= gtx.Dp(th.Sp.S3)
	}
	if start := nameDims.Size.X + gtx.Dp(th.Sp.S3); stop > start {
		fill(gtx, image.Rect(start, top+height/2, stop, top+height/2+1), th.R.Vein)
	}
	return layout.Dimensions{Size: image.Pt(width, top+height+gtx.Dp(th.Sp.S2))}
}

// layoutSealed says, over Kura's entries, that Kura's own record is shut.
func (t *timeline) layoutSealed(gtx layout.Context, env *pages.Env) layout.Dimensions {
	th := env.Th
	width := gtx.Constraints.Max.X
	text := i18n.T("Kura is locked, so its own record of what was used is sealed with it. What programs asked of it still shows.")
	if !env.Snap.Kura.Exists {
		text = i18n.T("Kura is not set up yet, so nothing was kept in it or used from it.")
	}
	t.next.Kind, t.next.Small, t.next.Icon, t.next.Label = kit.PlaqueTonal, true, iconGo, i18n.T("Open Kura")
	button, buttonDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return t.next.Layout(gtx, th) })
	side := gtx.Dp(markSide)
	words, wordsDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = max(0, width-side-buttonDims.Size.X-2*gtx.Dp(th.Sp.S3))
		return kit.Label{Style: th.T.Detail, Color: th.R.Fg, MaxLines: 3}.Layout(gtx, th, text)
	})
	height := max(wordsDims.Size.Y, buttonDims.Size.Y)
	lock := op.Offset(image.Pt(0, (height-side)/2)).Push(gtx.Ops)
	glyph(gtx, iconLocked, side, th.R.Fg2)
	lock.Pop()
	place(gtx, image.Pt(side+gtx.Dp(th.Sp.S3), (height-wordsDims.Size.Y)/2), words)
	place(gtx, image.Pt(width-buttonDims.Size.X, (height-buttonDims.Size.Y)/2), button)
	return layout.Dimensions{Size: image.Pt(width, height)}
}

// nextPage is where the blank list's or the sealed note's plaque leads.
func (t *timeline) nextPage(env *pages.Env, f *feed) string {
	if f.filter == filterKura {
		return pages.Kura
	}
	return pages.Harnesses
}

// layoutEnd closes the list: older entries on their way, a read that
// failed, or the word that nothing older is kept.
func (t *timeline) layoutEnd(gtx layout.Context, env *pages.Env, f *feed, c cols) layout.Dimensions {
	th := env.Th
	width := gtx.Constraints.Max.X
	top := gtx.Dp(th.Sp.S3)
	height := gtx.Dp(32)
	switch {
	case f.problem != "":
		height = t.layoutProblem(gtx, th, f, image.Pt(c.text, top), width-c.text).Size.Y
	case f.older:
		mark := put(gtx, image.Pt(c.text, top+(height-gtx.Dp(16))/2), func(gtx layout.Context) layout.Dimensions {
			return kit.Working{Active: true, Size: 16}.Layout(gtx, th)
		})
		words, wordsDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			return line(gtx, th, th.T.Detail, th.R.Fg2, i18n.T("Reading older entries."))
		})
		place(gtx, image.Pt(c.text+mark.Size.X+gtx.Dp(th.Sp.S2), top+(height-wordsDims.Size.Y)/2), words)
	case !f.more && f.answered:
		words, wordsDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = max(0, width-c.text)
			return line(gtx, th, th.T.Detail, th.R.Fg2, i18n.T("This is the oldest entry Oni still keeps."))
		})
		place(gtx, image.Pt(c.text, top+(height-wordsDims.Size.Y)/2), words)
	}
	return layout.Dimensions{Size: image.Pt(width, top+height+gtx.Dp(th.Sp.S5))}
}

// layoutProblem says a read failed, with the way to try it again beside it.
func (t *timeline) layoutProblem(gtx layout.Context, th *theme.Theme, f *feed, at image.Point, width int) layout.Dimensions {
	t.again.Kind, t.again.Small, t.again.Label, t.again.Busy = kit.PlaqueTonal, true, i18n.T("Try again"), f.loading || f.older
	button, buttonDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return t.again.Layout(gtx, th) })
	words, wordsDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = max(0, width-buttonDims.Size.X-gtx.Dp(th.Sp.S4))
		return kit.Label{Style: th.T.Body, Color: th.R.Fg, MaxLines: 3}.Layout(gtx, th, f.problem)
	})
	height := max(wordsDims.Size.Y, buttonDims.Size.Y)
	place(gtx, image.Pt(at.X, at.Y+(height-wordsDims.Size.Y)/2), words)
	place(gtx, image.Pt(at.X+wordsDims.Size.X+gtx.Dp(th.Sp.S4), at.Y+(height-buttonDims.Size.Y)/2), button)
	return layout.Dimensions{Size: image.Pt(width, height)}
}

// layoutBlank stands in for the list while it has no row: the rows' places
// held while the first read is out, the read's failure, or what to do next.
func (t *timeline) layoutBlank(gtx layout.Context, env *pages.Env, f *feed) layout.Dimensions {
	th := env.Th
	size := gtx.Constraints.Max
	c := columns(gtx, th, size.X)
	switch {
	case f.problem != "":
		t.layoutProblem(gtx, th, f, image.Pt(0, gtx.Dp(th.Sp.S2)), size.X)
	case f.loading:
		layoutSkeleton(gtx, th, c)
	default:
		blank := kit.Empty{Icon: icon, Title: i18n.T("Nothing matches")}
		t.clear.Kind, t.clear.Label = kit.PlaqueTonal, i18n.T("Show everything")
		t.next.Kind, t.next.Small, t.next.Icon = kit.PlaqueTonal, false, nil
		switch {
		case f.query != "":
			blank.Body = i18n.Tf("Nothing Oni still keeps has %q in it.", f.query)
			blank.Actions = []*kit.Plaque{&t.clear}
		case f.filter == filterKura && f.sealed && env.Snap.Kura.Exists:
			blank.Icon, blank.Title = iconLocked, i18n.T("Kura is locked")
			blank.Body = i18n.T("Its record of what was used is sealed with it. Unlock Kura and it shows here.")
			t.next.Label = i18n.T("Open Kura")
			blank.Actions = []*kit.Plaque{&t.next}
		case f.filter != filterAll:
			blank.Title = i18n.T("Nothing of this kind yet")
			blank.Body = i18n.T("Oni keeps seven days of its log. Nothing in them is of this kind.")
			blank.Actions = []*kit.Plaque{&t.clear}
		default:
			blank.Title = i18n.T("Nothing happened yet")
			blank.Body = i18n.T("Ask Oni something with Alt and Space, or connect a harness. What they do is listed here as it happens.")
			t.next.Label = i18n.T("Open Harnesses")
			blank.Actions = []*kit.Plaque{&t.next}
		}
		gtx.Constraints = layout.Exact(image.Pt(size.X, min(size.Y, gtx.Dp(300))))
		blank.Layout(gtx, th)
	}
	return layout.Dimensions{Size: size}
}

// layoutSkeleton holds the first rows' places before the first read: a day
// head and blank bars where the words will stand. It does not move.
func layoutSkeleton(gtx layout.Context, th *theme.Theme, c cols) layout.Dimensions {
	bar := func(x, y, width int, ink color.NRGBA) {
		fill(gtx, image.Rect(x, y, x+width, y+gtx.Dp(8)), ink)
	}
	y := gtx.Dp(th.Sp.S1)
	bar(0, y+gtx.Dp(6), gtx.Dp(64), th.R.Stone3)
	fill(gtx, image.Rect(gtx.Dp(64)+gtx.Dp(th.Sp.S3), y+gtx.Dp(10), c.width, y+gtx.Dp(10)+1), th.R.Vein)
	y += gtx.Dp(20) + gtx.Dp(th.Sp.S2)
	row := gtx.Dp(rowTall)
	for index := range 7 {
		top := y + index*row
		bar(gtx.Dp(8), top+gtx.Dp(14), gtx.Dp(36), th.R.Stone3)
		bar(c.text, top+gtx.Dp(14), gtx.Dp(unit.Dp(140+(index*53)%90)), th.R.Stone3)
		bar(c.text, top+gtx.Dp(32), min(gtx.Dp(unit.Dp(260+(index*97)%180)), max(0, c.textEnd-c.text)), palette.Mix(th.Planes().Pane, th.R.Stone3, .6))
		bar(c.end, top+gtx.Dp(14), gtx.Dp(44), th.R.Stone3)
		fill(gtx, image.Rect(c.text, top+row-1, c.width, top+row), th.R.Line())
	}
	return layout.Dimensions{Size: image.Pt(c.width, y+7*row)}
}

// layoutMarker shows how many entries arrived while the reader was further
// down; a press lets them in and goes to them. It stands on a band of the
// pane that comes down over the list's top edge, so it never lies on a
// row's words.
func (t *timeline) layoutMarker(gtx layout.Context, th *theme.Theme, waiting, side, column int) {
	t.markerIn.Ease = anim.EaseChisel
	if waiting > 0 {
		t.markerIn.Set(gtx, 1)
		t.markerIn.Duration = th.Motion.Move
	} else {
		t.markerIn.Set(gtx, 0)
		t.markerIn.Duration = th.Motion.Quick
	}
	in := t.markerIn.Value(gtx)
	if waiting == 0 && in <= 0 {
		return
	}
	if waiting > 0 {
		t.marker.Label = i18n.Tf("%d new", waiting)
	}
	t.marker.Kind, t.marker.Small, t.marker.Icon = kit.PlaqueOn, true, iconNew
	markerGtx := gtx
	if waiting == 0 {
		markerGtx = gtx.Disabled()
	}
	button, buttonDims := record(markerGtx, func(gtx layout.Context) layout.Dimensions { return t.marker.Layout(gtx, th) })
	edge := gtx.Dp(th.Sp.S2)
	height := int(float32(buttonDims.Size.Y+2*edge)*in + .5)
	band := image.Rect(0, 0, gtx.Constraints.Max.X, height)
	fill(gtx, band, th.Planes().Pane)
	fill(gtx, image.Rect(side, height-1, side+column, height), th.R.Line())
	// the band takes the presses that land on it, so none reaches a row it covers
	cover := clip.Rect(band).Push(gtx.Ops)
	event.Op(gtx.Ops, &t.markerIn)
	fade := paint.PushOpacity(gtx.Ops, in)
	place(gtx, image.Pt(side+(column-buttonDims.Size.X)/2, height-edge-buttonDims.Size.Y), button)
	fade.Pop()
	cover.Pop()
}

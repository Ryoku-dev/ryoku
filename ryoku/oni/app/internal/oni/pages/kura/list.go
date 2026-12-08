package kura

import (
	"image"
	"strings"
	"time"

	"gioui.org/gesture"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"

	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

// entry is one line of the list: a set's head, or an item.
type entry struct {
	head  string
	count int
	item  wire.Item
}

// listRow is what one item's line keeps between frames.
type listRow struct {
	click gesture.Click
	wash  anim.Tween
	hover anim.Tween
}

// listPane is the index of what Kura holds: the three kinds, a search, the
// items, and at its foot the way to Kura's own settings.
type listPane struct {
	tabs  kit.Tabs
	add   kit.IconPlaque
	list  widgets.List
	rail  kit.ScrollRail
	rows  map[string]*listRow
	keys  uint8
	focus anim.Tween
	// pointed is a press that is about to move the focus here; byKeys is
	// whether the focus came by the keyboard, which is when its ring shows.
	pointed, byKeys bool
	ring            float32

	own      gesture.Click
	ownWash  anim.Tween
	ownHover anim.Tween
	lock     kit.IconPlaque
	locking  bool

	// entries is rebuilt only when what it is built from changes.
	entries []entry
	built   struct {
		revision, tab int
		query         string
		ready         bool
	}
}

// build groups the tab's items: variables under their sets, the rest plain.
func (l *listPane) build(p *Page) {
	query := strings.TrimSpace(p.query.Text())
	if l.built.ready && l.built.revision == p.d.revision && l.built.tab == p.tab && l.built.query == query {
		return
	}
	l.built.revision, l.built.tab, l.built.query, l.built.ready = p.d.revision, p.tab, query, true
	items := p.d.of(kinds[p.tab], query)
	l.entries = l.entries[:0]
	if kinds[p.tab] != kindVariable {
		for _, item := range items {
			l.entries = append(l.entries, entry{item: item})
		}
		return
	}
	group := func(head, set string) {
		start := len(l.entries)
		l.entries = append(l.entries, entry{head: head})
		for _, item := range items {
			if item.Set == set {
				l.entries = append(l.entries, entry{item: item})
			}
		}
		if n := len(l.entries) - start - 1; n > 0 {
			l.entries[start].count = n
		} else {
			l.entries = l.entries[:start]
		}
	}
	for _, set := range p.d.sets {
		group(set.Name, set.Name)
	}
	group(i18n.T("Outside a set"), "")
}

// step returns the item line a key press moves the selection to.
func (l *listPane) step(from string, by int, end bool) (int, bool) {
	current := -1
	var lines []int
	for i, e := range l.entries {
		if e.head != "" {
			continue
		}
		if e.item.ID == from {
			current = len(lines)
		}
		lines = append(lines, i)
	}
	if len(lines) == 0 {
		return 0, false
	}
	next := current + by
	switch {
	case end && by < 0:
		next = 0
	case end:
		next = len(lines) - 1
	case current < 0:
		next = 0
	}
	return lines[min(max(next, 0), len(lines)-1)], true
}

// keysOf moves the selection with the arrow keys and sends typed text to
// the search field.
func (l *listPane) keysOf(gtx layout.Context, p *Page) {
	for {
		raw, ok := gtx.Event(
			key.FocusFilter{Target: &l.keys},
			key.Filter{Focus: &l.keys, Name: key.NameUpArrow}, key.Filter{Focus: &l.keys, Name: key.NameDownArrow},
			key.Filter{Focus: &l.keys, Name: key.NameHome}, key.Filter{Focus: &l.keys, Name: key.NameEnd},
		)
		if !ok {
			break
		}
		switch e := raw.(type) {
		case key.FocusEvent:
			if e.Focus {
				l.byKeys = !l.pointed
			}
			l.pointed = false
		case key.EditEvent:
			p.query.Insert(e.Text)
			p.query.Focus(gtx)
		case key.Event:
			if e.State != key.Press {
				continue
			}
			l.byKeys = true
			by, end := 1, false
			switch e.Name {
			case key.NameUpArrow:
				by = -1
			case key.NameHome:
				by, end = -1, true
			case key.NameEnd:
				end = true
			}
			if index, ok := l.step(p.chosen(), by, end); ok {
				p.choose(l.entries[index].item.ID)
				l.reveal(index)
			}
		}
	}
}

// reveal scrolls a line into view when the keys moved the selection past
// the pane's edge.
func (l *listPane) reveal(index int) {
	position := &l.list.Position
	switch {
	case index <= position.First:
		// the head over the first item of a group comes along
		position.First, position.Offset = max(0, index-1), 0
	case position.Count > 0 && index >= position.First+position.Count-1:
		position.First, position.Offset = max(0, index-position.Count+2), 0
	}
}

func (l *listPane) Layout(gtx layout.Context, p *Page) layout.Dimensions {
	env, th := p.env, p.env.Th
	size := gtx.Constraints.Max
	if l.rows == nil {
		l.rows = map[string]*listRow{}
	}
	l.tabs.Labels = []string{kindPlural(kindVariable), kindPlural(kindKey), kindPlural(kindLogin)}
	l.tabs.Selected = p.tab
	if tab, ok := l.tabs.Changed(); ok {
		p.openTab(tab)
	}
	if l.add.Clicked(gtx) {
		p.startDraft(kinds[p.tab])
	}
	for {
		e, ok := l.own.Update(gtx.Source)
		if !ok {
			break
		}
		if e.Kind == gesture.KindClick {
			p.showItself()
		}
	}
	if l.lock.Clicked(gtx) && !l.locking {
		l.locking = true
		env.Conn.KuraLock(func(err error) {
			l.locking = false
			if err != nil {
				env.Toast(sentence(err))
			}
		})
	}
	l.keysOf(gtx, p)
	l.build(p)

	pad := gtx.Dp(th.Sp.S3)
	inner := size.X - 2*pad
	y := gtx.Dp(th.Sp.S2)
	// the kit sets each label in from its strip by half of a label's extra width,
	// so the strip starts that far out and the first label stands on the search
	// field's edge
	lead := gtx.Dp(tokens.SizeTabsLabelExtra) / 2
	y += at(gtx, image.Pt(pad-lead, y), image.Pt(inner+lead, gtx.Dp(44)), func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		return l.tabs.Layout(gtx, th)
	}).Size.Y
	y += gtx.Dp(th.Sp.S3)

	l.add.Kind, l.add.Icon = kit.PlaqueTonal, iconAdd
	l.add.Description = i18n.Tf("Add a %s", kindName(kinds[p.tab]))
	addSide := gtx.Dp(40)
	p.query.Placeholder = i18n.Tf("Find in %s", strings.ToLower(kindPlural(kinds[p.tab])))
	at(gtx, image.Pt(pad, y), image.Pt(inner-addSide-gtx.Dp(th.Sp.S2), gtx.Dp(44)), func(gtx layout.Context) layout.Dimensions {
		return p.query.Layout(gtx, th)
	})
	at(gtx, image.Pt(size.X-pad-addSide, y+gtx.Dp(2)), image.Pt(addSide, addSide), func(gtx layout.Context) layout.Dimensions {
		return l.add.Layout(gtx, th)
	})
	y += gtx.Dp(44) + gtx.Dp(th.Sp.S2)

	foot := gtx.Dp(64)
	rows := image.Rect(0, y, size.X, size.Y-foot)
	at(gtx, rows.Min, rows.Size(), func(gtx layout.Context) layout.Dimensions { return l.layoutRows(gtx, p) })

	fill(gtx, image.Rect(pad, rows.Max.Y, size.X-pad, rows.Max.Y+1), th.R.Line())
	at(gtx, image.Pt(0, rows.Max.Y+1), image.Pt(size.X, foot-1), func(gtx layout.Context) layout.Dimensions {
		return l.layoutOwn(gtx, p)
	})
	return layout.Dimensions{Size: size}
}

// layoutRows is the scrolling part: the lines, or what stands in for them.
func (l *listPane) layoutRows(gtx layout.Context, p *Page) layout.Dimensions {
	th := p.env.Th
	size := gtx.Constraints.Max
	pad := gtx.Dp(th.Sp.S2)
	switch {
	case !p.d.loaded:
		return at(gtx, image.Pt(pad, 0), image.Pt(size.X-2*pad, size.Y), func(gtx layout.Context) layout.Dimensions {
			return kit.Skeleton{Active: true, Rows: 6}.Layout(gtx, th)
		})
	case len(l.entries) == 0:
		words := i18n.Tf("No %s yet. Add the first with the plus above.", strings.ToLower(kindPlural(kinds[p.tab])))
		switch {
		case strings.TrimSpace(p.query.Text()) != "":
			words = i18n.Tf("Nothing here is called %q.", strings.TrimSpace(p.query.Text()))
		case !p.narrow:
			// the work pane beside the list says it, with the way to add one
			return layout.Dimensions{Size: size}
		}
		return at(gtx, image.Pt(pad+gtx.Dp(th.Sp.S2), gtx.Dp(th.Sp.S3)), image.Pt(size.X-2*pad-2*gtx.Dp(th.Sp.S2), size.Y), func(gtx layout.Context) layout.Dimensions {
			return prose(th, th.T.Detail, th.R.Fg2, words)(gtx)
		})
	}
	chosen := p.chosen()
	if p.view != viewItem {
		chosen = ""
	}
	// the ring goes on the line the arrows start from, and only for a keyboard
	l.ring = ease(gtx, &l.focus, gtx.Focused(&l.keys) && l.byKeys, th.Motion.FocusIn, th.Motion.FocusOut)
	// one stop for the keyboard, under the lines: the arrows walk them from here
	area := clip.Rect(image.Rectangle{Max: size}).Push(gtx.Ops)
	event.Op(gtx.Ops, &l.keys)
	area.Pop()
	l.list.Axis = layout.Vertical
	dims := l.list.Layout(gtx, len(l.entries), func(gtx layout.Context, index int) layout.Dimensions {
		e := l.entries[index]
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		if e.head != "" {
			return l.layoutHead(gtx, th, e, pad)
		}
		return l.layoutRow(gtx, p, e.item, e.item.ID == chosen, e.item.ID == p.chosen(), pad)
	})
	l.rail.Layout(gtx, th, &l.list.List, len(l.entries))
	return dims
}

// layoutHead is a set's name over its variables.
func (l *listPane) layoutHead(gtx layout.Context, th *theme.Theme, e entry, pad int) layout.Dimensions {
	width := gtx.Constraints.Max.X
	height := gtx.Dp(34)
	inset := pad + gtx.Dp(th.Sp.S2)
	name, nameDims := record(gtx, caps(th, e.head))
	y := height - nameDims.Size.Y - gtx.Dp(6)
	place(gtx, image.Pt(inset, y), name)
	total, totalDims := record(gtx, kit.Text(th, th.T.MonoSm, th.R.Fg2, kit.Pad2(e.count)))
	place(gtx, image.Pt(width-inset-totalDims.Size.X, y), total)
	rule := y + nameDims.Size.Y/2
	fill(gtx, image.Rect(inset+nameDims.Size.X+gtx.Dp(th.Sp.S2), rule, width-inset-totalDims.Size.X-gtx.Dp(th.Sp.S2), rule+1), th.R.Line())
	named(gtx, image.Rectangle{Max: image.Pt(width, height)}, e.head, "")
	return layout.Dimensions{Size: image.Pt(width, height)}
}

// layoutRow is one item: its name, and when and how often it was used.
func (l *listPane) layoutRow(gtx layout.Context, p *Page, item wire.Item, chosen, anchor bool, pad int) layout.Dimensions {
	th := p.env.Th
	state := l.rows[item.ID]
	if state == nil {
		state = &listRow{}
		l.rows[item.ID] = state
	}
	for {
		e, ok := state.click.Update(gtx.Source)
		if !ok {
			break
		}
		if e.Kind == gesture.KindClick {
			p.choose(item.ID)
			l.pointed, l.byKeys = true, false
			gtx.Execute(key.FocusCmd{Tag: &l.keys})
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	width := gtx.Constraints.Max.X
	height := gtx.Dp(52)
	box := image.Rect(pad, gtx.Dp(1), width-pad, height-gtx.Dp(1))
	cut := 0
	if th.Design.Profile().Round {
		cut = gtx.Dp(th.Cut.Small)
	}
	wash := ease(gtx, &state.wash, chosen, th.Motion.Select, th.Motion.HoverOut)
	hover := ease(gtx, &state.hover, state.click.Hovered() && !chosen, th.Motion.HoverIn, th.Motion.HoverOut)
	if hover > 0 {
		kit.Fill(gtx, th, box, cut, palette.WithAlpha(th.R.Hover(), hover))
	}
	if wash > 0 {
		kit.Fill(gtx, th, box, cut, palette.WithAlpha(th.R.Select(), wash))
	}
	if anchor && l.ring > 0 {
		kit.FocusRingAlpha(gtx, th, box, cut, l.ring)
	}
	nameInk, factInk := th.R.Fg, th.R.Fg2
	// an opaque container carries its own ink; a wash is darker than the page, so the quiet ink gives way
	if chosen {
		factInk = th.R.Fg
		if th.R.Container.A == 255 {
			nameInk, factInk = th.R.OnContainer, th.R.OnContainer
		}
	}
	inset := pad + gtx.Dp(th.Sp.S2)
	room := width - 2*inset

	tag := item.Provider
	if item.Kind == kindLogin {
		tag = item.Username
	}
	tagWidth := 0
	if tag != "" {
		call, dims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = room / 2
			return kit.Label{Style: th.T.MonoSm, Color: factInk, MaxLines: 1}.Layout(gtx, th, tag)
		})
		tagWidth = dims.Size.X + gtx.Dp(th.Sp.S2)
		place(gtx, image.Pt(width-inset-dims.Size.X, gtx.Dp(11)), call)
	}
	name, _ := record(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = max(0, room-tagWidth)
		return kit.Label{Style: mono(th, 12), Color: nameInk, MaxLines: 1}.Layout(gtx, th, item.Name)
	})
	place(gtx, image.Pt(inset, gtx.Dp(8)), name)
	facts := uses(item.Uses)
	if item.Uses > 0 {
		facts = i18n.Tf("%s, last %s", uses(item.Uses), ago(p.env.Now(), item.LastUsed))
	}
	if len(item.Bindings) == 0 {
		facts = i18n.Tf("%s, bound nowhere", facts)
	}
	fact, _ := record(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = room
		return kit.Label{Style: th.T.Caption, Color: factInk, MaxLines: 1}.Layout(gtx, th, facts)
	})
	place(gtx, image.Pt(inset, gtx.Dp(28)), fact)

	area := clip.Rect(box).Push(gtx.Ops)
	state.click.Add(gtx.Ops)
	semantic.Button.Add(gtx.Ops)
	semantic.LabelOp(item.Name).Add(gtx.Ops)
	semantic.DescriptionOp(facts).Add(gtx.Ops)
	semantic.SelectedOp(chosen).Add(gtx.Ops)
	area.Pop()
	return layout.Dimensions{Size: image.Pt(width, height)}
}

// layoutOwn is the foot: Kura itself, how it stands, and the lock.
func (l *listPane) layoutOwn(gtx layout.Context, p *Page) layout.Dimensions {
	env, th := p.env, p.env.Th
	size := gtx.Constraints.Max
	pad := gtx.Dp(th.Sp.S2)
	chosen := p.view == viewItself
	box := image.Rect(pad, gtx.Dp(6), size.X-pad, size.Y-gtx.Dp(6))
	cut := 0
	if th.Design.Profile().Round {
		cut = gtx.Dp(th.Cut.Small)
	}
	wash := ease(gtx, &l.ownWash, chosen, th.Motion.Select, th.Motion.HoverOut)
	hover := ease(gtx, &l.ownHover, l.own.Hovered() && !chosen, th.Motion.HoverIn, th.Motion.HoverOut)
	if hover > 0 {
		kit.Fill(gtx, th, box, cut, palette.WithAlpha(th.R.Hover(), hover))
	}
	if wash > 0 {
		kit.Fill(gtx, th, box, cut, palette.WithAlpha(th.R.Select(), wash))
	}
	nameInk, factInk := th.R.Fg, th.R.Fg2
	if chosen {
		// an opaque container carries its own ink; a wash is darker than the page, so the quiet ink gives way
		factInk = th.R.Fg
		if th.R.Container.A == 255 {
			nameInk, factInk = th.R.OnContainer, th.R.OnContainer
		}
	}
	side := gtx.Dp(32)
	mark := image.Pt(pad+gtx.Dp(th.Sp.S2), (size.Y-side)/2)
	offset := op.Offset(mark).Push(gtx.Ops)
	drawMark(gtx, th, 32)
	offset.Pop()

	lockSide := gtx.Dp(32)
	textX := mark.X + side + gtx.Dp(th.Sp.S3)
	room := max(0, size.X-pad-gtx.Dp(th.Sp.S2)-lockSide-gtx.Dp(th.Sp.S2)-textX)
	state := env.Snap.Kura
	facts := i18n.Tf("%d items, never locks by itself", state.Items)
	if state.IdleMinutes > 0 {
		facts = i18n.Tf("%d items, locks after %d min", state.Items, state.IdleMinutes)
	} else if state.LockOnScreen {
		facts = i18n.Tf("%d items, locks with the screen", state.Items)
	}
	title, _ := record(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = room
		return kit.Label{Style: th.T.Label, Color: nameInk, MaxLines: 1}.Layout(gtx, th, i18n.T("Kura itself"))
	})
	place(gtx, image.Pt(textX, size.Y/2-gtx.Dp(17)), title)
	fact, _ := record(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = room
		return kit.Label{Style: th.T.Caption, Color: factInk, MaxLines: 1}.Layout(gtx, th, facts)
	})
	place(gtx, image.Pt(textX, size.Y/2+gtx.Dp(1)), fact)

	area := clip.Rect(image.Rect(box.Min.X, box.Min.Y, box.Max.X-lockSide-gtx.Dp(th.Sp.S3), box.Max.Y)).Push(gtx.Ops)
	l.own.Add(gtx.Ops)
	semantic.Button.Add(gtx.Ops)
	semantic.LabelOp(i18n.T("Kura itself")).Add(gtx.Ops)
	semantic.DescriptionOp(facts).Add(gtx.Ops)
	semantic.SelectedOp(chosen).Add(gtx.Ops)
	area.Pop()

	l.lock.Kind, l.lock.Icon, l.lock.Small, l.lock.Busy = kit.PlaqueQuiet, iconLock, true, l.locking
	l.lock.Description = i18n.T("Lock Kura now")
	at(gtx, image.Pt(size.X-pad-gtx.Dp(th.Sp.S2)-lockSide, (size.Y-lockSide)/2), image.Pt(lockSide, lockSide), func(gtx layout.Context) layout.Dimensions {
		return l.lock.Layout(gtx, th)
	})
	return layout.Dimensions{Size: size}
}

// ease moves a tween to 1 while on and back to 0 after, on the kit's curve.
func ease(gtx layout.Context, tween *anim.Tween, on bool, in, out time.Duration) float32 {
	tween.Ease = anim.EaseChisel
	if on {
		tween.Duration = in
		tween.Set(gtx, 1)
	} else {
		tween.Duration = out
		tween.Set(gtx, 0)
	}
	return tween.Value(gtx)
}

// Package activity is the page of what Oni did: one timeline, newest first,
// of asks, actions, tool calls, model requests, uses of Kura and changes,
// read from the daemon's log and kept current while the page is open.
package activity

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/widget"
	"ryoku-i18n"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
)

// Page is the activity page.
type Page struct {
	head     head
	feed     feed
	timeline timeline
	foot     foot
	tail     tail

	// route is a place a route asked for and the next frame opens.
	route  string
	routed bool
}

// New makes the page.
func New() *Page { return &Page{timeline: newTimeline()} }

func (*Page) ID() string               { return pages.Activity }
func (*Page) Title() string            { return i18n.T("Activity") }
func (*Page) Icon() *widget.Icon       { return icon }
func (*Page) IconFilled() *widget.Icon { return iconFilled }

// Route opens the page on one kind of entry (asks, actions, tools, models,
// kura, changes; gate is the model requests too) or on the raw log (log).
func (p *Page) Route(sub string) { p.route, p.routed = sub, true }

// Leave shuts the raw log and forgets its lines: read at one moment, it
// would stand as the present when the reader came back.
func (p *Page) Leave() {
	p.tail.gen++
	p.tail.dialog.Open = false
	p.tail.lines, p.tail.answered, p.tail.loading, p.tail.problem = nil, false, false, ""
}

// follow opens the place the last route asked for.
func (p *Page) follow(gtx layout.Context, env *pages.Env) {
	if !p.routed {
		return
	}
	p.routed = false
	if p.route == "log" {
		p.tail.show(gtx, env, &p.foot.raw.Clickable, nil)
		return
	}
	if filter, ok := filterOf(p.route); ok {
		p.head.set("")
		p.feed.choose(env, filter, "")
		p.timeline.list.Position = layout.Position{}
	}
}

// Layout draws the head, the timeline and the foot in the stage.
func (p *Page) Layout(gtx layout.Context, env *pages.Env) layout.Dimensions {
	th := env.Th
	size := gtx.Constraints.Max
	gtx.Constraints = layout.Exact(size)
	side, column := widgets.Column(gtx, size.X, 0)
	p.follow(gtx, env)

	if pick := p.timeline.pick; pick >= 0 {
		p.timeline.pick = -1
		p.head.set("")
		p.feed.choose(env, pick, "")
		p.timeline.list.Position = layout.Position{}
	}
	if p.timeline.reset {
		p.timeline.reset = false
		p.head.set("")
		p.feed.choose(env, filterAll, "")
	}
	if page := p.timeline.goTo; page != "" {
		p.timeline.goTo = ""
		env.Navigate(page, "")
	}

	y := gtx.Dp(th.Sp.S4)
	offset := op.Offset(image.Pt(side, y)).Push(gtx.Ops)
	headGtx := gtx
	headGtx.Constraints = layout.Constraints{Max: image.Pt(column, size.Y)}
	headDims, filter, query := p.head.layout(headGtx, th, p.feed.filter, p.feed.query)
	offset.Pop()
	if filter != p.feed.filter || query != p.feed.query {
		p.feed.choose(env, filter, query)
		p.timeline.list.Position = layout.Position{}
	}
	p.feed.sync(env, p.timeline.atTop())
	y += headDims.Size.Y + gtx.Dp(th.Sp.S3)

	// the foot is measured first and drawn last, so the list between takes what is left and the keys reach it in reading order
	footMacro := op.Record(gtx.Ops)
	footGtx := gtx
	footGtx.Constraints = layout.Constraints{Max: image.Pt(column, size.Y)}
	footDims, raw := p.foot.layout(footGtx, env)
	footCall := footMacro.Stop()
	if raw {
		p.tail.show(gtx, env, &p.foot.raw.Clickable, p.foot.raw.Anchor())
	}

	// the list stops a step short of the foot's rule, so a row is never cut right against it
	listHeight := max(0, size.Y-y-footDims.Size.Y-gtx.Dp(th.Sp.S3))
	list := clip.Rect(image.Rect(0, y, size.X, y+listHeight)).Push(gtx.Ops)
	listAt := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
	listGtx := gtx
	listGtx.Constraints = layout.Exact(image.Pt(size.X, listHeight))
	p.timeline.layout(listGtx, env, &p.feed, side, column)
	listAt.Pop()
	list.Pop()

	footAt := op.Offset(image.Pt(side, size.Y-footDims.Size.Y)).Push(gtx.Ops)
	footCall.Add(gtx.Ops)
	footAt.Pop()

	env.Dialog(func(gtx layout.Context) layout.Dimensions { return p.tail.layout(gtx, env) })
	return layout.Dimensions{Size: size}
}

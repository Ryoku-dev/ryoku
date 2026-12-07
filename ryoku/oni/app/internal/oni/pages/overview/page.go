// Package overview is the board of the whole system: what waits for the
// reader, how Oni, the Gate and Kura stand, what went through the Gate,
// where it went and what happened last.
package overview

import (
	"image"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

var (
	icon       = kit.Icon(symbols.Home)
	iconFilled = kit.Icon(symbols.HomeFill)
	iconInbox  = kit.Icon(symbols.Inbox)
)

// rankedShown is how many harnesses or models the ranking lists.
const rankedShown = 3

// Page is the overview.
type Page struct {
	sheet widgets.Sheet

	tiles [3]tile

	inbox   kit.Plaque
	ranges  kit.Segmented
	usage   usage
	chart   chart
	figures figures
	again   kit.Plaque
	off     gateOff
	still   quiet

	axis      kit.Segmented
	harnesses ranking
	models    ranking

	latest   latest
	activity kit.Plaque
}

// New makes the page.
func New() *Page { return &Page{} }

func (*Page) ID() string               { return pages.Overview }
func (*Page) Title() string            { return i18n.T("Overview") }
func (*Page) Icon() *widget.Icon       { return icon }
func (*Page) IconFilled() *widget.Icon { return iconFilled }

// Route opens the board on a range: 24h, 7d or 30d.
func (p *Page) Route(sub string) {
	for index, sp := range spans {
		if sp.id == sub {
			p.usage.choose(index)
			p.ranges.Selected = index
		}
	}
}

// wideFrom is the column width from which the board sets things side by side.
const wideFrom = 760

// boardMax is the board's widest column: the mockup's, so the chart and its
// figures keep their proportions on a wide window.
const boardMax = 960

// Layout draws the board: what waits for the reader in one line, how Oni,
// the Gate and Kura stand, the one chart with its four numbers, where the
// tokens went and what happened last.
func (p *Page) Layout(gtx layout.Context, env *pages.Env) layout.Dimensions {
	th, snap := env.Th, env.Snap
	now := env.Now()
	states := [...]standing{oniStanding(snap), gateStanding(snap, now), kuraStanding(snap)}
	for index := range p.tiles {
		if p.tiles[index].clicked(gtx) {
			env.Navigate(states[index].page, "")
		}
	}
	p.update(gtx, env, now)

	p.sheet.Max = boardMax
	_, column := widgets.Column(gtx, gtx.Constraints.Max.X, p.sheet.Max)
	wide := column >= gtx.Dp(wideFrom)
	var parts []layout.Widget
	if len(snap.Pending) > 0 {
		parts = append(parts, func(gtx layout.Context) layout.Dimensions { return p.layoutNeeds(gtx, env) })
	}
	parts = append(parts,
		func(gtx layout.Context) layout.Dimensions { return p.layoutTiles(gtx, th, states[:], wide) },
		func(gtx layout.Context) layout.Dimensions { return p.layoutTokens(gtx, env, now, wide) },
		func(gtx layout.Context) layout.Dimensions { return p.layoutFoot(gtx, env, now, wide) },
	)
	return p.sheet.Layout(gtx, th, parts...)
}

// update takes what was pressed since the last frame and keeps the reading
// current.
func (p *Page) update(gtx layout.Context, env *pages.Env, now time.Time) {
	snap := env.Snap
	if p.inbox.Clicked(gtx) {
		// the approvals waiting are answered in the Inbox
		env.Navigate(pages.Approvals, "")
	}
	if p.activity.Clicked(gtx) {
		env.Navigate(pages.Activity, "")
	}
	if p.again.Clicked(gtx) {
		p.usage.retry(env)
	}
	if index, ok := p.ranges.Changed(); ok {
		p.usage.choose(index)
	}
	p.axis.Changed()
	p.off.update(gtx, env)
	p.still.update(gtx, env)
	p.usage.update(gtx, env)
	if p.usage.have {
		p.chart.take(gtx, env.Th, p.usage.now, p.usage.fresh)
	}
	// the one frame that turns an active Gate idle once its last request is old
	if until := activeUntil(snap, now); !until.IsZero() {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(until.Sub(now))})
	}
}

// layoutNeeds is the one line that says approvals wait, in the caution
// tone, with the way to the Inbox where they are answered.
func (p *Page) layoutNeeds(gtx layout.Context, env *pages.Env) layout.Dimensions {
	th, snap := env.Th, env.Snap
	width := gtx.Constraints.Max.X
	height := gtx.Dp(48)
	amber := th.R.Stone(palette.Attention)
	// a plane only tinted by the caution tone, so the words on it keep their own inks
	kit.Fill(gtx, th, image.Rect(0, 0, width, height), gtx.Dp(8), palette.Mix(th.Planes().Pane, amber, .12))
	kit.Stroke(gtx, th, image.Rect(0, 0, width, height), gtx.Dp(8), max(1, gtx.Dp(1)), palette.WithAlpha(amber, 0x66))
	pad := gtx.Dp(th.Sp.S4)
	side := gtx.Dp(20)
	put(gtx, image.Pt(pad, (height-side)/2), func(gtx layout.Context) layout.Dimensions { return glyph(gtx, iconInbox, side, amber) })
	p.inbox.Kind, p.inbox.Small, p.inbox.Label = kit.PlaqueGold, true, i18n.T("Open Inbox")
	button, buttonDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return p.inbox.Layout(gtx, th) })
	place(gtx, image.Pt(width-pad/2-buttonDims.Size.X, (height-buttonDims.Size.Y)/2), button)
	says := i18n.Tf("%d approvals are waiting for you.", len(snap.Pending))
	if len(snap.Pending) == 1 {
		says = i18n.T("An approval is waiting for you.")
	}
	x := pad + side + gtx.Dp(th.Sp.S3)
	room := width - x - buttonDims.Size.X - pad
	words, wordsDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = max(0, room)
		return line(gtx, th, th.T.Row, th.R.Fg, says)
	})
	place(gtx, image.Pt(x, (height-wordsDims.Size.Y)/2), words)
	if oldest := oldestExpiry(snap.Pending); !oldest.IsZero() {
		at := x + wordsDims.Size.X + gtx.Dp(th.Sp.S4)
		detail, detailDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = max(0, room-wordsDims.Size.X-gtx.Dp(th.Sp.S4))
			return line(gtx, th, th.T.Detail, th.R.Fg2, i18n.Tf("The oldest expires at %s", oldest.Local().Format("15:04:05")))
		})
		place(gtx, image.Pt(at, (height-detailDims.Size.Y)/2), detail)
	}
	return layout.Dimensions{Size: image.Pt(width, height+gtx.Dp(th.Sp.S4))}
}

// oldestExpiry is when the first of the waiting approvals runs out; a time
// rather than a countdown, so the line asks for no frame while it waits.
func oldestExpiry(list []wire.Approval) time.Time {
	var out time.Time
	for _, a := range list {
		if a.Expires == 0 {
			continue
		}
		at := time.UnixMilli(a.Expires)
		if out.IsZero() || at.Before(out) {
			out = at
		}
	}
	return out
}

func (p *Page) layoutTiles(gtx layout.Context, th *theme.Theme, states []standing, wide bool) layout.Dimensions {
	// the plaques of a row stand as tall as the tallest, so one that offers a next step grows the row
	stepped := false
	for _, st := range states {
		stepped = stepped || st.action != ""
	}
	cells := make([]layout.Widget, len(states))
	for index := range states {
		cells[index] = func(gtx layout.Context) layout.Dimensions {
			return p.tiles[index].layout(gtx, th, states[index], !wide, stepped)
		}
	}
	dims := widgets.Columns(gtx, th, cells...)
	dims.Size.Y += gtx.Dp(th.Sp.S4)
	return dims
}

// title is a part's name in the page's title face.
func title(gtx layout.Context, th *theme.Theme, words string) layout.Dimensions {
	return line(gtx, th, th.T.Title, th.R.Fg, words)
}

// layoutTokens is the board's one chart: its title with the range's switch
// on the same line, the plot and the range's four numbers beside it, or
// what stands in for them.
func (p *Page) layoutTokens(gtx layout.Context, env *pages.Env, now time.Time, wide bool) layout.Dimensions {
	th, snap := env.Th, env.Snap
	width := gtx.Constraints.Max.X
	u := &p.usage
	plane := th.Planes().Pane
	charted := snap.Gate.On && u.shown() && u.now.totals.Requests > 0
	// a board no request ever reached has no range to switch between
	nothingYet := snap.Gate.On && !charted && len(snap.Requests) == 0 && u.problem == ""
	frame := func(gtx layout.Context, tall bool) layout.Dimensions {
		return p.chart.layout(gtx, th, plane, now, tall, true)
	}
	heading, headingDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return title(gtx, th, i18n.T("Tokens through the Gate")) })
	height := headingDims.Size.Y
	if snap.Gate.On && !nothingYet {
		p.ranges.Labels = spanLabels()
		p.ranges.Selected = u.span
		control, controlDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return p.ranges.Layout(gtx, th) })
		height = max(height, controlDims.Size.Y)
		place(gtx, image.Pt(width-controlDims.Size.X, (height-controlDims.Size.Y)/2), control)
		if u.loading && !u.current() {
			side := gtx.Dp(16)
			put(gtx, image.Pt(width-controlDims.Size.X-side-gtx.Dp(th.Sp.S3), (height-side)/2), func(gtx layout.Context) layout.Dimensions {
				return kit.Working{Active: true, Size: 16}.Layout(gtx, th)
			})
		}
	}
	place(gtx, image.Pt(0, (height-headingDims.Size.Y)/2), heading)
	y := height + gtx.Dp(th.Sp.S4)
	body := func(w layout.Widget) {
		y += put(gtx, image.Pt(0, y), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, gtx.Constraints.Max.Y)}
			return w(gtx)
		}).Size.Y
	}
	switch {
	case !snap.Gate.On:
		body(func(gtx layout.Context) layout.Dimensions { return p.off.layout(gtx, th, wide, frame) })
	case !u.shown() && u.problem != "":
		body(func(gtx layout.Context) layout.Dimensions { return p.layoutProblem(gtx, th, u.problem) })
	case !u.shown():
		body(func(gtx layout.Context) layout.Dimensions { return layoutSkeleton(gtx, th, wide) })
	case u.now.totals.Requests == 0:
		body(func(gtx layout.Context) layout.Dimensions {
			return p.still.layout(gtx, th, u.now.span, snap.Gate.Providers, harnessUndone(snap), wide, frame)
		})
	default:
		list := figuresOf(u.now, recentOf(snap.Requests, u.now.from, u.now.to))
		if wide {
			side := gtx.Dp(figuresSide)
			gap := gtx.Dp(th.Sp.S6)
			chartDims := put(gtx, image.Pt(0, y), func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = width - side - gap
				return p.chart.layout(gtx, th, plane, now, false, false)
			})
			put(gtx, image.Pt(width-side, y), func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = side
				return p.figures.layout(gtx, th, list, 2)
			})
			y += chartDims.Size.Y
		} else {
			body(func(gtx layout.Context) layout.Dimensions { return p.chart.layout(gtx, th, plane, now, false, false) })
			y += gtx.Dp(th.Sp.S4)
			body(func(gtx layout.Context) layout.Dimensions { return p.figures.layout(gtx, th, list, 2) })
		}
		if u.problem != "" {
			y += gtx.Dp(th.Sp.S2)
			body(func(gtx layout.Context) layout.Dimensions { return p.layoutProblem(gtx, th, u.problem) })
		}
	}
	y += gtx.Dp(th.Sp.S4)
	// the vein that closes the chart off from what follows
	fill(gtx, image.Rect(0, y, width, y+max(1, gtx.Dp(1))), th.R.Line())
	return layout.Dimensions{Size: image.Pt(width, y+gtx.Dp(th.Sp.S4))}
}

// figuresSide is the width of the four numbers beside the plot, in dp.
const figuresSide = 300

// layoutProblem says a read failed, with the way to try it again beside it.
func (p *Page) layoutProblem(gtx layout.Context, th *theme.Theme, problem string) layout.Dimensions {
	width := gtx.Constraints.Max.X
	p.again.Kind, p.again.Small, p.again.Label, p.again.Busy = kit.PlaqueTonal, true, i18n.T("Try again"), p.usage.loading
	button, buttonDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return p.again.Layout(gtx, th) })
	words := put(gtx, image.Pt(0, 0), func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = max(0, width-buttonDims.Size.X-gtx.Dp(th.Sp.S4))
		return kit.Label{Style: th.T.Body, Color: th.R.Fg, MaxLines: 2}.Layout(gtx, th, problem)
	})
	height := max(words.Size.Y, buttonDims.Size.Y)
	place(gtx, image.Pt(words.Size.X+gtx.Dp(th.Sp.S4), (height-buttonDims.Size.Y)/2), button)
	return layout.Dimensions{Size: image.Pt(width, height)}
}

// layoutSkeleton holds the chart's place before the first reading: its
// rules and blank bars where the figures will stand, in the figures' low
// tone. It does not move.
func layoutSkeleton(gtx layout.Context, th *theme.Theme, wide bool) layout.Dimensions {
	width := gtx.Constraints.Max.X
	plotHeight := gtx.Dp(plotShort)
	side, gap := 0, 0
	if wide {
		side, gap = gtx.Dp(figuresSide), gtx.Dp(th.Sp.S6)
	}
	plot := image.Rect(0, 0, width-side-gap, plotHeight)
	held := ramp(th, th.Planes().Pane).cached
	fill(gtx, image.Rect(plot.Min.X, plot.Min.Y, plot.Max.X, plot.Min.Y+1), th.R.Line())
	fill(gtx, image.Rect(plot.Min.X, plot.Min.Y+plotHeight/2, plot.Max.X, plot.Min.Y+plotHeight/2+1), th.R.Line())
	fill(gtx, image.Rect(plot.Min.X, plot.Max.Y-1, plot.Max.X, plot.Max.Y), held)
	height := plot.Max.Y + gtx.Dp(22)
	if wide {
		cell := (side - gtx.Dp(th.Sp.S4)) / 2
		for i := range 4 {
			at := image.Pt(width-side+(i%2)*(cell+gtx.Dp(th.Sp.S4)), (i/2)*gtx.Dp(figureHeight))
			fill(gtx, image.Rect(at.X, at.Y+gtx.Dp(3), at.X+gtx.Dp(64), at.Y+gtx.Dp(10)), th.R.Stone3)
			fill(gtx, image.Rect(at.X, at.Y+gtx.Dp(20), at.X+gtx.Dp(96), at.Y+gtx.Dp(40)), held)
		}
	}
	return layout.Dimensions{Size: image.Pt(width, height)}
}

// layoutFoot is where the range's tokens went, by harness or by model, and
// what happened last, with the way to the whole of Activity.
func (p *Page) layoutFoot(gtx layout.Context, env *pages.Env, now time.Time, wide bool) layout.Dimensions {
	th, snap := env.Th, env.Snap
	r := p.usage.now
	ranked := snap.Gate.On && p.usage.shown() && r.totals.Requests > 0
	left := func(gtx layout.Context) layout.Dimensions {
		width := gtx.Constraints.Max.X
		heading, headingDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return title(gtx, th, i18n.T("Where tokens went")) })
		height := headingDims.Size.Y
		if ranked {
			p.axis.Labels = []string{i18n.T("Harness"), i18n.T("Model")}
			control, controlDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return p.axis.Layout(gtx, th) })
			height = max(height, controlDims.Size.Y)
			place(gtx, image.Pt(width-controlDims.Size.X, (height-controlDims.Size.Y)/2), control)
		}
		place(gtx, image.Pt(0, (height-headingDims.Size.Y)/2), heading)
		y := height + gtx.Dp(th.Sp.S3)
		y += put(gtx, image.Pt(0, y), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = width
			if !ranked {
				return kit.Label{Style: th.T.Body, Color: th.R.Fg2, MaxLines: 2}.Layout(gtx, th,
					i18n.T("Nothing went through the Gate in this range."))
			}
			if p.axis.Selected == 1 {
				return p.models.layout(gtx, th, modelRows(r))
			}
			return p.harnesses.layout(gtx, th, harnessRows(r, pages.HarnessNames(snap.Harnesses)))
		}).Size.Y
		return layout.Dimensions{Size: image.Pt(width, y)}
	}
	right := func(gtx layout.Context) layout.Dimensions {
		width := gtx.Constraints.Max.X
		heading, headingDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return title(gtx, th, i18n.T("Latest")) })
		p.activity.Kind, p.activity.Small, p.activity.Icon, p.activity.Label = kit.PlaqueQuiet, true, iconGo, i18n.T("Open Activity")
		link, linkDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return p.activity.Layout(gtx, th) })
		height := max(headingDims.Size.Y, linkDims.Size.Y)
		place(gtx, image.Pt(0, (height-headingDims.Size.Y)/2), heading)
		place(gtx, image.Pt(width-linkDims.Size.X+flush(gtx, kit.PlaqueQuiet), (height-linkDims.Size.Y)/2), link)
		y := height + gtx.Dp(th.Sp.S2)
		acts := newestActs(snap.Activity)
		if len(acts) == 0 {
			y += put(gtx, image.Pt(0, y), func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = width
				return kit.Label{Style: th.T.Body, Color: th.R.Fg2, MaxLines: 2}.Layout(gtx, th,
					i18n.T("Nothing happened yet. Ask Oni something with Alt and Space and it shows here."))
			}).Size.Y
		} else {
			y += put(gtx, image.Pt(0, y), func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = width
				return p.latest.layout(gtx, th, acts, now)
			}).Size.Y
		}
		return layout.Dimensions{Size: image.Pt(width, y)}
	}
	return pair(gtx, th, wide, left, right)
}

// harnessRows ranks the range's harnesses; a client that is no registered
// harness is known only by the name it was given.
func harnessRows(r reading, names map[string]string) []ranked {
	rows := make([]ranked, 0, rankedShown)
	for _, s := range r.clients[:min(len(r.clients), rankedShown)] {
		row := ranked{key: s.key, label: names[s.key], tokens: s.tokens, part: s.part}
		if row.label == "" {
			row.label, row.mono = s.key, true
		}
		rows = append(rows, row)
	}
	return rows
}

// modelRows ranks the range's models.
func modelRows(r reading) []ranked {
	rows := make([]ranked, 0, rankedShown)
	for _, s := range r.models[:min(len(r.models), rankedShown)] {
		rows = append(rows, ranked{key: s.key, label: s.key, mono: true, tokens: s.tokens, part: s.part})
	}
	return rows
}

// pair sets two parts side by side in equal shares when there is room, and
// one under the other when there is not.
func pair(gtx layout.Context, th *theme.Theme, wide bool, left, right layout.Widget) layout.Dimensions {
	width := gtx.Constraints.Max.X
	if !wide {
		y := put(gtx, image.Point{}, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = width
			return left(gtx)
		}).Size.Y + gtx.Dp(th.Sp.S5)
		y += put(gtx, image.Pt(0, y), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = width
			return right(gtx)
		}).Size.Y
		return layout.Dimensions{Size: image.Pt(width, y)}
	}
	gap := gtx.Dp(th.Sp.S5)
	cell := (width - gap) / 2
	first := put(gtx, image.Point{}, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = cell
		return left(gtx)
	})
	second := put(gtx, image.Pt(cell+gap, 0), func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = cell
		return right(gtx)
	})
	return layout.Dimensions{Size: image.Pt(width, max(first.Size.Y, second.Size.Y))}
}

// Package overview is the board of the whole system: how Oni, the Gate and
// Kura stand, what went through the Gate, who sent it, what waits for an
// answer and what happened last.
package overview

import (
	"fmt"
	"image"
	"image/color"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/app/internal/pages"
	"ryoku/oni/app/internal/widgets"
)

var (
	icon       = kit.Icon(symbols.Home)
	iconFilled = kit.Icon(symbols.HomeFill)
)

// requestsFilter is the Activity page's sub-route for what the Gate did:
// its failures and failovers are entries of this kind.
const requestsFilter = "gate"

// modelsShown is how many models the ranking lists.
const modelsShown = 5

// Page is the overview.
type Page struct {
	sheet widgets.Sheet

	tiles [3]tile

	ranges  kit.Segmented
	usage   usage
	chart   chart
	figures figures
	again   kit.Plaque
	off     gateOff
	still   quiet

	harnesses ranking
	models    ranking
	trouble   kit.Plaque

	waiting   waiting
	approvals kit.Plaque
	latest    latest
	activity  kit.Plaque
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
const wideFrom = 860

// Layout draws the board.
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

	_, column := widgets.Column(gtx, gtx.Constraints.Max.X, 0)
	wide := column >= gtx.Dp(wideFrom)
	// a range nothing went through has no senders to rank and nothing that failed
	ranked := snap.Gate.On && p.usage.shown() && p.usage.now.totals.Requests > 0
	// the heads number the sections that show, as every page of the app does
	of := 3
	if ranked {
		of = 6
	}
	parts := []layout.Widget{
		func(gtx layout.Context) layout.Dimensions { return p.layoutTiles(gtx, th, states[:], wide) },
		func(gtx layout.Context) layout.Dimensions { return p.layoutTokens(gtx, env, now, wide, of) },
	}
	if ranked {
		parts = append(parts, func(gtx layout.Context) layout.Dimensions { return p.layoutSenders(gtx, env, wide, of) })
	}
	parts = append(parts, func(gtx layout.Context) layout.Dimensions { return p.layoutFoot(gtx, env, now, wide, of) })
	return p.sheet.Layout(gtx, th, parts...)
}

// update takes what was pressed since the last frame and keeps the reading
// and the rows current.
func (p *Page) update(gtx layout.Context, env *pages.Env, now time.Time) {
	snap := env.Snap
	if p.trouble.Clicked(gtx) {
		env.Navigate(pages.Activity, requestsFilter)
	}
	if p.approvals.Clicked(gtx) {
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
	p.off.update(gtx, env)
	p.still.update(gtx, env)
	p.waiting.sync(gtx, env.Th, snap.Pending)
	p.waiting.update(gtx, env)
	p.usage.update(gtx, env)
	if p.usage.have {
		p.chart.take(gtx, env.Th, p.usage.now, p.usage.fresh)
	}
	// the one frame that turns an active Gate idle once its last request is old
	if until := activeUntil(snap, now); !until.IsZero() {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(until.Sub(now))})
	}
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

// layoutTokens is the board's main figure: the chart of what went through
// the Gate with the range's totals beside it, or what stands in for it.
func (p *Page) layoutTokens(gtx layout.Context, env *pages.Env, now time.Time, wide bool, of int) layout.Dimensions {
	th, snap := env.Th, env.Snap
	width := gtx.Constraints.Max.X
	u := &p.usage
	plane := th.Planes().Pane
	charted := snap.Gate.On && u.shown() && u.now.totals.Requests > 0
	// a board no request ever reached has no range to switch between
	nothingYet := snap.Gate.On && !charted && len(snap.Requests) == 0 && u.problem == ""
	// the plot before there is anything to read: its rules and ruler, and nothing in them
	frame := func(gtx layout.Context, tall bool) layout.Dimensions {
		return p.chart.layout(gtx, th, plane, now, tall, true)
	}
	y := head(gtx, th, i18n.T("Tokens through the Gate"), 1, of).Size.Y + gtx.Dp(th.Sp.S3)
	if snap.Gate.On && !nothingYet {
		y += put(gtx, image.Pt(0, y), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, gtx.Constraints.Max.Y)}
			return p.layoutBar(gtx, th, charted, plane, now)
		}).Size.Y + gtx.Dp(th.Sp.S3)
	}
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
			side := gtx.Dp(288)
			gap := gtx.Dp(th.Sp.S5)
			chartDims := put(gtx, image.Pt(0, y), func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = width - side - gap
				return p.chart.layout(gtx, th, plane, now, true, false)
			})
			// the figures stand level with the plot
			put(gtx, image.Pt(width-side, y), func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = side
				return p.figures.layout(gtx, th, list, 2)
			})
			y += chartDims.Size.Y
		} else {
			body(func(gtx layout.Context) layout.Dimensions { return p.chart.layout(gtx, th, plane, now, false, false) })
			y += gtx.Dp(th.Sp.S4)
			body(func(gtx layout.Context) layout.Dimensions { return p.figures.layout(gtx, th, list, 3) })
		}
		if u.problem != "" {
			y += gtx.Dp(th.Sp.S2)
			body(func(gtx layout.Context) layout.Dimensions { return p.layoutProblem(gtx, th, u.problem) })
		}
	}
	return layout.Dimensions{Size: image.Pt(width, y+gtx.Dp(th.Sp.S5))}
}

// layoutBar is the line over the plot: the key to the series at its near
// end and the range's switch at its far end, where it stays whatever the
// plot shows. A key too wide for what the switch leaves sets its rest on a
// second line, and the two stand level on the line's middle.
func (p *Page) layoutBar(gtx layout.Context, th *theme.Theme, key bool, plane color.NRGBA, now time.Time) layout.Dimensions {
	width := gtx.Constraints.Max.X
	u := &p.usage
	p.ranges.Labels = spanLabels()
	p.ranges.Selected = u.span
	control, controlDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return p.ranges.Layout(gtx, th) })
	near := width - controlDims.Size.X
	side := gtx.Dp(16)
	working := u.loading && !u.current()
	if working {
		near -= side + gtx.Dp(th.Sp.S3)
	}
	height := controlDims.Size.Y
	var series op.CallOp
	var seriesDims layout.Dimensions
	if key {
		series, seriesDims = record(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = max(0, near-gtx.Dp(th.Sp.S4))
			return p.chart.layoutKey(gtx, th, ramp(th, plane), p.chart.counting(now))
		})
		height = max(height, seriesDims.Size.Y)
	}
	place(gtx, image.Pt(width-controlDims.Size.X, (height-controlDims.Size.Y)/2), control)
	if working {
		put(gtx, image.Pt(near, (height-side)/2), func(gtx layout.Context) layout.Dimensions {
			return kit.Working{Active: true, Size: 16}.Layout(gtx, th)
		})
	}
	if key {
		place(gtx, image.Pt(0, (height-seriesDims.Size.Y)/2), series)
	}
	return layout.Dimensions{Size: image.Pt(width, height)}
}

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
		plotHeight, side, gap = gtx.Dp(plotTall), gtx.Dp(288), gtx.Dp(th.Sp.S5)
	}
	plot := image.Rect(0, 0, width-side-gap, plotHeight)
	held := ramp(th, th.Planes().Pane).cached
	fill(gtx, image.Rect(plot.Min.X, plot.Min.Y, plot.Max.X, plot.Min.Y+1), th.R.Line())
	fill(gtx, image.Rect(plot.Min.X, plot.Min.Y+plotHeight/2, plot.Max.X, plot.Min.Y+plotHeight/2+1), th.R.Line())
	fill(gtx, image.Rect(plot.Min.X, plot.Max.Y-1, plot.Max.X, plot.Max.Y), held)
	height := plot.Max.Y + gtx.Dp(22)
	if wide {
		cell := (side - gtx.Dp(th.Sp.S4)) / 2
		for i := range 6 {
			at := image.Pt(width-side+(i%2)*(cell+gtx.Dp(th.Sp.S4)), (i/2)*gtx.Dp(figureHeight))
			fill(gtx, image.Rect(at.X, at.Y+gtx.Dp(3), at.X+gtx.Dp(64), at.Y+gtx.Dp(10)), th.R.Stone3)
			fill(gtx, image.Rect(at.X, at.Y+gtx.Dp(20), at.X+gtx.Dp(96), at.Y+gtx.Dp(40)), held)
		}
	}
	return layout.Dimensions{Size: image.Pt(width, height)}
}

// layoutSenders ranks who moved the range's tokens, by harness and by
// model, with what went wrong under the shorter list.
func (p *Page) layoutSenders(gtx layout.Context, env *pages.Env, wide bool, of int) layout.Dimensions {
	th, snap := env.Th, env.Snap
	r := p.usage.now
	names := make(map[string]string, len(snap.Harnesses))
	for _, h := range snap.Harnesses {
		names[h.ID] = h.Name
	}
	clients := make([]ranked, 0, len(r.clients))
	for _, s := range r.clients {
		row := ranked{key: s.key, label: names[s.key], tokens: s.tokens, part: s.part}
		if row.label == "" {
			// a client that is no registered harness is known only by the name it was given
			row.label, row.mono = s.key, true
		}
		clients = append(clients, row)
	}
	models := make([]ranked, 0, modelsShown)
	for _, s := range r.models[:min(len(r.models), modelsShown)] {
		models = append(models, ranked{key: s.key, label: s.key, mono: true, tokens: s.tokens, part: s.part})
	}
	rec := recentOf(snap.Requests, r.from, r.to)

	left := func(gtx layout.Context) layout.Dimensions {
		width := gtx.Constraints.Max.X
		y := head(gtx, th, i18n.T("By harness"), 2, of).Size.Y + gtx.Dp(th.Sp.S3)
		y += put(gtx, image.Pt(0, y), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = width
			return p.harnesses.layout(gtx, th, clients)
		}).Size.Y + gtx.Dp(th.Sp.S4)
		y += put(gtx, image.Pt(0, y), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = width
			return p.layoutTrouble(gtx, th, r, rec, of)
		}).Size.Y
		return layout.Dimensions{Size: image.Pt(width, y)}
	}
	right := func(gtx layout.Context) layout.Dimensions {
		width := gtx.Constraints.Max.X
		y := head(gtx, th, i18n.T("By model"), 3, of).Size.Y + gtx.Dp(th.Sp.S3)
		y += put(gtx, image.Pt(0, y), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = width
			return p.models.layout(gtx, th, models)
		}).Size.Y
		if len(r.models) > len(models) {
			// the list owns up to the models it leaves out
			y += gtx.Dp(th.Sp.S2) + put(gtx, image.Pt(0, y+gtx.Dp(th.Sp.S2)), func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = width
				return line(gtx, th, th.T.Caption, th.R.Fg3, i18n.Tf("The %d that sent the most, of %d models.", len(models), len(r.models)))
			}).Size.Y
		}
		return layout.Dimensions{Size: image.Pt(width, y)}
	}
	dims := pair(gtx, th, wide, left, right)
	dims.Size.Y += gtx.Dp(th.Sp.S5)
	return dims
}

// layoutTrouble counts what failed and what was answered by a second
// choice, and leads to those requests in Activity.
func (p *Page) layoutTrouble(gtx layout.Context, th *theme.Theme, r reading, rec recent, of int) layout.Dimensions {
	width := gtx.Constraints.Max.X
	y := head(gtx, th, i18n.T("Failures and failovers"), 4, of).Size.Y + gtx.Dp(th.Sp.S2)
	failed := i18n.T("requests failed in this range")
	if r.totals.Requests > 0 && r.totals.Failures > 0 {
		failed = i18n.Tf("requests failed, %s of this range", fmt.Sprintf("%.1f%%", 100*float64(r.totals.Failures)/float64(r.totals.Requests)))
	}
	over := i18n.Tf("answered by a second choice, of the last %d requests", rec.rows)
	if rec.rows == 0 {
		over = i18n.T("answered by a second choice")
	}
	count := mono(th, 15)
	numbers := gtx.Dp(56)
	for _, row := range [...]struct {
		n    int64
		says string
	}{{r.totals.Failures, failed}, {int64(rec.failovers), over}} {
		number, numberDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return line(gtx, th, count, th.R.Fg, grouped(row.n)) })
		place(gtx, image.Pt(0, y), number)
		words, wordsDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = max(0, width-numbers)
			return line(gtx, th, th.T.Detail, th.R.Fg2, row.says)
		})
		// the sentence stands on the number's baseline: the two faces sit differently in their lines
		place(gtx, image.Pt(numbers, y+ascent(numberDims)-ascent(wordsDims)), words)
		y += numberDims.Size.Y + gtx.Dp(th.Sp.S1)
	}
	p.trouble.Kind, p.trouble.Small, p.trouble.Icon, p.trouble.Label = kit.PlaqueQuiet, true, iconGo, i18n.T("Show them in Activity")
	y += after(gtx, th, y, &p.trouble)
	return layout.Dimensions{Size: image.Pt(width, y)}
}

// layoutFoot is what waits for the reader beside what happened last.
func (p *Page) layoutFoot(gtx layout.Context, env *pages.Env, now time.Time, wide bool, of int) layout.Dimensions {
	th, snap := env.Th, env.Snap
	left := func(gtx layout.Context) layout.Dimensions {
		width := gtx.Constraints.Max.X
		y := head(gtx, th, i18n.T("Waiting for you"), of-1, of).Size.Y + gtx.Dp(th.Sp.S3)
		if len(p.waiting.asks) == 0 {
			y += put(gtx, image.Pt(0, y), func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = width
				return kit.Label{Style: th.T.Body, Color: th.R.Fg2, MaxLines: 2}.Layout(gtx, th,
					i18n.T("Nothing waits for an answer. When a harness asks before it acts, the question shows here."))
			}).Size.Y
		} else {
			y += put(gtx, image.Pt(0, y), func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, gtx.Constraints.Max.Y)}
				return p.waiting.layout(gtx, th, len(snap.Pending))
			}).Size.Y
		}
		p.approvals.Kind, p.approvals.Small, p.approvals.Icon, p.approvals.Label = kit.PlaqueQuiet, true, iconGo, i18n.T("Approvals")
		y += gtx.Dp(th.Sp.S2) + after(gtx, th, y+gtx.Dp(th.Sp.S2), &p.approvals)
		return layout.Dimensions{Size: image.Pt(width, y)}
	}
	right := func(gtx layout.Context) layout.Dimensions {
		width := gtx.Constraints.Max.X
		y := head(gtx, th, i18n.T("Latest"), of, of).Size.Y + gtx.Dp(th.Sp.S2)
		acts := newestActs(snap.Activity)
		if len(acts) == 0 {
			y += gtx.Dp(th.Sp.S1) + put(gtx, image.Pt(0, y+gtx.Dp(th.Sp.S1)), func(gtx layout.Context) layout.Dimensions {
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
		p.activity.Kind, p.activity.Small, p.activity.Icon, p.activity.Label = kit.PlaqueQuiet, true, iconGo, i18n.T("Activity")
		y += gtx.Dp(th.Sp.S2) + after(gtx, th, y+gtx.Dp(th.Sp.S2), &p.activity)
		return layout.Dimensions{Size: image.Pt(width, y)}
	}
	return pair(gtx, th, wide, left, right)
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

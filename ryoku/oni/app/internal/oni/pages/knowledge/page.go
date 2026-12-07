// Package knowledge is the page of what Oni draws on and hands out: the
// code index Prowl keeps, the text every harness is told, the voice command
// and the asks made lately.
package knowledge

import (
	"image"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"

	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
)

var icon = kit.Icon(symbols.MenuBook)

// SheetRoute is the page's one place of its own: the skill text open as a
// sheet.
const SheetRoute = "skill"

// wideFrom is the column width in dp from which the page stands in two
// columns.
const wideFrom = 880

// Page is the knowledge page.
type Page struct {
	sheet widgets.Sheet

	prowl  prowl
	skill  skill
	voice  voice
	asks   asks
	reader reader
	rise   [4]anim.Reveal

	// link is the connection whose facts the page has read: a new one, after
	// a loss or after Oni was off, is read whole.
	link uint64
	// again asks for a fresh reading: the page was opened anew.
	again bool
	// reading is true while the sheet is the view. shown is the view the
	// last frame drew; when the two differ the new view arrives as a page
	// does in this window, fading in while it slides to its place.
	reading bool
	shown   bool
	arrive  anim.Rise
	turned  bool
	// band plays the skill text's change of place: it moves from under the
	// code index to the foot of the page, or back, when Prowl turns up or goes
	// missing. known and wasAbsent are what the last frame saw.
	band      anim.Tween
	known     bool
	wasAbsent bool
	banding   bool
	// focus names the control that takes the keyboard after the view changed.
	focus *widget.Clickable
}

// New makes the page.
func New() *Page {
	p := &Page{}
	for order := range p.rise {
		p.rise[order].Order = order
	}
	return p
}

func (*Page) ID() string         { return pages.Knowledge }
func (*Page) Title() string      { return i18n.T("Knowledge") }
func (*Page) Icon() *widget.Icon { return icon }

// Route opens the sheet for "skill" and the page itself for anything else.
func (p *Page) Route(sub string) {
	reading := sub == SheetRoute
	switch {
	case reading && !p.reading:
		p.reader.rewind()
		// a window that opens on the sheet has no opener to carry the keyboard from
		if p.turned {
			p.focus = &p.reader.back.Clickable
		}
	case !reading && p.reading:
		p.focus = &p.skill.read.Clickable
	case !reading:
		// the rail brought the reader back: what Prowl and the history say may have moved on
		p.again = true
	}
	p.reading = reading
}

// load reads what the page shows that no subscription brings.
func (p *Page) load(env *pages.Env) {
	p.prowl.load(env)
	p.skill.load(env)
	p.asks.load(env)
}

// Layout draws the page, or the sheet over it.
func (p *Page) Layout(gtx layout.Context, env *pages.Env) layout.Dimensions {
	th := env.Th
	switch {
	case env.Snap.Phase != conn.Ready:
		// nothing answers now; the connection that follows is read whole
	case env.Snap.Link != p.link:
		p.link = env.Snap.Link
		p.load(env)
	case p.again:
		p.prowl.load(env)
		p.asks.load(env)
	}
	p.again = false
	if p.focus != nil {
		gtx.Execute(key.FocusCmd{Tag: p.focus})
		p.focus = nil
	}

	if !p.turned {
		// a window that opens on the sheet starts there: the window plays its own arrival
		p.turned, p.shown = true, p.reading
	}
	if p.shown != p.reading {
		p.shown = p.reading
		p.arrive.Start(gtx)
	}
	opacity, shift := p.arrive.Value(gtx)
	size := gtx.Constraints.Max
	gtx.Constraints = layout.Exact(size)
	fade := paint.PushOpacity(gtx.Ops, opacity)
	defer fade.Pop()
	move := op.Offset(image.Pt(int(shift+.5), 0)).Push(gtx.Ops)
	defer move.Pop()
	if p.reading {
		if _, closed := p.reader.Layout(gtx, env, &p.skill); closed {
			env.Navigate(pages.Knowledge, "")
		}
	} else {
		p.sheet.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions { return p.board(gtx, env) })
	}
	return layout.Dimensions{Size: size}
}

// board is the page itself. Where there is room the code index stands
// beside the voice command and the asks, and the skill text lies under all
// three as one band; in a narrow window the four follow one another. On a
// machine without Prowl the index has two sentences to say, so the skill
// text moves up under them rather than leave half the page bare.
func (p *Page) board(gtx layout.Context, env *pages.Env) layout.Dimensions {
	th := env.Th
	width := gtx.Constraints.Max.X
	wide := width >= gtx.Dp(wideFrom)
	absent := p.prowl.absent()
	banded := wide && !absent
	// the heads count the parts in the order they are read: down the left,
	// down the right, then the band; the parts arrive in that order too
	at := struct{ index, told, voice, asked int }{1, 2, 3, 4}
	if banded {
		at.voice, at.asked, at.told = 2, 3, 4
	}
	stagger := func(n int, section layout.Widget) layout.Widget {
		return p.risen(n-1, th.Motion.Navigate, th.Motion.RevealStagger, section)
	}
	index := stagger(at.index, func(gtx layout.Context) layout.Dimensions { return p.prowl.Layout(gtx, env, at.index) })
	voice := stagger(at.voice, func(gtx layout.Context) layout.Dimensions { return p.voice.Layout(gtx, env, at.voice) })
	asked := stagger(at.asked, func(gtx layout.Context) layout.Dimensions { return p.asks.Layout(gtx, env, at.asked) })
	told := stagger(at.told, func(gtx layout.Context) layout.Dimensions {
		dims, open := p.skill.Layout(gtx, env, at.told)
		if open {
			env.Navigate(pages.Knowledge, SheetRoute)
		}
		return dims
	})
	told = p.settled(gtx, th, absent, told)
	// a part ends with the kit's own room below it; a little more keeps
	// parts that stand open on the pane from reading as one
	between := th.Sp.S2
	if !wide {
		return stack(gtx, between, index, told, voice, asked)
	}
	gap := gtx.Dp(th.Sp.S6)
	right := (width - gap) * 37 / 100
	left := width - gap - right
	column := func(x, width int, parts ...layout.Widget) int {
		inner := gtx
		inner.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, gtx.Constraints.Max.Y)}
		offset := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		defer offset.Pop()
		return stack(inner, between, parts...).Size.Y
	}
	if !banded {
		height := max(column(0, left, index, told), column(left+gap, right, voice, asked))
		return layout.Dimensions{Size: image.Pt(width, height)}
	}
	height := max(column(0, left, index), column(left+gap, right, voice, asked)) + gtx.Dp(between)
	offset := op.Offset(image.Pt(0, height)).Push(gtx.Ops)
	height += told(gtx).Size.Y
	offset.Pop()
	return layout.Dimensions{Size: image.Pt(width, height)}
}

// settled plays the skill text's change of place when what Prowl reports
// changed after the page had read it once: it fades in and settles from a
// little below, as a part does when the page opens. The first reading is the
// page's own arrival and plays nothing here.
func (p *Page) settled(gtx layout.Context, th *theme.Theme, absent bool, section layout.Widget) layout.Widget {
	if p.known && absent != p.wasAbsent {
		p.band = anim.Tween{Duration: th.Motion.Navigate, Ease: anim.EaseChisel}
		p.band.Set(gtx, 0)
		p.band.Set(gtx, 1)
		p.banding = true
	}
	p.known, p.wasAbsent = p.prowl.loaded, absent
	return func(gtx layout.Context) layout.Dimensions {
		if !p.banding {
			return section(gtx)
		}
		shown := p.band.Value(gtx)
		if shown >= 1 {
			p.banding = false
			return section(gtx)
		}
		fade := paint.PushOpacity(gtx.Ops, shown)
		shift := op.Offset(image.Pt(0, int(float32(gtx.Dp(tokens.SizeWorkPaneRise))*(1-shown)+.5))).Push(gtx.Ops)
		dims := section(gtx)
		shift.Pop()
		fade.Pop()
		return dims
	}
}

// risen plays a section's entrance the first time the page is shown: it
// fades in and settles from a little below, a step after the one before.
func (p *Page) risen(order int, move, stagger time.Duration, section layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		opacity, below := p.rise[order].Step(gtx, move, stagger, float32(gtx.Dp(tokens.SizeWorkPaneRise)))
		if opacity >= 1 {
			return section(gtx)
		}
		fade := paint.PushOpacity(gtx.Ops, opacity)
		shift := op.Offset(image.Pt(0, int(below+.5))).Push(gtx.Ops)
		dims := section(gtx)
		shift.Pop()
		fade.Pop()
		return dims
	}
}

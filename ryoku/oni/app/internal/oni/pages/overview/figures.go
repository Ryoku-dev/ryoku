package overview

import (
	"fmt"
	"image"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/app/internal/oni/widgets"
)

// figure is one total beside the chart: what it counts, the number and,
// where the number needs it, what it rests on.
type figure struct {
	label string
	value float64
	write func(float64) string
	note  string
	// none shows a dash: there is nothing to count from.
	none bool
}

// figures are the range's six totals in large mono, each counting to its
// value when the reading changes.
type figures struct {
	rolls [6]widgets.Rolling
}

func whole(v float64) string { return grouped(int64(v + .5)) }

func percent(v float64) string { return fmt.Sprintf("%.0f%%", v) }

func millis(v float64) string {
	if v >= 10000 {
		return fmt.Sprintf("%.1f s", v/1000)
	}
	return fmt.Sprintf("%.0f ms", v)
}

// figuresOf reads the six totals out of a reading and the recent rows.
func figuresOf(r reading, rec recent) [6]figure {
	in := r.tokensIn()
	cached := 0.0
	if in > 0 {
		cached = 100 * float64(r.totals.CacheRead) / float64(in)
	}
	first := figure{label: i18n.T("First token"), value: float64(rec.medianMs), write: millis, note: i18n.Tf("median of the last %d", rec.rows)}
	if rec.rows == 0 {
		first.none, first.note = true, i18n.T("no recent request")
	}
	return [6]figure{
		{label: i18n.T("Requests"), value: float64(r.totals.Requests), write: whole},
		{label: i18n.T("Tokens in"), value: float64(in), write: widgets.Compact},
		{label: i18n.T("Tokens out"), value: float64(r.totals.Output), write: widgets.Compact},
		{label: i18n.T("Cached"), value: cached, write: percent, note: i18n.T("of tokens in")},
		{label: i18n.T("Saved"), value: float64(r.totals.Saved), write: widgets.Compact, note: i18n.T("an estimate")},
		first,
	}
}

// figureHeight is one cell's height in dp.
const figureHeight = 68

// layout sets the figures in a grid of the given columns.
func (f *figures) layout(gtx layout.Context, th *theme.Theme, list [6]figure, columns int) layout.Dimensions {
	width := gtx.Constraints.Max.X
	gap := gtx.Dp(th.Sp.S4)
	cell := (width - gap*(columns-1)) / columns
	rows := (len(list) + columns - 1) / columns
	height := gtx.Dp(figureHeight)
	style := mono(th, 22)
	for i, fig := range list {
		at := image.Pt((i%columns)*(cell+gap), (i/columns)*height)
		y := at.Y
		y += put(gtx, image.Pt(at.X, y), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = cell
			return caps(gtx, th, th.R.Fg2, fig.label)
		}).Size.Y + gtx.Dp(2)
		shown := ""
		if fig.none {
			shown = "-"
			put(gtx, image.Pt(at.X, y), func(gtx layout.Context) layout.Dimensions { return line(gtx, th, style, th.R.Fg3, shown) })
		} else {
			roll := &f.rolls[i]
			roll.Value, roll.Format, roll.Style = fig.value, fig.write, style
			put(gtx, image.Pt(at.X, y), func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = cell
				return roll.Layout(gtx, th)
			})
			shown = fig.write(fig.value)
		}
		y += gtx.Sp(style.Line)
		if fig.note != "" {
			put(gtx, image.Pt(at.X, y), func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = cell
				return line(gtx, th, th.T.Caption, th.R.Fg3, fig.note)
			})
		}
		// one node per figure, saying the settled value whatever the count shows
		area := clip.Rect(image.Rect(at.X, at.Y, at.X+cell, at.Y+height)).Push(gtx.Ops)
		semantic.LabelOp(fig.label).Add(gtx.Ops)
		semantic.DescriptionOp(shown).Add(gtx.Ops)
		area.Pop()
	}
	return layout.Dimensions{Size: image.Pt(width, rows*height-gtx.Dp(th.Sp.S2))}
}

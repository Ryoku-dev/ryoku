package activity

import (
	"image"
	"io"
	"strings"
	"time"

	"gioui.org/io/clipboard"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/app/internal/oni/pages"
)

// bundleShown is how many requests an open bundle lists before it sends the
// reader to the model requests themselves.
const bundleShown = 8

// copyText puts text on the clipboard.
func copyText(gtx layout.Context, text string) {
	gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(text))})
}

// layoutDetail is the part of a row that opens: the text the line kept,
// when the row itself could not show all of it, and every fact the entry
// carries; or a bundle's requests.
func (t *timeline) layoutDetail(gtx layout.Context, env *pages.Env, r row, st *rowState, c cols, said bool) layout.Dimensions {
	th := env.Th
	x := c.text
	width := c.width - x - gtx.Dp(th.Sp.S2)
	y := gtx.Dp(th.Sp.S1)
	if r.kind == rowBundle {
		y += room(gtx, image.Pt(x, y), width, func(gtx layout.Context) layout.Dimensions {
			return t.layoutRequests(gtx, env, r, st)
		}).Size.Y
		return layout.Dimensions{Size: image.Pt(c.width, y+gtx.Dp(th.Sp.S4))}
	}
	e := r.entry
	// only a tool call, an ask and a lookup keep text of their own; the detail of the rest restates their facts
	keeper := e.Kind == kindTool || e.Kind == kindAsk || e.Kind == kindContext
	why := ""
	switch {
	case e.Kind == kindAction:
		why = i18n.T("An action keeps facts only: the text or picture it worked on is never written down.")
	case keeper && e.Detail == "":
		why = i18n.T("Text was off when this was written, so the line holds facts only.")
	case (keeper || e.Kind == kindKura) && e.Detail != "" && !said:
		if st.copy.Clicked(gtx) {
			copyText(gtx, e.Detail)
			env.Toast(i18n.T("Copied the text."))
		}
		y += room(gtx, image.Pt(x, y), width, func(gtx layout.Context) layout.Dimensions {
			return layoutKept(gtx, th, e.Detail, e.Kind == kindTool, &st.copy)
		}).Size.Y + gtx.Dp(th.Sp.S3)
	}
	if why != "" {
		y += room(gtx, image.Pt(x, y), width, func(gtx layout.Context) layout.Dimensions {
			return wrapped(gtx, th, th.T.Detail, th.R.Fg2, why)
		}).Size.Y + gtx.Dp(th.Sp.S3)
	}
	y += room(gtx, image.Pt(x, y), width, func(gtx layout.Context) layout.Dimensions {
		return layoutFacts(gtx, th, factsOf(e, t.names, t.zone))
	}).Size.Y
	return layout.Dimensions{Size: image.Pt(c.width, y+gtx.Dp(th.Sp.S4))}
}

// layoutKept sets the redacted text a line kept on a plate of its own, with
// the way to copy it. A command line is set in the value face, a question
// as prose.
func layoutKept(gtx layout.Context, th *theme.Theme, text string, command bool, copier *kit.IconPlaque) layout.Dimensions {
	width := gtx.Constraints.Max.X
	pad := gtx.Dp(th.Sp.S3)
	copier.Kind, copier.Small, copier.Icon, copier.Description = kit.PlaqueQuiet, true, iconCopy, i18n.T("Copy the text")
	button, buttonDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return copier.Layout(gtx, th) })
	style := th.T.Body
	if command {
		style = mono(th, 11)
	}
	words, wordsDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = max(0, width-2*pad-buttonDims.Size.X-gtx.Dp(th.Sp.S2))
		return wrapped(gtx, th, style, th.R.Fg, text)
	})
	edge := gtx.Dp(th.Sp.S1)
	height := max(wordsDims.Size.Y+2*pad, buttonDims.Size.Y+2*edge)
	bounds := image.Rect(0, 0, width, height)
	cut := gtx.Dp(th.Cut.Small)
	kit.Fill(gtx, th, bounds, cut, th.R.Field)
	kit.Stroke(gtx, th, bounds, cut, max(1, gtx.Dp(1)), th.R.Vein)
	place(gtx, image.Pt(pad, (height-wordsDims.Size.Y)/2), words)
	place(gtx, image.Pt(width-edge-buttonDims.Size.X, edge), button)
	return layout.Dimensions{Size: bounds.Max}
}

// layoutFacts sets labelled values as a datasheet: what the entry did
// first, then what every entry has (when, who, how long). Where there is
// room they run down two columns of equal length; a value that needs the
// whole width goes under both.
func layoutFacts(gtx layout.Context, th *theme.Theme, facts []fact) layout.Dimensions {
	width := gtx.Constraints.Max.X
	gap := gtx.Dp(th.Sp.S5)
	label := gtx.Dp(128)
	rowHeight := gtx.Dp(26)
	var short, about, wide []fact
	for _, f := range facts {
		switch {
		case f.wide:
			wide = append(wide, f)
		case f.about:
			about = append(about, f)
		default:
			short = append(short, f)
		}
	}
	short = append(short, about...)
	column := func(at image.Point, cell int, list []fact) int {
		for index, f := range list {
			top := at.Y + index*rowHeight
			name, nameDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = label - gtx.Dp(th.Sp.S2)
				return caps(gtx, th, th.R.Fg2, f.label)
			})
			place(gtx, image.Pt(at.X, top+(rowHeight-nameDims.Size.Y)/2), name)
			style := th.T.Detail
			if f.mono {
				style = mono(th, 10)
			}
			value, valueDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = max(0, cell-label)
				return line(gtx, th, style, th.R.Fg, f.value)
			})
			place(gtx, image.Pt(at.X+label, top+(rowHeight-valueDims.Size.Y)/2), value)
			area := clip.Rect(image.Rect(at.X, top, at.X+cell, top+rowHeight)).Push(gtx.Ops)
			semantic.LabelOp(f.label).Add(gtx.Ops)
			semantic.DescriptionOp(f.value).Add(gtx.Ops)
			area.Pop()
		}
		return len(list) * rowHeight
	}
	y := 0
	if width >= gtx.Dp(600) && len(short) > 1 {
		cell := (width - gap) / 2
		half := (len(short) + 1) / 2
		y = max(column(image.Point{}, cell, short[:half]), column(image.Pt(cell+gap, 0), cell, short[half:]))
	} else {
		y = column(image.Point{}, width, short)
	}
	for _, f := range wide {
		name, nameDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return caps(gtx, th, th.R.Fg2, f.label) })
		ink := th.R.Fg
		if f.tone != palette.Idle {
			ink = toneInk(th, f.tone)
		}
		value, valueDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = max(0, width-label)
			return wrapped(gtx, th, th.T.Detail, ink, f.value)
		})
		pad := (rowHeight - gtx.Sp(th.T.Detail.Line)) / 2
		place(gtx, image.Pt(0, y+(rowHeight-nameDims.Size.Y)/2), name)
		place(gtx, image.Pt(label, y+pad), value)
		height := max(rowHeight, valueDims.Size.Y+2*pad)
		area := clip.Rect(image.Rect(0, y, width, y+height)).Push(gtx.Ops)
		semantic.LabelOp(f.label).Add(gtx.Ops)
		semantic.DescriptionOp(f.value).Add(gtx.Ops)
		area.Pop()
		y += height
	}
	return layout.Dimensions{Size: image.Pt(width, y)}
}

// layoutRequests lists a bundle's newest requests as a table and offers
// each of them as a row of its own.
func (t *timeline) layoutRequests(gtx layout.Context, env *pages.Env, r row, st *rowState) layout.Dimensions {
	th := env.Th
	width := gtx.Constraints.Max.X
	if st.each.Clicked(gtx) {
		t.pick = filterModels
	}
	rowHeight := gtx.Dp(26)
	clock, size, length := gtx.Dp(72), gtx.Dp(168), gtx.Dp(tookWidth)
	y := 0
	for _, e := range r.bundle[:min(len(r.bundle), bundleShown)] {
		when := time.UnixMilli(e.Time).In(t.zone).Format("15:04:05")
		mid := y + rowHeight/2
		stamp, stampDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return line(gtx, th, th.T.Mono, th.R.Fg2, when) })
		place(gtx, image.Pt(0, mid-stampDims.Size.Y/2), stamp)
		what, whatDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = max(0, width-clock-size-length-2*gtx.Dp(th.Sp.S3))
			return line(gtx, th, th.T.Mono, th.R.Fg, e.Detail)
		})
		place(gtx, image.Pt(clock, mid-whatDims.Size.Y/2), what)
		went, wentDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return line(gtx, th, th.T.Mono, th.R.Fg2, throughput(e)) })
		place(gtx, image.Pt(width-length-gtx.Dp(th.Sp.S3)-wentDims.Size.X, mid-wentDims.Size.Y/2), went)
		long, longDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			return line(gtx, th, th.T.Mono, th.R.Fg2, took(e.DurationMs))
		})
		place(gtx, image.Pt(width-longDims.Size.X, mid-longDims.Size.Y/2), long)
		area := clip.Rect(image.Rect(0, y, width, y+rowHeight)).Push(gtx.Ops)
		semantic.LabelOp(e.Detail).Add(gtx.Ops)
		area.Pop()
		y += rowHeight
	}
	y += gtx.Dp(th.Sp.S2)
	st.each.Kind, st.each.Small, st.each.Icon, st.each.Label = kit.PlaqueTonal, true, iconGo, i18n.T("Show each request")
	button, buttonDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return st.each.Layout(gtx, th) })
	place(gtx, image.Pt(0, y), button)
	if rest := len(r.bundle) - bundleShown; rest > 0 {
		note, noteDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			return line(gtx, th, th.T.Detail, th.R.Fg2, i18n.Tf("and %d more, each with the reason its model was chosen", rest))
		})
		place(gtx, image.Pt(buttonDims.Size.X+gtx.Dp(th.Sp.S3), y+(buttonDims.Size.Y-noteDims.Size.Y)/2), note)
	} else {
		note, noteDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			return line(gtx, th, th.T.Detail, th.R.Fg2, i18n.T("Each has the reason its model was chosen."))
		})
		place(gtx, image.Pt(buttonDims.Size.X+gtx.Dp(th.Sp.S3), y+(buttonDims.Size.Y-noteDims.Size.Y)/2), note)
	}
	return layout.Dimensions{Size: image.Pt(width, y+buttonDims.Size.Y)}
}

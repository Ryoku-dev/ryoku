package activity

import (
	"image"
	"image/color"
	"math"
	"sort"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/gesture"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

// The list's measures in dp. A row is one height, a title with a line under
// it, so the times down the left keep one beat; a narrow list lets the line
// under the title wrap, up to narrowLines lines, and the row grows with it.
const (
	rowTall     = 54
	timeWidth   = 44
	markSide    = 16
	whoWidth    = 160
	endWidth    = 104
	tookWidth   = 64
	narrowBelow = 720
	narrowLines = 3
)

// cols is where a row's parts stand in a list of one width.
type cols struct {
	width int
	// mark is the kind mark's left edge and rail its centre line.
	mark, rail int
	// text is where titles start and textEnd where their room ends.
	text, textEnd int
	// who is where the asker's name starts; narrow lists have no such
	// column and say it in the line under the title.
	who    int
	narrow bool
	// end is where the outcome starts and took the duration's right edge.
	end, took int
	chevron   int
}

func columns(gtx layout.Context, th *theme.Theme, width int) cols {
	c := cols{width: width, narrow: width < gtx.Dp(narrowBelow)}
	c.mark = gtx.Dp(timeWidth) + gtx.Dp(th.Sp.S3)
	c.rail = c.mark + gtx.Dp(markSide)/2
	c.text = c.mark + gtx.Dp(markSide) + gtx.Dp(th.Sp.S3)
	c.chevron = width - gtx.Dp(markSide) - gtx.Dp(th.Sp.S2)
	c.took = c.chevron - gtx.Dp(th.Sp.S3)
	c.end = c.took - gtx.Dp(tookWidth) - gtx.Dp(th.Sp.S3) - gtx.Dp(endWidth)
	c.textEnd = c.end - gtx.Dp(th.Sp.S4)
	if !c.narrow {
		c.who = c.end - gtx.Dp(th.Sp.S3) - gtx.Dp(whoWidth)
		c.textEnd = c.who - gtx.Dp(th.Sp.S4)
	}
	return c
}

// face is what a row says: its words, ready to set.
type face struct {
	mark             *widget.Icon
	when             string
	title            string
	line             string
	lineMono         bool
	who              string
	whoMono          bool
	end              verdict
	took             string
	revision, design int
}

// rowState is what a row keeps between frames.
type rowState struct {
	click gesture.Click
	open  bool
	// unfold runs from 0, shut, to 1, open; arrive from 0, not yet in the
	// list, to 1, standing; lit from 1, just changed, to 0.
	unfold, arrive, lit, hover anim.Tween
	// size is a bundle's size when it was last drawn, to see it grow.
	size int
	face face
	had  bool

	copy kit.IconPlaque
	each kit.Plaque
}

func entryFace(e wire.Entry, n names, zone *time.Location) face {
	f := face{
		mark: kindIcon(e.Kind), when: time.UnixMilli(e.Time).In(zone).Format("15:04"),
		title: e.Title, end: outcome(e), took: took(e.DurationMs),
	}
	f.line, f.lineMono = summary(e, n)
	if f.line == "" {
		// an entry that kept nothing to say still names the operation it was
		f.line, f.lineMono = e.Fields["op"], true
		if f.line == "" {
			f.line = e.Kind
		}
	}
	f.who, f.whoMono = who(e, n)
	return f
}

// bundleFace tells an hour's plain model requests as one line: how many,
// over what stretch, which providers answered and what went through.
func bundleFace(requests []wire.Entry, n names, zone *time.Location) face {
	f := face{
		mark: iconModel, when: time.UnixMilli(requests[0].Time).In(zone).Format("15:04"),
		title: i18n.Tf("%d model requests", len(requests)), end: verdict{text: i18n.T("Done")}, lineMono: true,
	}
	providers := map[string]int{}
	askers := map[string]bool{}
	var order, people []string
	in, out := 0, 0
	for _, e := range requests {
		provider := e.Fields["provider"]
		if providers[provider] == 0 {
			order = append(order, provider)
		}
		providers[provider]++
		if name, _ := who(e, n); name != "" && !askers[name] {
			askers[name] = true
			people = append(people, name)
		}
		if count, ok := number(e.Fields["input"]); ok {
			in += count
		}
		if count, ok := number(e.Fields["output"]); ok {
			out += count
		}
	}
	sort.SliceStable(order, func(a, b int) bool { return providers[order[a]] > providers[order[b]] })
	// each part keeps its words together, so a wrapped line breaks only between parts
	whole := func(part string) string { return strings.ReplaceAll(part, " ", "\u00a0") }
	parts := make([]string, 0, 5)
	if from := time.UnixMilli(requests[len(requests)-1].Time).In(zone).Format("15:04"); from != f.when {
		parts = append(parts, whole(i18n.Tf("%s to %s", from, f.when)))
	}
	for index, provider := range order {
		if index == 3 {
			parts = append(parts, whole(i18n.Tf("%d more", len(order)-3)))
			break
		}
		parts = append(parts, whole(i18n.Tf("%s %d", provider, providers[provider])))
	}
	f.line = strings.Join(parts, "  ·  ")
	if in+out > 0 {
		f.line += "  ·  " + whole(i18n.Tf("%s in, %s out", widgets.Compact(float64(in)), widgets.Compact(float64(out))))
	}
	switch len(people) {
	case 0:
	case 1:
		f.who = people[0]
	case 2:
		f.who = i18n.Tf("%s and %s", people[0], people[1])
	default:
		f.who = i18n.Tf("%s and %d more", people[0], len(people)-1)
	}
	return f
}

// ease moves a tween toward on or off over the given times.
func ease(gtx layout.Context, tween *anim.Tween, on bool, in, out time.Duration) float32 {
	tween.Ease = anim.EaseChisel
	if on {
		tween.Set(gtx, 1)
		tween.Duration = in
	} else {
		tween.Set(gtx, 0)
		tween.Duration = out
	}
	return tween.Value(gtx)
}

// toneInk is the ink of an outcome that did not go as asked. A mineral is
// drawn toward the text ink on paper so it reads at body size in light.
func toneInk(th *theme.Theme, tone palette.Tone) color.NRGBA {
	ink := th.R.Stone(tone)
	if th.R.Dark {
		return ink
	}
	return palette.Mix(ink, th.R.Fg, .35)
}

func (f face) semantics(gtx layout.Context, open bool) {
	semantic.Button.Add(gtx.Ops)
	semantic.LabelOp(f.title).Add(gtx.Ops)
	semantic.DescriptionOp(f.line).Add(gtx.Ops)
	semantic.SelectedOp(open).Add(gtx.Ops)
}

// layoutRow draws one entry or bundle: its line, and under it the part that
// opens. It reports the row's whole height.
func (t *timeline) layoutRow(gtx layout.Context, env *pages.Env, index int, r row, c cols) layout.Dimensions {
	th := env.Th
	st := t.state(gtx, r.key)
	if !st.had || st.face.revision != t.built || st.face.design != int(th.Design) {
		if r.kind == rowBundle {
			st.face = bundleFace(r.bundle, t.names, t.zone)
		} else {
			st.face = entryFace(r.entry, t.names, t.zone)
		}
		st.face.revision, st.face.design, st.had = t.built, int(th.Design), true
	}
	f := st.face
	if r.kind == rowBundle {
		if st.size != 0 && len(r.bundle) > st.size {
			// a request joined the run: the row is lit once and settles
			st.lit = anim.Tween{Duration: 3 * th.Motion.Move, Ease: anim.EaseChisel}
			st.lit.Set(gtx, 1)
			st.lit.Set(gtx, 0)
		}
		st.size = len(r.bundle)
	}

	for {
		e, ok := st.click.Update(gtx.Source)
		if !ok {
			break
		}
		switch e.Kind {
		case gesture.KindPress:
			t.cursor, t.keys, t.clicked = index, false, true
			gtx.Execute(key.FocusCmd{Tag: t})
		case gesture.KindClick:
			st.open = !st.open
			gtx.Execute(op.InvalidateCmd{})
		}
	}

	titleLine := gtx.Sp(th.T.Label.Line)
	detailLine := gtx.Sp(th.T.Detail.Line)
	// pad is the room above and under a title with one line under it
	pad := (gtx.Dp(rowTall) - titleLine - gtx.Dp(2) - detailLine) / 2
	top := pad
	centre := top + titleLine/2

	// the line under the title is measured first: a narrow list wraps it to a
	// second line before it cuts anything, and the row grows with it
	style := th.T.Detail
	if f.lineMono {
		style = th.T.Mono
	}
	// a wrapped line breaks after a dot, never before one, so no line starts with it
	words := f.line
	if c.narrow {
		words = strings.ReplaceAll(words, "  ·  ", "\u00a0\u00a0·  ")
	}
	// the wide columns stand on the title's line, so the line under it has the row's whole width;
	// a narrow list gives the right of the line to who asked
	lineRoom := max(0, c.took-c.text)
	if c.narrow && f.who != "" {
		lineRoom = max(0, c.textEnd-c.text)
	}
	var under op.CallOp
	var underDims layout.Dimensions
	if f.line != "" {
		under, underDims = record(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = lineRoom
			if c.narrow {
				return clamped(gtx, th, style, th.R.Fg2, words, narrowLines)
			}
			return line(gtx, th, style, th.R.Fg2, f.line)
		})
	}
	height := max(gtx.Dp(rowTall), 2*pad+titleLine+gtx.Dp(2)+underDims.Size.Y)

	st.unfold.Duration, st.unfold.Ease = th.Motion.HubUnfold, anim.EaseChisel
	if st.open {
		st.unfold.Set(gtx, 1)
	} else {
		st.unfold.Set(gtx, 0)
	}
	opened := st.unfold.Value(gtx)

	whole := op.Record(gtx.Ops)
	bounds := image.Rect(0, 0, c.width, height)
	cut := gtx.Dp(th.Cut.Small)
	// an open row wears the selection's wash; the pointer's own wash would only grey it
	if opened > 0 {
		kit.Fill(gtx, th, bounds, cut, palette.WithAlpha(th.R.Select(), opened))
	}
	if wash := ease(gtx, &st.hover, st.click.Hovered() && gtx.Source.Enabled(), th.Motion.HoverIn, th.Motion.HoverOut) * (1 - opened); wash > 0 {
		kit.Fill(gtx, th, bounds, cut, palette.WithAlpha(th.R.Hover(), wash))
	}
	if st.click.Pressed() {
		kit.Fill(gtx, th, bounds, cut, th.R.Press())
	}
	if lit := st.lit.Value(gtx); lit > 0 {
		kit.Fill(gtx, th, bounds, cut, palette.WithAlpha(th.R.Select(), lit))
	}
	if t.focused && t.keys && t.cursor == index {
		kit.FocusRing(gtx, th, bounds.Inset(gtx.Dp(4)), cut)
	}

	// the rail joins a day's marks into one line and stops clear of each mark
	side, gap := gtx.Dp(markSide), gtx.Dp(5)
	markTop := centre - side/2
	if !r.first {
		fill(gtx, image.Rect(c.rail, 0, c.rail+1, markTop-gap), th.R.Guide())
	}
	if !r.last {
		fill(gtx, image.Rect(c.rail, markTop+side+gap, c.rail+1, height), th.R.Guide())
	}
	markAt := op.Offset(image.Pt(c.mark, markTop)).Push(gtx.Ops)
	// a refusal or a failure is found by its mark as well as by its word
	markInk := th.R.Fg2
	if f.end.tone != palette.Idle {
		markInk = toneInk(th, f.end.tone)
	}
	glyph(gtx, f.mark, side, markInk)
	markAt.Pop()

	when, whenDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return line(gtx, th, th.T.Mono, th.R.Fg2, f.when) })
	place(gtx, image.Pt(gtx.Dp(timeWidth)-whenDims.Size.X, centre-whenDims.Size.Y/2), when)

	put(gtx, image.Pt(c.text, top), func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = max(0, c.textEnd-c.text)
		return line(gtx, th, th.T.Label, th.R.Fg, f.title)
	})
	// said is true while the line under the title shows all of its text, so the open row need not say it again
	said := true
	lineTop := top + titleLine + gtx.Dp(2)
	if f.line != "" {
		nudge := 0
		if underDims.Size.Y < detailLine*3/2 {
			nudge = (detailLine - underDims.Size.Y) / 2
		}
		place(gtx, image.Pt(c.text, lineTop+nudge), under)
		if st.open || opened > 0 {
			_, full := record(gtx, func(gtx layout.Context) layout.Dimensions {
				if c.narrow {
					gtx.Constraints.Max.X = lineRoom
					return wrapped(gtx, th, style, th.R.Fg2, words)
				}
				gtx.Constraints.Max.X = 1 << 20
				return line(gtx, th, style, th.R.Fg2, f.line)
			})
			if c.narrow {
				said = full.Size.Y <= underDims.Size.Y
			} else {
				said = full.Size.X <= lineRoom
			}
		}
	}
	if c.narrow && f.who != "" {
		// with no column of its own on the title's line, who asked stands under the outcome, where the wide list has its column
		put(gtx, image.Pt(c.end, lineTop), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = max(0, c.took-c.end)
			if f.whoMono {
				return clamped(gtx, th, th.T.Mono, th.R.Fg2, f.who, 2)
			}
			return clamped(gtx, th, th.T.Detail, th.R.Fg2, f.who, 2)
		})
	}
	if !c.narrow && f.who != "" {
		whoStyle := th.T.Detail
		if f.whoMono {
			whoStyle = th.T.Mono
		}
		name, nameDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = gtx.Dp(whoWidth)
			return line(gtx, th, whoStyle, th.R.Fg2, f.who)
		})
		place(gtx, image.Pt(c.who, centre-nameDims.Size.Y/2), name)
	}
	if f.end.text != "" {
		style, ink := th.T.Detail, th.R.Fg2
		if f.end.tone != palette.Idle {
			style, ink = th.T.Label, toneInk(th, f.end.tone)
		}
		// the mark stands after the word, so the words of every row keep one left edge
		warnSide, warnGap := gtx.Dp(14), gtx.Dp(th.Sp.S1)
		wordRoom := gtx.Dp(endWidth)
		if f.end.icon != nil {
			wordRoom -= warnSide + warnGap
		}
		end, endDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = wordRoom
			return line(gtx, th, style, ink, f.end.text)
		})
		place(gtx, image.Pt(c.end, centre-endDims.Size.Y/2), end)
		if f.end.icon != nil {
			warnAt := op.Offset(image.Pt(c.end+endDims.Size.X+warnGap, centre-warnSide/2)).Push(gtx.Ops)
			glyph(gtx, f.end.icon, warnSide, ink)
			warnAt.Pop()
		}
	}
	if f.took != "" {
		length, lengthDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return line(gtx, th, th.T.Mono, th.R.Fg2, f.took) })
		place(gtx, image.Pt(c.took-lengthDims.Size.X, centre-lengthDims.Size.Y/2), length)
	}
	// the chevron turns over as the row opens
	origin := f32.Pt(float32(c.chevron)+float32(side)/2, float32(centre))
	turn := op.Affine(f32.Affine2D{}.Rotate(origin, opened*math.Pi)).Push(gtx.Ops)
	chevronAt := op.Offset(image.Pt(c.chevron, centre-side/2)).Push(gtx.Ops)
	glyph(gtx, iconOpen, side, th.R.Fg2)
	chevronAt.Pop()
	turn.Pop()

	area := clip.Rect(bounds).Push(gtx.Ops)
	st.click.Add(gtx.Ops)
	pointer.CursorPointer.Add(gtx.Ops)
	f.semantics(gtx, st.open)
	area.Pop()

	total := height
	if st.open || opened > 0 {
		panelGtx := gtx
		if !st.open {
			// a part on its way shut takes no press
			panelGtx = gtx.Disabled()
		}
		panel, panelDims := record(panelGtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Constraints{Min: image.Pt(c.width, 0), Max: image.Pt(c.width, 1<<20)}
			return t.layoutDetail(gtx, env, r, st, c, said)
		})
		shown := int(float32(panelDims.Size.Y)*opened + .5)
		if !r.last {
			fill(gtx, image.Rect(c.rail, height, c.rail+1, height+shown), th.R.Guide())
		}
		window := clip.Rect(image.Rect(0, height, c.width, height+shown)).Push(gtx.Ops)
		fade := paint.PushOpacity(gtx.Ops, opened)
		place(gtx, image.Pt(0, height), panel)
		fade.Pop()
		window.Pop()
		total += shown
	}
	if !r.last {
		fill(gtx, image.Rect(c.text, total-1, c.width, total), th.R.Line())
	}
	call := whole.Stop()

	// a row that just arrived opens into the list from nothing
	arrived := st.arrive.Value(gtx)
	shown := int(float32(total)*arrived + .5)
	window := clip.Rect(image.Rect(0, 0, c.width, shown)).Push(gtx.Ops)
	fade := paint.PushOpacity(gtx.Ops, arrived)
	call.Add(gtx.Ops)
	fade.Pop()
	window.Pop()
	return layout.Dimensions{Size: image.Pt(c.width, shown)}
}

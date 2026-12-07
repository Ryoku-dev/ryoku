package overview

import (
	"image"
	"image/color"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"

	"ryoku/oni/app/internal/oni/widgets"
)

// The stack, from the baseline up: what was sent fresh, what came back,
// what the provider read from its cache, and the estimate of what was
// saved. series numbers them for the key and the read-out.
const (
	seriesInput = iota
	seriesOutput
	seriesCached
	seriesSaved
)

// chart is the board's main figure: tokens per bucket as stacked columns,
// with the saved estimate hatched on top of each. A new range prints in
// from the left; a newer reading of the same range grows where it changed.
// The pointer, or the arrow keys while the plot has the focus, picks one
// bucket and a read-out states its exact values.
type chart struct {
	// shown is the reading on screen and fresh the number it was taken as.
	shown reading
	fresh int
	// before holds the heights the columns leave from, by bucket start.
	before map[int64]bucket
	morph  anim.Tween
	print  anim.Tween

	inside  bool
	pointer float32
	// cursor is the bucket the keys chose; -1 means the newest.
	cursor int
	// readout glides beside the chosen bucket and lit fades it in and out.
	readout anim.Chase
	lit     anim.Tween
	placed  bool
	focus   anim.Tween
}

// take puts a reading on the chart and says how it arrives.
func (c *chart) take(gtx layout.Context, th *theme.Theme, r reading, fresh int) {
	if fresh == c.fresh {
		return
	}
	sameRange := c.fresh != 0 && c.shown.span == r.span
	c.before = nil
	if sameRange {
		c.before = make(map[int64]bucket, len(c.shown.buckets))
		for _, b := range c.shown.buckets {
			c.before[b.start] = b
		}
		c.morph = anim.Tween{Duration: th.Motion.Move, Ease: anim.EaseChisel}
		c.morph.Set(gtx, 0)
		c.morph.Set(gtx, 1)
	} else {
		c.print = anim.Tween{Duration: th.Motion.CountUp, Ease: anim.EaseChisel}
		c.print.Set(gtx, 0)
		c.print.Set(gtx, 1)
		c.cursor = -1
	}
	c.shown, c.fresh = r, fresh
}

// at is the reading's bucket i as it stands this frame.
func (c *chart) at(gtx layout.Context, i int) bucket {
	b := c.shown.buckets[i]
	if c.before == nil {
		return b
	}
	t := float64(c.morph.Value(gtx))
	if t >= 1 {
		c.before = nil
		return b
	}
	from := c.before[b.start]
	mix := func(a, z int64) int64 { return a + int64(float64(z-a)*t) }
	b.input, b.output = mix(from.input, b.input), mix(from.output, b.output)
	b.cached, b.saved = mix(from.cached, b.cached), mix(from.saved, b.saved)
	return b
}

// plotHeights are the plot's height beside the figures and above them.
const (
	plotTall  = unit.Dp(204)
	plotShort = unit.Dp(126)
)

// layout draws the plot and the axis across the width it is given. The key
// to its series stands over it, on the line the page keeps for the range.
// A still chart is only the frame, rules and ruler, for a range with nothing
// to read: it takes no pointer and no keys.
func (c *chart) layout(gtx layout.Context, th *theme.Theme, plane color.NRGBA, now time.Time, tall, still bool) layout.Dimensions {
	width := gtx.Constraints.Max.X
	plotHeight := gtx.Dp(plotShort)
	if tall {
		plotHeight = gtx.Dp(plotTall)
	}
	axisHeight := gtx.Dp(tokens.SizeChartTick) + gtx.Dp(3) + gtx.Sp(th.T.MonoSm.Line)
	size := image.Pt(width, plotHeight+axisHeight)
	plot := image.Rect(0, 0, width, plotHeight)
	n := len(c.shown.buckets)

	// the scale's figures keep a gutter of their own, so no column stands on them
	gutter := min(gtx.Dp(40), width/4)
	room := max(1, width-gutter)
	slot := room
	if n > 0 {
		slot = max(1, room/n)
	}
	gap := 0
	if slot >= 12 {
		gap = max(1, gtx.Dp(2))
	}
	// columns with room between them stand on whole pixels and end at the right edge, where now is;
	// a range too dense for that runs edge to edge as one stepped shape, where a pixel more or less does not show
	left := width - slot*n
	column := func(i int) (int, int) { return left + i*slot, left + (i+1)*slot - gap }
	locate := func(x float32) int { return (int(x) - left) / slot }
	if n > 0 && slot < 8 {
		column = func(i int) (int, int) { return gutter + i*room/n, gutter + (i+1)*room/n }
		locate = func(x float32) int { return (int(x) - gutter) * n / room }
	}

	chosen := -1
	if !still {
		c.events(gtx, n, locate)
		chosen = c.chosen(gtx, n)
	}

	in := ramp(th, plane)

	peak := int64(0)
	for i := range n {
		b := c.shown.buckets[i]
		peak = max(peak, b.tokens()+b.saved)
	}
	top := scaleTop(float64(peak))
	y := func(v int64) int {
		return plot.Max.Y - 1 - int(float64(v)/top*float64(plotHeight-1)+.5)
	}

	// the scale: a rule at the top and one half way, each with its value
	half := plot.Min.Y + plotHeight/2
	rule := th.R.Line()
	if still {
		// with no columns to stand against, the faintest rule does not show on every pane
		rule = th.R.Guide()
	}
	fill(gtx, image.Rect(0, plot.Min.Y, width, plot.Min.Y+1), rule)
	fill(gtx, image.Rect(0, half, width, half+1), rule)
	if peak > 0 {
		put(gtx, image.Pt(0, plot.Min.Y+gtx.Dp(3)), func(gtx layout.Context) layout.Dimensions {
			return line(gtx, th, th.T.MonoSm, th.R.Fg3, widgets.Compact(top))
		})
		put(gtx, image.Pt(0, half+gtx.Dp(3)), func(gtx layout.Context) layout.Dimensions {
			return line(gtx, th, th.T.MonoSm, th.R.Fg3, widgets.Compact(top/2))
		})
	}

	if chosen >= 0 {
		from, to := column(chosen)
		fill(gtx, image.Rect(from, plot.Min.Y+1, max(to, from+1), plot.Max.Y-1), th.R.Press())
	}

	if peak == 0 {
		if !still {
			put(gtx, image.Pt(gutter, plot.Min.Y+plotHeight/2-gtx.Sp(th.T.Detail.Line)-gtx.Dp(th.Sp.S2)), func(gtx layout.Context) layout.Dimensions {
				return line(gtx, th, th.T.Detail, th.R.Fg2, i18n.T("No request went through the Gate in this range."))
			})
		}
	} else {
		printed := c.print.Value(gtx)
		reveal := clip.Rect(image.Rect(0, plot.Min.Y, int(float32(width)*printed+.5), plot.Max.Y)).Push(gtx.Ops)
		// one shape per series: the rectangles are gathered first, since only one path can be open at a time
		// parts[4] is the rim: the top line of what is drawn low or hatched
		var parts [5][]image.Rectangle
		for i := range n {
			b := c.at(gtx, i)
			from, to := column(i)
			to = max(to, from+1)
			floor := plot.Max.Y - 1
			level := int64(0)
			for k, part := range [...]int64{b.input, b.output, b.cached, b.saved} {
				if part <= 0 {
					continue
				}
				level += part
				head := min(y(level), floor)
				// a part too small for a pixel still shows it was there
				if head == floor && k < 3 {
					head = floor - 1
				}
				if head < floor {
					parts[k] = append(parts[k], image.Rect(from, head, to, floor))
					if k >= seriesCached {
						parts[4] = append(parts[4], image.Rect(from, head, to, head+1))
					}
				}
				floor = head
			}
		}
		paint.FillShape(gtx.Ops, in.input, clip.Outline{Path: rects(gtx, parts[seriesInput])}.Op())
		paint.FillShape(gtx.Ops, in.output, clip.Outline{Path: rects(gtx, parts[seriesOutput])}.Op())
		paint.FillShape(gtx.Ops, in.cached, clip.Outline{Path: rects(gtx, parts[seriesCached])}.Op())
		if len(parts[seriesSaved]) > 0 {
			kit.Hatch(gtx.Ops, rects(gtx, parts[seriesSaved]), plot, gtx.Dp(4), max(1, gtx.Dp(tokens.SizeChartHatchLine)), in.hatch)
		}
		paint.FillShape(gtx.Ops, in.rim, clip.Outline{Path: rects(gtx, parts[4])}.Op())
		reveal.Pop()
	}
	fill(gtx, image.Rect(0, plot.Max.Y-1, width, plot.Max.Y), th.R.Vein)

	c.layoutAxis(gtx, th, plot, column, now, !still)
	if still {
		return layout.Dimensions{Size: size}
	}

	if chosen >= 0 && peak > 0 {
		b := c.shown.buckets[chosen]
		from, to := column(chosen)
		mark := gtx.Dp(2)
		centre, headY := (from+max(to, from+1))/2, y(b.tokens()+b.saved)
		// in the text ink: the columns carry the accent, so the one being read is marked apart from them
		fill(gtx, image.Rect(centre-mark, headY-mark-1, centre+mark+1, headY+mark), th.R.Fg)
	}
	c.layoutReadout(gtx, th, in, plot, chosen, column, now.Location())

	focused := gtx.Focused(c)
	ring := transition(gtx, &c.focus, focused, th.Motion.FocusIn, th.Motion.FocusOut)
	kit.FocusRingAlpha(gtx, th, plot, 0, ring)

	area := clip.Rect(plot).Push(gtx.Ops)
	event.Op(gtx.Ops, c)
	semantic.LabelOp(i18n.T("Tokens over time")).Add(gtx.Ops)
	if chosen >= 0 {
		semantic.DescriptionOp(c.sentence(chosen, now)).Add(gtx.Ops)
	}
	area.Pop()
	return layout.Dimensions{Size: size}
}

// events reads the pointer and, while the plot has the focus, the arrow keys.
func (c *chart) events(gtx layout.Context, n int, locate func(float32) int) {
	for {
		raw, ok := gtx.Event(
			pointer.Filter{Target: c, Kinds: pointer.Move | pointer.Enter | pointer.Leave | pointer.Cancel | pointer.Press},
			key.FocusFilter{Target: c},
			key.Filter{Focus: c, Name: key.NameLeftArrow},
			key.Filter{Focus: c, Name: key.NameRightArrow},
			key.Filter{Focus: c, Name: key.NameHome},
			key.Filter{Focus: c, Name: key.NameEnd},
		)
		if !ok {
			break
		}
		switch e := raw.(type) {
		case pointer.Event:
			switch e.Kind {
			case pointer.Leave, pointer.Cancel:
				c.inside = false
			case pointer.Press:
				// a press takes the focus, so the keys go on from where the pointer read
				c.inside, c.pointer = true, e.Position.X
				if n > 0 {
					c.cursor = min(max(locate(e.Position.X), 0), n-1)
				}
				gtx.Execute(key.FocusCmd{Tag: c})
			default:
				c.inside, c.pointer = true, e.Position.X
			}
		case key.Event:
			if e.State != key.Press || n == 0 {
				continue
			}
			at := c.cursor
			if at < 0 || at >= n {
				at = n - 1
			}
			switch e.Name {
			case key.NameLeftArrow:
				at = max(0, at-1)
			case key.NameRightArrow:
				at = min(n-1, at+1)
			case key.NameHome:
				at = 0
			case key.NameEnd:
				at = n - 1
			}
			// the keys take over from a pointer that is only resting on the plot
			c.cursor, c.inside = at, false
		}
	}
	if c.inside && n > 0 {
		c.cursor = min(max(locate(c.pointer), 0), n-1)
	}
}

// chosen is the bucket to read out: the pointer's, or the keys' while the
// plot has the focus. A still render has no pointer and reads nothing.
func (c *chart) chosen(gtx layout.Context, n int) int {
	if n == 0 || !gtx.Source.Enabled() {
		return -1
	}
	if c.inside || gtx.Focused(c) {
		if c.cursor < 0 || c.cursor >= n {
			return n - 1
		}
		return c.cursor
	}
	return -1
}

// seriesNow numbers the key's entry for the column still being counted. It
// is no series of the stack, so the read-out does not list it.
const seriesNow = seriesSaved + 1

// swatch is one entry of the key: which series it is and what it is called.
type swatch struct {
	series int
	name   string
}

func swatches() []swatch {
	return []swatch{
		{seriesInput, i18n.T("Input")},
		{seriesOutput, i18n.T("Output")},
		{seriesCached, i18n.T("Cached read")},
		{seriesSaved, i18n.T("Saved, an estimate")},
	}
}

// drawSwatch draws a series small, the way the chart draws it large.
func drawSwatch(gtx layout.Context, in inks, series int, box image.Rectangle) {
	rim := image.Rect(box.Min.X, box.Min.Y, box.Max.X, box.Min.Y+1)
	switch series {
	case seriesInput:
		fill(gtx, box, in.input)
	case seriesOutput:
		fill(gtx, box, in.output)
	case seriesCached:
		fill(gtx, box, in.cached)
		fill(gtx, rim, in.rim)
	default:
		kit.Hatch(gtx.Ops, clip.Rect(box).Path(), box, gtx.Dp(4), max(1, gtx.Dp(tokens.SizeChartHatchLine)), in.hatch)
		fill(gtx, rim, in.rim)
	}
}

// layoutKey names the series, and the mark under the newest column while
// that column is still being counted. It carries no figures: the totals
// stand beside the chart and the read-out has the exact ones. A key wider
// than the room it is given sets its rest on a second line.
func (c *chart) layoutKey(gtx layout.Context, th *theme.Theme, in inks, live bool) layout.Dimensions {
	height := gtx.Sp(th.T.Caption.Line)
	side := gtx.Dp(9)
	room := gtx.Constraints.Max.X
	gap := gtx.Dp(th.Sp.S4)
	entries := make([]swatch, 0, 5)
	entries = append(entries, swatches()...)
	if live {
		entries = append(entries, swatch{series: seriesNow, name: i18n.T("Counting now")})
	}
	at, row, widest := 0, 0, 0
	for _, s := range entries {
		name, nameDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			return line(gtx, th, th.T.Caption, th.R.Fg2, s.name)
		})
		if need := side + gtx.Dp(6) + nameDims.Size.X; at > 0 && at+need > room {
			widest = max(widest, at-gap)
			at, row = 0, row+1
		}
		top := row * (height + gtx.Dp(th.Sp.S1))
		box := image.Rect(at, top+(height-side)/2, at+side, top+(height+side)/2)
		if s.series == seriesNow {
			// the mark the axis draws under the newest column, in the text ink
			fill(gtx, image.Rect(box.Min.X, box.Max.Y-max(2, gtx.Dp(3)), box.Max.X, box.Max.Y), th.R.Fg)
		} else {
			drawSwatch(gtx, in, s.series, box)
		}
		at += side + gtx.Dp(6)
		place(gtx, image.Pt(at, top), name)
		at += nameDims.Size.X + gap
	}
	widest = max(widest, at-gap)
	return layout.Dimensions{Size: image.Pt(max(0, widest), (row+1)*height+row*gtx.Dp(th.Sp.S1))}
}

// counting is whether the newest column is a time that has not ended yet.
func (c *chart) counting(now time.Time) bool {
	n := len(c.shown.buckets)
	return n > 0 && now.UnixMilli() >= c.shown.buckets[n-1].start
}

// layoutAxis marks the times under the plot and the bucket still being
// counted, in the text ink so it does not read as more of its column.
func (c *chart) layoutAxis(gtx layout.Context, th *theme.Theme, plot image.Rectangle, column func(int) (int, int), now time.Time, counting bool) {
	tick := gtx.Dp(tokens.SizeChartTick)
	width := plot.Dx()
	// a ruler under the plot: a short mark for every bucket while there is room for them
	if n := len(c.shown.buckets); n > 0 {
		if first, next := column(0); n == 1 || next-first >= gtx.Dp(8) {
			for i := range n {
				at, _ := column(i)
				fill(gtx, image.Rect(at, plot.Max.Y, at+1, plot.Max.Y+tick/2), th.R.Vein)
			}
		}
	}
	last := -1 << 30
	for _, t := range ticks(c.shown, now.Location()) {
		at, _ := column(t.at)
		label, dims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			return line(gtx, th, th.T.MonoSm, th.R.Fg3, t.label)
		})
		x := max(0, min(width-dims.Size.X, at))
		if x < last+gtx.Dp(th.Sp.S3) {
			continue
		}
		fill(gtx, image.Rect(at, plot.Max.Y, at+1, plot.Max.Y+tick), th.R.Vein)
		place(gtx, image.Pt(x, plot.Max.Y+tick+gtx.Dp(3)), label)
		last = x + dims.Size.X
	}
	if n := len(c.shown.buckets); counting && n > 0 && now.UnixMilli() >= c.shown.buckets[n-1].start {
		from, to := column(n - 1)
		to = max(to, from+gtx.Dp(3))
		fill(gtx, image.Rect(from, plot.Max.Y, to, plot.Max.Y+max(2, gtx.Dp(3))), th.R.Fg)
	}
}

// readoutWidth is the read-out's width in dp.
const readoutWidth = 216

// layoutReadout states the chosen bucket's exact values on a small plate
// beside it, on the side with more room.
func (c *chart) layoutReadout(gtx layout.Context, th *theme.Theme, in inks, plot image.Rectangle, chosen int, column func(int) (int, int), loc *time.Location) {
	lit := transition(gtx, &c.lit, chosen >= 0, th.Motion.Quick, th.Motion.Quick)
	if chosen < 0 {
		if lit <= 0 {
			c.placed = false
		}
		// it fades where it last stood; without a bucket it has nothing to say
		return
	}
	width := min(gtx.Dp(readoutWidth), plot.Dx())
	from, to := column(chosen)
	target := max(to, from+1) + gtx.Dp(th.Sp.S3)
	if target+width > plot.Max.X {
		target = from - gtx.Dp(th.Sp.S3) - width
	}
	target = max(0, min(plot.Max.X-width, target))
	if !c.placed {
		c.readout.Snap(float32(target))
		c.placed = true
	}
	c.readout.Set(float32(target))
	x := int(c.readout.Value(gtx) + .5)

	b := c.shown.buckets[chosen]
	pad := gtx.Dp(th.Sp.S3)
	row := gtx.Sp(th.T.Caption.Line) + gtx.Dp(th.Sp.S1)
	keys := swatches()
	values := [...]string{grouped(b.input), grouped(b.output), grouped(b.cached), i18n.Tf("about %s", grouped(b.saved))}
	height := pad + gtx.Sp(th.T.MonoSm.Line) + gtx.Dp(th.Sp.S2) + len(keys)*row + gtx.Dp(th.Sp.S2) + row + pad - gtx.Dp(th.Sp.S1)
	bounds := image.Rect(x, plot.Min.Y+gtx.Dp(th.Sp.S2), x+width, plot.Min.Y+gtx.Dp(th.Sp.S2)+height)

	fade := paint.PushOpacity(gtx.Ops, lit)
	defer fade.Pop()
	cut := gtx.Dp(th.Cut.Tooltip)
	plate := th.R.Stone4
	kit.Fill(gtx, th, bounds, cut, plate)
	kit.Stroke(gtx, th, bounds, cut, max(1, gtx.Dp(tokens.SizeHairline)), th.R.Edge)

	y := bounds.Min.Y + pad
	put(gtx, image.Pt(x+pad, y), func(gtx layout.Context) layout.Dimensions {
		return caps(gtx, th, th.R.Fg2, bucketName(c.shown, chosen, loc))
	})
	y += gtx.Sp(th.T.MonoSm.Line) + gtx.Dp(th.Sp.S2)
	side := gtx.Dp(9)
	entry := func(name, value string, draw func(box image.Rectangle)) {
		textLine := gtx.Sp(th.T.Caption.Line)
		at := x + pad
		if draw != nil {
			draw(image.Rect(at, y+(textLine-side)/2, at+side, y+(textLine+side)/2))
			at += side + gtx.Dp(6)
		}
		put(gtx, image.Pt(at, y), func(gtx layout.Context) layout.Dimensions {
			return line(gtx, th, th.T.Caption, th.R.Fg2, name)
		})
		number, numberDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			return line(gtx, th, mono(th, 11), th.R.Fg, value)
		})
		place(gtx, image.Pt(bounds.Max.X-pad-numberDims.Size.X, y+(textLine-numberDims.Size.Y)/2), number)
		y += row
	}
	for k, s := range keys {
		name := s.name
		if s.series == seriesSaved {
			name = i18n.T("Saved")
		}
		entry(name, values[k], func(box image.Rectangle) { drawSwatch(gtx, in, s.series, box) })
	}
	fill(gtx, image.Rect(x+pad, y+gtx.Dp(2), bounds.Max.X-pad, y+gtx.Dp(2)+1), th.R.Line())
	y += gtx.Dp(th.Sp.S2)
	entry(i18n.T("Requests"), grouped(b.requests), nil)
}

// sentence states one bucket in full, for a screen reader.
func (c *chart) sentence(i int, now time.Time) string {
	b := c.shown.buckets[i]
	return i18n.Tf("%s: %s in, %s out, %s read from cache, about %s saved, %s requests.",
		bucketName(c.shown, i, now.Location()), grouped(b.input), grouped(b.output), grouped(b.cached), grouped(b.saved), grouped(b.requests))
}

// tickMark labels the axis under the bucket at.
type tickMark struct {
	at    int
	label string
}

// ticks picks the buckets worth naming: every sixth hour of a day, each
// midnight of a week, each Monday of a month.
func ticks(r reading, loc *time.Location) []tickMark {
	var out []tickMark
	for i, b := range r.buckets {
		t := time.UnixMilli(b.start).In(loc)
		switch spans[r.span].id {
		case "24h":
			if t.Hour()%6 == 0 {
				out = append(out, tickMark{at: i, label: t.Format("15:04")})
			}
		case "7d":
			if t.Hour() == 0 {
				out = append(out, tickMark{at: i, label: t.Format("Mon 2")})
			}
		default:
			if t.Weekday() == time.Monday {
				out = append(out, tickMark{at: i, label: t.Format("2 Jan")})
			}
		}
	}
	return out
}

// bucketName says when a bucket is: its hour, or its day.
func bucketName(r reading, i int, loc *time.Location) string {
	t := time.UnixMilli(r.buckets[i].start).In(loc)
	if spans[r.span].bucket == "day" {
		return t.Format("Mon 2 Jan")
	}
	return t.Format("Mon 2 Jan, 15:00")
}

// scaleTop rounds a peak up to a step of a power of ten whose half is also
// a number worth reading, so the top rule and the one half way both carry one.
func scaleTop(peak float64) float64 {
	if peak <= 0 {
		return 1
	}
	power := 1.0
	for power*10 <= peak {
		power *= 10
	}
	for _, step := range [...]float64{1, 1.2, 1.5, 2, 3, 4, 5, 6, 8, 10} {
		if peak <= step*power {
			return step * power
		}
	}
	return 10 * power
}

// rects is the outline of every rectangle in one shape, so a whole series
// fills at once.
func rects(gtx layout.Context, list []image.Rectangle) clip.PathSpec {
	var path clip.Path
	path.Begin(gtx.Ops)
	for _, r := range list {
		path.MoveTo(layout.FPt(r.Min))
		path.LineTo(layout.FPt(image.Pt(r.Max.X, r.Min.Y)))
		path.LineTo(layout.FPt(r.Max))
		path.LineTo(layout.FPt(image.Pt(r.Min.X, r.Max.Y)))
		path.Close()
	}
	return path.End()
}

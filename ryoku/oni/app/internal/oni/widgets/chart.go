package widgets

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
)

// Series is one named line of values, one value per point in time.
type Series struct {
	Name   string
	Values []float64
}

// Tick labels the axis under one point.
type Tick struct {
	At    int
	Label string
}

// Band hatches the points from From to To, to say something about them:
// the hour still running, a weekend, a time Oni was off.
type Band struct {
	From, To int
}

// Chart is a time series: stacked areas or stacked bars over a ruled axis,
// with a read-out that follows the pointer. It prints in from the left the
// first time it is shown and is still afterwards.
type Chart struct {
	// Name is what a screen reader calls the chart.
	Name string
	// Series stack from the baseline up, the first lowest and strongest.
	Series []Series
	// Bars draws one stacked bar per point instead of areas.
	Bars bool
	// Points names each point for the read-out, such as "14:00".
	Points []string
	Ticks  []Tick
	Band   *Band
	// Height is the plot's height; zero means 148.
	Height unit.Dp
	// Format writes a value; nil means Compact.
	Format func(float64) string
	// Plane is the surface under the chart; zero means the design's card.
	Plane color.NRGBA

	inside  bool
	pointer float32
	drawn   anim.Tween
	shown   bool
}

// seriesShare is how much ink each stacked series takes, lowest first.
var seriesShare = []float32{.72, .46, .30, .20, .13, .09}

func (c *Chart) ink(th *theme.Theme, plane color.NRGBA, k int) color.NRGBA {
	return palette.Mix(plane, th.R.Fg, seriesShare[min(k, len(seriesShare)-1)])
}

func (c *Chart) points() int {
	n := 0
	for _, s := range c.Series {
		n = max(n, len(s.Values))
	}
	return n
}

// Layout draws the legend, the plot and the axis in the width it is given.
func (c *Chart) Layout(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	format := c.Format
	if format == nil {
		format = Compact
	}
	plane := c.Plane
	if plane == (color.NRGBA{}) {
		plane = th.Planes().Card
	}
	width := gtx.Constraints.Max.X
	legendHeight := gtx.Sp(th.T.Caption.Line) + gtx.Dp(th.Sp.S2)
	plotHeight := gtx.Dp(c.Height)
	if c.Height == 0 {
		plotHeight = gtx.Dp(148)
	}
	tickHeight := gtx.Dp(tokens.SizeChartTick) + gtx.Sp(th.T.MonoSm.Line)
	size := image.Pt(width, legendHeight+plotHeight+tickHeight)
	plot := image.Rect(0, legendHeight, width, legendHeight+plotHeight)
	n := c.points()

	for {
		raw, ok := gtx.Event(pointer.Filter{Target: c, Kinds: pointer.Move | pointer.Enter | pointer.Leave | pointer.Cancel})
		if !ok {
			break
		}
		if e, ok := raw.(pointer.Event); ok {
			c.inside = e.Kind == pointer.Move || e.Kind == pointer.Enter
			c.pointer = e.Position.X
		}
	}

	// the stack: totals[k][i] is the height of series 0..k at point i
	totals := make([][]float64, len(c.Series))
	peak := 0.0
	for k, s := range c.Series {
		totals[k] = make([]float64, n)
		for i := range n {
			if k > 0 {
				totals[k][i] = totals[k-1][i]
			}
			if i < len(s.Values) {
				totals[k][i] += s.Values[i]
			}
			peak = max(peak, totals[k][i])
		}
	}
	top := ceiling(peak)
	slot := float32(width)
	if n > 0 {
		slot = float32(width) / float32(n)
	}
	x := func(i int) float32 {
		if c.Bars {
			return slot * (float32(i) + .5)
		}
		if n < 2 {
			return 0
		}
		return float32(i) * float32(width-1) / float32(n-1)
	}
	y := func(v float64) float32 {
		return float32(plot.Max.Y-1) - float32(v/top)*float32(plotHeight-1)
	}
	hover := -1
	if c.inside && n > 0 && gtx.Source.Enabled() {
		if c.Bars {
			hover = int(c.pointer / slot)
		} else if n > 1 {
			hover = int(c.pointer/(float32(width-1)/float32(n-1)) + .5)
		}
		hover = min(max(hover, 0), n-1)
	}

	c.layoutLegend(gtx, th, plane, format, hover, width)

	fill(gtx, image.Rect(0, plot.Min.Y, width, plot.Min.Y+1), th.R.Line())
	fill(gtx, image.Rect(0, plot.Max.Y-1, width, plot.Max.Y), th.R.Vein)
	enough := n >= 2 || c.Bars && n >= 1
	if !enough || peak == 0 {
		call, dims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			return line(gtx, th, th.T.Detail, th.R.Fg3, i18n.T("Nothing was counted yet."))
		})
		place(gtx, image.Pt((width-dims.Size.X)/2, plot.Min.Y+(plotHeight-dims.Size.Y)/2), call)
	} else {
		c.drawn.Duration, c.drawn.Ease = th.Motion.CountUp, anim.EaseChisel
		if !c.shown {
			c.drawn.Set(gtx, 0)
			c.shown = true
		}
		c.drawn.Set(gtx, 1)
		reveal := clip.Rect(image.Rect(0, plot.Min.Y, int(float32(width)*c.drawn.Value(gtx)+.5), plot.Max.Y)).Push(gtx.Ops)
		if c.Bars {
			c.layoutBars(gtx, th, plane, totals, x, y, slot, plot)
		} else {
			c.layoutAreas(gtx, th, plane, totals, x, y, plot)
		}
		if c.Band != nil && c.Band.To >= c.Band.From && c.Band.From < n {
			from, to := x(c.Band.From), x(min(c.Band.To, n-1))
			if c.Bars {
				from, to = from-slot/2, to+slot/2
			}
			span := image.Rect(int(from), plot.Min.Y, max(int(to), int(from)+1), plot.Max.Y-1)
			kit.Hatch(gtx.Ops, clip.Rect(span).Path(), span, gtx.Dp(tokens.SizeChartHatchGap), max(1, gtx.Dp(tokens.SizeChartHatchLine)),
				palette.SRGBAlpha(th.R.Fg, plane, tokens.AlphaHatch))
		}
		reveal.Pop()
		// the label of the ceiling, so the heights can be read as numbers
		call, _ := record(gtx, func(gtx layout.Context) layout.Dimensions {
			return line(gtx, th, th.T.MonoSm, th.R.Fg3, format(top))
		})
		place(gtx, image.Pt(0, plot.Min.Y+gtx.Dp(3)), call)
		if hover >= 0 {
			at := int(x(hover))
			fill(gtx, image.Rect(at, plot.Min.Y, at+1, plot.Max.Y-1), th.R.GuideLit())
			mark := gtx.Dp(3)
			head := int(y(totals[len(totals)-1][hover]))
			// the one accent on the chart: the point under the pointer
			fill(gtx, image.Rect(at-mark, head-mark, at+mark+1, head+mark+1), th.R.Sel)
		}
	}
	c.layoutTicks(gtx, th, x, plot, width)

	area := clip.Rect(plot).Push(gtx.Ops)
	// positions arrive relative to this area, whose left edge is the plot's
	event.Op(gtx.Ops, c)
	area.Pop()
	whole := clip.Rect(image.Rectangle{Max: size}).Push(gtx.Ops)
	semantic.LabelOp(c.Name).Add(gtx.Ops)
	whole.Pop()
	return layout.Dimensions{Size: size}
}

func (c *Chart) layoutLegend(gtx layout.Context, th *theme.Theme, plane color.NRGBA, format func(float64) string, hover, width int) {
	gap, swatch := gtx.Dp(th.Sp.S3), gtx.Dp(8)
	height := gtx.Sp(th.T.Caption.Line)
	at := 0
	grand := 0.0
	for k, s := range c.Series {
		sum := 0.0
		if hover >= 0 {
			if hover < len(s.Values) {
				sum = s.Values[hover]
			}
		} else {
			for _, v := range s.Values {
				sum += v
			}
		}
		grand += sum
		if s.Name == "" {
			continue
		}
		box := image.Rect(at, (height-swatch)/2, at+swatch, (height+swatch)/2)
		kit.Fill(gtx, th, box, gtx.Dp(th.Cut.Token), c.ink(th, plane, k))
		at += swatch + gtx.Dp(6)
		name, nameDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			return line(gtx, th, th.T.Caption, th.R.Fg2, s.Name)
		})
		place(gtx, image.Pt(at, 0), name)
		at += nameDims.Size.X + gtx.Dp(6)
		value, valueDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			return line(gtx, th, th.T.Mono, th.R.Fg, format(sum))
		})
		place(gtx, image.Pt(at, (height-valueDims.Size.Y)/2), value)
		at += valueDims.Size.X + gap
	}
	// the right end names what the numbers are of: one point, or the whole window
	label := i18n.Tf("Total %s", format(grand))
	if hover >= 0 {
		point := ""
		if hover < len(c.Points) {
			point = c.Points[hover]
		}
		label = i18n.Tf("%s  %s", point, format(grand))
	}
	end, endDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		return line(gtx, th, th.T.Mono, th.R.Fg2, label)
	})
	if width-endDims.Size.X > at {
		place(gtx, image.Pt(width-endDims.Size.X, (height-endDims.Size.Y)/2), end)
	}
}

func (c *Chart) layoutAreas(gtx layout.Context, th *theme.Theme, plane color.NRGBA, totals [][]float64, x func(int) float32, y func(float64) float32, plot image.Rectangle) {
	base := float32(plot.Max.Y - 1)
	for k := len(totals) - 1; k >= 0; k-- {
		var area clip.Path
		area.Begin(gtx.Ops)
		area.MoveTo(f32.Pt(x(0), base))
		for i, v := range totals[k] {
			area.LineTo(f32.Pt(x(i), y(v)))
		}
		area.LineTo(f32.Pt(x(len(totals[k])-1), base))
		area.Close()
		paint.FillShape(gtx.Ops, c.ink(th, plane, k), clip.Outline{Path: area.End()}.Op())
	}
	crest := totals[len(totals)-1]
	var edge clip.Path
	edge.Begin(gtx.Ops)
	edge.MoveTo(f32.Pt(x(0), y(crest[0])))
	for i, v := range crest[1:] {
		edge.LineTo(f32.Pt(x(i+1), y(v)))
	}
	paint.FillShape(gtx.Ops, th.R.Fg, clip.Stroke{Path: edge.End(), Width: float32(gtx.Dp(tokens.SizeChartLine))}.Op())
}

func (c *Chart) layoutBars(gtx layout.Context, th *theme.Theme, plane color.NRGBA, totals [][]float64, x func(int) float32, y func(float64) float32, slot float32, plot image.Rectangle) {
	gap := float32(max(1, gtx.Dp(2)))
	half := max((slot-gap)/2, .5)
	for i := range totals[0] {
		floor := plot.Max.Y - 1
		for k := range totals {
			head := int(y(totals[k][i]))
			if head < floor {
				fill(gtx, image.Rect(int(x(i)-half), head, max(int(x(i)+half), int(x(i)-half)+1), floor), c.ink(th, plane, k))
			}
			floor = min(floor, head)
		}
	}
}

func (c *Chart) layoutTicks(gtx layout.Context, th *theme.Theme, x func(int) float32, plot image.Rectangle, width int) {
	tick := gtx.Dp(tokens.SizeChartTick)
	for _, t := range c.Ticks {
		at := int(x(t.At))
		fill(gtx, image.Rect(at, plot.Max.Y, at+1, plot.Max.Y+tick), th.R.Vein)
		label, dims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			return line(gtx, th, th.T.MonoSm, th.R.Fg3, t.Label)
		})
		place(gtx, image.Pt(max(0, min(width-dims.Size.X, at-dims.Size.X/2)), plot.Max.Y+tick), label)
	}
}

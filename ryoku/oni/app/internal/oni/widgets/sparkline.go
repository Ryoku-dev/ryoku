package widgets

import (
	"image"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
)

// Sparkline is a trend with no axis: a line and a mark on its newest value.
type Sparkline struct {
	Values []float64
	// Height is the line's box; zero means 28.
	Height unit.Dp
	// Live marks the newest value in the accent: use it only for a figure
	// that is being counted now.
	Live bool
}

// Layout draws the line across the width it is given.
func (s Sparkline) Layout(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	height := gtx.Dp(s.Height)
	if s.Height == 0 {
		height = gtx.Dp(28)
	}
	size := image.Pt(gtx.Constraints.Max.X, height)
	mark := gtx.Dp(2)
	if len(s.Values) < 2 {
		fill(gtx, image.Rect(0, height-1, size.X, height), th.R.Line())
		return layout.Dimensions{Size: size}
	}
	low, high := s.Values[0], s.Values[0]
	for _, v := range s.Values {
		low, high = min(low, v), max(high, v)
	}
	if high == low {
		high = low + 1
	}
	room := float32(height - 2*mark - 1)
	point := func(i int) f32.Point {
		x := float32(i) * float32(size.X-2*mark-1) / float32(len(s.Values)-1)
		return f32.Pt(float32(mark)+x, float32(mark)+room*float32(1-(s.Values[i]-low)/(high-low)))
	}
	var path clip.Path
	path.Begin(gtx.Ops)
	path.MoveTo(point(0))
	for i := 1; i < len(s.Values); i++ {
		path.LineTo(point(i))
	}
	paint.FillShape(gtx.Ops, th.R.Fg2, clip.Stroke{Path: path.End(), Width: float32(gtx.Dp(tokens.SizeChartLine))}.Op())
	last := point(len(s.Values) - 1)
	ink := th.R.Fg
	if s.Live {
		ink = th.R.Sel
	}
	fill(gtx, image.Rect(int(last.X)-mark, int(last.Y)-mark, int(last.X)+mark+1, int(last.Y)+mark+1), ink)
	return layout.Dimensions{Size: size}
}

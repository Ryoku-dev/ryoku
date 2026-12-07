// Package widgets holds what several Oni pages need beyond the Lithic kit.
// Everything here is drawn through the kit and the theme's roles, so it
// follows the desktop's style and colours with the rest of the window.
package widgets

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// fill paints a square-cornered rectangle, for hairlines and bars that no
// design rounds.
func fill(gtx layout.Context, bounds image.Rectangle, ink color.NRGBA) {
	if bounds.Empty() || ink.A == 0 {
		return
	}
	paint.FillShape(gtx.Ops, ink, clip.Rect(bounds).Op())
}

// line lays out one line of text and returns its size.
func line(gtx layout.Context, th *theme.Theme, style theme.TextStyle, ink color.NRGBA, value string) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	return kit.Label{Style: style, Color: ink, MaxLines: 1}.Layout(gtx, th, value)
}

// record lays a widget out without placing it, so it can be measured first.
func record(gtx layout.Context, w layout.Widget) (op.CallOp, layout.Dimensions) {
	macro := op.Record(gtx.Ops)
	gtx.Constraints.Min = image.Point{}
	dims := w(gtx)
	return macro.Stop(), dims
}

// ascent is how far a line's baseline stands below its top: Gio reports the
// baseline as the distance up from the bottom.
func ascent(dims layout.Dimensions) int { return dims.Size.Y - dims.Baseline }

func place(gtx layout.Context, at image.Point, call op.CallOp) {
	offset := op.Offset(at).Push(gtx.Ops)
	call.Add(gtx.Ops)
	offset.Pop()
}

// value is the style values and names are set in: Martian Mono at a size
// that stands beside body text.
func valueStyle(th *theme.Theme, size unit.Sp) theme.TextStyle {
	return theme.TextStyle{Face: th.T.Mono.Face, Size: size, Line: size + 6}
}

// Compact writes a count the way a meter does: 950, 1.2k, 48k, 3.4M.
func Compact(v float64) string {
	abs := math.Abs(v)
	switch {
	case abs >= 1e9:
		return trim(v/1e9) + "B"
	case abs >= 1e6:
		return trim(v/1e6) + "M"
	case abs >= 1e3:
		return trim(v/1e3) + "k"
	}
	return fmt.Sprintf("%.0f", v)
}

func trim(v float64) string {
	if math.Abs(v) >= 100 {
		return fmt.Sprintf("%.0f", v)
	}
	text := fmt.Sprintf("%.1f", v)
	if len(text) > 2 && text[len(text)-2:] == ".0" {
		return text[:len(text)-2]
	}
	return text
}

// ceiling rounds a peak up to 1, 2 or 5 times a power of ten, so an axis
// ends on a number worth reading.
func ceiling(v float64) float64 {
	if v <= 0 {
		return 1
	}
	power := math.Pow(10, math.Floor(math.Log10(v)))
	for _, step := range []float64{1, 2, 5, 10} {
		if v <= step*power {
			return step * power
		}
	}
	return 10 * power
}

package overview

import (
	"image"
	"image/color"
	"strconv"
	"strings"
	"sync"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/design"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
)

// fill paints a square-cornered rectangle: a rule, a column, a bar. No
// design rounds these.
func fill(gtx layout.Context, bounds image.Rectangle, ink color.NRGBA) {
	if bounds.Empty() || ink.A == 0 {
		return
	}
	paint.FillShape(gtx.Ops, ink, clip.Rect(bounds).Op())
}

// line lays out one line of text at its own width.
func line(gtx layout.Context, th *theme.Theme, style theme.TextStyle, ink color.NRGBA, value string) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	return kit.Label{Style: style, Color: ink, MaxLines: 1}.Layout(gtx, th, value)
}

// caps lays out one line of small spaced capitals, the board's label face.
func caps(gtx layout.Context, th *theme.Theme, ink color.NRGBA, value string) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	return kit.LayoutSpacedCaps(gtx, th, th.T.MonoSm, ink, 1.2, value)
}

// record lays a widget out without placing it, so it can be measured first.
func record(gtx layout.Context, w layout.Widget) (op.CallOp, layout.Dimensions) {
	macro := op.Record(gtx.Ops)
	gtx.Constraints.Min = image.Point{}
	dims := w(gtx)
	return macro.Stop(), dims
}

func place(gtx layout.Context, at image.Point, call op.CallOp) {
	offset := op.Offset(at).Push(gtx.Ops)
	call.Add(gtx.Ops)
	offset.Pop()
}

// put measures a widget and places it in one step, returning its size.
func put(gtx layout.Context, at image.Point, w layout.Widget) layout.Dimensions {
	call, dims := record(gtx, w)
	place(gtx, at, call)
	return dims
}

// mono is the value face at a size the type scale does not carry.
func mono(th *theme.Theme, size unit.Sp) theme.TextStyle {
	return theme.TextStyle{Face: th.T.Mono.Face, Size: size, Line: size + 6}
}

// glyph draws a symbol in a square of side pixels.
func glyph(gtx layout.Context, symbol *widget.Icon, side int, ink color.NRGBA) layout.Dimensions {
	gtx.Constraints = layout.Exact(image.Pt(side, side))
	return symbol.Layout(gtx, ink)
}

// inks is the board's data ramp: the style's accent in falling strengths,
// so what is measured follows Ryoku colours and wallpaper colours with the
// rest of the desktop and never stands grey on grey.
type inks struct {
	// input is the accent itself; output and cached are its neighbours in
	// the stack, taken apart from it in lightness (see parted).
	input, output, cached color.NRGBA
	// rim is the line that closes what is drawn low or hatched, and hatch
	// the ink of the hatched estimate on top.
	rim, hatch color.NRGBA
}

// accent is the hue the board's figures are drawn in: the palette's primary.
// The round designs select in it. Lithic keeps it in its signal role, and
// the ink of that role is the one made to stand on a plane in light and
// dark. Lithic's selection is the same orange in Ryoku colours, but under
// wallpaper colours a tone with almost no chroma, which would set the
// figures grey on grey.
func accent(th *theme.Theme) color.NRGBA {
	if th.Design == design.Lithic {
		return th.R.GoldInk
	}
	return th.R.Sel
}

// rampKey is what a ramp is made from, so one is made once per look.
type rampKey struct{ hue, plane, ink color.NRGBA }

var (
	rampMu    sync.Mutex
	rampCache = map[rampKey]inks{}
)

func ramp(th *theme.Theme, plane color.NRGBA) inks {
	key := rampKey{hue: accent(th), plane: plane, ink: th.R.Fg}
	rampMu.Lock()
	defer rampMu.Unlock()
	if in, ok := rampCache[key]; ok {
		return in
	}
	output, cached := parted(key.hue, plane, key.ink)
	in := inks{
		input:  key.hue,
		output: output,
		cached: cached,
		rim:    palette.Mix(plane, key.hue, .72),
		hatch:  palette.Mix(plane, key.hue, .92),
	}
	rampCache[key] = in
	return in
}

// The least contrast the stack's neighbours keep: input against output,
// output against cached read, cached read against the plane under it, and
// input against cached read.
const (
	partOutput  = 1.7
	partCached  = 1.7
	partPlane   = 1.6
	partDistant = 1.3
)

// parted picks the tones of the output and the cached read. The accent
// drawn toward the text ink, and toward the plane, give the output; the
// plane and the accent give the cached read. The first pair that keeps every
// neighbour clearly apart in lightness wins, so a look whose accent is
// already pale (a light blue under wallpaper colours in dark) gets an output
// that is darker than the input and not another light blue.
func parted(hue, plane, ink color.NRGBA) (output, cached color.NRGBA) {
	score := func(o, c color.NRGBA) float64 {
		return min(
			palette.ContrastRatio(hue, o)/partOutput,
			palette.ContrastRatio(o, c)/partCached,
			palette.ContrastRatio(c, plane)/partPlane,
			palette.ContrastRatio(hue, c)/partDistant,
			1,
		)
	}
	outputs := []color.NRGBA{palette.Mix(hue, ink, .55)}
	for step := float32(.2); step <= 1.001; step += .1 {
		outputs = append(outputs, palette.Mix(hue, ink, step))
	}
	for step := float32(.2); step <= .901; step += .1 {
		outputs = append(outputs, palette.Mix(hue, plane, step))
	}
	caches := []color.NRGBA{palette.Mix(plane, hue, .45)}
	for step := float32(.2); step <= .801; step += .05 {
		caches = append(caches, palette.Mix(plane, hue, step))
	}
	output, cached = outputs[0], caches[0]
	best := score(output, cached)
	for _, o := range outputs {
		for _, c := range caches {
			if got := score(o, c); got > best+1e-9 {
				best, output, cached = got, o, c
			}
		}
	}
	return output, cached
}

// grouped writes an exact count with its thousands set apart: 412,208.
func grouped(n int64) string {
	digits := strconv.FormatInt(n, 10)
	sign := ""
	if n < 0 {
		sign, digits = "-", digits[1:]
	}
	var out strings.Builder
	out.WriteString(sign)
	lead := len(digits) % 3
	if lead > 0 {
		out.WriteString(digits[:lead])
	}
	for at := lead; at < len(digits); at += 3 {
		if at > 0 {
			out.WriteByte(',')
		}
		out.WriteString(digits[at : at+3])
	}
	return out.String()
}

// head is a section's head as every page of the app sets one: the kit's
// ruled title, with the section's place among those the board shows.
func head(gtx layout.Context, th *theme.Theme, title string, n, of int) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	dims := kit.SectionStyle{Title: title, Ruled: true, Mark: kit.Ordinal(n, of)}.Layout(gtx, th, nil)
	// the kit adds the air a section keeps round its body; the board spaces its own parts
	dims.Size.Y -= gtx.Dp(tokens.SizeSlabTitleGap) + gtx.Dp(tokens.SizeSlabBelow)
	return dims
}

// after sets a section's way onward under its body, at the left edge the
// text above it stands on, and returns the height it took.
func after(gtx layout.Context, th *theme.Theme, y int, link *kit.Plaque) int {
	call, dims := record(gtx, func(gtx layout.Context) layout.Dimensions { return link.Layout(gtx, th) })
	place(gtx, image.Pt(-flush(gtx, link.Kind), y), call)
	return dims.Size.Y
}

// flush is how far a small plaque is drawn left of the edge it belongs to.
// A quiet one has no plate at rest, so its arrow, not its edge, stands on the
// text's edge; one with a plate stands on it.
func flush(gtx layout.Context, kind kit.PlaqueKind) int {
	if kind == kit.PlaqueQuiet {
		return gtx.Dp(tokens.SizePlaqueInsetSmall)
	}
	return 0
}

// ascent is how far under its top a line of text has its baseline, so two
// faces can be stood on one line.
func ascent(dims layout.Dimensions) int { return dims.Size.Y - dims.Baseline }

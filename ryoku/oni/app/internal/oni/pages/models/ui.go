package models

import (
	"errors"
	"image"
	"image/color"
	"io"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/clipboard"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"

	"ryoku/oni/wire"
)

// mono is Martian Mono at a size that stands beside body text: names,
// addresses and figures are set in it.
func mono(th *theme.Theme, size unit.Sp) theme.TextStyle {
	return theme.TextStyle{Face: th.T.Mono.Face, Size: size, Line: size + 6}
}

// line sets one line, cut with an ellipsis at the width it is given.
func line(gtx layout.Context, th *theme.Theme, style theme.TextStyle, ink color.NRGBA, value string) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	return kit.Label{Style: style, Color: ink, MaxLines: 1}.Layout(gtx, th, value)
}

// wrap sets text on as many lines as it needs; a sentence is never cut.
func wrap(gtx layout.Context, th *theme.Theme, style theme.TextStyle, ink color.NRGBA, value string) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	return kit.Label{Style: style, Color: ink}.Layout(gtx, th, value)
}

// caps sets a label in small spaced capitals, as the window's header does.
func caps(gtx layout.Context, th *theme.Theme, ink color.NRGBA, value string) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	dims := kit.LayoutSpacedCaps(gtx, th, th.T.MonoSm, ink, 1.2, value)
	// the capitals are drawn glyph by glyph, so the words are said here
	area := clip.Rect(image.Rectangle{Max: dims.Size}).Push(gtx.Ops)
	semantic.LabelOp(value).Add(gtx.Ops)
	area.Pop()
	return dims
}

func rec(gtx layout.Context, w layout.Widget) (op.CallOp, layout.Dimensions) {
	macro := op.Record(gtx.Ops)
	dims := w(gtx)
	return macro.Stop(), dims
}

func at(gtx layout.Context, point image.Point, call op.CallOp) {
	offset := op.Offset(point).Push(gtx.Ops)
	call.Add(gtx.Ops)
	offset.Pop()
}

// sized lays a widget out at a point in an exact box.
func sized(gtx layout.Context, bounds image.Rectangle, w layout.Widget) layout.Dimensions {
	gtx.Constraints = layout.Exact(image.Pt(max(0, bounds.Dx()), max(0, bounds.Dy())))
	offset := op.Offset(bounds.Min).Push(gtx.Ops)
	dims := w(gtx)
	offset.Pop()
	return dims
}

// hair draws a hairline in the wash the Hub rules its sheets with.
func hair(gtx layout.Context, th *theme.Theme, bounds image.Rectangle) {
	if bounds.Empty() {
		return
	}
	paint.FillShape(gtx.Ops, th.R.Line(), clip.Rect(bounds).Op())
}

// px is one device pixel or one dp, whichever is more.
func px(gtx layout.Context) int { return max(1, gtx.Dp(1)) }

// cardSurface paints the design's card. Where a design draws its card by
// tone alone and that tone sits too close to the pane to be seen, as tonal
// cards do on a muted wallpaper palette, a hairline keeps its edge.
func cardSurface(gtx layout.Context, th *theme.Theme, bounds image.Rectangle) {
	cut := gtx.Dp(th.Cut.Mid)
	kit.SlabSurface(gtx, th, bounds, cut, th.R.Slab)
	planes := th.Planes()
	if planes.CardStroke.A == 0 && palette.ContrastRatio(planes.Card, planes.Pane) < 1.2 {
		kit.Stroke(gtx, th, bounds, cut, px(gtx), th.R.Guide())
	}
}

// card lays body out on the design's card with the kit's inset.
func card(gtx layout.Context, th *theme.Theme, body layout.Widget) layout.Dimensions {
	gtx.Constraints.Min.Y = 0
	call, dims := rec(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(tokens.SizeSlabInset).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			// a card is as wide as its column, whatever it holds
			dims := body(gtx)
			dims.Size.X = gtx.Constraints.Max.X
			return dims
		})
	})
	cardSurface(gtx, th, image.Rectangle{Max: dims.Size})
	call.Add(gtx.Ops)
	return dims
}

// column stacks parts with a gap between them at the full width.
func column(gtx layout.Context, gap unit.Dp, parts ...layout.Widget) layout.Dimensions {
	gtx.Constraints.Min.Y = 0
	width := gtx.Constraints.Max.X
	y := 0
	for _, part := range parts {
		if part == nil {
			continue
		}
		child := gtx
		child.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, max(0, gtx.Constraints.Max.Y-y))}
		call, dims := rec(child, part)
		if dims.Size.Y == 0 {
			continue
		}
		if y > 0 {
			y += gtx.Dp(gap)
		}
		at(gtx, image.Pt(0, y), call)
		y += dims.Size.Y
	}
	return layout.Dimensions{Size: image.Pt(width, y)}
}

// spread sets a widget at each end of one line, centred on its height; the
// leading one takes what the trailing one leaves.
func spread(gtx layout.Context, th *theme.Theme, lead, trail layout.Widget) layout.Dimensions {
	width := gtx.Constraints.Max.X
	free := gtx
	free.Constraints.Min = image.Point{}
	trailCall, trailDims := rec(free, trail)
	leadGtx := free
	leadGtx.Constraints.Max.X = max(0, width-trailDims.Size.X-gtx.Dp(th.Sp.S3))
	leadCall, leadDims := rec(leadGtx, lead)
	height := max(leadDims.Size.Y, trailDims.Size.Y)
	at(gtx, image.Pt(0, (height-leadDims.Size.Y)/2), leadCall)
	at(gtx, image.Pt(width-trailDims.Size.X, (height-trailDims.Size.Y)/2), trailCall)
	return layout.Dimensions{Size: image.Pt(width, height)}
}

// sectionHead is a named part of a page over its body: the kit's own
// section head, with its rule and its place among the parts, so the parts
// of every page read alike. The kit's space after a section is left to
// whoever stacks the parts.
func sectionHead(gtx layout.Context, th *theme.Theme, title string, place, of int, body layout.Widget) layout.Dimensions {
	head := kit.SectionStyle{Title: title, Ruled: true}
	if of > 1 {
		head.Mark = kit.Ordinal(place, of)
	}
	gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
	dims := head.Layout(gtx, th, body)
	dims.Size.Y = max(0, dims.Size.Y-gtx.Dp(tokens.SizeSlabBelow))
	return dims
}

// section is a headed part of a work pane on a card.
func section(th *theme.Theme, title string, place, of int, body layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return sectionHead(gtx, th, title, place, of, func(gtx layout.Context) layout.Dimensions { return card(gtx, th, body) })
	}
}

// problem is a failure said next to the control it belongs to.
func problem(gtx layout.Context, th *theme.Theme, text string) layout.Dimensions {
	if text == "" {
		return layout.Dimensions{}
	}
	return wrap(gtx, th, th.T.Detail, th.R.Jasper, text)
}

// sentence is what to tell the reader about a failed call.
func sentence(err error) string {
	if err == nil {
		return ""
	}
	var said *wire.Error
	if errors.As(err, &said) && said.Message != "" {
		return said.Message
	}
	return i18n.T("Oni did not answer. Try again in a moment.")
}

// meter is a quiet measure of how much of something is used: a field track
// and a bar in the second ink, whatever the share, so a full allowance is
// read and not shouted. It grows to its share the first time it is shown.
type meter struct {
	grown anim.Tween
	shown bool
}

func (m *meter) Layout(gtx layout.Context, th *theme.Theme, share float64) layout.Dimensions {
	m.grown.Duration, m.grown.Ease = th.Motion.CountUp, anim.EaseChisel
	if !m.shown {
		m.grown.Set(gtx, 0)
		m.shown = true
	}
	m.grown.Set(gtx, float32(min(max(share, 0), 1)))
	height := gtx.Dp(tokens.SizeBladeTrack)
	size := image.Pt(gtx.Constraints.Max.X, height)
	track := image.Rectangle{Max: size}
	kit.Fill(gtx, th, track, 1, th.R.Field)
	kit.Stroke(gtx, th, track, 1, px(gtx), th.R.Line())
	if filled := int(float32(size.X)*m.grown.Value(gtx) + .5); filled > 0 {
		area := clip.Outline{Path: kit.Shape(gtx, th, track, 1, 1, 1, 1)}.Op().Push(gtx.Ops)
		kit.FillBlade(gtx, th, image.Rect(0, 0, filled, height), th.R.Fg2)
		area.Pop()
	}
	return layout.Dimensions{Size: size}
}

// meters keeps one meter per thing measured, so each grows once.
type meters map[string]*meter

func (m meters) at(key string) *meter {
	if m[key] == nil {
		m[key] = &meter{}
	}
	return m[key]
}

// arrival plays a row's entrance once: it fades in while it settles from a
// little to the side, as the Hub's tree leaves do. Nothing lays out again.
type arrival struct {
	move    anim.Tween
	playing bool
}

func (a *arrival) start(gtx layout.Context, th *theme.Theme) {
	a.move = anim.Tween{Duration: th.Motion.Move, Ease: anim.EaseOutCubic}
	a.move.Set(gtx, 0)
	a.move.Set(gtx, 1)
	a.playing = true
}

// push fades and shifts what is drawn until the returned func is called.
func (a *arrival) push(gtx layout.Context) func() {
	if !a.playing {
		return func() {}
	}
	progress := a.move.Value(gtx)
	if progress >= 1 {
		a.playing = false
		return func() {}
	}
	fade := paint.PushOpacity(gtx.Ops, progress)
	shift := op.Offset(image.Pt(int(float32(gtx.Dp(8))*(1-progress)), 0)).Push(gtx.Ops)
	return func() {
		shift.Pop()
		fade.Pop()
	}
}

// layoutAgain asks for one more frame, for an overlay opened after the
// frame's events were read.
var layoutAgain = op.InvalidateCmd{}

// copyText puts text on the clipboard.
func copyText(gtx layout.Context, text string) {
	gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(text))})
}

// named gives an area a name and a description a screen reader says.
func named(gtx layout.Context, bounds image.Rectangle, label, description string) {
	area := clip.Rect(bounds).Push(gtx.Ops)
	semantic.LabelOp(label).Add(gtx.Ops)
	if description != "" {
		semantic.DescriptionOp(description).Add(gtx.Ops)
	}
	area.Pop()
}

// selectionWash is the wash under a chosen row.
func selectionWash(th *theme.Theme) color.NRGBA { return th.R.Select() }

// rowInks are the inks of a list row's name and of its secondary text. On the
// chosen row both are the on-selection ink: the second ink is a tone short of
// the wash on some palettes, and grey on a grey wash cannot be read.
func rowInks(th *theme.Theme, chosen bool) (title, quiet color.NRGBA) {
	if !chosen {
		return th.R.Fg, th.R.Fg2
	}
	ink := th.R.OnContainer
	if ink.A == 0 {
		ink = th.R.Fg
	}
	return ink, ink
}

// rowCut is the corner a flat row wears: square in Lithic, the design's
// row corner elsewhere.
func rowCut(gtx layout.Context, th *theme.Theme) int {
	if th.Design.Profile().Round {
		return gtx.Dp(th.Cut.Small)
	}
	return 0
}

// clock writes a time on the wire as the reader's clock shows it.
func clock(at int64, now time.Time) string {
	t := time.UnixMilli(at).In(now.Location())
	switch {
	case sameDay(t, now):
		return t.Format("15:04")
	case t.Year() == now.Year():
		return t.Format("2 Jan 15:04")
	}
	return t.Format("2 Jan 2006")
}

func sameDay(a, b time.Time) bool {
	return a.Year() == b.Year() && a.YearDay() == b.YearDay()
}

// count writes a whole number with its thousands set apart.
func count(n int64) string {
	text := strconv.FormatInt(n, 10)
	if n < 0 || len(text) <= 3 {
		return text
	}
	var out []byte
	for i := range len(text) {
		if i > 0 && (len(text)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, text[i])
	}
	return string(out)
}

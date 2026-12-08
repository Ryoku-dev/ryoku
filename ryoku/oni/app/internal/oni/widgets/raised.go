package widgets

import (
	"hash/fnv"
	"image"
	"image/color"
	"strings"
	"unicode"
	"unicode/utf8"

	"gioui.org/layout"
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

// RaisedTone is the plane a raised card lies on: a step lighter than the
// page in the dark, so a card reads as a card on a black page, and the
// design's own card where that already stands apart.
func RaisedTone(th *theme.Theme) color.NRGBA {
	planes := th.Planes()
	switch {
	case th.Design == design.Lithic:
		// Lithic's card is its paper, drawn by the hairline alone; raised, it is the first stone
		return th.R.Stone3
	case palette.ContrastRatio(planes.Card, planes.Pane) < 1.08:
		return th.R.Stone4
	}
	return planes.Card
}

// Raised paints a card that stands off the page in the theme's design:
// Lithic a stone plane cut at its corners with its vein; Material a tonal
// plane with a soft drop under it; Adwaita a lighter card with a hairline
// shadow; Fluent a layered card with its thin outline. A drop is drawn only
// in light mode, where a shadow reads; in the dark the plane's tone is the
// depth. Nothing marks one edge: no accent bar, no top highlight.
func Raised(gtx layout.Context, th *theme.Theme, bounds image.Rectangle) {
	RaisedCut(gtx, th, bounds, gtx.Dp(th.Cut.Mid))
}

// RaisedCut is Raised with a cut of its own.
func RaisedCut(gtx layout.Context, th *theme.Theme, bounds image.Rectangle, cut int) {
	if bounds.Empty() {
		return
	}
	hair := max(1, gtx.Dp(unit.Dp(tokens.SizeHairline)))
	if !th.R.Dark && th.Design != design.Lithic {
		drop(gtx, th, bounds, cut)
	}
	kit.Fill(gtx, th, bounds, cut, RaisedTone(th))
	switch th.Design {
	case design.Lithic:
		kit.Stroke(gtx, th, bounds, cut, hair, th.R.Vein)
	case design.Fluent:
		kit.Stroke(gtx, th, bounds, cut, hair, palette.WithAlpha(th.R.Vein, .7))
	case design.Adwaita:
		if th.R.Dark {
			kit.Stroke(gtx, th, bounds, cut, hair, th.R.Line())
		}
	}
}

// drop is a soft shadow under a card: three widening veils of the ground's
// opposite, set a little below it.
func drop(gtx layout.Context, th *theme.Theme, bounds image.Rectangle, cut int) {
	shade := color.NRGBA{A: 255}
	steps := []struct {
		grow, down int
		alpha      float32
	}{{1, 1, .06}, {2, 2, .04}, {4, 3, .025}}
	if th.Design == design.Adwaita {
		steps = steps[:2]
	}
	for _, step := range steps {
		grown := bounds.Inset(-gtx.Dp(unit.Dp(step.grow))).Add(image.Pt(0, gtx.Dp(unit.Dp(step.down))))
		kit.Fill(gtx, th, grown, cut+gtx.Dp(unit.Dp(step.grow)), palette.WithAlpha(shade, step.alpha))
	}
}

// Well is a recess inside a raised card, for a figure or a field that
// should read as set into the card rather than on it.
func Well(gtx layout.Context, th *theme.Theme, bounds image.Rectangle) {
	kit.Fill(gtx, th, bounds, gtx.Dp(th.Cut.Small), th.R.Field)
}

// RaisedCard lays body out on a raised card with the kit's slab inset, as
// wide as it is allowed.
func RaisedCard(gtx layout.Context, th *theme.Theme, body layout.Widget) layout.Dimensions {
	return RaisedInset(gtx, th, tokens.SizeSlabInset, body)
}

// RaisedInset is RaisedCard with an inset of its own.
func RaisedInset(gtx layout.Context, th *theme.Theme, inset unit.Dp, body layout.Widget) layout.Dimensions {
	gtx.Constraints.Min.Y = 0
	call, dims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(inset).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			dims := body(gtx)
			dims.Size.X = gtx.Constraints.Max.X
			return dims
		})
	})
	dims.Size.X = gtx.Constraints.Max.X
	Raised(gtx, th, image.Rectangle{Max: dims.Size})
	call.Add(gtx.Ops)
	return dims
}

// markTones are the minerals a mark's plate is dyed in; jasper is left out,
// as it says something failed.
var markTones = []palette.Tone{palette.Becoming, palette.Alive, palette.Attention}

// Mark is a thing's sign on a small plate: an icon, or the initials of its
// name, on a mineral field picked from the name so the same name always
// wears the same colour. Selection's tone dyes a mark that stands for Oni's
// own or the reader's choice.
type Mark struct {
	Name string
	// Icon, when set, is drawn in place of the initials.
	Icon *widget.Icon
	// Accent dyes the plate in the selection's tone instead of the name's.
	Accent bool
}

// Layout draws the mark size dp square.
func (m Mark) Layout(gtx layout.Context, th *theme.Theme, size unit.Dp) layout.Dimensions {
	side := gtx.Dp(size)
	bounds := image.Rectangle{Max: image.Pt(side, side)}
	plate, ink := m.inks(th)
	cut := max(gtx.Dp(th.Cut.Small), side/5)
	kit.Fill(gtx, th, bounds, cut, plate)
	if m.Icon != nil {
		glyph := side * 11 / 20
		call, _ := record(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(glyph, glyph))
			return m.Icon.Layout(gtx, ink)
		})
		place(gtx, image.Pt((side-glyph)/2, (side-glyph)/2), call)
		return layout.Dimensions{Size: bounds.Max}
	}
	letters := Initials(m.Name)
	style := theme.TextStyle{Face: th.T.Label.Face, Size: unit.Sp(float32(size) * .4), Line: unit.Sp(float32(size) * .5)}
	call, dims := record(gtx, func(gtx layout.Context) layout.Dimensions { return line(gtx, th, style, ink, letters) })
	place(gtx, image.Pt((side-dims.Size.X)/2, (side-dims.Size.Y)/2), call)
	return layout.Dimensions{Size: bounds.Max}
}

func (m Mark) inks(th *theme.Theme) (plate, ink color.NRGBA) {
	if m.Accent {
		return th.R.Container, th.R.Sel
	}
	hash := fnv.New32a()
	hash.Write([]byte(strings.ToLower(m.Name)))
	tone := markTones[hash.Sum32()%uint32(len(markTones))]
	return th.R.MineralField(tone), th.R.Stone(tone)
}

// Initials are the letters a mark shows for a name: the first letter of
// its first two words, or one letter for a single word, leaving out what
// stands in brackets and the words of an address.
func Initials(name string) string {
	if at := strings.IndexByte(name, '('); at > 0 {
		name = name[:at]
	}
	var letters []rune
	for _, word := range strings.Fields(name) {
		if word == "at" || strings.ContainsAny(word, ":/") {
			break
		}
		first, _ := utf8.DecodeRuneInString(word)
		if !unicode.IsLetter(first) && !unicode.IsDigit(first) {
			continue
		}
		letters = append(letters, unicode.ToUpper(first))
		if len(letters) == 2 {
			break
		}
	}
	if len(letters) == 0 {
		return "·"
	}
	return string(letters)
}

// Status is a state said with a dot in its tone before the word: Alive a
// green dot, Attention amber, Failed jasper, Idle the quiet vein.
type Status struct {
	Text string
	Tone palette.Tone
	// Ink is the word's ink; zero is the second ink, or the tone's own for
	// Attention and Failed, which ask to be read.
	Ink color.NRGBA
}

// Layout draws the dot and the word on one line.
func (s Status) Layout(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	ink := s.Ink
	if ink.A == 0 {
		ink = th.R.Fg2
		if s.Tone == palette.Attention || s.Tone == palette.Failed {
			ink = th.R.Stone(s.Tone)
		}
	}
	call, dims := record(gtx, func(gtx layout.Context) layout.Dimensions { return line(gtx, th, th.T.Caption, ink, s.Text) })
	dot := gtx.Dp(7)
	gap := gtx.Dp(7)
	top := (dims.Size.Y - dot) / 2
	tone := th.R.Stone(s.Tone)
	if s.Tone == palette.Idle {
		tone = th.R.Fg3
	}
	paint.FillShape(gtx.Ops, tone, clip.Ellipse(image.Rect(0, top, dot, top+dot)).Op(gtx.Ops))
	place(gtx, image.Pt(dot+gap, 0), call)
	return layout.Dimensions{Size: image.Pt(dot+gap+dims.Size.X, dims.Size.Y), Baseline: dims.Baseline}
}

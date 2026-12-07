package overview

import (
	"time"

	"image"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
)

var iconGo = kit.Icon(symbols.ArrowForward)

// spec is one pair of a plaque's strip: a label in small capitals and its
// value, as the Hub sets a page's spec strip.
type spec struct{ label, value string }

// standing is how one part of Oni stands, in the words its plaque prints.
type standing struct {
	name string
	icon *widget.Icon
	// word is the state itself: On, Idle, Locked.
	word string
	// fact is the one thing to know beside the state, and name the part of
	// it that is a name or an address.
	fact, value string
	// brief is the fact in a few words, for a plaque too narrow for the sentence.
	brief string
	specs []spec
	// action is the next step the plaque offers under its sentence, in place
	// of the strip: it leads to the same page as a press on the plaque.
	action string
	// caution inks the fact as something to look at.
	caution bool
	tone    palette.Tone
	// dormant marks the plaque quietly: the part is off, sealed or not there yet.
	dormant bool
	// says is the whole state as one sentence, for a screen reader.
	says string
	// page is where a press goes.
	page string
}

// tile is one state plaque: a button to the page that owns the state.
// When the state's word changes it rolls over once and the plaque is lit
// while it does; at rest it is still.
type tile struct {
	click kit.Click
	// act is the next step the plaque offers, when it offers one.
	act kit.Plaque

	word   string
	before string
	seen   bool
	roll   anim.Tween
	hover  anim.Tween
	press  anim.Tween
	focus  anim.Tween
}

// clicked reports a press on the plaque or on its next step: both lead to the
// page that owns the state.
func (t *tile) clicked(gtx layout.Context) bool {
	pressed := t.click.Clicked(gtx)
	stepped := t.act.Clicked(gtx)
	return pressed || stepped
}

// tileHeight is the plaque's height in dp, with and without its spec strip.
const (
	tileHeight        = 108
	tileHeightCompact = 96
)

// tileStep is how much taller the row of plaques stands while one of them
// offers a next step, in dp: the step's plaque takes the strip's place and
// a plaque without a strip makes room for it.
const (
	tileStep        = 24
	tileStepCompact = 38
)

func (t *tile) layout(gtx layout.Context, th *theme.Theme, st standing, compact, stepped bool) layout.Dimensions {
	height := gtx.Dp(tileHeight)
	if compact {
		height = gtx.Dp(tileHeightCompact)
	}
	if stepped {
		height += gtx.Dp(tileStep)
		if compact {
			height += gtx.Dp(tileStepCompact - tileStep)
		}
	}
	size := image.Pt(gtx.Constraints.Max.X, height)
	source := gtx
	gtx.Constraints = layout.Exact(size)

	t.roll.Duration, t.roll.Ease = th.Motion.Move, anim.EaseChisel
	if !t.seen {
		t.seen, t.word, t.before = true, st.word, st.word
		t.roll.Set(gtx, 1)
	}
	if st.word != t.word {
		t.before, t.word = t.word, st.word
		t.roll = anim.Tween{Duration: th.Motion.Move, Ease: anim.EaseChisel}
		t.roll.Set(gtx, 0)
		t.roll.Set(gtx, 1)
	}
	rolled := t.roll.Value(gtx)

	dims := t.click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(st.name).Add(gtx.Ops)
		semantic.DescriptionOp(st.says).Add(gtx.Ops)

		hover := transition(gtx, &t.hover, t.click.Hovered(), th.Motion.HoverIn, th.Motion.HoverOut)
		pressed := transition(gtx, &t.press, t.click.Pressed(), th.Motion.Press, th.Motion.Press)
		bounds := image.Rectangle{Max: size}
		cut := gtx.Dp(th.Cut.Mid) + int(float32(gtx.Dp(tokens.SizeControlPressCutGrow))*pressed+.5)
		sink := int(float32(gtx.Dp(tokens.SizeControlPressSink))*pressed + .5)

		surface := th.R.Slab
		if th.Planes().CardStroke.A == 0 {
			// a design that draws no line round its cards sets them one faint tone off the pane; a card that is a button takes the tone its filled controls stand on, so it reads as one
			surface = th.R.Stone4
		}
		kit.SlabSurface(gtx, th, bounds, cut, surface)
		if hover > 0 {
			kit.Fill(gtx, th, bounds, cut, palette.WithAlpha(th.R.Hover(), hover))
		}
		// lit while the word turns over: the change is the news
		if lit := 1 - rolled; lit > 0 {
			kit.Fill(gtx, th, bounds, cut, palette.WithAlpha(th.R.Select(), lit))
		}
		switch {
		case st.tone == palette.Alive:
			// what is up is marked in the accent, as the figures are; amber and red stay for what wants a look
			kit.ToneMarkInk(gtx, th, bounds, accent(th))
		case st.dormant && st.tone == palette.Idle:
			// off, sealed or not there yet: the kit's mark in the quiet ink, drawn as each design draws its marks
			kit.ToneMarkInk(gtx, th, bounds, th.R.Fg2)
		default:
			kit.ToneMark(gtx, th, bounds, st.tone)
		}

		content := op.Offset(image.Pt(0, sink)).Push(gtx.Ops)
		t.content(gtx, th, st, size, rolled, hover, compact)
		content.Pop()
		return layout.Dimensions{Size: size}
	})
	focus := transition(source, &t.focus, source.Focused(&t.click.Clickable), th.Motion.FocusIn, th.Motion.FocusOut)
	kit.FocusRingAlpha(gtx, th, image.Rectangle{Max: size}, gtx.Dp(th.Cut.Mid), focus)
	return dims
}

func (t *tile) content(gtx layout.Context, th *theme.Theme, st standing, size image.Point, rolled, hover float32, compact bool) {
	pad := gtx.Dp(th.Sp.S3) + gtx.Dp(3)
	side := gtx.Dp(16)
	y := gtx.Dp(th.Sp.S3)

	x := pad
	if st.icon != nil {
		put(gtx, image.Pt(x, y), func(gtx layout.Context) layout.Dimensions { return glyph(gtx, st.icon, side, th.R.Fg2) })
		x += side + gtx.Dp(th.Sp.S2)
	}
	label, labelDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return caps(gtx, th, th.R.Fg2, st.name) })
	place(gtx, image.Pt(x, y+(side-labelDims.Size.Y)/2), label)
	// the arrow says the plaque goes somewhere, and leans that way under the pointer
	arrow := palette.Mix(th.R.Fg3, th.R.Fg, hover)
	put(gtx, image.Pt(size.X-pad-side+int(float32(gtx.Dp(3))*hover+.5), y), func(gtx layout.Context) layout.Dimensions {
		return glyph(gtx, iconGo, side, arrow)
	})
	y += side + gtx.Dp(th.Sp.S2)

	wordStyle := mono(th, 22)
	wordHeight := gtx.Sp(wordStyle.Line)
	room := max(0, size.X-2*pad)
	// the state's word is in the text ink whatever the state: the mark and the sentence carry the rest
	ink := th.R.Fg
	window := clip.Rect(image.Rect(pad, y, size.X-pad, y+wordHeight)).Push(gtx.Ops)
	word := func(value string, shift int, opacity float32) {
		if opacity <= 0 {
			return
		}
		fade := paint.PushOpacity(gtx.Ops, opacity)
		put(gtx, image.Pt(pad, y+shift), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = room
			return line(gtx, th, wordStyle, ink, value)
		})
		fade.Pop()
	}
	if rolled < 1 {
		word(t.before, -int(float32(wordHeight)*rolled+.5), 1-rolled)
	}
	word(t.word, int(float32(wordHeight)*(1-rolled)+.5), rolled)
	window.Pop()
	y += wordHeight + gtx.Dp(th.Sp.S1)

	factInk := th.R.Fg2
	if st.caution {
		factInk = th.R.Amber
	}
	fact := st.fact
	if compact && st.brief != "" {
		fact = st.brief
	} else if fact != "" && st.brief != "" {
		// the sentence says it all where it fits, and the few words where it would be cut short
		_, whole := record(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = 4 * size.X
			return line(gtx, th, th.T.Detail, factInk, fact)
		})
		if whole.Size.X > room {
			fact = st.brief
		}
	}
	at := pad
	base := gtx.Sp(th.T.Detail.Line)
	if fact != "" {
		dims := put(gtx, image.Pt(at, y), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = room
			return line(gtx, th, th.T.Detail, factInk, fact)
		})
		at += dims.Size.X + gtx.Dp(th.Sp.S2)
		base = ascent(dims)
	}
	if st.value != "" && size.X-pad-at > gtx.Dp(40) {
		valueStyle := mono(th, 11)
		call, valueDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = size.X - pad - at
			return line(gtx, th, valueStyle, th.R.Fg, st.value)
		})
		// the name stands on the sentence's baseline
		place(gtx, image.Pt(at, y+base-ascent(valueDims)), call)
	}
	y += gtx.Sp(th.T.Detail.Line) + gtx.Dp(th.Sp.S2)

	if st.action != "" {
		// the next step stands where the strip would, its plate on the text's left edge
		t.act.Kind, t.act.Small, t.act.Icon, t.act.Label = kit.PlaqueTonal, true, iconGo, st.action
		put(gtx, image.Pt(pad, y), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = room
			return t.act.Layout(gtx, th)
		})
		return
	}
	if compact {
		return
	}
	at = pad
	for _, s := range st.specs {
		name, nameDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return caps(gtx, th, th.R.Fg3, s.label) })
		value, valueDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return line(gtx, th, th.T.MonoSm, th.R.Fg, s.value) })
		if at+nameDims.Size.X+gtx.Dp(6)+valueDims.Size.X > size.X-pad {
			break
		}
		row := max(nameDims.Size.Y, valueDims.Size.Y)
		place(gtx, image.Pt(at, y+(row-nameDims.Size.Y)/2), name)
		at += nameDims.Size.X + gtx.Dp(6)
		place(gtx, image.Pt(at, y+(row-valueDims.Size.Y)/2), value)
		at += valueDims.Size.X + gtx.Dp(th.Sp.S4)
	}
}

// transition eases a plane's answer to the hand: in over one time, out over another.
func transition(gtx layout.Context, tween *anim.Tween, on bool, in, out time.Duration) float32 {
	tween.Ease = anim.EaseChisel
	if on {
		tween.Duration = in
		tween.Set(gtx, 1)
	} else {
		tween.Duration = out
		tween.Set(gtx, 0)
	}
	return tween.Value(gtx)
}

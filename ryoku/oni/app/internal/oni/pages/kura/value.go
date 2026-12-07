package kura

import (
	"image"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"

	"ryoku/oni/wire"
)

// revealFor is how long a revealed value stays on screen.
const revealFor = 20 * time.Second

// reveal is the one value the page may be showing. It is the only place a
// stored value lives in the app, and it is emptied when its time is up,
// when the reader hides it, whenever Kura is no longer open here, and the
// moment the page stops being shown.
type reveal struct {
	item, field string
	// shown is the value on screen; kept is the passphrase, held only
	// while a one-time code is on screen, to ask for the code after it.
	shown, kept string
	// until ends the showing; codeUntil is when a shown one-time code stops
	// being good and the next one is asked for.
	until, codeUntil time.Time
	asking           bool
	// arrived holds an answer until the next frame stamps it with its time.
	arrived  bool
	validFor int
	// open is the hatch drawn back from the value: 0 sealed, 1 shown.
	open anim.Tween
}

// value is what is on screen, or empty.
func (r *reveal) value() string { return r.shown }

// passphrase is what is remembered for the next one-time code, or empty.
func (r *reveal) passphrase() string { return r.kept }

// take accepts what the keeper revealed. The frame that draws it starts
// its clock; the code that follows a code lives out the time the first
// one started.
func (r *reveal) take(item, field string, result wire.KuraItemRevealResult, passphrase string, fresh bool) {
	if field != wire.FieldCode {
		passphrase = ""
	}
	r.item, r.field, r.shown, r.kept = item, field, result.Value, passphrase
	r.arrived, r.validFor, r.asking = true, result.ValidFor, false
	if fresh {
		r.until, r.codeUntil = time.Time{}, time.Time{}
	}
}

// hide forgets the value. The plate it was on stays the reveal's until the
// hatch has closed over it again.
func (r *reveal) hide() {
	r.shown, r.kept = "", ""
	r.arrived, r.asking = false, false
	r.until, r.codeUntil = time.Time{}, time.Time{}
}

// shows reports whether a field of an item is on screen right now.
func (r *reveal) shows(item, field string) bool {
	return r.item == item && r.field == field && r.value() != ""
}

// tick runs the showing's clock: it starts it, ends it, and asks for the
// next one-time code while the passphrase may still be remembered.
func (r *reveal) tick(gtx layout.Context, p *Page) {
	if r.value() == "" {
		return
	}
	now := gtx.Now
	if r.arrived {
		r.arrived = false
		if r.until.IsZero() {
			r.until = now.Add(revealFor)
		}
		if r.field == wire.FieldCode {
			r.codeUntil = now.Add(time.Duration(max(1, r.validFor)) * time.Second)
		}
	}
	if !now.Before(r.until) {
		r.hide()
		return
	}
	if r.field == wire.FieldCode && !now.Before(r.codeUntil) && !r.asking {
		r.asking = true
		item, passphrase := r.item, r.passphrase()
		p.env.Conn.KuraItemReveal(item, wire.FieldCode, passphrase, func(result wire.KuraItemRevealResult, err error) {
			if r.item != item || r.value() == "" {
				return
			}
			if err != nil {
				r.hide()
				return
			}
			r.take(item, wire.FieldCode, result, passphrase, false)
		})
	}
	// four steps a second draw the countdown; nothing asks for more
	gtx.Execute(op.InvalidateCmd{At: now.Add(250 * time.Millisecond)})
}

// plate is a stored value as the page shows it: sealed under a hatch, or
// with the hatch drawn back to a frame around it for its twenty seconds.
type plate struct {
	// Name is what a screen reader calls the plate.
	Name string
	// Sealed says what is under the hatch without saying it: its size.
	Sealed string
	// Large sets a short value, a one-time code, in a bigger face.
	Large bool
}

// secondsLeft counts down to a moment in whole seconds, the last one shown
// as 1 until it is over.
func secondsLeft(now, until time.Time) int {
	if until.IsZero() || !until.After(now) {
		return 0
	}
	return int((until.Sub(now)-1)/time.Second) + 1
}

func (pl plate) Layout(gtx layout.Context, th *theme.Theme, r *reveal, item, field string) layout.Dimensions {
	width := gtx.Constraints.Max.X
	mine := r.item == item && r.field == field
	// read once, so one frame draws one state
	revealed := ""
	if mine {
		revealed = r.value()
	}
	shown := revealed != ""
	r.open.Duration, r.open.Ease = th.Motion.Field, anim.EaseChisel
	drawn := float32(0)
	if mine {
		target := float32(0)
		if shown {
			target = 1
		}
		r.open.Set(gtx, target)
		drawn = r.open.Value(gtx)
	}
	inset := gtx.Dp(tokens.SizeTextFieldInset)
	// the hatch that stays around a revealed value, and the wider strip of it that carries the countdown
	band, foot := gtx.Dp(8), gtx.Dp(26)
	style := mono(th, 12)
	if pl.Large {
		style = mono(th, 20)
	}
	code := shown && field == wire.FieldCode
	fresh, freshDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		if !code {
			return layout.Dimensions{}
		}
		// a one-time code's own life, which is shorter than the showing's
		return pair(th, i18n.T("New code in"), i18n.Tf("%d s", secondsLeft(gtx.Now, r.codeUntil)))(gtx)
	})
	value, valueDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		if !shown {
			return layout.Dimensions{}
		}
		gtx.Constraints.Max.X = max(0, width-2*band-2*inset-freshDims.Size.X-gtx.Dp(th.Sp.S3))
		return kit.Label{Style: style, Color: th.R.Fg, MaxLines: 8}.Layout(gtx, th, revealed)
	})
	sealedHeight := gtx.Dp(48)
	wellHeight := max(gtx.Dp(40), valueDims.Size.Y+2*gtx.Dp(10))
	height := sealedHeight + int(drawn*float32(band+wellHeight+foot-sealedHeight))
	bounds := image.Rectangle{Max: image.Pt(width, height)}
	cut := gtx.Dp(th.Cut.Mid)
	shape := kit.Shape(gtx, th, bounds, cut, cut, cut, cut)
	kit.Fill(gtx, th, bounds, cut, th.R.Field)
	kit.Hatch(gtx.Ops, shape, bounds, gtx.Dp(7), max(1, gtx.Dp(1)), palette.SRGBAlpha(th.R.Fg, th.R.Field, tokens.AlphaHatch))

	if drawn > 0 {
		// the hatch is drawn back to the plate's edges and stays there: the
		// value stands in a well cut into the seal, not in a field
		well := image.Rect(band, band, band+int(float32(width-2*band)*drawn), height-int(float32(foot)*drawn))
		kit.Fill(gtx, th, well, gtx.Dp(th.Cut.Token), th.R.Ground)
		inside := clip.Rect(well).Push(gtx.Ops)
		place(gtx, image.Pt(band+inset, well.Min.Y+(well.Dy()-valueDims.Size.Y)/2), value)
		place(gtx, image.Pt(width-band-inset-freshDims.Size.X, well.Min.Y+(well.Dy()-freshDims.Size.Y)/2), fresh)
		inside.Pop()
	}
	if shown {
		// when the seal closes again, said and drained along the plate's foot
		left := secondsLeft(gtx.Now, r.until)
		share := float32(1)
		if r.until.IsZero() {
			left = int(revealFor / time.Second)
		} else {
			share = min(max(float32(r.until.Sub(gtx.Now))/float32(revealFor), 0), 1)
		}
		label, labelDims := record(gtx, pair(th, i18n.T("Seals in"), i18n.Tf("%d s", left)))
		pad := gtx.Dp(th.Sp.S2)
		y := height - foot + (foot-labelDims.Size.Y)/2
		kit.Fill(gtx, th, image.Rect(inset-pad, y-gtx.Dp(3), inset+labelDims.Size.X+pad, y+labelDims.Size.Y+gtx.Dp(3)), gtx.Dp(th.Cut.Token), palette.WithAlpha(th.R.Field, drawn))
		fade := paint.PushOpacity(gtx.Ops, drawn)
		place(gtx, image.Pt(inset, y), label)
		fade.Pop()
		bar := max(2, gtx.Dp(2))
		track := clip.Outline{Path: shape}.Op().Push(gtx.Ops)
		fill(gtx, image.Rect(0, height-bar, int(float32(width)*share), height), th.R.Sel)
		track.Pop()
	} else if drawn < 1 {
		// a clear patch for the words, so they are read and not guessed through the lines
		label, labelDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(icon(iconLock, 14, th.R.Fg2)),
				gapX(6),
				layout.Rigid(caps(th, i18n.T("Sealed"))),
				gapX(th.Sp.S2),
				layout.Rigid(kit.Text(th, th.T.MonoSm, th.R.Fg, pl.Sealed)),
			)
		})
		pad := gtx.Dp(th.Sp.S2)
		patch := image.Rect(inset-pad, (height-labelDims.Size.Y)/2-gtx.Dp(5), inset+labelDims.Size.X+pad, (height+labelDims.Size.Y)/2+gtx.Dp(5))
		kit.Fill(gtx, th, patch, gtx.Dp(th.Cut.Token), palette.WithAlpha(th.R.Field, 1-drawn))
		fade := paint.PushOpacity(gtx.Ops, 1-drawn)
		place(gtx, image.Pt(inset, (height-labelDims.Size.Y)/2), label)
		fade.Pop()
	}
	kit.Stroke(gtx, th, bounds, cut, max(1, gtx.Dp(1)), th.R.Vein)
	described := pl.Sealed
	if shown {
		described = revealed
	}
	named(gtx, bounds, pl.Name, described)
	return layout.Dimensions{Size: bounds.Max}
}

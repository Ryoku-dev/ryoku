package overview

import (
	"image"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/wire"
)

// waitingShown is how many approvals the board lists before it sends the
// reader to the Approvals page for the rest.
const waitingShown = 3

// ask is one waiting approval on the board, with the two answers that can
// be given without leaving it.
type ask struct {
	approval wire.Approval
	allow    kit.Plaque
	deny     kit.Plaque
	// sent is the answer on its way; problem the sentence a failed one left.
	sent    string
	problem string
	// open is 1 while the row stands and travels to 0 once it was answered.
	open anim.Tween
	gone bool
}

// waiting is what needs the reader: the oldest approvals, answered in place.
// A new one opens into the list and an answered one closes out of it.
type waiting struct {
	asks  []*ask
	more  kit.Plaque
	begun bool
}

func offers(a wire.Approval, verdict string) bool {
	for _, option := range a.Options {
		if option == verdict {
			return true
		}
	}
	return false
}

// sync matches the rows to the approvals still pending: a new approval gets
// a row, and a row whose approval was answered starts to close.
func (w *waiting) sync(gtx layout.Context, th *theme.Theme, pending []wire.Approval) {
	still := make(map[string]bool, len(pending))
	for _, approval := range pending {
		still[approval.ID] = true
	}
	known := make(map[string]bool, len(w.asks))
	kept := w.asks[:0]
	for _, a := range w.asks {
		if !still[a.approval.ID] && !a.gone {
			a.gone = true
			a.open.Duration, a.open.Ease = th.Motion.Move, anim.EaseChisel
			a.open.Set(gtx, 0)
		}
		if a.gone && a.open.Value(gtx) <= 0 {
			continue
		}
		known[a.approval.ID] = true
		kept = append(kept, a)
	}
	w.asks = kept
	standing := 0
	for _, a := range w.asks {
		if !a.gone {
			standing++
		}
	}
	for _, approval := range pending {
		if standing >= waitingShown {
			break
		}
		if known[approval.ID] {
			continue
		}
		a := &ask{approval: approval}
		a.open.Duration, a.open.Ease = th.Motion.Move, anim.EaseChisel
		// the rows that are there when the board opens stand at once; a later one opens in
		if w.begun {
			a.open.Set(gtx, 0)
		}
		a.open.Set(gtx, 1)
		w.asks = append(w.asks, a)
		standing++
	}
	w.begun = true
}

// update sends the answers that were pressed.
func (w *waiting) update(gtx layout.Context, env *pages.Env) {
	for _, a := range w.asks {
		if a.gone || a.sent != "" {
			// a plaque of a row that cannot answer still drains its presses
			a.allow.Clicked(gtx)
			a.deny.Clicked(gtx)
			continue
		}
		verdict := ""
		if a.allow.Clicked(gtx) {
			verdict = wire.VerdictOnce
		}
		if a.deny.Clicked(gtx) {
			verdict = wire.VerdictDeny
		}
		if verdict == "" {
			continue
		}
		a.sent, a.problem = verdict, ""
		row := a
		env.Conn.ApprovalsAnswer(a.approval.ID, verdict, func(err error) {
			row.sent = ""
			if err != nil {
				row.problem = answerProblem(err)
			}
		})
	}
	if w.more.Clicked(gtx) {
		env.Navigate(pages.Approvals, "")
	}
}

// answerProblem is the sentence beside an answer that did not arrive.
func answerProblem(err error) string {
	if wire.CodeOf(err) != "" {
		return err.Error()
	}
	return i18n.T("The answer did not reach Oni. Try again.")
}

// layout draws the rows on the board's one toned plane; names are the
// registered harnesses' names, for who asked.
func (w *waiting) layout(gtx layout.Context, th *theme.Theme, total int, names map[string]string) layout.Dimensions {
	return kit.TonedSlabContent(gtx, th, palette.Attention, func(gtx layout.Context) layout.Dimensions {
		width := gtx.Constraints.Max.X
		// a row keeps its own air above and below; the slab's inset already gives the first and the last theirs
		air := gtx.Dp(th.Sp.S3)
		y := -air
		first := true
		for _, a := range w.asks {
			open := a.open.Value(gtx)
			call, dims := record(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, gtx.Constraints.Max.Y)}
				return a.layout(gtx, th, pages.AskerName(a.approval.Requester, names), first && !a.gone)
			})
			height := int(float32(dims.Size.Y)*open + .5)
			if !first && height > 0 {
				fill(gtx, image.Rect(0, y, width, y+1), palette.WithAlpha(th.R.Vein, open))
			}
			window := clip.Rect(image.Rect(0, y, width, y+height)).Push(gtx.Ops)
			fade := paint.PushOpacity(gtx.Ops, open)
			place(gtx, image.Pt(0, y), call)
			fade.Pop()
			window.Pop()
			y += height
			if !a.gone {
				first = false
			}
		}
		y -= air
		if rest := total - waitingShown; rest > 0 {
			w.more.Kind, w.more.Small, w.more.Icon = kit.PlaqueQuiet, true, iconGo
			w.more.Label = i18n.Tf("%d more on the Approvals page", rest)
			y += gtx.Dp(th.Sp.S3)
			y += put(gtx, image.Pt(0, y), func(gtx layout.Context) layout.Dimensions { return w.more.Layout(gtx, th) }).Size.Y
		}
		return layout.Dimensions{Size: image.Pt(width, y)}
	})
}

// layout draws one approval: what is asked and for whom, the exact subject,
// and the two answers. asker is who asked; lead marks the oldest, whose
// Allow once is the board's one gold action.
func (a *ask) layout(gtx layout.Context, th *theme.Theme, asker string, lead bool) layout.Dimensions {
	width := gtx.Constraints.Max.X
	pad := gtx.Dp(th.Sp.S3)
	busy := a.sent != ""
	a.allow.Kind, a.allow.Small, a.allow.Label, a.allow.Busy = kit.PlaqueTonal, true, i18n.T("Allow once"), a.sent == wire.VerdictOnce
	if lead {
		a.allow.Kind = kit.PlaqueGold
	}
	a.deny.Kind, a.deny.Small, a.deny.Label, a.deny.Busy = kit.PlaqueQuiet, true, i18n.T("Deny"), a.sent == wire.VerdictDeny

	controls := gtx
	if busy || a.gone {
		controls = gtx.Disabled()
	}
	var buttons op.CallOp
	var buttonsDims layout.Dimensions
	canAllow, canDeny := offers(a.approval, wire.VerdictOnce), offers(a.approval, wire.VerdictDeny)
	buttons, buttonsDims = record(gtx, func(gtx layout.Context) layout.Dimensions {
		x := 0
		height := 0
		// the busy plaque keeps the live context: a disabled one would stop its mark after one frame
		context := func(own bool) layout.Context {
			if own && !a.gone {
				return gtx
			}
			c := controls
			c.Constraints = gtx.Constraints
			return c
		}
		if canAllow {
			call, dims := record(context(a.allow.Busy), func(gtx layout.Context) layout.Dimensions { return a.allow.Layout(gtx, th) })
			place(gtx, image.Pt(x, 0), call)
			x += dims.Size.X + gtx.Dp(th.Sp.S2)
			height = max(height, dims.Size.Y)
		}
		if canDeny {
			call, dims := record(context(a.deny.Busy), func(gtx layout.Context) layout.Dimensions { return a.deny.Layout(gtx, th) })
			place(gtx, image.Pt(x, 0), call)
			x += dims.Size.X
			height = max(height, dims.Size.Y)
		}
		return layout.Dimensions{Size: image.Pt(x, height)}
	})

	room := max(0, width-buttonsDims.Size.X-gtx.Dp(th.Sp.S4))
	y := pad
	y += put(gtx, image.Pt(0, y), func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = room
		return line(gtx, th, th.T.Label, th.R.Fg, a.approval.Title)
	}).Size.Y + gtx.Dp(2)
	y += put(gtx, image.Pt(0, y), func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = room
		return line(gtx, th, mono(th, 11), th.R.Fg, a.approval.Subject)
	}).Size.Y + gtx.Dp(2)
	note := i18n.Tf("Asked by %s.", asker)
	at := put(gtx, image.Pt(0, y), func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = room
		return line(gtx, th, th.T.Caption, th.R.Fg2, note)
	})
	if a.approval.Risk == "high" {
		// said in words and in the stronger ink: amber on the amber plane would not read
		risk := i18n.T("High risk.")
		note += " " + risk
		put(gtx, image.Pt(at.Size.X+gtx.Dp(th.Sp.S2), y), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = max(0, room-at.Size.X-gtx.Dp(th.Sp.S2))
			return line(gtx, th, th.T.Group, th.R.Fg, risk)
		})
	}
	y += at.Size.Y
	place(gtx, image.Pt(width-buttonsDims.Size.X, pad+(y-pad-buttonsDims.Size.Y)/2), buttons)
	if a.problem != "" {
		y += gtx.Dp(th.Sp.S1)
		y += put(gtx, image.Pt(0, y), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = width
			return kit.Label{Style: th.T.Caption, Color: th.R.Fg, MaxLines: 2}.Layout(gtx, th, a.problem)
		}).Size.Y
	}
	y += pad
	area := clip.Rect(image.Rect(0, 0, room, y)).Push(gtx.Ops)
	semantic.DescriptionOp(note).Add(gtx.Ops)
	area.Pop()
	return layout.Dimensions{Size: image.Pt(width, y)}
}

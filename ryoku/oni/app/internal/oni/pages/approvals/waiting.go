package approvals

import (
	"image"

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
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

// waitingPane is what waits for an answer right now, oldest first. A new
// approval opens into the list and an answered one closes out of it.
type waitingPane struct {
	asks []*ask
	// settled holds approvals the daemon confirmed an answer for, until its
	// list stops naming them, so a late event cannot bring one back.
	settled map[string]bool
	begun   bool
	scroll  scroller
	// toRules is the empty state's way on to the rules.
	toRules kit.Plaque
}

// sync matches the groups to the approvals still pending.
func (w *waitingPane) sync(gtx layout.Context, th *theme.Theme, pending []wire.Approval) {
	still := make(map[string]bool, len(pending))
	for _, approval := range pending {
		still[approval.ID] = true
	}
	for id := range w.settled {
		if !still[id] {
			delete(w.settled, id)
		}
	}
	known := make(map[string]bool, len(w.asks))
	kept := w.asks[:0]
	for _, a := range w.asks {
		if (!still[a.approval.ID] || w.settled[a.approval.ID]) && !a.gone {
			a.leave(gtx, th)
		}
		if a.gone && a.open.Value(gtx) <= 0 {
			continue
		}
		known[a.approval.ID] = true
		kept = append(kept, a)
	}
	for i := len(kept); i < len(w.asks); i++ {
		w.asks[i] = nil
	}
	w.asks = kept
	for _, approval := range pending {
		if known[approval.ID] || w.settled[approval.ID] {
			continue
		}
		a := newAsk(approval)
		a.open.Duration, a.open.Ease = th.Motion.Move, anim.EaseChisel
		// the groups that are there when the page opens stand at once; a later one opens in
		if w.begun {
			a.open.Set(gtx, 0)
		}
		a.open.Set(gtx, 1)
		w.asks = append(w.asks, a)
	}
	w.begun = true
}

func (a *ask) leave(gtx layout.Context, th *theme.Theme) {
	a.gone = true
	a.open.Duration, a.open.Ease = th.Motion.Move, anim.EaseChisel
	a.open.Set(gtx, 0)
}

// update sends the answers that were pressed.
func (w *waitingPane) update(gtx layout.Context, env *pages.Env) {
	if w.toRules.Clicked(gtx) {
		env.Navigate(pages.Approvals, routes[rulesSection])
	}
	for _, a := range w.asks {
		if a.rule.click.Clicked(gtx) {
			env.Navigate(pages.Approvals, routes[rulesSection])
		}
		for i := range a.choices {
			c := &a.choices[i]
			// a plaque of a group that cannot answer still drains its presses
			if !c.plaque.Clicked(gtx) || a.gone || a.sent != "" {
				continue
			}
			a.sent, a.problem = c.verdict, ""
			group := a
			env.Conn.ApprovalsAnswer(a.approval.ID, c.verdict, func(err error) {
				if err != nil {
					group.sent, group.problem = "", problem(err)
					return
				}
				if w.settled == nil {
					w.settled = map[string]bool{}
				}
				w.settled[group.approval.ID] = true
			})
		}
	}
}

// standing is how many approvals still wait, the closing ones left out.
func (w *waitingPane) standing() int {
	count := 0
	for _, a := range w.asks {
		if !a.gone {
			count++
		}
	}
	return count
}

// layout draws the pane: its head, then the groups, or the line that says
// nothing waits. tools is the mode of each tool class, nil before it is read.
func (w *waitingPane) layout(gtx layout.Context, th *theme.Theme, env *pages.Env, tools map[string]string, head layout.Widget) layout.Dimensions {
	zone := env.Now().Location()
	names := pages.HarnessNames(env.Snap.Harnesses)
	parts := make([]layout.Widget, 0, len(w.asks)+3)
	parts = append(parts, head)
	if len(w.asks) == 0 {
		parts = append(parts, func(gtx layout.Context) layout.Dimensions { return w.layoutNone(gtx, th) })
		return w.scroll.layout(gtx, th, parts...)
	}
	lead := true
	for index, a := range w.asks {
		first, oldest := index == 0, lead && !a.gone
		if !a.gone {
			lead = false
		}
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			width := gtx.Constraints.Max.X
			open := a.open.Value(gtx)
			call, dims := record(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, gtx.Constraints.Max.Y)}
				return a.layout(gtx, th, zone, tools[a.approval.Class], pages.AskerName(a.approval.Requester, names), oldest, first)
			})
			height := int(float32(dims.Size.Y)*open + .5)
			if height == 0 {
				return layout.Dimensions{Size: image.Pt(width, 0)}
			}
			if !first {
				fill(gtx, image.Rect(0, 0, width, 1), palette.WithAlpha(th.R.Vein, open))
			}
			// the group slides in from the trailing side as it opens, and back out as it leaves
			window := clip.Rect(image.Rect(-gtx.Dp(bleed), 0, width, height)).Push(gtx.Ops)
			fade := paint.PushOpacity(gtx.Ops, open)
			slide := op.Offset(image.Pt(int(float32(gtx.Dp(th.Sp.S5))*(1-open)+.5), 0)).Push(gtx.Ops)
			call.Add(gtx.Ops)
			slide.Pop()
			fade.Pop()
			window.Pop()
			return layout.Dimensions{Size: image.Pt(width, height)}
		})
	}
	parts = append(parts, func(gtx layout.Context) layout.Dimensions {
		width := gtx.Constraints.Max.X
		fill(gtx, image.Rect(0, 0, width, 1), th.R.Vein)
		return put(gtx, image.Pt(0, gtx.Dp(th.Sp.S3)), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(width, gtx.Dp(640))
			return prose(gtx, th, th.T.Caption, th.R.Fg2, i18n.T("An approval that nobody answers counts as denied after a minute and a half, and a harness's permission in a chat after ten minutes. A risk label is a hint from a command's name, not an analysis, so no label is no promise."))
		})
	})
	return w.scroll.layout(gtx, th, parts...)
}

// layoutNone is the pane with nothing waiting: the shared empty state, with
// the way on to the rules, which are what decide what will wait here.
func (w *waitingPane) layoutNone(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	// the way on is navigation, and navigation never takes the gold
	w.toRules.Kind, w.toRules.Label = kit.PlaqueLine, i18n.T("See the rules")
	return widgets.Empty{
		Icon:   icon,
		Title:  i18n.T("Nothing is waiting."),
		Body:   i18n.T("When a harness wants to act on this machine, asks a permission in a chat, or uses a Kura item, its question shows here and on the desktop."),
		Action: &w.toRules,
		Height: 320,
	}.Layout(gtx, th)
}

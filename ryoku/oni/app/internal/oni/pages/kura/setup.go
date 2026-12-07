package kura

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

// The steps of setting Kura up.
const (
	stepPassphrase = iota
	stepCode
	stepDone
	setupSteps
)

// setupFlow is the page before Kura exists and until the reader has saved
// the recovery code: three steps on one pane.
type setupFlow struct {
	step    int
	entry   newPass
	create  kit.Plaque
	busy    bool
	problem string
	// hint says what a waiting action still needs; one line under the form.
	hint, codeHint string

	card codeCard
	next kit.Plaque

	addKey, bringEnv, open kit.Plaque

	// shown is the step last drawn, so a step reached by an answer rises too.
	shown   int
	rise    anim.Rise
	focused bool
	keys    catch
}

// running reports that the flow has begun and must be finished: the store
// exists already, but its recovery code is still on screen.
func (s *setupFlow) running() bool { return s.step != stepPassphrase }

// send creates the store, or, while the passphrase is not ready, says what
// is missing and takes the reader to the field that needs it.
func (s *setupFlow) send(gtx layout.Context, p *Page) {
	if what, field := s.entry.missing(); field != nil {
		s.hint = what
		field.Focus(gtx)
		return
	}
	s.createStore(p)
}

func (s *setupFlow) createStore(p *Page) {
	passphrase, ok := s.entry.chosen()
	if !ok || s.busy {
		return
	}
	s.busy, s.problem = true, ""
	s.entry.clear()
	p.env.Conn.KuraInit(passphrase, func(result wire.RecoveryResult, err error) {
		s.busy = false
		if err != nil {
			s.problem = sentence(err)
			s.focused = false
			return
		}
		s.card.show(result.Recovery)
		s.step = stepCode
	})
}

func (s *setupFlow) Layout(gtx layout.Context, p *Page) layout.Dimensions {
	env, th := p.env, p.env.Th
	size := gtx.Constraints.Max
	if s.shown != s.step {
		s.shown = s.step
		s.rise.Start(gtx)
	}
	switch s.step {
	case stepPassphrase:
		if s.entry.submitted(gtx) || s.create.Clicked(gtx) {
			s.send(gtx, p)
		}
		s.keys.update(gtx, &s.entry.first.Editor)
		if !s.focused {
			s.focused = true
			s.keys.focus(gtx)
		}
		s.keys.add(gtx, size)
	case stepCode:
		if s.next.Clicked(gtx) {
			if s.card.saved.Value {
				s.card.clear()
				s.step = stepDone
			} else {
				s.codeHint = i18n.T("Tick that you saved the code first.")
			}
		}
	case stepDone:
		switch {
		case s.addKey.Clicked(gtx):
			s.step = stepPassphrase
			p.startDraft(kindKey)
		case s.bringEnv.Clicked(gtx):
			s.step = stepPassphrase
			p.showItself()
			p.own.importFirst = true
		case s.open.Clicked(gtx):
			s.step = stepPassphrase
		}
	}

	width := min(gtx.Dp(520), max(0, size.X-2*gtx.Dp(th.Sp.S5)))
	body, dims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, gtx.Constraints.Max.Y)}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return s.layoutHead(gtx, th) }),
			space(th.Sp.S4),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				switch s.step {
				case stepCode:
					return s.layoutCode(gtx, th, env.Toast)
				case stepDone:
					return s.layoutDone(gtx, th)
				}
				return s.layoutPassphrase(gtx, th)
			}),
		)
	})
	opacity, shift := s.rise.Value(gtx)
	fade := paint.PushOpacity(gtx.Ops, opacity)
	offset := op.Offset(image.Pt((size.X-dims.Size.X)/2+int(shift+.5), max(gtx.Dp(th.Sp.S4), (size.Y-dims.Size.Y)*2/5))).Push(gtx.Ops)
	body.Add(gtx.Ops)
	offset.Pop()
	fade.Pop()
	return layout.Dimensions{Size: size}
}

// layoutHead is Kura's sign and where the reader stands in the three steps.
func (s *setupFlow) layoutHead(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	names := [setupSteps]string{i18n.T("Passphrase"), i18n.T("Recovery code"), i18n.T("Done")}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return drawMark(gtx, th, 44) }),
		gapX(th.Sp.S4),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			width := gtx.Constraints.Max.X
			gap := gtx.Dp(th.Sp.S2)
			cell := (width - (setupSteps-1)*gap) / setupSteps
			bar := max(2, gtx.Dp(3))
			label := gtx.Sp(th.T.MonoSm.Line)
			for i, name := range names {
				x := i * (cell + gap)
				ink, text := th.R.Edge, th.R.Fg2
				switch {
				case i == s.step:
					ink, text = th.R.Sel, th.R.Fg
				case i < s.step:
					ink = th.R.Fg2
				}
				call, _ := record(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Max.X = cell
					return kit.LayoutSpacedCaps(gtx, th, th.T.MonoSm, text, 1.2, kit.Pad2(i+1)+"  "+name)
				})
				place(gtx, image.Pt(x, 0), call)
				kit.Fill(gtx, th, image.Rect(x, label+gtx.Dp(6), x+cell, label+gtx.Dp(6)+bar), 0, ink)
			}
			height := label + gtx.Dp(6) + bar
			named(gtx, image.Rectangle{Max: image.Pt(width, height)}, i18n.Tf("Step %d of %d", s.step+1, setupSteps), names[s.step])
			return layout.Dimensions{Size: image.Pt(width, height)}
		}),
	)
}

func (s *setupFlow) layoutPassphrase(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	_, ready := s.entry.chosen()
	s.create.Kind, s.create.Label, s.create.Busy = widgets.Primary(ready || s.busy), i18n.T("Create Kura"), s.busy
	if ready {
		s.hint = ""
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(kit.Text(th, th.T.Section, th.R.Fg, i18n.T("Choose a passphrase"))),
		space(th.Sp.S2),
		layout.Rigid(prose(th, th.T.Body, th.R.Fg2, i18n.T("Kura keeps keys, variables and logins in one sealed file. This passphrase opens it, and nothing is stored until you create it."))),
		space(th.Sp.S4),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return s.entry.Layout(gtx, th) }),
		layout.Rigid(problem(th, s.problem)),
		space(th.Sp.S4),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return row(gtx, func(gtx layout.Context) layout.Dimensions { return widgets.Action(gtx, th, &s.create) })
		}),
		layout.Rigid(hint(th, s.hint)),
	)
}

func (s *setupFlow) layoutCode(gtx layout.Context, th *theme.Theme, toast func(string)) layout.Dimensions {
	s.next.Kind, s.next.Label = widgets.Primary(s.card.saved.Value), i18n.T("Continue")
	if s.card.saved.Value {
		s.codeHint = ""
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(kit.Text(th, th.T.Section, th.R.Fg, i18n.T("Save your recovery code"))),
		space(th.Sp.S2),
		layout.Rigid(prose(th, th.T.Body, th.R.Fg2, i18n.T("This code opens Kura if you forget the passphrase. It is shown this once and never again, so write it down or keep it in another safe place."))),
		space(th.Sp.S4),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return s.card.Layout(gtx, th, toast) }),
		space(th.Sp.S4),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return row(gtx, func(gtx layout.Context) layout.Dimensions { return widgets.Action(gtx, th, &s.next) })
		}),
		layout.Rigid(hint(th, s.codeHint)),
	)
}

func (s *setupFlow) layoutDone(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	s.addKey.Kind, s.addKey.Label, s.addKey.Icon = kit.PlaqueGold, i18n.T("Add a key"), iconAdd
	s.bringEnv.Kind, s.bringEnv.Label = kit.PlaqueTonal, i18n.T("Import a .env file")
	s.open.Kind, s.open.Label = kit.PlaqueQuiet, i18n.T("Open Kura")
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(kit.Text(th, th.T.Section, th.R.Fg, i18n.T("Kura is ready"))),
		space(th.Sp.S2),
		layout.Rigid(prose(th, th.T.Body, th.R.Fg2, i18n.T("It is open in this window now and locks itself with the screen and when the computer sleeps. Put the first thing in it, or look around."))),
		space(th.Sp.S4),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return row(gtx,
				func(gtx layout.Context) layout.Dimensions { return s.addKey.Layout(gtx, th) },
				func(gtx layout.Context) layout.Dimensions { return s.bringEnv.Layout(gtx, th) },
				func(gtx layout.Context) layout.Dimensions { return s.open.Layout(gtx, th) },
			)
		}),
	)
}

package kura

import (
	"image"
	"math"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/widget"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/wire"
)

// shake is how long a refused field moves.
const shake = 360 * time.Millisecond

// lockPane is the page while Kura is sealed to this window: its sign, one
// field and the way in.
type lockPane struct {
	field  kit.TextField
	unlock kit.Plaque
	swap   kit.Plaque
	lock   kit.Plaque

	// recovery is true while the field takes the recovery code.
	recovery bool
	// elsewhere is true when Kura is open to programs but not to this window.
	elsewhere bool
	busy      bool
	locking   bool
	problem   string
	// refused is a wrong try whose shake starts with the next frame.
	refused bool
	shook   time.Time
	focused bool
	keys    catch
}

// away forgets what was typed, for when the pane is not on the stage.
func (l *lockPane) away() {
	if l.field.Len() > 0 {
		l.field.SetText("")
	}
	l.focused, l.problem, l.recovery, l.refused, l.shook = false, "", false, false, time.Time{}
}

// submit sends what is typed to the keeper. The field is emptied at once:
// the editor is the only other place the passphrase lives.
func (l *lockPane) submit(p *Page) {
	typed := l.field.Text()
	if strings.TrimSpace(typed) == "" {
		if l.recovery {
			l.problem = i18n.T("Type the recovery code first.")
		} else {
			l.problem = i18n.T("Type the passphrase first.")
		}
		return
	}
	l.field.SetText("")
	l.busy, l.problem = true, ""
	passphrase, code := typed, ""
	if l.recovery {
		passphrase, code = "", strings.TrimSpace(typed)
	}
	env := p.env
	env.Conn.KuraUnlock(passphrase, code, func(err error) {
		l.busy = false
		if err == nil {
			l.recovery = false
			return
		}
		l.problem = p.guard.wrong(err)
		l.refused = wire.CodeOf(err) == wire.CodeDenied
		l.focused = false
	})
}

// Layout draws the pane and acts on its controls.
func (l *lockPane) Layout(gtx layout.Context, p *Page) layout.Dimensions {
	env, th := p.env, p.env.Th
	state := env.Snap.Kura
	size := gtx.Constraints.Max
	// open to programs through the keyring or Kura's own window, but nothing was proved here
	// while the halves part over an opening store, the words stay what they were
	if !p.d.open {
		l.elsewhere = !state.Locked
	}
	elsewhere := l.elsewhere
	held, left := p.guard.held(env.Now())
	live := off(gtx, l.busy || held || p.d.open)

	l.field.Secret, l.field.Mono, l.field.Submit = !l.recovery, l.recovery, true
	for {
		event, ok := l.field.Update(live)
		if !ok {
			break
		}
		if _, submitted := event.(widget.SubmitEvent); submitted {
			l.submit(p)
		}
	}
	if l.unlock.Clicked(live) {
		l.submit(p)
	}
	if l.swap.Clicked(live) {
		l.recovery = !l.recovery
		l.field.SetText("")
		l.problem, l.focused = "", false
	}
	if l.lock.Clicked(gtx) && !l.locking {
		l.locking = true
		env.Conn.KuraLock(func(err error) {
			l.locking = false
			if err != nil {
				l.problem = sentence(err)
			}
		})
	}
	if elsewhere && l.recovery {
		l.recovery = false
	}
	if l.keys.update(live, &l.field.Editor) {
		l.submit(p)
	}
	if !l.focused && !held {
		l.focused = true
		l.keys.focus(gtx)
	}
	// the pane holds the keyboard without a caret, which would blink; the
	// field shows the look of the focus it will take with the first key
	l.field.Preview = kit.StateRest
	if !held && !gtx.Focused(&l.field.Editor) && gtx.Focused(&l.keys.tag) {
		l.field.Preview = kit.StateFocus
	}
	l.keys.add(gtx, size)
	if held && left > 0 {
		// the count is the only thing that moves, once a second
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(time.Second)})
	}

	m := seamOf(gtx, size)
	m.rest(gtx, th.R.Vein, gtx.Dp(30))
	width := min(gtx.Dp(400), max(0, size.X-2*gtx.Dp(th.Sp.S5)))
	clear := gtx.Dp(th.Sp.S5)

	title, lead := i18n.T("Kura is locked"), i18n.T("Keys, variables and logins are sealed. Type your passphrase to open them in this window.")
	if elsewhere {
		title = i18n.T("Kura is open to your programs")
		lead = i18n.T("What you bound can use what Kura holds. Type your passphrase to see and change it in this window.")
	}
	upper, upperDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = width
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return drawMark(gtx, th, 56) }),
			space(th.Sp.S4),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.Label{Style: th.T.Section, Color: th.R.Fg, MaxLines: 2}.Layout(gtx, th, title)
			}),
			space(th.Sp.S2),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = 0
				return centred(gtx, th, th.T.Body, lead)
			}),
		)
	})
	// the notices run wider than the lead so a sentence does not leave one word alone
	notes, notesDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = min(max(0, size.X-2*gtx.Dp(th.Sp.S5)), gtx.Dp(560))
		return layoutNotices(th, state, true, text.Middle)(gtx)
	})
	bottom := m.y - clear
	place(gtx, image.Pt((size.X-notesDims.Size.X)/2, bottom-notesDims.Size.Y), notes)
	place(gtx, image.Pt((size.X-upperDims.Size.X)/2, max(gtx.Dp(th.Sp.S3), bottom-notesDims.Size.Y-upperDims.Size.Y)), upper)

	lower, lowerDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, gtx.Constraints.Max.Y)}
		return l.layoutEntry(gtx, live, th, state, elsewhere, held, left)
	})
	top := m.y + clear
	place(gtx, image.Pt((size.X-lowerDims.Size.X)/2, top), lower)

	// how it locks itself, under the form
	foot, footDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = max(0, size.X-2*gtx.Dp(th.Sp.S5))
		return lockFacts(gtx, th, state)
	})
	if footY := top + lowerDims.Size.Y + gtx.Dp(th.Sp.S5); footY+footDims.Size.Y <= size.Y {
		place(gtx, image.Pt((size.X-footDims.Size.X)/2, footY), foot)
	}
	return layout.Dimensions{Size: size}
}

// layoutEntry is the field, the way in and the quiet second path.
func (l *lockPane) layoutEntry(gtx, live layout.Context, th *theme.Theme, state wire.KuraState, elsewhere, held bool, left int) layout.Dimensions {
	l.field.Label, l.field.Placeholder = i18n.T("Passphrase"), i18n.T("Your passphrase")
	if l.recovery {
		l.field.Label, l.field.Placeholder = i18n.T("Recovery code"), "XXXX-XXXX-XXXX-XXXX-XXXX-XXXX-XXXX-XXXX"
	}
	l.field.Error = l.problem
	// said outside the field, which is dimmed while it takes nothing
	waiting := ""
	if held && left > 0 {
		l.field.Error = ""
		waiting = i18n.Tf("Too many wrong tries. Kura takes no passphrase for another %s. Each further wrong try doubles the wait.", waitWords(left))
	}
	l.unlock.Kind, l.unlock.Label, l.unlock.Busy = kit.PlaqueGold, i18n.T("Unlock"), l.busy
	if elsewhere {
		l.unlock.Label = i18n.T("Open it here")
	}
	l.swap.Kind, l.swap.Label = kit.PlaqueLine, i18n.T("Use the recovery code")
	if l.recovery {
		l.swap.Label = i18n.T("Use the passphrase")
	}
	l.lock.Kind, l.lock.Label, l.lock.Busy = kit.PlaqueQuiet, i18n.T("Lock Kura"), l.locking

	shift := 0
	if l.refused {
		l.refused, l.shook = false, gtx.Now
	}
	if !l.shook.IsZero() && !anim.Reduced() {
		if elapsed := gtx.Now.Sub(l.shook); elapsed < shake {
			progress := float64(elapsed) / float64(shake)
			shift = int(float64(gtx.Dp(6)) * math.Sin(progress*6*math.Pi) * (1 - progress))
			gtx.Execute(op.InvalidateCmd{})
		} else {
			l.shook = time.Time{}
		}
	}
	second := &l.swap
	if elsewhere {
		second = &l.lock
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			offset := op.Offset(image.Pt(shift, 0)).Push(gtx.Ops)
			defer offset.Pop()
			field := gtx
			field.Source = live.Source
			return l.field.Layout(field, th)
		}),
		space(th.Sp.S3),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			controls := gtx
			controls.Source = live.Source
			return row(gtx,
				func(layout.Context) layout.Dimensions { return l.unlock.Layout(controls, th) },
				func(gtx layout.Context) layout.Dimensions {
					if second == &l.lock {
						return second.Layout(gtx, th)
					}
					return second.Layout(controls, th)
				},
			)
		}),
	}
	if waiting != "" {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: th.Sp.S3}.Layout(gtx, prose(th, th.T.Detail, th.R.Jasper, waiting))
		}))
	}
	if state.PromptOpen {
		children = append(children, space(th.Sp.S3),
			layout.Rigid(prose(th, th.T.Detail, th.R.Fg2, i18n.T("Kura's own window is asking for the passphrase for a program right now."))))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// centred is wrapping text set on the middle of its column.
func centred(gtx layout.Context, th *theme.Theme, style theme.TextStyle, value string) layout.Dimensions {
	return kit.Label{Style: style, Color: th.R.Fg2, Align: text.Middle}.Layout(gtx, th, value)
}

// lockFacts says when Kura locks itself, as the pane's quiet foot.
func lockFacts(gtx layout.Context, th *theme.Theme, state wire.KuraState) layout.Dimensions {
	var when []string
	if state.LockOnScreen {
		when = append(when, i18n.T("with the screen"))
	}
	if state.LockOnSuspend {
		when = append(when, i18n.T("on sleep"))
	}
	if state.IdleMinutes > 0 {
		when = append(when, i18n.Tf("after %d min idle", state.IdleMinutes))
	}
	locks := i18n.T("only when you lock it")
	if len(when) > 0 {
		locks = strings.Join(when, ", ")
	}
	login := i18n.T("off")
	if state.AutoUnlock {
		login = i18n.T("on")
	}
	pair := func(label, value string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			dims := layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(caps(th, label)),
				gapX(6),
				layout.Rigid(kit.Text(th, th.T.Mono, th.R.Fg, value)),
			)
			named(gtx, image.Rectangle{Max: dims.Size}, label, value)
			return dims
		}
	}
	gtx.Constraints.Min = image.Point{}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(pair(i18n.T("Locks itself"), locks)),
		gapX(th.Sp.S4),
		layout.Rigid(pair(i18n.T("Unlock at login"), login)),
	)
}

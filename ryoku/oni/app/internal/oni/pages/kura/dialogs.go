package kura

import (
	"gioui.org/layout"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"

	"ryoku/oni/app/internal/oni/widgets"
)

// askDialog asks for the passphrase before one step that needs it: showing
// a value, the login keyring, a new recovery code.
type askDialog struct {
	dialog     kit.Dialog
	field      kit.TextField
	ok, cancel kit.Plaque

	title, action string
	lines         []string
	busy          bool
	problem       string
	// send carries the passphrase to the keeper and reports how it went.
	send func(passphrase string, done func(error))
}

// ask opens the dialog. opener is the control the focus returns to, and the
// dialog grows out of from when a click on it asked.
func (a *askDialog) ask(gtx layout.Context, opener any, from *widgets.Anchor, title, action string, lines []string, send func(passphrase string, done func(error))) {
	a.title, a.action, a.lines, a.send = title, action, lines, send
	a.busy, a.problem = false, ""
	a.field.SetText("")
	a.dialog.Opener, a.dialog.Open = opener, true
	widgets.Grow(gtx, &a.dialog, from)
}

func (a *askDialog) close() {
	a.dialog.Open, a.send = false, nil
	a.field.SetText("")
}

func (a *askDialog) submit(p *Page) {
	passphrase := a.field.Text()
	if passphrase == "" {
		a.problem = i18n.T("Type the passphrase first.")
		return
	}
	if a.send == nil || a.busy {
		return
	}
	a.field.SetText("")
	a.busy, a.problem = true, ""
	send := a.send
	send(passphrase, func(err error) {
		a.busy = false
		if err != nil {
			a.problem = p.guard.wrong(err)
			return
		}
		a.close()
	})
}

func (a *askDialog) Layout(gtx layout.Context, p *Page) layout.Dimensions {
	th := p.env.Th
	if a.dialog.Open {
		a.field.Secret = true
		// the field stays live while a call is out: a control that stops taking input loses the focus
		if submits(gtx, &a.field) || a.ok.Clicked(gtx) {
			a.submit(p)
		}
		if a.cancel.Clicked(gtx) {
			a.close()
		}
	}
	if a.dialog.Closed() {
		a.field.SetText("")
		a.problem = ""
	}
	a.dialog.Width = 460
	a.field.Label, a.field.Error = i18n.T("Passphrase"), a.problem
	a.ok.Kind, a.ok.Label, a.ok.Busy = kit.PlaqueGold, a.action, a.busy
	a.cancel.Kind, a.cancel.Label = kit.PlaqueQuiet, i18n.T("Cancel")
	return a.dialog.Layout(gtx, th, a.title,
		func(gtx layout.Context) layout.Dimensions {
			children := make([]layout.FlexChild, 0, 2*len(a.lines)+1)
			for _, line := range a.lines {
				children = append(children, layout.Rigid(prose(th, th.T.Body, th.R.Fg2, line)), space(th.Sp.S3))
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.field.Layout(gtx, th)
			}))
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		},
		func(gtx layout.Context) layout.Dimensions { return a.cancel.Layout(gtx, th) },
		func(gtx layout.Context) layout.Dimensions { return a.ok.Layout(gtx, th) },
	)
}

// changeDialog replaces the passphrase: the current one, then the new one
// twice.
type changeDialog struct {
	dialog     kit.Dialog
	current    kit.TextField
	entry      newPass
	ok, cancel kit.Plaque
	busy       bool
	problem    string
}

func (c *changeDialog) open(gtx layout.Context, opener any, from *widgets.Anchor) {
	c.clear()
	c.dialog.Opener, c.dialog.Open = opener, true
	widgets.Grow(gtx, &c.dialog, from)
}

func (c *changeDialog) clear() {
	c.current.SetText("")
	c.entry.clear()
	c.busy, c.problem = false, ""
}

func (c *changeDialog) close() {
	c.dialog.Open = false
	c.clear()
}

func (c *changeDialog) submit(p *Page) {
	next, ok := c.entry.chosen()
	current := c.current.Text()
	switch {
	case c.busy:
		return
	case current == "":
		c.problem = i18n.T("Type the passphrase you use now first.")
		return
	case !ok:
		c.problem = i18n.T("The new passphrase needs at least 8 characters, typed the same twice.")
		return
	}
	c.current.SetText("")
	c.entry.clear()
	c.busy, c.problem = true, ""
	env := p.env
	env.Conn.KuraPassphrase(current, next, func(err error) {
		c.busy = false
		if err != nil {
			c.problem = p.guard.wrong(err)
			return
		}
		c.close()
		env.Toast(i18n.T("The passphrase is changed. The recovery code is the same as before."))
	})
}

func (c *changeDialog) Layout(gtx layout.Context, p *Page) layout.Dimensions {
	th := p.env.Th
	if c.dialog.Open {
		c.current.Secret = true
		sent := c.entry.submitted(gtx)
		if submits(gtx, &c.current) {
			sent = true
		}
		if sent || c.ok.Clicked(gtx) {
			c.submit(p)
		}
		if c.cancel.Clicked(gtx) {
			c.close()
		}
	}
	if c.dialog.Closed() {
		c.clear()
	}
	c.dialog.Width = 480
	c.current.Label = i18n.T("The passphrase you use now")
	c.entry.Label = i18n.T("New passphrase")
	c.ok.Kind, c.ok.Label, c.ok.Busy = kit.PlaqueGold, i18n.T("Change it"), c.busy
	c.cancel.Kind, c.cancel.Label = kit.PlaqueQuiet, i18n.T("Cancel")
	return c.dialog.Layout(gtx, th, i18n.T("Change the passphrase"),
		func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return c.current.Layout(gtx, th) }),
				space(th.Sp.S4),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return c.entry.Layout(gtx, th) }),
				layout.Rigid(problem(th, c.problem)),
				space(th.Sp.S3),
				layout.Rigid(prose(th, th.T.Detail, th.R.Fg2, i18n.T("Changing the passphrase does not change the recovery code. The code you saved still opens Kura."))),
			)
		},
		func(gtx layout.Context) layout.Dimensions { return c.cancel.Layout(gtx, th) },
		func(gtx layout.Context) layout.Dimensions { return c.ok.Layout(gtx, th) },
	)
}

// codeDialog shows a new recovery code the one time Kura gives it out.
type codeDialog struct {
	dialog kit.Dialog
	card   codeCard
	done   kit.Plaque
	hint   string
}

func (c *codeDialog) show(opener any, code string) {
	c.card.show(code)
	c.dialog.Opener, c.dialog.Open = opener, true
	widgets.Rise(&c.dialog)
}

func (c *codeDialog) close() {
	c.dialog.Open = false
	c.card.clear()
}

func (c *codeDialog) Layout(gtx layout.Context, p *Page) layout.Dimensions {
	th := p.env.Th
	if c.dialog.Open && c.done.Clicked(gtx) {
		if c.card.saved.Value {
			c.close()
		} else {
			c.hint = i18n.T("Tick that you saved the code first.")
		}
	}
	if c.dialog.Closed() {
		c.card.clear()
		c.hint = ""
	}
	if c.card.saved.Value {
		c.hint = ""
	}
	c.dialog.Width = 520
	c.done.Kind, c.done.Label = widgets.Primary(c.card.saved.Value), i18n.T("Done")
	return c.dialog.Layout(gtx, th, i18n.T("Your new recovery code"),
		func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(prose(th, th.T.Body, th.R.Fg2, i18n.T("The old code no longer opens Kura. This one is shown this once: closing this hides it for good."))),
				space(th.Sp.S4),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return c.card.Layout(gtx, th, p.env.Toast) }),
				layout.Rigid(hint(th, c.hint)),
			)
		},
		func(gtx layout.Context) layout.Dimensions { return widgets.Action(gtx, th, &c.done) },
	)
}

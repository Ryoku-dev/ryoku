package harnesses

import (
	"gioui.org/layout"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"

	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

type removeView struct {
	remove widgets.Opener
}

// forget takes a harness out of the registry. The daemon undoes Oni's part
// in it first, and refuses when it cannot do that cleanly.
func (p *Page) forget(store *conn.Store, toast func(string), h wire.Harness) {
	s := p.reg.slot(h.ID, slotRemove)
	if s.busy {
		return
	}
	s.busy, s.failure = true, ""
	conn.Call(store, wire.OpHarnessUnregister, wire.IDArgs{ID: h.ID}, func(_ wire.Empty, err error) {
		s.busy = false
		if err != nil {
			s.failure = sentence(err)
			return
		}
		p.detail = false
		toast(i18n.Tf("%s was removed.", h.Name))
	})
}

func (p *Page) layoutRemove(gtx layout.Context, env *pages.Env, h wire.Harness) layout.Dimensions {
	th, v := env.Th, &p.work.remove
	s := p.reg.slot(h.ID, slotRemove)
	if v.remove.Clicked(gtx) {
		store, toast := env.Conn, env.Toast
		body := i18n.Tf("Oni takes its skill, its hook and its Gate entry out of %s and forgets it. %s itself stays installed, and you can add it again.", h.Name, h.Name)
		if h.ID == p.reg.chosen {
			body = i18n.Tf("%s Oni has no harness to run its asks on until you choose another.", body)
		}
		env.Confirm(pages.Confirm{
			From:  v.remove.Anchor(),
			Title: i18n.Tf("Remove %s?", h.Name), Body: body, Action: i18n.T("Remove"), Danger: true,
			Do: func() { p.forget(store, toast, h) },
		})
	}
	v.remove.Kind, v.remove.Label, v.remove.Busy = kit.PlaqueDangerLine, i18n.Tf("Remove %s", h.Name), s.busy
	return column(gtx,
		prose(th, th.T.Body, th.R.Fg2, i18n.T("Removing a harness undoes what Oni wrote into it and takes it off this list. The program stays on the machine.")),
		gap(th.Sp.S3),
		func(gtx layout.Context) layout.Dimensions { return v.remove.Layout(gtx, th) },
		fault(th, s.failure),
	)
}

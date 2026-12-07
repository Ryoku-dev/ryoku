package chats

import (
	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/pages/widgets"
	"ryoku/oni/wire"
)

// blocker is what leaves a new chat with nothing to answer it.
type blocker int

const (
	// ready means something can answer.
	ready blocker = iota
	// oniOff means onid is not answering, so no chat can start at all.
	oniOff
	// noHarness means Oni is up and no harness can hold a chat.
	noHarness
)

// whatBlocks says why a new chat would go unanswered: Oni is off, or it is
// on and none of its harnesses can hold a chat. A window with no onid to ask
// at all (a preview of the older pages) blocks nothing.
func whatBlocks(known, live bool, harnesses []wire.Harness) blocker {
	switch {
	case !known:
		return ready
	case !live:
		return oniOff
	}
	for _, harness := range harnesses {
		if harness.AcpReady {
			return ready
		}
	}
	return noHarness
}

// readiness is the line on the new chat that says nothing can answer, with
// the one step that fixes it.
type readiness struct {
	act kit.Plaque
}

// layout draws the line, or nothing while something can answer.
func (r *readiness) layout(gtx layout.Context, e *env.Env) layout.Dimensions {
	chats := e.Client.Chats()
	var harnesses []wire.Harness
	if chats != nil {
		harnesses, _ = chats.Harnesses()
	}
	blocked := whatBlocks(chats != nil, e.Snapshot().ChatsLive, harnesses)
	if blocked == ready {
		return layout.Dimensions{}
	}
	th := e.Theme
	word, detail, action, route := i18n.T("Oni is off"), i18n.T("Nothing can answer a chat until it is on."), i18n.T("Turn Oni on"), "overview"
	if blocked == noHarness {
		word, action, route = i18n.T("No harness is ready"), i18n.T("Connect a harness"), "harnesses"
		detail = i18n.T("Connect one, or install the program it needs, and it can hold a chat.")
		for _, harness := range harnesses {
			if harness.AcpNote != "" {
				detail = harness.AcpNote
				break
			}
		}
	}
	r.act.Kind, r.act.Small, r.act.Label = kit.PlaqueTonal, true, action
	if r.act.Clicked(gtx) && e.OpenOni != nil {
		e.OpenOni(route)
	}
	return widgets.NotchedSlab(gtx, th, palette.Attention, th.Sp.S3, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(kit.Text(th.Theme, th.T.Label, th.R.Fg, word)),
					layout.Rigid(kit.Text(th.Theme, th.T.Detail, th.R.Fg2, detail)),
				)
			}),
			layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return r.act.Layout(gtx, th.Theme) }),
		)
	})
}

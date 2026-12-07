package harnesses

import (
	"strings"

	"gioui.org/layout"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"

	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

// acpView is the Chats section of the work pane.
type acpView struct {
	edit widgets.Opener
}

// speaksACP is whether a record says how to start the harness over the
// Agent Client Protocol.
func speaksACP(h wire.Harness) bool {
	return strings.TrimSpace(h.AcpCommand) != "" || len(h.AcpArgs) > 0
}

// acpProgram is the command line Oni runs for chats, as the record gives it.
func acpProgram(h wire.Harness) string {
	program := strings.TrimSpace(h.AcpCommand)
	if program == "" {
		program = h.Command
	}
	return strings.TrimSpace(program + " " + strings.Join(h.AcpArgs, " "))
}

// acpWords is the readiness of a harness for chats in one plain line.
func acpWords(h wire.Harness) string {
	switch {
	case !speaksACP(h):
		return i18n.T("Not set up. Give it an ACP command or arguments to chat with it through Oni.")
	case h.AcpReady:
		return i18n.T("Ready. Chats with it run in Oni and go on when the window closes.")
	}
	return i18n.T("Not ready.")
}

// chatCount reads how many chats each harness holds. A daemon that cannot
// say leaves the row out.
func (p *Page) chatCount(store *conn.Store) {
	if p.chatsReading {
		return
	}
	p.chatsReading = true
	conn.Call(store, wire.OpChatList, wire.ChatListArgs{Limit: 200}, func(list wire.ChatListResult, err error) {
		p.chatsReading = false
		if err != nil {
			p.chats = nil
			return
		}
		counts := map[string]int{}
		for _, chat := range list.Sessions {
			counts[chat.Harness]++
		}
		p.chats = counts
	})
}

func (p *Page) layoutAcp(gtx layout.Context, env *pages.Env, h wire.Harness) layout.Dimensions {
	th, v := env.Th, &p.work.acp
	if v.edit.Clicked(gtx) {
		p.add.edit(&v.edit.Clickable, h.HarnessRecord)
		widgets.Grow(gtx, &p.add.dialog, v.edit.Anchor())
	}
	ink := th.R.Fg
	if !h.AcpReady {
		ink = th.R.Fg2
	}
	rows := []fact{{i18n.T("Protocol"), prose(th, th.T.Body, ink, acpWords(h))}}
	if speaksACP(h) {
		rows = append(rows, fact{i18n.T("Starts as"), line(th, mono(th, 12), th.R.Fg, acpProgram(h))})
		if len(h.AcpEnv) > 0 {
			rows = append(rows, fact{i18n.T("Environment"), line(th, mono(th, 12), th.R.Fg, strings.Join(h.AcpEnv, "  "))})
		}
		asks := i18n.T("One-shot run, as the recipe in Advanced says")
		if h.RunACP {
			asks = i18n.T("Over ACP too")
		}
		rows = append(rows, fact{i18n.T("Asks"), line(th, th.T.Body, th.R.Fg, asks)})
	}
	if n, ok := p.chats[h.ID]; ok {
		words := i18n.T("No chats yet")
		if n == 1 {
			words = i18n.T("1 chat")
		} else if n > 1 {
			words = i18n.Tf("%d chats", n)
		}
		rows = append(rows, fact{i18n.T("Chats"), line(th, th.T.Body, th.R.Fg, words)})
	}
	var note layout.Widget
	if h.AcpNote != "" && !h.AcpReady {
		note = func(gtx layout.Context) layout.Dimensions {
			return column(gtx, gap(th.Sp.S3), callout(th, palette.Attention, h.AcpNote))
		}
	}
	v.edit.Kind, v.edit.Label = kit.PlaqueTonal, i18n.T("Edit ACP settings")
	return column(gtx,
		facts(th, rows...), note, gap(th.Sp.S3),
		func(gtx layout.Context) layout.Dimensions { return v.edit.Layout(gtx, th) },
	)
}

package chats

import (
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/protocol"
)

// renameDialog names a chat; the header's title and a row's menu open it.
type renameDialog struct {
	id         string
	dialog     kit.Dialog
	field      kit.TextField
	do, cancel kit.Plaque
}

func (d *renameDialog) open(info protocol.SessionInfo) {
	d.id, d.dialog.Open = info.ID, true
	d.field.SetText(info.Title)
	d.field.Editor.Submit = true
}

func (d *renameDialog) layout(gtx layout.Context, e *env.Env) {
	if d.id == "" {
		return
	}
	submitted := false
	for {
		event, ok := d.field.Editor.Update(gtx)
		if !ok {
			break
		}
		if _, ok := event.(widget.SubmitEvent); ok {
			submitted = true
		}
	}
	d.field.Label = i18n.T("Name")
	d.do.Kind, d.do.Label = kit.PlaqueGold, i18n.T("Rename")
	d.cancel.Kind, d.cancel.Label = kit.PlaqueQuiet, i18n.T("Cancel")
	title := strings.TrimSpace(d.field.Text())
	if (d.do.Clicked(gtx) || submitted) && title != "" {
		e.Call(protocol.MSessionRename, protocol.RenameParams{ID: d.id, Title: title}, new(protocol.SessionInfo), e.Report)
		d.dialog.Dismiss(gtx)
	}
	if d.cancel.Clicked(gtx) {
		d.dialog.Dismiss(gtx)
	}
	d.dialog.Layout(gtx, e.Theme.Theme, i18n.T("Rename chat"),
		func(gtx layout.Context) layout.Dimensions { return d.field.Layout(gtx, e.Theme.Theme) },
		func(gtx layout.Context) layout.Dimensions { return d.cancel.Layout(gtx, e.Theme.Theme) },
		func(gtx layout.Context) layout.Dimensions { return d.do.Layout(gtx, e.Theme.Theme) },
	)
	if d.dialog.Closed() {
		d.id = ""
	}
}

// keepDialog asks before a temporary chat is kept: its copy goes to the list
// and Ryoni still learns nothing from it.
type keepDialog struct {
	info    protocol.SessionInfo
	confirm kit.Confirm
}

func (d *keepDialog) open(info protocol.SessionInfo) {
	d.info, d.confirm.Dialog.Open = info, true
}

func (d *keepDialog) layout(gtx layout.Context, e *env.Env, p *Page) {
	if d.info.ID == "" {
		return
	}
	body := i18n.T("It moves to your chats. Ryoni still won't learn from it.")
	if d.confirm.Layout(gtx, e.Theme.Theme, i18n.T("Keep this conversation?"), body, i18n.T("Keep"), "") {
		temporary := d.info.ID
		e.KeepTemporary(d.info, func(kept protocol.SessionInfo) {
			p.kept = temporary
			e.Attach(kept.ID, func(error) {})
			e.Navigate(protocol.TabAgent, kept.ID)
			e.Notify(i18n.T("Kept in your chats."))
		})
	}
	if d.confirm.Closed() {
		d.info = protocol.SessionInfo{}
	}
}

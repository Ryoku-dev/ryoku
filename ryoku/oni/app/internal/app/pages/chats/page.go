// Package chats is the Chat place: one list of every chat (questions for
// this machine and work in a folder alike), grouped Needs you, Running and
// Earlier, children nested under the chat that started them; the chat open
// beside it; a new chat's sentence, "Ask [harness] to work in [folder]"; and
// the right panel with the chat's changes and its family.
//
// A chat is bound to its harness and folder once it begins, so those stand
// locked in its header and the composer keeps only what changes turn to
// turn: the model and the mode.
package chats

import (
	"time"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/chat"
	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/pages/chatpanel"
	"ryoku/oni/app/internal/app/pages/projects/workview"
	"ryoku/oni/app/internal/protocol"
)

// Page is the Chat place.
type Page struct {
	selected string
	// the chat we were told to open, until the list has heard of it
	opening string
	// the frame shows the list in its own pane this frame
	listShown bool

	list     chatList
	strip    strip
	view     chat.View
	composer chat.Composer
	controls composerControls
	header   header
	start    newChat
	links    links
	drop     dropTarget
	panel    chatpanel.Panel
	branch   workview.BranchMenu
	where    checkouts
	rename   renameDialog
	keep     keepDialog
	rise     look.Rise
	// the panel was open last frame, so it reads its changes when it opens
	panelWas bool

	// what was typed in a chat and not sent, kept while another one is open
	drafts map[string]chat.Draft
	// the memory lines the stream unfolds, and their popover
	lines env.MemoryLines

	// the next chat is a temporary one: never saved or learned from, gone when closed
	temporary env.Temporary
	// the first-run card on the new chat, until memory has been answered
	first firstRun
	// a temporary chat that was kept: its copy is in the list, so it ends without a word
	kept string
}

// New makes the place.
func New() *Page { return &Page{} }

// Select opens a chat, or the new chat when id is empty.
func (p *Page) Select(e *env.Env, id string) {
	p.composer.Focus()
	if p.selected == id {
		return
	}
	p.leave(e)
	p.keepDraft(id)
	p.selected, p.opening = id, id
	if id == "" {
		return
	}
	e.Attach(id, func(err error) {
		if err != nil {
			if p.opening == id {
				p.opening = ""
			}
			e.Notify(err.Error())
			return
		}
		// opening a chat counts as reading it
		e.Call(protocol.MSessionRead, protocol.SessionRef{ID: id}, new(protocol.Empty), nil)
	})
}

// leaving a temporary chat ends it, opening another or a new one alike
func (p *Page) leave(e *env.Env) {
	if info, ok := e.Snapshot().Sessions[p.selected]; ok && info.Temporary {
		e.EndTemporary(info.ID, info.ID != p.kept)
	}
}

func (p *Page) keepDraft(next string) {
	if p.drafts == nil {
		p.drafts = make(map[string]chat.Draft)
	}
	p.drafts[p.selected] = p.composer.Draft()
	p.composer.SetDraft(p.drafts[next])
	delete(p.drafts, next)
}

// New opens the new chat, an ordinary one.
func (p *Page) New(e *env.Env) {
	p.temporary.On = false
	e.Navigate(protocol.TabAgent, "")
	p.composer.Focus()
}

// pressTemporary is Ctrl Shift N and the control on the new chat: the switch
// stands on a new chat, and from an open chat it starts a new temporary one.
func (p *Page) pressTemporary(e *env.Env) {
	p.composer.Focus()
	if p.selected == "" && !p.start.starting {
		p.temporary.On = !p.temporary.On
		return
	}
	p.temporary.On = true
	e.Navigate(protocol.TabAgent, "")
}

// NewLabel names the rail's key action here.
func (p *Page) NewLabel() string { return i18n.T("New chat") }

// NeedsYou counts the families that wait on the reader.
func (p *Page) NeedsYou(e *env.Env) int {
	return buildTree(e.Snapshot(), nil).counts[groupNeeds]
}

// Hidden is told the place left the screen.
func (p *Page) Hidden(e *env.Env) { p.composer.CancelAskTools() }

// WritingRequest is the writing check the composer waits on, for the window to cancel as it closes.
func (p *Page) WritingRequest() string { return p.composer.WritingRequest() }

// FocusHome is where the keyboard belongs here: the composer.
func (p *Page) FocusHome() any { return p.composer.FocusTag() }

// SearchAtRest says a slash may open search: nothing is typed.
func (p *Page) SearchAtRest() bool { return !p.composer.HasText() }

// ListShown is told whether the frame stands the list in its own pane.
func (p *Page) ListShown(shown bool) { p.listShown = shown }

// HasPanel says an open chat offers the right panel.
func (p *Page) HasPanel(e *env.Env) bool {
	_, ok := e.Snapshot().Sessions[p.selected]
	return ok
}

// PanelWidth is the right panel's width.
func (p *Page) PanelWidth() unit.Dp { return chatpanel.Width }

// Panel draws the right panel.
func (p *Page) Panel(gtx layout.Context, e *env.Env) layout.Dimensions {
	snapshot := e.Snapshot()
	info, ok := snapshot.Sessions[p.selected]
	if !ok {
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	located := p.where.of(e, folderOf(info))
	in := chatpanel.Input{Sections: p.familySections(e, snapshot, info)}
	if located.ok {
		in.Folder = located.result.Worktree.Path
		for _, checkout := range located.result.Worktrees {
			if checkout.Main {
				in.Base = checkout.Branch
			}
		}
	}
	dims := p.panel.Layout(gtx, e, in)
	for _, event := range p.panel.Events() {
		switch event.Kind {
		case chatpanel.EventOpen:
			e.Navigate(protocol.TabAgent, event.ID)
		case chatpanel.EventStop:
			e.Call(protocol.MSessionCancel, protocol.SessionRef{ID: event.ID}, new(protocol.Empty), e.Report)
		case chatpanel.EventUnlink:
			p.links.remove(info.ID, event.ID)
		case chatpanel.EventClose:
			e.TogglePanel()
		case chatpanel.EventSend:
			p.sendComments(e, info.ID, event)
		}
	}
	return dims
}

// Overlay draws the dialogs the place owns.
func (p *Page) Overlay(gtx layout.Context, e *env.Env) bool {
	p.rename.layout(gtx, e)
	p.keep.layout(gtx, e, p)
	return look.AnyOpen(&p.rename.dialog, &p.keep.confirm.Dialog)
}

// Content draws the open chat, or the new chat.
func (p *Page) Content(gtx layout.Context, e *env.Env) layout.Dimensions {
	snapshot := e.Snapshot()
	info, known := snapshot.Sessions[p.selected]
	if known {
		p.opening = ""
	} else if p.selected != "" && p.opening != p.selected {
		// it went away, so the place goes back to a new chat
		p.selected = ""
		e.Navigate(protocol.TabAgent, "")
	}
	if p.temporary.Pressed(gtx) {
		p.pressTemporary(e)
	}
	if e.PanelOpen && !p.panelWas {
		p.panel.Shown()
	}
	p.panelWas = e.PanelOpen
	return p.strip.around(gtx, e, p, func(gtx layout.Context) layout.Dimensions {
		return p.rise.Layout(gtx, e.Theme, p.selected, 14, func(gtx layout.Context) layout.Dimensions {
			if !known {
				return p.start.layout(gtx, e, p)
			}
			return p.layoutChat(gtx, e, info)
		})
	})
}

// a menu item of a row or the header
var menuItems = []kit.MenuItem{
	{Icon: look.Icon.Rename, Label: i18n.T("Rename")},
	{Icon: look.Icon.Fork, Label: i18n.T("Fork from the last answer")},
	{Icon: look.Icon.Link, Label: i18n.T("Add to the open chat")},
	{Icon: look.Icon.Stop, Label: i18n.T("Stop")},
	{Divider: true},
	{Icon: look.Icon.Delete, Label: i18n.T("Delete"), Danger: true},
}

const (
	menuRename = iota
	menuFork
	menuLink
	menuStop
	_
	menuDelete
)

// act runs a menu item on a chat.
func (p *Page) act(e *env.Env, info protocol.SessionInfo, item int) {
	switch item {
	case menuRename:
		p.rename.open(info)
	case menuFork:
		p.fork(e, info.ID, 0, 0)
	case menuLink:
		p.links.add(e, p.selected, info.ID)
	case menuStop:
		e.Call(protocol.MSessionCancel, protocol.SessionRef{ID: info.ID}, new(protocol.Empty), e.Report)
	case menuDelete:
		p.delete(e, info)
	}
}

// fork copies a chat up to a finished turn into a new chat, which opens at once
func (p *Page) fork(e *env.Env, id string, seq int64, turn int) {
	var forked protocol.SessionInfo
	e.Call(protocol.MSessionFork, protocol.ForkParams{ID: id, Seq: seq}, &forked, func(err error) {
		if err != nil {
			e.Notify(err.Error())
			return
		}
		e.Attach(forked.ID, func(error) {})
		e.Navigate(protocol.TabAgent, forked.ID)
		switch {
		case forked.ForkMode == protocol.ForkRecap:
			e.Notify(i18n.T("Forked with a summary: the harness could not copy the chat exactly here."))
		case turn > 0:
			e.Notify(i18n.Tf("Forked at turn %d, an exact copy.", turn))
		}
	})
}

// UndoHold is how long a deleted chat waits for Undo before it goes.
var UndoHold = 6 * time.Second

// delete takes the chat away with Undo for a moment instead of a dialog; the
// chat is only deleted once the moment passed, and what it taught memory goes
// with it.
func (p *Page) delete(e *env.Env, info protocol.SessionInfo) {
	if p.selected == info.ID {
		e.Navigate(protocol.TabAgent, "")
	}
	p.list.hide(info.ID)
	undone := false
	e.NotifyAction(i18n.Tf("Deleted «%s»", chatTitle(info)), i18n.T("Undo"), func() {
		undone = true
		p.list.unhide(info.ID)
	})
	after(e, UndoHold, func() {
		if undone {
			return
		}
		p.forget(e, info.ID, func() {
			e.Call(protocol.MSessionDelete, protocol.SessionRef{ID: info.ID}, new(protocol.Empty), func(err error) {
				p.list.unhide(info.ID)
				e.Report(err)
			})
		})
	})
}

// forget takes back what the chat taught memory, then goes on: what was
// learned goes first, so a chat that is gone leaves nothing it taught behind.
func (p *Page) forget(e *env.Env, id string, then func()) {
	if e.Snapshot().Memory == nil {
		then()
		return
	}
	e.ListMemory(protocol.MemoryListParams{Session: id, Limit: forgetLimit}, func(result protocol.MemoryListResult, err error) {
		if err != nil || len(result.Memories) == 0 {
			then()
			return
		}
		ids := make([]string, len(result.Memories))
		for index, memory := range result.Memories {
			ids[index] = memory.ID
		}
		e.ChangeMemory(protocol.MMemoryForget, protocol.MemoryForgetParams{IDs: ids}, func(_ protocol.MemoryChange, err error) {
			if err != nil {
				e.Report(err)
				// the chat stays: deleting it now would leave what it taught behind
				p.list.unhide(id)
				return
			}
			then()
		})
	})
}

// sendComments gives the chat the review comments written on its diff as one
// message, the way a typed prompt goes: queued while a turn runs.
func (p *Page) sendComments(e *env.Env, id string, event chatpanel.Event) {
	attached, open := e.Snapshot().Attached[id]
	if !open {
		e.Notify(i18n.T("Open the chat before sending comments to it."))
		return
	}
	busy := attached.Model.Busy() && !onlyAsked(attached.Model)
	e.Submit(id, busy, chat.Submission{Text: event.Text})
	p.panel.Sent(event.ID)
}

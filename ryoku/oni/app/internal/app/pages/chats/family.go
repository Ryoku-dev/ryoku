package chats

import (
	"slices"
	"strings"

	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/pages/chatpanel"
	"ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/protocol"
)

// familySections are the right panel's Chats tab: the chat that started this
// one, this chat, the chats beside it, its children, its forks, and the chats
// linked into it, both those already sent with a message and those waiting
// in the composer.
func (p *Page) familySections(e *env.Env, snapshot state.Snapshot, info protocol.SessionInfo) []chatpanel.Section {
	f, ok := familyOf(snapshot, info.ID)
	if !ok {
		return nil
	}
	row := func(other protocol.SessionInfo) chatpanel.Row {
		kind := tileOf(snapshot, other)
		facts := rowFacts(e, snapshot, other)
		if word, _ := stateTag(snapshot, other); word != "" {
			facts += "  ·  " + strings.ToLower(word)
		}
		return chatpanel.Row{ID: other.ID, Title: chatTitle(other), Facts: facts, Icon: kind.icon(), Tone: kind.tone()}
	}
	var sections []chatpanel.Section
	if f.parent != nil {
		sections = append(sections, chatpanel.Section{Title: i18n.T("Started by"), Rows: []chatpanel.Row{row(*f.parent)}})
	}
	self := row(f.self)
	self.Current = true
	sections = append(sections, chatpanel.Section{Title: i18n.T("This chat"), Rows: []chatpanel.Row{self}})
	if f.parent != nil {
		sections = append(sections, rowsSection(i18n.T("Siblings"), i18n.T("None. The chat that started this one started no other."), f.siblings, row, false))
	}
	sections = append(sections,
		rowsSection(i18n.T("Started by this chat"), i18n.T("None. The harness here may start chats of its own, with your yes."), f.children, row, true),
		rowsSection(i18n.T("Forks of this chat"), i18n.T("None. Fork from any finished answer."), f.forks, row, false),
	)
	linked := p.linkedInto(snapshot, info)
	var rows []chatpanel.Row
	for _, id := range linked {
		other, ok := snapshot.Sessions[id]
		if !ok {
			continue
		}
		r := row(other)
		r.Icon, r.Unlink = look.Icon.Link, slices.Contains(p.links.of(info.ID), id)
		if r.Unlink {
			r.Facts = i18n.T("Goes with your next message") + "  ·  " + linkDetail(snapshot, other)
		} else {
			r.Facts = i18n.T("Linked") + "  ·  " + linkDetail(snapshot, other)
		}
		rows = append(rows, r)
	}
	sections = append(sections, chatpanel.Section{Title: i18n.T("Linked into this chat"), Empty: i18n.T("None. Drag a chat onto the composer, or type @."), Rows: rows})
	return sections
}

func rowsSection(title, empty string, list []protocol.SessionInfo, row func(protocol.SessionInfo) chatpanel.Row, stoppable bool) chatpanel.Section {
	section := chatpanel.Section{Title: title, Empty: empty}
	for _, other := range list {
		r := row(other)
		r.Stop = stoppable && busy(other)
		section.Rows = append(section.Rows, r)
	}
	return section
}

// linkedInto are the chats sent with this chat's messages and those waiting in its composer.
func (p *Page) linkedInto(snapshot state.Snapshot, info protocol.SessionInfo) []string {
	var ids []string
	if attached, ok := snapshot.Attached[info.ID]; ok {
		ids = attached.Model.Linked()
	}
	for _, id := range p.links.of(info.ID) {
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids
}

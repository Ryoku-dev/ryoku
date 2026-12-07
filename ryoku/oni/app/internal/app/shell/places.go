package shell

import (
	"slices"
	"strings"

	"gioui.org/widget"

	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	settingspage "ryoku/oni/app/internal/app/pages/settings"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/protocol"
)

// railPlace is one destination of the rail: a place a person goes to, which
// may hold several pages as its tabs. Settings stands at the rail's foot.
type railPlace uint8

const (
	placeChat railPlace = iota
	placeInbox
	placeWork
	placeTeams
	placeOni
	placeSettings
	placeCount
)

// railPlaces are the destinations above the foot, in the rail's order; Ctrl
// 1 to 5 reach them.
var railPlaces = [...]railPlace{placeChat, placeInbox, placeWork, placeTeams, placeOni}

func (place railPlace) label() string {
	switch place {
	case placeChat:
		return i18n.T("Chat")
	case placeInbox:
		return i18n.T("Inbox")
	case placeWork:
		return i18n.T("Work")
	case placeTeams:
		return i18n.T("Teams")
	case placeOni:
		return i18n.T("Oni")
	}
	return i18n.T("Settings")
}

// the place's glyph at rest and while it is the current one, or the sign set
// in type in its place
func (place railPlace) glyph(current bool) (*widget.Icon, string) {
	pick := func(rest, fill *widget.Icon) *widget.Icon {
		if current {
			return fill
		}
		return rest
	}
	switch place {
	case placeChat:
		return pick(look.Icon.Ask, look.IconFill.Ask), ""
	case placeInbox:
		return pick(look.Icon.Inbox, look.IconFill.Inbox), ""
	case placeWork:
		return pick(look.Icon.FolderOpen, look.IconFill.Projects), ""
	case placeTeams:
		return pick(look.Icon.Teams, look.IconFill.Teams), ""
	case placeOni:
		return look.Icon.Oni, look.OniSign
	}
	return pick(look.Icon.Settings, look.IconFill.Settings), ""
}

func (place railPlace) shortcut() string {
	switch place {
	case placeChat:
		return "Ctrl 1"
	case placeInbox:
		return "Ctrl 2"
	case placeWork:
		return "Ctrl 3"
	case placeTeams:
		return "Ctrl 4"
	case placeOni:
		return "Ctrl 5"
	}
	return "Ctrl ,"
}

// placeTab is one page of a place, as its tab names it.
type placeTab struct {
	tab   string
	oni   string
	label string
}

// tabs are the pages a place holds as its tabs; a place of one page has none.
func (place railPlace) tabs() []placeTab {
	switch place {
	case placeWork:
		return []placeTab{{tab: protocol.TabProjects, label: i18n.T("Projects")}, {tab: protocol.TabIndex, label: i18n.T("Index")}}
	case placeTeams:
		return []placeTab{
			{tab: protocol.TabTeams, label: i18n.T("Teams")},
			{tab: protocol.TabWork, label: i18n.T("Tasks")},
			{tab: protocol.TabRoutines, label: i18n.T("Routines")},
			{tab: protocol.TabDreams, label: i18n.T("Dreams")},
			{tab: protocol.TabActivity, label: i18n.T("Ledger")},
		}
	case placeOni:
		return []placeTab{
			{tab: env.TabOni, oni: pages.Overview, label: i18n.T("Overview")},
			{tab: env.TabOni, oni: pages.Activity, label: i18n.T("Activity")},
		}
	}
	return nil
}

// the place's own tab for a page, by its place in tabs; -1 when it has none
func (place railPlace) tabIndex(at Place) int {
	oni := oniPage(at.Oni)
	return slices.IndexFunc(place.tabs(), func(tab placeTab) bool {
		return tab.tab == at.Tab && (tab.oni == "" || tab.oni == oni)
	})
}

// the first page a place opens on before the reader went anywhere in it
func (place railPlace) home() Place {
	switch place {
	case placeChat:
		return Place{Tab: protocol.TabAgent}
	case placeInbox:
		return Place{Tab: protocol.TabInbox}
	case placeWork:
		return Place{Tab: protocol.TabProjects}
	case placeTeams:
		return Place{Tab: protocol.TabTeams}
	case placeOni:
		return Place{Tab: env.TabOni, Oni: pages.Overview}
	}
	return Place{Tab: protocol.TabSettings}
}

// newAction names the one key action of a place, the rail's button over its
// destinations; empty where the place has none, and its slot then stays.
func (place railPlace) newAction() string {
	switch place {
	case placeChat:
		return i18n.T("New chat")
	case placeWork:
		return i18n.T("New project")
	case placeTeams:
		return i18n.T("New team")
	}
	return ""
}

// oniPage is the Oni page a route of the area names, its first part.
func oniPage(route string) string {
	page, _, _ := strings.Cut(strings.Trim(route, "/"), "/")
	return page
}

// settingsOni says whether an Oni route is one of the area's setting pages:
// they stand under Settings, Oni keeps its Overview and Activity.
func settingsOni(route string) bool {
	page := oniPage(route)
	switch page {
	case pages.Harnesses, pages.Models, pages.Kura, pages.Knowledge:
		return true
	case pages.Approvals:
		// waiting approvals are the Inbox's; the rules and grants are settings
		return strings.Contains(strings.Trim(route, "/"), "/")
	}
	return false
}

// placeOf is the rail destination a page belongs to.
func placeOf(at Place) railPlace {
	switch at.Tab {
	case protocol.TabAsk, protocol.TabAgent:
		return placeChat
	case protocol.TabInbox:
		return placeInbox
	case protocol.TabProjects, protocol.TabIndex:
		return placeWork
	case protocol.TabTeams, protocol.TabWork, protocol.TabRoutines, protocol.TabDreams, protocol.TabActivity:
		return placeTeams
	case env.TabOni:
		if settingsOni(at.Oni) {
			return placeSettings
		}
		return placeOni
	}
	return placeSettings
}

// listedTabs are the pages that keep a list of what they open beside it.
var listedTabs = []string{protocol.TabAsk, protocol.TabAgent, protocol.TabProjects, protocol.TabIndex, protocol.TabTeams, protocol.TabDreams}

func listedTab(tab string) bool { return slices.Contains(listedTabs, tab) }

// listTitle names a page's list over it.
func listTitle(tab string) string {
	switch tab {
	case protocol.TabAsk, protocol.TabAgent:
		return i18n.T("Chats")
	}
	return look.Title(tab)
}

// pageAction is a page as search offers it: its name, where it stands and
// how it is reached.
func (s *uiShell) pageActions() []paletteAction {
	page := i18n.T("Page")
	action := func(place railPlace, label string, icon *widget.Icon, run func()) paletteAction {
		crumb := place.label()
		if label != crumb {
			crumb = look.Crumb(place.label(), label)
		}
		return paletteAction{icon: icon, label: label, kind: page, group: place.label(), crumb: crumb, run: run}
	}
	actions := []paletteAction{
		action(placeChat, i18n.T("Chats"), look.Icon.Agents, func() { s.navigate(protocol.TabAgent, "") }),
		action(placeChat, i18n.T("Ask"), look.Icon.Ask, func() { s.navigate(protocol.TabAsk, "") }),
		action(placeInbox, placeInbox.label(), look.Icon.Inbox, func() { s.openPlace(placeInbox) }),
	}
	for _, place := range []railPlace{placeWork, placeTeams, placeOni} {
		for _, tab := range place.tabs() {
			tab := tab
			icon, _ := place.glyph(false)
			actions = append(actions, action(place, tab.label, icon, func() { s.openTab(tab) }))
		}
	}
	actions = append(actions, action(placeSettings, placeSettings.label(), look.Icon.Settings, func() { s.openSettings("") }))
	for _, row := range settingspage.Rows() {
		id := row.ID
		actions = append(actions, action(placeSettings, row.Label, row.Icon, func() { s.openSettings(id) }))
	}
	return actions
}

// openTab opens one tab of a place.
func (s *uiShell) openTab(tab placeTab) {
	if tab.oni != "" {
		s.openOni(tab.oni)
		return
	}
	s.openDestination(tab.tab)
}

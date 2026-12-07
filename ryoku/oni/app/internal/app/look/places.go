package look

import (
	"strings"

	"ryoku-i18n"

	"ryoku/oni/app/internal/protocol"
)

type SheetPage struct {
	Where string
	Facts []string
}

func Title(tab string) string {
	switch tab {
	case protocol.TabAsk:
		return i18n.T("Ask")
	case protocol.TabAgent:
		return i18n.T("Agents")
	case protocol.TabProjects:
		return i18n.T("Projects")
	case protocol.TabIndex:
		return i18n.T("Index")
	case protocol.TabInbox:
		return i18n.T("Inbox")
	case protocol.TabTeams:
		return i18n.T("Teams")
	case protocol.TabDreams:
		return i18n.T("Dreams")
	case protocol.TabWork:
		return i18n.T("Work")
	case protocol.TabRoutines:
		return i18n.T("Routines")
	case protocol.TabVault:
		return i18n.T("Vault")
	case protocol.TabActivity:
		return i18n.T("Activity")
	case protocol.TabMemory:
		return i18n.T("Memory")
	case protocol.TabLearning:
		return i18n.T("Learning")
	case protocol.TabSettings:
		return i18n.T("Settings")
	}
	return ""
}

func PageFor(tab string) SheetPage { return SheetPage{Where: Title(tab)} }

func PartPage(tab string, _ int, name, _ string) SheetPage {
	return SheetPage{Where: Where(Title(tab), name)}
}

func ProjectView(view string) (n int, name, gloss string) {
	switch view {
	case "overview":
		return 1, i18n.T("Overview"), ""
	case "graph":
		return 2, i18n.T("Graph"), ""
	case "changes":
		return 3, i18n.T("Changes"), ""
	case "tasks":
		return 4, i18n.T("Tasks"), ""
	case "activity":
		return 5, i18n.T("Activity"), ""
	}
	return 0, "", ""
}

// Where joins the parts of a place, "Projects › Graph"; empty parts are left out.
func Where(parts ...string) string { return Crumb(parts...) }

// Crumb joins the parts of a path to a place, "Projects › hyperion › Graph";
// empty parts are left out.
func Crumb(parts ...string) string {
	kept, only := 0, ""
	for _, part := range parts {
		if part != "" {
			kept++
			only = part
		}
	}
	switch kept {
	case 0:
		return ""
	case 1:
		return only
	}
	var joined strings.Builder
	for _, part := range parts {
		if part == "" {
			continue
		}
		if joined.Len() > 0 {
			joined.WriteString(" › ")
		}
		joined.WriteString(part)
	}
	return joined.String()
}

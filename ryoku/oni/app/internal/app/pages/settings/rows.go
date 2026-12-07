package settings

import (
	"slices"
	"strings"

	"gioui.org/widget"

	"ryoku-i18n"

	"ryoku/oni/app/internal/app/look"
)

// Groups of the index, in the order they stand.
const (
	GroupConnections = iota
	GroupKnows
	GroupApp
	groupCount
)

// GroupTitle names a group of the index.
func GroupTitle(group int) string {
	switch group {
	case GroupConnections:
		return i18n.T("Connections")
	case GroupKnows:
		return i18n.T("What Ryoni knows")
	}
	return i18n.T("App")
}

// Part is one page of a row: a tab of the row's page when it has more than
// one. Route is where it stands: "settings/<section>" for a section this
// page draws, "oni/<page>[/<sub>]" for one of Oni's pages, "memory" or
// "learning" for the window's own pages.
type Part struct {
	Label string
	Route string
}

// Row is one line of the index: one thing to connect or to set, the page it
// opens and the words a search finds it by.
type Row struct {
	ID       string
	Label    string
	Hint     string
	Icon     *widget.Icon
	Group    int
	Parts    []Part
	keywords string
}

// Rows are the index's lines in their order.
func Rows() []Row {
	return []Row{
		{
			ID: "harnesses", Label: i18n.T("Harnesses"), Hint: i18n.T("The programs that answer and do the work"), Icon: look.Icon.Agents, Group: GroupConnections,
			Parts: []Part{
				{i18n.T("Harnesses"), "oni/harnesses"},
				{i18n.T("Chats"), "settings/chats"},
				{i18n.T("Work"), "settings/work"},
				{i18n.T("Bots"), "settings/bots"},
				{i18n.T("Permissions"), "oni/approvals/rules"},
			},
			keywords: i18n.T("claude code oh my pi omp zed codex acp connect agents ask model default thinking effort plan first approvals asking notices idle stop mcp servers tools prompts library templates snippets resume history habits shell bots schedules runs pause wake keep budget spend hidden paths disk care rules grants shield permissions allow"),
		},
		{
			ID: "models", Label: i18n.T("Models and routing"), Hint: i18n.T("Which model answers, and the second choice when one fails"), Icon: look.Icon.Tune, Group: GroupConnections,
			Parts:    []Part{{i18n.T("Models and routing"), "oni/models"}},
			keywords: i18n.T("models providers routing gate keys local endpoint api ollama llama.cpp failover"),
		},
		{
			ID: "kura", Label: i18n.T("Kura"), Hint: i18n.T("Sealed store for keys and logins"), Icon: look.Icon.Key, Group: GroupConnections,
			Parts:    []Part{{i18n.T("Kura"), "oni/kura"}},
			keywords: i18n.T("keys secrets logins passwords vault unlock passphrase"),
		},
		{
			ID: "browser", Label: i18n.T("Browser"), Hint: i18n.T("The browser Oni drives, apart from yours"), Icon: look.Icon.Screen, Group: GroupConnections,
			Parts:    []Part{{i18n.T("Browser"), "oni/harnesses/browser"}},
			keywords: i18n.T("web pages browser use engine profile"),
		},
		{
			ID: "helper", Label: i18n.T("Oni Helper"), Hint: i18n.T("Acts on the text you select, and reads it aloud"), Icon: look.Icon.Helper, Group: GroupConnections,
			Parts:    []Part{{i18n.T("Oni Helper"), "oni/helper"}},
			keywords: i18n.T("selection selected text translate explain summarize rewrite grammar read aloud speak voice piper elevenlabs browser extension pill pins actions excerpts sites triple tap alt"),
		},
		{
			ID: "knowledge", Label: i18n.T("Knowledge"), Hint: i18n.T("Docs and folders Ryoni may search"), Icon: look.Icon.Skills, Group: GroupKnows,
			Parts: []Part{
				{i18n.T("Knowledge"), "oni/knowledge"},
				{i18n.T("Skills"), "settings/skills"},
				{i18n.T("Search"), "settings/search"},
			},
			keywords: i18n.T("knowledge docs folders sources skills built in sets specs plans designs reviews debugging tests search meaning semantic system index embeddings collections"),
		},
		{
			ID: "memory", Label: i18n.T("Memory"), Hint: i18n.T("What Ryoni remembers between chats"), Icon: look.Icon.Memory, Group: GroupKnows,
			Parts: []Part{
				{i18n.T("Memory"), "settings/memory"},
				{i18n.T("Notes"), "memory"},
			},
			keywords: i18n.T("memory remember forget notes temporary privacy Honcho Hindsight profile about me you name work traits answers"),
		},
		{
			ID: "learning", Label: i18n.T("Learning"), Hint: i18n.T("Let Ryoni suggest skills from how you work"), Icon: look.Icon.Thought, Group: GroupKnows,
			Parts: []Part{
				{i18n.T("Learning"), "learning"},
				{i18n.T("What it learns"), "settings/learn"},
			},
			keywords: i18n.T("learning skills decisions rules reports tools learn features"),
		},
		{
			ID: "appearance", Label: i18n.T("Appearance"), Hint: i18n.T("Design, colours and light or dark follow the desktop"), Icon: look.Icon.Show, Group: GroupApp,
			Parts:    []Part{{i18n.T("Appearance"), "settings/appearance"}},
			keywords: i18n.T("look style design lithic material adwaita fluent theme colours colors wallpaper dark light zoom keyboard keys shortcuts keybinds"),
		},
		{
			ID: "about", Label: i18n.T("About"), Hint: i18n.T("Version, credits, licences"), Icon: look.Icon.File, Group: GroupApp,
			Parts:    []Part{{i18n.T("About"), "settings/about"}},
			keywords: i18n.T("about version licence license credits gpl"),
		},
	}
}

// matches says whether every typed word starts a word of the row.
func (row Row) matches(query string) bool {
	words := strings.Fields(strings.ToLower(row.Label + " " + row.Hint + " " + row.keywords))
	for _, part := range row.Parts {
		words = append(words, strings.Fields(strings.ToLower(part.Label))...)
	}
	for _, typed := range strings.Fields(strings.ToLower(query)) {
		if !slices.ContainsFunc(words, func(word string) bool { return strings.HasPrefix(word, typed) }) {
			return false
		}
	}
	return true
}

// Locate finds the row and part a route stands in: the part with the
// route itself, else the one whose route the given one goes inside.
func Locate(route string) (Row, int, bool) {
	route = strings.Trim(route, "/")
	best, bestRow, bestPart := -1, Row{}, 0
	for _, row := range Rows() {
		for index, part := range row.Parts {
			switch {
			case route == part.Route:
				return row, index, true
			case strings.HasPrefix(route, part.Route+"/") && len(part.Route) > best:
				best, bestRow, bestPart = len(part.Route), row, index
			}
		}
	}
	return bestRow, bestPart, best >= 0
}

// aliases are the names older routes and links used for what moved.
var aliases = map[string]string{
	"keys": "appearance", "keyboard": "appearance",
	"ask": "chats", "agents": "chats", "agent": "chats",
	"index": "search", "features": "learn", "ryoni": "about",
	"providers": "models", "api": "models",
	"teams": "bots", "routines": "bots", "dreams": "bots", "ledger": "bots",
}

// Resolve reads a name a link or a route gives Settings: a row, one of this
// page's sections, or an older name for either. It returns the route to
// open, "settings" for the index when it knows none.
func Resolve(name string) string {
	name = strings.Trim(strings.TrimSpace(name), "/")
	if alias, ok := aliases[name]; ok {
		name = alias
	}
	if name == "" {
		return "settings"
	}
	for _, row := range Rows() {
		if row.ID == name {
			return row.Parts[0].Route
		}
	}
	all := sections()
	if slices.ContainsFunc(all[:], func(item section) bool { return item.name == name }) {
		return "settings/" + name
	}
	return "settings"
}

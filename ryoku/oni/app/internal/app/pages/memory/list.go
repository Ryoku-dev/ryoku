package memory

import (
	"image"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/pages/memoryui"
	"ryoku/oni/app/internal/protocol"
)

// one page of memory.list holds a whole list; the engine caps each memory at three lines
const listLimit = 1000

// what memory.list answered for the filter, the search and the sort shown, asked again whenever memory changes
type list struct {
	params   protocol.MemoryListParams
	revision uint64
	asked    bool
	asking   bool
	loaded   bool
	memories []protocol.Memory
}

func (l *list) ensure(e *env.Env, params protocol.MemoryListParams, revision uint64) {
	if l.asking || (l.asked && params == l.params && revision == l.revision) {
		return
	}
	l.params, l.revision, l.asked, l.asking = params, revision, true, true
	asked := params
	asked.Limit = listLimit
	e.ListMemory(asked, func(result protocol.MemoryListResult, err error) {
		if err != nil {
			l.asking = false
			e.Report(err)
			return
		}
		// a line the scanner blocked stands among the memories in use, so it can be read and forgotten
		if params.Status != "" {
			l.take(params, result.Memories)
			return
		}
		blocked := asked
		blocked.Status = protocol.MemoryBlocked
		e.ListMemory(blocked, func(more protocol.MemoryListResult, err error) {
			if err != nil {
				e.Report(err)
			}
			memories := append(result.Memories, more.Memories...)
			// under All what waits for you leads the list
			if params.Scope != "" {
				l.take(params, memories)
				return
			}
			waiting := asked
			waiting.Status = protocol.MemorySuggested
			e.ListMemory(waiting, func(suggested protocol.MemoryListResult, err error) {
				if err != nil {
					e.Report(err)
				}
				l.take(params, append(memories, suggested.Memories...))
			})
		})
	})
}

// an answer for a filter no longer shown is dropped, the next frame asks for the one that is
func (l *list) take(params protocol.MemoryListParams, memories []protocol.Memory) {
	l.asking = false
	if params == l.params {
		l.memories, l.loaded = memories, true
	}
}

var sorts = []string{protocol.MemorySortNewest, protocol.MemorySortOldest, protocol.MemorySortUsed, protocol.MemorySortUnused}

func sortLabels() []string {
	return []string{i18n.T("Newest"), i18n.T("Oldest"), i18n.T("Most used"), i18n.T("Least used")}
}

func filterLabel(filter string) string {
	switch filter {
	case env.MemoryAbout:
		return i18n.T("About you")
	case env.MemoryProjects:
		return i18n.T("Projects")
	case env.MemoryTeams:
		return i18n.T("Teams")
	case env.MemorySuggested:
		return i18n.T("Suggested")
	case env.MemoryReplaced:
		return i18n.T("Replaced")
	}
	return i18n.T("All")
}

func filterIndex(filter string) int {
	for index, known := range env.MemoryFilters {
		if known == filter {
			return index
		}
	}
	return 0
}

func filterCount(counts protocol.MemoryCounts, filter string) int {
	switch filter {
	case env.MemoryAbout:
		return counts.You
	case env.MemoryProjects:
		return counts.Projects
	case env.MemoryTeams:
		return counts.Teams
	case env.MemorySuggested:
		return counts.Suggested
	case env.MemoryReplaced:
		return counts.Replaced
	}
	return counts.All
}

// a run of rows under one header
type group struct {
	// the scope the run applies to; empty for what waits for you
	scope, title string
	memories     []protocol.Memory
}

// what waits for you leads, then the rows gather by scope, About you first; under Suggested and Replaced they stand as one run
func (p *Page) groups(status protocol.MemoryStatus) []group {
	memories := p.list.memories
	if p.place.Filter == env.MemorySuggested || p.place.Filter == env.MemoryReplaced {
		return []group{{memories: memories}}
	}
	waiting := group{title: i18n.T("Needs you")}
	order := memoryui.ScopeOptions(status.Scopes, "")
	var groups []group
	at := make(map[string]int)
	for _, scope := range order {
		at[scope.ID] = len(groups)
		groups = append(groups, group{scope: scope.ID, title: scope.Name})
	}
	for _, memory := range memories {
		if memory.Status == protocol.MemorySuggested {
			waiting.memories = append(waiting.memories, memory)
			continue
		}
		index, ok := at[memory.Scope]
		if !ok {
			at[memory.Scope] = len(groups)
			index = len(groups)
			groups = append(groups, group{scope: memory.Scope, title: memory.ScopeName})
		}
		groups[index].memories = append(groups[index].memories, memory)
	}
	shown := make([]group, 0, len(groups)+1)
	if len(waiting.memories) > 0 {
		shown = append(shown, waiting)
	}
	for _, group := range groups {
		if len(group.memories) > 0 {
			shown = append(shown, group)
		}
	}
	return shown
}

// the rows under their headers
func (p *Page) listItems(e *env.Env, status protocol.MemoryStatus) []layout.Widget {
	th := e.Theme
	if !p.list.loaded {
		return []layout.Widget{func(gtx layout.Context) layout.Dimensions { return look.SkeletonRows(gtx, th, 6, false) }}
	}
	groups := p.groups(status)
	if len(groups) == 0 || (len(groups) == 1 && len(groups[0].memories) == 0) {
		return []layout.Widget{func(gtx layout.Context) layout.Dimensions { return p.layoutListEmpty(gtx, e) }}
	}
	var items []layout.Widget
	var order []string
	for _, group := range groups {
		for _, memory := range group.memories {
			order = append(order, memory.ID)
		}
	}
	p.rows.Keep(order)
	if p.headers == nil {
		p.headers = make(map[string]*groupHeader)
	}
	for _, group := range groups {
		if group.title != "" {
			header := p.headers[group.scope]
			if header == nil {
				header = new(groupHeader)
				p.headers[group.scope] = header
			}
			items = append(items, func(gtx layout.Context) layout.Dimensions {
				return header.layout(gtx, e, p, group)
			})
		}
		// a run of suggestions comes from many scopes, so each row names its own
		showScope := group.scope == ""
		for _, memory := range group.memories {
			items = append(items, p.rowItem(e, status, memory, showScope, order))
		}
	}
	return items
}

func (p *Page) rowItem(e *env.Env, status protocol.MemoryStatus, memory protocol.Memory, showScope bool, order []string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			row := p.rows.Row(memory.ID)
			if p.focusRow == memory.ID {
				p.focusRow = ""
				row.Focus(gtx)
			}
			selected := p.selected == memory.ID && p.panel.sheet.IsOpen() && !p.panel.card
			dimensions, act := row.Layout(gtx, e, memory, memoryui.RowView{ShowScope: showScope, Selected: selected, Caps: status.Caps})
			switch act {
			case memoryui.RowSelect:
				p.selected = memory.ID
				p.panel.showMemory(e, memory)
			case memoryui.RowEdit:
				p.selected = memory.ID
				p.panel.showMemory(e, memory)
				if memory.Status == protocol.MemoryActive {
					p.panel.editor.Open(e, memory)
				}
			case memoryui.RowPrevious:
				p.step(e, order, memory.ID, -1)
			case memoryui.RowNext:
				p.step(e, order, memory.ID, 1)
			}
			return dimensions
		})
	}
}

// a group's header: its name and count, and a menu that shows only its scope or forgets it
type groupHeader struct {
	more kit.IconPlaque
	menu kit.Menu
}

func (h *groupHeader) layout(gtx layout.Context, e *env.Env, p *Page, group group) layout.Dimensions {
	th := e.Theme
	head := kit.GroupHeader(th.Theme, group.title, len(group.memories))
	if group.scope == "" {
		return head(gtx)
	}
	tag := &h.menu
	items := []kit.MenuItem{
		{Icon: look.Icon.Filter, Label: i18n.Tf("Show only %s", group.title)},
		{Icon: look.Icon.Delete, Label: i18n.Tf("Forget everything about %s", group.title), Danger: true},
	}
	if p.place.Scope == group.scope {
		items = items[1:]
	}
	if h.more.Clicked(gtx) {
		scope := group.scope
		side := gtx.Dp(tokens.SizeIconPlaqueSmall)
		anchor := e.Overlays.AnchorOf(&h.more.Click.Clickable, image.Pt(side, side))
		e.Overlays.Open(tag, anchor, look.Placement{}, func(gtx layout.Context) layout.Dimensions {
			dimensions := h.menu.Layout(gtx, th.Theme, items)
			if picked, ok := h.menu.Clicked(gtx); ok {
				e.Overlays.Close(tag)
				if len(items) == 2 && picked == 0 {
					p.showScope(e, scope)
				} else {
					p.forgetAll.Open(scope)
				}
			}
			return dimensions
		})
	}
	h.more.Kind, h.more.Small = kit.PlaqueQuiet, true
	h.more.Icon, h.more.Description = look.Icon.More, i18n.Tf("More for %s", group.title)
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.End}.Layout(gtx,
		layout.Flexed(1, head),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return h.more.Layout(gtx, th.Theme) }),
	)
}

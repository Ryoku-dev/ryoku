package shell

import (
	"slices"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	projectspage "ryoku/oni/app/internal/app/pages/projects"
	"ryoku/oni/app/internal/oni/host"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/protocol"
)

// keeps the results a list the eye can take in at once
const paletteLimit = 9

type paletteAction struct {
	icon  *widget.Icon
	label string
	kind  string
	run   func()
	group string
	crumb string
}
type commandPalette struct {
	search kit.Search
	list   paletteList
	cursor int
	query  string
	// what the list held while open, so it leaves with those and not with what an emptied field would give
	shown []paletteAction
	// last frame's focus and open state, so a change in either is seen once
	focused, open bool
}

// takes the keys that move through the results before the field's editor sees them
func (s *uiShell) syncPalette(gtx layout.Context, e *env.Env) {
	editor := &s.palette.search.Editor
	focused := gtx.Focused(editor)
	// closes on the router's escape or on focus leaving the field, either way the field empties
	if (s.palette.open && !s.router.PaletteOpen) || (s.router.PaletteOpen && !focused && s.palette.focused) {
		s.closePalette(gtx)
	}
	s.palette.focused, s.palette.open = focused, s.router.PaletteOpen
	if s.router.PaletteOpen {
		if !focused {
			s.palette.search.Focus(gtx)
		}
		s.handlePaletteKeys(gtx, e)
	}
	open := s.overlay.IsOpen(&s.palette)
	switch {
	case s.router.PaletteOpen && !open:
		s.openPalette(gtx, e)
	case !s.router.PaletteOpen && open:
		s.overlay.Close(&s.palette)
	}
}

func (s *uiShell) closePalette(gtx layout.Context) {
	s.router.PaletteOpen = false
	s.topBar.searchShown = false
	s.palette.search.SetText("")
	s.overlay.Close(&s.palette)
	// a press somewhere else already moved the keyboard there, only a field that still holds it gives it back
	if gtx.Focused(&s.palette.search.Editor) {
		gtx.Execute(key.FocusCmd{Tag: s.focusHome()})
	}
	gtx.Execute(op.InvalidateCmd{})
}

// nil when the page shown has no place the keyboard belongs
func (s *uiShell) focusHome() any {
	if homed, ok := s.page(s.router.Tab).(env.Homed); ok {
		return homed.FocusHome()
	}
	return nil
}

func (s *uiShell) openPalette(gtx layout.Context, e *env.Env) {
	content := func(gtx layout.Context) layout.Dimensions {
		if s.router.PaletteOpen {
			s.palette.shown = s.filteredPaletteActions(e)
		}
		actions := s.palette.shown
		s.palette.cursor = min(s.palette.cursor, max(0, len(actions)-1))
		dimensions, pressed, entered := s.palette.list.Layout(gtx, e.Theme, actions, s.palette.cursor, s.palette.query)
		if entered >= 0 {
			s.palette.cursor = entered
		}
		if pressed >= 0 {
			s.runPaletteAction(gtx, actions[pressed])
		}
		return dimensions
	}
	anchor := s.topBar.searchAnchor
	s.overlay.Open(&s.palette, anchor, look.Placement{
		Prefer: look.Below, Align: look.Start, Gap: 4, Width: gtx.Metric.PxToDp(anchor.Dx()), Passive: true, Frame: true,
	}, content)
}

func (s *uiShell) handlePaletteKeys(gtx layout.Context, e *env.Env) {
	if query := strings.TrimSpace(s.palette.search.Text()); query != s.palette.query {
		s.palette.query, s.palette.cursor = query, 0
	}
	editor := &s.palette.search.Editor
	filters := []event.Filter{
		key.Filter{Focus: editor, Name: key.NameUpArrow}, key.Filter{Focus: editor, Name: key.NameDownArrow},
		key.Filter{Focus: editor, Name: key.NameReturn}, key.Filter{Focus: editor, Name: key.NameEnter},
		key.Filter{Focus: editor, Name: key.NameEscape},
	}
	for {
		raw, ok := gtx.Event(filters...)
		if !ok {
			return
		}
		pressed, ok := raw.(key.Event)
		if !ok || pressed.State != key.Press {
			continue
		}
		actions := s.filteredPaletteActions(e)
		switch pressed.Name {
		case key.NameUpArrow:
			if len(actions) > 0 {
				s.palette.cursor = (s.palette.cursor + len(actions) - 1) % len(actions)
			}
		case key.NameDownArrow:
			if len(actions) > 0 {
				s.palette.cursor = (s.palette.cursor + 1) % len(actions)
			}
		case key.NameReturn, key.NameEnter:
			if s.palette.cursor < len(actions) {
				s.runPaletteAction(gtx, actions[s.palette.cursor])
			}
		case key.NameEscape:
			s.closePalette(gtx)
		}
	}
}

func (s *uiShell) runPaletteAction(gtx layout.Context, action paletteAction) {
	s.closePalette(gtx)
	action.run()
}

func (s *uiShell) filteredPaletteActions(e *env.Env) []paletteAction {
	query := strings.ToLower(strings.TrimSpace(s.palette.search.Text()))
	if query == "" {
		recent := titled(s.recentPlaces(e), i18n.T("Recent"))
		return append(recent, titled(s.commands(e)[:4], i18n.T("Commands"))...)
	}
	candidates := append(s.places(e), s.commands(e)...)
	filtered := make([]paletteAction, 0, paletteLimit)
	for _, action := range candidates {
		if len(filtered) == paletteLimit {
			break
		}
		if strings.Contains(strings.ToLower(action.label+" "+action.crumb+" "+action.kind), query) {
			if action.group == "" {
				action.group = action.kind
				if action.crumb != "" {
					action.group, _, _ = strings.Cut(action.crumb, " › ")
				}
			}
			filtered = append(filtered, action)
		}
	}
	if len(filtered) == 0 {
		nearby := s.recentPlaces(e)
		if len(nearby) == 0 {
			for _, item := range destinations() {
				if item.tab == s.router.Tab {
					continue
				}
				tab := item.tab
				nearby = append(nearby, paletteAction{icon: item.icon, label: item.label, kind: i18n.T("Page"),
					crumb: item.crumb(), run: func() { s.openDestination(tab) }})
				if len(nearby) == 4 {
					break
				}
			}
		}
		return titled(nearby, i18n.T("Nearby pages"))
	}
	order := make(map[string]int, len(filtered))
	for _, action := range filtered {
		if _, exists := order[action.group]; !exists {
			order[action.group] = len(order)
		}
	}
	slices.SortStableFunc(filtered, func(a, b paletteAction) int {
		return order[a.group] - order[b.group]
	})
	return filtered
}

func titled(actions []paletteAction, title string) []paletteAction {
	for index := range actions {
		actions[index].group = title
	}
	return actions
}

func (s *uiShell) commands(e *env.Env) []paletteAction {
	command := i18n.T("Command")
	action := func(icon *widget.Icon, label, kind string, run func()) paletteAction {
		return paletteAction{icon: icon, label: label, kind: kind, group: i18n.T("Commands"), crumb: look.Crumb(i18n.T("Commands"), label), run: run}
	}
	// Ctrl N starts what the current list makes, so it names an ask only beside the questions
	newAsk := "Ctrl N"
	if s.listTab != protocol.TabAsk {
		newAsk = command
	}
	rashin := []paletteAction{
		action(look.Icon.Add, i18n.T("New ask"), newAsk, func() { s.ask.New(e) }),
		action(look.Icon.Add, i18n.T("New agent session"), command, func() { s.openDestination(protocol.TabAgent); s.agent.New(e) }),
		action(look.Icon.Add, i18n.T("Add project"), command, func() { s.openDestination(protocol.TabProjects); s.projects.New(e) }),
		action(look.Icon.Settings, i18n.T("Open Settings"), "Ctrl ,", func() { s.openDestination(protocol.TabSettings) }),
	}
	shared := []paletteAction{
		action(look.Icon.Key, i18n.T("Models, providers and keys"), command, func() { s.openOni(pages.Models) }),
		action(look.Icon.Lock, i18n.T("Kura"), command, func() { s.openOni(pages.Kura) }),
		action(look.Icon.Memory, i18n.T("Memory"), command, func() { s.openMemory(env.MemoryPlace{}) }),
		action(look.Icon.Add, i18n.T("Add memory"), command, func() {
			s.openMemory(env.MemoryPlace{})
			s.memory.AddMemory()
		}),
		action(look.Icon.Skills, i18n.T("Built-in skills"), command, func() { s.openLearning("skills") }),
		action(look.Icon.Skills, i18n.T("Learning"), command, func() { s.openLearning("") }),
		action(look.Icon.Steps, i18n.T("Keyboard shortcuts"), command, func() { s.openSettings("keys") }),
		action(look.Icon.SidebarToggle, i18n.T("Fold or open the sidebar"), "Ctrl B", s.toggleSidebar),
		action(look.Icon.Search, i18n.T("Search the index"), command, func() { s.openDestination(protocol.TabIndex) }),
		action(look.Icon.Add, i18n.T("Zoom in"), "Ctrl +", func() { s.changeZoom(10) }),
		action(look.Icon.Undo, i18n.T("Reset zoom"), "Ctrl 0", func() { s.changeZoom(0) }),
	}
	// the first four are what an empty search offers, so the commands of where the reader is lead
	if teamsTab(s.listTab) {
		return slices.Concat(s.teamsCommands(e), rashin, shared)
	}
	return slices.Concat(rashin, s.teamsCommands(e), shared)
}

func (s *uiShell) recentPlaces(e *env.Env) []paletteAction {
	actions := make([]paletteAction, 0, 5)
	seen := map[string]bool{s.router.Current().key(): true}
	for index := s.router.historyAt - 1; index >= 0 && len(actions) < 5; index-- {
		place := s.router.history[index]
		if seen[place.key()] {
			continue
		}
		seen[place.key()] = true
		if action, ok := s.placeAction(e, place); ok {
			actions = append(actions, action)
		}
	}
	return actions
}

func (s *uiShell) placeAction(e *env.Env, place Place) (paletteAction, bool) {
	snapshot := e.Snapshot()
	switch {
	case place.Session != "":
		info, ok := snapshot.Sessions[place.Session]
		if !ok {
			return paletteAction{}, false
		}
		return s.sessionAction(info), true
	case place.Project != "":
		for _, project := range snapshot.Projects {
			if project.ID == place.Project {
				run := func() { s.router.Push(place) }
				return paletteAction{icon: look.Icon.Projects, label: project.Name, kind: i18n.T("Project"),
					group: i18n.T("Projects"), crumb: look.Crumb(i18n.T("Rashin"), i18n.T("Projects"), project.Name), run: run}, true
			}
		}
		return paletteAction{}, false
	}
	if standaloneTab(place.Tab) {
		title := look.Title(place.Tab)
		icon := look.Icon.Settings
		switch place.Tab {
		case protocol.TabMemory:
			icon = look.Icon.Memory
		case protocol.TabLearning:
			icon = look.Icon.Skills
		}
		return paletteAction{icon: icon, label: title, kind: i18n.T("Page"),
			group: title, crumb: look.Crumb(i18n.T("Rashin"), title), run: func() { s.router.Push(place) }}, true
	}
	if teamsTab(place.Tab) {
		return s.teamsPlaceAction(snapshot, place)
	}
	if place.Tab == env.TabOni && place.Oni != "" {
		page, _, _ := strings.Cut(place.Oni, "/")
		title := s.oni.Title(page)
		return paletteAction{icon: look.Icon.Oni, label: title, kind: i18n.T("Page"), group: i18n.T("Oni"),
			crumb: look.Crumb(i18n.T("Oni"), title), run: func() { s.router.Push(place) }}, title != ""
	}
	for _, item := range destinations() {
		if item.tab == place.Tab {
			return paletteAction{icon: item.icon, label: item.label, group: item.label,
				crumb: item.crumb(), run: func() { s.openDestination(place.Tab) }}, true
		}
	}
	return paletteAction{}, false
}

func (s *uiShell) sessionAction(info protocol.SessionInfo) paletteAction {
	tab, icon, kind := protocol.TabAsk, look.Icon.Ask, i18n.T("Ask")
	if info.Kind == protocol.KindAgent {
		tab, icon, kind = protocol.TabAgent, look.Icon.Agents, i18n.T("Agent")
	}
	title := info.Title
	if title == "" {
		title = i18n.T("Untitled")
	}
	return paletteAction{icon: icon, label: title, kind: kind, group: kind,
		crumb: look.Crumb(i18n.T("Rashin"), kind, title), run: func() { s.navigate(tab, info.ID) }}
}

func (s *uiShell) places(e *env.Env) []paletteAction {
	snapshot := e.Snapshot()
	actions := make([]paletteAction, 0, len(snapshot.Order)+len(snapshot.Projects)*4+14)
	for _, item := range destinations() {
		tab := item.tab
		actions = append(actions, paletteAction{icon: item.icon, label: item.label, kind: i18n.T("Page"),
			group: item.label, crumb: item.crumb(), run: func() { s.openDestination(tab) }})
	}
	for _, tab := range standaloneTabs {
		if action, ok := s.placeAction(e, Place{Tab: tab}); ok {
			actions = append(actions, action)
		}
	}
	for _, page := range host.Pages() {
		if action, ok := s.placeAction(e, Place{Tab: env.TabOni, Oni: page}); ok {
			actions = append(actions, action)
		}
	}
	for _, id := range snapshot.Order {
		// a team's sessions are reached through its tasks
		if info, ok := snapshot.Sessions[id]; ok && info.Team == "" {
			actions = append(actions, s.sessionAction(info))
		}
	}
	for _, project := range snapshot.Projects {
		id := project.ID
		actions = append(actions, paletteAction{
			icon: look.Icon.Projects, label: project.Name, kind: i18n.T("Project"), group: i18n.T("Projects"),
			crumb: look.Crumb(i18n.T("Rashin"), i18n.T("Projects"), project.Name),
			run:   func() { s.navigateWork(id, projectspage.TabOverview, "") },
		})
		for _, worktree := range snapshot.Worktrees[id] {
			path := worktree.Path
			actions = append(actions, paletteAction{
				icon: look.Icon.Branch, label: worktree.Name, kind: i18n.T("Worktree"), group: i18n.T("Projects"),
				crumb: look.Crumb(i18n.T("Rashin"), i18n.T("Projects"), project.Name, worktree.Name),
				run:   func() { s.navigateWork(id, projectspage.TabOverview, path) },
			})
		}
	}
	return append(actions, s.teamsPlaces(snapshot)...)
}

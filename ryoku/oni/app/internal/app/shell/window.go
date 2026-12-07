package shell

import (
	"context"
	"image"
	"sync"
	"time"

	gioapp "gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	activitypage "ryoku/oni/app/internal/app/pages/activity"
	agentpage "ryoku/oni/app/internal/app/pages/agent"
	askpage "ryoku/oni/app/internal/app/pages/ask"
	dreamspage "ryoku/oni/app/internal/app/pages/dreams"
	inboxpage "ryoku/oni/app/internal/app/pages/inbox"
	indexpage "ryoku/oni/app/internal/app/pages/index"
	learningpage "ryoku/oni/app/internal/app/pages/learning"
	memorypage "ryoku/oni/app/internal/app/pages/memory"
	projectspage "ryoku/oni/app/internal/app/pages/projects"
	routinespage "ryoku/oni/app/internal/app/pages/routines"
	settingspage "ryoku/oni/app/internal/app/pages/settings"
	teamspage "ryoku/oni/app/internal/app/pages/teams"
	workpage "ryoku/oni/app/internal/app/pages/work"
	"ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/oni/host"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/app/internal/protocol"
)

type postQueue struct {
	mu         sync.Mutex
	pending    []func()
	invalidate func()
}

func (q *postQueue) Post(fn func()) {
	if fn == nil {
		return
	}
	q.mu.Lock()
	q.pending = append(q.pending, fn)
	q.mu.Unlock()
	if q.invalidate != nil {
		q.invalidate()
	}
}

func (q *postQueue) Drain() {
	q.mu.Lock()
	pending := q.pending
	q.pending = nil
	q.mu.Unlock()
	for _, fn := range pending {
		fn()
	}
}

type uiShell struct {
	runtime  *runtime
	router   *Router
	posts    postQueue
	overlay  look.Overlays
	ask      *askpage.Page
	agent    *agentpage.Page
	projects *projectspage.Page
	index    *indexpage.Page
	settings *settingspage.Page
	memory   *memorypage.Page
	learning *learningpage.Page
	inbox    *inboxpage.Page
	teams    *teamspage.Page
	dreams   *dreamspage.Page
	work     *workpage.Page
	routines *routinespage.Page
	activity *activitypage.Page
	// oni is the Oni area: Oni's own pages on its own daemon
	oni     *host.Area
	palette commandPalette
	// origins knows where the window's presses land, so a dialog of the Oni
	// area grows out of the control that opened it
	origins widgets.Origins

	topBar         topBar
	sidebar        sidebar
	sheetBar       sidebar
	bottom         bottomBar
	sheet          sideSheet
	panelScrim     sideSheet
	settingsDialog kit.Dialog
	settingsClose  kit.IconPlaque
	settingsChild  bool
	fold           anim.Tween
	panel          anim.Tween
	rise           look.Rise
	placards       look.Placards
	// what each placard's action does, by the placard's id
	placardActs map[int]func()
	// whose list the sidebar shows, settings keeps the list of where you came from
	listTab string

	preferences  state.AppPreferences
	desktop      env.Desktop
	attention    *attention
	windowAction func(system.Action)
	maximized    bool
	decorated    bool
	class        look.Class
	widthDp      float32
	now          time.Time

	retry          kit.Plaque
	lastFocus      protocol.UIOpenParams
	initialApplied bool
}

func newShell(r *runtime, options Options) *uiShell {
	preferences := options.Preferences.Normalize()
	route := options.Route
	if options.Teams.Tab != "" {
		route = options.Teams.Tab
	}
	if !validTab(route) {
		route = protocol.TabAsk
	}
	if options.Project != "" {
		route = protocol.TabProjects
	}
	listTab := route
	if standaloneTab(route) {
		listTab = protocol.TabAsk
	}
	s := &uiShell{
		runtime: r, router: NewRouter(route, options.Session, r.hub.Invalidate), preferences: preferences,
		ask: askpage.New(), agent: agentpage.New(), projects: projectspage.New(),
		index: indexpage.New(), settings: settingspage.New(), memory: memorypage.New(), learning: learningpage.New(), listTab: listTab,
		inbox: inboxpage.New(), teams: teamspage.New(), dreams: dreamspage.New(), work: workpage.New(),
		routines: routinespage.New(), activity: activitypage.New(),
	}
	s.oni = host.New(r.oni, s.openOni)
	if options.PNG != "" {
		// a still shows the Oni demo at the moment its data was made for
		s.oni.Clock = func() time.Time { return oniRenderTime }
	}
	s.router.paletteTag = &s.palette
	s.router.OnNew = func() { s.newCurrent(s.environment()) }
	s.router.OnToggleFold = s.toggleSidebar
	s.router.OnTogglePanel = s.togglePanel
	s.router.OnZoom = s.changeZoom
	s.router.CanEscape = s.canEscape
	s.router.CanSearch = func(gtx layout.Context) bool {
		page := s.page(s.router.Tab)
		homed, ok := page.(env.Homed)
		if !ok || !gtx.Focused(homed.FocusHome()) {
			return false
		}
		resting, ok := page.(interface{ SearchAtRest() bool })
		return ok && resting.SearchAtRest()
	}
	s.router.OnEscape = s.escape
	s.router.OnPlace = s.applyPlace
	s.posts.invalidate = r.hub.Invalidate
	if route == protocol.TabMemory {
		s.router.Replace(memoryPlace(options.Memory))
	}
	switch {
	case route == env.TabOni:
		s.router.Replace(Place{Tab: env.TabOni, Oni: options.Oni})
	case options.Project != "":
		s.navigateWork(options.Project, options.WorkTab, options.Worktree)
	case options.Teams.Tab != "":
		s.router.Replace(teamsPlace(options.Teams))
	case route == protocol.TabSettings || route == protocol.TabLearning:
		s.router.Replace(Place{Tab: route, SettingsSection: options.SettingsSection})
	}
	// a window opened on a full page still reopens where it stood before
	if s.router.last.Tab == "" {
		s.router.last = restoredPlace(preferences.Last)
	}
	return s
}

func (r *runtime) runWindow(options Options) error {
	shell := newShell(r, resume(options))
	work, done := context.WithCancel(context.Background())
	defer done()
	shell.desktop = windowDesktop(work, &shell.posts)
	shell.attention = r.watchAttention(work, shell)
	gioapp.ID = ApplicationID
	window := new(gioapp.Window)
	// the compositor's rules for the app id place and size it
	creation := []gioapp.Option{
		gioapp.Title(i18n.T("Ryoni")), gioapp.Decorated(false),
		gioapp.Size(unit.Dp(options.Width), unit.Dp(options.Height)),
		gioapp.MinSize(MinWidth, MinHeight), gioapp.MaxSize(1048576, 1048576),
	}
	window.Option(creation...)
	shell.windowAction = func(action system.Action) {
		remaining := action
		if action&system.ActionMaximize != 0 {
			window.Option(gioapp.Maximized.Option())
			remaining &^= system.ActionMaximize
		}
		if action&system.ActionUnmaximize != 0 {
			window.Option(gioapp.Windowed.Option())
			remaining &^= system.ActionUnmaximize
		}
		if remaining != 0 {
			window.Perform(remaining)
		}
	}
	redraw := &redrawer{window: window}
	remove := r.hub.Add(redraw.ask)
	defer remove()
	// a later launch asks this window to show a place and come forward
	opens := make(chan string, 4)
	if options.Opens != nil {
		go func() {
			for route := range options.Opens {
				select {
				case opens <- route:
					redraw.ask()
				case <-r.ctx.Done():
					return
				}
			}
		}()
	}
	var operations op.Ops
	reissued := false
	preferences := shell.preferences
	preferences.Width, preferences.Height = options.Width, options.Height
	for {
		raw := window.Event()
		switch event := raw.(type) {
		case gioapp.ConfigEvent:
			shell.decorated = event.Config.Decorated
			shell.maximized = event.Config.Mode == gioapp.Maximized
			shell.attention.focused.Store(event.Config.Focused)
			// the sheet's small life at rest (the masthead clock's seconds) runs only in the focused window
			kit.SetFocused(event.Config.Focused)
			// a minimised window shows nothing, so a secret on an Oni page goes
			if event.Config.Mode == gioapp.Minimized {
				shell.oni.Hide()
			}
			// the compositor may ignore options sent before the first configure so they go out once more after it
			if !reissued {
				reissued = true
				window.Option(creation...)
			}
		case gioapp.FrameEvent:
			redraw.frame()
			shell.posts.Drain()
			if shell.takeOpens(opens) {
				window.Perform(system.ActionRaise)
			}
			if !shell.maximized {
				preferences.Width = int(event.Metric.PxToDp(event.Size.X) + .5)
				preferences.Height = int(event.Metric.PxToDp(event.Size.Y) + .5)
			}
			gtx := gioapp.NewContext(&operations, event)
			shell.applyZoom(&gtx)
			shell.Frame(gtx)
			event.Frame(&operations)
		case gioapp.DestroyEvent:
			shell.oni.Hide()
			if request := shell.ask.WritingRequest(); request != "" && r.client != nil {
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				_ = r.client.Call(ctx, protocol.MWritingCancel, protocol.WritingCancelParams{Request: request}, new(protocol.Empty))
				cancel()
			}
			_ = state.SaveAppPreferences(shell.persistedPreferences(preferences))
			return event.Err
		}
	}
}

// scales the metric so every dp and sp follows and the size classes see the zoomed width
func (s *uiShell) applyZoom(gtx *layout.Context) {
	scale := float32(s.preferences.ZoomPercent) / 100
	gtx.Metric.PxPerDp *= scale
	gtx.Metric.PxPerSp *= scale
}

func (s *uiShell) persistedPreferences(preferences state.AppPreferences) state.AppPreferences {
	preferences.ZoomPercent = s.preferences.ZoomPercent
	preferences.SidebarFolded = s.preferences.SidebarFolded
	preferences.SidePanelOpen = s.preferences.SidePanelOpen
	preferences.MuteNotices = s.preferences.MuteNotices
	preferences.HiddenSteps = s.preferences.HiddenSteps
	preferences.Last = lastPlace(s.router.last)
	return preferences
}

func (s *uiShell) environment() *env.Env {
	e := &env.Env{
		Theme: s.runtime.Theme(), Store: s.runtime.store, Client: s.runtime.client, Overlays: &s.overlay,
		Navigate: s.navigate, NavigateWork: s.navigateWork, NavigateTeams: s.navigateTeams,
		OpenSettings: s.openSettings, OpenMemory: s.openMemory, OpenOni: s.openOni, Post: s.posts.Post,
		Class: s.class, PanelOpen: s.preferences.SidePanelOpen, TogglePanel: s.togglePanel,
		Notify:       func(text string) { s.placards.Push(s.now, text, "") },
		NotifyAction: s.notifyAction,
		Zoom:         s.preferences.ZoomPercent, SetZoom: s.setZoom,
		Notices: !s.preferences.MuteNotices, SetNotices: s.setNotices,
		Desktop: s.desktop,
	}
	e.HiddenSteps, e.HideStep = s.preferences.HiddenSteps, s.hideStep
	// the work page owns the dialog, any page may open it
	e.NewTeamTask = func(team string) { s.work.Ask(e, team) }
	return e
}

func (s *uiShell) page(tab string) env.Page {
	if teamsTab(tab) {
		return s.teamsPage(tab)
	}
	switch tab {
	case protocol.TabAgent:
		return s.agent
	case protocol.TabProjects:
		return s.projects
	case protocol.TabIndex:
		return s.index
	case protocol.TabSettings:
		return s.settings
	case protocol.TabMemory:
		return s.memory
	case protocol.TabLearning:
		return s.learning
	case env.TabOni:
		return s.oni
	default:
		return s.ask
	}
}

// openOni shows a place of the Oni area, "page" or "page/sub"; empty is the
// page it showed last.
func (s *uiShell) openOni(route string) {
	s.router.Push(Place{Tab: env.TabOni, Oni: route})
}

// takeOpens shows the places later launches asked for, the newest last, and
// reports whether any arrived, so the window can come forward.
func (s *uiShell) takeOpens(opens <-chan string) bool {
	took := false
	for {
		select {
		case route := <-opens:
			s.openRoute(route)
			took = true
		default:
			return took
		}
	}
}

func (s *uiShell) navigate(tab, session string) {
	s.router.Navigate(tab, session)
}

func (s *uiShell) navigateWork(project, view, worktree string) {
	s.router.Push(Place{
		Tab: protocol.TabProjects, Project: project, ProjectView: normalizeProjectView(view),
		Worktree: worktree,
	})
}

func (s *uiShell) openSettings(section string) {
	s.router.Push(Place{Tab: protocol.TabSettings, SettingsSection: section})
}

func (s *uiShell) openMemory(place env.MemoryPlace) {
	s.router.Push(memoryPlace(place))
}

func memoryPlace(place env.MemoryPlace) Place {
	return Place{Tab: protocol.TabMemory, MemoryFilter: place.Filter, MemoryScope: place.Scope, Memory: place.ID, MemoryCard: place.Card}
}

func (s *uiShell) openLearning(section string) {
	s.router.Push(Place{Tab: protocol.TabLearning, SettingsSection: section})
}

// a placard's action runs only while its placard stands, and the stack never holds more than a few
func (s *uiShell) notifyAction(text, action string, act func()) {
	if s.placardActs == nil {
		s.placardActs = make(map[int]func())
	}
	id := s.placards.Push(s.now, text, action)
	s.placardActs[id] = act
	for old := range s.placardActs {
		if old <= id-tokens.SizePlacardStackCount {
			delete(s.placardActs, old)
		}
	}
}

func (s *uiShell) runPlacardAction(gtx layout.Context) {
	if id, ok := s.placards.Action(gtx); ok {
		if act := s.placardActs[id]; act != nil {
			delete(s.placardActs, id)
			act()
		}
	}
}

func (s *uiShell) openDestination(tab string) {
	s.router.Push(Place{Tab: tab})
}

func (s *uiShell) applyPlace(place Place) {
	e := s.environment()
	s.sheet.open = false
	if place.Tab == protocol.TabSettings {
		section := place.SettingsSection
		if section == "" && teamsTab(s.listTab) {
			section = "teams"
		}
		s.settings.OpenSection(section)
		return
	}
	if !standaloneTab(place.Tab) {
		s.listTab = place.Tab
	}
	if place.Tab != protocol.TabProjects {
		s.projects.Hidden(e)
	}
	if place.Tab != protocol.TabAsk {
		s.ask.Hidden(e)
	}
	switch place.Tab {
	case protocol.TabAgent:
		s.agent.Select(e, place.Session)
	case protocol.TabAsk:
		s.ask.Select(e, place.Session)
	case protocol.TabProjects:
		place = s.projectsHome(e, place)
		s.projects.Open(e, place.Project, normalizeProjectView(place.ProjectView), place.Worktree)
	case protocol.TabMemory:
		s.memory.Open(e, env.MemoryPlace{Filter: place.MemoryFilter, Scope: place.MemoryScope, ID: place.Memory, Card: place.MemoryCard})
	case protocol.TabLearning:
		s.learning.Open(e, place.SettingsSection)
	case protocol.TabIndex:
		s.index.Open(e, place.Session)
	case env.TabOni:
		s.oni.Open(place.Oni)
	default:
		if teamsTab(place.Tab) {
			s.teamsPage(place.Tab).Select(e, place.teams())
		}
	}
}

// projects has no page above its projects so I swap the bare place for the one it opens at, there's nothing else to go back to
func (s *uiShell) projectsHome(e *env.Env, place Place) Place {
	if place.Project != "" {
		return place
	}
	project, view, worktree, ok := s.projects.Home(e)
	if !ok {
		return place
	}
	place = Place{Tab: protocol.TabProjects, Project: project, ProjectView: view, Worktree: worktree}
	s.router.Replace(place)
	return place
}

func normalizeProjectView(view string) string {
	if view == "" {
		return projectspage.TabOverview
	}
	return view
}

func (s *uiShell) newCurrent(e *env.Env) {
	if standaloneTab(s.router.Tab) {
		s.openDestination(s.listTab)
	}
	s.page(s.listTab).New(e)
}

func (s *uiShell) toggleSidebar() {
	if s.class == look.Expanded {
		s.preferences.SidebarFolded = !s.preferences.SidebarFolded
	} else {
		s.sheet.open = !s.sheet.open
	}
	s.runtime.hub.Invalidate()
}

func (s *uiShell) togglePanel() {
	s.preferences.SidePanelOpen = !s.preferences.SidePanelOpen
	s.runtime.hub.Invalidate()
}

func (s *uiShell) canEscape() bool {
	return s.sheet.open || (s.preferences.SidePanelOpen && s.panelSheet()) || (s.router.Tab == env.TabOni && s.oni.CanBack())
}

func (s *uiShell) escape() bool {
	switch {
	case s.sheet.open:
		s.sheet.open = false
	case s.preferences.SidePanelOpen && s.panelSheet():
		s.preferences.SidePanelOpen = false
	case s.router.Tab == env.TabOni && s.oni.Back():
	default:
		return false
	}
	return true
}

func (s *uiShell) changeZoom(delta int) {
	if delta == 0 {
		s.setZoom(state.DefaultZoom)
	} else {
		s.setZoom(s.preferences.ZoomPercent + delta)
	}
}

func (s *uiShell) setZoom(percent int) {
	s.preferences.ZoomPercent = min(state.MaxZoom, max(state.MinZoom, percent))
	s.runtime.hub.Invalidate()
}

func (s *uiShell) setNotices(on bool) {
	s.preferences.MuteNotices = !on
	if s.attention != nil {
		s.attention.muted.Store(!on)
	}
	s.runtime.hub.Invalidate()
}

// a next step hidden on a team's Overview stays hidden; teams that went take their hidden steps with them
func (s *uiShell) hideStep(team, step string) {
	kept := make(map[string][]string, len(s.preferences.HiddenSteps)+1)
	for _, known := range s.runtime.store.Snapshot().Teams {
		if steps, ok := s.preferences.HiddenSteps[known.ID]; ok {
			kept[known.ID] = steps
		}
	}
	for _, hidden := range kept[team] {
		if hidden == step {
			return
		}
	}
	kept[team] = append(kept[team], step)
	s.preferences.HiddenSteps = kept
	s.runtime.hub.Invalidate()
}

// ui.open from the daemon, a second launch, the bar or the command line asking the running app to show something
func (s *uiShell) applyFocus(e *env.Env) {
	focus := e.Snapshot().Focus
	if focus == s.lastFocus {
		if !s.initialApplied && e.Snapshot().Connection == state.Ready {
			s.initialApplied = true
			s.applyPlace(s.router.Current())
		}
		return
	}
	s.lastFocus = focus
	if focus.Project != "" {
		s.navigateWork(focus.Project, focus.View, focus.Worktree)
		return
	}
	if place, ok := focusedTeams(focus); ok {
		s.navigateTeams(place)
		return
	}
	if focus.Tab == protocol.TabSettings {
		s.openSettings(focus.View)
		return
	}
	if focus.Tab == protocol.TabLearning {
		s.openLearning(focus.View)
		return
	}
	if focus.Tab == "" && focus.Session == "" {
		return
	}
	tab := focus.Tab
	if tab == "" {
		tab = protocol.TabAsk
		// the id says the kind, also for a session the list has not heard of yet
		if kind, ok := protocol.KindOfSession(focus.Session); ok && kind == protocol.KindAgent {
			tab = protocol.TabAgent
		}
	}
	s.navigate(tab, focus.Session)
}

func (s *uiShell) Frame(gtx layout.Context) layout.Dimensions {
	s.runtime.wearDesktop()
	s.runtime.tendOni()
	s.now, s.widthDp = gtx.Now, float32(gtx.Metric.PxToDp(gtx.Constraints.Max.X))
	s.class = look.ClassFor(s.widthDp)
	e := s.environment()
	env.Models(e)
	s.router.NeedsYou = s.agent.NeedsYou(e)
	s.router.Inbox = s.inbox.Count(e)
	s.router.Waiting = s.oni.Waiting()
	// the project list can arrive after projects was opened without one
	if current := s.router.Current(); current.Tab == protocol.TabProjects && current.Project == "" {
		if _, _, _, ok := s.projects.Home(e); ok {
			s.applyPlace(current)
		}
	}
	s.applyFocus(e)
	// the window's ground is the design's side plane: Adwaita sets the sidebar apart, the others lay it on the ground
	paint.Fill(gtx.Ops, e.Theme.Planes().Side)
	s.router.HandleKeys(gtx, &s.overlay)
	s.syncPalette(gtx, e)

	ready := e.Snapshot().Connection == state.Ready
	// the page that stops being shown hears it before the frame that no longer shows it
	s.oni.Attend(ready && s.workspacePlace().Tab == env.TabOni)
	return s.origins.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		if ready {
			workspace := gtx
			if s.router.Tab == protocol.TabSettings {
				workspace = workspace.Disabled()
			}
			s.layoutFrame(workspace, e)
			s.layoutDialogs(gtx, e)
		} else {
			s.sidebar.updatePeek(gtx, s, e, "", "", "")
			s.sheetBar.updatePeek(gtx, s, e, "", "", "")
			s.layoutNotReady(gtx, e)
		}
		s.overlay.Layout(gtx, e.Theme)
		return layout.Dimensions{Size: gtx.Constraints.Max}
	})
}

type frameRects struct {
	sidebar, content, panel image.Rectangle
}

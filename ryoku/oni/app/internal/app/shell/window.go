package shell

import (
	"context"
	"strings"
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
	"ryoku/oni/app/internal/app/pages/chats"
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
	"ryoku/oni/app/internal/oni/pages"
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
	chats    *chats.Page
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

	topBar topBar
	rail   rail
	// the folded rail crosses the open one while the rail folds
	foldedRail rail
	bottom     bottomBar
	sheet      sideSheet
	panelScrim sideSheet
	fold       anim.Tween
	list       anim.Tween
	listSlab   look.Selection
	panel      anim.Tween
	// sheeted says the page's wanted panel stands over it as a sheet this frame
	sheeted  bool
	placeBar look.PlaceBar
	crumbBar look.PlaceBar
	rise     look.Rise
	placards look.Placards
	// what each placard's action does, by the placard's id
	placardActs map[int]func()
	// the page each place showed last, which the rail reopens it at
	visited [placeCount]Place
	// Oni's browser as Settings says it
	browser browserRead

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
	s := &uiShell{
		runtime: r, router: NewRouter(route, options.Session, r.hub.Invalidate), preferences: preferences,
		chats: chats.New(), projects: projectspage.New(),
		index: indexpage.New(), settings: settingspage.New(), memory: memorypage.New(), learning: learningpage.New(),
		inbox: inboxpage.New(), teams: teamspage.New(), dreams: dreamspage.New(), work: workpage.New(),
		routines: routinespage.New(), activity: activitypage.New(),
	}
	s.oni = host.New(r.oni, s.openOni)
	s.inbox.Oni = r.oni
	s.settings.State = s.settingsState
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
	s.router.OnRail = func(index int) { s.openPlace(railPlaces[index]) }
	s.posts.invalidate = r.hub.Invalidate
	if route == protocol.TabMemory {
		s.router.Replace(memoryPlace(options.Memory))
	}
	switch {
	case route == env.TabOni && (oniPage(options.Oni) == pages.Approvals && !settingsOni(options.Oni)):
		// the approvals waiting are the Inbox's
		s.inbox.ShowApprovals()
		s.router.Replace(Place{Tab: protocol.TabInbox})
	case route == env.TabOni:
		s.router.Replace(Place{Tab: env.TabOni, Oni: options.Oni})
	case options.Project != "":
		s.navigateWork(options.Project, options.WorkTab, options.Worktree)
	case options.Teams.Tab != "":
		s.router.Replace(teamsPlace(options.Teams))
	case route == protocol.TabSettings:
		s.router.Replace(settingsPlace(settingspage.Resolve(options.SettingsSection)))
	case route == protocol.TabLearning:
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
			if request := shell.chats.WritingRequest(); request != "" && r.client != nil {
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
	case protocol.TabAsk, protocol.TabAgent:
		return s.chats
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
		return s.chats
	}
}

// openOni shows a place of the Oni area, "page" or "page/sub"; empty is the
// page it showed last. The approvals waiting are the Inbox's, so a route to
// them opens the Inbox on its approvals.
func (s *uiShell) openOni(route string) {
	route = strings.Trim(route, "/")
	if route == "" {
		route = s.oni.Route()
	}
	if route == pages.Approvals || route == pages.Approvals+"/waiting" {
		s.inbox.ShowApprovals()
		s.openDestination(protocol.TabInbox)
		return
	}
	s.router.Push(Place{Tab: env.TabOni, Oni: route})
}

// openPlace opens a destination of the rail at the page it showed last.
func (s *uiShell) openPlace(place railPlace) {
	switch {
	case place == placeSettings:
		s.openSettings("")
		return
	case place == placeInbox:
		s.inbox.Arrive()
	}
	if last := s.visited[place]; last.Tab != "" {
		s.router.Push(last)
		return
	}
	s.router.Push(place.home())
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

// openSettings opens a row or a section of Settings by its name, or the
// index for one it does not know.
func (s *uiShell) openSettings(name string) {
	s.openSettingsRoute(settingspage.Resolve(name))
}

// openSettingsRoute opens a page of the Settings place by the route its rows give it.
func (s *uiShell) openSettingsRoute(route string) {
	s.router.Push(settingsPlace(route))
}

// settingsPlace is the page a route of the Settings rows names.
func settingsPlace(route string) Place {
	switch {
	case route == "memory":
		return memoryPlace(env.MemoryPlace{})
	case route == "learning":
		return Place{Tab: protocol.TabLearning}
	case strings.HasPrefix(route, "oni/"):
		return Place{Tab: env.TabOni, Oni: strings.TrimPrefix(route, "oni/")}
	}
	return Place{Tab: protocol.TabSettings, SettingsSection: strings.TrimPrefix(strings.TrimPrefix(route, "settings"), "/")}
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
	s.visited[placeOf(place)] = place
	if place.Tab == protocol.TabSettings {
		s.settings.OpenSection(place.SettingsSection)
	}
	if place.Tab != protocol.TabProjects {
		s.projects.Hidden(e)
	}
	if place.Tab != protocol.TabAsk && place.Tab != protocol.TabAgent {
		s.chats.Hidden(e)
	}
	switch place.Tab {
	case protocol.TabAgent, protocol.TabAsk:
		s.chats.Select(e, place.Session)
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

// newCurrent runs the key action of the place shown, the rail's button:
// a new chat, project or team; where a place has none it starts a chat.
// keyAction names the rail's key action where the reader is: the page's own
// new thing on Work and Teams (a project, a dream, a routine), the place's
// otherwise, and nothing on a place without one.
func (s *uiShell) keyAction() string {
	current := s.router.Current()
	place := placeOf(current)
	label := place.newAction()
	if label == "" {
		return ""
	}
	if place == placeWork || place == placeTeams {
		if own := s.page(current.Tab).NewLabel(); own != "" {
			return own
		}
	}
	return label
}

func (s *uiShell) newCurrent(e *env.Env) {
	current := s.router.Current()
	if place := placeOf(current); (place == placeWork || place == placeTeams) && s.page(current.Tab).NewLabel() != "" {
		s.page(current.Tab).New(e)
		return
	}
	switch placeOf(current) {
	case placeChat:
		s.page(current.Tab).New(e)
	case placeWork:
		if current.Tab != protocol.TabProjects {
			s.openDestination(protocol.TabProjects)
		}
		s.projects.New(e)
	case placeTeams:
		s.navigateTeams(env.TeamsPlace{Tab: protocol.TabTeams, Draft: env.DraftTeam})
	default:
		s.chats.New(e)
	}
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

// inSettingsPage says whether a page opened from Settings is shown, which
// Escape leaves for the index.
func (s *uiShell) inSettingsPage() bool {
	current := s.router.Current()
	return placeOf(current) == placeSettings && !(current.Tab == protocol.TabSettings && current.SettingsSection == "")
}

func (s *uiShell) canEscape() bool {
	return s.sheet.open || (s.preferences.SidePanelOpen && s.panelSheet()) || (s.router.Tab == env.TabOni && s.oni.CanBack()) || s.inSettingsPage()
}

func (s *uiShell) escape() bool {
	switch {
	case s.sheet.open:
		s.sheet.open = false
	case s.preferences.SidePanelOpen && s.panelSheet():
		s.preferences.SidePanelOpen = false
	case s.router.Tab == env.TabOni && s.oni.Back():
	case s.inSettingsPage():
		s.openSettings("")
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
	s.router.NeedsYou = s.chats.NeedsYou(e)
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
	s.oni.Attend(ready && s.router.Tab == env.TabOni)
	return s.origins.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		if ready {
			s.layoutFrame(gtx, e)
			s.layoutDialogs(gtx, e)
		} else {
			s.rail.updatePeek(gtx, s, e, placeCount)
			s.layoutNotReady(gtx, e)
		}
		s.overlay.Layout(gtx, e.Theme)
		return layout.Dimensions{Size: gtx.Constraints.Max}
	})
}

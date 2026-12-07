package projects

import (
	"image"
	"path/filepath"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/pages/projects/workview"
	appstate "ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/protocol"
)

var projectViews = [...]string{TabOverview, TabChanges, TabHistory, TabSettings}

type pageState struct {
	project  string
	tab      string
	worktree string

	// shown is set from the first frame the page draws until it is hidden;
	// live and epoch are what the page last read under
	shown bool
	live  bool
	epoch int
	// loading names the projects whose checkouts are being read
	loading map[string]bool
	// pending are worktrees being made, shown as cards until they exist
	pending []pendingWorktree

	list     look.SideList
	listMenu kit.Menu
	addRow   kit.Plaque
	header   projectHeader
	tabs     kit.Tabs
	rise     look.Rise
	risen    string

	add    addDialog
	forget forgetDialog
	create createDialog
	remove removeDialog

	checkouts checkoutsView
	changes   changesView
	history   historyView
	settings  settingsView
}

type pendingWorktree struct {
	project, name, branch, folder string
}

func (p *pageState) init() {
	p.loading = make(map[string]bool)
	p.tab = TabOverview
}

// viewOf is the view a navigation name lands on.
func viewOf(view string) string {
	switch view {
	case TabOverview, TabChanges, TabHistory, TabSettings:
		return view
	case env.ViewGraph:
		return TabHistory
	}
	return TabOverview
}

func (p *pageState) open(e *env.Env, project, tab, worktree string) {
	if p.loading == nil {
		p.init()
	}
	if project == "" {
		return
	}
	changed := project != p.project
	p.project, p.tab = project, viewOf(tab)
	if changed {
		p.worktree = ""
		p.changes.reset()
		p.history.loaded = ""
	}
	if worktree != "" {
		p.worktree = worktree
	}
	if p.shown {
		p.loadWorktrees(e, project)
	}
}

func (p *pageState) hidden(e *env.Env) {
	p.shown = false
	p.changes.menu.Close(e)
}

// visit reads what the page shows when it comes into view, and again when
// Oni starts or stops answering, or the preview daemon is a new one.
func (p *pageState) visit(e *env.Env) {
	snapshot := e.Snapshot()
	if p.shown && snapshot.ChatsLive == p.live && snapshot.Epoch == p.epoch {
		return
	}
	if snapshot.Connection != appstate.Ready && !snapshot.ChatsLive {
		return
	}
	p.shown, p.live, p.epoch = true, snapshot.ChatsLive, snapshot.Epoch
	p.refresh(e)
}

// refresh reads the projects, then the checkouts of each, which the list
// counts and the open project shows.
func (p *pageState) refresh(e *env.Env) {
	var result protocol.ProjectsResult
	e.Call(protocol.MProjectsList, protocol.Empty{}, &result, func(err error) {
		if err != nil {
			e.Notify(err.Error())
		}
		for _, project := range e.Snapshot().Projects {
			p.loadWorktrees(e, project.ID)
		}
	})
	p.checkouts.forget()
	p.changes.panel.Shown()
	p.history.loaded = ""
}

// loadWorktrees reads one project's checkouts, once at a time.
func (p *pageState) loadWorktrees(e *env.Env, project string) {
	if project == "" || p.loading[project] {
		return
	}
	p.loading[project] = true
	e.LoadWorktrees(project, func(err error) {
		delete(p.loading, project)
		if err != nil && project == p.project {
			e.Notify(err.Error())
		}
	})
}

// acted reads the open project again after something changed it.
func (p *pageState) acted(e *env.Env) {
	p.loadWorktrees(e, p.project)
	p.checkouts.forget()
	p.changes.panel.Shown()
	p.history.loaded = ""
}

func (p *pageState) projectInfo(e *env.Env) (protocol.ProjectInfo, bool) {
	for _, project := range e.Snapshot().Projects {
		if project.ID == p.project {
			return project, true
		}
	}
	return protocol.ProjectInfo{}, false
}

func (p *pageState) worktrees(e *env.Env) []protocol.WorktreeInfo {
	return e.Snapshot().Worktrees[p.project]
}

// mainCheckout is the project's main checkout, the first listed.
func mainCheckout(worktrees []protocol.WorktreeInfo) (protocol.WorktreeInfo, bool) {
	for _, worktree := range worktrees {
		if worktree.Main {
			return worktree, true
		}
	}
	if len(worktrees) > 0 {
		return worktrees[0], true
	}
	return protocol.WorktreeInfo{}, false
}

// selectedWorktree is the checkout the views show: the one named, or the main one.
func (p *pageState) selectedWorktree(e *env.Env) (protocol.WorktreeInfo, bool) {
	worktrees := p.worktrees(e)
	for _, worktree := range worktrees {
		// a launch can name the worktree instead of giving its path
		if worktree.Path == p.worktree || worktree.Name == p.worktree {
			return worktree, true
		}
	}
	return mainCheckout(worktrees)
}

// baseBranch is what a checkout's branch is compared with: the main
// checkout's branch.
func (p *pageState) baseBranch(e *env.Env) string {
	if main, ok := mainCheckout(p.worktrees(e)); ok && !main.Detached {
		return main.Branch
	}
	return ""
}

// openChat opens the newest chat working in a checkout, or starts one there.
func (p *pageState) openChat(e *env.Env, worktree protocol.WorktreeInfo) {
	snapshot := e.Snapshot()
	newest := ""
	for _, id := range worktree.Sessions {
		info, ok := snapshot.Sessions[id]
		if ok && (newest == "" || info.Updated.After(snapshot.Sessions[newest].Updated)) {
			newest = id
		}
	}
	if newest != "" {
		e.Navigate(protocol.TabAgent, newest)
		return
	}
	p.newChat(e, worktree)
}

// newChat starts a chat in a checkout's folder.
func (p *pageState) newChat(e *env.Env, worktree protocol.WorktreeInfo) {
	var info protocol.SessionInfo
	params := protocol.SessionNewParams{Kind: protocol.KindAgent, Origin: protocol.OriginApp, Cwd: worktree.Path}
	if !e.Snapshot().WorkLive {
		// the preview's sessions belong to its worktrees, not to a folder
		params.Project, params.Worktree, params.Cwd = p.project, worktree.Path, ""
	}
	e.Call(protocol.MSessionNew, params, &info, func(err error) {
		if err != nil {
			e.Notify(err.Error())
			return
		}
		e.Attach(info.ID, nil)
		e.Navigate(protocol.TabAgent, info.ID)
	})
}

func (p *pageState) layout(gtx layout.Context, e *env.Env) layout.Dimensions {
	p.visit(e)
	info, ok := p.projectInfo(e)
	if !ok {
		return p.layoutEmpty(gtx, e)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return p.header.layout(gtx, e, p, info) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return p.layoutTabs(gtx, e) }),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = gtx.Constraints.Max
			key := p.project + "\x00" + p.tab
			if p.risen != p.project {
				p.risen = p.project
				return p.layoutView(gtx, e, info)
			}
			return p.rise.Layout(gtx, e.Theme, key, 14, func(gtx layout.Context) layout.Dimensions {
				return p.layoutView(gtx, e, info)
			})
		}),
	)
}

func (p *pageState) layoutEmpty(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Theme
	p.add.start.Kind, p.add.start.Label = kit.PlaqueGold, i18n.T("Add a project")
	if p.add.start.Clicked(gtx) {
		p.add.open()
	}
	return kit.Empty{
		Icon: look.Icon.Projects, Title: i18n.T("No projects yet"),
		Body:    i18n.T("Add a folder with a Git repository to see its checkouts, make worktrees and read its changes here."),
		Actions: []*kit.Plaque{&p.add.start},
	}.Layout(gtx, th.Theme)
}

// the project's views in a strip under its header
func (p *pageState) layoutTabs(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Theme
	p.tabs.Labels = []string{i18n.T("Checkouts"), i18n.T("Changes"), i18n.T("History"), i18n.T("Settings")}
	for index, view := range projectViews {
		if view == p.tab {
			p.tabs.Selected = index
		}
	}
	dimensions := layout.Inset{Left: th.Sp.S4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return p.tabs.Layout(gtx, th.Theme)
	})
	if index, changed := p.tabs.Changed(); changed && index < len(projectViews) {
		e.NavigateWork(p.project, projectViews[index], p.worktree)
	}
	line := max(1, gtx.Dp(1))
	width := gtx.Constraints.Max.X
	look.FillRect(gtx, image.Rect(0, dimensions.Size.Y-line, width, dimensions.Size.Y), th.R.Vein)
	return layout.Dimensions{Size: image.Pt(width, dimensions.Size.Y)}
}

func (p *pageState) layoutView(gtx layout.Context, e *env.Env, info protocol.ProjectInfo) layout.Dimensions {
	switch p.tab {
	case TabChanges:
		return p.changes.layout(gtx, e, p)
	case TabHistory:
		return p.history.layout(gtx, e, p)
	case TabSettings:
		return p.settings.layout(gtx, e, p, info)
	default:
		return p.checkouts.layout(gtx, e, p)
	}
}

// sameFolder says whether two paths name one folder.
func sameFolder(a, b string) bool { return a != "" && filepath.Clean(a) == filepath.Clean(b) }

// a checkout picker for a view's bar
func checkoutSelect(gtx layout.Context, e *env.Env, p *pageState, selection *look.Select, view string, current protocol.WorktreeInfo) layout.Dimensions {
	worktrees := p.worktrees(e)
	options, selected := make([]look.SelectOption, len(worktrees)), 0
	for index, worktree := range worktrees {
		options[index] = look.SelectOption{Label: worktree.Name, Detail: workview.BranchWords(worktree)}
		if sameFolder(worktree.Path, current.Path) {
			selected = index
		}
	}
	selection.Form, selection.Icon = look.SelectQuiet, workview.IconWorktree
	if current.Main {
		selection.Icon = workview.IconHome
	}
	dimensions := selection.LayoutOptions(gtx, e.Theme, e.Overlays, options, selected)
	if index, changed := selection.Changed(); changed && index < len(worktrees) {
		e.NavigateWork(p.project, view, worktrees[index].Path)
	}
	return dimensions
}

// gutter is how far the project's head and the pages under its tabs stand in
// from the pane's side: as far as the place's head above them.
func gutter(gtx layout.Context, th *look.Theme) int {
	if gtx.Constraints.Max.X >= gtx.Dp(600) {
		return gtx.Dp(look.PlaceBarInset)
	}
	return gtx.Dp(th.Sp.S4)
}

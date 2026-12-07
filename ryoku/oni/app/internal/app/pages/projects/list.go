package projects

import (
	"image"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	appstate "ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/paths"
	"ryoku/oni/app/internal/protocol"
)

// the sidebar lists the projects; a project's worktrees and views live in its pane
func (p *Page) List(gtx layout.Context, e *env.Env) look.ListDimensions {
	state := &p.state
	snapshot := e.Snapshot()
	rows := make([]look.SideRow, 0, len(snapshot.Projects))
	for _, project := range snapshot.Projects {
		state.ensureProjectData(e, project.ID)
		rows = append(rows, projectRow(snapshot, project))
	}
	state.list.Empty = i18n.T("Projects you add are listed here.")
	dimensions := state.list.Layout(gtx, e.Theme, e.Overlays, []look.SideGroup{{Rows: rows}}, state.project)
	for _, event := range state.list.Events() {
		switch event.Kind {
		case look.SideOpen:
			view, worktree := state.tab, state.worktree
			if event.ID != state.project {
				view, worktree = TabOverview, ""
			}
			e.NavigateWork(event.ID, view, worktree)
		case look.SideMenu:
			state.openProjectMenu(e, event.ID, event.Anchor)
		}
	}
	return dimensions
}

func projectRow(snapshot appstate.Snapshot, project protocol.ProjectInfo) look.SideRow {
	row := look.SideRow{ID: project.ID, Title: project.Name, Menu: true}
	if project.Attention > 0 {
		row.Tone = palette.Attention
	}
	for _, worktree := range snapshot.Worktrees[project.ID] {
		for _, id := range worktree.Sessions {
			if snapshot.Sessions[id].State == protocol.StateWorking {
				row.Working = true
			}
		}
	}
	return row
}

func (p *pageState) openProjectMenu(e *env.Env, project string, anchor image.Rectangle) {
	items := []kit.MenuItem{
		{Icon: look.Icon.Add, Label: i18n.T("New worktree")},
		{Icon: look.Icon.Folder, Label: i18n.T("Open folder")},
		{Icon: look.Icon.Settings, Label: i18n.T("Project settings")},
		{Divider: true},
		{Icon: look.Icon.Close, Label: i18n.T("Forget project"), Danger: true},
	}
	p.openListMenu(e, anchor, items, func(item int) {
		info := protocol.ProjectInfo{}
		for _, candidate := range e.Snapshot().Projects {
			if candidate.ID == project {
				info = candidate
			}
		}
		switch item {
		case 0:
			e.NavigateWork(project, TabOverview, "")
			p.overview.openNew(e, p, info)
		case 1:
			e.OpenFolder(info.Root)
		case 2:
			p.settings.open(info)
		case 4:
			p.forget.open(info)
		}
	})
}

func (p *pageState) openListMenu(e *env.Env, anchor image.Rectangle, items []kit.MenuItem, chosen func(int)) {
	tag := &p.listMenu
	e.Overlays.Open(tag, anchor, look.Placement{}, func(gtx layout.Context) layout.Dimensions {
		dimensions := p.listMenu.Layout(gtx, e.Theme.Theme, items)
		if item, ok := p.listMenu.Clicked(gtx); ok {
			e.Overlays.Close(tag)
			chosen(item)
		}
		return dimensions
	})
}

// addDialog is the typed way to add a project, for when no chooser answers
type addDialog struct {
	shown       bool
	dialog      kit.Dialog
	path        env.PathField
	add, cancel kit.Plaque
	start       kit.Plaque
}

// ask goes straight to the system chooser: picking a folder adds it
func (d *addDialog) ask(e *env.Env) {
	e.ChooseFolder(i18n.T("Add a project"), paths.Home(), func(path string) { d.submit(e, path) }, d.open)
}

func (d *addDialog) open() {
	d.shown, d.dialog.Open = true, true
	d.path.Editor.Submit = true
}

func (d *addDialog) submit(e *env.Env, folder string) {
	var added protocol.ProjectInfo
	e.Call(protocol.MProjectsAdd, protocol.ProjectAddParams{Path: folder}, &added, func(err error) {
		if err != nil {
			e.Notify(err.Error())
			return
		}
		d.path.SetText("")
		e.NavigateWork(added.ID, TabOverview, "")
	})
}

func (d *addDialog) layout(gtx layout.Context, e *env.Env) {
	if !d.shown {
		return
	}
	th := e.Theme
	submitted := false
	for {
		event, ok := d.path.Editor.Update(gtx)
		if !ok {
			break
		}
		if _, ok := event.(widget.SubmitEvent); ok {
			submitted = true
		}
	}
	d.path.Title = i18n.T("Add a project")
	d.path.Label, d.path.Placeholder = i18n.T("Folder"), paths.Home()+"/Work/project"
	d.path.Help = i18n.T("A folder with a Git repository gets worktrees, review and its history.")
	d.cancel.Kind, d.cancel.Label = kit.PlaqueQuiet, i18n.T("Cancel")
	d.add.Kind, d.add.Label = kit.PlaqueGold, i18n.T("Add project")
	folder := d.path.Path()
	if d.cancel.Clicked(gtx) {
		d.dialog.Dismiss(gtx)
	}
	if (d.add.Clicked(gtx) || submitted) && folder != "" {
		d.submit(e, folder)
		d.dialog.Dismiss(gtx)
	}
	d.dialog.Layout(gtx, th.Theme, i18n.T("Add a project"),
		func(gtx layout.Context) layout.Dimensions {
			dimensions := d.path.Layout(gtx, e)
			if d.dialog.Open && !gtx.Focused(&d.path.Editor) && d.path.Editor.Len() == 0 {
				d.path.Focus(gtx)
			}
			return dimensions
		},
		func(gtx layout.Context) layout.Dimensions { return d.cancel.Layout(gtx, th.Theme) },
		func(gtx layout.Context) layout.Dimensions { return d.add.Layout(gtx, th.Theme) },
	)
	if d.dialog.Closed() {
		d.shown = false
	}
}

type forgetDialog struct {
	project protocol.ProjectInfo
	confirm kit.Confirm
}

func (d *forgetDialog) open(project protocol.ProjectInfo) {
	d.project, d.confirm.Dialog.Open, d.confirm.Danger = project, true, true
}

func (d *forgetDialog) layout(gtx layout.Context, e *env.Env, page *pageState) {
	if d.project.ID == "" {
		return
	}
	body := i18n.Tf("Rashin stops tracking %s. Its files, its repository and its worktrees stay on disk.", d.project.Name)
	if d.confirm.Layout(gtx, e.Theme.Theme, i18n.T("Forget this project?"), body, i18n.T("Forget"), "") {
		id := d.project.ID
		e.Call(protocol.MProjectsRemove, protocol.ProjectRef{Project: id}, new(protocol.Empty), func(err error) {
			if err != nil {
				e.Notify(err.Error())
				return
			}
			if page.project == id {
				e.NavigateWork("", TabOverview, "")
			}
		})
	}
	if d.confirm.Closed() {
		d.project = protocol.ProjectInfo{}
	}
}

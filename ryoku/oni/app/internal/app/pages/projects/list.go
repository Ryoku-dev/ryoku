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

const listFoot = 48

// List is the sidebar: the projects with where they are and how many
// checkouts each has, and Add a project at its foot. A project's checkouts
// and views live in its pane.
func (p *Page) List(gtx layout.Context, e *env.Env) look.ListDimensions {
	state := &p.state
	state.visit(e)
	th := e.Theme
	snapshot := e.Snapshot()
	rows := make([]look.SideRow, 0, len(snapshot.Projects))
	for _, project := range snapshot.Projects {
		rows = append(rows, projectRow(snapshot, project))
	}
	size := gtx.Constraints.Max
	foot := gtx.Dp(listFoot)
	state.list.Empty = i18n.T("Projects you add are listed here.")
	var dimensions look.ListDimensions
	look.Place(gtx, image.Rect(0, 0, size.X, max(0, size.Y-foot)), func(gtx layout.Context) layout.Dimensions {
		dimensions = state.list.Layout(gtx, th, e.Overlays, []look.SideGroup{{Rows: rows}}, state.project)
		return dimensions.Dimensions
	})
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
	state.addRow.Kind, state.addRow.Small, state.addRow.Icon, state.addRow.Label = kit.PlaqueQuiet, true, look.Icon.Add, i18n.T("Add a project")
	if state.addRow.Clicked(gtx) {
		state.add.open()
	}
	look.FillRect(gtx, image.Rect(0, size.Y-foot, size.X, size.Y-foot+max(1, gtx.Dp(1))), th.R.Vein)
	look.Place(gtx, image.Rect(0, size.Y-foot, size.X, size.Y), func(gtx layout.Context) layout.Dimensions {
		return look.MiddleLeft(gtx, gtx.Dp(th.Sp.S1), foot, func(gtx layout.Context) layout.Dimensions {
			return state.addRow.Layout(gtx, th.Theme)
		})
	})
	dimensions.Dimensions = layout.Dimensions{Size: size}
	return dimensions
}

// a project's row: its name, where it lives and its checkouts; a chat at
// work in any of them flakes, one that waits on the person marks the row
func projectRow(snapshot appstate.Snapshot, project protocol.ProjectInfo) look.SideRow {
	row := look.SideRow{ID: project.ID, Title: project.Name, Icon: look.Icon.Folder, Menu: true, Facts: paths.Short(project.Root)}
	worktrees, read := snapshot.Worktrees[project.ID]
	if read {
		count := i18n.T("1 checkout")
		if len(worktrees) != 1 {
			count = i18n.Tf("%d checkouts", len(worktrees))
		}
		row.Facts += " · " + count
	}
	if project.Attention > 0 {
		row.Tone = palette.Attention
	}
	for _, worktree := range worktrees {
		for _, id := range worktree.Sessions {
			switch snapshot.Sessions[id].State {
			case protocol.StateWorking:
				row.Working = true
			case protocol.StateWaiting:
				row.Tone = palette.Attention
			}
		}
	}
	return row
}

func (p *pageState) openProjectMenu(e *env.Env, project string, anchor image.Rectangle) {
	info := protocol.ProjectInfo{}
	for _, candidate := range e.Snapshot().Projects {
		if candidate.ID == project {
			info = candidate
		}
	}
	items := []kit.MenuItem{
		{Icon: look.Icon.Add, Label: i18n.T("New worktree"), Disabled: !info.Git},
		{Icon: look.Icon.Folder, Label: i18n.T("Open folder")},
		{Icon: look.Icon.Terminal, Label: i18n.T("Open in terminal")},
		{Divider: true},
		{Icon: look.Icon.Close, Label: i18n.T("Forget project"), Danger: true},
	}
	tag := &p.listMenu
	e.Overlays.Open(tag, anchor, look.Placement{}, func(gtx layout.Context) layout.Dimensions {
		dimensions := p.listMenu.Layout(gtx, e.Theme.Theme, items)
		if item, ok := p.listMenu.Clicked(gtx); ok {
			e.Overlays.Close(tag)
			switch item {
			case 0:
				e.NavigateWork(project, TabOverview, "")
				p.create.open(e, p, info, nil)
			case 1:
				e.OpenFolder(info.Root)
			case 2:
				e.OpenTerminal(info.Root)
			case 4:
				p.forget.open(info)
			}
		}
		return dimensions
	})
}

// addDialog adds a project: a folder typed, pasted or picked with the
// chooser beside the field
type addDialog struct {
	dialog      kit.Dialog
	path        env.PathField
	add, cancel kit.Plaque
	start       kit.Plaque
	focused     bool
}

func (d *addDialog) open() {
	d.dialog.Open, d.focused = true, false
	d.path.SetText("")
	d.path.Editor.SingleLine, d.path.Editor.Submit = true, true
}

func (d *addDialog) submit(e *env.Env, folder string) {
	var added protocol.ProjectInfo
	e.Call(protocol.MProjectsAdd, protocol.ProjectAddParams{Path: folder}, &added, func(err error) {
		if err != nil {
			e.Notify(err.Error())
			return
		}
		e.Notify(i18n.Tf("%s is in Work now.", added.Name))
		e.NavigateWork(added.ID, TabOverview, "")
	})
}

func (d *addDialog) layout(gtx layout.Context, e *env.Env, page *pageState) {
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
	d.path.Label, d.path.Placeholder = i18n.T("Folder"), "~/Work/project"
	d.path.Help = i18n.T("A folder inside a Git repository. Work adds the whole repository, with every checkout of it.")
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
	d.dialog.Width = 520
	d.dialog.Layout(gtx, th.Theme, i18n.T("Add a project"),
		func(gtx layout.Context) layout.Dimensions {
			// the dialog takes the keyboard as it opens; the field takes it from there
			if d.dialog.Open && !d.focused && !gtx.Focused(&d.path.Editor) && d.path.Editor.Len() == 0 {
				d.path.Focus(gtx)
			} else if gtx.Focused(&d.path.Editor) {
				d.focused = true
			}
			return d.path.Layout(gtx, e)
		},
		func(gtx layout.Context) layout.Dimensions { return d.cancel.Layout(gtx, th.Theme) },
		func(gtx layout.Context) layout.Dimensions {
			if folder == "" {
				gtx = gtx.Disabled()
			}
			return d.add.Layout(gtx, th.Theme)
		},
	)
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
	body := i18n.Tf("Work stops listing %s. Its files, its repository and its worktrees stay on disk.", d.project.Name)
	if d.confirm.Layout(gtx, e.Theme.Theme, i18n.T("Forget this project?"), body, i18n.T("Forget"), "") {
		id := d.project.ID
		e.Call(protocol.MProjectsRemove, protocol.ProjectRef{Project: id}, new(protocol.Empty), func(err error) {
			if err != nil {
				e.Notify(err.Error())
				return
			}
			if page.project == id {
				page.project = ""
				for _, next := range e.Snapshot().Projects {
					if next.ID != id {
						e.NavigateWork(next.ID, TabOverview, "")
						break
					}
				}
			}
		})
	}
	if d.confirm.Closed() {
		d.project = protocol.ProjectInfo{}
	}
}

// Package projects is Work: the Git projects the person added, every
// checkout of each (the main one and its worktrees) with what happens in
// it, the changes of a checkout with their diff, its recent commits, and the
// project's settings. It reads through Ryoni's work methods, which onid
// answers from the person's own repositories while it serves them; nothing
// is read on a timer, only when the page is shown and after an action.
package projects

import (
	"gioui.org/layout"

	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
)

// Project views, as navigation names them. Graph, Tasks and Activity were
// views once; a link that names them lands on the nearest one now.
const (
	TabOverview = env.ViewOverview
	TabChanges  = env.ViewChanges
	TabHistory  = env.ViewHistory
	TabSettings = env.ViewSettings
)

// Page is the Work destination.
type Page struct {
	state pageState
}

// New returns the page with no project open.
func New() *Page {
	page := &Page{}
	page.state.init()
	return page
}

// Open shows a project's view, on a checkout when one is named. An empty
// project shows the page without one.
func (p *Page) Open(e *env.Env, project, view, worktree string) {
	p.state.open(e, project, view, worktree)
}

// Home is where the destination opens: the project last shown if it is still
// here, otherwise the first one. Work has no page of its own above them.
func (p *Page) Home(e *env.Env) (project, view, worktree string, ok bool) {
	projects := e.Snapshot().Projects
	for _, info := range projects {
		if info.ID == p.state.project {
			return p.state.project, p.state.tab, p.state.worktree, true
		}
	}
	if len(projects) == 0 {
		return "", "", "", false
	}
	return projects[0].ID, TabOverview, "", true
}

// Hidden tells the page it left the screen; it reads everything again the
// next time it is shown.
func (p *Page) Hidden(e *env.Env) { p.state.hidden(e) }

// Content draws the open project, or the way to add the first one.
func (p *Page) Content(gtx layout.Context, e *env.Env) layout.Dimensions {
	return p.state.layout(gtx, e)
}

// New asks for a folder to add as a project.
func (p *Page) New(e *env.Env) { p.state.add.open() }

// NewLabel names the New action.
func (p *Page) NewLabel() string { return i18n.T("New project") }

// Overlay draws the page's dialogs over the whole window, so a dialog dims
// everything it interrupts, and reports whether one is open.
func (p *Page) Overlay(gtx layout.Context, e *env.Env) bool {
	state := &p.state
	state.add.layout(gtx, e, state)
	state.forget.layout(gtx, e, state)
	state.create.layout(gtx, e, state)
	state.remove.layout(gtx, e, state)
	return look.AnyOpen(&state.add.dialog, &state.forget.confirm.Dialog, &state.create.dialog, &state.remove.dialog)
}

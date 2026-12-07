// Package teams is the Teams destination: every team as a row beside the
// selected one, a team's own page with its overview, tasks, members and
// settings, and the draft that creates a team from a template.
package teams

import (
	"slices"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/pages/teamsui"
	"ryoku/oni/app/internal/protocol"
)

// the views of a team page in the order its tabs stand; members has no name in env, its route is its own
const teamMembers = "members"

var teamViews = [...]string{env.TeamOverview, env.TeamWork, teamMembers, env.TeamSettings}

// Page is the Teams destination.
type Page struct {
	place env.TeamsPlace

	header look.PaneHeader
	tabs   kit.Tabs
	rise   look.Rise

	templates teamsui.Templates

	board    board
	overview overview
	work     workTab
	members  membersTab
	settings settingsTab
	draft    draft

	member  memberDialog
	drop    dropMember
	remove  removeTeam
	imports importDialog
}

// New returns the page showing every team.
func New() *Page { return &Page{} }

// Select shows a place of the Teams destination: the board, a team's view or
// the draft of a new team. A team's routines are its Tasks, its spend is on
// its Overview.
func (p *Page) Select(e *env.Env, place env.TeamsPlace) {
	switch place.View {
	case env.TeamRoutines:
		place.View = env.TeamWork
	case env.TeamSpend:
		place.View = env.TeamOverview
	}
	if !slices.Contains(teamViews[:], place.View) {
		place.View = env.TeamOverview
	}
	if place.Draft == env.DraftTeam {
		p.draft.open(place.Template)
	}
	// opening a team's page reads its folder again, the folder has no event of its own
	p.overview.files.stale()
	if place.Team != "" {
		p.board.selected = place.Team
	}
	p.place = place
}

func (p *Page) teamViewName(index int) string {
	return [...]string{i18n.T("Overview"), i18n.T("Tasks"), i18n.T("Members"), i18n.T("Settings")}[index]
}

// Content draws the draft, the open team or the board of every team.
func (p *Page) Content(gtx layout.Context, e *env.Env) layout.Dimensions {
	if p.place.Draft == env.DraftTeam {
		return p.draft.layout(gtx, e, p)
	}
	if team, ok := teamsui.TeamByID(e.Snapshot().Teams, p.place.Team); ok {
		return p.layoutTeam(gtx, e, team)
	}
	return p.board.layout(gtx, e, p)
}

// New opens the draft of a new team.
func (p *Page) New(e *env.Env) {
	e.NavigateTeams(env.TeamsPlace{Tab: protocol.TabTeams, Draft: env.DraftTeam})
}

// NewLabel names the New action.
func (p *Page) NewLabel() string { return i18n.T("New team") }

// Overlay draws the page's dialogs over the whole window and reports whether
// one is open.
func (p *Page) Overlay(gtx layout.Context, e *env.Env) bool {
	p.member.layout(gtx, e)
	p.drop.layout(gtx, e)
	p.remove.layout(gtx, e)
	p.imports.layout(gtx, e)
	return look.AnyOpen(&p.member.dialog, &p.drop.confirm.Dialog, &p.remove.confirm.Dialog, &p.imports.dialog)
}

// the Overview's Memory section previews the team's brief beside the content
func (p *Page) HasPanel(e *env.Env) bool {
	_, ok := teamsui.TeamByID(e.Snapshot().Teams, p.place.Team)
	return ok && p.place.Draft == "" && p.place.View == env.TeamOverview && p.overview.memory.sheet.IsOpen()
}

func (p *Page) Panel(gtx layout.Context, e *env.Env) layout.Dimensions {
	team, _ := teamsui.TeamByID(e.Snapshot().Teams, p.place.Team)
	return p.overview.memory.layoutSheet(gtx, e, team)
}

func openTeam(e *env.Env, team, view string) {
	e.NavigateTeams(env.TeamsPlace{Tab: protocol.TabTeams, Team: team, View: view})
}

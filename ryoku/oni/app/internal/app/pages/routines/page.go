// Package routines is the Routines destination: what the teams do by
// themselves on a schedule, as a list beside the editor of the one open.
package routines

import (
	"time"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/pages/teamsui"
	"ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/protocol"
)

type Page struct {
	// selected is the routine the place opened, "" when the first one stands open
	selected string
	// narrower than the split, the editor takes the pane while open
	open bool

	header  look.PaneHeader
	list    look.SideList
	rowMenu kit.Menu
	rise    look.Rise
	empty   kit.Plaque

	editor editor
	remove removeDialog

	schedules teamsui.Schedules
}

func New() *Page { return &Page{} }

func (p *Page) Select(e *env.Env, place env.TeamsPlace) {
	switch {
	case place.Draft == env.DraftRoutine:
		p.selected, p.open = "", true
		// a draft in progress survives a second visit to its own place
		if !p.editor.creating || (place.Team != "" && place.Team != p.editor.teamID) {
			p.editor.startNew(e.Snapshot(), place.Team)
		}
	case place.Routine != "":
		p.selected, p.open = place.Routine, true
		p.editor.open(place.Routine)
	default:
		p.selected, p.open = "", false
		p.editor.close()
	}
}

// Routines is its own list, so the sidebar keeps none for it
func (p *Page) List(gtx layout.Context, e *env.Env) look.ListDimensions { return look.ListDimensions{} }

func (p *Page) Content(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Theme
	snapshot := e.Snapshot()
	groups, first := p.groups(gtx, e, snapshot)
	// with nothing chosen the first routine stands open
	if !p.editor.creating && p.editor.id == "" && first != "" {
		p.editor.open(first)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			content := look.PaneHeaderContent{
				Title:   i18n.T("Routines"),
				State:   stateSentence(gtx.Now, snapshot, &p.schedules),
				Actions: []look.HeaderAction{{Icon: look.Icon.Add, Label: i18n.T("New routine"), Description: i18n.T("New routine")}},
			}
			dimensions := p.header.Layout(gtx, th, e.Overlays, content)
			if _, ok := p.header.ActionClicked(); ok {
				p.New(e)
			}
			return dimensions
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if len(groups) == 0 && !p.editor.creating {
				return p.layoutEmpty(gtx, e, len(snapshot.Teams) > 0 || e.Feature("schedules"))
			}
			narrow := gtx.Constraints.Max.X < gtx.Dp(splitFrom)
			return listDetail(gtx, th, p.open,
				func(gtx layout.Context) layout.Dimensions { return p.layoutList(gtx, e, groups) },
				func(gtx layout.Context) layout.Dimensions { return p.layoutDetail(gtx, e, narrow) },
			)
		}),
	)
}

// the editor of the open routine, or of the new one
func (p *Page) layoutDetail(gtx layout.Context, e *env.Env, narrow bool) layout.Dimensions {
	key := p.editor.id
	if p.editor.creating {
		key = env.DraftRoutine
	}
	return p.rise.Layout(gtx, e.Theme, key, 8, func(gtx layout.Context) layout.Dimensions {
		if p.editor.creating {
			return p.editor.layout(gtx, e, p, protocol.Routine{}, narrow)
		}
		routine, ok := p.editor.sync(e.Snapshot())
		if ok && visible(e.Snapshot(), routine) {
			return p.editor.layout(gtx, e, p, routine, narrow)
		}
		// a routine deleted while open goes; the list opens the next one
		if p.editor.loaded || ok {
			p.editor.close()
			if p.selected != "" {
				p.selected = ""
				openBoard(e)
			}
		}
		return layout.Dimensions{Size: gtx.Constraints.Max}
	})
}

func (p *Page) layoutEmpty(gtx layout.Context, e *env.Env, teams bool) layout.Dimensions {
	empty := kit.Empty{Icon: look.Icon.Routine, Actions: []*kit.Plaque{&p.empty}}
	p.empty.Kind = kit.PlaqueTonal
	if teams {
		empty.Title, empty.Body = i18n.T("No routine yet"), i18n.T("A routine gives a team a task on a clock, such as every weekday at 09:00.")
		p.empty.Label = i18n.T("New routine")
		if p.empty.Clicked(gtx) {
			p.New(e)
		}
	} else {
		empty.Title, empty.Body = i18n.T("No team yet"), i18n.T("A routine belongs to a team, so start one first.")
		p.empty.Label = i18n.T("Start a team")
		if p.empty.Clicked(gtx) {
			e.NavigateTeams(env.TeamsPlace{Tab: protocol.TabTeams, Draft: env.DraftTeam})
		}
	}
	return empty.Layout(gtx, e.Theme.Theme)
}

func (p *Page) New(e *env.Env) {
	e.NavigateTeams(env.TeamsPlace{Tab: protocol.TabRoutines, Draft: env.DraftRoutine})
}

func (p *Page) NewLabel() string { return i18n.T("New routine") }

func (p *Page) Overlay(gtx layout.Context, e *env.Env) bool {
	p.remove.layout(gtx, e, p)
	return look.AnyOpen(&p.remove.confirm.Dialog)
}

// what is on and when it next runs, in one sentence
func stateSentence(now time.Time, snapshot state.Snapshot, schedules *teamsui.Schedules) string {
	if len(snapshot.Routines) == 0 {
		return i18n.T("No routine yet.")
	}
	on := teamsui.EnabledRoutines(snapshot)
	next, ok := nextRun(now, snapshot, schedules)
	switch {
	case on == 0:
		return i18n.T("No routine is on.")
	case !ok && on == 1:
		return i18n.T("One routine is on, and its team is paused.")
	case !ok:
		return i18n.Tf("%s routines are on, and their teams are paused.", look.CountStart(on))
	case on == 1:
		return i18n.Tf("One routine is on and runs %s.", look.Until(now, next))
	}
	return i18n.Tf("%s routines are on, the next runs %s.", look.CountStart(on), look.Until(now, next))
}

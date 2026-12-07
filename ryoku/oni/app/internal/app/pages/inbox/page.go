// Package inbox is the home of Teams mode: what needs the user, what works
// now and the reports their teams sent back, as one list beside the item
// open in it.
package inbox

import (
	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/pages/teamsui"
	"ryoku/oni/app/internal/protocol"
)

type Page struct {
	header      look.PaneHeader
	list        look.SideList
	detail      look.Scroller
	needs       teamsui.NeedCards
	suggestions teamsui.Suggestions
	presence    teamsui.Presence

	// the open row, "" until one is chosen, which opens the first
	selected string
	// the row the detail last showed, so a new one starts at its top
	shown string
	// narrower than the split, the detail takes the pane while open
	open bool
	// a need, or a task whose need, to open on the next frame
	reveal string

	back, task, empty kit.Plaque
}

func New() *Page { return &Page{} }

// a place naming a task opens what that task waits on
func (p *Page) Select(e *env.Env, place env.TeamsPlace) {
	if place.Task != "" {
		p.reveal = place.Task
	}
}

// the Inbox is its own list, so the sidebar keeps none for it
func (p *Page) List(gtx layout.Context, e *env.Env) look.ListDimensions { return look.ListDimensions{} }

func (p *Page) Content(gtx layout.Context, e *env.Env) layout.Dimensions {
	snapshot := e.Snapshot()
	needs := p.needs.Shown(p.waiting(e))
	rows := p.rows(gtx, e, snapshot, needs)
	current, found := rows.find(p.selected)
	if !found && len(rows.entries) > 0 {
		current = rows.entries[0]
	}
	if current.id != p.shown {
		p.shown, p.detail.Position = current.id, layout.Position{}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			content := look.PaneHeaderContent{
				Title:   i18n.T("Inbox"),
				State:   stateSentence(p.needs.Open(needs), len(teamsui.Working(snapshot))),
				Actions: []look.HeaderAction{{Icon: look.Icon.Add, Label: i18n.T("New task")}},
			}
			dimensions := p.header.Layout(gtx, e.Theme, e.Overlays, content)
			if _, ok := p.header.ActionClicked(); ok {
				e.NewTeamTask("")
			}
			return dimensions
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if len(rows.entries) == 0 {
				return p.layoutEmpty(gtx, e, len(snapshot.Teams) > 0)
			}
			narrow := gtx.Constraints.Max.X < gtx.Dp(splitFrom)
			return listDetail(gtx, e.Theme, p.open,
				func(gtx layout.Context) layout.Dimensions { return p.layoutList(gtx, e, rows) },
				func(gtx layout.Context) layout.Dimensions { return p.layoutDetail(gtx, e, current, narrow) },
			)
		}),
	)
}

// what needs the user, with the memories waiting to be kept or dismissed among them
func (p *Page) waiting(e *env.Env) []teamsui.Need {
	p.suggestions.Want(e)
	return teamsui.WithSuggestions(teamsui.Needs(e.Snapshot()), p.suggestions.Needs())
}

// Count is how many items wait in the Inbox: every need, and one for each place memories were suggested from.
func (p *Page) Count(e *env.Env) int { return len(p.waiting(e)) }

func (p *Page) New(e *env.Env) { e.NewTeamTask("") }

func (p *Page) NewLabel() string { return i18n.T("New task") }

// the inbox decides inline, it opens no dialog of its own
func (p *Page) Overlay(gtx layout.Context, e *env.Env) bool { return false }

// what is true now, in one sentence
func stateSentence(needs, working int) string {
	switch {
	case needs == 1:
		return i18n.T("One thing needs you.")
	case needs > 1:
		return i18n.Tf("%s things need you.", look.CountStart(needs))
	case working > 0:
		return i18n.T("Your teams are at work.")
	}
	return i18n.T("All quiet.")
}

func (p *Page) layoutEmpty(gtx layout.Context, e *env.Env, teams bool) layout.Dimensions {
	empty := kit.Empty{Icon: look.Icon.Inbox, Actions: []*kit.Plaque{&p.empty}}
	p.empty.Kind = kit.PlaqueTonal
	if teams {
		empty.Title, empty.Body = i18n.T("Nothing needs you"), i18n.T("What your teams ask of you and the reports they send back land here.")
		p.empty.Label = i18n.T("New task")
		if p.empty.Clicked(gtx) {
			e.NewTeamTask("")
		}
	} else {
		empty.Title, empty.Body = i18n.T("No team yet"), i18n.T("Start a team, and what it asks of you lands here.")
		p.empty.Label = i18n.T("Start a team")
		if p.empty.Clicked(gtx) {
			e.NavigateTeams(env.TeamsPlace{Tab: protocol.TabTeams, Draft: env.DraftTeam})
		}
	}
	return empty.Layout(gtx, e.Theme.Theme)
}

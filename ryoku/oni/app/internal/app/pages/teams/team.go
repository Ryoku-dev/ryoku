package teams

import (
	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/pages/teamsui"
	"ryoku/oni/app/internal/protocol"
)

func (p *Page) layoutTeam(gtx layout.Context, e *env.Env, team protocol.Team) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return p.layoutTeamHeader(gtx, e, team) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return p.layoutTeamTabs(gtx, e, team) }),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = gtx.Constraints.Max
			return p.rise.Layout(gtx, e.Theme, team.ID+"\x00"+p.place.View, 8, func(gtx layout.Context) layout.Dimensions {
				return p.layoutTeamView(gtx, e, team)
			})
		}),
	)
}

// the team's name and state, its one gold action, Pause, and the rest in the menu
func (p *Page) layoutTeamHeader(gtx layout.Context, e *env.Env, team protocol.Team) layout.Dimensions {
	pause := look.HeaderAction{Icon: look.Icon.Pause, Label: i18n.T("Pause"), Description: i18n.T("Pause the team: its running tasks stop and its routines wait")}
	if team.Paused {
		pause = look.HeaderAction{Icon: look.Icon.Play, Label: i18n.T("Resume"), Description: i18n.T("Let the team work again")}
		if team.PauseReason == protocol.PausedByBudget {
			pause.Description = i18n.Tf("Raise the limit to %s tokens a month and let the team work again", teamsui.Tokens(raisedLimit(team)))
		}
	}
	content := look.PaneHeaderContent{
		Title: team.Name,
		Actions: []look.HeaderAction{
			{Icon: look.Icon.Add, Label: i18n.T("Give a task"), Gold: true},
			pause,
		},
		Menu: []kit.MenuItem{
			{Icon: look.Icon.FolderOpen, Label: i18n.T("Open the folder")},
			{Icon: look.Icon.Export, Label: i18n.T("Export team")},
			{Divider: true},
			{Icon: look.Icon.Delete, Label: i18n.T("Delete team"), Danger: true},
		},
	}
	content.Claim, content.ClaimTone, _ = teamsui.TeamStanding(team)
	dimensions := p.header.Layout(gtx, e.Theme, e.Overlays, content)
	if index, ok := p.header.ActionClicked(); ok {
		if index == 0 {
			e.NewTeamTask(team.ID)
		} else {
			togglePause(e, team)
		}
	}
	if item, ok := p.header.MenuClicked(); ok {
		switch item {
		case 0:
			e.OpenFolder(team.Folder)
		case 1:
			exportTeam(e, team)
		default:
			p.remove.open(team)
		}
	}
	return dimensions
}

// the tabs stand in a 44 strip on the header's inset
func (p *Page) layoutTeamTabs(gtx layout.Context, e *env.Env, team protocol.Team) layout.Dimensions {
	th := e.Theme
	p.tabs.Labels = p.tabs.Labels[:0]
	for index := range teamViews {
		p.tabs.Labels = append(p.tabs.Labels, p.teamViewName(index))
		if teamViews[index] == p.place.View {
			p.tabs.Selected = index
		}
	}
	dimensions := layout.Inset{Left: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return p.tabs.Layout(gtx, th.Theme)
	})
	if index, changed := p.tabs.Changed(); changed && index < len(teamViews) {
		openTeam(e, team.ID, teamViews[index])
	}
	return dimensions
}

func (p *Page) layoutTeamView(gtx layout.Context, e *env.Env, team protocol.Team) layout.Dimensions {
	switch p.place.View {
	case env.TeamWork:
		return p.work.layout(gtx, e, team)
	case teamMembers:
		return p.members.layout(gtx, e, p, team)
	case env.TeamSettings:
		return p.settings.layout(gtx, e, p, team)
	default:
		return p.overview.layout(gtx, e, p, team)
	}
}

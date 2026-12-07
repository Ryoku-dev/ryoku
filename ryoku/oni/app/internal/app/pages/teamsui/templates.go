package teamsui

import (
	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/protocol"
)

// Templates are the ready-made teams, asked of the daemon once for each
// connection to it.
type Templates struct {
	list  []protocol.TeamTemplate
	asked bool
	epoch int
}

// the templates, empty until the daemon answers; a refusal is told once and
// not asked again until the connection changes
func (t *Templates) List(e *env.Env) []protocol.TeamTemplate {
	snapshot := e.Snapshot()
	if snapshot.Connection == state.Ready && (!t.asked || t.epoch != snapshot.Epoch) {
		t.asked, t.epoch = true, snapshot.Epoch
		var result protocol.TeamTemplatesResult
		e.Call(protocol.MTeamsTemplates, protocol.Empty{}, &result, func(err error) {
			if err != nil {
				e.Notify(err.Error())
				return
			}
			t.list = result.Templates
		})
	}
	return t.list
}

// a template's purpose says what the team would be for; the blank one has
// none, so its description stands in
func TemplateLine(template protocol.TeamTemplate) string {
	if template.Purpose != "" {
		return template.Purpose
	}
	return template.Description
}

// the templates of one level, in the order the daemon offers them; the level is empty for the blank one
type templateGroup struct {
	level     string
	templates []protocol.TeamTemplate
}

// the levels in the order they are offered; a template of no level known here stands last with the blank one
var templateLevels = []string{protocol.LevelLight, protocol.LevelMedium, protocol.LevelAdvanced, ""}

// light first and the blank one last, so the picker reads from what asks least to what asks most
func templateGroups(templates []protocol.TeamTemplate) []templateGroup {
	groups := make([]templateGroup, 0, len(templateLevels))
	for _, level := range templateLevels {
		group := templateGroup{level: level}
		for _, template := range templates {
			if templateLevel(template) == level {
				group.templates = append(group.templates, template)
			}
		}
		if len(group.templates) > 0 {
			groups = append(groups, group)
		}
	}
	return groups
}

func templateLevel(template protocol.TeamTemplate) string {
	switch template.Level {
	case protocol.LevelLight, protocol.LevelMedium, protocol.LevelAdvanced:
		return template.Level
	}
	return ""
}

// a group's name and, for a level, one line on what it asks of the user
func levelHeader(th *look.Theme, level string) layout.Widget {
	title, line := i18n.T("From scratch"), ""
	switch level {
	case protocol.LevelLight:
		title, line = i18n.T("Light"), i18n.T("One member and nothing to set up first")
	case protocol.LevelMedium:
		title, line = i18n.T("Medium"), i18n.T("A lead who hands work to a member, and a credential it may ask for")
	case protocol.LevelAdvanced:
		title, line = i18n.T("Advanced"), i18n.T("Members on different models, with routines and the credentials they need")
	}
	return func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{layout.Rigid(look.SectionHead(th, look.Head{Title: title}))}
		if line != "" {
			children = append(children, layout.Rigid(look.Paragraph(th, th.T.Detail, th.R.Fg3, line)))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

// LayoutGroups lays the templates out under their level headers, each template drawn by row.
func LayoutGroups(gtx layout.Context, th *look.Theme, templates []protocol.TeamTemplate, row func(gtx layout.Context, template protocol.TeamTemplate) layout.Dimensions) layout.Dimensions {
	groups := templateGroups(templates)
	var children []layout.FlexChild
	for index, group := range groups {
		if index > 0 {
			children = append(children, layout.Rigid(layout.Spacer{Height: th.Sp.S3}.Layout))
		}
		children = append(children,
			layout.Rigid(levelHeader(th, group.level)),
			layout.Rigid(layout.Spacer{Height: th.Sp.S2}.Layout),
		)
		for position, template := range group.templates {
			if position > 0 {
				children = append(children, layout.Rigid(layout.Spacer{Height: rowGap}.Layout))
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return row(gtx, template) }))
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// TeamStart offers the templates to start a first team from, each row
// opening the draft of a new team filled from it.
type TeamStart struct {
	rows FlatRows
}

func (s *TeamStart) Layout(gtx layout.Context, e *env.Env, templates []protocol.TeamTemplate) layout.Dimensions {
	th := e.Theme
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	children := []layout.FlexChild{
		layout.Rigid(kit.Text(th.Theme, th.T.Title, th.R.Fg, i18n.T("Start a team"))),
		layout.Rigid(layout.Spacer{Height: th.Sp.S4}.Layout),
	}
	if len(templates) == 0 {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return look.SkeletonRows(gtx, th, 5, true)
		}))
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return LayoutGroups(gtx, th, templates, func(gtx layout.Context, template protocol.TeamTemplate) layout.Dimensions {
			row := s.rows.Row(template.ID)
			if row.Clicked(gtx) {
				e.NavigateTeams(env.TeamsPlace{Tab: protocol.TabTeams, Draft: env.DraftTeam, Template: template.ID})
			}
			return row.Layout(gtx, th, RowContent{Title: template.Name, Facts: TemplateLine(template)}, false)
		})
	}))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

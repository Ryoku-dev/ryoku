package teams

import (
	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/pages/teamsui"
	appstate "ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/protocol"
)

// the team's members as one slab of rows, the lead first, each with what it is at and its edit and remove
type membersTab struct {
	scroll look.Scroller
	rows   map[string]*memberRow
	add    kit.Plaque
	every  kit.Plaque
}

type memberRow struct {
	edit, drop kit.IconPlaque
}

func (m *membersTab) row(id string) *memberRow {
	if m.rows == nil {
		m.rows = make(map[string]*memberRow)
	}
	row := m.rows[id]
	if row == nil {
		row = new(memberRow)
		m.rows[id] = row
	}
	return row
}

func (m *membersTab) layout(gtx layout.Context, e *env.Env, p *Page, team protocol.Team) layout.Dimensions {
	th := e.Theme
	snapshot := e.Snapshot()
	lead, leadIndex := teamsui.Lead(team.Members)
	ordered := make([]protocol.Member, 0, len(team.Members))
	if leadIndex >= 0 {
		ordered = append(ordered, lead)
	}
	for index, member := range team.Members {
		if index != leadIndex {
			ordered = append(ordered, member)
		}
	}
	rows := make([]look.Setting, 0, len(ordered))
	for _, member := range ordered {
		rows = append(rows, m.memberSetting(gtx, e, p, snapshot, team, member))
	}
	full := len(team.Members) >= membersMax
	m.add.Kind, m.add.Small, m.add.Icon, m.add.Label = kit.PlaqueQuiet, true, look.Icon.Add, i18n.T("Add member")
	m.every.Kind, m.every.Small, m.every.Label = kit.PlaqueQuiet, true, i18n.T("Set every member's model")
	if m.add.Clicked(gtx) && !full {
		p.addMember(team)
	}
	if m.every.Clicked(gtx) && len(team.Members) > 0 {
		p.setEveryEngine(team)
	}
	return m.scroll.Layout(gtx, th, 1, func(gtx layout.Context, _ int) layout.Dimensions {
		return pageInset(gtx, e, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return look.SettingsSlab(gtx, th, rows) }),
				layout.Rigid(layout.Spacer{Height: th.Sp.S3}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if full {
								gtx = gtx.Disabled()
							}
							return m.add.Layout(gtx, th.Theme)
						}),
						layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return m.every.Layout(gtx, th.Theme) }),
					)
				}),
			)
		})
	})
}

// a member: its name, then lead, title and model in one line, then what it is at, Edit and Remove
func (m *membersTab) memberSetting(gtx layout.Context, e *env.Env, p *Page, snapshot appstate.Snapshot, team protocol.Team, member protocol.Member) look.Setting {
	th := e.Theme
	row := m.row(member.ID)
	row.edit.Kind, row.edit.Small, row.edit.Icon = kit.PlaqueQuiet, true, look.Icon.Rename
	row.edit.Description = i18n.Tf("Edit %s", member.Name)
	row.drop.Kind, row.drop.Small, row.drop.Icon = kit.PlaqueQuiet, true, look.Icon.Delete
	row.drop.Description = i18n.Tf("Remove %s", member.Name)
	if row.edit.Clicked(gtx) {
		p.editMember(team, member)
	}
	if row.drop.Clicked(gtx) && len(team.Members) > 1 {
		p.removeMember(team, member)
	}
	engine := teamsui.MemberEngine(snapshot, member)
	model := engine.Line()
	if engine.Missing {
		model = i18n.Tf("%s cannot run now", engine.Short())
	}
	role := ""
	if member.Lead {
		role = i18n.T("Lead")
	}
	var word string
	var tone palette.Tone
	working := false
	if task, ok := teamsui.MemberTask(snapshot, team.ID, member); ok {
		word, tone, working = teamsui.TaskStanding(task)
	}
	return look.Setting{
		Title:  member.Name,
		Detail: look.Clauses(role, member.Title, model),
		Control: func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(teamsui.Claim(th, word, tone, working)),
				layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return row.edit.Layout(gtx, th.Theme) }),
				layout.Rigid(layout.Spacer{Width: th.Sp.S1}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if len(team.Members) <= 1 {
						gtx = gtx.Disabled()
					}
					return row.drop.Layout(gtx, th.Theme)
				}),
			)
		},
	}
}

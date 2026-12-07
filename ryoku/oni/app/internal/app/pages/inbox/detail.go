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

// how much of a report the detail reads before Open the task
const reportLines = 12

func (p *Page) layoutList(gtx layout.Context, e *env.Env, rows rowSet) layout.Dimensions {
	th := e.Theme
	p.list.LocalSelection = true
	selected := p.selected
	if _, ok := rows.find(selected); !ok && len(rows.entries) > 0 {
		selected = rows.entries[0].id
	}
	dimensions := layout.Inset{Top: th.Sp.S2, Left: th.Sp.S2, Right: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = gtx.Constraints.Max
		return p.list.Layout(gtx, th, e.Overlays, rows.groups, selected).Dimensions
	})
	for _, event := range p.list.Events() {
		if event.Kind != look.SideOpen {
			continue
		}
		p.selected, p.open = event.ID, true
		// opening a report reads it, as opening its task does
		if item, ok := rows.find(event.ID); ok && item.need == nil && item.task.Report != nil && !item.task.Read {
			e.Call(protocol.MTeamsTaskRead, protocol.TeamTaskRef{ID: item.task.ID}, new(protocol.TeamTask), e.Report)
		}
	}
	return dimensions
}

// narrow, the detail stands alone in the pane and offers the way back to the list
func (p *Page) layoutDetail(gtx layout.Context, e *env.Env, item entry, narrow bool) layout.Dimensions {
	th := e.Theme
	return p.detail.Layout(gtx, th, 1, func(gtx layout.Context, _ int) layout.Dimensions {
		return look.ReadingColumn(gtx, e.Class, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: th.Sp.S4, Bottom: th.Sp.S5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				children := make([]layout.FlexChild, 0, 3)
				if narrow {
					p.back.Kind, p.back.Small, p.back.Icon, p.back.Label = kit.PlaqueQuiet, true, look.Icon.Back, i18n.T("Back")
					if p.back.Clicked(gtx) {
						p.open = false
					}
					children = append(children,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return p.back.Layout(gtx, th.Theme) }),
						layout.Rigid(layout.Spacer{Height: th.Sp.S3}.Layout),
					)
				}
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if item.need != nil {
						return p.needs.Layout(gtx, e, *item.need)
					}
					return p.layoutTask(gtx, e, *item.task)
				}))
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			})
		})
	})
}

// a task at work or a report: what it is, who and when, what it says, and the way to its page
func (p *Page) layoutTask(gtx layout.Context, e *env.Env, task protocol.TeamTask) layout.Dimensions {
	th := e.Theme
	snapshot := e.Snapshot()
	p.task.Kind, p.task.Small, p.task.Label = kit.PlaqueTonal, true, i18n.T("Open the task")
	if p.task.Clicked(gtx) {
		teamsui.OpenTask(e, task.ID)
	}
	title, facts := task.Title, teamsui.TaskFacts(snapshot, task)
	var body layout.Widget
	if task.Report != nil {
		title = reportTitle(task)
		facts = look.Clauses(facts, look.Ago(gtx.Now, task.Report.At))
		body = look.Paragraph(th, th.T.Body, th.R.Fg2, teamsui.Excerpt(task.Report.Body, reportLines))
	} else {
		live, _ := teamsui.TaskLive(snapshot, task)
		live.Member = teamsui.TeamName(snapshot.Teams, task.Team)
		if member := teamsui.MemberOf(snapshot, task.Team, task.Member); member != "" {
			live.Member = i18n.Tf("%s on %s", member, live.Member)
		}
		facts = ""
		body = func(gtx layout.Context) layout.Dimensions { return p.presence.Layout(gtx, th, live) }
	}
	children := []layout.FlexChild{layout.Rigid(look.Paragraph(th, th.T.Section, th.R.Fg, title))}
	if facts != "" {
		children = append(children, layout.Rigid(kit.Text(th.Theme, th.T.Caption, th.R.Fg3, facts)))
	}
	children = append(children,
		layout.Rigid(layout.Spacer{Height: th.Sp.S3}.Layout),
		layout.Rigid(body),
		layout.Rigid(layout.Spacer{Height: th.Sp.S4}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return p.task.Layout(gtx, th.Theme) }),
	)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

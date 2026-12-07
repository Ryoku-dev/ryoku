package teams

import (
	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/pages/teamsui"
	appstate "ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/protocol"
)

// the rows a section of the Overview shows at most; the rest are on Tasks
const overviewRows = 5

// what the team does, what it lacks, what it is at, what it reported and spent, what it keeps
type overview struct {
	scroll look.Scroller
	read   kit.Plaque
	tasks  teamsui.FlatRows
	runs   teamsui.FlatRows
	steps  nextSteps
	month  monthSection
	memory memorySection
	files  teamFiles
}

func (o *overview) layout(gtx layout.Context, e *env.Env, p *Page, team protocol.Team) layout.Dimensions {
	th := e.Theme
	snapshot := e.Snapshot()
	var purpose layout.Widget
	if team.Purpose != "" {
		purpose = func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: th.Sp.S5}.Layout(gtx, look.Paragraph(th, th.T.Body, th.R.Fg2, team.Purpose))
		}
	}
	widgets := []layout.Widget{
		purpose,
		o.steps.layout(gtx, e, snapshot, team),
		section(th, i18n.T("Now"), o.now(gtx, e, snapshot, team)),
		o.latestReport(gtx, e, snapshot, team),
		section(th, i18n.T("This month"), o.month.layout(gtx, e, p, team)),
		func(gtx layout.Context) layout.Dimensions { return o.memory.layout(gtx, e, team) },
		o.files.layout(gtx, e, snapshot, team),
	}
	return o.scroll.Layout(gtx, th, 1, func(gtx layout.Context, _ int) layout.Dimensions {
		return pageInset(gtx, e, func(gtx layout.Context) layout.Dimensions { return sections(gtx, widgets...) })
	})
}

func (o *overview) latestReport(gtx layout.Context, e *env.Env, snapshot appstate.Snapshot, team protocol.Team) layout.Widget {
	th := e.Theme
	task, ok := teamsui.NewestReport(snapshot, team.ID)
	if !ok {
		return nil
	}
	o.read.Kind, o.read.Small, o.read.Label = kit.PlaqueQuiet, true, i18n.T("Read the report")
	if o.read.Clicked(gtx) {
		teamsui.OpenTask(e, task.ID)
	}
	member, ago := teamsui.MemberName(team, task.Member), look.Ago(gtx.Now, task.Report.At)
	facts := look.Clauses(member, ago)
	// a quiet run reported only that nothing changed since the one before
	if task.Report.Quiet {
		facts = look.Clauses(member, ago, i18n.T("nothing new"))
	}
	return section(th, i18n.T("Latest report"), func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return kit.Label{Style: th.T.Row, Color: th.R.Fg, MaxLines: 1}.Layout(gtx, th.Theme, task.Report.Title)
					}),
					layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
					layout.Rigid(teamsui.Fact(th, facts)),
				)
			}),
			layout.Rigid(layout.Spacer{Height: th.Sp.S2}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.Label{Style: th.T.Detail, Color: th.R.Fg2, MaxLines: 3}.Layout(gtx, th.Theme, teamsui.Excerpt(task.Report.Body, 6))
			}),
			layout.Rigid(layout.Spacer{Height: th.Sp.S3}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return o.read.Layout(gtx, th.Theme) }),
		)
	})
}

// the team's tasks at work, then its coming runs; one quiet line when it has neither
func (o *overview) now(gtx layout.Context, e *env.Env, snapshot appstate.Snapshot, team protocol.Team) layout.Widget {
	th := e.Theme
	var rows []layout.Widget
	for _, task := range teamsui.Working(snapshot) {
		if task.Team == team.ID && len(rows) < overviewRows {
			rows = append(rows, taskRow(gtx, e, o.tasks.Row(task.ID), task))
		}
	}
	if !team.Paused {
		routines := teamsui.Upcoming(snapshot, team.ID)
		for _, routine := range routines[:min(len(routines), overviewRows)] {
			rows = append(rows, runRow(gtx, e, o.runs.Row(routine.ID), routine))
		}
	}
	if len(rows) == 0 {
		return quiet(th, i18n.T("Nothing is at work or planned."))
	}
	return teamsui.Rows(rows...)
}

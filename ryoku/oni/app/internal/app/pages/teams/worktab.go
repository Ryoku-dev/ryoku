package teams

import (
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/pages/teamsui"
	"ryoku/oni/app/internal/protocol"
)

// the team's tasks under a field that gives it one, then its schedule
type workTab struct {
	scroll look.Scroller
	brief  kit.TextField
	start  kit.Plaque
	board  teamsui.TaskBoard
	// the field was typed for this team, another team's page starts it empty
	team      string
	add       kit.Plaque
	routines  teamsui.FlatRows
	controls  map[string]*routineControls
	schedules teamsui.Schedules
}

// what stands at a routine row's end: its switch and Run now
type routineControls struct {
	enable teamsui.RoutineSwitch
	run    kit.IconPlaque
}

func (w *workTab) controlsOf(id string) *routineControls {
	if w.controls == nil {
		w.controls = make(map[string]*routineControls)
	}
	controls := w.controls[id]
	if controls == nil {
		controls = new(routineControls)
		w.controls[id] = controls
	}
	return controls
}

func (w *workTab) layout(gtx layout.Context, e *env.Env, team protocol.Team) layout.Dimensions {
	th := e.Theme
	if w.team != team.ID {
		w.team = team.ID
		w.brief.SetText("")
	}
	w.handle(gtx, e, team)
	w.board.Team, w.board.Flat, w.board.Empty = team.ID, true, i18n.T("No task yet.")
	rows, _ := w.board.Rows(gtx, e.Snapshot())
	schedule := w.schedule(gtx, e, team)
	return w.scroll.Layout(gtx, th, 2+rows, func(gtx layout.Context, index int) layout.Dimensions {
		return look.Centred(gtx, e.Class, pageWidth, func(gtx layout.Context) layout.Dimensions {
			switch {
			case index == 0:
				return layout.Inset{Top: th.Sp.S4, Bottom: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return w.layoutField(gtx, th, team)
				})
			case index == rows+1:
				return layout.Inset{Bottom: th.Sp.S5}.Layout(gtx, schedule)
			}
			return w.board.LayoutRow(gtx, e, index-1)
		})
	})
}

// a routine as a flat row that opens it: its title over its schedule, a problem in a word, its switch and Run now
func (w *workTab) routineRow(gtx layout.Context, e *env.Env, routine protocol.Routine) layout.Widget {
	th := e.Theme
	row, controls := w.routines.Row(routine.ID), w.controlsOf(routine.ID)
	controls.run.Kind, controls.run.Small, controls.run.Icon = kit.PlaqueQuiet, true, look.Icon.Play
	controls.run.Description = i18n.T("Run now")
	if row.Clicked(gtx) {
		teamsui.OpenRoutine(e, routine.ID)
	}
	if controls.run.Clicked(gtx) {
		teamsui.RunRoutine(e, routine)
	}
	word, tone := teamsui.RoutineStanding(routine)
	claim, notch := teamsui.StateTrail(th, word, tone, false)
	content := teamsui.RowContent{Title: routine.Title, Facts: w.schedules.Sentence(routine), Tone: notch}
	content.Trail = func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{}
		if claim != nil {
			children = append(children, layout.Rigid(claim), layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout))
		}
		children = append(children,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return controls.enable.Layout(gtx, e, routine, i18n.Tf("Turn %s on or off", routine.Title))
			}),
			layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return controls.run.Layout(gtx, th.Theme) }),
		)
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	}
	return func(gtx layout.Context) layout.Dimensions { return row.Layout(gtx, th, content, false) }
}

// the team's routines, each with its switch and Run now, and New routine at the head
func (w *workTab) schedule(gtx layout.Context, e *env.Env, team protocol.Team) layout.Widget {
	th := e.Theme
	w.add.Kind, w.add.Small, w.add.Icon, w.add.Label = kit.PlaqueQuiet, true, look.Icon.Add, i18n.T("New routine")
	if w.add.Clicked(gtx) {
		e.NavigateTeams(env.TeamsPlace{Tab: protocol.TabRoutines, Draft: env.DraftRoutine, Team: team.ID})
	}
	var rows []layout.Widget
	for _, routine := range e.Snapshot().Routines {
		if routine.Team != team.ID {
			continue
		}
		rows = append(rows, w.routineRow(gtx, e, routine))
	}
	body := teamsui.Rows(rows...)
	if len(rows) == 0 {
		body = quiet(th, i18n.T("A routine gives the team a task on a schedule."))
	}
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, look.SectionHead(th, look.Head{Title: i18n.T("Schedule")})),
					layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return w.add.Layout(gtx, th.Theme) }),
				)
			}),
			layout.Rigid(layout.Spacer{Height: th.Sp.S2}.Layout),
			layout.Rigid(body),
		)
	}
}

func (w *workTab) handle(gtx layout.Context, e *env.Env, team protocol.Team) {
	submitted := false
	for {
		event, ok := w.brief.Editor.Update(gtx)
		if !ok {
			break
		}
		if _, ok := event.(widget.SubmitEvent); ok {
			submitted = true
		}
	}
	if w.start.Clicked(gtx) {
		submitted = true
	}
	brief := strings.TrimSpace(w.brief.Text())
	if !submitted || brief == "" || w.start.Busy {
		return
	}
	w.start.Busy = true
	var task protocol.TeamTask
	e.Call(protocol.MTeamsTaskCreate, protocol.TeamTaskCreateParams{Team: team.ID, Brief: brief}, &task, func(err error) {
		w.start.Busy = false
		if err != nil {
			e.Notify(err.Error())
			return
		}
		w.brief.SetText("")
		e.Notify(i18n.Tf("%s has the task: %s", team.Name, task.Title))
	})
}

func (w *workTab) layoutField(gtx layout.Context, th *look.Theme, team protocol.Team) layout.Dimensions {
	w.brief.Editor.Submit = true
	w.brief.Placeholder = i18n.Tf("Tell %s what to do", team.Name)
	w.start.Kind, w.start.Label = kit.PlaqueTonal, i18n.T("Start")
	empty := strings.TrimSpace(w.brief.Text()) == ""
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return w.brief.Layout(gtx, th.Theme)
		}),
		layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if empty {
				gtx = gtx.Disabled()
			}
			return w.start.Layout(gtx, th.Theme)
		}),
	)
}

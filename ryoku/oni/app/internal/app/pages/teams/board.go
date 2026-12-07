package teams

import (
	"image"
	"slices"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/pages/teamsui"
	appstate "ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/protocol"
)

const (
	// the list pane beside the selected team, narrower on a medium pane
	listWide   unit.Dp = 320
	listNarrow unit.Dp = 264
	// under this the list stands alone and a row opens its team
	splitFrom unit.Dp = 640
	// the detail reads as a column, not across a wide pane
	detailWidth unit.Dp = 640
	// the detail's tasks and runs, the rest are on the team's page
	detailRows = 4
)

// every team as a row, the selected one's detail beside the list, or the templates to start the first one from
type board struct {
	header   look.PaneHeader
	list     look.SideList
	selected string
	detail   teamDetail
	start    teamsui.TeamStart
}

// the selected team: what it does, who is in it, what it is at, its one gold action
type teamDetail struct {
	scroll look.Scroller
	give   kit.Plaque
	open   kit.Plaque
	tasks  teamsui.FlatRows
	runs   teamsui.FlatRows
}

func (b *board) layout(gtx layout.Context, e *env.Env, p *Page) layout.Dimensions {
	snapshot := e.Snapshot()
	// dreams are teams of their own destination
	teams := boardOrder(teamsui.Ordinary(snapshot.Teams))
	if len(teams) > 0 && !slices.ContainsFunc(teams, func(team protocol.Team) bool { return team.ID == b.selected }) {
		b.selected = teams[0].ID
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return b.layoutHeader(gtx, e, p, teams) }),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = gtx.Constraints.Max
			if len(teams) == 0 {
				return b.detail.scroll.Layout(gtx, e.Theme, 1, func(gtx layout.Context, _ int) layout.Dimensions {
					return pageInset(gtx, e, func(gtx layout.Context) layout.Dimensions {
						return b.start.Layout(gtx, e, p.templates.List(e))
					})
				})
			}
			return b.layoutSplit(gtx, e, snapshot, teams)
		}),
	)
}

func (b *board) layoutHeader(gtx layout.Context, e *env.Env, p *Page, teams []protocol.Team) layout.Dimensions {
	content := look.PaneHeaderContent{
		Title: i18n.T("Teams"),
		State: boardState(teams),
		// the sidebar's New plaque makes a team; the header keeps what it lacks
		Actions: []look.HeaderAction{
			{Icon: look.Icon.Import, Label: i18n.T("Import team"), Description: i18n.T("Make a team from a file another team was exported to")},
		},
	}
	dimensions := b.header.Layout(gtx, e.Theme, e.Overlays, content)
	if _, ok := b.header.ActionClicked(); ok {
		p.imports.choose(e)
	}
	return dimensions
}

// the list pane, a vein, and the selected team; a narrow pane keeps the list alone
func (b *board) layoutSplit(gtx layout.Context, e *env.Env, snapshot appstate.Snapshot, teams []protocol.Team) layout.Dimensions {
	th := e.Theme
	split := gtx.Constraints.Max.X >= gtx.Dp(splitFrom)
	rows := make([]look.SideRow, len(teams))
	for index, team := range teams {
		rows[index] = boardRow(th, gtx.Now, team)
	}
	b.list.LocalSelection = true
	b.list.RowHeight = 36
	selected := ""
	if split {
		selected = b.selected
	}
	listWidth := gtx.Constraints.Max.X
	if split {
		listWidth = gtx.Dp(listWide)
		if e.Class != look.Expanded {
			listWidth = gtx.Dp(listNarrow)
		}
	}
	top := gtx.Dp(th.Sp.S2)
	list := gtx
	list.Constraints = layout.Exact(image.Pt(listWidth, max(0, gtx.Constraints.Max.Y-top)))
	offset := op.Offset(image.Pt(0, top)).Push(gtx.Ops)
	inset := gtx.Dp(th.Sp.S2)
	list.Constraints = layout.Exact(image.Pt(max(0, listWidth-2*inset), list.Constraints.Max.Y))
	rowsAt := op.Offset(image.Pt(inset, 0)).Push(gtx.Ops)
	b.list.Layout(list, th, e.Overlays, []look.SideGroup{{Rows: rows}}, selected)
	rowsAt.Pop()
	offset.Pop()
	for _, event := range b.list.Events() {
		if event.Kind != look.SideOpen {
			continue
		}
		if !split {
			openTeam(e, event.ID, env.TeamOverview)
			continue
		}
		b.selected = event.ID
		b.detail.scroll.ScrollTo(0)
	}
	if !split {
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	hair := max(1, gtx.Dp(1))
	look.FillRect(gtx, image.Rect(listWidth, 0, listWidth+hair, gtx.Constraints.Max.Y), th.R.Vein)
	team, _ := teamsui.TeamByID(teams, b.selected)
	detail := gtx
	detail.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X-listWidth-hair, gtx.Constraints.Max.Y))
	at := op.Offset(image.Pt(listWidth+hair, 0)).Push(gtx.Ops)
	b.detail.layout(detail, e, snapshot, team)
	at.Pop()
	return layout.Dimensions{Size: gtx.Constraints.Max}
}

// a team's row: its name, its state in a word with its mark, or how long it has been quiet
func boardRow(th *look.Theme, now time.Time, team protocol.Team) look.SideRow {
	row := look.SideRow{ID: team.ID, Title: team.Name}
	word, tone, working := teamsui.TeamStanding(team)
	row.Trail, row.Tone = teamsui.StateTrail(th, word, tone, working)
	if row.Trail == nil {
		row.Trail = teamsui.Fact(th, quietFor(now, team))
	}
	return row
}

// how long a team without a state has been quiet, said short for the row's end
func quietFor(now time.Time, team protocol.Team) string {
	last := team.Stats.LastReport
	if last == nil {
		return i18n.T("No task yet")
	}
	since := now.Sub(*last)
	switch {
	case since < time.Hour:
		return i18n.Tf("Idle %d min", max(1, int(since.Minutes())))
	case since < 48*time.Hour:
		return i18n.Tf("Idle %d h", int(since.Hours()))
	}
	return i18n.Tf("Idle %d days", int(since.Hours()/24))
}

// the teams that need the user first, then those at work, the quiet ones, the paused last
func boardOrder(teams []protocol.Team) []protocol.Team {
	rank := func(team protocol.Team) int {
		_, tone, working := teamsui.TeamStanding(team)
		switch {
		case tone == palette.Attention:
			return 0
		case working:
			return 1
		case team.Paused:
			return 3
		}
		return 2
	}
	ordered := slices.Clone(teams)
	slices.SortStableFunc(ordered, func(a, b protocol.Team) int { return rank(a) - rank(b) })
	return ordered
}

// the one sentence of state over the list: who needs the user and who works
func boardState(teams []protocol.Team) string {
	needs, working := 0, 0
	for _, team := range teams {
		_, tone, busy := teamsui.TeamStanding(team)
		if busy {
			working++
		}
		if tone == palette.Attention {
			needs++
		}
	}
	switch {
	case needs == 1 && working > 0:
		return i18n.Tf("One needs you, %s working", look.Count(working))
	case needs > 1 && working > 0:
		return i18n.Tf("%s need you, %s working", look.CountStart(needs), look.Count(working))
	case needs == 1:
		return i18n.T("One needs you")
	case needs > 1:
		return i18n.Tf("%s need you", look.CountStart(needs))
	case working == 1:
		return i18n.T("One is working")
	case working > 1:
		return i18n.Tf("%s are working", look.CountStart(working))
	}
	return ""
}

func (d *teamDetail) layout(gtx layout.Context, e *env.Env, snapshot appstate.Snapshot, team protocol.Team) layout.Dimensions {
	th := e.Theme
	d.give.Kind, d.give.Small, d.give.Icon, d.give.Label = kit.PlaqueGold, true, look.Icon.Add, i18n.T("Give a task")
	d.open.Kind, d.open.Small, d.open.Label = kit.PlaqueQuiet, true, i18n.T("Open team")
	if d.give.Clicked(gtx) {
		e.NewTeamTask(team.ID)
	}
	if d.open.Clicked(gtx) {
		openTeam(e, team.ID, env.TeamOverview)
	}
	tasks := d.taskRows(gtx, e, snapshot, team)
	runs := d.runRows(gtx, e, snapshot, team)
	return d.scroll.Layout(gtx, th, 1, func(gtx layout.Context, _ int) layout.Dimensions {
		return layout.Inset{Top: th.Sp.S4, Bottom: th.Sp.S5, Left: th.Sp.S5, Right: th.Sp.S5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(detailWidth))
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			children := []layout.FlexChild{
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					word, tone, working := teamsui.TeamStanding(team)
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return kit.Label{Style: th.T.Title, Color: th.R.Fg, MaxLines: 1}.Layout(gtx, th.Theme, team.Name)
						}),
						layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
						layout.Rigid(teamsui.Claim(th, word, tone, working)),
					)
				}),
			}
			if team.Purpose != "" {
				children = append(children,
					layout.Rigid(layout.Spacer{Height: th.Sp.S1}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return kit.Label{Style: th.T.Detail, Color: th.R.Fg2, MaxLines: 1}.Layout(gtx, th.Theme, team.Purpose)
					}),
				)
			}
			children = append(children,
				layout.Rigid(layout.Spacer{Height: th.Sp.S4}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return d.give.Layout(gtx, th.Theme) }),
						layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return d.open.Layout(gtx, th.Theme) }),
					)
				}),
				layout.Rigid(layout.Spacer{Height: th.Sp.S5}.Layout),
				layout.Rigid(kit.Facts(th.Theme, detailFacts(gtx.Now, snapshot, team))),
				layout.Rigid(layout.Spacer{Height: th.Sp.S5}.Layout),
			)
			if len(tasks) > 0 {
				children = append(children, layout.Rigid(section(th, i18n.T("Tasks"), teamsui.Rows(tasks...))))
			}
			if len(runs) > 0 {
				children = append(children, layout.Rigid(section(th, i18n.T("Schedule"), teamsui.Rows(runs...))))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	})
}

// who is in the team, what it is at and what it spent this month
func detailFacts(now time.Time, snapshot appstate.Snapshot, team protocol.Team) []kit.Fact {
	facts := []kit.Fact{{Label: i18n.T("Members"), Value: memberNames(team.Members)}}
	if label, value := nowFact(now, snapshot, team); value != "" {
		facts = append(facts, kit.Fact{Label: label, Value: value})
	}
	facts = append(facts, kit.Fact{Label: i18n.T("This month"), Value: teamsui.TokensOf(team.Stats.MonthTokens, team.Budget.MonthTokens)})
	if runs := stalledLine(teamEngines(snapshot, team.Members)); runs != "" {
		facts = append(facts, kit.Fact{Label: i18n.T("Models"), Value: runs})
	}
	return facts
}

// the lead first, then the others, by name
func memberNames(members []protocol.Member) string {
	lead, leadIndex := teamsui.Lead(members)
	if leadIndex < 0 {
		return i18n.T("No member yet")
	}
	names := []string{lead.Name}
	for index, member := range members {
		if index != leadIndex {
			names = append(names, member.Name)
		}
	}
	return strings.Join(names, ", ")
}

// what the team is at: the task at work, else its next run, else its last report
func nowFact(now time.Time, snapshot appstate.Snapshot, team protocol.Team) (string, string) {
	for _, task := range teamsui.Working(snapshot) {
		if task.Team != team.ID {
			continue
		}
		if member := teamsui.MemberName(team, task.Member); member != "" {
			return i18n.T("Working on"), i18n.Tf("%s, with %s", task.Title, member)
		}
		return i18n.T("Working on"), task.Title
	}
	if !team.Paused {
		if runs := teamsui.Upcoming(snapshot, team.ID); len(runs) > 0 {
			return i18n.T("Next run"), i18n.Tf("%s, %s", runs[0].Title, look.When(now, *runs[0].NextRun))
		}
	}
	if last := team.Stats.LastReport; last != nil {
		return i18n.T("Last report"), look.Ago(now, *last)
	}
	return "", ""
}

// the team's tasks that need the user, then those at work, waiting and newest ended, a few at most
func (d *teamDetail) taskRows(gtx layout.Context, e *env.Env, snapshot appstate.Snapshot, team protocol.Team) []layout.Widget {
	groups := teamsui.GroupTasks(snapshot, team.ID, false)
	var rows []layout.Widget
	for group := teamsui.GroupNeeds; group < teamsui.GroupCount && len(rows) < detailRows; group++ {
		for _, task := range groups[group] {
			if len(rows) == detailRows {
				break
			}
			rows = append(rows, taskRow(gtx, e, d.tasks.Row(task.ID), task))
		}
	}
	return rows
}

// a task as a flat row that opens it: its title and its state in a word
func taskRow(gtx layout.Context, e *env.Env, row *teamsui.FlatRow, task protocol.TeamTask) layout.Widget {
	th := e.Theme
	if row.Clicked(gtx) {
		teamsui.OpenTask(e, task.ID)
	}
	content := teamsui.RowContent{Title: task.Title}
	word, tone, working := teamsui.TaskStanding(task)
	content.Trail, content.Tone = teamsui.StateTrail(th, word, tone, working)
	return func(gtx layout.Context) layout.Dimensions { return row.Layout(gtx, th, content, false) }
}

// the team's next runs, each opening its routine
func (d *teamDetail) runRows(gtx layout.Context, e *env.Env, snapshot appstate.Snapshot, team protocol.Team) []layout.Widget {
	routines := teamsui.Upcoming(snapshot, team.ID)
	rows := make([]layout.Widget, 0, min(len(routines), detailRows))
	for _, routine := range routines[:min(len(routines), detailRows)] {
		rows = append(rows, runRow(gtx, e, d.runs.Row(routine.ID), routine))
	}
	return rows
}

// a coming run as a flat row that opens its routine: its title and when it runs
func runRow(gtx layout.Context, e *env.Env, row *teamsui.FlatRow, routine protocol.Routine) layout.Widget {
	th := e.Theme
	if row.Clicked(gtx) {
		teamsui.OpenRoutine(e, routine.ID)
	}
	content := teamsui.RowContent{Title: routine.Title, Trail: teamsui.Fact(th, look.When(gtx.Now, *routine.NextRun))}
	return func(gtx layout.Context) layout.Dimensions { return row.Layout(gtx, th, content, false) }
}

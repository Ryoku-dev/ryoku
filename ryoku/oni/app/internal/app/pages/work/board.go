package work

import (
	"sort"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/pages/teamsui"
	"ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/protocol"
)

// the board's column, as wide as a page reads
const boardWidth unit.Dp = 960

// the row that reads the finished tasks the snapshot does not hold
const olderRow = "older"

// every team's tasks as one list in the order the reader acts on them
type board struct {
	header look.PaneHeader
	list   look.SideList
	teams  look.Select
	// the team the list shows, "" for every team
	team  string
	empty kit.Plaque
	// older finished tasks are being read, and the teams whose older tasks are all read
	loading   bool
	exhausted map[string]bool
}

func (b *board) layout(gtx layout.Context, e *env.Env, page *Page) layout.Dimensions {
	th := e.Theme
	snapshot := e.Snapshot()
	if _, ok := teamsui.TeamByID(snapshot.Teams, b.team); !ok {
		b.team = ""
	}
	groups, total := b.groups(gtx, e, snapshot)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			content := look.PaneHeaderContent{
				Title:   i18n.T("Work"),
				State:   boardState(snapshot),
				Actions: []look.HeaderAction{{Icon: look.Icon.Add, Label: i18n.T("New task")}},
			}
			dimensions := b.header.Layout(gtx, th, e.Overlays, content)
			if _, ok := b.header.ActionClicked(); ok {
				page.Ask(e, b.team)
			}
			return dimensions
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if len(snapshot.Teams) == 0 || total == 0 && b.team == "" {
				return b.layoutEmpty(gtx, e, page, len(snapshot.Teams) > 0)
			}
			return look.Centred(gtx, e.Class, boardWidth, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = gtx.Constraints.Max
				children := make([]layout.FlexChild, 0, 2)
				if len(snapshot.Teams) > 1 {
					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Top: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return b.layoutTeams(gtx, e, snapshot.Teams)
						})
					}))
				}
				children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return b.layoutList(gtx, e, snapshot, groups)
				}))
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			})
		}),
	)
}

// the tasks in four groups: what needs the reader, what runs, what waits for room, what ended
func (b *board) groups(gtx layout.Context, e *env.Env, snapshot state.Snapshot) ([]look.SideGroup, int) {
	th := e.Theme
	tasks := teamsui.GroupTasks(snapshot, b.team, false)
	// a blocked task waits on the reader like one that needs them; a stopped one has ended
	var needs, ended []protocol.TeamTask
	needs = append(needs, tasks[teamsui.GroupNeeds]...)
	ended = append(ended, tasks[teamsui.GroupDone]...)
	for _, task := range tasks[teamsui.GroupHalted] {
		if task.Status == protocol.TaskBlocked {
			needs = append(needs, task)
		} else {
			ended = append(ended, task)
		}
	}
	sort.SliceStable(needs, func(i, j int) bool { return teamsui.Started(needs[i]).Before(teamsui.Started(needs[j])) })
	sort.SliceStable(ended, func(i, j int) bool { return teamsui.Ended(ended[i]).After(teamsui.Ended(ended[j])) })
	when := func(at time.Time) layout.Widget {
		return kit.Text(th.Theme, th.T.Caption, th.R.Fg3, look.Ago(gtx.Now, at))
	}
	rows := func(list []protocol.TeamTask, group teamsui.Group) []look.SideRow {
		out := make([]look.SideRow, 0, len(list))
		for _, task := range list {
			word, tone, _ := teamsui.TaskStanding(task)
			row := look.SideRow{ID: task.ID, Title: task.Title, Strong: task.Report != nil && !task.Read}
			var facts []string
			// a dream's task carries its team's name, so the team is not said twice
			if team := teamsui.TeamName(snapshot.Teams, task.Team); b.team == "" && team != task.Title {
				facts = append(facts, team)
			}
			switch group {
			case teamsui.GroupNeeds:
				row.Tone, row.Trail = tone, when(teamsui.Started(task))
				// the group already says it needs the reader; a blocked task says why it is here
				if task.Status == protocol.TaskBlocked {
					facts = append(facts, word)
				}
			case teamsui.GroupWorking:
				row.Working = true
				facts = append(facts, teamsui.MemberOf(snapshot, task.Team, task.Member))
			case teamsui.GroupQueued:
				row.Trail = when(task.Created)
			default:
				row.Trail = when(teamsui.Ended(task))
				// a task that ended short says so; one that is done needs no word
				if task.Status != protocol.TaskDone {
					row.Tone = palette.Paused
					facts = append(facts, word)
				}
			}
			row.Facts = look.Clauses(facts...)
			out = append(out, row)
		}
		return out
	}
	done := rows(ended, teamsui.GroupDone)
	if b.offersOlder(snapshot) {
		done = append(done, look.SideRow{ID: olderRow, Title: i18n.T("Load older tasks"), Icon: look.Icon.ExpandMore, Working: b.loading})
	}
	groups := []look.SideGroup{
		{Title: i18n.T("Needs you"), Count: len(needs), Rows: rows(needs, teamsui.GroupNeeds)},
		{Title: i18n.T("Running"), Count: len(tasks[teamsui.GroupWorking]), Rows: rows(tasks[teamsui.GroupWorking], teamsui.GroupWorking)},
		{Title: i18n.T("Waiting"), Count: len(tasks[teamsui.GroupQueued]), Rows: rows(tasks[teamsui.GroupQueued], teamsui.GroupQueued)},
		{Title: i18n.T("Done"), Count: len(ended), Rows: done},
	}
	return groups, len(needs) + len(tasks[teamsui.GroupWorking]) + len(tasks[teamsui.GroupQueued]) + len(ended)
}

func (b *board) layoutList(gtx layout.Context, e *env.Env, snapshot state.Snapshot, groups []look.SideGroup) layout.Dimensions {
	b.list.Empty = i18n.T("This team has no task yet.")
	dimensions := b.list.Layout(gtx, e.Theme, e.Overlays, groups, "")
	for _, event := range b.list.Events() {
		if event.Kind != look.SideOpen {
			continue
		}
		if event.ID == olderRow {
			b.loadOlder(e, snapshot)
		} else {
			teamsui.OpenTask(e, event.ID)
		}
	}
	return dimensions.Dimensions
}

func (b *board) layoutTeams(gtx layout.Context, e *env.Env, teams []protocol.Team) layout.Dimensions {
	options := make([]string, 0, len(teams)+1)
	options = append(options, i18n.T("Every team"))
	selected := 0
	for index, team := range teams {
		options = append(options, team.Name)
		if team.ID == b.team {
			selected = index + 1
		}
	}
	b.teams.Form, b.teams.Label, b.teams.Icon = look.SelectQuiet, i18n.T("Team"), look.Icon.Teams
	dimensions := b.teams.Layout(gtx, e.Theme, e.Overlays, options, selected)
	if index, ok := b.teams.Changed(); ok {
		b.team = ""
		if index > 0 && index <= len(teams) {
			b.team = teams[index-1].ID
		}
	}
	return dimensions
}

func (b *board) layoutEmpty(gtx layout.Context, e *env.Env, page *Page, teams bool) layout.Dimensions {
	empty := kit.Empty{Icon: look.Icon.Tasks, Actions: []*kit.Plaque{&b.empty}}
	b.empty.Kind = kit.PlaqueTonal
	if teams {
		empty.Title, empty.Body = i18n.T("No task yet"), i18n.T("Give a team a task and it shows here while it works.")
		b.empty.Label = i18n.T("New task")
		if b.empty.Clicked(gtx) {
			page.Ask(e, "")
		}
	} else {
		empty.Title, empty.Body = i18n.T("No team yet"), i18n.T("Tasks go to a team, so start one first.")
		b.empty.Label = i18n.T("Start a team")
		if b.empty.Clicked(gtx) {
			e.NavigateTeams(env.TeamsPlace{Tab: protocol.TabTeams, Draft: env.DraftTeam})
		}
	}
	return empty.Layout(gtx, e.Theme.Theme)
}

// the daemon's snapshot holds the newest finished tasks, older ones load on request
func (b *board) offersOlder(snapshot state.Snapshot) bool {
	if b.exhausted[b.team] {
		return false
	}
	for _, task := range snapshot.TeamTasks {
		if teamsui.Finished(task) && (b.team == "" || task.Team == b.team) {
			return true
		}
	}
	return false
}

func (b *board) loadOlder(e *env.Env, snapshot state.Snapshot) {
	if b.loading {
		return
	}
	var oldest time.Time
	for _, task := range snapshot.TeamTasks {
		if (b.team == "" || task.Team == b.team) && (oldest.IsZero() || task.Created.Before(oldest)) {
			oldest = task.Created
		}
	}
	if oldest.IsZero() {
		return
	}
	team, before := b.team, len(snapshot.TeamTasks)
	b.loading = true
	e.LoadTeamTasks(team, oldest.Format(time.RFC3339Nano), func(err error) {
		b.loading = false
		if err != nil {
			e.Notify(err.Error())
			return
		}
		if len(e.Snapshot().TeamTasks) == before {
			if b.exhausted == nil {
				b.exhausted = make(map[string]bool)
			}
			b.exhausted[team] = true
		}
	})
}

package inbox

import (
	"sort"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/pages/teamsui"
	"ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/protocol"
)

// reports already opened that stay under the unread ones
const readReports = 5

// what a row opens: a need, a task at work, or a report
type entry struct {
	id   string
	need *teamsui.Need
	task *protocol.TeamTask
}

type rowSet struct {
	groups  []look.SideGroup
	entries []entry
}

func (set rowSet) find(id string) (entry, bool) {
	for _, item := range set.entries {
		if item.id == id {
			return item, true
		}
	}
	return entry{}, false
}

// the groups in the order the reader acts on them: what needs them, what runs, what came back
func (p *Page) rows(gtx layout.Context, e *env.Env, snapshot state.Snapshot, needs []teamsui.Need) rowSet {
	th := e.Theme
	var set rowSet
	ago := func(text string) layout.Widget { return kit.Text(th.Theme, th.T.Caption, th.R.Fg3, text) }

	needRows := make([]look.SideRow, 0, len(needs))
	for index := range needs {
		need := needs[index]
		id := "need:" + teamsui.NeedKey(need)
		row := needRow(snapshot, need)
		row.ID, row.Trail = id, ago(look.Ago(gtx.Now, need.At))
		// an answered need stays where it stood, its record in the detail
		if p.needs.Open([]teamsui.Need{need}) == 0 {
			row.Tone = palette.Idle
		}
		if p.reveal != "" && (teamsui.NeedKey(need) == p.reveal || need.Approval != nil && need.Approval.Task == p.reveal) {
			p.selected, p.open = id, true
		}
		needRows = append(needRows, row)
		set.entries = append(set.entries, entry{id: id, need: &needs[index]})
	}
	p.reveal = ""

	busy := teamsui.Working(snapshot)
	working := make([]look.SideRow, 0, len(busy))
	for index := range busy {
		task := busy[index]
		id := "working:" + task.ID
		working = append(working, look.SideRow{ID: id, Title: task.Title, Facts: teamsui.TaskFacts(snapshot, task), Working: true})
		set.entries = append(set.entries, entry{id: id, task: &busy[index]})
	}

	finished := reports(snapshot)
	done := make([]look.SideRow, 0, len(finished))
	for index := range finished {
		task := finished[index]
		id := "report:" + task.ID
		facts := teamsui.TeamName(snapshot.Teams, task.Team)
		if task.Report.Quiet {
			facts = look.Clauses(facts, i18n.T("nothing new"))
		}
		done = append(done, look.SideRow{
			ID: id, Title: reportTitle(task), Facts: facts, Strong: !task.Read && !task.Report.Quiet,
			Trail: ago(look.Ago(gtx.Now, task.Report.At)),
		})
		set.entries = append(set.entries, entry{id: id, task: &finished[index]})
	}
	set.groups = []look.SideGroup{
		{Title: i18n.T("Needs you"), Count: p.needs.Open(needs), Rows: needRows},
		{Title: i18n.T("Running"), Count: len(working), Rows: working},
		{Title: i18n.T("Done"), Count: len(teamsui.UnreadReports(snapshot)), Rows: done},
	}
	return set
}

// a need's title and the one line under it: what kind of need, and whose
func needRow(snapshot state.Snapshot, need teamsui.Need) look.SideRow {
	row := look.SideRow{Tone: palette.Attention}
	approval := need.Approval
	switch {
	case len(need.Memories) == 1:
		row.Title, row.Facts = env.PlainMemory(need.Memories[0].Text), teamsui.SuggestedBy(snapshot, need.Memories[0])
	case len(need.Memories) > 1:
		row.Title = i18n.Tf("%d suggestions from %s", len(need.Memories), teamsui.SuggestedFrom(snapshot, need.Memories[0]))
		row.Facts = teamsui.SuggestedBy(snapshot, need.Memories[0])
	// a proposed team has no team yet, so it reads by where it came from
	case approval != nil && approval.Kind == protocol.ApprovalTeam:
		row.Title, row.Facts = approval.Title, teamsui.ApprovalWord(approval.Kind)
		if info, ok := snapshot.Sessions[approval.Session]; ok {
			row.Facts = i18n.Tf("%s from %s", row.Facts, info.Title)
		}
	case approval != nil && approval.Team == "":
		row.Title, row.Facts = approval.Title, teamsui.ApprovalWord(approval.Kind)
	case approval != nil:
		row.Title = approval.Title
		row.Facts = look.Clauses(teamsui.TeamName(snapshot.Teams, approval.Team), teamsui.ApprovalWord(approval.Kind))
	default:
		word, tone, _ := teamsui.TaskStanding(*need.Task)
		row.Title, row.Tone = need.Task.Title, tone
		row.Facts = look.Clauses(teamsui.TeamName(snapshot.Teams, need.Task.Team), word)
	}
	return row
}

// the unread reports, then the newest read ones
func reports(snapshot state.Snapshot) []protocol.TeamTask {
	unread := teamsui.UnreadReports(snapshot)
	var read []protocol.TeamTask
	for _, task := range snapshot.TeamTasks {
		if task.Report != nil && task.Read && task.Parent == "" {
			read = append(read, task)
		}
	}
	sort.Slice(read, func(i, j int) bool { return read[i].Report.At.After(read[j].Report.At) })
	return append(unread, read[:min(len(read), readReports)]...)
}

func reportTitle(task protocol.TeamTask) string {
	if task.Report != nil && task.Report.Title != "" {
		return task.Report.Title
	}
	return task.Title
}

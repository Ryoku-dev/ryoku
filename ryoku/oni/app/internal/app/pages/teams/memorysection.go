package teams

import (
	"fmt"
	"slices"
	"strings"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/pages/memoryui"
	"ryoku/oni/app/internal/app/pages/teamsui"
	appstate "ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/memory/render"
	"ryoku/oni/app/internal/protocol"
)

// a team keeps far fewer, and the brief has to see them all
const teamMemoryRead = 500

// one place changes memories, so the Overview reads and links rather than edits
type memorySection struct {
	facts teamMemories
	card  memoryCard

	preview, open, close kit.Plaque
	sheet                memoryui.Sheet
	sheetScroll          look.Scroller
}

type teamMemories struct {
	load     load
	team     string
	memories []protocol.Memory
	total    int
}

func (m *teamMemories) want(e *env.Env, team string) {
	m.load.want(e, fmt.Sprintf("%s/%d", team, e.Snapshot().MemoryRevision), func(done func()) {
		params := protocol.MemoryListParams{Scope: teamScope(team), Sort: protocol.MemorySortNewest, Limit: teamMemoryRead}
		e.ListMemory(params, func(result protocol.MemoryListResult, err error) {
			done()
			if err != nil {
				e.Report(err)
				return
			}
			m.team, m.memories, m.total = team, result.Memories, result.Total
		})
	})
}

// a team switch must never flash the other team's memories
func (m *teamMemories) of(team string) ([]protocol.Memory, int, bool) {
	if m.team != team {
		return nil, 0, false
	}
	return m.memories, m.total, true
}

// a team that may not know the user never asks for the card
type memoryCard struct {
	load load
	text string
}

func (c *memoryCard) want(e *env.Env) {
	c.load.want(e, fmt.Sprint(e.Snapshot().MemoryRevision), func(done func()) {
		e.MemoryCard(false, func(card protocol.MemoryCard, err error) {
			done()
			if err != nil {
				e.Report(err)
				return
			}
			c.text = card.Text
		})
	})
}

func teamScope(team string) string { return protocol.MemoryTeamPrefix + team }

// one line of what the team keeps, with the brief it hands a run and the page that changes what it keeps
func (m *memorySection) layout(gtx layout.Context, e *env.Env, team protocol.Team) layout.Dimensions {
	th := e.Theme
	m.facts.want(e, team.ID)
	if team.TeamMemory().ReadsYou {
		m.card.want(e)
	}
	all, total, loaded := m.facts.of(team.ID)
	m.preview.Kind, m.preview.Small, m.preview.Label = kit.PlaqueQuiet, true, i18n.T("Preview the brief")
	m.open.Kind, m.open.Small, m.open.Label = kit.PlaqueQuiet, true, i18n.T("Open memory")
	if m.preview.Clicked(gtx) {
		m.sheet.Open(e)
	}
	if m.open.Clicked(gtx) {
		e.OpenMemory(env.MemoryPlace{Filter: env.MemoryTeams, Scope: teamScope(team.ID)})
	}
	return look.Section(gtx, th, look.Head{Title: i18n.T("Memory")}, func(gtx layout.Context) layout.Dimensions {
		return look.HoldUntil(gtx, loaded, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return kit.Label{Style: th.T.Body, Color: th.R.Fg2, MaxLines: 1}.Layout(gtx, th.Theme, memoryLine(team, all, total))
				}),
				layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return m.preview.Layout(gtx, th.Theme) }),
				layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return m.open.Layout(gtx, th.Theme) }),
			)
		})
	})
}

// a team with memory off says so instead of a count that means nothing
func memoryLine(team protocol.Team, all []protocol.Memory, total int) string {
	switch {
	case !team.TeamMemory().Remember:
		return i18n.T("Remembers nothing between runs")
	case total == 0:
		return i18n.T("Remembers nothing yet")
	}
	claim := i18n.Tf("Remembers %d things", total)
	if total == 1 {
		claim = i18n.T("Remembers one thing")
	}
	var last *protocol.Memory
	for index := range all {
		if all[index].Source.Task != "" && (last == nil || all[index].Created.After(last.Created)) {
			last = &all[index]
		}
	}
	if last == nil {
		return claim
	}
	return i18n.Tf("%s, last learned %s", claim, look.DayName(last.Created.Local().Format("2006-01-02")))
}

// built with the daemon's own functions so the preview never drifts from what a run gets
func teamBrief(team protocol.Team, all []protocol.Memory, card string) (string, int) {
	settings := team.TeamMemory()
	if !settings.Remember {
		return "", 0
	}
	facts := slices.Clone(all)
	render.OrderForBrief(facts)
	return render.TeamBrief(facts, card, settings.ReadsYou)
}

// quiet runs said nothing new, so the daemon carries the last spoken report and so does the preview
func carriedReport(snapshot appstate.Snapshot, team protocol.Team) (protocol.Routine, string) {
	if !team.TeamMemory().CarryReport {
		return protocol.Routine{}, ""
	}
	runs := teamsui.Upcoming(snapshot, team.ID)
	if len(runs) == 0 {
		return protocol.Routine{}, ""
	}
	routine := runs[0]
	var newest *protocol.TeamReport
	for _, task := range snapshot.TeamTasks {
		report := task.Report
		if task.Routine != routine.ID || task.Status != protocol.TaskDone || report == nil || report.Quiet || strings.TrimSpace(report.Body) == "" {
			continue
		}
		if newest == nil || report.At.After(newest.At) {
			newest = report
		}
	}
	if newest == nil {
		return routine, ""
	}
	return routine, render.CarriedReport(newest.Title, newest.At, newest.Body)
}

func (m *memorySection) layoutSheet(gtx layout.Context, e *env.Env, team protocol.Team) layout.Dimensions {
	th := e.Theme
	snapshot := e.Snapshot()
	all, _, _ := m.facts.of(team.ID)
	brief, _ := teamBrief(team, all, m.card.text)
	routine, report := carriedReport(snapshot, team)
	text := strings.TrimSpace(strings.Join([]string{brief, report}, "\n\n"))
	if text == "" {
		text = i18n.T("Nothing yet: the next task starts with its brief alone.")
	}
	proof := i18n.T("Exactly what the next task is handed about what the team remembers.")
	if routine.ID != "" {
		proof = i18n.Tf("Exactly what the next run of %s is handed about what the team remembers.", routine.Title)
	}
	m.close.Kind, m.close.Small, m.close.Label = kit.PlaqueQuiet, true, i18n.T("Close")
	if m.close.Clicked(gtx) {
		m.sheet.Close(e)
	}
	return m.sheetScroll.Layout(gtx, th, 1, func(gtx layout.Context, _ int) layout.Dimensions {
		return layout.UniformInset(th.Sp.S5).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return memoryui.SheetBody(gtx, th, i18n.T("What the next run gets"), proof, text,
				i18n.T("This is made from the list. To change it, change the memories."),
				func(gtx layout.Context) layout.Dimensions { return m.close.Layout(gtx, th.Theme) })
		})
	})
}

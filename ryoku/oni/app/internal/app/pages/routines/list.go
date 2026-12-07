package routines

import (
	"image"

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

// the routines by team, each with its schedule in words and when it runs; first is the one that opens with nothing chosen
func (p *Page) groups(gtx layout.Context, e *env.Env, snapshot state.Snapshot) (groups []look.SideGroup, first string) {
	th := e.Theme
	teams := snapshot.Teams
	if e.Feature("schedules") {
		teams = append(append([]protocol.Team(nil), teams...), protocol.Team{ID: protocol.RoutinePersonal, Name: i18n.T("Personal")})
	}
	for _, team := range teams {
		var rows []look.SideRow
		for _, routine := range snapshot.Routines {
			if routine.Team != team.ID || !visible(snapshot, routine) {
				continue
			}
			if first == "" {
				first = routine.ID
			}
			row := look.SideRow{ID: routine.ID, Title: routine.Title, Facts: p.schedules.Sentence(routine), Menu: true}
			// when it runs next, or why it does not; only a failing routine wants attention
			switch claim, tone := teamsui.RoutineClaim(gtx.Now, snapshot, routine); {
			case tone == palette.Failed || tone == palette.Attention:
				row.Trail, row.Tone = kit.Claim(th.Theme, tone, claim), tone
			case claim != "":
				row.Trail = kit.Text(th.Theme, th.T.Caption, th.R.Fg3, claim)
			}
			rows = append(rows, row)
		}
		if len(rows) > 0 {
			groups = append(groups, look.SideGroup{Title: team.Name, Count: len(rows), Rows: rows})
		}
	}
	return groups, first
}

func (p *Page) layoutList(gtx layout.Context, e *env.Env, groups []look.SideGroup) layout.Dimensions {
	th := e.Theme
	p.list.LocalSelection = true
	selected := p.editor.id
	if p.editor.creating {
		selected = ""
	}
	dimensions := layout.Inset{Top: th.Sp.S2, Left: th.Sp.S2, Right: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = gtx.Constraints.Max
		return p.list.Layout(gtx, th, e.Overlays, groups, selected).Dimensions
	})
	for _, event := range p.list.Events() {
		switch event.Kind {
		case look.SideOpen:
			teamsui.OpenRoutine(e, event.ID)
		case look.SideMenu:
			p.openRowMenu(e, event.ID, event.Anchor)
		case look.SideRename:
			if event.Title != "" {
				teamsui.UpdateRoutine(e, event.ID, map[string]any{"title": event.Title}, e.Report)
			}
		}
	}
	return dimensions
}

func (p *Page) openRowMenu(e *env.Env, id string, anchor image.Rectangle) {
	routine, ok := routineByID(e.Snapshot(), id)
	if !ok {
		return
	}
	turn := kit.MenuItem{Icon: look.Icon.Pause, Label: i18n.T("Turn off")}
	if !routine.Enabled {
		turn = kit.MenuItem{Icon: look.Icon.Play, Label: i18n.T("Turn on")}
	}
	items := []kit.MenuItem{
		{Icon: look.Icon.Play, Label: i18n.T("Run now")},
		turn,
		{Icon: look.Icon.Rename, Label: i18n.T("Rename"), Shortcut: "F2"},
		{Divider: true},
		{Icon: look.Icon.Delete, Label: i18n.T("Delete"), Danger: true},
	}
	tag := &p.rowMenu
	e.Overlays.Open(tag, anchor, look.Placement{}, func(gtx layout.Context) layout.Dimensions {
		dimensions := p.rowMenu.Layout(gtx, e.Theme.Theme, items)
		item, ok := p.rowMenu.Clicked(gtx)
		if !ok {
			return dimensions
		}
		e.Overlays.Close(tag)
		switch item {
		case 0:
			teamsui.RunRoutine(e, routine)
		case 1:
			teamsui.SetRoutineEnabled(e, e.Snapshot(), routine, !routine.Enabled, e.Report)
		case 2:
			p.list.Rename(id)
		case 4:
			p.remove.open(routine)
		}
		return dimensions
	})
}

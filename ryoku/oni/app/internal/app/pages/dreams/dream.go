package dreams

import (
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

// a dream's page reads as a column, not across a wide pane
const pageWidth = 960

// a dream's own page: what it asks of you first, then where it stands, its phases, its team, its month and its work
type dreamView struct {
	header look.PaneHeader
	scroll look.Scroller
	// the page shown last, so another dream starts at its top
	shown string

	cards        teamsui.NeedCards
	presentation presentationView
	work         teamsui.TaskBoard
	providers    kit.Plaque
}

func (v *dreamView) layout(gtx layout.Context, e *env.Env, p *Page, dream protocol.Team) layout.Dimensions {
	th := e.Theme
	snapshot := e.Snapshot()
	if v.shown != dream.ID {
		v.shown, v.scroll = dream.ID, look.Scroller{}
	}
	parts := v.parts(gtx, e, p, snapshot, dream)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.layoutHeader(gtx, e, snapshot, dream) }),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			v.work.Team, v.work.Pieces, v.work.Flat, v.work.Empty = dream.ID, true, true, i18n.T("No work handed out yet.")
			rows, _ := v.work.Rows(gtx, snapshot)
			return v.scroll.Layout(gtx, th, 2+rows, func(gtx layout.Context, index int) layout.Dimensions {
				return look.Centred(gtx, e.Class, pageWidth, func(gtx layout.Context) layout.Dimensions {
					switch index {
					case 0:
						return layout.Inset{Top: th.Sp.S4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return stack(gtx, parts...) })
					case 1:
						return layout.Inset{Bottom: th.Sp.S2}.Layout(gtx, look.SectionHead(th, look.Head{Title: i18n.T("Work")}))
					}
					return v.work.LayoutRow(gtx, e, index-2)
				})
			})
		}),
	)
}

// the dream's name and state, Pause or Resume, and its folder in the menu
func (v *dreamView) layoutHeader(gtx layout.Context, e *env.Env, snapshot state.Snapshot, dream protocol.Team) layout.Dimensions {
	content := look.PaneHeaderContent{
		Title:    dream.Name,
		State:    heldSentence(gtx.Now, snapshot, dream),
		Menu:     []kit.MenuItem{{Icon: look.Icon.FolderOpen, Label: i18n.T("Open the folder")}},
		Scrolled: v.scroll.Position.First > 0 || v.scroll.Position.Offset > 0,
	}
	content.Claim, content.ClaimTone, _ = standing(snapshot, dream)
	resume := dream.Paused || stalled(snapshot, dream)
	if !finished(dream) {
		action := look.HeaderAction{Icon: look.Icon.Pause, Label: i18n.T("Pause")}
		if resume {
			action = look.HeaderAction{Icon: look.Icon.Play, Label: i18n.T("Resume")}
		}
		content.Actions = []look.HeaderAction{action}
	}
	v.header.Cap = pageWidth
	dimensions := v.header.Layout(gtx, e.Theme, e.Overlays, content)
	if _, ok := v.header.ActionClicked(); ok && !finished(dream) {
		setPaused(e, dream, !resume)
	}
	if _, ok := v.header.MenuClicked(); ok {
		e.OpenFolder(dream.Folder)
	}
	return dimensions
}

// the dream in your words, then what it asks of you, where it stands, its phases, team and month
func (v *dreamView) parts(gtx layout.Context, e *env.Env, p *Page, snapshot state.Snapshot, dream protocol.Team) []layout.Widget {
	th := e.Theme
	widgets := []layout.Widget{
		look.Paragraph(th, th.T.Body, th.R.Fg2, dream.Dream.Statement),
		gap(th.Sp.S5),
	}
	part := func(title string, body layout.Widget) {
		if body != nil {
			widgets = append(widgets, func(gtx layout.Context) layout.Dimensions {
				return look.Section(gtx, th, look.Head{Title: title}, body)
			})
		}
	}
	// a presentation waiting for its answer holds the page's one gold, so no question's card takes it
	_, v.cards.Quiet = awaiting(dream)
	part(i18n.T("Presentation"), v.presentation.body(gtx, e, p, dream))
	part(i18n.T("Questions for you"), v.questionsBody(e, snapshot, dream))
	part(i18n.T("Where it stands"), v.standingBody(gtx, e, snapshot, dream))
	part(i18n.T("Phases"), phaseList(th, snapshot, dream))
	part(i18n.T("Team"), teamRows(th, snapshot, dream))
	part(i18n.T("This month"), budgetLine(th, dream))
	return widgets
}

// the manager's own account of where the dream stands, and the way out when nothing can run its model
func (v *dreamView) standingBody(gtx layout.Context, e *env.Env, snapshot state.Snapshot, dream protocol.Team) layout.Widget {
	th := e.Theme
	summary := look.Paragraph(th, th.T.Body, th.R.Fg, dream.Dream.Summary)
	if dream.Dream.Summary == "" {
		summary = quiet(th, i18n.T("The manager has not said yet."))
	}
	widgets := []layout.Widget{summary}
	if !finished(dream) && managerMissing(snapshot, dream) {
		v.providers.Kind, v.providers.Small, v.providers.Label = kit.PlaqueTonal, true, i18n.T("Open Models")
		if v.providers.Clicked(gtx) && e.OpenOni != nil {
			e.OpenOni("models")
		}
		lead, _ := teamsui.Lead(dream.Members)
		widgets = append(widgets,
			gap(th.Sp.S3),
			look.Paragraph(th, th.T.Detail, th.R.Jasper, i18n.Tf("Nothing can run %s now. Start it or add its key in the Oni area, under Models, then resume the dream.", teamsui.MemberEngine(snapshot, lead).Place())),
			gap(th.Sp.S2),
			func(gtx layout.Context) layout.Dimensions { return v.providers.Layout(gtx, th.Theme) },
		)
	}
	return func(gtx layout.Context) layout.Dimensions { return stack(gtx, widgets...) }
}

// what waits on the CEO in this dream; the presentation is answered in its own part
func (v *dreamView) questionsBody(e *env.Env, snapshot state.Snapshot, dream protocol.Team) layout.Widget {
	th := e.Theme
	var needs []teamsui.Need
	for _, need := range teamsui.Needs(snapshot) {
		switch {
		case need.Approval != nil && need.Approval.Team == dream.ID && !presentationCard(dream, *need.Approval):
			needs = append(needs, need)
		case need.Task != nil && need.Task.Team == dream.ID:
			needs = append(needs, need)
		}
	}
	v.cards.Task = dream.Dream.Task
	shown := v.cards.Shown(needs)
	if len(shown) == 0 {
		return nil
	}
	return func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, 0, len(shown))
		for index, need := range shown {
			bottom := th.Sp.S2
			if index == len(shown)-1 {
				bottom = 0
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Bottom: bottom}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return v.cards.Layout(gtx, e, need)
				})
			}))
		}
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

// you as CEO, the manager, then its hires: one slab of rows, each with its model and what it is at
func teamRows(th *look.Theme, snapshot state.Snapshot, dream protocol.Team) layout.Widget {
	rows := []look.Setting{{Title: i18n.T("You"), Detail: i18n.T("CEO")}}
	lead, leadIndex := teamsui.Lead(dream.Members)
	ordered := make([]protocol.Member, 0, len(dream.Members))
	if leadIndex >= 0 {
		ordered = append(ordered, lead)
	}
	for index, member := range dream.Members {
		if index != leadIndex {
			ordered = append(ordered, member)
		}
	}
	for _, member := range ordered {
		engine := teamsui.MemberEngine(snapshot, member)
		model := engine.Line()
		if engine.Missing {
			model = i18n.Tf("%s cannot run now", engine.Short())
		}
		var word string
		var tone palette.Tone
		working := false
		if task, ok := teamsui.MemberTask(snapshot, dream.ID, member); ok {
			word, tone, working = teamsui.TaskStanding(task)
		}
		rows = append(rows, look.Setting{
			Title: member.Name, Detail: look.Clauses(member.Title, model),
			Control: teamsui.Claim(th, word, tone, working),
		})
	}
	return func(gtx layout.Context) layout.Dimensions { return look.SettingsSlab(gtx, th, rows) }
}

// an unlimited dream says what it spent, a capped one shows its meter
func budgetLine(th *look.Theme, dream protocol.Team) layout.Widget {
	if dream.Budget.MonthTokens == 0 {
		return look.Paragraph(th, th.T.Body, th.R.Fg2, i18n.Tf("%s tokens, no limit", teamsui.Tokens(dream.Stats.MonthTokens)))
	}
	return teamsui.MonthMeter(th, dream.Stats.MonthTokens, dream.Budget.MonthTokens, dream.Budget.WarnPercent)
}

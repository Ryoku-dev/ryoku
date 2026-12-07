package dreams

import (
	"image"
	"slices"

	"gioui.org/layout"
	"gioui.org/op"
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

const (
	// the list pane beside the selected dream, narrower on a medium pane
	listWide   unit.Dp = 320
	listNarrow unit.Dp = 264
	// under this the list stands alone and a row opens its dream
	splitFrom unit.Dp = 640
	// the detail reads as a column, not across a wide pane
	detailWidth unit.Dp = 640
)

// every dream as a row, the open ones first, the selected one's detail beside the list
type board struct {
	header   look.PaneHeader
	list     look.SideList
	selected string
	scroll   look.Scroller
	open     kit.Plaque
	start    kit.Plaque
}

func (b *board) layout(gtx layout.Context, e *env.Env, p *Page) layout.Dimensions {
	th := e.Theme
	snapshot := e.Snapshot()
	dreams := ordered(teamsui.Dreams(snapshot.Teams))
	if len(dreams) > 0 && !slices.ContainsFunc(dreams, func(dream protocol.Team) bool { return dream.ID == b.selected }) {
		b.selected = dreams[0].ID
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			// the sidebar's New plaque starts a dream
			content := look.PaneHeaderContent{Title: i18n.T("Dreams"), State: boardState(snapshot, dreams)}
			return b.header.Layout(gtx, th, e.Overlays, content)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = gtx.Constraints.Max
			if len(dreams) == 0 {
				b.start.Kind, b.start.Small, b.start.Icon, b.start.Label = kit.PlaqueGold, true, look.Icon.Add, i18n.T("New dream")
				if b.start.Clicked(gtx) {
					p.New(e)
				}
				return layout.Inset{Top: th.Sp.S4, Left: th.Sp.S5, Right: th.Sp.S5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return stack(gtx,
						look.Paragraph(th, th.T.Body, th.R.Fg2, i18n.T("Say what you want made, and a manager builds it with a team it hires.")),
						gap(th.Sp.S3),
						func(gtx layout.Context) layout.Dimensions { return b.start.Layout(gtx, th.Theme) },
					)
				})
			}
			return b.layoutSplit(gtx, e, snapshot, dreams)
		}),
	)
}

func (b *board) layoutSplit(gtx layout.Context, e *env.Env, snapshot state.Snapshot, dreams []protocol.Team) layout.Dimensions {
	th := e.Theme
	split := gtx.Constraints.Max.X >= gtx.Dp(splitFrom)
	rows := make([]look.SideRow, len(dreams))
	for index, dream := range dreams {
		rows[index] = dreamRow(th, snapshot, dream)
	}
	b.list.LocalSelection, b.list.RowHeight = true, 36
	selected := ""
	listWidth := gtx.Constraints.Max.X
	if split {
		selected = b.selected
		listWidth = gtx.Dp(listWide)
		if e.Class != look.Expanded {
			listWidth = gtx.Dp(listNarrow)
		}
	}
	top, inset := gtx.Dp(th.Sp.S2), gtx.Dp(th.Sp.S2)
	list := gtx
	list.Constraints = layout.Exact(image.Pt(max(0, listWidth-2*inset), max(0, gtx.Constraints.Max.Y-top)))
	offset := op.Offset(image.Pt(inset, top)).Push(gtx.Ops)
	b.list.Layout(list, th, e.Overlays, []look.SideGroup{{Rows: rows}}, selected)
	offset.Pop()
	for _, event := range b.list.Events() {
		if event.Kind != look.SideOpen {
			continue
		}
		if !split {
			openDream(e, event.ID)
			continue
		}
		b.selected = event.ID
		b.scroll.ScrollTo(0)
	}
	if !split {
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	hair := max(1, gtx.Dp(1))
	look.FillRect(gtx, image.Rect(listWidth, 0, listWidth+hair, gtx.Constraints.Max.Y), th.R.Vein)
	dream, _ := dreamByID(dreams, b.selected)
	detail := gtx
	detail.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X-listWidth-hair, gtx.Constraints.Max.Y))
	at := op.Offset(image.Pt(listWidth+hair, 0)).Push(gtx.Ops)
	b.layoutDetail(detail, e, snapshot, dream)
	at.Pop()
	return layout.Dimensions{Size: gtx.Constraints.Max}
}

// a dream's row: its name and how it stands in a word, or its phase while nothing is asked of you
func dreamRow(th *look.Theme, snapshot state.Snapshot, dream protocol.Team) look.SideRow {
	word, tone, working := standing(snapshot, dream)
	row := look.SideRow{ID: dream.ID, Title: dream.Name}
	if tone == palette.Idle {
		word = phaseWord(dream.Dream.Phase)
	}
	row.Trail, row.Tone = teamsui.StateTrail(th, word, tone, working)
	return row
}

// the selected dream: the dream in your words, where it stands, its facts and the way into it
func (b *board) layoutDetail(gtx layout.Context, e *env.Env, snapshot state.Snapshot, dream protocol.Team) layout.Dimensions {
	th := e.Theme
	b.open.Kind, b.open.Small, b.open.Label = kit.PlaqueGold, true, i18n.T("Open dream")
	if b.open.Clicked(gtx) {
		openDream(e, dream.ID)
	}
	word, tone, working := standing(snapshot, dream)
	summary := dream.Dream.Summary
	return b.scroll.Layout(gtx, th, 1, func(gtx layout.Context, _ int) layout.Dimensions {
		return layout.Inset{Top: th.Sp.S4, Bottom: th.Sp.S5, Left: th.Sp.S5, Right: th.Sp.S5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(detailWidth))
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			widgets := []layout.Widget{
				func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return kit.Label{Style: th.T.Title, Color: th.R.Fg, MaxLines: 1}.Layout(gtx, th.Theme, dream.Name)
						}),
						layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
						layout.Rigid(teamsui.Claim(th, word, tone, working)),
					)
				},
				gap(th.Sp.S1),
				func(gtx layout.Context) layout.Dimensions {
					return kit.Label{Style: th.T.Detail, Color: th.R.Fg2, MaxLines: 2}.Layout(gtx, th.Theme, dream.Dream.Statement)
				},
				gap(th.Sp.S4),
				func(gtx layout.Context) layout.Dimensions { return b.open.Layout(gtx, th.Theme) },
				gap(th.Sp.S5),
			}
			if summary != "" {
				widgets = append(widgets, look.Paragraph(th, th.T.Body, th.R.Fg, summary), gap(th.Sp.S4))
			}
			_, phase := progress(snapshot, dream)
			widgets = append(widgets, kit.Facts(th.Theme, []kit.Fact{
				{Label: i18n.T("Phase"), Value: phase},
				{Label: i18n.T("Team"), Value: crewWord(dream)},
				{Label: i18n.T("This month"), Value: monthWord(dream)},
				{Label: i18n.T("Started"), Value: look.Ago(gtx.Now, dream.Dream.Started)},
			}))
			return stack(gtx, widgets...)
		})
	})
}

// the one sentence of state over the list
func boardState(snapshot state.Snapshot, dreams []protocol.Team) string {
	open, needs := 0, 0
	for _, dream := range dreams {
		if finished(dream) {
			continue
		}
		open++
		if _, tone, _ := standing(snapshot, dream); tone == palette.Attention {
			needs++
		}
	}
	switch {
	case needs == 1:
		return i18n.T("One needs you")
	case needs > 1:
		return i18n.Tf("%s need you", look.CountStart(needs))
	case open == 1:
		return i18n.T("One under way")
	case open > 1:
		return i18n.Tf("%s under way", look.CountStart(open))
	}
	return ""
}

// a dream's month in tokens, against its limit when it has one
func monthWord(dream protocol.Team) string {
	return teamsui.TokensOf(dream.Stats.MonthTokens, dream.Budget.MonthTokens)
}

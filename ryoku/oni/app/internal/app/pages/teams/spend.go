package teams

import (
	"image"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/pages/teamsui"
	appstate "ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/protocol"
)

// a spend row lies 36 high, as a list row does
const spendRow unit.Dp = 36

// the month against the team's limit, then where it went: by member, model or routine
type monthSection struct {
	month  teamsui.MonthSpend
	by     kit.Segmented
	change kit.Plaque
}

func (s *monthSection) layout(gtx layout.Context, e *env.Env, p *Page, team protocol.Team) layout.Widget {
	th := e.Theme
	s.month.Team = team.ID
	s.month.Want(e, gtx.Now)
	loaded := s.month.Loaded()
	spend := s.month.Spend()
	if !loaded {
		spend = protocol.TeamSpend{Tokens: team.Stats.MonthTokens, Cap: team.Budget.MonthTokens}
	}
	s.change.Kind, s.change.Small, s.change.Label = kit.PlaqueQuiet, true, i18n.T("Change the limit")
	if s.change.Clicked(gtx) {
		openTeam(e, team.ID, env.TeamSettings)
		p.settings.jump(sectionBudget)
	}
	s.by.Labels = []string{i18n.T("By member"), i18n.T("By model"), i18n.T("By routine")}
	lists := [...][]protocol.NamedSpend{spend.Members, engineSpends(e.Snapshot(), spend.Engines), spend.Routines}
	return func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.End}.Layout(gtx,
					layout.Flexed(1, teamsui.MonthMeter(th, spend.Tokens, spend.Cap, team.Budget.WarnPercent)),
					layout.Rigid(layout.Spacer{Width: th.Sp.S4}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return s.change.Layout(gtx, th.Theme) }),
				)
			}),
		}
		if spend.Estimated {
			children = append(children,
				layout.Rigid(layout.Spacer{Height: th.Sp.S1}.Layout),
				layout.Rigid(quiet(th, i18n.T("Some counts are estimates."))),
			)
		}
		if loaded && len(spend.Members)+len(spend.Engines)+len(spend.Routines) > 0 {
			children = append(children,
				layout.Rigid(layout.Spacer{Height: th.Sp.S4}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(420))
					return s.by.Layout(gtx, th.Theme)
				}),
				layout.Rigid(layout.Spacer{Height: th.Sp.S2}.Layout),
				layout.Rigid(spendRows(th, lists[min(max(s.by.Selected, 0), len(lists)-1)])),
			)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

// model ids in the ledger use the same names as member and task models
func engineSpends(snapshot appstate.Snapshot, engines []protocol.NamedSpend) []protocol.NamedSpend {
	named := make([]protocol.NamedSpend, len(engines))
	for index, engine := range engines {
		named[index] = engine
		named[index].Name = teamsui.ModelEngine(snapshot, engine.ID, nil).Line()
	}
	return named
}

// each spend a row: its name, then its tokens and tasks at the far end
func spendRows(th *look.Theme, spends []protocol.NamedSpend) layout.Widget {
	if len(spends) == 0 {
		return quiet(th, i18n.T("Nothing this month."))
	}
	rows := make([]layout.Widget, len(spends))
	for index, spend := range spends {
		rows[index] = func(gtx layout.Context) layout.Dimensions {
			size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(spendRow))
			gtx.Constraints = layout.Exact(size)
			return layout.Inset{Left: th.Sp.S3, Right: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return kit.Label{Style: th.T.Body, Color: th.R.Fg2, MaxLines: 1}.Layout(gtx, th.Theme, spend.Name)
					}),
					layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
					layout.Rigid(teamsui.Fact(th, look.Clauses(i18n.Tf("%s tokens", teamsui.Tokens(spend.Tokens)), tasksWord(spend.Tasks)))),
				)
			})
		}
	}
	return teamsui.Rows(rows...)
}

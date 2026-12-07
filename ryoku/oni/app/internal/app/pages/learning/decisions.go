package learning

import (
	"strconv"
	"strings"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/protocol"
)

type decisionsSection struct {
	banks   []protocol.DecisionBank
	rows    map[string]*itemRow
	pending uint64
	err     string
}

// one decision as its bank keeps it: the line the daemon removes, and where it stands
type decision struct {
	area, line, heading string
	index               int
}

func (s *decisionsSection) load(e *env.Env) {
	s.pending++
	request := s.pending
	var result protocol.LearningDecisionsResult
	e.Call(protocol.MLearningDecisions, protocol.LearningDecisionsParams{}, &result, func(err error) {
		if request != s.pending {
			return
		}
		if err != nil {
			s.err = err.Error()
			return
		}
		s.banks, s.err = result.Banks, ""
	})
}

// a bank's decisions in its areas' order; headings name the topic a decision sits under
func bankDecisions(bank protocol.DecisionBank) []decision {
	var decisions []decision
	for _, area := range protocol.DecisionAreas {
		text := bank.Architecture
		switch area {
		case protocol.DecisionProduct:
			text = bank.Product
		case protocol.DecisionStyle:
			text = bank.Style
		}
		heading := ""
		for index, line := range decisionLines(text) {
			if strings.HasPrefix(line, "## ") || strings.HasPrefix(line, "### ") {
				heading = strings.TrimLeft(strings.TrimSpace(line), "# ")
				continue
			}
			if strings.HasPrefix(line, "- ") {
				decisions = append(decisions, decision{area: area, line: line, heading: heading, index: index})
			}
		}
	}
	return decisions
}

func (s *decisionsSection) layout(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Theme
	if s.rows == nil {
		s.rows = make(map[string]*itemRow)
	}
	var rows []layout.Widget
	if s.err != "" {
		rows = append(rows, look.Paragraph(th, th.T.Detail, th.R.Jasper, i18n.Tf("Could not read project decisions: %s", s.err)))
	}
	for _, bank := range s.banks {
		bank := bank
		decisions := bankDecisions(bank)
		project := projectName(bank.Project)
		// a bank that failed or waits says so once, as its project's own line
		if bank.Error != "" || bank.Queued > 0 {
			note, ink := i18n.Tf("%s: %d waiting to be added", project, bank.Queued), th.R.Fg3
			if bank.Error != "" {
				note, ink = i18n.Tf("%s: %s", project, bank.Error), th.R.Jasper
			}
			rows = append(rows, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: th.Sp.S3, Top: th.Sp.S1, Bottom: th.Sp.S1}.Layout(gtx, oneLine(th, th.T.Caption, ink, note))
			})
		}
		for _, item := range decisions {
			item := item
			key := bank.Project + "\x00" + item.area + "\x00" + strconv.Itoa(item.index)
			row := s.rows[key]
			if row == nil {
				row = &itemRow{}
				s.rows[key] = row
			}
			text := strings.TrimSpace(strings.TrimPrefix(item.line, "- "))
			detail := look.Clauses(decisionAreaName(item.area), item.heading)
			spec := rowSpec{
				Title: text, Detail: detail, Trail: project,
				Menu: []kit.MenuItem{{Icon: look.Icon.Delete, Label: i18n.T("Remove decision"), Shortcut: i18n.T("Delete"), Danger: true}},
			}
			rows = append(rows, func(gtx layout.Context) layout.Dimensions {
				dimensions, event := row.layout(gtx, e, spec)
				if event.deleted || event.picked == 0 {
					s.remove(e, bank.Project, item)
				}
				return dimensions
			})
		}
	}
	return rowList(gtx, th, i18n.T("Decisions Rashin learns from project work are listed here."), rows)
}

func (s *decisionsSection) remove(e *env.Env, project string, item decision) {
	var updated protocol.DecisionBank
	e.Call(protocol.MLearningDecisionDelete, protocol.DecisionDeleteParams{Project: project, Area: item.area, Line: item.line}, &updated, func(err error) {
		if err != nil {
			e.Report(err)
			return
		}
		s.load(e)
		e.Notify(i18n.T("Decision removed."))
	})
}

func decisionLines(text string) []string {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	return strings.Split(strings.TrimSpace(text), "\n")
}

func decisionAreaName(area string) string {
	switch area {
	case protocol.DecisionArchitecture:
		return i18n.T("Architecture")
	case protocol.DecisionProduct:
		return i18n.T("Product")
	case protocol.DecisionStyle:
		return i18n.T("Style")
	}
	return area
}

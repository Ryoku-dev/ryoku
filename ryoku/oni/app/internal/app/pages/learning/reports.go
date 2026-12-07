package learning

import (
	"strconv"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/protocol"
)

type reportsSection struct {
	reports  protocol.LearningGrievancesResult
	rows     map[int64]*itemRow
	opened   int64
	clearAll kit.Plaque
	pending  uint64
	err      string
}

func (s *reportsSection) load(e *env.Env) {
	s.pending++
	request := s.pending
	var result protocol.LearningGrievancesResult
	e.Call(protocol.MLearningGrievances, protocol.LearningGrievancesParams{}, &result, func(err error) {
		if request != s.pending {
			return
		}
		if err != nil {
			s.err = err.Error()
			return
		}
		s.reports, s.err = result, ""
	})
}

// Clear all stands on the head while there is anything to clear
func (s *reportsSection) acts(gtx layout.Context, e *env.Env) []layout.Widget {
	if s.reports.Total == 0 {
		return nil
	}
	if s.clearAll.Clicked(gtx) {
		s.remove(e, nil)
	}
	s.clearAll.Kind, s.clearAll.Small, s.clearAll.Label = kit.PlaqueQuiet, true, i18n.T("Clear all")
	return []layout.Widget{func(gtx layout.Context) layout.Dimensions { return s.clearAll.Layout(gtx, e.Theme.Theme) }}
}

func (s *reportsSection) layout(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Theme
	if s.rows == nil {
		s.rows = make(map[int64]*itemRow)
	}
	var rows []layout.Widget
	if s.err != "" {
		rows = append(rows, look.Paragraph(th, th.T.Detail, th.R.Jasper, i18n.Tf("Could not read tool reports: %s", s.err)))
	}
	for _, report := range s.reports.Grievances {
		report := report
		row := s.rows[report.ID]
		if row == nil {
			row = &itemRow{}
			s.rows[report.ID] = row
		}
		show := i18n.T("Show report")
		if s.opened == report.ID {
			show = i18n.T("Hide report")
		}
		spec := rowSpec{
			Title: report.Tool + " #" + strconv.FormatInt(report.ID, 10), Detail: report.Report,
			Trail: look.Ago(gtx.Now, report.At), Open: s.opened == report.ID,
			Menu: []kit.MenuItem{
				{Icon: look.Icon.Show, Label: show, Shortcut: i18n.T("Enter")},
				{Icon: look.Icon.Delete, Label: i18n.T("Clear report"), Shortcut: i18n.T("Delete"), Danger: true},
			},
		}
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			dimensions, event := row.layout(gtx, e, spec)
			switch {
			case event.activated || event.picked == 0:
				if s.opened == report.ID {
					s.opened = 0
				} else {
					s.opened = report.ID
				}
			case event.deleted || event.picked == 1:
				s.remove(e, []int64{report.ID})
			}
			if s.opened != report.ID {
				return dimensions
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(layout.Context) layout.Dimensions { return dimensions }),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: th.Sp.S1, Bottom: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return kit.SlabContent(gtx, th.Theme, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(look.Paragraph(th, th.T.Detail, th.R.Fg2, report.Report)),
								layout.Rigid(layout.Spacer{Height: th.Sp.S3}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions { return look.Facts(gtx, th, reportFacts(report)) }),
							)
						})
					})
				}),
			)
		})
	}
	return rowList(gtx, th, i18n.T("If a tool misbehaves, Rashin keeps a private report here."), rows)
}

// where a report came from, each fact only when the report has it
func reportFacts(report protocol.Grievance) []look.FactRow {
	var rows []look.FactRow
	add := func(label, value string) {
		if value != "" {
			rows = append(rows, look.FactRow{Label: label, Value: value})
		}
	}
	add(i18n.T("Source"), report.Source)
	add(i18n.T("Model"), report.Model)
	add(i18n.T("Session"), report.Session)
	if !report.At.IsZero() {
		add(i18n.T("When"), report.At.Local().Format("2 Jan 2006 15:04"))
	}
	return rows
}

func (s *reportsSection) remove(e *env.Env, ids []int64) {
	e.Call(protocol.MLearningGrievancesClear, protocol.GrievancesClearParams{IDs: ids}, new(protocol.Empty), func(err error) {
		if err != nil {
			e.Report(err)
			return
		}
		if len(ids) == 0 || (len(ids) == 1 && ids[0] == s.opened) {
			s.opened = 0
		}
		s.load(e)
		e.Notify(i18n.T("Tool reports cleared."))
	})
}

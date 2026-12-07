// Package learning shows everything Ryoni learned and lets its owner remove it.
package learning

import (
	"path/filepath"
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/protocol"
)

const (
	sectionSkills    = "skills"
	sectionDecisions = "decisions"
	sectionRules     = "rules"
	sectionReports   = "reports"
)

var sections = []string{sectionSkills, sectionDecisions, sectionRules, sectionReports}

// the page's column: rows read across it, the pane stays around it
const columnWidth unit.Dp = 960

func sectionTitle(id string) string {
	switch id {
	case sectionSkills:
		return i18n.T("Skills it learned")
	case sectionDecisions:
		return i18n.T("Project decisions")
	case sectionRules:
		return i18n.T("Rules")
	case sectionReports:
		return i18n.T("Tool reports")
	}
	return i18n.T("Learning")
}

// the chip's word, shorter than the group's title
func sectionChip(id string) string {
	switch id {
	case sectionSkills:
		return i18n.T("Skills")
	case sectionDecisions:
		return i18n.T("Decisions")
	}
	return sectionTitle(id)
}

func sectionFeature(id string) string {
	switch id {
	case sectionSkills:
		return protocol.FeatureAutolearn
	case sectionDecisions:
		return protocol.FeatureDecisions
	case sectionRules:
		return protocol.FeatureRules
	case sectionReports:
		return protocol.FeatureGrievances
	}
	return ""
}

type Page struct {
	header    look.PaneHeader
	scroll    look.Scroller
	filters   kit.Filters
	features  [4]kit.Plaque
	rise      look.Reveal
	selected  string
	loaded    bool
	epoch     int
	changes   state.Learning
	skills    skillsSection
	decisions decisionsSection
	rules     rulesSection
	reports   reportsSection
}

func New() *Page { return &Page{} }

func (p *Page) Open(e *env.Env, section string) {
	if section != "" && !validSection(section) {
		section = ""
	}
	if p.selected != section {
		p.selected = section
		p.scroll.Position = layout.Position{}
		p.rise.Reset()
	}
	p.filters.Selected = filterIndex(section)
	p.load(e)
}

func validSection(section string) bool {
	for _, id := range sections {
		if id == section {
			return true
		}
	}
	return false
}

func filterIndex(section string) int {
	for index, id := range sections {
		if id == section {
			return index + 1
		}
	}
	return 0
}

func (p *Page) New(*env.Env)     {}
func (p *Page) NewLabel() string { return "" }

// the chips on the page pick a kind, so the sidebar lists nothing under Learning
func (p *Page) List(layout.Context, *env.Env) look.ListDimensions { return look.ListDimensions{} }

func (p *Page) Overlay(layout.Context, *env.Env) bool { return false }

func (p *Page) counts() [4]int {
	decisions := 0
	for _, bank := range p.decisions.banks {
		decisions += len(bankDecisions(bank))
	}
	return [4]int{len(p.skills.result.Skills), decisions, len(p.rules.rules), p.reports.reports.Total}
}

func (p *Page) Content(gtx layout.Context, e *env.Env) layout.Dimensions {
	p.load(e)
	th := e.Theme
	if picked, ok := p.filters.Changed(); ok && picked <= len(sections) {
		section := ""
		if picked > 0 {
			section = sections[picked-1]
		}
		p.Open(e, section)
	}
	counts := p.counts()
	p.filters.Labels = append(p.filters.Labels[:0], i18n.T("All"))
	p.filters.Counts = append(p.filters.Counts[:0], counts[0]+counts[1]+counts[2]+counts[3])
	for index, id := range sections {
		p.filters.Labels = append(p.filters.Labels, sectionChip(id))
		p.filters.Counts = append(p.filters.Counts, counts[index])
	}
	items := []layout.Widget{
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: th.Sp.S4, Bottom: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return p.filters.Layout(gtx, th.Theme) })
		},
	}
	order := 0
	for index, id := range sections {
		if p.selected != "" && p.selected != id {
			continue
		}
		id, index, rise := id, index, order
		order++
		items = append(items, func(gtx layout.Context) layout.Dimensions {
			return p.rise.Group(gtx, th, rise, func(gtx layout.Context) layout.Dimensions { return p.section(gtx, e, id, index, counts[index]) })
		})
	}
	items = append(items, func(gtx layout.Context) layout.Dimensions { return layout.Spacer{Height: th.Sp.S6}.Layout(gtx) })
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			p.header.Cap = columnWidth
			return p.header.Layout(gtx, th, e.Overlays, look.PaneHeaderContent{
				Title:    i18n.T("Learning"),
				State:    offState(e),
				Scrolled: p.scroll.Position.First > 0 || p.scroll.Position.Offset > 0,
			})
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return p.scroll.Layout(gtx, th, len(items), func(gtx layout.Context, index int) layout.Dimensions {
				return look.Centred(gtx, e.Class, columnWidth, items[index])
			})
		}),
	)
}

// the one sentence of state: which kinds Ryoni is not learning now
func offState(e *env.Env) string {
	off := 0
	for _, id := range sections {
		if !e.Feature(sectionFeature(id)) {
			off++
		}
	}
	switch off {
	case 0:
		return ""
	case len(sections):
		return i18n.T("Learning is off")
	}
	return i18n.T("Some learning is off")
}

// a kind's ruled head with its count, then its rows lying on the pane
func (p *Page) section(gtx layout.Context, e *env.Env, id string, index, count int) layout.Dimensions {
	th := e.Theme
	var trail []layout.Widget
	if !e.Feature(sectionFeature(id)) {
		button := &p.features[index]
		if button.Clicked(gtx) {
			e.OpenSettings("features")
		}
		button.Kind, button.Small, button.Label = kit.PlaqueQuiet, true, i18n.T("Turn on in Features")
		trail = append(trail,
			kit.RawText(th.Theme, th.T.Caption, th.R.Fg3, i18n.T("Off")),
			func(gtx layout.Context) layout.Dimensions { return button.Layout(gtx, th.Theme) },
		)
	}
	if id == sectionRules {
		trail = append(trail, p.rules.acts(gtx, e)...)
	}
	if id == sectionReports {
		trail = append(trail, p.reports.acts(gtx, e)...)
	}
	head := func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{layout.Flexed(1, look.SectionHead(th, look.Head{Title: sectionTitle(id), Count: count}))}
		for _, widget := range trail {
			children = append(children, layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout), layout.Rigid(widget))
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	}
	body := func(gtx layout.Context) layout.Dimensions {
		switch id {
		case sectionSkills:
			return p.skills.layout(gtx, e)
		case sectionDecisions:
			return p.decisions.layout(gtx, e)
		case sectionRules:
			return p.rules.layout(gtx, e)
		}
		return p.reports.layout(gtx, e)
	}
	return layout.Inset{Top: th.Sp.S5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(head),
			layout.Rigid(layout.Spacer{Height: th.Sp.S2}.Layout),
			layout.Rigid(body),
		)
	})
}

// rows of one kind, 2 apart; an empty kind says how it fills in one line
func rowList(gtx layout.Context, th *look.Theme, empty string, rows []layout.Widget) layout.Dimensions {
	if len(rows) == 0 {
		return layout.Inset{Left: th.Sp.S3, Top: th.Sp.S1}.Layout(gtx, look.Paragraph(th, th.T.Detail, th.R.Fg3, empty))
	}
	children := make([]layout.FlexChild, 0, 2*len(rows))
	for index, row := range rows {
		if index > 0 {
			children = append(children, layout.Rigid(layout.Spacer{Height: 2}.Layout))
		}
		children = append(children, layout.Rigid(row))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// what a row opened, under it: the full text in a quiet slab
func opened(gtx layout.Context, th *look.Theme, text string) layout.Dimensions {
	return layout.Inset{Top: th.Sp.S1, Bottom: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return kit.SlabContent(gtx, th.Theme, look.Paragraph(th, th.T.Detail, th.R.Fg2, strings.TrimSpace(text)))
	})
}

func (p *Page) load(e *env.Env) {
	snapshot := e.Snapshot()
	changes := e.Store.Learning()
	if !p.loaded || p.epoch != snapshot.Epoch || changes.Skills != p.changes.Skills {
		p.skills.load(e)
	}
	if !p.loaded || p.epoch != snapshot.Epoch || changes.Decisions != p.changes.Decisions {
		p.decisions.load(e)
	}
	if !p.loaded || p.epoch != snapshot.Epoch || changes.Rules != p.changes.Rules {
		p.rules.load(e)
	}
	if !p.loaded || p.epoch != snapshot.Epoch || changes.Grievances != p.changes.Grievances {
		p.reports.load(e)
	}
	p.loaded, p.epoch, p.changes = true, snapshot.Epoch, changes
}

func projectName(path string) string {
	name := filepath.Base(strings.TrimRight(path, "/"))
	if name == "." || name == "/" {
		return path
	}
	return name
}

// Package memory is the Memory page: everything Ryoni remembers as a list,
// with the memory picked open beside it to read, change, pin or forget.
package memory

import (
	"image"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/pages/memoryui"
	"ryoku/oni/app/internal/protocol"
)

// the column the list stands in
const columnWidth unit.Dp = 960

// the header's acts, in the order they stand
const (
	actSees = iota
	actAdd
)

type Page struct {
	place env.MemoryPlace

	header look.PaneHeader
	scroll look.Scroller
	rise   look.Reveal
	visit  visit

	search  kit.Search
	filters kit.Filters
	sort    look.Select
	sorting string

	list    list
	rows    memoryui.Rows
	headers map[string]*groupHeader
	// the memory open beside the list, and the row that takes the keyboard the next time it is drawn
	selected string
	focusRow string
	// how many items the scroller last laid out
	laidOut int

	empty emptyActs
	panel panel
	// the teams a suggestion names, read once a frame
	teams []protocol.Team

	forgetAll memoryui.ForgetAll
	importing memoryui.Import
}

func New() *Page { return &Page{} }

// a page is drawn only while it is shown but asked for its dialogs every frame, which tells a visit from a redraw
type visit struct {
	drawn, shown bool
}

func (v *visit) arrive() bool {
	arrived := !v.shown
	v.drawn = true
	return arrived
}

func (v *visit) frame() { v.shown, v.drawn = v.drawn, false }

// Open shows place, opening its memory's editor beside the list when it names one.
func (p *Page) Open(e *env.Env, place env.MemoryPlace) {
	if !env.ValidMemoryFilter(place.Filter) {
		place.Filter = env.MemoryAll
	}
	if p.place != place {
		p.scroll.Position = layout.Position{}
	}
	p.place = place
	p.filters.Selected = filterIndex(place.Filter)
	if place.Card {
		p.panel.showCard(e)
	}
	if place.ID != "" {
		p.selected, p.focusRow = place.ID, place.ID
		id := place.ID
		e.GetMemory(id, func(memory protocol.Memory, err error) {
			if err != nil {
				e.Report(err)
				return
			}
			if p.place.ID == id {
				p.panel.showMemory(e, memory)
				p.panel.editor.Open(e, memory)
			}
		})
	}
}

// AddMemory opens a blank editor beside the list, applying to what the
// filter shows.
func (p *Page) AddMemory() {
	scope := protocol.MemoryYou
	if p.place.Scope != "" {
		scope = p.place.Scope
	}
	p.selected = ""
	p.panel.add, p.panel.card, p.panel.pending = true, false, true
	p.panel.editor.OpenNew(scope)
}

func (p *Page) NewLabel() string { return "" }

// the Memory page makes nothing new of its own, the New plaque belongs to where it was opened from
func (p *Page) New(*env.Env) {}

func (p *Page) Overlay(gtx layout.Context, e *env.Env) bool {
	p.visit.frame()
	open := p.forgetAll.Layout(gtx, e)
	return p.importing.Layout(gtx, e) || open
}

// the filters stand on the page, so the sidebar lists nothing under Memory
func (p *Page) List(layout.Context, *env.Env) look.ListDimensions { return look.ListDimensions{} }

// memory is off until the first-run card is answered, and off again whenever Use memory is
func memoryOn(settings protocol.MemorySettings) bool { return settings.Asked && settings.Use }

// the one sentence of state under the title: how much is kept and what waits for you
func stateLine(status protocol.MemoryStatus, settings protocol.MemorySettings, place env.MemoryPlace) string {
	counts := status.Counts
	if !memoryOn(settings) {
		return i18n.T("Memory is off")
	}
	if place.Scope != "" {
		return i18n.Tf("Only what applies to %s", scopeName(status.Scopes, place.Scope))
	}
	switch {
	case counts.All == 0:
		return ""
	case counts.Suggested == 1:
		return i18n.Tf("%s memories, one suggestion waits for you", look.Count(counts.All))
	case counts.Suggested > 1:
		return i18n.Tf("%s memories, %s suggestions wait for you", look.Count(counts.All), look.Count(counts.Suggested))
	}
	return i18n.Tf("%s memories", look.Count(counts.All))
}

func scopeName(scopes []protocol.MemoryScope, id string) string {
	for _, scope := range memoryui.ScopeOptions(scopes, id) {
		if scope.ID == id {
			return scope.Name
		}
	}
	return id
}

func (p *Page) Content(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Theme
	snapshot := e.Snapshot()
	status := memoryStatus(e)
	p.teams = snapshot.Teams
	if p.visit.arrive() {
		p.rise.Reset()
	}
	p.handle(gtx, e)
	// Add memory may come from the palette, before the page has the env to open the panel with
	if p.panel.pending {
		p.panel.pending = false
		p.panel.sheet.Open(e)
	}
	p.list.ensure(e, p.params(), snapshot.MemoryRevision)
	p.panel.follow(e, p.list.memories, p.list.loaded)
	items := p.items(e, status)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			content := look.PaneHeaderContent{
				Title:    i18n.T("Memory"),
				State:    stateLine(status, snapshot.Settings.Memory, p.place),
				Scrolled: p.scroll.Position.First > 0 || p.scroll.Position.Offset > 0,
				Actions: []look.HeaderAction{
					{Label: i18n.T("What Ask sees"), On: p.panel.card},
					{Icon: look.Icon.Add, Label: i18n.T("Add memory"), Gold: !p.panel.editor.IsOpen()},
				},
				Menu: []kit.MenuItem{
					{Icon: look.Icon.Import, Label: i18n.T("Import from another assistant")},
					{Icon: look.Icon.FolderOpen, Label: i18n.T("Open the folder")},
					{Icon: look.Icon.Settings, Label: i18n.T("Settings")},
					{Divider: true},
					{Icon: look.Icon.Delete, Label: i18n.T("Forget everything"), Danger: true},
				},
			}
			if status.Caps.LeavesMachine {
				content.Facts = []look.HeaderFact{{Text: i18n.T("Leaves this computer"), Kind: look.FactMark}}
			}
			p.header.Cap = columnWidth
			return p.header.Layout(gtx, th, e.Overlays, content)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			dimensions := p.scroll.Layout(gtx, th, len(items), func(gtx layout.Context, index int) layout.Dimensions {
				return look.Centred(gtx, e.Class, columnWidth, items[index])
			})
			p.laidOut = len(items)
			return dimensions
		}),
	)
}

func (p *Page) handle(gtx layout.Context, e *env.Env) {
	for {
		event, ok := gtx.Event(
			key.Filter{Name: "F", Required: key.ModShortcut},
			key.Filter{Focus: &p.search.Editor, Name: key.NameEscape},
		)
		if !ok {
			break
		}
		pressed, ok := event.(key.Event)
		if !ok || pressed.State != key.Press {
			continue
		}
		if pressed.Name == key.NameEscape {
			p.search.SetText("")
			continue
		}
		p.search.Focus(gtx)
	}
	if action, ok := p.header.ActionClicked(); ok {
		switch action {
		case actSees:
			if p.panel.card {
				p.panel.close(e)
			} else {
				p.panel.showCard(e)
			}
		case actAdd:
			p.AddMemory()
		}
	}
	if item, ok := p.header.MenuClicked(); ok {
		switch item {
		case 0:
			p.importing.Open(p.place.Scope)
		case 1:
			openFolder(e)
		case 2:
			e.OpenSettings("memory")
		case 4:
			p.forgetAll.Open("")
		}
	}
	if picked, ok := p.filters.Changed(); ok && picked < len(env.MemoryFilters) {
		e.OpenMemory(env.MemoryPlace{Filter: env.MemoryFilters[picked]})
	}
	if picked, ok := p.sort.Changed(); ok && picked < len(sorts) {
		p.sorting = sorts[picked]
	}
	p.empty.handle(gtx, e, p)
}

func openFolder(e *env.Env) {
	if path := memoryStatus(e).Path; path != "" {
		e.OpenFolder(path)
	}
}

func (p *Page) params() protocol.MemoryListParams {
	params := env.MemoryListParams(p.place)
	params.Query, params.Sort = p.search.Text(), p.sorting
	return params
}

func memoryStatus(e *env.Env) protocol.MemoryStatus {
	if status := e.Snapshot().Memory; status != nil {
		return *status
	}
	return protocol.MemoryStatus{}
}

// the page's items in the order the column scrolls them: the tools, then the groups of rows
func (p *Page) items(e *env.Env, status protocol.MemoryStatus) []layout.Widget {
	th := e.Theme
	gap := func(height unit.Dp) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, gtx.Dp(height))}
		}
	}
	risen := func(order int, widget layout.Widget) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions { return p.rise.Group(gtx, th, order, widget) }
	}
	if empty, isEmpty := p.pageEmpty(e, status); isEmpty {
		return []layout.Widget{risen(0, empty)}
	}
	items := []layout.Widget{
		gap(th.Sp.S4),
		risen(0, func(gtx layout.Context) layout.Dimensions { return p.layoutTools(gtx, e, status) }),
		gap(th.Sp.S3),
	}
	for _, row := range p.listItems(e, status) {
		items = append(items, risen(1, row))
	}
	return append(items, gap(th.Sp.S6))
}

// the search with the sort beside it, and the chips that filter the list under them
func (p *Page) layoutTools(gtx layout.Context, e *env.Env, status protocol.MemoryStatus) layout.Dimensions {
	th := e.Theme
	p.search.Placeholder, p.search.Hint = i18n.T("Search memory"), "Ctrl F"
	p.filters.Labels = p.filters.Labels[:0]
	p.filters.Counts = p.filters.Counts[:0]
	for _, filter := range env.MemoryFilters {
		p.filters.Labels = append(p.filters.Labels, filterLabel(filter))
		p.filters.Counts = append(p.filters.Counts, filterCount(status.Counts, filter))
	}
	p.sort.Form, p.sort.Label = look.SelectQuiet, i18n.T("Sort")
	sortAt := 0
	for index, sort := range sorts {
		if sort == p.sorting {
			sortAt = index
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(look.SettingsControl+100))
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return p.search.Layout(gtx, th.Theme)
				}),
				layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return p.sort.Layout(gtx, th, e.Overlays, sortLabels(), sortAt)
				}),
			)
		}),
		layout.Rigid(layout.Spacer{Height: th.Sp.S3}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return p.filters.Layout(gtx, th.Theme) }),
	)
}

// Up and Down carry the keyboard to the next row, and the memory open beside the list with it while nothing is being edited there
func (p *Page) step(e *env.Env, order []string, from string, by int) {
	for index, id := range order {
		if id != from {
			continue
		}
		next := order[min(max(index+by, 0), len(order)-1)]
		p.focusRow = next
		if !p.panel.sheet.IsOpen() || p.panel.card || p.panel.editor.IsOpen() {
			return
		}
		for _, memory := range p.list.memories {
			if memory.ID == next {
				p.selected = next
				p.panel.showMemory(e, memory)
			}
		}
		return
	}
}

// a scope's place on the page: its filter, so the chips still say where it belongs
func (p *Page) showScope(e *env.Env, scope string) {
	e.OpenMemory(env.MemoryPlace{Filter: scopeFilter(scope), Scope: scope})
}

// the filter a scope belongs under
func scopeFilter(scope string) string {
	switch {
	case scope == protocol.MemoryYou:
		return env.MemoryAbout
	case strings.HasPrefix(scope, protocol.MemoryProjectPrefix):
		return env.MemoryProjects
	case strings.HasPrefix(scope, protocol.MemoryTeamPrefix):
		return env.MemoryTeams
	}
	return env.MemoryAll
}

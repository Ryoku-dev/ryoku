// Package index is the Index destination: the folders Ryoni has read, and
// search across what it found in them.
package index

import (
	"fmt"
	"image"
	"path/filepath"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/paths"
	"ryoku/oni/app/internal/protocol"
)

type Page struct {
	selected string

	list    look.SideList
	rowMenu kit.Menu
	header  look.PaneHeader
	rise    look.Rise

	search  kit.Search
	modes   kit.Filters
	scroll  look.Scroller
	query   string
	asked   string
	loading bool
	hits    []protocol.SearchHit
	rows    map[int]*hitRow
	open    int
	focus   bool

	add         addDialog
	remove      removeDialog
	start       kit.Plaque
	folders     map[string]*folderRow
	collections collectionsPanel
}

type hitRow struct {
	click  kit.Click
	hover  look.Hover
	unfold kit.Disclosure
	file   kit.Plaque
}

var searchModes = [...]string{protocol.SearchHybrid, protocol.SearchLexical, protocol.SearchSemantic}

func New() *Page               { return &Page{open: -1} }
func (p *Page) New(e *env.Env) { p.add.ask(e, p) }

func (p *Page) Open(e *env.Env, route string) {
	if !e.Feature("collections") {
		return
	}
	if route == "" {
		p.collections.selected = ""
		return
	}
	if route == "collections" || strings.HasPrefix(route, "collections/") {
		p.collections.selected = strings.TrimPrefix(route, "collections/")
		if p.collections.selected == "collections" {
			p.collections.selected = "saved"
		}
		p.collections.load(e)
	}
}

func (p *Page) NewLabel() string { return i18n.T("Add folder") }

func (p *Page) Overlay(gtx layout.Context, e *env.Env) bool {
	p.add.layout(gtx, e, p)
	p.remove.layout(gtx, e, p)
	if e.Feature("collections") {
		p.collections.overlay(gtx, e)
	}
	return look.AnyOpen(&p.add.dialog, &p.remove.confirm.Dialog) || e.Feature("collections") && p.collections.dialog.Open
}

func (p *Page) selectedIndex(e *env.Env) (protocol.IndexInfo, bool) {
	indexes := e.Snapshot().Indexes
	for _, info := range indexes {
		if info.ID == p.selected {
			return info, true
		}
	}
	if len(indexes) > 0 {
		p.selected = indexes[0].ID
		return indexes[0], true
	}
	return protocol.IndexInfo{}, false
}

func (p *Page) List(gtx layout.Context, e *env.Env) look.ListDimensions {
	snapshot := e.Snapshot()
	if e.Feature("collections") {
		p.collections.ensure(e)
	}
	selected, _ := p.selectedIndex(e)
	rows := make([]look.SideRow, 0, len(snapshot.Indexes))
	for _, info := range snapshot.Indexes {
		row := look.SideRow{ID: info.ID, Title: info.Name, Facts: i18n.Tf("%s files", grouped(info.Files)), Menu: true}
		switch info.State {
		case protocol.IndexIndexing:
			row.Working = true
			if progress, ok := snapshot.Progress[info.ID]; ok && progress.Total > 0 {
				row.Facts = i18n.Tf("%s of %s files", grouped(progress.Done), grouped(progress.Total))
			}
		case protocol.IndexError:
			row.Tone = palette.Failed
		}
		rows = append(rows, row)
	}
	p.list.Empty = i18n.T("Folders Ryoni has read are listed here.")
	groups := []look.SideGroup{{Title: i18n.T("Indexes"), Rows: rows}}
	selectedID := selected.ID
	if e.Feature("collections") {
		saved := []look.SideRow{{ID: "collection:new", Title: i18n.T("New collection")}}
		for _, collection := range p.collections.list {
			updated := collection.Updated
			if date, err := time.Parse(time.RFC3339, updated); err == nil {
				updated = look.Ago(gtx.Now, date)
			}
			saved = append(saved, look.SideRow{ID: "collection:" + collection.ID, Title: collection.Name, Facts: i18n.Tf("%d items · %s", collection.Items, updated)})
		}
		groups = append(groups, look.SideGroup{Title: i18n.T("Collections"), Rows: saved})
		if p.collections.selected != "" {
			selectedID = "collection:" + p.collections.selected
		}
	}
	dimensions := p.list.Layout(gtx, e.Theme, e.Overlays, groups, selectedID)
	for _, event := range p.list.Events() {
		switch event.Kind {
		case look.SideOpen:
			if e.Feature("collections") && strings.HasPrefix(event.ID, "collection:") {
				id := strings.TrimPrefix(event.ID, "collection:")
				if id == "new" {
					p.collections.edit("", "")
				} else {
					p.collections.selected = id
					p.collections.load(e)
					e.Navigate(protocol.TabIndex, "collections/"+id)
				}
				continue
			}
			p.collections.selected = ""
			p.choose(e, event.ID)
			e.Navigate(protocol.TabIndex, "")
		case look.SideMenu:
			p.openRowMenu(e, event.ID, event.Anchor)
		}
	}
	return dimensions
}

func (p *Page) openRowMenu(e *env.Env, id string, anchor image.Rectangle) {
	items := []kit.MenuItem{
		{Icon: look.Icon.Retry, Label: i18n.T("Read it again")},
		{Icon: look.Icon.Folder, Label: i18n.T("Open folder")},
		{Divider: true},
		{Icon: look.Icon.Delete, Label: i18n.T("Remove"), Danger: true},
	}
	tag := &p.rowMenu
	e.Overlays.Open(tag, anchor, look.Placement{}, func(gtx layout.Context) layout.Dimensions {
		dimensions := p.rowMenu.Layout(gtx, e.Theme.Theme, items)
		item, ok := p.rowMenu.Clicked(gtx)
		if !ok {
			return dimensions
		}
		e.Overlays.Close(tag)
		for _, info := range e.Snapshot().Indexes {
			if info.ID != id {
				continue
			}
			switch item {
			case 0:
				refresh(e, id)
			case 1:
				e.OpenFolder(info.Root)
			case 3:
				p.remove.open(info)
			}
		}
		return dimensions
	})
}

func refresh(e *env.Env, id string) {
	e.Call(protocol.MIndexRefresh, protocol.IndexRef{ID: id}, new(protocol.IndexInfo), func(err error) {
		if err != nil {
			e.Notify(err.Error())
		}
	})
}

func (p *Page) Content(gtx layout.Context, e *env.Env) layout.Dimensions {
	if e.Feature("collections") {
		p.collections.ensure(e)
		if p.collections.selected != "" {
			return p.collections.layout(gtx, e)
		}
	}
	info, ok := p.selectedIndex(e)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return p.layoutHeader(gtx, e) }),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if !ok {
				return p.layoutEmpty(gtx, e)
			}
			return p.layoutBody(gtx, e, info)
		}),
	)
}

func (p *Page) layoutEmpty(gtx layout.Context, e *env.Env) layout.Dimensions {
	p.start.Kind, p.start.Label = kit.PlaqueGold, i18n.T("Add folder")
	if p.start.Clicked(gtx) {
		p.add.ask(e, p)
	}
	return kit.Empty{
		Icon: look.Icon.Index, Title: i18n.T("Nothing is indexed yet"),
		Body:    i18n.T("Add a folder to search it by its words or by what the code does."),
		Actions: []*kit.Plaque{&p.start},
	}.Layout(gtx, e.Theme.Theme)
}

// the folders carry their own facts and actions, so the header names the place and opens collections
func (p *Page) layoutHeader(gtx layout.Context, e *env.Env) layout.Dimensions {
	content := look.PaneHeaderContent{
		Title:    i18n.T("Index"),
		Scrolled: p.scroll.Position.First > 0 || p.scroll.Position.Offset > 0,
	}
	if e.Feature("collections") {
		content.Actions = []look.HeaderAction{{Icon: look.Icon.Quote, Description: i18n.T("Collections")}}
	}
	p.header.Cap = look.ReadingColumnWidth
	dimensions := p.header.Layout(gtx, e.Theme, e.Overlays, content)
	if _, clicked := p.header.ActionClicked(); clicked && e.Feature("collections") {
		p.collections.selected = "saved"
		p.collections.load(e)
		e.Navigate(protocol.TabIndex, "collections/saved")
	}
	return dimensions
}

// what a folder's row says under its name: how far reading has come, or what it holds and when it was read
func folderFacts(now time.Time, info protocol.IndexInfo, progress protocol.IndexProgress, reading bool) string {
	switch {
	case info.State == protocol.IndexError && info.Error != "":
		return info.Error
	case info.State == protocol.IndexError:
		return i18n.T("Could not be read")
	case reading && progress.Total > 0:
		return i18n.Tf("Reading %s of %s files", grouped(progress.Done), grouped(progress.Total))
	case info.State == protocol.IndexIndexing:
		return i18n.T("Reading")
	case info.Updated != nil:
		return i18n.Tf("%s files · read %s", grouped(info.Files), look.Ago(now, *info.Updated))
	}
	return i18n.Tf("%s files", grouped(info.Files))
}

// the field stands at the head of the column; under it the folders it can search, or what it found
func (p *Page) layoutBody(gtx layout.Context, e *env.Env, info protocol.IndexInfo) layout.Dimensions {
	th := e.Theme
	items := p.bodyItems(e, info)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: th.Sp.S5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return look.Centred(gtx, e.Class, look.ReadingColumnWidth, func(gtx layout.Context) layout.Dimensions {
					return p.layoutSearch(gtx, e, info)
				})
			})
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return p.scroll.Layout(gtx, th, len(items), func(gtx layout.Context, index int) layout.Dimensions {
				return look.Centred(gtx, e.Class, look.ReadingColumnWidth, items[index])
			})
		}),
	)
}

func (p *Page) bodyItems(e *env.Env, info protocol.IndexInfo) []layout.Widget {
	th := e.Theme
	if p.asked != "" && len(p.hits) > 0 {
		items := make([]layout.Widget, len(p.hits))
		for index := range p.hits {
			items[index] = func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Bottom: look.SideRowGap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return p.layoutHit(gtx, e, info, index)
				})
			}
		}
		return items
	}
	if p.asked != "" && p.loading {
		return []layout.Widget{func(gtx layout.Context) layout.Dimensions { return look.SkeletonRows(gtx, th, 4, true) }}
	}
	items := make([]layout.Widget, 0, 2)
	if p.asked != "" {
		note := i18n.Tf("Nothing in %s matches “%s”.", info.Name, p.asked)
		if p.modes.Selected != 0 {
			note += " " + i18n.T("Try words and meaning for a wider search.")
		}
		items = append(items, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: th.Sp.S4}.Layout(gtx, look.Paragraph(th, th.T.Body, th.R.Fg2, note))
		})
	}
	items = append(items, func(gtx layout.Context) layout.Dimensions {
		return look.Section(gtx, th, look.Head{Title: i18n.T("Folders")}, func(gtx layout.Context) layout.Dimensions {
			return p.layoutFolders(gtx, e)
		})
	})
	return items
}

func (p *Page) layoutFolders(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Theme
	snapshot := e.Snapshot()
	if p.folders == nil {
		p.folders = make(map[string]*folderRow)
	}
	children := make([]layout.FlexChild, 0, len(snapshot.Indexes))
	for _, info := range snapshot.Indexes {
		row := p.folders[info.ID]
		if row == nil {
			row = new(folderRow)
			p.folders[info.ID] = row
		}
		if row.click.Clicked(gtx) {
			p.choose(e, info.ID)
		}
		if row.more.Clicked(gtx) {
			size := gtx.Dp(32)
			p.openRowMenu(e, info.ID, e.Overlays.AnchorOf(&row.more.Clickable, image.Pt(size, size)))
		}
		progress, reading := snapshot.Progress[info.ID]
		tone := palette.Idle
		switch info.State {
		case protocol.IndexIndexing:
			tone = palette.Becoming
		case protocol.IndexError:
			tone = palette.Failed
		}
		facts := folderFacts(gtx.Now, info, progress, reading)
		selected := info.ID == p.selected
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: look.SideRowGap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return row.layout(gtx, th, info.Name, facts, tone, selected)
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// choose makes a folder the one searched, and asks it again what was asked of the last
func (p *Page) choose(e *env.Env, id string) {
	if p.selected != id {
		p.selected, p.hits, p.asked, p.open = id, nil, "", -1
		p.runSearch(e)
	}
	p.focus = true
}

func (p *Page) layoutSearch(gtx layout.Context, e *env.Env, info protocol.IndexInfo) layout.Dimensions {
	th := e.Theme
	p.search.Placeholder, p.search.Hint = i18n.Tf("Search %s", info.Name), i18n.T("Enter")
	p.search.Editor.Submit = true
	if p.focus {
		p.focus = false
		p.search.Focus(gtx)
	}
	for {
		raw, ok := p.search.Update(gtx)
		if !ok {
			break
		}
		if submit, ok := raw.(widget.SubmitEvent); ok {
			p.query = strings.TrimSpace(submit.Text)
			p.runSearch(e)
		}
	}
	p.modes.Labels = []string{i18n.T("Words and meaning"), i18n.T("Words"), i18n.T("Meaning")}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return p.search.Layout(gtx, th.Theme)
		}),
		layout.Rigid(layout.Spacer{Height: th.Sp.S2}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					dimensions := p.modes.Layout(gtx, th.Theme)
					if _, changed := p.modes.Changed(); changed {
						p.runSearch(e)
					}
					return dimensions
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.E.Layout(gtx, p.resultNote(th))
				}),
			)
		}),
		layout.Rigid(layout.Spacer{Height: th.Sp.S4}.Layout),
	)
}

func (p *Page) resultNote(th *look.Theme) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		switch {
		case p.loading:
			return look.Working{Active: true, Size: 16}.Layout(gtx, th.Theme)
		case p.asked == "" || len(p.hits) == 0:
			return layout.Dimensions{}
		case len(p.hits) == 1:
			return kit.Text(th.Theme, th.T.Caption, th.R.Fg3, i18n.T("One result"))(gtx)
		default:
			return kit.Text(th.Theme, th.T.Caption, th.R.Fg3, i18n.Tf("%d results", len(p.hits)))(gtx)
		}
	}
}

func (p *Page) layoutHit(gtx layout.Context, e *env.Env, info protocol.IndexInfo, index int) layout.Dimensions {
	th := e.Theme
	hit := p.hits[index]
	row := p.rows[index]
	if row == nil {
		row = new(hitRow)
		p.rows[index] = row
	}
	if row.click.Clicked(gtx) {
		if p.open == index {
			p.open = -1
		} else {
			p.open = index
		}
	}
	row.file.Kind, row.file.Small, row.file.Icon, row.file.Label = kit.PlaqueQuiet, true, look.Icon.OpenInNew, i18n.T("Open file")
	if row.file.Clicked(gtx) {
		e.Open(filepath.Join(info.Root, hit.Path))
	}
	height := gtx.Dp(look.SideRowTall)
	head := func(gtx layout.Context) layout.Dimensions {
		size := image.Pt(gtx.Constraints.Max.X, height)
		gtx.Constraints = layout.Exact(size)
		dimensions, hover := row.hover.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions {
			return row.click.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: size} })
		})
		look.RowWash(gtx, th, image.Rectangle{Max: size}, hover, 0, p.open == index)
		title, quiet := look.RowInk(th, p.open == index)
		inset := gtx.Dp(th.Sp.S3)
		text := gtx
		text.Constraints = layout.Constraints{Max: image.Pt(size.X-2*inset, size.Y)}
		look.MiddleLeft(text, inset, size.Y, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(kit.RawText(th.Theme, th.T.Mono, title, fmt.Sprintf("%s:%d", hit.Path, hit.Start))),
						layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
						layout.Flexed(1, kit.RawText(th.Theme, th.T.Label, quiet, hit.Symbol)),
					)
				}),
				layout.Rigid(kit.RawText(th.Theme, th.T.Detail, quiet, firstLine(hit.Snippet))),
			)
		})
		return dimensions
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(head),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			row.unfold.Open = p.open == index
			return row.unfold.Layout(gtx, th.Theme, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: th.Sp.S1, Bottom: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return kit.SlabContent(gtx, th.Theme, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(look.Paragraph(th, th.T.Mono, th.R.Fg2, strings.TrimRight(hit.Snippet, "\n"))),
							layout.Rigid(layout.Spacer{Height: th.Sp.S3}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions { return row.file.Layout(gtx, th.Theme) }),
						)
					})
				})
			})
		}),
	)
}

func firstLine(text string) string {
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return line
		}
	}
	return ""
}

func (p *Page) runSearch(e *env.Env) {
	if p.query == "" {
		p.hits, p.asked, p.open = nil, "", -1
		return
	}
	query := p.query
	params := protocol.SearchParams{
		IndexRef: protocol.IndexRef{ID: p.selected}, Query: query, Limit: 40,
		Mode: searchModes[min(p.modes.Selected, len(searchModes)-1)],
	}
	p.loading, p.asked = true, query
	var result protocol.SearchResult
	e.Call(protocol.MIndexSearch, params, &result, func(err error) {
		p.loading = false
		if err != nil {
			e.Notify(err.Error())
			return
		}
		p.hits, p.rows, p.open = result.Hits, make(map[int]*hitRow), -1
		p.scroll.ScrollTo(0)
	})
}

func grouped(value int) string {
	text := fmt.Sprint(value)
	for index := len(text) - 3; index > 0; index -= 3 {
		text = text[:index] + "," + text[index:]
	}
	return text
}

// addDialog is the typed way to index a folder, for when no chooser answers
type addDialog struct {
	shown       bool
	dialog      kit.Dialog
	path        env.PathField
	add, cancel kit.Plaque
}

// ask goes straight to the system chooser: picking a folder indexes it
func (d *addDialog) ask(e *env.Env, page *Page) {
	e.ChooseFolder(i18n.T("Index a folder"), paths.Home(), func(path string) { d.submit(e, page, path) }, d.open)
}

func (d *addDialog) open() {
	d.shown, d.dialog.Open = true, true
	d.path.Editor.Submit = true
}

func (d *addDialog) submit(e *env.Env, page *Page, folder string) {
	var info protocol.IndexInfo
	e.Call(protocol.MIndexAdd, protocol.IndexAddParams{Path: folder}, &info, func(err error) {
		if err != nil {
			e.Notify(err.Error())
			return
		}
		d.path.SetText("")
		page.selected = info.ID
	})
}

func (d *addDialog) layout(gtx layout.Context, e *env.Env, page *Page) {
	if !d.shown {
		return
	}
	th := e.Theme
	submitted := false
	for {
		event, ok := d.path.Editor.Update(gtx)
		if !ok {
			break
		}
		if _, ok := event.(widget.SubmitEvent); ok {
			submitted = true
		}
	}
	d.path.Title = i18n.T("Index a folder")
	d.path.Label, d.path.Placeholder = i18n.T("Folder"), paths.Home()+"/Work/project"
	d.path.Help = i18n.T("Its files are read on this machine. Nothing leaves it.")
	d.cancel.Kind, d.cancel.Label = kit.PlaqueQuiet, i18n.T("Cancel")
	d.add.Kind, d.add.Label = kit.PlaqueGold, i18n.T("Add folder")
	folder := d.path.Path()
	if d.cancel.Clicked(gtx) {
		d.dialog.Dismiss(gtx)
	}
	if (d.add.Clicked(gtx) || submitted) && folder != "" {
		d.submit(e, page, folder)
		d.dialog.Dismiss(gtx)
	}
	d.dialog.Layout(gtx, th.Theme, i18n.T("Index a folder"),
		func(gtx layout.Context) layout.Dimensions { return d.path.Layout(gtx, e) },
		func(gtx layout.Context) layout.Dimensions { return d.cancel.Layout(gtx, th.Theme) },
		func(gtx layout.Context) layout.Dimensions { return d.add.Layout(gtx, th.Theme) },
	)
	if d.dialog.Closed() {
		d.shown = false
	}
}

type removeDialog struct {
	info    protocol.IndexInfo
	confirm kit.Confirm
}

func (d *removeDialog) open(info protocol.IndexInfo) {
	d.info, d.confirm.Dialog.Open, d.confirm.Danger = info, true, true
}

func (d *removeDialog) layout(gtx layout.Context, e *env.Env, page *Page) {
	if d.info.ID == "" {
		return
	}
	body := i18n.Tf("What Ryoni read from %s is deleted. The folder and its files stay.", d.info.Name)
	if d.confirm.Layout(gtx, e.Theme.Theme, i18n.T("Remove this index?"), body, i18n.T("Remove"), "") {
		id := d.info.ID
		e.Call(protocol.MIndexRemove, protocol.IndexRef{ID: id}, new(protocol.Empty), func(err error) {
			if err != nil {
				e.Notify(err.Error())
				return
			}
			if page.selected == id {
				page.selected, page.hits, page.asked = "", nil, ""
			}
		})
	}
	if d.confirm.Closed() {
		d.info = protocol.IndexInfo{}
	}
}

package index

import (
	"image"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"ryoku-i18n"
	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/protocol"
)

type collectionsPanel struct {
	loaded, loading bool
	selected        string
	list            []protocol.Collection
	items           []protocol.CollectionItem
	next            string
	total           int
	paging          bool
	more            kit.Plaque
	rows            map[string]*collectionRow
	header          look.PaneHeader
	scroll          look.Scroller
	chatting        bool
	picker          look.Select
	dialog          kit.Dialog
	name            kit.TextField
	editing         string
	save, cancel    kit.Plaque
}

type collectionRow struct {
	click                        kit.Click
	hover                        look.Hover
	unfold                       kit.Disclosure
	shown                        bool
	check, remove, open          kit.IconPlaque
	expand                       kit.Plaque
	checking, fetching, expanded bool
	full                         string
}

func (p *collectionsPanel) ensure(e *env.Env) {
	if p.loaded || p.loading {
		return
	}
	p.loading = true
	var result protocol.CollectionsListResult
	e.Call(protocol.MCollectionsList, protocol.CollectionsListParams{}, &result, func(err error) {
		p.loading, p.loaded = false, true
		if err != nil {
			e.Notify(err.Error())
			return
		}
		p.list = result.Collections
	})
}

func (p *collectionsPanel) load(e *env.Env) {
	id := p.selected
	p.items, p.rows = nil, make(map[string]*collectionRow)
	p.next, p.total, p.paging = "", 0, false
	p.scroll.ScrollTo(0)
	var result protocol.CollectionItemsResult
	e.Call(protocol.MCollectionsItems, protocol.CollectionItemsParams{Collection: id}, &result, func(err error) {
		if id != p.selected {
			return
		}
		if err != nil {
			e.Notify(err.Error())
			return
		}
		p.items, p.next, p.total = result.Items, result.Next, result.Total
	})
}

func (p *collectionsPanel) loadMore(e *env.Env) {
	if p.paging || p.next == "" {
		return
	}
	id, cursor := p.selected, p.next
	p.paging = true
	var result protocol.CollectionItemsResult
	e.Call(protocol.MCollectionsItems, protocol.CollectionItemsParams{Collection: id, Cursor: cursor}, &result, func(err error) {
		if id != p.selected {
			return
		}
		p.paging = false
		if err != nil {
			e.Notify(err.Error())
			return
		}
		p.items = append(p.items, result.Items...)
		p.next, p.total = result.Next, result.Total
	})
}

func (p *collectionsPanel) edit(id, name string) {
	p.editing = id
	p.name.SetText(name)
	p.name.Editor.SingleLine, p.name.Editor.MaxLen = true, 100
	p.dialog.Open = true
}

func (p *collectionsPanel) overlay(gtx layout.Context, e *env.Env) {
	if !p.dialog.Open {
		return
	}
	p.save.Kind, p.save.Label = kit.PlaqueGold, i18n.T("Save collection")
	p.cancel.Kind, p.cancel.Label = kit.PlaqueQuiet, i18n.T("Cancel")
	if p.cancel.Clicked(gtx) {
		p.dialog.Dismiss(gtx)
	}
	if p.save.Clicked(gtx) && strings.TrimSpace(p.name.Text()) != "" && !p.save.Busy {
		if p.editing == ":file" {
			p.addFile(e, strings.TrimSpace(p.name.Text()))
			p.dialog.Dismiss(gtx)
		} else {
			p.save.Busy = true
			var result protocol.Collection
			e.Call(protocol.MCollectionsSave, protocol.CollectionSaveParams{ID: p.editing, Name: p.name.Text()}, &result, func(err error) {
				p.save.Busy = false
				if err != nil {
					e.Notify(err.Error())
					return
				}
				p.dialog.Open = false
				p.selected, p.loaded = result.ID, false
				p.ensure(e)
				p.load(e)
			})
		}
	}
	title := i18n.T("New collection")
	if p.editing != "" {
		title = i18n.T("Rename collection")
	}
	label := i18n.T("Collection name")
	if p.editing == ":file" {
		title, label, p.save.Label = i18n.T("Add a file"), i18n.T("File path"), i18n.T("Save file")
	}
	p.dialog.Layout(gtx, e.Theme.Theme, title,
		func(gtx layout.Context) layout.Dimensions {
			return look.Named(gtx, label, func(gtx layout.Context) layout.Dimensions { return p.name.Layout(gtx, e.Theme.Theme) })
		},
		func(gtx layout.Context) layout.Dimensions { return p.cancel.Layout(gtx, e.Theme.Theme) },
		func(gtx layout.Context) layout.Dimensions { return p.save.Layout(gtx, e.Theme.Theme) })
}

func (p *collectionsPanel) addFile(e *env.Env, path string) {
	var result protocol.CollectionItem
	e.Call(protocol.MCollectionsAdd, protocol.CollectionAddParams{Collection: p.selected, Kind: "file", Path: path}, &result, func(err error) {
		if err != nil {
			e.Notify(err.Error())
			return
		}
		p.loaded = false
		p.ensure(e)
		p.load(e)
	})
}

func (p *collectionsPanel) layout(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Theme
	name := i18n.T("Saved")
	for _, item := range p.list {
		if item.ID == p.selected {
			name = item.Name
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return p.layoutHeader(gtx, e, name) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if len(p.list) < 2 {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: th.Sp.S4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return look.Centred(gtx, e.Class, look.ReadingColumnWidth, func(gtx layout.Context) layout.Dimensions { return p.layoutPicker(gtx, e) })
			})
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if len(p.items) == 0 {
				return kit.Empty{Icon: look.Icon.Index, Title: i18n.T("Nothing saved yet"), Body: i18n.T("Answers and excerpts you save from Theia gather here.")}.Layout(gtx, th.Theme)
			}
			count := len(p.items)
			if p.next != "" {
				count++
			}
			return layout.Inset{Top: th.Sp.S4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return p.scroll.Layout(gtx, th, count, func(gtx layout.Context, index int) layout.Dimensions {
					return look.Centred(gtx, e.Class, look.ReadingColumnWidth, func(gtx layout.Context) layout.Dimensions {
						if index == len(p.items) {
							p.more.Kind, p.more.Small, p.more.Busy = kit.PlaqueQuiet, true, p.paging
							p.more.Label = i18n.Tf("Show more, %d of %d shown", len(p.items), p.total)
							if p.more.Clicked(gtx) {
								p.loadMore(e)
							}
							return layout.Inset{Top: th.Sp.S2, Bottom: th.Sp.S5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return p.more.Layout(gtx, th.Theme)
							})
						}
						return layout.Inset{Bottom: look.SideRowGap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return p.item(gtx, e, p.items[index])
						})
					})
				})
			})
		}),
	)
}

// the one gold verb is talking to the collection; renaming, a new collection and the way back fold under the menu
func (p *collectionsPanel) layoutHeader(gtx layout.Context, e *env.Env, name string) layout.Dimensions {
	content := look.PaneHeaderContent{
		Title: name,
		Facts: []look.HeaderFact{{Text: i18n.Tf("%d saved", p.total)}},
		Actions: []look.HeaderAction{
			{Icon: look.Icon.Attach, Description: i18n.T("Add files")},
			{Icon: look.Icon.Ask, Label: i18n.T("Chat with this collection"), Gold: true, Busy: p.chatting, Disabled: len(p.items) == 0},
		},
		Menu: []kit.MenuItem{
			{Icon: look.Icon.Add, Label: i18n.T("New collection")},
			{Label: i18n.T("Rename")},
			{Divider: true},
			{Icon: look.Icon.Index, Label: i18n.T("Back to folders")},
		},
	}
	p.header.Cap = look.ReadingColumnWidth
	dimensions := p.header.Layout(gtx, e.Theme, e.Overlays, content)
	if action, clicked := p.header.ActionClicked(); clicked {
		if action == 0 {
			e.ChooseFiles(i18n.T("Add files to collection"), func(paths []string) {
				for _, path := range paths {
					p.addFile(e, path)
				}
			}, func() { p.edit(":file", ""); p.name.Editor.MaxLen = 4096 })
		} else {
			p.startChat(e)
		}
	}
	if item, ok := p.header.MenuClicked(); ok {
		switch item {
		case 0:
			p.edit("", "")
		case 1:
			p.edit(p.selected, name)
		case 3:
			p.selected = ""
			e.Navigate(protocol.TabIndex, "")
		}
	}
	return dimensions
}

func (p *collectionsPanel) startChat(e *env.Env) {
	if len(p.items) == 0 || p.chatting {
		return
	}
	p.chatting = true
	var result protocol.AskResult
	e.Call(protocol.MCollectionsChat, protocol.CollectionChatParams{Collection: p.selected}, &result, func(err error) {
		p.chatting = false
		if err != nil {
			e.Notify(err.Error())
			return
		}
		e.Attach(result.Session.ID, func(err error) {
			if err != nil {
				e.Notify(err.Error())
				return
			}
			e.Navigate(protocol.TabAsk, result.Session.ID)
		})
	})
}

func (p *collectionsPanel) layoutPicker(gtx layout.Context, e *env.Env) layout.Dimensions {
	labels, selected := make([]string, len(p.list)), 0
	for i, item := range p.list {
		labels[i] = item.Name
		if item.ID == p.selected {
			selected = i
		}
	}
	p.picker.Form, p.picker.Label = look.SelectQuiet, i18n.T("Collection")
	dimensions := p.picker.Layout(gtx, e.Theme, e.Overlays, labels, selected)
	if at, changed := p.picker.Changed(); changed && at >= 0 && at < len(p.list) {
		p.selected = p.list[at].ID
		p.load(e)
		e.Navigate(protocol.TabIndex, "collections/"+p.selected)
	}
	return dimensions
}

func (p *collectionsPanel) item(gtx layout.Context, e *env.Env, item protocol.CollectionItem) layout.Dimensions {
	th := e.Theme
	row := p.rows[item.ID]
	if row == nil {
		row = &collectionRow{}
		p.rows[item.ID] = row
	}
	row.expand.Kind, row.expand.Small, row.expand.Label, row.expand.Busy = kit.PlaqueQuiet, true, i18n.T("Read full item"), row.fetching
	if row.expanded {
		row.expand.Label = i18n.T("Show preview")
	}
	if row.expand.Clicked(gtx) {
		if row.expanded {
			row.expanded = false
		} else if row.full != "" {
			row.expanded = true
		} else {
			row.fetching = true
			var result protocol.CollectionItemsResult
			e.Call(protocol.MCollectionsItems, protocol.CollectionItemsParams{Collection: item.Collection, ID: item.ID}, &result, func(err error) {
				row.fetching = false
				if err != nil {
					e.Notify(err.Error())
					return
				}
				if result.Item != nil {
					row.full, row.expanded = result.Item.Text, true
				}
			})
		}
	}
	if row.check.Clicked(gtx) && !row.checking {
		row.checking = true
		var result protocol.CollectionItem
		e.Call(protocol.MCollectionsCheck, protocol.CollectionCheckParams{Collection: item.Collection, ID: item.ID}, &result, func(err error) {
			row.checking = false
			if err != nil {
				e.Notify(err.Error())
				return
			}
			for i := range p.items {
				if p.items[i].ID == result.ID {
					p.items[i].Changed, p.items[i].Checked = result.Changed, result.Checked
				}
			}
			if !result.Changed {
				e.Notify(i18n.T("The saved content is still there"))
			}
		})
	}
	if row.remove.Clicked(gtx) {
		e.Call(protocol.MCollectionsRemove, protocol.CollectionRemoveParams{Collection: item.Collection, ID: item.ID}, new(protocol.Empty), func(err error) {
			if err != nil {
				e.Notify(err.Error())
				return
			}
			p.loaded = false
			p.ensure(e)
			p.load(e)
		})
	}
	if row.open.Clicked(gtx) {
		path := item.Path
		if path == "" {
			path = item.Image
		}
		e.OpenPath(path)
	}
	date := item.Saved
	if parsed, err := time.Parse(time.RFC3339, item.Saved); err == nil {
		date = parsed.Local().Format("2 Jan 2006")
	}
	source := item.Source
	if item.URL != "" {
		source = item.URL
	}
	icon := look.Icon.File
	switch item.Kind {
	case "capture":
		icon = look.Icon.Screen
	case "url":
		icon = look.Icon.Link
	case "answer":
		icon = look.Icon.Ask
	case "excerpt":
		icon = look.Icon.Quote
	}
	detail := i18n.Tf("%s · %s", source, date)
	tone := palette.Idle
	if item.Changed {
		detail, tone = i18n.Tf("Changed since you saved it · %s", date), palette.Becoming
	}
	if row.click.Clicked(gtx) {
		row.shown = !row.shown
	}
	actions := make([]*kit.IconPlaque, 0, 3)
	if item.URL != "" || strings.HasPrefix(item.Source, "/") {
		row.check.Kind, row.check.Small, row.check.Icon, row.check.Description = kit.PlaqueQuiet, true, look.Icon.Retry, i18n.T("Check again")
		actions = append(actions, &row.check)
	}
	if item.Path != "" || item.Image != "" {
		row.open.Kind, row.open.Small, row.open.Icon, row.open.Description = kit.PlaqueQuiet, true, look.Icon.OpenInNew, i18n.T("Open saved file")
		actions = append(actions, &row.open)
	}
	row.remove.Kind, row.remove.Small, row.remove.Icon, row.remove.Description = kit.PlaqueQuiet, true, look.Icon.Delete, i18n.T("Remove")
	actions = append(actions, &row.remove)
	head := func(gtx layout.Context) layout.Dimensions {
		size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(look.SideRowTall))
		gtx.Constraints = layout.Exact(size)
		_, hover := row.hover.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions {
			return row.click.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: size} })
		})
		bounds := image.Rectangle{Max: size}
		look.RowWash(gtx, th, bounds, hover, 0, row.shown)
		kit.ToneMark(gtx, th.Theme, bounds, tone)
		ink, quiet := look.RowInk(th, row.shown)
		right := size.X - gtx.Dp(th.Sp.S1)
		for index := len(actions) - 1; index >= 0; index-- {
			free := gtx
			free.Constraints = layout.Constraints{Max: size}
			record := op.Record(gtx.Ops)
			dimensions := actions[index].Layout(free, th.Theme)
			call := record.Stop()
			right -= dimensions.Size.X
			offset := op.Offset(image.Pt(right, (size.Y-dimensions.Size.Y)/2)).Push(gtx.Ops)
			call.Add(gtx.Ops)
			offset.Pop()
		}
		left := gtx.Dp(th.Sp.S3)
		look.PlaceIcon(gtx, icon, image.Pt(left, (size.Y-gtx.Dp(18))/2), 18, quiet)
		left += gtx.Dp(18) + gtx.Dp(th.Sp.S2)
		text := gtx
		text.Constraints = layout.Constraints{Max: image.Pt(max(0, right-gtx.Dp(th.Sp.S2)-left), size.Y)}
		look.MiddleLeft(text, left, size.Y, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(kit.RawText(th.Theme, th.T.Body, ink, item.Title)),
				layout.Rigid(kit.RawText(th.Theme, th.T.Detail, quiet, detail)),
			)
		})
		return layout.Dimensions{Size: size}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(head),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			row.unfold.Open = row.shown
			return row.unfold.Layout(gtx, th.Theme, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: th.Sp.S2, Bottom: th.Sp.S3, Left: th.Sp.S3, Right: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					text := item.Text
					if row.expanded {
						text = row.full
					}
					children := []layout.FlexChild{layout.Rigid(look.Paragraph(th, th.T.Body, th.R.Fg2, text))}
					if item.Truncated {
						children = append(children,
							layout.Rigid(layout.Spacer{Height: th.Sp.S2}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions { return row.expand.Layout(gtx, th.Theme) }),
						)
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
				})
			})
		}),
	)
}

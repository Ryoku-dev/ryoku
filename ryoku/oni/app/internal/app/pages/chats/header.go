package chats

import (
	"cmp"
	"image"
	"strconv"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/pages/chatpanel"
	"ryoku/oni/app/internal/app/pages/projects/workview"
	"ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/protocol"
)

// header is a chat's two rows: where it came from and its title over its
// state; then where it runs, as chips: the harness and folder it is bound to,
// locked, the checkout it works in, which opens a menu, and at the far end
// what it changed, which opens the panel there.
type header struct {
	lineage  kit.Click
	title    kit.Click
	more     kit.IconPlaque
	close    kit.IconPlaque
	menu     kit.Menu
	harness  chip
	folder   chip
	checkout chip
	changes  chip
	locks    [2]kit.Tooltip
}

type chip struct {
	click kit.Click
	hover look.Hover
	// how wide its words may stand, in pixels; zero is the usual 200 dp
	limit int
}

const chipHeight unit.Dp = 34

// layout draws the header and reports its height.
func (h *header) layout(gtx layout.Context, e *env.Env, p *Page, snapshot state.Snapshot, info protocol.SessionInfo) int {
	th := e.Theme
	size := gtx.Constraints.Max
	side := gtx.Dp(th.Sp.S5)
	y := gtx.Dp(th.Sp.S3)
	if h.lineage.Clicked(gtx) && info.Parent != "" {
		e.Navigate(protocol.TabAgent, info.Parent)
	}
	if h.title.Clicked(gtx) {
		p.rename.open(info)
	}
	if h.more.Clicked(gtx) {
		h.openMenu(e, p, info)
	}
	if h.close.Clicked(gtx) && info.Temporary {
		// leaving a temporary chat ends it
		e.Navigate(protocol.TabAgent, "")
	}
	// the chat it came from, a link to it at that point
	if line, icon := lineage(snapshot, info); line != "" {
		dims := look.Place(gtx, image.Rect(side, y, size.X/2+side, y+gtx.Dp(20)), func(gtx layout.Context) layout.Dimensions {
			return h.lineage.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				semantic.LabelOp(line).Add(gtx.Ops)
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(look.IconWidget(icon, 14, th.R.Gold)),
					layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						ink := th.R.Gold
						if h.lineage.Hovered() {
							ink = th.R.Fg
						}
						return kit.Label{Style: th.T.Caption, Color: ink, MaxLines: 1}.Layout(gtx, th.Theme, line)
					}),
				)
			})
		})
		y += dims.Size.Y + gtx.Dp(2)
	}
	// title, then the state tag and the menu at the far end
	titleRow := gtx.Dp(32)
	look.Place(gtx, image.Rect(side, y, size.X-gtx.Dp(th.Sp.S3), y+titleRow), func(gtx layout.Context) layout.Dimensions {
		word, tone := stateTag(snapshot, info)
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return h.title.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					semantic.LabelOp(i18n.Tf("%s, rename", chatTitle(info))).Add(gtx.Ops)
					return kit.Label{Style: th.T.Title, Color: th.R.Fg, MaxLines: 1}.Layout(gtx, th.Theme, chatTitle(info))
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !info.Temporary {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: th.Sp.S3}.Layout(gtx, env.TemporaryMarkWidget(th.Theme))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if word == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: th.Sp.S3, Right: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return stateBadge(gtx, th, word, tone)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !info.Temporary {
					return layout.Dimensions{}
				}
				h.close.Kind, h.close.Small, h.close.Icon, h.close.Description = kit.PlaqueQuiet, true, look.Icon.Close, i18n.T("Close this conversation")
				return h.close.Layout(gtx, th.Theme)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				h.more.Kind, h.more.Small, h.more.Icon, h.more.Description = kit.PlaqueQuiet, true, look.Icon.More, i18n.T("More for this chat")
				return h.more.Layout(gtx, th.Theme)
			}),
		)
	})
	y += titleRow + gtx.Dp(th.Sp.S2)

	// where it runs
	located := p.where.of(e, folderOf(info))
	row := image.Rect(side-gtx.Dp(th.Sp.S1), y, size.X-gtx.Dp(th.Sp.S4), y+gtx.Dp(chipHeight))
	// the changes button keeps its room, and the chips share what is left in words the widest cut short first
	words := []string{harnessName(e, info), placeWord(info)}
	if located.ok {
		branch := located.result.Worktree.Branch
		if branch == "" {
			branch = i18n.T("detached")
		}
		words = append(words, branch)
	}
	fit := make([]int, len(words))
	for index, word := range words {
		fit[index] = min(gtx.Dp(200), labelWidth(gtx, th, word))
	}
	room := row.Dx() - gtx.Dp(104) - len(words)*gtx.Dp(62) - len(words)*gtx.Dp(th.Sp.S2)
	if located.ok {
		room -= gtx.Dp(44)
	}
	fit = shareWidths(room, fit)
	h.harness.limit, h.folder.limit = fit[0], fit[1]
	if located.ok {
		h.checkout.limit = fit[2]
	}
	look.Place(gtx, row, func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return h.locks[0].Layout(gtx, th.Theme, i18n.T("Start a new chat to change"), func(gtx layout.Context) layout.Dimensions {
					return h.harness.layout(gtx, th, look.Icon.Terminal, harnessName(e, info), "", true, false)
				})
			}),
			layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return h.locks[1].Layout(gtx, th.Theme, i18n.T("Start a new chat to change"), func(gtx layout.Context) layout.Dimensions {
					return h.folder.layout(gtx, th, look.Icon.Folder, placeWord(info), "", true, false)
				})
			}),
		}
		if located.ok {
			children = append(children,
				layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return h.layoutCheckout(gtx, e, p, info, located) }),
			)
		}
		children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 1)}
		}))
		if located.ok {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return h.layoutChanges(gtx, e, p, located) }))
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	})
	return y + gtx.Dp(chipHeight) + gtx.Dp(th.Sp.S3)
}

// lineage is the line over a chat's title that says where it came from.
func lineage(snapshot state.Snapshot, info protocol.SessionInfo) (string, *widget.Icon) {
	parent, ok := snapshot.Sessions[info.Parent]
	if !ok || info.Parent == "" {
		return "", nil
	}
	switch info.Rel {
	case protocol.RelFork:
		if info.ForkTurn > 0 {
			return i18n.Tf("Fork of «%s»  ·  turn %d", chatTitle(parent), info.ForkTurn), look.Icon.Fork
		}
		return i18n.Tf("Fork of «%s»", chatTitle(parent)), look.Icon.Fork
	case protocol.RelChild:
		if info.ForkTurn > 0 {
			return i18n.Tf("Started by «%s»  ·  turn %d", chatTitle(parent), info.ForkTurn), iconChild
		}
		return i18n.Tf("Started by «%s»", chatTitle(parent)), iconChild
	}
	return "", nil
}

// stateBadge is the state tag: the same words the list and the Inbox use, on the state's field.
func stateBadge(gtx layout.Context, th *look.Theme, word string, tone palette.Tone) layout.Dimensions {
	icon := iconWorking
	if tone == palette.Attention {
		icon = look.Icon.Warning
	} else if tone == palette.Failed {
		icon = look.Icon.Error
	}
	ink := th.R.Stone(tone)
	record := op.Record(gtx.Ops)
	dims := layout.Inset{Top: 4, Bottom: 4, Left: th.Sp.S2, Right: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(look.IconWidget(icon, 14, ink)),
			layout.Rigid(layout.Spacer{Width: th.Sp.S1}.Layout),
			layout.Rigid(kit.RawText(th.Theme, th.T.Caption, th.R.Fg, word)),
		)
	})
	call := record.Stop()
	kit.Fill(gtx, th.Theme, image.Rectangle{Max: dims.Size}, gtx.Dp(th.Cut.Small), palette.WithAlpha(th.R.MineralField(tone), .9))
	call.Add(gtx.Ops)
	return dims
}

// layout draws a chip: glyph, words, a quiet detail, then a lock or a chevron.
func (c *chip) layout(gtx layout.Context, th *look.Theme, icon *widget.Icon, words, detail string, locked, active bool) layout.Dimensions {
	height := gtx.Dp(chipHeight)
	record := op.Record(gtx.Ops)
	row := gtx
	row.Constraints.Min = image.Pt(0, height)
	row.Constraints.Max.Y = height
	dims := layout.Inset{Left: th.Sp.S3, Right: th.Sp.S2}.Layout(row, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = height
		children := []layout.FlexChild{
			layout.Rigid(look.IconWidget(icon, 16, th.R.Fg2)),
			layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, cmp.Or(c.limit, gtx.Dp(200)))
				gtx.Constraints.Min.Y = 0
				return kit.Label{Style: th.T.Label, Color: th.R.Fg, MaxLines: 1}.Layout(gtx, th.Theme, words)
			}),
		}
		if detail != "" {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: th.Sp.S2}.Layout(gtx, kit.RawText(th.Theme, th.T.Caption, th.R.Fg3, detail))
			}))
		}
		glyph := look.Icon.ExpandMore
		if locked {
			glyph = look.Icon.Lock
		}
		children = append(children, layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout), layout.Rigid(look.IconWidget(glyph, 14, th.R.Fg3)))
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	})
	call := record.Stop()
	bounds := image.Rect(0, 0, dims.Size.X, height)
	cut := gtx.Dp(th.Cut.Small)
	if locked {
		kit.SlabOutline(gtx, th.Theme, bounds, cut)
		call.Add(gtx.Ops)
		return layout.Dimensions{Size: bounds.Max}
	}
	_, hover := c.hover.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions {
		return c.click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			semantic.LabelOp(words + " " + detail).Add(gtx.Ops)
			return layout.Dimensions{Size: bounds.Max}
		})
	})
	kit.Fill(gtx, th.Theme, bounds, cut, th.R.Stone3)
	if active {
		kit.Stroke(gtx, th.Theme, bounds, cut, max(1, gtx.Dp(1)), th.R.Gold)
	} else {
		kit.SlabOutline(gtx, th.Theme, bounds, cut)
	}
	look.RowWash(gtx, th, bounds, hover, 0, false)
	call.Add(gtx.Ops)
	return layout.Dimensions{Size: bounds.Max}
}

// the checkout chip: the branch, how many files changed, how far ahead, and the menu of where the chat works
func (h *header) layoutCheckout(gtx layout.Context, e *env.Env, p *Page, info protocol.SessionInfo, located placeOf) layout.Dimensions {
	th := e.Theme
	checkout := located.result.Worktree
	branch := checkout.Branch
	if branch == "" {
		branch = i18n.T("detached")
	}
	detail := ""
	if status := checkout.Status; status != nil {
		if status.Changed > 0 {
			detail = strconv.Itoa(status.Changed)
		}
		if status.Ahead > 0 {
			detail = look.Clauses(detail, "↑"+strconv.Itoa(status.Ahead))
		}
	}
	dims := h.checkout.layout(gtx, th, look.Icon.Branch, branch, detail, false, p.branch.IsOpen(e))
	if h.checkout.click.Clicked(gtx) {
		p.openBranchMenu(e, info, located, e.Overlays.AnchorOf(&h.checkout.click.Clickable, dims.Size))
	}
	return dims
}

// the changes button: what changed where the chat works, which opens the panel on it
func (h *header) layoutChanges(gtx layout.Context, e *env.Env, p *Page, located placeOf) layout.Dimensions {
	th := e.Theme
	added, removed := 0, 0
	if status := located.result.Worktree.Status; status != nil {
		added, removed = status.Added, status.Removed
	}
	if _, a, r, ok := p.panel.Summary(); ok {
		added, removed = a, r
	}
	open := e.PanelOpen && p.panel.Tab() == chatpanel.TabChanges
	height := gtx.Dp(chipHeight)
	record := op.Record(gtx.Ops)
	dims := layout.Inset{Left: th.Sp.S3, Right: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = height
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(look.IconWidget(iconChanges, 16, th.R.Fg2)),
			layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
			layout.Rigid(look.DiffCount(th, added, removed, false)),
		)
	})
	call := record.Stop()
	bounds := image.Rect(0, 0, dims.Size.X, height)
	cut := gtx.Dp(th.Cut.Small)
	_, hover := h.changes.hover.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions {
		return h.changes.click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			semantic.LabelOp(i18n.Tf("Changes, %d added and %d removed lines", added, removed)).Add(gtx.Ops)
			return layout.Dimensions{Size: bounds.Max}
		})
	})
	if open {
		kit.Fill(gtx, th.Theme, bounds, cut, th.R.Container)
		kit.Stroke(gtx, th.Theme, bounds, cut, max(1, gtx.Dp(1)), th.R.Gold)
	} else {
		kit.SlabOutline(gtx, th.Theme, bounds, cut)
	}
	look.RowWash(gtx, th, bounds, hover, 0, false)
	call.Add(gtx.Ops)
	if h.changes.click.Clicked(gtx) {
		switch {
		case open:
			e.TogglePanel()
		case e.PanelOpen:
			p.panel.SetTab(chatpanel.TabChanges)
		default:
			p.panel.SetTab(chatpanel.TabChanges)
			e.TogglePanel()
		}
	}
	return layout.Dimensions{Size: bounds.Max}
}

func (h *header) openMenu(e *env.Env, p *Page, info protocol.SessionInfo) {
	if info.Temporary {
		h.openTemporaryMenu(e, p, info)
		return
	}
	items := append([]kit.MenuItem(nil), menuItems...)
	items[menuFork].Disabled = info.Turns == 0 || info.Temporary
	items[menuLink].Disabled = true
	items[menuStop].Disabled = !busy(info)
	tag := &h.menu
	e.Overlays.Open(tag, e.Overlays.AnchorOf(&h.more.Clickable, image.Pt(32, 32)), look.Placement{Align: look.End}, func(gtx layout.Context) layout.Dimensions {
		dims := h.menu.Layout(gtx, e.Theme.Theme, items)
		if item, ok := h.menu.Clicked(gtx); ok {
			e.Overlays.Close(tag)
			p.act(e, info, item)
		}
		return dims
	})
}

// a temporary chat can be kept or stopped, and is closed with its own control; it has no title to rename, no fork to make and no row to delete
func (h *header) openTemporaryMenu(e *env.Env, p *Page, info protocol.SessionInfo) {
	items := []kit.MenuItem{
		{Icon: look.Icon.Check, Label: i18n.T("Keep this conversation")},
		{Icon: look.Icon.Stop, Label: i18n.T("Stop"), Disabled: !busy(info)},
	}
	tag := &h.menu
	e.Overlays.Open(tag, e.Overlays.AnchorOf(&h.more.Clickable, image.Pt(32, 32)), look.Placement{Align: look.End}, func(gtx layout.Context) layout.Dimensions {
		dims := h.menu.Layout(gtx, e.Theme.Theme, items)
		if item, ok := h.menu.Clicked(gtx); ok {
			e.Overlays.Close(tag)
			switch item {
			case 0:
				p.keep.open(info)
			case 1:
				e.Call(protocol.MSessionCancel, protocol.SessionRef{ID: info.ID}, new(protocol.Empty), e.Report)
			}
		}
		return dims
	})
}

// openBranchMenu shows where the chat works: its checkout, the project's
// other checkouts and the branches. Moving to another checkout goes on as a
// fork there, since a chat's harness stays in the folder it began in.
func (p *Page) openBranchMenu(e *env.Env, info protocol.SessionInfo, located placeOf, anchor image.Rectangle) {
	menu := &p.branch
	menu.Project = located.result.Project.Name
	menu.Checkouts, menu.Names = located.result.Worktrees, located.result.Worktrees
	menu.Busy = ""
	if busy(info) {
		menu.Busy = chatTitle(info)
	}
	folder := folderOf(info)
	menu.OnGo = func(path string) { p.moveTo(e, info, path) }
	menu.OnMove = func(path string) { p.moveTo(e, info, path) }
	menu.OnOpenChat = func(id string) { e.Navigate(protocol.TabAgent, id) }
	menu.OnSwitched = func() {
		p.where.refresh(folder)
		p.panel.Shown()
	}
	menu.Open(e, anchor, located.result.Worktree)
}

// moveTo goes on with the chat in another checkout, as a fork that works there.
func (p *Page) moveTo(e *env.Env, info protocol.SessionInfo, path string) {
	if path == "" || path == folderOf(info) {
		p.branch.Close(e)
		return
	}
	if busy(info) {
		e.Notify(i18n.Tf("«%s» is working, so it stays where it is until its turn ends.", chatTitle(info)))
		return
	}
	p.branch.Close(e)
	var forked protocol.SessionInfo
	e.Call(protocol.MSessionFork, protocol.ForkParams{ID: info.ID, Cwd: path}, &forked, func(err error) {
		if err != nil {
			e.Notify(err.Error())
			return
		}
		e.Attach(forked.ID, func(error) {})
		e.Navigate(protocol.TabAgent, forked.ID)
		e.Notify(i18n.Tf("Goes on in %s as a fork; «%s» stays where it was.", placeWord(forked), chatTitle(info)))
	})
}

// checkouts remembers which checkout holds each chat's folder, read once and
// again only after a switch.
type checkouts struct {
	by map[string]*placeOf
}

type placeOf struct {
	result  workview.Located
	ok      bool
	loading bool
}

func (c *checkouts) of(e *env.Env, folder string) placeOf {
	if folder == "" {
		return placeOf{}
	}
	if c.by == nil {
		c.by = make(map[string]*placeOf)
	}
	found := c.by[folder]
	if found == nil {
		found = &placeOf{loading: true}
		c.by[folder] = found
		workview.Locate(e, folder, func(result workview.Located, err error) {
			found.loading = false
			found.result, found.ok = result, err == nil && result.Worktree.Path != ""
		})
	}
	return *found
}

func (c *checkouts) refresh(folder string) { delete(c.by, folder) }

// labelWidth is how wide words stand in a chip's label, uncut.
func labelWidth(gtx layout.Context, th *look.Theme, words string) int {
	measure := gtx.Disabled()
	measure.Constraints = layout.Constraints{Max: image.Pt(1<<20, gtx.Dp(chipHeight))}
	record := op.Record(gtx.Ops)
	dims := kit.Label{Style: th.T.Label, Color: th.R.Fg, MaxLines: 1}.Layout(measure, th.Theme, words)
	record.Stop()
	return dims.Size.X
}

// shareWidths cuts the widest of want first until all fit in room, never
// below a few letters.
func shareWidths(room int, want []int) []int {
	widths := append([]int(nil), want...)
	floor := 40
	for {
		total, widest := 0, 0
		for _, width := range widths {
			total += width
			widest = max(widest, width)
		}
		if total <= room || widest <= floor {
			return widths
		}
		below, count := floor, 0
		for _, width := range widths {
			if width == widest {
				count++
			} else {
				below = max(below, width)
			}
		}
		step := min(widest-below, (total-room+count-1)/count)
		if step <= 0 {
			return widths
		}
		for index, width := range widths {
			if width == widest {
				widths[index] -= step
			}
		}
	}
}

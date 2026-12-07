package projects

import (
	"fmt"
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/pages/projects/workview"
	appstate "ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/paths"
	"ryoku/oni/app/internal/protocol"
)

const (
	cardFolded = 84
	cardPad    = 14
	cardTile   = 32
	cardGap    = 8
	cardWidth  = 880
)

// checkoutsView is one card per checkout of the project: where it is, its
// branch, how its files stand against its upstream, the chats working in it
// and what to do there. A card unfolds on a spring to say more.
type checkoutsView struct {
	list  look.Scroller
	cards map[string]*cardState
	// merged says, by folder, whether a clean, chat-free worktree's commits
	// are all in the base branch, which makes it safe to remove
	merged map[string]bool
	asked  map[string]bool
}

type cardState struct {
	head    kit.Click
	hover   anim.Tween
	open    bool
	grow    anim.Spring
	full    int
	chat    kit.Plaque
	changes kit.Plaque
	remove  kit.Plaque
	more    kit.IconPlaque
	menu    kit.Menu
	branch  kit.Plaque
	newChat kit.Plaque
	folder  kit.Plaque
	chats   map[string]*kit.Click
}

// forget lets the next frame ask again what it asked once.
func (v *checkoutsView) forget() {
	v.merged, v.asked = nil, nil
}

func (v *checkoutsView) card(path string) *cardState {
	if v.cards == nil {
		v.cards = make(map[string]*cardState)
	}
	card := v.cards[path]
	if card == nil {
		card = &cardState{chats: make(map[string]*kit.Click)}
		v.cards[path] = card
	}
	return card
}

// candidate says whether a worktree could be safe to remove, before its
// branch is compared with the base.
func candidate(worktree protocol.WorktreeInfo, base string) bool {
	return !worktree.Main && !worktree.Locked && !worktree.Missing && len(worktree.Sessions) == 0 &&
		worktree.Status != nil && workview.ChangedCount(worktree.Status) == 0 &&
		base != "" && !worktree.Detached && worktree.Branch != base
}

// probe asks once whether a candidate's commits are all in base.
func (v *checkoutsView) probe(e *env.Env, worktree protocol.WorktreeInfo, base string) {
	if v.asked == nil {
		v.asked, v.merged = make(map[string]bool), make(map[string]bool)
	}
	if v.asked[worktree.Path] {
		return
	}
	v.asked[worktree.Path] = true
	merged := v.merged
	var result protocol.GitStatusResult
	e.Call(protocol.MGitStatus, protocol.GitStatusParams{Path: worktree.Path, Base: base}, &result, func(err error) {
		if err == nil {
			merged[worktree.Path] = result.Status.AheadBase == 0
		}
	})
}

func (v *checkoutsView) safe(worktree protocol.WorktreeInfo, base string) bool {
	return candidate(worktree, base) && v.merged[worktree.Path]
}

type cardItem struct {
	worktree protocol.WorktreeInfo
	pending  *pendingWorktree
}

func (v *checkoutsView) layout(gtx layout.Context, e *env.Env, p *pageState) layout.Dimensions {
	th := e.Theme
	worktrees := p.worktrees(e)
	base := p.baseBranch(e)
	items := make([]cardItem, 0, len(worktrees)+len(p.pending))
	safe := 0
	for _, worktree := range worktrees {
		if candidate(worktree, base) {
			v.probe(e, worktree, base)
		}
		if v.safe(worktree, base) {
			safe++
		}
		items = append(items, cardItem{worktree: worktree})
	}
	for index := range p.pending {
		if pending := &p.pending[index]; pending.project == p.project {
			items = append(items, cardItem{pending: pending})
		}
	}
	if len(items) == 0 {
		if _, read := e.Snapshot().Worktrees[p.project]; !read {
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}
		return kit.Empty{Icon: workview.IconWorktree, Title: i18n.T("No checkouts"), Body: i18n.T("Git lists no checkout of this repository.")}.Layout(gtx, th.Theme)
	}
	count := len(items) + 1
	v.list.Gap = gtx.Dp(cardGap)
	return layout.Inset{Top: th.Sp.S3, Left: th.Sp.S3, Right: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return v.list.Layout(gtx, th, count, func(gtx layout.Context, index int) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(cardWidth))
			if index == len(items) {
				return v.layoutFoot(gtx, th, safe, base)
			}
			item := items[index]
			if item.pending != nil {
				return v.layoutPending(gtx, e, *item.pending)
			}
			return v.layoutCard(gtx, e, p, item.worktree, base)
		})
	})
}

func (v *checkoutsView) layoutFoot(gtx layout.Context, th *look.Theme, safe int, base string) layout.Dimensions {
	var text string
	switch {
	case safe == 1:
		text = i18n.Tf("One checkout is safe to remove: it is merged into %s and has no changes and no chat.", base)
	case safe > 1:
		text = i18n.Tf("%d checkouts are safe to remove: they are merged into %s and have no changes and no chat.", safe, base)
	default:
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, gtx.Dp(th.Sp.S4))}
	}
	return layout.Inset{Top: th.Sp.S1, Left: 2, Bottom: th.Sp.S4}.Layout(gtx, kit.Text(th.Theme, th.T.Caption, th.R.Fg3, text))
}

// the card's frame: a plane with its hairline, lit while the pointer is on it
func drawCard(gtx layout.Context, th *look.Theme, bounds image.Rectangle, hover float32, accent bool) {
	planes := th.Planes()
	cut := gtx.Dp(th.Cut.Mid)
	kit.Fill(gtx, th.Theme, bounds, cut, planes.Card)
	if hover > 0 {
		kit.Fill(gtx, th.Theme, bounds, cut, palette.WithAlpha(th.R.Hover(), hover))
	}
	stroke := planes.CardStroke
	if stroke.A == 0 {
		stroke = palette.WithAlpha(th.R.Vein, .6)
	}
	if accent {
		stroke = palette.WithAlpha(th.R.Lapis, .7)
	}
	kit.Stroke(gtx, th.Theme, bounds, cut, max(1, gtx.Dp(1)), stroke)
}

// the line of what a checkout is: its name, its branch and a tag; a long
// branch gives way before the name and the tag do
func titleLine(gtx layout.Context, th *look.Theme, name, branch string, tag layout.Widget) layout.Dimensions {
	width := gtx.Constraints.Max.X
	nameCall, nameDims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
		return kit.Label{Style: th.T.Row, Color: th.R.Fg, MaxLines: 1}.Layout(gtx, th.Theme, name)
	})
	var tagCall op.CallOp
	tagDims := layout.Dimensions{}
	if tag != nil {
		tagCall, tagDims = measure(gtx, tag)
	}
	height := max(nameDims.Size.Y, tagDims.Size.Y)
	place(gtx, image.Pt(0, (height-nameDims.Size.Y)/2), nameCall)
	x := nameDims.Size.X + gtx.Dp(10)
	glyph := gtx.Dp(14)
	branchRoom := width - x - glyph - gtx.Dp(4)
	if tag != nil {
		branchRoom -= tagDims.Size.X + gtx.Dp(10)
	}
	if branchRoom > gtx.Dp(24) {
		look.PlaceIcon(gtx, look.Icon.Branch, image.Pt(x, (height-glyph)/2), 14, th.R.Fg3)
		x += glyph + gtx.Dp(4)
		branchGtx := gtx
		branchGtx.Constraints = layout.Constraints{Max: image.Pt(branchRoom, height)}
		call, dims := measure(branchGtx, func(gtx layout.Context) layout.Dimensions {
			return kit.Label{Style: th.T.MonoSm, Color: th.R.Fg2, MaxLines: 1}.Layout(gtx, th.Theme, branch)
		})
		place(gtx, image.Pt(x, (height-dims.Size.Y)/2), call)
		x += dims.Size.X
	}
	if tag != nil {
		x += gtx.Dp(10)
		place(gtx, image.Pt(x, (height-tagDims.Size.Y)/2), tagCall)
		x += tagDims.Size.X
	}
	return layout.Dimensions{Size: image.Pt(min(x, width), height)}
}

func tag(th *look.Theme, tone palette.Tone, icon *widget.Icon, word string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions { return look.Tag(gtx, th, tone, icon, word) }
}

// a checkout's tag: what sets it apart, in a word
func (v *checkoutsView) tagOf(th *look.Theme, worktree protocol.WorktreeInfo, base string) layout.Widget {
	switch {
	case worktree.Missing:
		return tag(th, palette.Failed, look.Icon.Warning, i18n.T("Folder missing"))
	case worktree.Main:
		return tag(th, palette.Becoming, nil, i18n.T("Main checkout"))
	case worktree.Locked:
		return tag(th, palette.Paused, look.Icon.Lock, i18n.T("Locked"))
	case v.safe(worktree, base):
		return tag(th, palette.Alive, look.Icon.Check, i18n.T("Safe to remove"))
	}
	return nil
}

// how a checkout stands, in one line: its changes, how far from its
// upstream, the chats working in it
func statusLine(gtx layout.Context, th *look.Theme, snapshot appstate.Snapshot, worktree protocol.WorktreeInfo, safe bool, base string) layout.Dimensions {
	status := worktree.Status
	children := make([]layout.FlexChild, 0, 12)
	gap := func() { children = append(children, layout.Rigid(layout.Spacer{Width: 12}.Layout)) }
	word := func(ink colorOf, text string) {
		children = append(children, layout.Rigid(kit.RawText(th.Theme, th.T.Caption, ink(th), text)))
	}
	if worktree.Missing {
		word(fg2, i18n.T("Its folder is gone; Git keeps a record of it."))
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
	}
	if status != nil {
		if n := workview.ChangedCount(status); n > 0 {
			word(fg2, i18n.Tf("%d changed", n))
			if status.Added+status.Removed > 0 {
				children = append(children, layout.Rigid(layout.Spacer{Width: 8}.Layout), layout.Rigid(look.DiffCount(th, status.Added, status.Removed, false)))
			}
		} else {
			word(fg2, i18n.T("clean"))
		}
		if status.Conflicted > 0 {
			gap()
			word(amber, i18n.Tf("%d in conflict", status.Conflicted))
		}
		if status.Operation != "" {
			gap()
			word(amber, i18n.Tf("%s halfway", status.Operation))
		}
		switch {
		case status.Operation != "":
			// a stopped merge says enough about where the branch stands
		case safe:
			gap()
			word(fg2, i18n.Tf("merged into %s", base))
		case status.Upstream == "":
			gap()
			word(fg3, i18n.T("no upstream"))
		case status.Ahead == 0 && status.Behind == 0:
			gap()
			word(fg2, i18n.T("up to date"))
		default:
			gap()
			children = append(children,
				layout.Rigid(look.IconWidget(workview.IconUp, 12, th.R.Fg2)),
				layout.Rigid(kit.RawText(th.Theme, th.T.Caption, th.R.Fg2, fmt.Sprint(status.Ahead))),
				layout.Rigid(layout.Spacer{Width: 4}.Layout),
				layout.Rigid(look.IconWidget(workview.IconDown, 12, th.R.Fg2)),
				layout.Rigid(kit.RawText(th.Theme, th.T.Caption, th.R.Fg2, fmt.Sprint(status.Behind))),
			)
		}
	}
	if n := len(worktree.Sessions); n > 0 {
		gap()
		working, waiting := 0, 0
		for _, id := range worktree.Sessions {
			switch snapshot.Sessions[id].State {
			case protocol.StateWorking:
				working++
			case protocol.StateWaiting:
				waiting++
			}
		}
		text := i18n.T("1 chat")
		if n != 1 {
			text = i18n.Tf("%d chats", n)
		}
		switch {
		case waiting > 0:
			text += ", " + i18n.Tf("%d need you", waiting)
		case working > 0:
			text += ", " + i18n.Tf("%d working", working)
		}
		if working > 0 {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return look.Working{Active: true, Size: 12}.Layout(gtx, th.Theme)
			}))
		} else {
			children = append(children, layout.Rigid(look.IconWidget(workview.IconChats, 13, th.R.Fg3)))
		}
		children = append(children, layout.Rigid(layout.Spacer{Width: 5}.Layout))
		ink := fg2
		if waiting > 0 {
			ink = amber
		}
		word(ink, text)
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
}

type colorOf func(th *look.Theme) color.NRGBA

func fg2(th *look.Theme) color.NRGBA   { return th.R.Fg2 }
func fg3(th *look.Theme) color.NRGBA   { return th.R.Fg3 }
func amber(th *look.Theme) color.NRGBA { return th.R.Amber }

func (v *checkoutsView) layoutCard(gtx layout.Context, e *env.Env, p *pageState, worktree protocol.WorktreeInfo, base string) layout.Dimensions {
	th := e.Theme
	snapshot := e.Snapshot()
	card := v.card(worktree.Path)
	safe := v.safe(worktree, base)
	width := gtx.Constraints.Max.X
	folded := gtx.Dp(cardFolded)
	pad := gtx.Dp(cardPad)

	if card.head.Clicked(gtx) {
		card.open = !card.open
	}
	card.grow.Omega = 20
	target := float32(0)
	if card.open {
		target = 1
	}
	card.grow.Set(target)
	grow := max(0, min(1, card.grow.Value(gtx)))

	// the unfolded part, recorded first so its height is known
	var body op.CallOp
	if grow > 0 {
		child := gtx
		child.Constraints = layout.Constraints{Max: image.Pt(width-2*pad, 1<<16)}
		if !card.open {
			child = child.Disabled()
		}
		call, dims := measure(child, func(gtx layout.Context) layout.Dimensions {
			return v.layoutDetail(gtx, e, p, worktree, card)
		})
		body, card.full = call, folded+dims.Size.Y+pad
	}
	height := folded + int(float32(max(0, card.full-folded))*grow+.5)
	size := image.Pt(width, height)
	bounds := image.Rectangle{Max: size}

	hover := look.Transition(gtx, &card.hover, card.head.Hovered() && gtx.Source.Enabled(), th.Motion.HoverIn, th.Motion.HoverOut)
	drawCard(gtx, th, bounds, hover*.6, false)
	area := clip.Rect(bounds).Push(gtx.Ops)
	defer area.Pop()
	look.Place(gtx, image.Rect(0, 0, width, folded), func(gtx layout.Context) layout.Dimensions {
		return card.head.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: gtx.Constraints.Max} })
	})

	icon := workview.IconWorktree
	if worktree.Main {
		icon = workview.IconHome
	}
	look.Place(gtx, image.Rect(pad, (folded-gtx.Dp(cardTile))/2, pad+gtx.Dp(cardTile), (folded+gtx.Dp(cardTile))/2), func(gtx layout.Context) layout.Dimensions {
		return look.LeadTile(gtx, th, icon, "", palette.Idle, cardTile)
	})

	// the three lines of the head; the actions stand beside the first two,
	// and the third, how the checkout stands, runs under them
	text := pad + gtx.Dp(cardTile) + gtx.Dp(12)
	actions := v.actions(gtx, e, p, worktree, card, safe)
	calls, sizes := make([]op.CallOp, len(actions)), make([]image.Point, len(actions))
	actionsWidth, actionsHeight := 0, 0
	for index, action := range actions {
		call, dims := measure(gtx, action)
		calls[index], sizes[index] = call, dims.Size
		actionsWidth += dims.Size.X + gtx.Dp(6)
		actionsHeight = max(actionsHeight, dims.Size.Y)
	}
	room := max(0, width-pad-actionsWidth-text-gtx.Dp(th.Sp.S2))
	full := max(0, width-pad-text)
	lines := [3]layout.Widget{
		func(gtx layout.Context) layout.Dimensions {
			return titleLine(gtx, th, worktree.Name, workview.BranchWords(worktree), v.tagOf(th, worktree, base))
		},
		func(gtx layout.Context) layout.Dimensions {
			chars := max(12, gtx.Constraints.Max.X/max(1, gtx.Dp(6)))
			return kit.Label{Style: th.T.Caption, Color: th.R.Fg3, MaxLines: 1}.Layout(gtx, th.Theme, look.ElidePath(paths.Short(worktree.Path), chars))
		},
		func(gtx layout.Context) layout.Dimensions {
			return statusLine(gtx, th, snapshot, worktree, safe, base)
		},
	}
	widths := [3]int{room, room, full}
	var lineCalls [3]op.CallOp
	var heights [3]int
	total := 0
	for index, line := range lines {
		lineGtx := gtx
		lineGtx.Constraints = layout.Constraints{Max: image.Pt(widths[index], folded)}
		call, dims := measure(lineGtx, line)
		lineCalls[index], heights[index] = call, dims.Size.Y
		total += dims.Size.Y
	}
	gap := gtx.Dp(3)
	y := (folded - total - 2*gap) / 2
	top := y
	for index, call := range lineCalls {
		area := clip.Rect(image.Rect(text, y, text+widths[index], y+heights[index])).Push(gtx.Ops)
		place(gtx, image.Pt(text, y), call)
		area.Pop()
		y += heights[index] + gap
	}
	middle := top + (heights[0]+gap+heights[1])/2
	right := width - pad
	for index := len(calls) - 1; index >= 0; index-- {
		right -= sizes[index].X
		place(gtx, image.Pt(right, middle-actionsHeight/2+(actionsHeight-sizes[index].Y)/2), calls[index])
		right -= gtx.Dp(6)
	}

	if grow > 0 {
		fade := paint.PushOpacity(gtx.Ops, grow)
		place(gtx, image.Pt(pad, folded), body)
		fade.Pop()
	}
	return layout.Dimensions{Size: size}
}

// the head's actions: Open chat (or Remove, for a worktree that is safe to
// go), Changes, and the overflow
func (v *checkoutsView) actions(gtx layout.Context, e *env.Env, p *pageState, worktree protocol.WorktreeInfo, card *cardState, safe bool) []layout.Widget {
	th := e.Theme
	card.chat.Kind, card.chat.Small, card.chat.Icon, card.chat.Label = kit.PlaqueLine, true, workview.IconChats, i18n.T("Open chat")
	card.changes.Kind, card.changes.Small, card.changes.Label = kit.PlaqueQuiet, true, i18n.T("Changes")
	card.remove.Kind, card.remove.Small, card.remove.Icon, card.remove.Label = kit.PlaqueDangerLine, true, look.Icon.Delete, i18n.T("Remove")
	card.more.Kind, card.more.Small, card.more.Icon, card.more.Description = kit.PlaqueQuiet, true, look.Icon.More, i18n.T("More for this checkout")
	if card.chat.Clicked(gtx) {
		p.openChat(e, worktree)
	}
	if card.changes.Clicked(gtx) {
		e.NavigateWork(p.project, TabChanges, worktree.Path)
	}
	if card.remove.Clicked(gtx) {
		p.remove.open(e, p, worktree)
	}
	if card.more.Clicked(gtx) {
		v.openMenu(gtx, e, p, worktree, card)
	}
	widgets := make([]layout.Widget, 0, 3)
	if worktree.Missing {
		widgets = append(widgets, func(gtx layout.Context) layout.Dimensions { return card.remove.Layout(gtx, th.Theme) })
	} else if safe {
		widgets = append(widgets, func(gtx layout.Context) layout.Dimensions { return card.remove.Layout(gtx, th.Theme) })
	} else {
		widgets = append(widgets,
			func(gtx layout.Context) layout.Dimensions { return card.chat.Layout(gtx, th.Theme) },
			func(gtx layout.Context) layout.Dimensions { return card.changes.Layout(gtx, th.Theme) },
		)
	}
	return append(widgets, func(gtx layout.Context) layout.Dimensions { return card.more.Layout(gtx, th.Theme) })
}

func (v *checkoutsView) openMenu(gtx layout.Context, e *env.Env, p *pageState, worktree protocol.WorktreeInfo, card *cardState) {
	items := []kit.MenuItem{
		{Icon: workview.IconChats, Label: i18n.T("New chat here")},
		{Icon: look.Icon.Branch, Label: i18n.T("Switch branch")},
		{Icon: look.Icon.Diff, Label: i18n.T("Changes")},
		{Icon: workview.IconHistory, Label: i18n.T("History")},
		{Icon: look.Icon.Terminal, Label: i18n.T("Open in terminal")},
		{Icon: look.Icon.Folder, Label: i18n.T("Open folder")},
	}
	if !worktree.Main {
		items = append(items, kit.MenuItem{Divider: true}, kit.MenuItem{Icon: look.Icon.Delete, Label: i18n.T("Remove"), Danger: true})
	}
	tag := &card.menu
	box := gtx.Dp(32)
	anchor := e.Overlays.AnchorOf(&card.more.Clickable, image.Pt(box, box))
	e.Overlays.Open(tag, anchor, look.Placement{Align: look.End}, func(gtx layout.Context) layout.Dimensions {
		dimensions := card.menu.Layout(gtx, e.Theme.Theme, items)
		if item, ok := card.menu.Clicked(gtx); ok {
			e.Overlays.Close(tag)
			switch item {
			case 0:
				p.newChat(e, worktree)
			case 1:
				p.changes.openMenu(e, p, worktree, anchor)
			case 2:
				e.NavigateWork(p.project, TabChanges, worktree.Path)
			case 3:
				e.NavigateWork(p.project, TabHistory, worktree.Path)
			case 4:
				e.OpenTerminal(worktree.Path)
			case 5:
				e.OpenFolder(worktree.Path)
			case 7:
				p.remove.open(e, p, worktree)
			}
		}
		return dimensions
	})
}

// the unfolded card: where it follows, the chats in it, and more to do there
func (v *checkoutsView) layoutDetail(gtx layout.Context, e *env.Env, p *pageState, worktree protocol.WorktreeInfo, card *cardState) layout.Dimensions {
	th := e.Theme
	snapshot := e.Snapshot()
	rows := []look.FactRow{{Label: i18n.T("Folder"), Value: worktree.Path, Mono: true}}
	if status := worktree.Status; status != nil && status.Upstream != "" {
		rows = append(rows, look.FactRow{Label: i18n.T("Upstream"), Value: status.Upstream, Mono: true})
	}
	if worktree.Head != "" {
		head := worktree.Head
		if len(head) > 12 {
			head = head[:12]
		}
		rows = append(rows, look.FactRow{Label: i18n.T("Commit"), Value: head, Mono: true})
	}
	if worktree.Locked && worktree.LockReason != "" {
		rows = append(rows, look.FactRow{Label: i18n.T("Locked"), Value: worktree.LockReason})
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return look.Rule(gtx, th) }),
		layout.Rigid(layout.Spacer{Height: th.Sp.S3}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return look.Facts(gtx, th, rows) }),
	}
	if len(worktree.Sessions) > 0 {
		children = append(children,
			layout.Rigid(layout.Spacer{Height: th.Sp.S3}.Layout),
			layout.Rigid(kit.Text(th.Theme, th.T.Caption, th.R.Fg3, i18n.T("Chats working here"))),
			layout.Rigid(layout.Spacer{Height: th.Sp.S1}.Layout),
		)
		for _, id := range worktree.Sessions {
			info, ok := snapshot.Sessions[id]
			if !ok {
				continue
			}
			click := card.chats[id]
			if click == nil {
				click = new(kit.Click)
				card.chats[id] = click
			}
			if click.Clicked(gtx) {
				e.Navigate(protocol.TabAgent, id)
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return chatRow(gtx, th, click, info)
			}))
		}
	}
	card.newChat.Kind, card.newChat.Small, card.newChat.Icon, card.newChat.Label = kit.PlaqueTonal, true, look.Icon.Add, i18n.T("New chat here")
	card.branch.Kind, card.branch.Small, card.branch.Icon, card.branch.Label = kit.PlaqueTonal, true, look.Icon.Branch, i18n.T("Switch branch")
	card.folder.Kind, card.folder.Small, card.folder.Icon, card.folder.Label = kit.PlaqueQuiet, true, look.Icon.Terminal, i18n.T("Open in terminal")
	if card.newChat.Clicked(gtx) {
		p.newChat(e, worktree)
	}
	if card.branch.Clicked(gtx) {
		p.changes.openMenu(e, p, worktree, e.Overlays.AnchorOf(&card.branch.Clickable, image.Pt(gtx.Dp(140), gtx.Dp(28))))
	}
	if card.folder.Clicked(gtx) {
		e.OpenTerminal(worktree.Path)
	}
	plaques := []*kit.Plaque{&card.newChat, &card.branch, &card.folder}
	children = append(children,
		layout.Rigid(layout.Spacer{Height: th.Sp.S3}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return look.Flow{Gap: 8, LineGap: 8}.Layout(gtx, len(plaques), func(gtx layout.Context, index int) layout.Dimensions {
				return plaques[index].Layout(gtx, th.Theme)
			})
		}),
	)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func chatRow(gtx layout.Context, th *look.Theme, click *kit.Click, info protocol.SessionInfo) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(30))
	click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		if click.Hovered() {
			look.RowWash(gtx, th, image.Rectangle{Max: size}, 1, 0, false)
		}
		return layout.Dimensions{Size: size}
	})
	word, tone := stateWord(info)
	call, dims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
		if word == "" {
			return layout.Dimensions{}
		}
		return look.Tag(gtx, th, tone, nil, word)
	})
	place(gtx, image.Pt(size.X-dims.Size.X-gtx.Dp(6), (size.Y-dims.Size.Y)/2), call)
	look.MiddleLeft(gtx, gtx.Dp(6), size.Y, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = max(0, size.X-dims.Size.X-gtx.Dp(20))
		return kit.Label{Style: th.T.Label, Color: th.R.Fg, MaxLines: 1}.Layout(gtx, th.Theme, workview.ChatTitle(info))
	})
	return layout.Dimensions{Size: size}
}

func stateWord(info protocol.SessionInfo) (string, palette.Tone) {
	switch info.State {
	case protocol.StateWorking:
		return i18n.T("Working"), palette.Becoming
	case protocol.StateWaiting:
		return i18n.T("Needs you"), palette.Attention
	case protocol.StateFailed:
		return i18n.T("Failed"), palette.Failed
	case protocol.StateStopped:
		return i18n.T("Stopped"), palette.Idle
	}
	return "", palette.Idle
}

// a worktree being made: its card stands at once, with a blade running
// along its foot until Git is done
func (v *checkoutsView) layoutPending(gtx layout.Context, e *env.Env, pending pendingWorktree) layout.Dimensions {
	th := e.Theme
	width := gtx.Constraints.Max.X
	folded := gtx.Dp(cardFolded)
	pad := gtx.Dp(cardPad)
	size := image.Pt(width, folded)
	drawCard(gtx, th, image.Rectangle{Max: size}, 0, true)
	look.Place(gtx, image.Rect(pad, (folded-gtx.Dp(cardTile))/2, pad+gtx.Dp(cardTile), (folded+gtx.Dp(cardTile))/2), func(gtx layout.Context) layout.Dimensions {
		return look.LeadTile(gtx, th, workview.IconWorktree, "", palette.Idle, cardTile)
	})
	text := pad + gtx.Dp(cardTile) + gtx.Dp(12)
	room := width - text - pad
	lines := []layout.Widget{
		func(gtx layout.Context) layout.Dimensions {
			return titleLine(gtx, th, pending.name, pending.branch, tag(th, palette.Becoming, workview.IconCreating, i18n.T("Creating")))
		},
		func(gtx layout.Context) layout.Dimensions {
			return kit.Label{Style: th.T.Caption, Color: th.R.Fg3, MaxLines: 1}.Layout(gtx, th.Theme, paths.Short(pending.folder))
		},
		kit.Text(th.Theme, th.T.Caption, th.R.Fg2, i18n.T("Git is making the worktree.")),
	}
	y := gtx.Dp(12)
	for _, line := range lines {
		lineGtx := gtx
		lineGtx.Constraints = layout.Constraints{Max: image.Pt(room, folded)}
		call, dims := measure(lineGtx, line)
		place(gtx, image.Pt(text, y), call)
		y += dims.Size.Y + gtx.Dp(3)
	}
	look.Place(gtx, image.Rect(text, folded-gtx.Dp(12), text+min(room, gtx.Dp(220)), folded-gtx.Dp(8)), func(gtx layout.Context) layout.Dimensions {
		return kit.BladeProgress{Fraction: -1, Active: true}.Layout(gtx, th.Theme)
	})
	return layout.Dimensions{Size: size}
}

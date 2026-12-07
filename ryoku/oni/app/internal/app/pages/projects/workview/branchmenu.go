package workview

import (
	"image"
	"image/color"
	"path/filepath"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/paths"
	"ryoku/oni/app/internal/protocol"
)

const (
	menuWidth  = 380
	menuRow    = 34
	menuListUp = 8 // rows shown before the list scrolls
)

// BranchMenu switches a checkout's branch. It grows from the control that
// opened it: a banner when a chat works in the checkout (switching waits
// for it, said in words), a find field, the local branches with where each
// is checked out, the remote ones, and New branch here. A refusal from Git
// stays in the banner in its own words. With Checkouts set it also shows
// where the caller works and every checkout of the project, for a chat to
// move to.
type BranchMenu struct {
	// Project names the project in the Checkouts heading.
	Project string
	// Checkouts, when set, adds the "Working in" block and the project's
	// checkouts above the branches; picking one calls OnMove.
	Checkouts []protocol.WorktreeInfo
	// Busy names a chat that keeps the checkout from switching; empty
	// finds one among the checkout's chats.
	Busy string
	// Names are the project's checkouts, so a branch checked out in one is
	// said by its name; Checkouts serve as names too.
	Names []protocol.WorktreeInfo
	// OnGo goes to the checkout a picked branch is checked out in.
	OnGo func(path string)
	// OnMove moves the caller to another checkout.
	OnMove func(path string)
	// OnOpenChat opens the chat that keeps the checkout busy.
	OnOpenChat func(id string)
	// OnSwitched follows a switch or a new branch, so the host reads again.
	OnSwitched func()

	checkout protocol.WorktreeInfo
	gen      int
	loading  bool
	branches []protocol.GitRef
	refusal  string
	working  bool

	find   kit.Search
	scroll look.Scroller
	// the block above the branches, when the window leaves it too little room
	headScroll look.Scroller
	rows       map[string]*kit.Click
	moves      map[string]*kit.Click
	openChat   kit.Plaque
	newBranch  kit.Plaque
	terminal   kit.IconPlaque
	name       kit.TextField
	create     kit.Plaque
	naming     bool
	focusName  bool
	grow       anim.Spring
	focused    bool
}

// Open shows the menu for checkout below anchor, a rectangle in window
// coordinates (look.Overlays.AnchorOf gives one for a pressed control).
func (m *BranchMenu) Open(e *env.Env, anchor image.Rectangle, checkout protocol.WorktreeInfo) {
	m.checkout, m.refusal, m.naming, m.working, m.focused = checkout, "", false, false, false
	m.find.SetText("")
	m.name.SetText("")
	m.grow.Snap(0)
	m.load(e)
	e.Overlays.Open(m, anchor, look.Placement{Width: menuWidth, Frame: true, Focus: m.keyboard}, func(gtx layout.Context) layout.Dimensions {
		return m.layout(gtx, e)
	})
}

// the keyboard belongs to the find field, and to the name of a new branch while that is being written
func (m *BranchMenu) keyboard() any {
	if m.naming {
		return &m.name.Editor
	}
	return &m.find.Editor
}

// IsOpen reports whether the menu is up.
func (m *BranchMenu) IsOpen(e *env.Env) bool { return e.Overlays.IsOpen(m) }

// Close puts the menu away.
func (m *BranchMenu) Close(e *env.Env) { e.Overlays.Close(m) }

func (m *BranchMenu) load(e *env.Env) {
	m.gen++
	gen := m.gen
	m.loading = true
	var result protocol.GitBranchesResult
	e.Call(protocol.MGitBranches, protocol.GitBranchesParams{Path: m.checkout.Path, Remote: true}, &result, func(err error) {
		if gen != m.gen {
			return
		}
		m.loading = false
		if err != nil {
			m.refusal = err.Error()
			return
		}
		m.branches = result.Branches
	})
}

// busy is the chat keeping the checkout from switching, if any.
func (m *BranchMenu) busy(e *env.Env) (id, title string) {
	if m.Busy != "" {
		return "", m.Busy
	}
	if info, ok := BusyChat(e.Snapshot(), m.checkout.Sessions); ok {
		return info.ID, ChatTitle(info)
	}
	return "", ""
}

func (m *BranchMenu) visible() []protocol.GitRef {
	query := strings.ToLower(strings.TrimSpace(m.find.Text()))
	local := make([]protocol.GitRef, 0, len(m.branches))
	remote := make([]protocol.GitRef, 0)
	for _, ref := range m.branches {
		if query != "" && !strings.Contains(strings.ToLower(ref.Name), query) {
			continue
		}
		if ref.Kind == protocol.RefRemote {
			// a remote branch that is already a local one is that local branch
			if hasLocal(m.branches, strings.SplitN(ref.Name, "/", 2)) {
				continue
			}
			remote = append(remote, ref)
			continue
		}
		local = append(local, ref)
	}
	// the branch here leads, then the others
	for index, ref := range local {
		if ref.Current && index > 0 {
			copy(local[1:index+1], local[:index])
			local[0] = ref
		}
	}
	return append(local, remote...)
}

func hasLocal(branches []protocol.GitRef, parts []string) bool {
	if len(parts) != 2 {
		return false
	}
	for _, ref := range branches {
		if ref.Kind == protocol.RefBranch && ref.Name == parts[1] {
			return true
		}
	}
	return false
}

func (m *BranchMenu) layout(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Theme
	if m.rows == nil {
		m.rows, m.moves = make(map[string]*kit.Click), make(map[string]*kit.Click)
	}
	if !m.focused {
		m.focused = true
		m.find.Focus(gtx)
	}
	width, room := gtx.Constraints.Max.X, gtx.Constraints.Max.Y
	// every part is laid out once, whole, so the menu knows what it needs and
	// the window decides what it gets
	part := func(w layout.Widget) (op.CallOp, image.Point) {
		gtx := gtx
		gtx.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, room)}
		record := op.Record(gtx.Ops)
		dims := w(gtx)
		return record.Stop(), dims.Size
	}
	var head []layout.Widget
	head = append(head, func(gtx layout.Context) layout.Dimensions {
		title := i18n.Tf("Switch branch in %s", m.checkout.Name)
		return layout.Inset{Left: th.Sp.S3, Right: th.Sp.S3, Top: th.Sp.S3, Bottom: th.Sp.S2}.Layout(gtx,
			kit.Text(th.Theme, th.T.Group, th.R.Fg3, strings.ToUpper(title)))
	})
	if m.Checkouts != nil {
		head = append(head,
			func(gtx layout.Context) layout.Dimensions { return m.layoutHere(gtx, e) },
			func(gtx layout.Context) layout.Dimensions { return m.layoutCheckouts(gtx, e) },
		)
	}
	headCalls, headSizes, headHeight := make([]op.CallOp, len(head)), make([]image.Point, len(head)), 0
	for index, w := range head {
		headCalls[index], headSizes[index] = part(w)
		headHeight += headSizes[index].Y
	}
	// the refusal of the moment stands outside the block that scrolls, so a short window never cuts it
	var bannerCall op.CallOp
	var bannerSize image.Point
	if banner := m.banner(e); banner != nil {
		bannerCall, bannerSize = part(banner)
	}
	findCall, findSize := part(func(gtx layout.Context) layout.Dimensions {
		m.find.Placeholder = i18n.T("Find a branch")
		return layout.Inset{Left: th.Sp.S2, Right: th.Sp.S2, Bottom: th.Sp.S1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return m.find.Layout(gtx, th.Theme)
		})
	})
	ruleCall, ruleSize := part(func(gtx layout.Context) layout.Dimensions { return look.Rule(gtx, th) })
	footCall, footSize := part(func(gtx layout.Context) layout.Dimensions { return m.layoutFoot(gtx, e) })

	// the branches take the room that is left, down to two rows; below that
	// the block above them scrolls instead, so the foot never leaves the window
	row := gtx.Dp(menuRow)
	refs := m.visible()
	want, least := row, row
	if len(refs) > 0 && !(m.loading && len(m.branches) == 0) {
		want, least = min(len(refs), menuListUp)*row, min(len(refs), 2)*row
	}
	left := room - bannerSize.Y - findSize.Y - ruleSize.Y - footSize.Y
	listHeight := min(want, max(least, left-headHeight))
	headRoom := min(headHeight, max(0, left-listHeight))

	y := 0
	if headRoom >= headHeight {
		for index, call := range headCalls {
			place(gtx, image.Pt(0, y), call)
			y += headSizes[index].Y
		}
	} else {
		view := gtx
		view.Constraints = layout.Exact(image.Pt(width, headRoom))
		area := clip.Rect(image.Rect(0, 0, width, headRoom)).Push(gtx.Ops)
		offset := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		m.headScroll.Layout(view, th, len(headCalls), func(gtx layout.Context, index int) layout.Dimensions {
			headCalls[index].Add(gtx.Ops)
			return layout.Dimensions{Size: headSizes[index]}
		})
		offset.Pop()
		area.Pop()
		y += headRoom
	}
	if bannerSize.Y > 0 {
		place(gtx, image.Pt(0, y), bannerCall)
		y += bannerSize.Y
	}
	place(gtx, image.Pt(0, y), findCall)
	y += findSize.Y
	list := gtx
	list.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, listHeight)}
	listCall, listSize := func() (op.CallOp, image.Point) {
		record := op.Record(list.Ops)
		dims := m.layoutBranches(list, e, refs)
		return record.Stop(), dims.Size
	}()
	place(gtx, image.Pt(0, y), listCall)
	y += listSize.Y
	place(gtx, image.Pt(0, y), ruleCall)
	y += ruleSize.Y
	place(gtx, image.Pt(0, y), footCall)
	y += footSize.Y
	return layout.Dimensions{Size: image.Pt(width, y)}
}

// the refusal of the moment: a chat at work here, or what Git said
func (m *BranchMenu) banner(e *env.Env) layout.Widget {
	th := e.Theme
	id, title := m.busy(e)
	text := m.refusal
	if text == "" && title != "" {
		text = i18n.Tf("«%s» is working here. Every chat in this checkout shares its branch, so switching waits.", title)
	}
	if text == "" {
		return nil
	}
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: th.Sp.S2, Right: th.Sp.S2, Bottom: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			m.openChat.Kind, m.openChat.Small, m.openChat.Label = kit.PlaqueLine, true, i18n.T("Open chat")
			if m.openChat.Clicked(gtx) && m.OnOpenChat != nil && id != "" {
				m.OnOpenChat(id)
				e.Overlays.Close(m)
			}
			width := gtx.Constraints.Max.X
			pad := gtx.Dp(th.Sp.S3)
			showOpen := id != "" && m.OnOpenChat != nil && m.refusal == ""
			var buttonCall op.CallOp
			buttonDims := layout.Dimensions{}
			if showOpen {
				buttonCall, buttonDims = measure(gtx, func(gtx layout.Context) layout.Dimensions { return m.openChat.Layout(gtx, th.Theme) })
			}
			iconCall, _ := measure(gtx, look.IconWidget(look.Icon.Lock, 16, th.R.Amber))
			textX := pad + gtx.Dp(24)
			textCall, textDims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = max(0, width-textX-pad-buttonDims.Size.X-gtx.Dp(th.Sp.S2))
				return kit.Label{Style: th.T.Caption, Color: th.R.Fg}.Layout(gtx, th.Theme, text)
			})
			height := max(textDims.Size.Y, buttonDims.Size.Y) + 2*gtx.Dp(th.Sp.S2)
			bounds := image.Rect(0, 0, width, height)
			cut := gtx.Dp(th.Cut.Small)
			kit.Fill(gtx, th.Theme, bounds, cut, palette.WithAlpha(th.R.Amber, .10))
			kit.Stroke(gtx, th.Theme, bounds, cut, max(1, gtx.Dp(1)), palette.WithAlpha(th.R.Amber, .45))
			place(gtx, image.Pt(pad, (height-gtx.Dp(16))/2), iconCall)
			place(gtx, image.Pt(textX, (height-textDims.Size.Y)/2), textCall)
			if showOpen {
				place(gtx, image.Pt(width-pad-buttonDims.Size.X, (height-buttonDims.Size.Y)/2), buttonCall)
			}
			return layout.Dimensions{Size: bounds.Max}
		})
	}
}

func (m *BranchMenu) layoutBranches(gtx layout.Context, e *env.Env, refs []protocol.GitRef) layout.Dimensions {
	th := e.Theme
	row := gtx.Dp(menuRow)
	if m.loading && len(m.branches) == 0 {
		return layout.Inset{Left: th.Sp.S3, Top: th.Sp.S2, Bottom: th.Sp.S3}.Layout(gtx,
			kit.Text(th.Theme, th.T.Caption, th.R.Fg3, i18n.T("Reading the branches")))
	}
	if len(refs) == 0 {
		return layout.Inset{Left: th.Sp.S3, Top: th.Sp.S2, Bottom: th.Sp.S3}.Layout(gtx,
			kit.Text(th.Theme, th.T.Caption, th.R.Fg3, i18n.T("No branch has that in its name.")))
	}
	height := min(min(len(refs), menuListUp)*row, gtx.Constraints.Max.Y)
	gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, height))
	return m.scroll.Layout(gtx, th, len(refs), func(gtx layout.Context, index int) layout.Dimensions {
		return m.layoutBranch(gtx, e, refs[index])
	})
}

func (m *BranchMenu) layoutBranch(gtx layout.Context, e *env.Env, ref protocol.GitRef) layout.Dimensions {
	th := e.Theme
	click := m.rows[ref.Kind+ref.Name]
	if click == nil {
		click = new(kit.Click)
		m.rows[ref.Kind+ref.Name] = click
	}
	elsewhere := ref.Worktree != "" && !ref.Current && filepath.Clean(ref.Worktree) != filepath.Clean(m.checkout.Path)
	if click.Clicked(gtx) {
		m.pick(e, ref, elsewhere)
	}
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(menuRow))
	click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		hovered := click.Hovered()
		if hovered && !m.working {
			look.RowWash(gtx, th, image.Rectangle{Max: size}.Inset(gtx.Dp(2)), 1, 0, false)
		}
		return layout.Dimensions{Size: size}
	})
	pad := gtx.Dp(th.Sp.S3)
	icon, ink := look.Icon.Branch, th.R.Fg3
	if ref.Current {
		icon, ink = look.Icon.Check, th.R.Gold
	}
	look.PlaceIcon(gtx, icon, image.Pt(pad, (size.Y-gtx.Dp(16))/2), 16, ink)
	word, wordInk := m.where(th, ref, elsewhere)
	if wordInk.A == 0 {
		wordInk = th.R.Fg3
	}
	wordCall, wordDims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = gtx.Constraints.Max.X / 2
		return kit.Label{Style: th.T.Caption, Color: wordInk, MaxLines: 1}.Layout(gtx, th.Theme, word)
	})
	place(gtx, image.Pt(size.X-pad-wordDims.Size.X, (size.Y-wordDims.Size.Y)/2), wordCall)
	textX := pad + gtx.Dp(26)
	look.MiddleLeft(gtx, textX, size.Y, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = max(0, size.X-textX-pad-wordDims.Size.X-gtx.Dp(th.Sp.S2))
		return kit.Label{Style: th.T.Label, Color: th.R.Fg, MaxLines: 1}.Layout(gtx, th.Theme, ref.Name)
	})
	return layout.Dimensions{Size: size}
}

// what a branch's row says at its end: where it is checked out, how far it
// is from its upstream, or what picking a remote one does
func (m *BranchMenu) where(th *look.Theme, ref protocol.GitRef, elsewhere bool) (string, color.NRGBA) {
	goInk := th.R.GoldInk
	switch {
	case ref.Current:
		return i18n.T("this checkout"), color.NRGBA{}
	case elsewhere:
		name := filepath.Base(ref.Worktree)
		for _, checkout := range append(m.Checkouts, m.Names...) {
			if filepath.Clean(checkout.Path) == filepath.Clean(ref.Worktree) {
				name = checkout.Name
				if checkout.Main {
					return i18n.T("in the main checkout. Go there"), goInk
				}
			}
		}
		return i18n.Tf("in worktree %s. Go there", name), goInk
	case ref.Kind == protocol.RefRemote:
		return i18n.T("remote. Makes a local branch"), color.NRGBA{}
	case ref.Gone:
		return i18n.T("its upstream is gone"), color.NRGBA{}
	case ref.Ahead > 0 && ref.Behind > 0:
		return i18n.Tf("ahead %d, behind %d", ref.Ahead, ref.Behind), color.NRGBA{}
	case ref.Ahead > 0:
		return i18n.Tf("ahead %d", ref.Ahead), color.NRGBA{}
	case ref.Behind > 0:
		return i18n.Tf("behind %d", ref.Behind), color.NRGBA{}
	}
	return "", color.NRGBA{}
}

func (m *BranchMenu) pick(e *env.Env, ref protocol.GitRef, elsewhere bool) {
	switch {
	case m.working:
	case ref.Current:
		e.Overlays.Close(m)
	case elsewhere:
		e.Overlays.Close(m)
		if m.OnGo != nil {
			m.OnGo(ref.Worktree)
		}
	default:
		m.switchTo(e, protocol.GitRefParams{Path: m.checkout.Path, Ref: ref.Name})
	}
}

func (m *BranchMenu) switchTo(e *env.Env, params protocol.GitRefParams) {
	m.working, m.refusal = true, ""
	var result protocol.GitOpResult
	e.Call(protocol.MGitCheckout, params, &result, func(err error) {
		m.working = false
		if err != nil {
			m.refusal = err.Error()
			return
		}
		e.Overlays.Close(m)
		if params.Create {
			e.Notify(i18n.Tf("%s now works on the new branch %s.", m.checkout.Name, params.Ref))
		} else {
			e.Notify(i18n.Tf("%s now works on %s.", m.checkout.Name, params.Ref))
		}
		if m.OnSwitched != nil {
			m.OnSwitched()
		}
	})
}

func (m *BranchMenu) layoutFoot(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Theme
	if m.newBranch.Clicked(gtx) {
		m.naming = !m.naming
	}
	m.terminal.Icon, m.terminal.Kind, m.terminal.Small = look.Icon.Terminal, kit.PlaqueQuiet, true
	m.terminal.Description = i18n.T("Open in terminal")
	if m.terminal.Clicked(gtx) {
		e.OpenTerminal(m.checkout.Path)
		e.Overlays.Close(m)
	}
	m.newBranch.Kind, m.newBranch.Small, m.newBranch.Icon, m.newBranch.Label = kit.PlaqueLine, true, look.Icon.Add, i18n.T("New branch here")
	if m.naming {
		m.newBranch.Kind = kit.PlaqueOn
	}
	// the name field grows out of the foot on a spring and folds back the same way
	m.grow.Omega = 24
	target := float32(0)
	if m.naming {
		target = 1
	}
	m.grow.Set(target)
	grow := max(0, min(1, m.grow.Value(gtx)))
	submitted := false
	for {
		event, ok := m.name.Editor.Update(gtx)
		if !ok {
			break
		}
		if _, ok := event.(widget.SubmitEvent); ok {
			submitted = true
		}
	}
	name := strings.TrimSpace(m.name.Text())
	if (m.create.Clicked(gtx) || submitted) && name != "" && !m.working {
		m.switchTo(e, protocol.GitRefParams{Path: m.checkout.Path, Ref: name, Create: true})
	}
	return layout.Inset{Left: th.Sp.S2, Right: th.Sp.S2, Top: th.Sp.S2, Bottom: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return m.newBranch.Layout(gtx, th.Theme) }),
					layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return m.terminal.Layout(gtx, th.Theme) }),
				)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if grow <= 0 {
					return layout.Dimensions{}
				}
				m.name.Editor.SingleLine, m.name.Editor.Submit = true, true
				m.name.Placeholder, m.name.Mono = i18n.T("new-branch-name"), true
				m.create.Kind, m.create.Small, m.create.Label = kit.PlaqueGold, true, i18n.T("Create and switch")
				call, dims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return m.name.Layout(gtx, th.Theme) }),
							layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if name == "" || m.working {
									gtx = gtx.Disabled()
								}
								return m.create.Layout(gtx, th.Theme)
							}),
						)
					})
				})
				height := int(float32(dims.Size.Y)*grow + .5)
				area := clip.Rect(image.Rect(0, 0, dims.Size.X, height)).Push(gtx.Ops)
				call.Add(gtx.Ops)
				area.Pop()
				return layout.Dimensions{Size: image.Pt(dims.Size.X, height)}
			}),
		)
	})
}

// where the caller works: its folder, how its files stand, how far ahead it is
func (m *BranchMenu) layoutHere(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Theme
	status := m.checkout.Status
	facts := []string{}
	if status != nil {
		facts = append(facts, changedWords(status))
		if words := aheadBehind(status.Ahead, status.Behind); words != "" {
			facts = append(facts, words)
		}
	}
	return layout.Inset{Left: th.Sp.S3, Right: th.Sp.S3, Bottom: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(kit.Text(th.Theme, th.T.Caption, th.R.Fg3, i18n.T("Working in"))),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.Label{Style: th.T.MonoSm, Color: th.R.Fg, MaxLines: 1}.Layout(gtx, th.Theme, paths.Short(m.checkout.Path))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				children := []layout.FlexChild{layout.Rigid(kit.RawText(th.Theme, th.T.Caption, th.R.Fg2, strings.Join(facts, "  ·  ")))}
				if status != nil && status.Added+status.Removed > 0 {
					children = append(children, layout.Rigid(layout.Spacer{Width: 8}.Layout), layout.Rigid(look.DiffCount(th, status.Added, status.Removed, false)))
				}
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
			}),
		)
	})
}

// the project's checkouts; picking another moves the caller there
func (m *BranchMenu) layoutCheckouts(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Theme
	snapshot := e.Snapshot()
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: th.Sp.S3, Bottom: th.Sp.S1}.Layout(gtx,
				kit.Text(th.Theme, th.T.Caption, th.R.Fg3, i18n.Tf("Checkouts of %s", m.Project)))
		}),
	}
	for _, checkout := range m.Checkouts {
		click := m.moves[checkout.Path]
		if click == nil {
			click = new(kit.Click)
			m.moves[checkout.Path] = click
		}
		here := filepath.Clean(checkout.Path) == filepath.Clean(m.checkout.Path)
		if click.Clicked(gtx) && !here && m.OnMove != nil {
			m.OnMove(checkout.Path)
			e.Overlays.Close(m)
		}
		_, busy := BusyChat(snapshot, checkout.Sessions)
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(menuRow))
			click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				if click.Hovered() || here {
					look.RowWash(gtx, th, image.Rectangle{Max: size}.Inset(gtx.Dp(2)), 1, 0, here)
				}
				return layout.Dimensions{Size: size}
			})
			title, quiet := look.RowInk(th, here)
			pad := gtx.Dp(th.Sp.S3)
			icon := IconWorktree
			if checkout.Main {
				icon = IconHome
			}
			look.PlaceIcon(gtx, icon, image.Pt(pad, (size.Y-gtx.Dp(16))/2), 16, quiet)
			state := checkoutWords(checkout)
			if n := len(checkout.Sessions); n > 0 {
				state += "  ·  " + chatsWords(n)
			}
			call, dims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(kit.RawText(th.Theme, th.T.Caption, quiet, state)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !busy {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return look.Working{Active: true, Size: 12}.Layout(gtx, th.Theme)
						})
					}),
				)
			})
			place(gtx, image.Pt(size.X-pad-dims.Size.X, (size.Y-dims.Size.Y)/2), call)
			textX := pad + gtx.Dp(26)
			look.MiddleLeft(gtx, textX, size.Y, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = max(0, size.X-textX-pad-dims.Size.X-gtx.Dp(th.Sp.S2))
				return kit.Label{Style: th.T.Label, Color: title, MaxLines: 1}.Layout(gtx, th.Theme, BranchWords(checkout))
			})
			return layout.Dimensions{Size: size}
		}))
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: th.Sp.S2, Bottom: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return look.Rule(gtx, th) })
	}))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

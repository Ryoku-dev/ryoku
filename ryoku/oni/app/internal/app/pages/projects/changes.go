package projects

import (
	"image"
	"strconv"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/pages/projects/workview"
	"ryoku/oni/app/internal/protocol"
)

const changesBar = 52

// changesView is the Changes tab: a bar to pick the checkout, switch its
// branch and pick what it is compared with, over the files and their diff.
type changesView struct {
	panel    workview.Changes
	menu     workview.BranchMenu
	checkout look.Select
	branch   kit.Plaque
	terminal kit.IconPlaque
}

func (c *changesView) reset() {
	c.panel = workview.Changes{}
}

// openMenu opens the branch menu for a checkout under anchor.
func (c *changesView) openMenu(e *env.Env, p *pageState, worktree protocol.WorktreeInfo, anchor image.Rectangle) {
	project := p.project
	c.menu.Names = p.worktrees(e)
	c.menu.OnGo = func(path string) { e.NavigateWork(project, TabChanges, path) }
	c.menu.OnOpenChat = func(id string) { e.Navigate(protocol.TabAgent, id) }
	c.menu.OnSwitched = func() { p.acted(e) }
	c.menu.Open(e, anchor, worktree)
}

func (c *changesView) layout(gtx layout.Context, e *env.Env, p *pageState) layout.Dimensions {
	th := e.Theme
	worktree, ok := p.selectedWorktree(e)
	if !ok {
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	options := workview.ChangesOptions{Footer: true, Base: p.baseBranch(e)}
	if options.Base == worktree.Branch {
		// the main checkout compared with itself says nothing
		options.Base = ""
	}
	size := gtx.Constraints.Max
	bar := gtx.Dp(changesBar)
	look.Place(gtx, image.Rect(0, 0, size.X, bar), func(gtx layout.Context) layout.Dimensions {
		return c.layoutBar(gtx, e, p, worktree, options)
	})
	look.FillRect(gtx, image.Rect(0, bar-max(1, gtx.Dp(1)), size.X, bar), th.R.Vein)
	look.Place(gtx, image.Rect(0, bar, size.X, size.Y), func(gtx layout.Context) layout.Dimensions {
		return c.panel.Layout(gtx, e, worktree.Path, options)
	})
	return layout.Dimensions{Size: size}
}

func (c *changesView) layoutBar(gtx layout.Context, e *env.Env, p *pageState, worktree protocol.WorktreeInfo, options workview.ChangesOptions) layout.Dimensions {
	th := e.Theme
	height := gtx.Dp(changesBar)
	label := workview.BranchWords(worktree)
	if status := worktree.Status; status != nil && status.Ahead > 0 {
		label += "  ↑" + strconv.Itoa(status.Ahead)
	}
	c.branch.Kind, c.branch.Small, c.branch.Icon, c.branch.Label = kit.PlaqueTonal, true, look.Icon.Branch, label
	if c.menu.IsOpen(e) {
		c.branch.Kind = kit.PlaqueOn
	}
	if c.branch.Clicked(gtx) {
		c.openMenu(e, p, worktree, e.Overlays.AnchorOf(&c.branch.Clickable, image.Pt(gtx.Dp(160), gtx.Dp(28))))
	}
	c.terminal.Icon, c.terminal.Kind, c.terminal.Small = look.Icon.Terminal, kit.PlaqueQuiet, true
	c.terminal.Description = i18n.T("Open in terminal")
	if c.terminal.Clicked(gtx) {
		e.OpenTerminal(worktree.Path)
	}
	row := gtx
	side := gutter(gtx, th)
	row.Constraints = layout.Constraints{Max: image.Pt(gtx.Constraints.Max.X-2*side, height)}
	look.MiddleLeft(row, side, height, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return checkoutSelect(gtx, e, p, &c.checkout, TabChanges, worktree)
			}),
			layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return c.branch.Layout(gtx, th.Theme) }),
			layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return c.panel.SourceControl(gtx, e, options) }),
			layout.Flexed(1, layout.Spacer{}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return c.panel.RefreshControl(gtx, e) }),
			layout.Rigid(layout.Spacer{Width: 4}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return c.terminal.Layout(gtx, th.Theme) }),
		)
	})
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, height)}
}

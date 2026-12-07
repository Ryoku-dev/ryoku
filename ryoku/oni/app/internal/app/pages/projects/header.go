package projects

import (
	"image"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/pages/projects/workview"
	"ryoku/oni/app/internal/paths"
	"ryoku/oni/app/internal/protocol"
)

const headerHeight = 64

// projectHeader is the project's name, where it lives and what its main
// checkout follows, the page's one filled action, New worktree, and the
// overflow. The New worktree dialog grows out of its button.
type projectHeader struct {
	fresh    kit.Plaque
	more     kit.IconPlaque
	menu     kit.Menu
	origin   kit.DialogOrigin
	anchored bool
	headerAt image.Point
}

func (h *projectHeader) layout(gtx layout.Context, e *env.Env, p *pageState, info protocol.ProjectInfo) layout.Dimensions {
	th := e.Theme
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(headerHeight))
	pad := gtx.Dp(th.Sp.S4)
	h.fresh.Kind, h.fresh.Small, h.fresh.Icon, h.fresh.Label = kit.PlaqueGold, true, look.Icon.Add, i18n.T("New worktree")
	if p.create.dialog.Open {
		// the button stands pressed above the scrim while its dialog is out
		h.fresh.Kind = kit.PlaqueOn
	}
	h.more.Kind, h.more.Small, h.more.Icon, h.more.Description = kit.PlaqueQuiet, true, look.Icon.More, i18n.T("More for this project")
	if h.more.Clicked(gtx) {
		h.openMenu(gtx, e, p, info)
	}
	freshGtx := gtx
	if !info.Git {
		freshGtx = gtx.Disabled()
	}
	moreCall, moreDims := measure(gtx, func(gtx layout.Context) layout.Dimensions { return h.more.Layout(gtx, th.Theme) })
	freshCall, freshDims := measure(freshGtx, func(gtx layout.Context) layout.Dimensions { return h.fresh.Layout(gtx, th.Theme) })
	moreAt := image.Pt(size.X-gtx.Dp(th.Sp.S3)-moreDims.Size.X, (size.Y-moreDims.Size.Y)/2)
	freshAt := image.Pt(moreAt.X-gtx.Dp(th.Sp.S2)-freshDims.Size.X, (size.Y-freshDims.Size.Y)/2)
	if h.fresh.Clicked(gtx) && info.Git {
		// the button's place in the window, from where the press landed in it
		if anchor := e.Overlays.AnchorOf(&h.fresh.Clickable, freshDims.Size); !anchor.Empty() {
			h.origin.Bounds, h.anchored = anchor, true
			h.headerAt = anchor.Min.Sub(freshAt)
		}
		var origin *kit.DialogOrigin
		if h.anchored {
			origin = &h.origin
		}
		p.create.open(e, p, info, origin)
	}
	if h.anchored {
		// the window may have changed width since the press; the header did not move
		at := h.headerAt.Add(freshAt)
		offset := op.Offset(freshAt).Push(gtx.Ops)
		h.origin.Layout(gtx, at, gtx.Dp(th.Cut.Small), th.R.Gold, func(gtx layout.Context) layout.Dimensions {
			freshCall.Add(gtx.Ops)
			return freshDims
		})
		offset.Pop()
	} else {
		place(gtx, freshAt, freshCall)
	}
	place(gtx, moreAt, moreCall)

	right := freshAt.X - gtx.Dp(th.Sp.S3)
	facts := []string{paths.Short(info.Root)}
	if main, ok := mainCheckout(p.worktrees(e)); ok && main.Status != nil && main.Status.Upstream != "" {
		facts = append(facts, main.Status.Upstream)
	} else if info.Branch != "" {
		facts = append(facts, info.Branch)
	}
	titleCall, titleDims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = max(0, right-pad)
		return kit.Label{Style: th.T.Section, Color: th.R.Fg, MaxLines: 1}.Layout(gtx, th.Theme, info.Name)
	})
	factCall, factDims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = max(0, right-pad)
		return kit.Label{Style: th.T.Caption, Color: th.R.Fg3, MaxLines: 1}.Layout(gtx, th.Theme, strings.Join(facts, "  ·  "))
	})
	top := (size.Y - titleDims.Size.Y - factDims.Size.Y) / 2
	place(gtx, image.Pt(pad, top), titleCall)
	place(gtx, image.Pt(pad, top+titleDims.Size.Y), factCall)
	return layout.Dimensions{Size: size}
}

func (h *projectHeader) openMenu(gtx layout.Context, e *env.Env, p *pageState, info protocol.ProjectInfo) {
	items := []kit.MenuItem{
		{Icon: look.Icon.Folder, Label: i18n.T("Open folder")},
		{Icon: look.Icon.Terminal, Label: i18n.T("Open in terminal")},
		{Icon: workview.IconRefresh, Label: i18n.T("Read again")},
		{Divider: true},
		{Icon: look.Icon.Close, Label: i18n.T("Forget project"), Danger: true},
	}
	tag := &h.menu
	box := gtx.Dp(32)
	anchor := e.Overlays.AnchorOf(&h.more.Clickable, image.Pt(box, box))
	e.Overlays.Open(tag, anchor, look.Placement{Align: look.End}, func(gtx layout.Context) layout.Dimensions {
		dimensions := h.menu.Layout(gtx, e.Theme.Theme, items)
		if item, ok := h.menu.Clicked(gtx); ok {
			e.Overlays.Close(tag)
			switch item {
			case 0:
				e.OpenFolder(info.Root)
			case 1:
				e.OpenTerminal(info.Root)
			case 2:
				p.refresh(e)
			case 4:
				p.forget.open(info)
			}
		}
		return dimensions
	})
}

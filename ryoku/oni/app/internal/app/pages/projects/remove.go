package projects

import (
	"image"
	"strings"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/pages/projects/workview"
	"ryoku/oni/app/internal/paths"
	"ryoku/oni/app/internal/protocol"
)

// removeDialog says what removing a worktree takes and keeps, then asks
// onid to remove it. A refusal comes back in onid's words and stays in the
// dialog; where force can overrule it (changed files, a lock, a chat that
// is not working) Remove anyway is offered, and never for the main
// checkout or a chat at work, which onid refuses even with force.
type removeDialog struct {
	worktree protocol.WorktreeInfo
	dialog   kit.Dialog
	refusal  string
	working  bool

	do, force, cancel kit.Plaque
}

func (d *removeDialog) open(e *env.Env, p *pageState, worktree protocol.WorktreeInfo) {
	d.worktree, d.refusal, d.working = worktree, "", false
	d.dialog.Open, d.dialog.Width = true, 480
}

// forceable says whether onid would take force for this worktree.
func forceable(e *env.Env, worktree protocol.WorktreeInfo) bool {
	if worktree.Main {
		return false
	}
	_, busy := workview.BusyChat(e.Snapshot(), worktree.Sessions)
	return !busy
}

func (d *removeDialog) run(e *env.Env, p *pageState, force bool) {
	d.working, d.refusal = true, ""
	path, name, project := d.worktree.Path, d.worktree.Name, d.worktree.Project
	e.Call(protocol.MWorktreesRemove, protocol.WorktreeRemoveParams{Path: path, Force: force}, new(protocol.Empty), func(err error) {
		d.working = false
		if err != nil {
			d.refusal = err.Error()
			return
		}
		d.dialog.Open = false
		e.Notify(i18n.Tf("The worktree %s is gone; its branch stays.", name))
		if sameFolder(p.worktree, path) {
			p.worktree = ""
		}
		p.loadWorktrees(e, project)
		p.checkouts.forget()
	})
}

func (d *removeDialog) layout(gtx layout.Context, e *env.Env, p *pageState) {
	if d.worktree.Path == "" {
		return
	}
	th := e.Theme
	d.cancel.Kind, d.cancel.Label = kit.PlaqueQuiet, i18n.T("Cancel")
	d.do.Kind, d.do.Label, d.do.Busy = kit.PlaqueDanger, i18n.T("Remove"), d.working
	d.force.Kind, d.force.Label, d.force.Busy = kit.PlaqueDanger, i18n.T("Remove anyway"), d.working
	canForce := d.refusal != "" && forceable(e, d.worktree)
	if d.cancel.Clicked(gtx) {
		d.dialog.Dismiss(gtx)
	}
	if d.do.Clicked(gtx) {
		d.run(e, p, false)
	}
	if d.force.Clicked(gtx) && canForce {
		d.run(e, p, true)
	}
	actions := []layout.Widget{func(gtx layout.Context) layout.Dimensions { return d.cancel.Layout(gtx, th.Theme) }}
	if canForce {
		actions = append(actions, func(gtx layout.Context) layout.Dimensions { return d.force.Layout(gtx, th.Theme) })
	} else if d.refusal == "" {
		actions = append(actions, func(gtx layout.Context) layout.Dimensions { return d.do.Layout(gtx, th.Theme) })
	}
	d.dialog.Layout(gtx, th.Theme, i18n.Tf("Remove the worktree %s?", d.worktree.Name),
		func(gtx layout.Context) layout.Dimensions { return d.layoutBody(gtx, e, canForce) },
		actions...,
	)
	if d.dialog.Closed() {
		d.worktree = protocol.WorktreeInfo{}
	}
}

// what goes and what stays, then any refusal in onid's words
func (d *removeDialog) layoutBody(gtx layout.Context, e *env.Env, canForce bool) layout.Dimensions {
	th := e.Theme
	worktree := d.worktree
	goes := []string{i18n.Tf("Its folder %s goes.", paths.Short(worktree.Path))}
	if n := workview.ChangedCount(worktree.Status); n > 0 {
		goes = append(goes, i18n.Tf("Its %d changed files go with it.", n))
	}
	if n := len(worktree.Sessions); n > 0 {
		goes = append(goes, i18n.Tf("%d chats work there; they lose their folder.", n))
	}
	stays := i18n.T("Its commits stay on their branch.")
	if !worktree.Detached && worktree.Branch != "" {
		stays = i18n.Tf("Its branch %s stays, with every commit on it.", worktree.Branch)
	}
	children := []layout.FlexChild{
		layout.Rigid(kit.Text(th.Theme, th.T.Body, th.R.Fg, strings.Join(goes, " "))),
		layout.Rigid(layout.Spacer{Height: th.Sp.S2}.Layout),
		layout.Rigid(kit.Text(th.Theme, th.T.Body, th.R.Fg2, stays)),
	}
	if d.refusal != "" {
		text := d.refusal
		if canForce {
			text += " " + i18n.T("Remove anyway takes it with what it holds.")
		}
		children = append(children,
			layout.Rigid(layout.Spacer{Height: th.Sp.S3}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return refusalBox(gtx, th, text) }),
		)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// a refusal in words, on an amber field with a lock, never colour alone
func refusalBox(gtx layout.Context, th *look.Theme, text string) layout.Dimensions {
	width := gtx.Constraints.Max.X
	pad := gtx.Dp(th.Sp.S3)
	textX := pad + gtx.Dp(24)
	call, dims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = max(0, width-textX-pad)
		return kit.Label{Style: th.T.Caption, Color: th.R.Fg}.Layout(gtx, th.Theme, text)
	})
	height := dims.Size.Y + 2*gtx.Dp(th.Sp.S2)
	bounds := image.Rect(0, 0, width, height)
	cut := gtx.Dp(th.Cut.Small)
	kit.Fill(gtx, th.Theme, bounds, cut, palette.WithAlpha(th.R.Amber, .10))
	kit.Stroke(gtx, th.Theme, bounds, cut, max(1, gtx.Dp(1)), palette.WithAlpha(th.R.Amber, .45))
	look.PlaceIcon(gtx, look.Icon.Lock, image.Pt(pad, gtx.Dp(th.Sp.S2)), 16, th.R.Amber)
	place(gtx, image.Pt(textX, gtx.Dp(th.Sp.S2)), call)
	return layout.Dimensions{Size: bounds.Max}
}

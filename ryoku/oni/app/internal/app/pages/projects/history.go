package projects

import (
	"image"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/pages/projects/workview"
	"ryoku/oni/app/internal/protocol"
)

const historyLimit = 60

// historyView is a checkout's recent commits, newest first.
type historyView struct {
	checkout look.Select
	list     look.Scroller
	loaded   string
	gen      int
	commits  []protocol.GitCommit
	err      string
	reading  bool
}

func (h *historyView) load(e *env.Env, path string) {
	h.gen++
	gen := h.gen
	h.loaded, h.reading = path, true
	var result protocol.GitLogResult
	e.Call(protocol.MGitLog, protocol.GitLogParams{Worktree: path, Limit: historyLimit}, &result, func(err error) {
		if gen != h.gen {
			return
		}
		h.reading = false
		if err != nil {
			h.err, h.commits = err.Error(), nil
			return
		}
		h.err, h.commits = "", result.Commits
	})
}

func (h *historyView) layout(gtx layout.Context, e *env.Env, p *pageState) layout.Dimensions {
	th := e.Theme
	worktree, ok := p.selectedWorktree(e)
	if !ok {
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	if h.loaded != worktree.Path {
		h.load(e, worktree.Path)
	}
	size := gtx.Constraints.Max
	bar := gtx.Dp(changesBar)
	look.Place(gtx, image.Rect(0, 0, size.X, bar), func(gtx layout.Context) layout.Dimensions {
		return look.MiddleLeft(gtx, gtx.Dp(th.Sp.S3), bar, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return checkoutSelect(gtx, e, p, &h.checkout, TabHistory, worktree)
				}),
				layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
				layout.Rigid(kit.Text(th.Theme, th.T.Caption, th.R.Fg3, i18n.Tf("The latest commits on %s", workview.BranchWords(worktree)))),
			)
		})
	})
	look.FillRect(gtx, image.Rect(0, bar-max(1, gtx.Dp(1)), size.X, bar), th.R.Vein)
	look.Place(gtx, image.Rect(0, bar, size.X, size.Y), func(gtx layout.Context) layout.Dimensions {
		switch {
		case h.err != "":
			return kit.Empty{Icon: look.Icon.Warning, Title: i18n.T("The history could not be read"), Body: h.err}.Layout(gtx, th.Theme)
		case !h.reading && len(h.commits) == 0:
			return kit.Empty{Icon: workview.IconHistory, Title: i18n.T("No commits yet"), Body: i18n.T("This branch has no commit to show.")}.Layout(gtx, th.Theme)
		}
		return layout.Inset{Top: th.Sp.S2, Left: th.Sp.S2, Right: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return h.list.Layout(gtx, th, len(h.commits), func(gtx layout.Context, index int) layout.Dimensions {
				return commitRow(gtx, th, h.commits[index], index == len(h.commits)-1)
			})
		})
	})
	return layout.Dimensions{Size: size}
}

// one commit: a bead on the branch's line, its subject, its short hash, who and when
func commitRow(gtx layout.Context, th *look.Theme, commit protocol.GitCommit, last bool) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(46))
	rail := gtx.Dp(20)
	line := max(1, gtx.Dp(2))
	bead := gtx.Dp(8)
	centre := size.Y / 2
	if !last {
		look.FillRect(gtx, image.Rect(rail-line/2, centre, rail+line-line/2, size.Y+gtx.Dp(2)), th.R.Vein)
	}
	look.FillRect(gtx, image.Rect(rail-line/2, 0, rail+line-line/2, centre), th.R.Vein)
	kit.Fill(gtx, th.Theme, image.Rect(rail-bead/2, centre-bead/2, rail+bead-bead/2, centre+bead-bead/2), gtx.Dp(2), th.R.Fg3)
	hash := commit.Hash
	if len(hash) > 8 {
		hash = hash[:8]
	}
	metaCall, metaDims := measure(gtx, kit.RawText(th.Theme, th.T.Caption, th.R.Fg3, commit.Author+"  ·  "+look.Ago(gtx.Now, commit.Time)))
	place(gtx, image.Pt(size.X-metaDims.Size.X-gtx.Dp(th.Sp.S2), (size.Y-metaDims.Size.Y)/2), metaCall)
	text := rail + gtx.Dp(18)
	look.MiddleLeft(gtx, text, size.Y, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = max(0, size.X-text-metaDims.Size.X-gtx.Dp(th.Sp.S4))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.Label{Style: th.T.Label, Color: th.R.Fg, MaxLines: 1}.Layout(gtx, th.Theme, commit.Subject)
			}),
			layout.Rigid(kit.RawText(th.Theme, th.T.MonoSm, th.R.Fg3, hash)),
		)
	})
	return layout.Dimensions{Size: size}
}

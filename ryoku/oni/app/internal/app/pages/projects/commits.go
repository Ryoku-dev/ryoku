package projects

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/protocol"
)

// the last few commits of the worktree shown, enough to see where it stands; the graph has the rest
const recentCommitCount = 6

type recentCommits struct {
	// the worktree the commits belong to, kept on screen while a refresh after a commit is read
	of      string
	loaded  string
	loading bool
	failed  bool
	commits []protocol.GitCommit
}

func (c *recentCommits) load(e *env.Env, project, worktree string) {
	if c.loaded == worktree || c.loading {
		return
	}
	c.loading = true
	params := protocol.GitLogParams{Project: project, Scope: protocol.ScopeWorktree, Worktree: worktree, Limit: recentCommitCount}
	var result protocol.GitLogResult
	e.Call(protocol.MGitLog, params, &result, func(err error) {
		// marked read so a history that cannot be read is said once, not asked for every frame
		c.loading, c.loaded, c.of, c.failed = false, worktree, worktree, err != nil
		c.commits = result.Commits[:min(len(result.Commits), recentCommitCount)]
	})
}

func (c *recentCommits) layout(gtx layout.Context, th *look.Theme, worktree string) layout.Dimensions {
	if c.of != worktree {
		return look.SkeletonRows(gtx, th, 3, false)
	}
	if c.failed || len(c.commits) == 0 {
		note := i18n.T("Nothing is committed here yet.")
		if c.failed {
			note = i18n.T("The commit history could not be read.")
		}
		return kit.Text(th.Theme, th.T.Detail, th.R.Fg3, note)(gtx)
	}
	children := make([]layout.FlexChild, 0, len(c.commits))
	for _, commit := range c.commits {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return commitLine(gtx, th, commit)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// one commit on one line: its subject, then who and when and its hash, quiet at the far end
func commitLine(gtx layout.Context, th *look.Theme, commit protocol.GitCommit) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(look.SideRowHeight))
	free := gtx
	free.Constraints = layout.Constraints{Max: image.Pt(size.X/2, size.Y)}
	record := op.Record(gtx.Ops)
	trail := layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(free,
		layout.Rigid(kit.RawText(th.Theme, th.T.Caption, th.R.Fg3, i18n.Tf("%s · %s", commit.Author, look.Ago(gtx.Now, commit.Time)))),
		layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
		layout.Rigid(kit.RawText(th.Theme, th.T.MonoSm, th.R.Fg3, shortHash(commit.Hash))),
	)
	call := record.Stop()
	offset := op.Offset(image.Pt(size.X-trail.Size.X, (size.Y-trail.Size.Y)/2)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	offset.Pop()
	subject := gtx
	subject.Constraints = layout.Constraints{Max: image.Pt(max(0, size.X-trail.Size.X-gtx.Dp(th.Sp.S4)), size.Y)}
	look.MiddleLeft(subject, 0, size.Y, kit.RawText(th.Theme, th.T.Body, th.R.Fg2, commit.Subject))
	return layout.Dimensions{Size: size}
}

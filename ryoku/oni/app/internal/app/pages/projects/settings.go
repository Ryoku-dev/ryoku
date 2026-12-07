package projects

import (
	"path/filepath"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/paths"
	"ryoku/oni/app/internal/protocol"
)

// settingsView is what Work knows of the project and where it keeps the
// worktrees it makes, with the way to forget the project.
type settingsView struct {
	scroll       look.Scroller
	folder, term kit.Plaque
	forget       kit.Plaque
	memory       projectMemory
}

func (s *settingsView) layout(gtx layout.Context, e *env.Env, p *pageState, info protocol.ProjectInfo) layout.Dimensions {
	th := e.Theme
	s.folder.Kind, s.folder.Small, s.folder.Icon, s.folder.Label = kit.PlaqueTonal, true, look.Icon.Folder, i18n.T("Open folder")
	s.term.Kind, s.term.Small, s.term.Icon, s.term.Label = kit.PlaqueTonal, true, look.Icon.Terminal, i18n.T("Open in terminal")
	s.forget.Kind, s.forget.Small, s.forget.Icon, s.forget.Label = kit.PlaqueDangerLine, true, look.Icon.Close, i18n.T("Forget project")
	if s.folder.Clicked(gtx) {
		e.OpenFolder(info.Root)
	}
	if s.term.Clicked(gtx) {
		e.OpenTerminal(info.Root)
	}
	if s.forget.Clicked(gtx) {
		p.forget.open(info)
	}
	main, _ := mainCheckout(p.worktrees(e))
	project := []look.FactRow{
		{Label: i18n.T("Name"), Value: info.Name},
		{Label: i18n.T("Folder"), Value: paths.Short(info.Root), Mono: true},
	}
	if branch := p.baseBranch(e); branch != "" {
		project = append(project, look.FactRow{Label: i18n.T("Main branch"), Value: branch, Mono: true})
	}
	if main.Status != nil && main.Status.Upstream != "" {
		project = append(project, look.FactRow{Label: i18n.T("Follows"), Value: main.Status.Upstream, Mono: true})
	}
	worktrees := []look.FactRow{
		{Label: i18n.T("Folder"), Value: paths.Short(filepath.Join(paths.DataHome(), "ryoku", "oni", "worktrees", info.Name)), Mono: true},
		{Label: i18n.T("New branches"), Value: "ryoni/<name>", Mono: true},
		{Label: i18n.T("Commit and push"), Value: i18n.T("In the terminal, for now")},
	}
	sections := []layout.Widget{
		func(gtx layout.Context) layout.Dimensions {
			return look.Section(gtx, th, look.Head{Title: i18n.T("Project")}, func(gtx layout.Context) layout.Dimensions {
				return look.Facts(gtx, th, project)
			})
		},
		func(gtx layout.Context) layout.Dimensions {
			return look.Section(gtx, th, look.Head{Title: i18n.T("Worktrees Work makes")}, func(gtx layout.Context) layout.Dimensions {
				return look.Facts(gtx, th, worktrees)
			})
		},
		func(gtx layout.Context) layout.Dimensions {
			return look.Section(gtx, th, look.Head{Title: i18n.T("Memory")}, func(gtx layout.Context) layout.Dimensions {
				return s.memory.layout(gtx, e, info)
			})
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return s.folder.Layout(gtx, th.Theme) }),
				layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return s.term.Layout(gtx, th.Theme) }),
			)
		},
		func(gtx layout.Context) layout.Dimensions {
			return look.Section(gtx, th, look.Head{Title: i18n.T("Forget")}, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(kit.Text(th.Theme, th.T.Body, th.R.Fg2, i18n.T("Work stops listing the project. Its files, its repository and its worktrees stay on disk."))),
					layout.Rigid(layout.Spacer{Height: th.Sp.S3}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return s.forget.Layout(gtx, th.Theme) }),
				)
			})
		},
	}
	return s.scroll.Layout(gtx, th, len(sections), func(gtx layout.Context, index int) layout.Dimensions {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(720))
		return layout.Inset{Top: th.Sp.S4, Left: th.Sp.S5, Right: th.Sp.S5}.Layout(gtx, sections[index])
	})
}

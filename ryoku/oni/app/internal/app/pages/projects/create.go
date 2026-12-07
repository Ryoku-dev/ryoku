package projects

import (
	"image/color"
	"path/filepath"
	"regexp"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/paths"
	"ryoku/oni/app/internal/protocol"
)

// the names Git and onid take for a worktree
var worktreeName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

var worktreeModes = [...]string{protocol.WorktreeNewBranch, protocol.WorktreeExistingBranch, protocol.WorktreeDetached}

// createDialog makes a worktree. It is a dialog because it is a form that
// blocks; it grows from the New worktree button and closes back into it.
// Making the worktree runs in the background: its card stands with a blade
// until Git is done, and the dialog does not wait.
type createDialog struct {
	project protocol.ProjectInfo
	dialog  kit.Dialog

	name     kit.TextField
	from     look.Select
	fromAt   int
	mode     kit.Segmented
	copyEnv  kit.Toggle
	branches []protocol.GitRef
	gen      int
	focused  bool

	create, cancel kit.Plaque
}

func (d *createDialog) open(e *env.Env, p *pageState, info protocol.ProjectInfo, origin *kit.DialogOrigin) {
	d.project, d.dialog.Open, d.dialog.Origin, d.dialog.Width = info, true, origin, 520
	d.name.SetText("")
	d.name.Editor.SingleLine, d.name.Editor.Submit = true, true
	d.mode.Selected, d.fromAt, d.focused = 0, 0, false
	d.copyEnv.Value = true
	d.branches = nil
	d.gen++
	gen := d.gen
	var result protocol.GitBranchesResult
	e.Call(protocol.MGitBranches, protocol.GitBranchesParams{Project: info.ID, Remote: true}, &result, func(err error) {
		if gen != d.gen {
			return
		}
		if err != nil {
			e.Notify(err.Error())
			return
		}
		d.branches = result.Branches
		// the main checkout's branch is where a worktree starts unless asked
		main := p.baseBranch(e)
		for index, ref := range d.branches {
			if ref.Name == main {
				d.fromAt = index
			}
		}
	})
}

// choices are the refs the select offers in the mode picked: any branch to
// start from, or the local branches no checkout holds to check out as they are
func (d *createDialog) choices() []protocol.GitRef {
	if worktreeModes[d.mode.Selected] != protocol.WorktreeExistingBranch {
		return d.branches
	}
	free := make([]protocol.GitRef, 0, len(d.branches))
	for _, ref := range d.branches {
		if ref.Kind == protocol.RefBranch && ref.Worktree == "" {
			free = append(free, ref)
		}
	}
	return free
}

func (d *createDialog) folder(name string) string {
	return filepath.Join(paths.DataHome(), "ryoku", "oni", "worktrees", d.project.Name, name)
}

func (d *createDialog) layout(gtx layout.Context, e *env.Env, p *pageState) {
	if d.project.ID == "" {
		return
	}
	th := e.Theme
	submitted := false
	for {
		event, ok := d.name.Editor.Update(gtx)
		if !ok {
			break
		}
		if _, ok := event.(widget.SubmitEvent); ok {
			submitted = true
		}
	}
	name := strings.TrimSpace(d.name.Text())
	refs := d.choices()
	ref := protocol.GitRef{}
	if d.fromAt < len(refs) {
		ref = refs[d.fromAt]
	}
	mode := worktreeModes[d.mode.Selected]
	ready := worktreeName.MatchString(name) && (mode != protocol.WorktreeExistingBranch || ref.Name != "")
	d.cancel.Kind, d.cancel.Label = kit.PlaqueQuiet, i18n.T("Cancel")
	d.create.Kind, d.create.Label = kit.PlaqueGold, i18n.T("Create worktree")
	if d.cancel.Clicked(gtx) {
		d.dialog.Dismiss(gtx)
	}
	if (d.create.Clicked(gtx) || submitted) && ready {
		d.submit(e, p, name, mode, ref.Name)
		d.dialog.Dismiss(gtx)
	}
	d.dialog.Layout(gtx, th.Theme, i18n.T("New worktree"),
		func(gtx layout.Context) layout.Dimensions {
			// the dialog takes the keyboard as it opens; the field takes it from there
			if d.dialog.Open && !d.focused && !gtx.Focused(&d.name.Editor) && d.name.Editor.Len() == 0 {
				d.name.Focus(gtx)
			} else if gtx.Focused(&d.name.Editor) {
				d.focused = true
			}
			rows := d.rows(e, name, mode, ref, refs)
			children := make([]layout.FlexChild, 0, 2*len(rows))
			for index, row := range rows {
				if index > 0 {
					children = append(children, layout.Rigid(layout.Spacer{Height: th.Sp.S3}.Layout))
				}
				children = append(children, layout.Rigid(row))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		},
		func(gtx layout.Context) layout.Dimensions { return d.cancel.Layout(gtx, th.Theme) },
		func(gtx layout.Context) layout.Dimensions {
			if !ready {
				gtx = gtx.Disabled()
			}
			return d.create.Layout(gtx, th.Theme)
		},
	)
	if d.dialog.Closed() {
		d.project = protocol.ProjectInfo{}
	}
}

func (d *createDialog) rows(e *env.Env, name, mode string, ref protocol.GitRef, refs []protocol.GitRef) []layout.Widget {
	th := e.Theme
	caption := func(text string, ink colorPick) layout.Widget {
		return kit.Text(th.Theme, th.T.Caption, ink(th), text)
	}
	shown := name
	if shown == "" {
		shown = "<name>"
	}
	// the folder by its last steps, which is what tells one worktree from another
	folder := "…/worktrees/" + d.project.Name + "/" + shown
	var where string
	switch mode {
	case protocol.WorktreeExistingBranch:
		where = i18n.Tf("Folder %s, on %s as it is", folder, orName(ref.Name))
	case protocol.WorktreeDetached:
		where = i18n.Tf("Folder %s, detached at %s", folder, orName(ref.Name))
	default:
		where = i18n.Tf("Branch ryoni/%s, folder %s", shown, folder)
	}
	d.name.Label, d.name.Placeholder, d.name.Mono = i18n.T("Name"), "fix-footer", true
	d.name.Error = ""
	if name != "" && !worktreeName.MatchString(name) {
		d.name.Error = i18n.T("Letters, digits, dots, dashes and underscores, starting with a letter or digit.")
	}
	label := i18n.T("Start from")
	if mode == protocol.WorktreeExistingBranch {
		label = i18n.T("Branch")
	}
	options := make([]look.SelectOption, len(refs))
	for index, candidate := range refs {
		options[index] = look.SelectOption{Label: candidate.Name, Detail: refDetail(candidate)}
	}
	d.mode.Labels = []string{i18n.T("New branch"), i18n.T("Existing branch"), i18n.T("Detached")}
	note := map[string]string{
		protocol.WorktreeNewBranch:      i18n.T("A new branch keeps the worktree's commits when you forget the folder."),
		protocol.WorktreeExistingBranch: i18n.T("A branch can be checked out in one checkout at a time; the ones listed are free."),
		protocol.WorktreeDetached:       i18n.T("A detached worktree has no branch, so its commits are lost if you forget it."),
	}[mode]
	d.copyEnv.Label = i18n.T("Copy environment files")
	rows := []layout.Widget{
		func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return d.name.Layout(gtx, th.Theme) }),
				layout.Rigid(layout.Spacer{Height: 4}.Layout),
				layout.Rigid(caption(where, func(th *look.Theme) color.NRGBA { return th.R.Fg3 })),
			)
		},
		func(gtx layout.Context) layout.Dimensions {
			if len(refs) == 0 {
				text := i18n.T("Reading the branches")
				if d.branches != nil {
					text = i18n.T("Every local branch is checked out already. Pick New branch or Detached.")
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(caption(label, func(th *look.Theme) color.NRGBA { return th.R.Fg3 })),
					layout.Rigid(layout.Spacer{Height: 4}.Layout),
					layout.Rigid(caption(text, func(th *look.Theme) color.NRGBA { return th.R.Fg2 })),
				)
			}
			d.from.Label, d.from.Searched = label, len(refs) > 8
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			dimensions := d.from.LayoutOptions(gtx, th, e.Overlays, options, min(d.fromAt, len(options)-1))
			if index, changed := d.from.Changed(); changed {
				d.fromAt = index
			}
			return dimensions
		},
		func(gtx layout.Context) layout.Dimensions {
			before := d.mode.Selected
			dimensions := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return d.mode.Layout(gtx, th.Theme)
				}),
				layout.Rigid(layout.Spacer{Height: 4}.Layout),
				layout.Rigid(caption(note, func(th *look.Theme) color.NRGBA { return th.R.Fg3 })),
			)
			if _, changed := d.mode.Changed(); changed && before != d.mode.Selected {
				d.fromAt = 0
				if mode := worktreeModes[d.mode.Selected]; mode != protocol.WorktreeExistingBranch {
					main := ""
					for _, worktree := range e.Snapshot().Worktrees[d.project.ID] {
						if worktree.Main {
							main = worktree.Branch
						}
					}
					for index, candidate := range d.choices() {
						if candidate.Name == main {
							d.fromAt = index
						}
					}
				}
			}
			return dimensions
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return d.copyEnv.Layout(gtx, th.Theme) }),
				layout.Rigid(caption(i18n.T(".env, .env.* and .envrc that the main checkout keeps out of Git."), func(th *look.Theme) color.NRGBA { return th.R.Fg3 })),
			)
		},
		caption(i18n.T("Uncommitted changes in this checkout are not copied."), func(th *look.Theme) color.NRGBA { return th.R.Fg2 }),
	}
	return rows
}

type colorPick func(th *look.Theme) color.NRGBA

func orName(name string) string {
	if name == "" {
		return "…"
	}
	return name
}

// what a ref's row in the select says beside its name
func refDetail(ref protocol.GitRef) string {
	switch {
	case ref.Worktree != "":
		return i18n.Tf("checked out in %s", filepath.Base(ref.Worktree))
	case ref.Kind == protocol.RefRemote:
		return i18n.T("remote")
	case ref.Ahead > 0 && ref.Behind > 0:
		return i18n.Tf("%d ahead, %d behind", ref.Ahead, ref.Behind)
	case ref.Ahead > 0:
		return i18n.Tf("%d ahead", ref.Ahead)
	case ref.Behind > 0:
		return i18n.Tf("%d behind", ref.Behind)
	}
	return ""
}

func (d *createDialog) submit(e *env.Env, p *pageState, name, mode, ref string) {
	params := protocol.WorktreeCreateParams{Project: d.project.ID, Name: name, Mode: mode, CopyEnv: d.copyEnv.Value}
	branch := "ryoni/" + name
	switch mode {
	case protocol.WorktreeExistingBranch:
		params.Branch, branch = ref, ref
	case protocol.WorktreeDetached:
		params.Base, branch = ref, i18n.Tf("detached at %s", ref)
	default:
		params.Base = ref
	}
	project := d.project.ID
	pending := pendingWorktree{project: project, name: name, branch: branch, folder: d.folder(name)}
	p.pending = append(p.pending, pending)
	var created protocol.WorktreeInfo
	e.Call(protocol.MWorktreesCreate, params, &created, func(err error) {
		for index, candidate := range p.pending {
			if candidate == pending {
				p.pending = append(p.pending[:index], p.pending[index+1:]...)
				break
			}
		}
		if err != nil {
			e.Notify(err.Error())
			return
		}
		e.Notify(i18n.Tf("The worktree %s is ready.", created.Name))
		p.loadWorktrees(e, project)
		p.checkouts.forget()
	})
}

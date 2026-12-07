package conn

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"ryoku-i18n"

	"ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/protocol"
	onid "ryoku/oni/client"
	"ryoku/oni/wire"
)

// Work maps Ryoni's work methods (protocol/work.go) onto onid's work ops
// while onid answers and serves them: the projects the person added, their
// checkouts, branches, changes and commits, read from the person's own
// repositories. It rides the chats link's command connection, so it asks
// nothing of onid while Oni is off, and it never polls: a page asks when it
// is shown or after an action. An onid that does not know work.* (an older
// one, or the Oni demo) leaves Work to the preview daemon.
type Work struct {
	chats *Chats
	store *state.Store

	mu sync.Mutex
	// probed is the command connection work.* was tried on, served what it said
	probed *onid.Conn
	served bool
}

// NewWork makes the mapping over a chats link.
func NewWork(chats *Chats, store *state.Store) *Work {
	return &Work{chats: chats, store: store}
}

// workMethods are the methods Work answers for onid.
var workMethods = map[string]bool{
	protocol.MProjectsList: true, protocol.MProjectsAdd: true, protocol.MProjectsRemove: true, protocol.MProjectsWatch: true,
	protocol.MWorktreesList: true, protocol.MWorktreesCreate: true, protocol.MWorktreesRemove: true, protocol.MWorktreesLocate: true,
	protocol.MGitStatus: true, protocol.MGitDiff: true, protocol.MGitLog: true, protocol.MGitBranches: true, protocol.MGitCheckout: true,
}

// IsWork reports whether method is one Work can answer.
func IsWork(method string) bool { return workMethods[method] }

func (c *Chats) commandConn() *onid.Conn {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.live {
		return nil
	}
	return c.cmd
}

// Serves reports whether onid answers method now. The first work call on a
// connection asks onid for its projects, which says whether it serves
// work.* at all; when it stops answering, onid's projects leave the store.
func (w *Work) Serves(ctx context.Context, method string) bool {
	if !workMethods[method] {
		return false
	}
	cmd := w.chats.commandConn()
	if cmd == nil {
		if w.store.WorkLive() {
			w.store.SetWork(false, nil)
		}
		return false
	}
	w.mu.Lock()
	known := w.probed == cmd
	served := w.served
	w.mu.Unlock()
	if known {
		return served
	}
	list, err := w.projects(ctx, cmd)
	var refused *wire.Error
	served = !(errors.As(err, &refused) && refused.Code == wire.CodeUnsupported)
	w.mu.Lock()
	w.probed, w.served = cmd, served
	w.mu.Unlock()
	if err == nil {
		w.store.SetWork(true, list)
	} else if !served && w.store.WorkLive() {
		w.store.SetWork(false, nil)
	}
	return served
}

func (w *Work) command(ctx context.Context, op string, args, result any) error {
	cmd := w.chats.commandConn()
	if cmd == nil {
		return wire.NewError(wire.CodeUnavailable, i18n.T("Oni does not answer, so your projects cannot be read now."))
	}
	return cmd.Call(ctx, op, args, result)
}

// projects reads onid's projects as Ryoni's.
func (w *Work) projects(ctx context.Context, cmd *onid.Conn) ([]protocol.ProjectInfo, error) {
	var result wire.WorkProjectsResult
	if err := cmd.Call(ctx, wire.OpWorkProjects, wire.Empty{}, &result); err != nil {
		return nil, err
	}
	list := make([]protocol.ProjectInfo, len(result.Projects))
	for index, project := range result.Projects {
		list[index] = projectInfo(project)
	}
	return list, nil
}

func projectInfo(project wire.WorkProject) protocol.ProjectInfo {
	return protocol.ProjectInfo{
		ID: project.ID, Name: project.Name, Root: project.Root, Git: project.Git && !project.Missing,
		Branch: project.Branch, Created: project.Created, Activity: project.Created,
	}
}

// refresh reads the projects again after one was added or forgotten.
func (w *Work) refresh(ctx context.Context) error {
	cmd := w.chats.commandConn()
	if cmd == nil {
		return nil
	}
	list, err := w.projects(ctx, cmd)
	if err != nil {
		return err
	}
	w.store.SetWork(true, list)
	return nil
}

// Call runs one work method on onid.
func (w *Work) Call(ctx context.Context, method string, params, result any) error {
	switch method {
	case protocol.MProjectsList:
		cmd := w.chats.commandConn()
		if cmd == nil {
			return wire.NewError(wire.CodeUnavailable, i18n.T("Oni does not answer, so your projects cannot be read now."))
		}
		list, err := w.projects(ctx, cmd)
		if err != nil {
			return err
		}
		w.store.SetWork(true, list)
		return deliver(result, protocol.ProjectsResult{Projects: list})
	case protocol.MProjectsAdd:
		var p protocol.ProjectAddParams
		recast(params, &p)
		var project wire.WorkProject
		if err := w.command(ctx, wire.OpWorkProjectAdd, wire.WorkProjectAddArgs{Path: expandHome(p.Path), Name: p.Name}, &project); err != nil {
			return err
		}
		return errors.Join(w.refresh(ctx), deliver(result, projectInfo(project)))
	case protocol.MProjectsRemove:
		var p protocol.ProjectRef
		recast(params, &p)
		if err := w.command(ctx, wire.OpWorkProjectRemove, wire.WorkProjectRef{Project: p.Project}, nil); err != nil {
			return err
		}
		return errors.Join(w.refresh(ctx), deliver(result, protocol.Empty{}))
	case protocol.MProjectsWatch:
		// onid sends no git events; the pages ask again when they are shown
		return deliver(result, protocol.Empty{})
	case protocol.MWorktreesList:
		var p protocol.ProjectRef
		recast(params, &p)
		var out wire.WorkCheckoutsResult
		if err := w.command(ctx, wire.OpWorkCheckouts, wire.WorkProjectRef{Project: p.Project}, &out); err != nil {
			return err
		}
		return deliver(result, out)
	case protocol.MWorktreesCreate:
		var p protocol.WorktreeCreateParams
		recast(params, &p)
		args := wire.WorkWorktreeCreateArgs{Project: p.Project, Name: p.Name, Mode: p.Mode, Branch: p.Branch, Base: p.Base, CopyEnv: p.CopyEnv}
		var out wire.WorkWorktreeCreated
		if err := w.command(ctx, wire.OpWorkWorktreeCreate, args, &out); err != nil {
			return err
		}
		return deliver(result, out.Worktree)
	case protocol.MWorktreesRemove:
		var p protocol.WorktreeRemoveParams
		recast(params, &p)
		if p.DeleteBranch {
			return wire.NewError(wire.CodeUnsupported, i18n.T("Oni keeps a worktree's branch when it removes the worktree; delete the branch in a terminal."))
		}
		if err := w.command(ctx, wire.OpWorkWorktreeRemove, wire.WorkWorktreeRemoveArgs{Path: p.Path, Force: p.Force}, nil); err != nil {
			return err
		}
		return deliver(result, protocol.Empty{})
	case protocol.MWorktreesLocate:
		var p protocol.WorktreeRef
		recast(params, &p)
		located, err := w.locate(ctx, p.Path)
		if err != nil {
			return err
		}
		return deliver(result, located)
	case protocol.MGitStatus:
		var p protocol.GitStatusParams
		recast(params, &p)
		var out wire.WorkStatusResult
		if err := w.command(ctx, wire.OpWorkStatus, wire.WorkStatusArgs{Path: p.Path, Base: p.Base}, &out); err != nil {
			return err
		}
		return deliver(result, out)
	case protocol.MGitDiff:
		var p protocol.DiffParams
		recast(params, &p)
		args := wire.WorkDiffArgs{Path: p.Worktree, File: p.Path}
		switch p.Mode {
		case protocol.DiffWorking, protocol.DiffStaged, "":
		case protocol.DiffBase:
			args.Base = p.From
		default:
			return wire.NewError(wire.CodeUnsupported, i18n.T("Oni shows a file's uncommitted changes, or its changes since a base."))
		}
		var out wire.WorkFileDiff
		if err := w.command(ctx, wire.OpWorkDiff, args, &out); err != nil {
			return err
		}
		var file protocol.FileDiff
		recast(out, &file)
		return deliver(result, protocol.DiffResult{Files: []protocol.FileDiff{file}, Truncated: out.Truncated})
	case protocol.MGitLog:
		var p protocol.GitLogParams
		recast(params, &p)
		path := p.Worktree
		if path == "" {
			path = w.root(p.Project)
		}
		limit := p.Limit
		if limit > wire.WorkLogMax {
			limit = wire.WorkLogMax
		}
		var out wire.WorkLogResult
		if err := w.command(ctx, wire.OpWorkLog, wire.WorkLogArgs{Path: path, Limit: limit}, &out); err != nil {
			return err
		}
		return deliver(result, out)
	case protocol.MGitBranches:
		var p protocol.GitBranchesParams
		recast(params, &p)
		var out wire.WorkBranchesResult
		args := wire.WorkBranchesArgs{Path: p.Path, Project: p.Project, Remote: p.Remote, Query: p.Query}
		if err := w.command(ctx, wire.OpWorkBranches, args, &out); err != nil {
			return err
		}
		return deliver(result, out)
	case protocol.MGitCheckout:
		var p protocol.GitRefParams
		recast(params, &p)
		if p.Path == "" {
			return wire.NewError(wire.CodeInvalid, i18n.T("Name the checkout to switch."))
		}
		if err := w.command(ctx, wire.OpWorkSwitch, wire.WorkSwitchArgs{Path: p.Path, Branch: p.Ref, Create: p.Create}, nil); err != nil {
			return err
		}
		return deliver(result, protocol.GitOpResult{OK: true})
	}
	return wire.NewError(wire.CodeUnsupported, i18n.T("Oni does not offer this for your projects."))
}

// root is a project's main checkout, as the store has it.
func (w *Work) root(project string) string {
	for _, info := range w.store.Snapshot().Projects {
		if info.ID == project {
			return info.Root
		}
	}
	return ""
}

// locate finds the project and checkout holding folder: the deepest
// checkout of any project that contains it.
func (w *Work) locate(ctx context.Context, folder string) (protocol.WorktreeLocateResult, error) {
	folder = filepath.Clean(expandHome(folder))
	var projects wire.WorkProjectsResult
	if err := w.command(ctx, wire.OpWorkProjects, wire.Empty{}, &projects); err != nil {
		return protocol.WorktreeLocateResult{}, err
	}
	var best protocol.WorktreeLocateResult
	for _, project := range projects.Projects {
		if project.Missing {
			continue
		}
		var out wire.WorkCheckoutsResult
		if err := w.command(ctx, wire.OpWorkCheckouts, wire.WorkProjectRef{Project: project.ID}, &out); err != nil {
			continue
		}
		for _, checkout := range out.Worktrees {
			if !inside(folder, checkout.Path) || len(checkout.Path) <= len(best.Worktree.Path) {
				continue
			}
			best.Project = projectInfo(project)
			recast(checkout, &best.Worktree)
			best.Worktrees = nil
			recast(out.Worktrees, &best.Worktrees)
		}
	}
	if best.Worktree.Path == "" {
		return best, wire.NewError(wire.CodeNotFound, i18n.Tf("%s is not in a project you added to Work.", folder))
	}
	return best, nil
}

func inside(folder, root string) bool {
	root = filepath.Clean(root)
	return folder == root || strings.HasPrefix(folder, root+string(filepath.Separator))
}

// a typed folder may start with ~, which onid, wanting a full path, does not read
func expandHome(path string) string {
	path = strings.TrimSpace(path)
	if path == "~" || strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, strings.TrimPrefix(path, "~"))
		}
	}
	return path
}

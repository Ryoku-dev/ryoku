package control

import (
	"path/filepath"

	"ryoku/oni/internal/git"
	"ryoku/oni/internal/opmux"
	"ryoku/oni/internal/paths"
	"ryoku/oni/wire"
)

// The work ops that change a repository or the project list are kept in
// the request log; the reads are not.
func init() {
	for _, op := range []string{
		wire.OpWorkProjectAdd, wire.OpWorkProjectRemove,
		wire.OpWorkWorktreeCreate, wire.OpWorkWorktreeRemove, wire.OpWorkSwitch,
	} {
		recorded[op] = true
	}
}

// workProjects is the file the work projects are kept in.
func workProjects() string { return filepath.Join(paths.State(), "work-projects.json") }

// workTrees is the folder new worktrees are made under.
func workTrees() string { return filepath.Join(paths.Data(), "worktrees") }

// registerWork hangs the work ops on the mux. They are the person's: a
// caller in a harness session or a shield is refused even on the admin
// side.
func (d *daemon) registerWork() {
	s := &git.Service{State: workProjects(), Worktrees: workTrees(), Chats: d.workChats}
	handle := func(op string, fn opmux.Handler) {
		d.mux.Handle(op, func(c opmux.Call) (any, error) {
			if who := c.Requester(); who.Shielded || who.Session != "" {
				return nil, wire.NewError(wire.CodeDenied, "A harness cannot change the person's projects or checkouts.")
			}
			return fn(c)
		})
	}
	handle(wire.OpWorkProjects, func(c opmux.Call) (any, error) {
		if err := c.Decode(&wire.Empty{}); err != nil {
			return nil, err
		}
		return s.Projects(c.Context())
	})
	handle(wire.OpWorkProjectAdd, func(c opmux.Call) (any, error) {
		var args wire.WorkProjectAddArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return s.AddProject(c.Context(), args)
	})
	handle(wire.OpWorkProjectRemove, func(c opmux.Call) (any, error) {
		var args wire.WorkProjectRef
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return wire.Empty{}, s.RemoveProject(args)
	})
	handle(wire.OpWorkCheckouts, func(c opmux.Call) (any, error) {
		var args wire.WorkProjectRef
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return s.Checkouts(c.Context(), args)
	})
	handle(wire.OpWorkWorktreeCreate, func(c opmux.Call) (any, error) {
		var args wire.WorkWorktreeCreateArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return s.CreateWorktree(c.Context(), args)
	})
	handle(wire.OpWorkWorktreeRemove, func(c opmux.Call) (any, error) {
		var args wire.WorkWorktreeRemoveArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return wire.Empty{}, s.RemoveWorktree(c.Context(), args)
	})
	handle(wire.OpWorkBranches, func(c opmux.Call) (any, error) {
		var args wire.WorkBranchesArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return s.Branches(c.Context(), args)
	})
	handle(wire.OpWorkSwitch, func(c opmux.Call) (any, error) {
		var args wire.WorkSwitchArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return s.Switch(c.Context(), args)
	})
	handle(wire.OpWorkStatus, func(c opmux.Call) (any, error) {
		var args wire.WorkStatusArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return s.Status(c.Context(), args)
	})
	handle(wire.OpWorkDiff, func(c opmux.Call) (any, error) {
		var args wire.WorkDiffArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return s.Diff(c.Context(), args)
	})
	handle(wire.OpWorkLog, func(c opmux.Call) (any, error) {
		var args wire.WorkLogArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return s.Log(c.Context(), args)
	})
}

// workChats are the agent chats onid hosts, with their folders: an Ask
// chat works in Oni's own scratch folder, never a checkout.
func (d *daemon) workChats() []git.Chat {
	if d.chats == nil {
		return nil
	}
	list, err := d.chats.List(wire.ChatListArgs{Kind: wire.ChatKindAgent, Limit: 500})
	if err != nil {
		return nil
	}
	out := make([]git.Chat, 0, len(list.Sessions))
	for _, c := range list.Sessions {
		out = append(out, git.Chat{ID: c.ID, Title: c.Title, Cwd: c.Cwd, State: c.State})
	}
	return out
}

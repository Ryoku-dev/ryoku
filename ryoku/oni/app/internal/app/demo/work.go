package demo

import (
	"encoding/json"
	"strings"

	"ryoku/oni/app/internal/protocol"
)

// callWork answers the Work calls the preview grew for onid's work ops: a
// worktree's branches, and the project and worktree holding a folder.
func (s *server) callWork(method string, raw json.RawMessage) (any, bool, error) {
	switch method {
	case protocol.MGitBranches:
		var params protocol.GitBranchesParams
		if err := decode(raw, &params); err != nil {
			return nil, true, err
		}
		return s.branches(params), true, nil
	case protocol.MWorktreesLocate:
		var params protocol.WorktreeRef
		if err := decode(raw, &params); err != nil {
			return nil, true, err
		}
		result, ok := s.locate(params.Path)
		if !ok {
			return nil, true, notFound("worktree")
		}
		return result, true, nil
	}
	return nil, false, nil
}

func (s *server) branches(params protocol.GitBranchesParams) protocol.GitBranchesResult {
	project, current := params.Project, ""
	if params.Path != "" {
		worktree := s.worktree(params.Path)
		project, current = worktree.Project, worktree.Branch
	}
	refs := append([]protocol.GitRef(nil), s.data.logs[project].Refs...)
	if project == demoProjectHyperion {
		refs = append(refs,
			protocol.GitRef{Name: "ryoni/docs-refresh", Kind: protocol.RefBranch, Target: "f5docs", Worktree: demoLockedWorktree},
			protocol.GitRef{Name: "feature/lockfile", Kind: protocol.RefBranch, Target: "a1lock", Upstream: "origin/feature/lockfile", Ahead: 2},
			protocol.GitRef{Name: "feature/ci-cache", Kind: protocol.RefBranch, Target: "a2cache"},
		)
	}
	var result protocol.GitBranchesResult
	query := strings.ToLower(params.Query)
	for _, ref := range refs {
		switch ref.Kind {
		case protocol.RefBranch:
		case protocol.RefRemote:
			if !params.Remote {
				continue
			}
		default:
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(ref.Name), query) {
			continue
		}
		ref.Current = ref.Kind == protocol.RefBranch && ref.Name == current
		result.Branches = append(result.Branches, ref)
	}
	return result
}

// locate finds the deepest worktree holding path.
func (s *server) locate(path string) (protocol.WorktreeLocateResult, bool) {
	var best protocol.WorktreeInfo
	for _, result := range s.data.worktrees {
		for _, worktree := range result.Worktrees {
			inside := path == worktree.Path || strings.HasPrefix(path, strings.TrimSuffix(worktree.Path, "/")+"/")
			if inside && len(worktree.Path) > len(best.Path) {
				best = worktree
			}
		}
	}
	if best.Path == "" {
		return protocol.WorktreeLocateResult{}, false
	}
	result := protocol.WorktreeLocateResult{Worktree: best, Worktrees: s.data.worktrees[best.Project].Worktrees}
	for _, project := range s.data.snapshot.Projects {
		if project.ID == best.Project {
			result.Project = project
		}
	}
	return result, true
}

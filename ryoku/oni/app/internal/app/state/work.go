package state

import "ryoku/oni/app/internal/protocol"

// Work is the person's Git projects as onid reads them. The transport that
// maps Ryoni's work methods onto onid (conn.Chats) hands them to the store
// with the calls below; while onid answers they stand in place of the
// preview daemon's sample projects, and when it stops the samples return.

type workState struct {
	live      bool
	projects  []protocol.ProjectInfo
	worktrees map[string][]protocol.WorktreeInfo
}

// snapshotLocked puts onid's projects in place of the preview's while it
// answers, each counting the worktrees and chats read for it so far. What
// Ryoni keeps of a project itself (its settings, such as where its memory
// goes, and what needs the reader) stays with the preview's project of the
// same id.
func (w *workState) snapshotLocked(result *Snapshot, preview []protocol.ProjectInfo) {
	if !w.live {
		return
	}
	own := make(map[string]protocol.ProjectInfo, len(preview))
	for _, project := range preview {
		own[project.ID] = project
	}
	result.Projects = make([]protocol.ProjectInfo, len(w.projects))
	for index, project := range w.projects {
		if kept, ok := own[project.ID]; ok {
			project.Settings, project.Attention, project.Tasks = kept.Settings, kept.Attention, kept.Tasks
		}
		if trees, ok := w.worktrees[project.ID]; ok {
			project.Worktrees, project.Sessions = len(trees), 0
			for _, tree := range trees {
				project.Sessions += len(tree.Sessions)
			}
		}
		result.Projects[index] = project
	}
	result.Worktrees = cloneWorktreeMap(w.worktrees)
}

func (w *workState) setWorktreesLocked(result protocol.WorktreesResult) {
	if w.worktrees == nil {
		w.worktrees = make(map[string][]protocol.WorktreeInfo)
	}
	w.worktrees[result.Project] = cloneWorktrees(result.Worktrees)
}

// SetWork says whether onid answers for Work and, when it does, replaces
// its projects with list; a project no longer listed loses its worktrees.
func (s *Store) SetWork(live bool, list []protocol.ProjectInfo) {
	s.mu.Lock()
	s.work.live = live
	s.work.projects = cloneProjects(list)
	if !live {
		s.work.worktrees = nil
	} else if s.work.worktrees != nil {
		kept := make(map[string]bool, len(list))
		for _, project := range list {
			kept[project.ID] = true
		}
		for id := range s.work.worktrees {
			if !kept[id] {
				delete(s.work.worktrees, id)
			}
		}
	}
	invalidate := s.changedLocked()
	s.mu.Unlock()
	if invalidate != nil {
		invalidate()
	}
}

// WorkLive reports whether onid answers for Work.
func (s *Store) WorkLive() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.work.live
}

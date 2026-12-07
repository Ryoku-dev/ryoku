package projects

import (
	"testing"

	"ryoku/oni/app/internal/protocol"
)

// links made before Work had its four tabs still land somewhere sensible
func TestOldViewNamesLandOnTheNearestTab(t *testing.T) {
	for view, want := range map[string]string{"graph": TabHistory, "tasks": TabOverview, "activity": TabOverview, "": TabOverview, "changes": TabChanges, "settings": TabSettings} {
		if got := viewOf(view); got != want {
			t.Errorf("view %q lands on %q, want %q", view, got, want)
		}
	}
}

// only a worktree with nothing to lose is ever offered for removal
func TestOnlyACleanChatFreeWorktreeCanBeSafeToRemove(t *testing.T) {
	clean := protocol.WorktreeInfo{Path: "/w/a", Branch: "ryoni/a", Status: &protocol.WorktreeStatus{}}
	cases := map[string]func(w *protocol.WorktreeInfo){
		"main":        func(w *protocol.WorktreeInfo) { w.Main = true },
		"locked":      func(w *protocol.WorktreeInfo) { w.Locked = true },
		"a chat":      func(w *protocol.WorktreeInfo) { w.Sessions = []string{"c"} },
		"changes":     func(w *protocol.WorktreeInfo) { w.Status = &protocol.WorktreeStatus{Changed: 1} },
		"untracked":   func(w *protocol.WorktreeInfo) { w.Status = &protocol.WorktreeStatus{Untracked: 1} },
		"unread":      func(w *protocol.WorktreeInfo) { w.Status = nil },
		"the base":    func(w *protocol.WorktreeInfo) { w.Branch = "main" },
		"no branch":   func(w *protocol.WorktreeInfo) { w.Detached = true },
		"folder gone": func(w *protocol.WorktreeInfo) { w.Missing = true },
	}
	if !candidate(clean, "main") {
		t.Fatal("a clean worktree with no chat is not even asked about")
	}
	for name, change := range cases {
		worktree := clean
		change(&worktree)
		if candidate(worktree, "main") {
			t.Errorf("a worktree with %s could be offered for removal", name)
		}
	}
	var view checkoutsView
	if view.safe(clean, "main") {
		t.Error("a worktree whose commits were never compared with the base is called safe")
	}
}

// an existing branch is offered only while no checkout holds it
func TestExistingBranchOffersOnlyFreeLocalBranches(t *testing.T) {
	d := createDialog{branches: []protocol.GitRef{
		{Name: "main", Kind: protocol.RefBranch, Worktree: "/w/main"},
		{Name: "topic", Kind: protocol.RefBranch},
		{Name: "origin/dev", Kind: protocol.RefRemote},
	}}
	d.mode.Selected = 1
	choices := d.choices()
	if len(choices) != 1 || choices[0].Name != "topic" {
		t.Fatalf("existing-branch offers %+v", choices)
	}
	d.mode.Selected = 0
	if len(d.choices()) != 3 {
		t.Fatal("a new branch cannot start from every branch")
	}
}

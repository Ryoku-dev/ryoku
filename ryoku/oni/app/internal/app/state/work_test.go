package state

import (
	"testing"

	"ryoku/oni/app/internal/protocol"
)

// while onid answers for Work its projects are shown, keeping what Ryoni
// holds of a project of the same id, and the samples return when it stops
func TestWorkProjectsStandInForThePreviewsWhileOnidAnswers(t *testing.T) {
	store := New(nil)
	store.ApplySnapshot(protocol.Snapshot{Projects: []protocol.ProjectInfo{
		{ID: "hyperion", Name: "sample", Settings: protocol.ProjectSettings{Memory: protocol.ProjectMemoryKept}},
		{ID: "only-sample", Name: "only sample"},
	}})
	store.SetWork(true, []protocol.ProjectInfo{{ID: "hyperion", Name: "hyperion", Root: "/w/h"}})
	store.SetWorktrees(protocol.WorktreesResult{Project: "hyperion", Worktrees: []protocol.WorktreeInfo{{Path: "/w/h", Main: true, Sessions: []string{"a", "b"}}}})
	snapshot := store.Snapshot()
	if len(snapshot.Projects) != 1 || snapshot.Projects[0].Root != "/w/h" || snapshot.Projects[0].Worktrees != 1 || snapshot.Projects[0].Sessions != 2 {
		t.Fatalf("live projects %+v", snapshot.Projects)
	}
	if snapshot.Projects[0].Settings.Memory != protocol.ProjectMemoryKept {
		t.Error("the project's own memory setting was lost under onid's project")
	}
	store.SetWork(false, nil)
	snapshot = store.Snapshot()
	if len(snapshot.Projects) != 2 || snapshot.WorkLive || len(snapshot.Worktrees["hyperion"]) != 0 {
		t.Fatalf("after onid stopped: %+v %+v", snapshot.Projects, snapshot.Worktrees)
	}
}

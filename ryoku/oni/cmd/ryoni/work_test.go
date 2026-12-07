package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"ryoku/oni/wire"
)

// Each work verb sends its one op on the admin side, naming the current
// folder when none is given and making a named one absolute, and prints
// the result as one line.
func TestWorkVerbs(t *testing.T) {
	cwd := t.TempDir()
	checkout := wire.WorkCheckout{Path: cwd, Project: "p1", Name: "w", Branch: "main"}
	for _, tc := range []verbCase{
		{args: []string{"work", "projects"}, op: wire.OpWorkProjects, want: wire.Empty{}, result: wire.WorkProjectsResult{Projects: []wire.WorkProject{{ID: "p1", Name: "site", Root: cwd, Git: true}}}},
		{args: []string{"work", "add"}, op: wire.OpWorkProjectAdd, want: wire.WorkProjectAddArgs{Path: cwd}, result: wire.WorkProject{ID: "p1"}},
		{args: []string{"work", "add", "sub", "--name=Site"}, op: wire.OpWorkProjectAdd, want: wire.WorkProjectAddArgs{Path: filepath.Join(cwd, "sub"), Name: "Site"}, result: wire.WorkProject{ID: "p1"}},
		{args: []string{"work", "forget", "p1"}, op: wire.OpWorkProjectRemove, want: wire.WorkProjectRef{Project: "p1"}, result: wire.Empty{}},
		{args: []string{"work", "checkouts", "p1"}, op: wire.OpWorkCheckouts, want: wire.WorkProjectRef{Project: "p1"}, result: wire.WorkCheckoutsResult{Project: "p1", Worktrees: []wire.WorkCheckout{checkout}}},
		{args: []string{"work", "new", "p1", "fix", "--base=origin/main", "--copy-env"}, op: wire.OpWorkWorktreeCreate,
			want: wire.WorkWorktreeCreateArgs{Project: "p1", Name: "fix", Base: "origin/main", CopyEnv: true}, result: wire.WorkWorktreeCreated{Worktree: checkout, Copied: []string{".env"}}},
		{args: []string{"work", "new", "p1", "fix", "--mode=existing-branch", "--branch=origin/fix"}, op: wire.OpWorkWorktreeCreate,
			want: wire.WorkWorktreeCreateArgs{Project: "p1", Name: "fix", Mode: wire.WorkWorktreeExistingBranch, Branch: "origin/fix"}, result: wire.WorkWorktreeCreated{Worktree: checkout}},
		{args: []string{"work", "new", "p1", "fix", "--branch=topic/fix"}, op: wire.OpWorkWorktreeCreate,
			want: wire.WorkWorktreeCreateArgs{Project: "p1", Name: "fix", Branch: "topic/fix"}, result: wire.WorkWorktreeCreated{Worktree: checkout}},
		{args: []string{"work", "remove", "/w/fix", "--force"}, op: wire.OpWorkWorktreeRemove, want: wire.WorkWorktreeRemoveArgs{Path: "/w/fix", Force: true}, result: wire.Empty{}},
		{args: []string{"work", "branches", "--remote", "--query=feat"}, op: wire.OpWorkBranches, want: wire.WorkBranchesArgs{Path: cwd, Remote: true, Query: "feat"},
			result: wire.WorkBranchesResult{Branches: []wire.WorkBranch{{Name: "origin/feature", Kind: wire.WorkRefRemote, Target: "abc"}}}},
		{args: []string{"work", "branches", "--project=p1"}, op: wire.OpWorkBranches, want: wire.WorkBranchesArgs{Project: "p1"}, result: wire.WorkBranchesResult{Branches: []wire.WorkBranch{}}},
		{args: []string{"work", "switch", "feature"}, op: wire.OpWorkSwitch, want: wire.WorkSwitchArgs{Path: cwd, Branch: "feature"}, result: checkout},
		{args: []string{"work", "switch", "topic", "--path=other", "--create"}, op: wire.OpWorkSwitch, want: wire.WorkSwitchArgs{Path: filepath.Join(cwd, "other"), Branch: "topic", Create: true}, result: checkout},
		{args: []string{"work", "status"}, op: wire.OpWorkStatus, want: wire.WorkStatusArgs{Path: cwd}, result: wire.WorkStatusResult{Path: cwd, Files: []wire.WorkFileChange{{Path: "a", Status: "M", Added: 1}}}},
		{args: []string{"work", "status", "/w/fix", "--base=main"}, op: wire.OpWorkStatus, want: wire.WorkStatusArgs{Path: "/w/fix", Base: "main"}, result: wire.WorkStatusResult{Path: "/w/fix", Files: []wire.WorkFileChange{}}},
		{args: []string{"work", "diff", "src/a.go"}, op: wire.OpWorkDiff, want: wire.WorkDiffArgs{Path: cwd, File: filepath.Join(cwd, "src", "a.go")}, result: wire.WorkFileDiff{Path: "src/a.go", Status: "M"}},
		{args: []string{"work", "diff", "src/a.go", "--path=/w/fix", "--base=main"}, op: wire.OpWorkDiff, want: wire.WorkDiffArgs{Path: "/w/fix", File: "src/a.go", Base: "main"}, result: wire.WorkFileDiff{Path: "src/a.go", Status: "A"}},
		{args: []string{"work", "log", "--limit=5"}, op: wire.OpWorkLog, want: wire.WorkLogArgs{Path: cwd, Limit: 5}, result: wire.WorkLogResult{Commits: []wire.WorkCommit{{Hash: "abc", Subject: "first"}}}},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			isolate(t)
			t.Chdir(cwd)
			f := newFakeOni(t, answer(map[string]any{tc.op: tc.result}))
			code, stdout, stderr := ryoni(t, "", tc.args...)
			if code != 0 {
				t.Fatalf("exit %d, stderr %q", code, stderr)
			}
			seen := f.seen()
			if len(seen) != 1 || seen[0].side != wire.SideAdmin || seen[0].req.Op != tc.op || !sameJSON(t, seen[0].req.Args, tc.want) {
				t.Fatalf("sent %+v", seen)
			}
			want, _ := json.Marshal(tc.result)
			if strings.TrimSuffix(stdout, "\n") != string(want) {
				t.Fatalf("printed %q, want %s", stdout, want)
			}
		})
	}
}

// Words a work verb does not take are refused before anything is sent.
func TestWorkVerbsRefuseWhatTheyDoNotTake(t *testing.T) {
	for _, args := range [][]string{
		{"work"},
		{"work", "merge"},
		{"work", "projects", "extra"},
		{"work", "add", "a", "b"},
		{"work", "forget"},
		{"work", "checkouts"},
		{"work", "new", "p1"},
		{"work", "new", "p1", "fix", "--copy-env=yes"},
		{"work", "new", "p1", "fix", "--mode"},
		{"work", "remove"},
		{"work", "remove", "/w", "--hard"},
		{"work", "branches", "a", "--project=p1"},
		{"work", "switch"},
		{"work", "switch", "a", "b"},
		{"work", "status", "--base"},
		{"work", "diff"},
		{"work", "log", "--limit=0"},
		{"work", "log", "--limit=many"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			isolate(t)
			f := newFakeOni(t, answer(map[string]any{}))
			if code, _, _ := ryoni(t, "", args...); code == 0 {
				t.Fatal("the verb was taken")
			}
			if n := len(f.seen()); n != 0 {
				t.Fatalf("%d requests were sent", n)
			}
		})
	}
}

func TestHelpNamesEveryWorkVerb(t *testing.T) {
	isolate(t)
	_, stdout, _ := ryoni(t, "", "help")
	for _, verb := range []string{"projects", "add", "forget", "checkouts", "new", "remove", "branches", "switch", "status", "diff", "log"} {
		if !strings.Contains(stdout, "ryoni work "+verb) {
			t.Errorf("help does not name work %s", verb)
		}
	}
}

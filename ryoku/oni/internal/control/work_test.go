package control

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"ryoku/oni/wire"
)

// workRepo makes a repository with one commit, using the git the machine
// has (found before home narrows PATH), and puts that git on the isolated
// PATH home leaves.
func workRepo(t *testing.T, git, h string) string {
	t.Helper()
	if err := os.Symlink(git, filepath.Join(h, "bin", "git")); err != nil {
		t.Fatal(err)
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "."}, {"commit", "-q", "-m", "first"}} {
		cmd := exec.Command(git, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=T", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=T", "GIT_COMMITTER_EMAIL=t@example.com")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	return dir
}

// The work ops are the person's: served on the admin side, kept in Oni's
// state and data folders, and refused to a caller in a harness session.
func TestWorkOpsServeThePersonsProjects(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed")
	}
	h := home(t, nil)
	dir := workRepo(t, git, h)
	start(t, nil)
	admin := dial(t, wire.SideAdmin)

	var p wire.WorkProject
	if err := do(t, admin, wire.OpWorkProjectAdd, wire.WorkProjectAddArgs{Path: dir}, &p); err != nil || p.Root != dir || p.Branch != "main" {
		t.Fatalf("add %+v %v", p, err)
	}
	if _, err := os.Stat(filepath.Join(h, "state", "ryoku", "oni", "work-projects.json")); err != nil {
		t.Fatalf("the project list is not in Oni's state folder: %v", err)
	}
	var made wire.WorkWorktreeCreated
	if err := do(t, admin, wire.OpWorkWorktreeCreate, wire.WorkWorktreeCreateArgs{Project: p.ID, Name: "w"}, &made); err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(h, "data", "ryoku", "oni", "worktrees", p.Name, "w"); made.Worktree.Path != want || made.Worktree.Branch != "ryoni/w" {
		t.Fatalf("made %+v, want it at %s", made.Worktree, want)
	}
	var list wire.WorkCheckoutsResult
	if err := do(t, admin, wire.OpWorkCheckouts, wire.WorkProjectRef{Project: p.ID}, &list); err != nil || len(list.Worktrees) != 2 || !list.Worktrees[0].Main {
		t.Fatalf("checkouts %+v %v", list, err)
	}
	if err := os.WriteFile(filepath.Join(made.Worktree.Path, "a.txt"), []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var st wire.WorkStatusResult
	if err := do(t, admin, wire.OpWorkStatus, wire.WorkStatusArgs{Path: made.Worktree.Path}, &st); err != nil || len(st.Files) != 1 || st.Files[0].Added != 1 || st.Files[0].Removed != 1 {
		t.Fatalf("status %+v %v", st, err)
	}
	err = do(t, admin, wire.OpWorkWorktreeRemove, wire.WorkWorktreeRemoveArgs{Path: dir, Force: true}, nil)
	wantCode(t, err, wire.CodeDenied)
	if !strings.Contains(err.Error(), "main checkout") {
		t.Fatalf("got %q", err)
	}

	reply := rawDial(t, wire.SideAdmin).request(t, wire.OpWorkProjects, `{}`, "some-session")
	if reply.OK || reply.Error.Code != wire.CodeDenied {
		t.Fatalf("a session's call: %+v", reply)
	}
	reply = rawDial(t, wire.SideAgent).request(t, wire.OpWorkStatus, `{"path":"`+dir+`"}`, "")
	if reply.OK || reply.Error.Code != wire.CodeDenied {
		t.Fatalf("work.status on the agent socket: %+v", reply)
	}
}

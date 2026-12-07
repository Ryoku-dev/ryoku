package conn

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/client"
	"ryoku/oni/app/internal/protocol"
	onid "ryoku/oni/client"
	"ryoku/oni/wire"
)

// realOnid builds the onid of this tree, starts it in a home of its own
// with Oni on, and points this process at it, as the desktop would. It
// returns the home's data folder.
func realOnid(t *testing.T) (data string) {
	t.Helper()
	if testing.Short() {
		t.Skip("building and running onid is not short")
	}
	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed")
	}
	goPath, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go is not installed")
	}
	module, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	root, err := os.MkdirTemp("", "onid-work-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	bin := filepath.Join(root, "bin")
	daemon := filepath.Join(bin, "onid")
	build := exec.Command(goPath, "build", "-o", daemon, "./cmd/onid")
	build.Dir = module
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building onid: %v\n%s", err, out)
	}
	if err := os.Symlink(gitPath, filepath.Join(bin, "git")); err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(root, "home")
	env := map[string]string{
		"HOME": home, "PATH": bin, "LANG": "C.UTF-8",
		"XDG_RUNTIME_DIR": filepath.Join(root, "run"),
		"XDG_CONFIG_HOME": filepath.Join(home, "config"), "XDG_DATA_HOME": filepath.Join(home, "data"),
		"XDG_STATE_HOME": filepath.Join(home, "state"), "XDG_CACHE_HOME": filepath.Join(home, "cache"),
		"WAYLAND_DISPLAY": "", "DBUS_SESSION_BUS_ADDRESS": "",
	}
	for _, name := range []string{"XDG_RUNTIME_DIR", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME"} {
		if err := os.MkdirAll(env[name], 0o700); err != nil {
			t.Fatal(err)
		}
	}
	writeJSON(t, filepath.Join(env["XDG_CONFIG_HOME"], "ryoku", "shell.json"), map[string]any{"oni": map[string]any{"on": true}})
	// the Gate's local servers point at a closed port, so nothing reaches a model server on the machine
	closed := "http://127.0.0.1:1/v1"
	writeJSON(t, filepath.Join(env["XDG_CONFIG_HOME"], "ryoku", "oni", "gate.json"), map[string]any{
		"localServers": []map[string]string{{"id": "llamacpp", "address": closed}, {"id": "llamacpp-9931", "address": closed}},
	})
	var environ []string
	for name, value := range env {
		t.Setenv(name, value)
		environ = append(environ, name+"="+value)
	}
	lifeline, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(daemon)
	cmd.Env = append(environ, "ONID_LIFELINE_FD=3")
	cmd.ExtraFiles = []*os.File{lifeline}
	var log strings.Builder
	cmd.Stdout, cmd.Stderr = &log, &log
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	lifeline.Close()
	exited := make(chan struct{})
	go func() { _ = cmd.Wait(); close(exited) }()
	t.Cleanup(func() {
		// closing the lifeline is how the shell lets onid go
		writer.Close()
		select {
		case <-exited:
		case <-time.After(15 * time.Second):
			_ = cmd.Process.Kill()
			<-exited
		}
		if t.Failed() {
			t.Logf("onid said:\n%s", log.String())
		}
	})
	socket := filepath.Join(env["XDG_RUNTIME_DIR"], "onid", "onid.sock")
	eventually(t, "onid opens its socket", func() bool { _, err := os.Stat(socket); return err == nil })
	old := onid.DaemonPath
	onid.DaemonPath = func() (string, error) { return daemon, nil }
	t.Cleanup(func() { onid.DaemonPath = old })
	return env["XDG_DATA_HOME"]
}

func writeJSON(t *testing.T, path string, v any) {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

// gitRepo makes a repository with one commit on main and an ignored .env.
func gitRepo(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{"a.txt": "one\ntwo\nthree\n", ".gitignore": ".env\n", ".env": "TOKEN=demo\n"}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "a.txt", ".gitignore"}, {"commit", "-q", "-m", "first"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=T", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=T", "GIT_COMMITTER_EMAIL=t@example.com")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	return dir
}

func callErr(c *Client, method string, params, result any) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return c.Call(ctx, method, params, result)
}

// TestWorkOnARealOnid drives Work's methods through the transport against
// the onid of this tree and a repository made for it: a project is added,
// worktrees are made in each mode, changes and their diff are read, the
// branch is switched and refused where onid refuses, and a busy worktree is
// removed only with force.
func TestWorkOnARealOnid(t *testing.T) {
	data := realOnid(t)
	repo := gitRepo(t)
	store := state.New(nil)
	chats := NewChats(store, ChatsOptions{})
	chats.Start()
	t.Cleanup(chats.Close)
	// no preview daemon answers here: every work method must find onid
	c := NewOptions(store, client.Options{Socket: filepath.Join(t.TempDir(), "none.sock")})
	t.Cleanup(c.Close)
	c.SetChats(chats)
	chats.Follow(true, 1, nil, "")
	eventually(t, "onid's chats are read", chats.Live)

	var project protocol.ProjectInfo
	if err := callErr(c, protocol.MProjectsAdd, protocol.ProjectAddParams{Path: repo}, &project); err != nil {
		t.Fatal(err)
	}
	snapshot := store.Snapshot()
	if !snapshot.WorkLive || len(snapshot.Projects) != 1 || snapshot.Projects[0].Root != repo || project.Branch != "main" {
		t.Fatalf("after adding, live %v, projects %+v, added %+v", snapshot.WorkLive, snapshot.Projects, project)
	}

	var made protocol.WorktreeInfo
	create := protocol.WorktreeCreateParams{Project: project.ID, Name: "w1", Mode: protocol.WorktreeNewBranch, CopyEnv: true}
	if err := callErr(c, protocol.MWorktreesCreate, create, &made); err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(data, "ryoku", "oni", "worktrees", project.Name, "w1"); made.Path != want || made.Branch != "ryoni/w1" {
		t.Fatalf("made %+v, want it at %s on ryoni/w1", made, want)
	}
	if env, err := os.ReadFile(filepath.Join(made.Path, ".env")); err != nil || string(env) != "TOKEN=demo\n" {
		t.Fatalf("the ignored .env was not copied: %q %v", env, err)
	}
	var trees protocol.WorktreesResult
	if err := callErr(c, protocol.MWorktreesList, protocol.ProjectRef{Project: project.ID}, &trees); err != nil {
		t.Fatal(err)
	}
	if len(trees.Worktrees) != 2 || !trees.Worktrees[0].Main || trees.Worktrees[1].Path != made.Path || trees.Worktrees[1].Status == nil {
		t.Fatalf("checkouts %+v", trees)
	}

	if err := os.WriteFile(filepath.Join(made.Path, "a.txt"), []byte("one\nTWO\nthree\nfour\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var status protocol.GitStatusResult
	if err := callErr(c, protocol.MGitStatus, protocol.GitStatusParams{Path: made.Path}, &status); err != nil {
		t.Fatal(err)
	}
	if len(status.Files) != 1 || status.Files[0].Path != "a.txt" || status.Files[0].Added != 2 || status.Files[0].Removed != 1 || status.Status.Changed != 1 {
		t.Fatalf("status %+v", status)
	}
	var since protocol.GitStatusResult
	if err := callErr(c, protocol.MGitStatus, protocol.GitStatusParams{Path: made.Path, Base: "main"}, &since); err != nil || len(since.Files) != 1 || since.Base != "main" {
		t.Fatalf("status against main %+v %v", since, err)
	}
	var diff protocol.DiffResult
	if err := callErr(c, protocol.MGitDiff, protocol.DiffParams{Worktree: made.Path, Mode: protocol.DiffWorking, Path: "a.txt"}, &diff); err != nil {
		t.Fatal(err)
	}
	if len(diff.Files) != 1 || len(diff.Files[0].Hunks) != 1 {
		t.Fatalf("diff %+v", diff)
	}
	var numbered bool
	for _, line := range diff.Files[0].Hunks[0].Lines {
		if line.Kind == protocol.LineAdd && line.Text == "TWO" && line.New == 2 && line.Old == 0 {
			numbered = true
		}
	}
	if !numbered {
		t.Fatalf("the added line carries no new line number: %+v", diff.Files[0].Hunks[0].Lines)
	}
	var log protocol.GitLogResult
	if err := callErr(c, protocol.MGitLog, protocol.GitLogParams{Worktree: made.Path, Limit: 10}, &log); err != nil || len(log.Commits) != 1 || log.Commits[0].Subject != "first" {
		t.Fatalf("log %+v %v", log, err)
	}

	var branches protocol.GitBranchesResult
	if err := callErr(c, protocol.MGitBranches, protocol.GitBranchesParams{Path: made.Path, Remote: true}, &branches); err != nil {
		t.Fatal(err)
	}
	where := map[string]protocol.GitRef{}
	for _, ref := range branches.Branches {
		where[ref.Name] = ref
	}
	if !where["ryoni/w1"].Current || where["main"].Worktree != repo {
		t.Fatalf("branches %+v", branches)
	}
	// main is the main checkout's: onid says where it is in words
	err := callErr(c, protocol.MGitCheckout, protocol.GitRefParams{Path: made.Path, Ref: "main"}, new(protocol.GitOpResult))
	if wire.CodeOf(err) != wire.CodeBusy || !strings.Contains(err.Error(), repo) {
		t.Fatalf("switching to main, checked out in the main checkout: %v", err)
	}
	if err := callErr(c, protocol.MGitCheckout, protocol.GitRefParams{Path: made.Path, Ref: "topic", Create: true}, new(protocol.GitOpResult)); err != nil {
		t.Fatal(err)
	}
	// a fresh value: decoding into the last one keeps the fields this reply leaves out
	var after protocol.GitBranchesResult
	if err := callErr(c, protocol.MGitBranches, protocol.GitBranchesParams{Path: made.Path}, &after); err != nil {
		t.Fatal(err)
	}
	if current := currentBranch(after); current != "topic" {
		t.Fatalf("after New branch here the checkout is on %q; branches %+v", current, after)
	}

	var located protocol.WorktreeLocateResult
	if err := callErr(c, protocol.MWorktreesLocate, protocol.WorktreeRef{Path: filepath.Join(made.Path, "a.txt")}, &located); err != nil {
		t.Fatal(err)
	}
	if located.Project.ID != project.ID || located.Worktree.Path != made.Path || len(located.Worktrees) != 2 {
		t.Fatalf("located %+v", located)
	}

	// the main checkout is never removed, and a worktree with changes only with force
	err = callErr(c, protocol.MWorktreesRemove, protocol.WorktreeRemoveParams{Path: repo, Force: true}, nil)
	if wire.CodeOf(err) != wire.CodeDenied || !strings.Contains(err.Error(), "main checkout") {
		t.Fatalf("removing the main checkout: %v", err)
	}
	err = callErr(c, protocol.MWorktreesRemove, protocol.WorktreeRemoveParams{Path: made.Path}, nil)
	if err == nil || !strings.Contains(err.Error(), "force") {
		t.Fatalf("removing a worktree with changes: %v", err)
	}
	if err := callErr(c, protocol.MWorktreesRemove, protocol.WorktreeRemoveParams{Path: made.Path, Force: true}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(made.Path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the removed worktree's folder is still there: %v", err)
	}

	// the other two modes: a branch as it is, and a commit with no branch
	var existing, detached protocol.WorktreeInfo
	if err := callErr(c, protocol.MWorktreesCreate, protocol.WorktreeCreateParams{Project: project.ID, Name: "w2", Mode: protocol.WorktreeExistingBranch, Branch: "topic"}, &existing); err != nil {
		t.Fatal(err)
	}
	if existing.Branch != "topic" {
		t.Fatalf("an existing-branch worktree is on %q", existing.Branch)
	}
	if err := callErr(c, protocol.MWorktreesCreate, protocol.WorktreeCreateParams{Project: project.ID, Name: "w3", Mode: protocol.WorktreeDetached, Base: "main"}, &detached); err != nil {
		t.Fatal(err)
	}
	if !detached.Detached {
		t.Fatalf("a detached worktree is %+v", detached)
	}

	if err := callErr(c, protocol.MProjectsRemove, protocol.ProjectRef{Project: project.ID}, nil); err != nil {
		t.Fatal(err)
	}
	if snapshot := store.Snapshot(); len(snapshot.Projects) != 0 {
		t.Fatalf("a forgotten project is still listed: %+v", snapshot.Projects)
	}
	if _, err := os.Stat(repo); err != nil {
		t.Fatalf("forgetting the project touched its folder: %v", err)
	}
}

func currentBranch(result protocol.GitBranchesResult) string {
	for _, ref := range result.Branches {
		if ref.Current {
			return ref.Name
		}
	}
	return ""
}

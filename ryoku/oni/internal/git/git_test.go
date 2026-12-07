package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"ryoku/oni/wire"
)

// isolate gives the test a home of its own, so the person's git
// configuration never reaches it.
func isolate(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	return home
}

// sh runs git in dir as a person would, outside the code under test.
func sh(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Tess", "GIT_AUTHOR_EMAIL=tess@example.com",
		"GIT_COMMITTER_NAME=Tess", "GIT_COMMITTER_EMAIL=tess@example.com",
		"GIT_CONFIG_NOSYSTEM=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func put(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// repo makes a repository with one commit on main.
func repo(t *testing.T) string {
	t.Helper()
	dir := canon(t.TempDir())
	sh(t, dir, "init", "-q", "-b", "main")
	put(t, filepath.Join(dir, "a.txt"), "one\ntwo\nthree\n")
	put(t, filepath.Join(dir, "src", "b.go"), "package b\n")
	sh(t, dir, "add", ".")
	sh(t, dir, "commit", "-q", "-m", "first")
	return dir
}

// service is a Service keeping its state and worktrees in the test's
// folders, with chats.
func service(t *testing.T, chats *[]Chat) *Service {
	t.Helper()
	base := canon(t.TempDir())
	s := &Service{State: filepath.Join(base, "state", "projects.json"), Worktrees: filepath.Join(base, "data", "worktrees")}
	if chats != nil {
		s.Chats = func() []Chat { return *chats }
	}
	return s
}

func code(t *testing.T, err error, want string) {
	t.Helper()
	if wire.CodeOf(err) != want {
		t.Fatalf("error %v (%s), want code %s", err, wire.CodeOf(err), want)
	}
}

func addProject(t *testing.T, s *Service, dir string) wire.WorkProject {
	t.Helper()
	p, err := s.AddProject(t.Context(), wire.WorkProjectAddArgs{Path: dir})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestProjectsAreAddedFromAnyFolderAndKept(t *testing.T) {
	isolate(t)
	dir := repo(t)
	s := service(t, nil)
	ctx := t.Context()
	p, err := s.AddProject(ctx, wire.WorkProjectAddArgs{Path: filepath.Join(dir, "src")})
	if err != nil {
		t.Fatal(err)
	}
	if p.Root != dir || p.Name != filepath.Base(dir) || p.Branch != "main" || !p.Git || len(p.ID) != 12 {
		t.Fatalf("added %+v", p)
	}
	again, err := s.AddProject(ctx, wire.WorkProjectAddArgs{Path: dir, Name: "other"})
	if err != nil || again.ID != p.ID || again.Name != p.Name {
		t.Fatalf("adding twice gave %+v %v", again, err)
	}
	// A second repository whose folder has the same name gets its own
	// name, since worktrees are kept by project name.
	twin := filepath.Join(canon(t.TempDir()), filepath.Base(dir))
	sh(t, filepath.Dir(twin), "init", "-q", "-b", "main", twin)
	second, err := s.AddProject(ctx, wire.WorkProjectAddArgs{Path: twin})
	if err != nil || second.Name != filepath.Base(dir)+"-2" {
		t.Fatalf("second project %+v %v", second, err)
	}
	_, err = s.AddProject(ctx, wire.WorkProjectAddArgs{Path: t.TempDir()})
	code(t, err, wire.CodeInvalid)
	_, err = s.AddProject(ctx, wire.WorkProjectAddArgs{Path: "relative/dir"})
	code(t, err, wire.CodeInvalid)

	// Another Service on the same file sees the projects.
	other := &Service{State: s.State}
	list, err := other.Projects(ctx)
	if err != nil || len(list.Projects) != 2 || list.Projects[0].ID != p.ID {
		t.Fatalf("list %+v %v", list, err)
	}
	if err := other.RemoveProject(wire.WorkProjectRef{Project: p.ID}); err != nil {
		t.Fatal(err)
	}
	code(t, other.RemoveProject(wire.WorkProjectRef{Project: p.ID}), wire.CodeNotFound)
	if list, _ := s.Projects(ctx); len(list.Projects) != 1 || list.Projects[0].ID != second.ID {
		t.Fatalf("after remove %+v", list)
	}
	if _, err := os.Stat(filepath.Join(dir, "a.txt")); err != nil {
		t.Fatal("removing a project touched its files")
	}
}

func TestCheckoutsListEveryWorktreeWithItsStateAndChats(t *testing.T) {
	isolate(t)
	dir := repo(t)
	var chats []Chat
	s := service(t, &chats)
	ctx := t.Context()
	p := addProject(t, s, dir)
	made, err := s.CreateWorktree(ctx, wire.WorkWorktreeCreateArgs{Project: p.ID, Name: "fix-footer"})
	if err != nil {
		t.Fatal(err)
	}
	wt := made.Worktree
	if wt.Branch != "ryoni/fix-footer" || !wt.Owned || wt.Main || wt.Path != filepath.Join(canon(s.Worktrees), p.Name, "fix-footer") {
		t.Fatalf("made %+v", wt)
	}
	// main tracks a local branch it is one commit ahead of, and has one
	// modified and one new file.
	sh(t, dir, "branch", "up")
	sh(t, dir, "branch", "--set-upstream-to=up")
	put(t, filepath.Join(dir, "c.txt"), "c\n")
	sh(t, dir, "add", "c.txt")
	sh(t, dir, "commit", "-q", "-m", "second")
	put(t, filepath.Join(dir, "a.txt"), "one\n2\nthree\nfour\n")
	put(t, filepath.Join(dir, "new.txt"), "x\ny\n")
	chats = []Chat{
		{ID: "agent-main", Cwd: filepath.Join(dir, "src"), State: wire.ChatIdle},
		{ID: "agent-wt", Cwd: wt.Path, State: wire.ChatWorking},
		{ID: "ask-elsewhere", Cwd: t.TempDir(), State: wire.ChatIdle},
	}
	list, err := s.Checkouts(ctx, wire.WorkProjectRef{Project: p.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Worktrees) != 2 {
		t.Fatalf("checkouts %+v", list)
	}
	main, tree := list.Worktrees[0], list.Worktrees[1]
	if !main.Main || main.Name != p.Name || main.Branch != "main" || !slices.Equal(main.Sessions, []string{"agent-main"}) {
		t.Fatalf("main %+v", main)
	}
	st := main.Status
	if st == nil || st.Upstream != "up" || st.Ahead != 1 || st.Behind != 0 || st.Changed != 2 || st.Modified != 1 || st.Untracked != 1 || st.Added != 4 || st.Removed != 1 {
		t.Fatalf("main status %+v", st)
	}
	if tree.Path != wt.Path || !slices.Equal(tree.Sessions, []string{"agent-wt"}) || tree.Status == nil || tree.Status.Changed != 0 {
		t.Fatalf("worktree %+v", tree)
	}
	_, err = s.Checkouts(ctx, wire.WorkProjectRef{Project: "nope"})
	code(t, err, wire.CodeNotFound)
}

func TestNewWorktreesCopyEnvironmentFilesOnlyWhenAsked(t *testing.T) {
	isolate(t)
	dir := repo(t)
	put(t, filepath.Join(dir, ".gitignore"), ".env*\nnode_modules/\n")
	sh(t, dir, "add", ".gitignore")
	sh(t, dir, "commit", "-q", "-m", "ignore")
	put(t, filepath.Join(dir, ".env"), "TOKEN=1\n")
	put(t, filepath.Join(dir, "web", ".env.local"), "PORT=2\n")
	put(t, filepath.Join(dir, "notes.txt"), "private\n")
	put(t, filepath.Join(dir, "node_modules", "x", ".env"), "deep\n")
	s := service(t, nil)
	ctx := t.Context()
	p := addProject(t, s, dir)

	plain, err := s.CreateWorktree(ctx, wire.WorkWorktreeCreateArgs{Project: p.ID, Name: "plain"})
	if err != nil || len(plain.Copied) != 0 {
		t.Fatalf("plain %+v %v", plain, err)
	}
	if _, err := os.Stat(filepath.Join(plain.Worktree.Path, ".env")); err == nil {
		t.Fatal("an environment file was copied unasked")
	}
	withEnv, err := s.CreateWorktree(ctx, wire.WorkWorktreeCreateArgs{Project: p.ID, Name: "with-env", Branch: "feature/env", Base: "main", CopyEnv: true})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(withEnv.Copied)
	if !slices.Equal(withEnv.Copied, []string{".env", "web/.env.local"}) || withEnv.Worktree.Branch != "feature/env" {
		t.Fatalf("copied %+v", withEnv)
	}
	if b, _ := os.ReadFile(filepath.Join(withEnv.Worktree.Path, "web", ".env.local")); string(b) != "PORT=2\n" {
		t.Fatalf("copied content %q", b)
	}
	for _, f := range []string{"notes.txt", "node_modules"} {
		if _, err := os.Stat(filepath.Join(withEnv.Worktree.Path, f)); err == nil {
			t.Fatalf("%s was copied", f)
		}
	}
	for _, bad := range []wire.WorkWorktreeCreateArgs{
		{Project: p.ID, Name: "plain"},                     // the folder is there
		{Project: p.ID, Name: "x", Branch: "ryoni/plain"},  // the branch is there
		{Project: p.ID, Name: "../up"},                     // not a name
		{Project: p.ID, Name: "y", Branch: "-x"},           // an option
		{Project: p.ID, Name: "y", Base: "no-such-branch"}, // nothing to start from
		{Project: p.ID, Name: "y", Branch: "bad..name"},    // git refuses it
		{Project: "nope", Name: "z"},                       // no project
	} {
		if _, err := s.CreateWorktree(ctx, bad); err == nil {
			t.Fatalf("created %+v", bad)
		}
	}
}

// A worktree checks out a new branch, an existing one as it is, or a
// commit with no branch.
func TestWorktreeModes(t *testing.T) {
	isolate(t)
	origin := repo(t)
	sh(t, origin, "branch", "remote-only")
	dir := filepath.Join(canon(t.TempDir()), "clone")
	sh(t, filepath.Dir(dir), "clone", "-q", origin, dir)
	sh(t, dir, "branch", "topic")
	first := sh(t, dir, "rev-parse", "HEAD")
	put(t, filepath.Join(dir, "later.txt"), "later\n")
	sh(t, dir, "add", "later.txt")
	sh(t, dir, "commit", "-q", "-m", "later")
	s := service(t, nil)
	ctx := t.Context()
	p := addProject(t, s, dir)

	got, err := s.CreateWorktree(ctx, wire.WorkWorktreeCreateArgs{Project: p.ID, Name: "t", Mode: wire.WorkWorktreeExistingBranch, Branch: "topic"})
	if err != nil || got.Worktree.Branch != "topic" || got.Worktree.Head != first || got.Worktree.Detached {
		t.Fatalf("existing branch %+v %v", got, err)
	}
	if exists, _ := refExists(ctx, dir, "refs/heads/ryoni/t"); exists {
		t.Fatal("an existing-branch worktree made a branch of its own")
	}
	// A branch checked out elsewhere is refused, naming where.
	for _, b := range []string{"topic", "main"} {
		_, err = s.CreateWorktree(ctx, wire.WorkWorktreeCreateArgs{Project: p.ID, Name: "again", Mode: wire.WorkWorktreeExistingBranch, Branch: b})
		if wire.CodeOf(err) != wire.CodeBusy || !strings.Contains(err.Error(), b+" is checked out in ") {
			t.Fatalf("%s: %v", b, err)
		}
	}
	if !strings.Contains(err.Error(), dir) {
		t.Fatalf("the refusal does not name %s: %v", dir, err)
	}
	// A remote branch becomes a local one tracking it.
	got, err = s.CreateWorktree(ctx, wire.WorkWorktreeCreateArgs{Project: p.ID, Name: "r", Mode: wire.WorkWorktreeExistingBranch, Branch: "origin/remote-only"})
	if err != nil || got.Worktree.Branch != "remote-only" || got.Worktree.Status == nil || got.Worktree.Status.Upstream != "origin/remote-only" {
		t.Fatalf("remote branch %+v %v", got, err)
	}
	// Detached at a base, with no branch.
	got, err = s.CreateWorktree(ctx, wire.WorkWorktreeCreateArgs{Project: p.ID, Name: "d", Mode: wire.WorkWorktreeDetached, Base: first})
	if err != nil || !got.Worktree.Detached || got.Worktree.Branch != "" || got.Worktree.Head != first {
		t.Fatalf("detached %+v %v", got, err)
	}
	for _, bad := range []wire.WorkWorktreeCreateArgs{
		{Project: p.ID, Name: "x", Mode: "copy"},
		{Project: p.ID, Name: "x", Mode: wire.WorkWorktreeExistingBranch},
		{Project: p.ID, Name: "x", Mode: wire.WorkWorktreeExistingBranch, Branch: "topic", Base: "main"},
		{Project: p.ID, Name: "x", Mode: wire.WorkWorktreeExistingBranch, Branch: "nothing"},
		{Project: p.ID, Name: "x", Mode: wire.WorkWorktreeExistingBranch, Branch: "origin/main"},
		{Project: p.ID, Name: "x", Mode: wire.WorkWorktreeDetached, Branch: "topic"},
		{Project: p.ID, Name: "x", Mode: wire.WorkWorktreeDetached, Base: "nothing"},
	} {
		if _, err := s.CreateWorktree(ctx, bad); err == nil {
			t.Fatalf("created %+v", bad)
		}
	}
	if _, err := os.Stat(filepath.Join(canon(s.Worktrees), p.Name, "x")); err == nil {
		t.Fatal("a refused worktree left its folder")
	}
}

func TestRemovingAWorktreeGuardsWorkAndTheMainCheckout(t *testing.T) {
	isolate(t)
	dir := repo(t)
	var chats []Chat
	s := service(t, &chats)
	ctx := t.Context()
	p := addProject(t, s, dir)
	made, err := s.CreateWorktree(ctx, wire.WorkWorktreeCreateArgs{Project: p.ID, Name: "w"})
	if err != nil {
		t.Fatal(err)
	}
	path := made.Worktree.Path
	code(t, s.RemoveWorktree(ctx, wire.WorkWorktreeRemoveArgs{Path: dir, Force: true}), wire.CodeDenied)

	put(t, filepath.Join(path, "scratch.txt"), "x\n")
	err = s.RemoveWorktree(ctx, wire.WorkWorktreeRemoveArgs{Path: path})
	code(t, err, wire.CodeDenied)
	if !strings.Contains(err.Error(), "1 changed file") {
		t.Fatalf("got %q", err)
	}
	chats = []Chat{{ID: "agent-1", Title: "Fix footer", Cwd: path, State: wire.ChatIdle}}
	err = s.RemoveWorktree(ctx, wire.WorkWorktreeRemoveArgs{Path: path})
	if wire.CodeOf(err) != wire.CodeBusy || !strings.Contains(err.Error(), "«Fix footer» works in this worktree") {
		t.Fatalf("got %v", err)
	}
	chats[0].State = wire.ChatWorking
	err = s.RemoveWorktree(ctx, wire.WorkWorktreeRemoveArgs{Path: path, Force: true})
	if wire.CodeOf(err) != wire.CodeBusy || !strings.Contains(err.Error(), "«Fix footer» is working") {
		t.Fatalf("got %v", err)
	}
	chats[0].State = wire.ChatStopped
	if err := s.RemoveWorktree(ctx, wire.WorkWorktreeRemoveArgs{Path: path, Force: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("the folder is still there")
	}
	if _, err := os.Stat(filepath.Dir(path)); !os.IsNotExist(err) {
		t.Fatal("the empty project folder is still there")
	}
	if got := sh(t, dir, "branch", "--list", "ryoni/w"); got == "" {
		t.Fatal("the branch went with the worktree")
	}
	code(t, s.RemoveWorktree(ctx, wire.WorkWorktreeRemoveArgs{Path: path}), wire.CodeNotFound)

	// A worktree whose folder vanished is forgotten.
	gone, err := s.CreateWorktree(ctx, wire.WorkWorktreeCreateArgs{Project: p.ID, Name: "gone"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(gone.Worktree.Path); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveWorktree(ctx, wire.WorkWorktreeRemoveArgs{Path: gone.Worktree.Path}); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.Checkouts(ctx, wire.WorkProjectRef{Project: p.ID}); len(list.Worktrees) != 1 {
		t.Fatalf("left %+v", list.Worktrees)
	}
}

func TestBranchesAndSwitching(t *testing.T) {
	isolate(t)
	origin := repo(t)
	sh(t, origin, "branch", "feature")
	sh(t, origin, "branch", "other")
	dir := filepath.Join(canon(t.TempDir()), "clone")
	sh(t, filepath.Dir(dir), "clone", "-q", origin, dir)
	var chats []Chat
	s := service(t, &chats)
	ctx := t.Context()
	p := addProject(t, s, dir)
	made, err := s.CreateWorktree(ctx, wire.WorkWorktreeCreateArgs{Project: p.ID, Name: "w"})
	if err != nil {
		t.Fatal(err)
	}

	local, err := s.Branches(ctx, wire.WorkBranchesArgs{Path: dir})
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]wire.WorkBranch{}
	for _, b := range local.Branches {
		byName[b.Name] = b
	}
	if len(byName) != 2 || !byName["main"].Current || byName["main"].Upstream != "origin/main" || byName["main"].Worktree != dir || byName["ryoni/w"].Worktree != made.Worktree.Path {
		t.Fatalf("local %+v", local)
	}
	all, err := s.Branches(ctx, wire.WorkBranchesArgs{Project: p.ID, Remote: true, Query: "FEAT"})
	if err != nil || len(all.Branches) != 1 || all.Branches[0].Name != "origin/feature" || all.Branches[0].Kind != wire.WorkRefRemote {
		t.Fatalf("remote %+v %v", all, err)
	}

	// A remote branch becomes a local one tracking it.
	got, err := s.Switch(ctx, wire.WorkSwitchArgs{Path: dir, Branch: "origin/feature"})
	if err != nil || got.Branch != "feature" || got.Status == nil || got.Status.Upstream != "origin/feature" {
		t.Fatalf("switch %+v %v", got, err)
	}
	// Changes the switch would overwrite are refused, naming the file.
	sh(t, dir, "switch", "-q", "main")
	sh(t, origin, "switch", "-q", "other")
	put(t, filepath.Join(origin, "a.txt"), "changed on other\n")
	sh(t, origin, "commit", "-q", "-am", "other")
	sh(t, dir, "fetch", "-q")
	sh(t, dir, "branch", "other", "origin/other")
	put(t, filepath.Join(dir, "a.txt"), "mine\n")
	_, err = s.Switch(ctx, wire.WorkSwitchArgs{Path: dir, Branch: "other"})
	if wire.CodeOf(err) != wire.CodeDenied || !strings.Contains(err.Error(), "overwrite your changes to a.txt") {
		t.Fatalf("got %v", err)
	}
	// A chat working there is named.
	sh(t, dir, "checkout", "-q", "--", "a.txt")
	chats = []Chat{{ID: "agent-1", Title: "Audit billing", Cwd: dir, State: wire.ChatWaiting}}
	_, err = s.Switch(ctx, wire.WorkSwitchArgs{Path: dir, Branch: "other"})
	if wire.CodeOf(err) != wire.CodeBusy || !strings.Contains(err.Error(), "«Audit billing» is working in this checkout") {
		t.Fatalf("got %v", err)
	}
	chats = nil
	// A branch checked out elsewhere says where.
	_, err = s.Switch(ctx, wire.WorkSwitchArgs{Path: dir, Branch: "ryoni/w"})
	if wire.CodeOf(err) != wire.CodeBusy || !strings.Contains(err.Error(), made.Worktree.Path) {
		t.Fatalf("got %v", err)
	}
	if got, err := s.Switch(ctx, wire.WorkSwitchArgs{Path: dir, Branch: "other"}); err != nil || got.Branch != "other" {
		t.Fatalf("switch %+v %v", got, err)
	}
	if got, err := s.Switch(ctx, wire.WorkSwitchArgs{Path: made.Worktree.Path, Branch: "topic", Create: true}); err != nil || got.Branch != "topic" || got.Main {
		t.Fatalf("create %+v %v", got, err)
	}
	for _, bad := range []wire.WorkSwitchArgs{
		{Path: dir, Branch: "nothing"},
		{Path: dir, Branch: "--orphan"},
		{Path: dir, Branch: "main", Create: true},
		{Path: canon(t.TempDir()), Branch: "main"},
	} {
		if _, err := s.Switch(ctx, bad); err == nil {
			t.Fatalf("switched %+v", bad)
		}
	}
}

func TestStatusAndDiffCountLines(t *testing.T) {
	isolate(t)
	dir := repo(t)
	s := service(t, nil)
	ctx := t.Context()
	addProject(t, s, dir)
	put(t, filepath.Join(dir, "a.txt"), "one\n2\nthree\nfour\n")
	put(t, filepath.Join(dir, "staged.txt"), "s\n")
	sh(t, dir, "add", "staged.txt")
	sh(t, dir, "mv", "src/b.go", "src/moved.go")
	put(t, filepath.Join(dir, "dir with space", "new file.txt"), "n1\nn2\nn3")
	put(t, filepath.Join(dir, ":magic"), "m\n")

	st, err := s.Status(ctx, wire.WorkStatusArgs{Path: filepath.Join(dir, "src")})
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]wire.WorkFileChange{}
	for _, f := range st.Files {
		files[f.Path] = f
	}
	want := map[string]wire.WorkFileChange{
		"a.txt":                       {Path: "a.txt", Status: "M", Added: 2, Removed: 1},
		"staged.txt":                  {Path: "staged.txt", Status: "A", Staged: true, Added: 1},
		"src/moved.go":                {Path: "src/moved.go", OldPath: "src/b.go", Status: "R", Staged: true},
		"dir with space/new file.txt": {Path: "dir with space/new file.txt", Status: "?", Added: 3},
		":magic":                      {Path: ":magic", Status: "?", Added: 1},
	}
	if len(files) != len(want) {
		t.Fatalf("files %+v", st.Files)
	}
	for k, w := range want {
		if files[k] != w {
			t.Errorf("%s: %+v, want %+v", k, files[k], w)
		}
	}
	if st.Path != dir || st.Branch != "main" || st.Status.Changed != 5 || st.Status.Staged != 2 || st.Status.Untracked != 2 || st.Status.Added != 7 {
		t.Fatalf("status %+v", st)
	}

	d, err := s.Diff(ctx, wire.WorkDiffArgs{Path: dir, File: "a.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if d.Status != "M" || d.Added != 2 || d.Removed != 1 || len(d.Hunks) != 1 {
		t.Fatalf("diff %+v", d)
	}
	h := d.Hunks[0]
	if h.OldStart != 1 || h.OldLines != 3 || h.NewStart != 1 || h.NewLines != 4 {
		t.Fatalf("hunk %+v", h)
	}
	wantLines := []wire.WorkDiffLine{
		{Kind: " ", Text: "one", Old: 1, New: 1},
		{Kind: "-", Text: "two", Old: 2},
		{Kind: "+", Text: "2", New: 2},
		{Kind: " ", Text: "three", Old: 3, New: 3},
		{Kind: "+", Text: "four", New: 4},
	}
	if !slices.Equal(h.Lines, wantLines) {
		t.Fatalf("lines %+v", h.Lines)
	}
	nd, err := s.Diff(ctx, wire.WorkDiffArgs{Path: dir, File: "dir with space/new file.txt"})
	if err != nil || nd.Status != "?" || nd.Added != 3 || len(nd.Hunks) != 1 || nd.Hunks[0].Lines[2] != (wire.WorkDiffLine{Kind: "+", Text: "n3", New: 3}) {
		t.Fatalf("untracked diff %+v %v", nd, err)
	}
	md, err := s.Diff(ctx, wire.WorkDiffArgs{Path: dir, File: "src/moved.go"})
	if err != nil || md.Status != "R" || md.OldPath != "src/b.go" {
		t.Fatalf("renamed diff %+v %v", md, err)
	}
	// A full path names the file from a folder inside the checkout.
	if fd, err := s.Diff(ctx, wire.WorkDiffArgs{Path: filepath.Join(dir, "src"), File: filepath.Join(dir, "a.txt")}); err != nil || fd.Path != "a.txt" || fd.Added != 2 {
		t.Fatalf("diff by full path %+v %v", fd, err)
	}
	_, err = s.Diff(ctx, wire.WorkDiffArgs{Path: dir, File: "unchanged.txt"})
	code(t, err, wire.CodeNotFound)
	for _, bad := range []string{"../outside", "/etc/passwd", "", ".git/config"} {
		_, err = s.Diff(ctx, wire.WorkDiffArgs{Path: dir, File: bad})
		code(t, err, wire.CodeInvalid)
	}
}

func TestStatusAgainstABranchIncludesCommittedWork(t *testing.T) {
	isolate(t)
	dir := repo(t)
	s := service(t, nil)
	ctx := t.Context()
	addProject(t, s, dir)
	sh(t, dir, "switch", "-q", "-c", "topic")
	put(t, filepath.Join(dir, "c.txt"), "c1\nc2\n")
	sh(t, dir, "add", "c.txt")
	sh(t, dir, "commit", "-q", "-m", "topic")
	sh(t, dir, "switch", "-q", "main")
	put(t, filepath.Join(dir, "main-only.txt"), "m\n")
	sh(t, dir, "add", "main-only.txt")
	sh(t, dir, "commit", "-q", "-m", "main moves on")
	sh(t, dir, "switch", "-q", "topic")
	put(t, filepath.Join(dir, "a.txt"), "one\n")
	put(t, filepath.Join(dir, "u.txt"), "u\n")

	st, err := s.Status(ctx, wire.WorkStatusArgs{Path: dir, Base: "main"})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range st.Files {
		got = append(got, f.Status+" "+f.Path)
	}
	slices.Sort(got)
	if !slices.Equal(got, []string{"? u.txt", "A c.txt", "M a.txt"}) || st.Status.AheadBase != 1 || st.Status.BehindBase != 1 || st.Base != "main" {
		t.Fatalf("since main %q %+v", got, st.Status)
	}
	d, err := s.Diff(ctx, wire.WorkDiffArgs{Path: dir, File: "c.txt", Base: "main"})
	if err != nil || d.Status != "A" || d.Added != 2 {
		t.Fatalf("diff since main %+v %v", d, err)
	}
	_, err = s.Status(ctx, wire.WorkStatusArgs{Path: dir, Base: "nope"})
	code(t, err, wire.CodeNotFound)
}

func TestDiffIsCapped(t *testing.T) {
	isolate(t)
	dir := repo(t)
	s := service(t, nil)
	addProject(t, s, dir)
	var b strings.Builder
	for i := range wire.WorkDiffLinesMax + 100 {
		b.WriteString(itoa(i) + "\n")
	}
	put(t, filepath.Join(dir, "big.txt"), b.String())
	d, err := s.Diff(t.Context(), wire.WorkDiffArgs{Path: dir, File: "big.txt"})
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, h := range d.Hunks {
		n += len(h.Lines)
	}
	if !d.Truncated || n != wire.WorkDiffLinesMax {
		t.Fatalf("truncated %v with %d lines", d.Truncated, n)
	}
}

func TestLogListsTheLatestCommits(t *testing.T) {
	isolate(t)
	dir := repo(t)
	for _, m := range []string{"second", "third"} {
		put(t, filepath.Join(dir, m), m)
		sh(t, dir, "add", m)
		sh(t, dir, "commit", "-q", "-m", m)
	}
	s := service(t, nil)
	ctx := t.Context()
	addProject(t, s, dir)
	log, err := s.Log(ctx, wire.WorkLogArgs{Path: dir, Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(log.Commits) != 2 || log.Commits[0].Subject != "third" || log.Commits[1].Subject != "second" || log.Commits[0].Author != "Tess" ||
		log.Commits[0].Email != "tess@example.com" || len(log.Commits[0].Parents) != 1 || log.Commits[0].Parents[0] != log.Commits[1].Hash || log.Commits[0].Time.IsZero() {
		t.Fatalf("log %+v", log)
	}
	_, err = s.Log(ctx, wire.WorkLogArgs{Path: dir, Limit: wire.WorkLogMax + 1})
	code(t, err, wire.CodeInvalid)

	empty := canon(t.TempDir())
	sh(t, empty, "init", "-q", "-b", "main")
	addProject(t, s, empty)
	if log, err := s.Log(ctx, wire.WorkLogArgs{Path: empty}); err != nil || len(log.Commits) != 0 {
		t.Fatalf("unborn log %+v %v", log, err)
	}
	if st, err := s.Status(ctx, wire.WorkStatusArgs{Path: empty}); err != nil || st.Head != "" || len(st.Files) != 0 {
		t.Fatalf("unborn status %+v %v", st, err)
	}
}

// Nothing runs in a folder no added project owns.
func TestFoldersOutsideProjectsAreRefused(t *testing.T) {
	isolate(t)
	dir := repo(t)
	s := service(t, nil)
	ctx := t.Context()
	_, err := s.Status(ctx, wire.WorkStatusArgs{Path: dir})
	code(t, err, wire.CodeNotFound)
	addProject(t, s, dir)
	stranger := repo(t)
	_, err = s.Log(ctx, wire.WorkLogArgs{Path: stranger})
	code(t, err, wire.CodeNotFound)
	_, err = s.Branches(ctx, wire.WorkBranchesArgs{Path: "relative"})
	code(t, err, wire.CodeInvalid)
	_, err = s.Status(ctx, wire.WorkStatusArgs{})
	code(t, err, wire.CodeInvalid)
}

// A repository's own configuration cannot make onid run a program: hooks
// and file system monitors it names are never started.
func TestRepositoryProgramsNeverRun(t *testing.T) {
	isolate(t)
	dir := repo(t)
	marker := filepath.Join(canon(t.TempDir()), "ran")
	script := filepath.Join(canon(t.TempDir()), "prog")
	put(t, script, "#!/bin/sh\ntouch "+marker+"\n")
	if err := os.Chmod(script, 0o755); err != nil {
		t.Fatal(err)
	}
	hooks := filepath.Join(dir, ".git", "hooks")
	for _, h := range []string{"post-checkout", "reference-transaction", "post-index-change"} {
		put(t, filepath.Join(hooks, h), "#!/bin/sh\ntouch "+marker+"\n")
		if err := os.Chmod(filepath.Join(hooks, h), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	sh(t, dir, "config", "core.fsmonitor", script)
	sh(t, dir, "config", "diff.external", script)
	sh(t, dir, "config", "core.pager", script)
	s := service(t, nil)
	ctx := t.Context()
	p := addProject(t, s, dir)
	put(t, filepath.Join(dir, "a.txt"), "changed\n")
	if _, err := s.Status(ctx, wire.WorkStatusArgs{Path: dir}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Diff(ctx, wire.WorkDiffArgs{Path: dir, File: "a.txt"}); err != nil {
		t.Fatal(err)
	}
	made, err := s.CreateWorktree(ctx, wire.WorkWorktreeCreateArgs{Project: p.ID, Name: "w"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Switch(ctx, wire.WorkSwitchArgs{Path: made.Worktree.Path, Branch: "t", Create: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("a program the repository names was run")
	}
}

// A git call past its time limit is stopped and says so.
func TestSlowGitIsStopped(t *testing.T) {
	isolate(t)
	slow := filepath.Join(canon(t.TempDir()), "git")
	put(t, slow, "#!/bin/sh\nsleep 5\n")
	if err := os.Chmod(slow, 0o755); err != nil {
		t.Fatal(err)
	}
	old := Program
	Program = slow
	t.Cleanup(func() { Program = old })
	_, err := call{dir: t.TempDir(), args: []string{"status"}, timeout: 100 * time.Millisecond}.run(context.Background())
	code(t, failed("read the status", err), wire.CodeTimeout)
}

// After a worktree switches to a new branch, the branch it left is free
// and only the new one is current there.
func TestBranchesFollowASwitchInAWorktree(t *testing.T) {
	isolate(t)
	dir := repo(t)
	s := service(t, nil)
	ctx := t.Context()
	p := addProject(t, s, dir)
	made, err := s.CreateWorktree(ctx, wire.WorkWorktreeCreateArgs{Project: p.ID, Name: "w1"})
	if err != nil {
		t.Fatal(err)
	}
	wt := made.Worktree.Path
	if _, err := s.Branches(ctx, wire.WorkBranchesArgs{Path: wt, Remote: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Switch(ctx, wire.WorkSwitchArgs{Path: wt, Branch: "topic", Create: true}); err != nil {
		t.Fatal(err)
	}
	got, err := s.Branches(ctx, wire.WorkBranchesArgs{Path: wt})
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]wire.WorkBranch{}
	for _, b := range got.Branches {
		byName[b.Name] = b
	}
	if len(byName) != 3 {
		t.Fatalf("branches %+v", got.Branches)
	}
	if b := byName["ryoni/w1"]; b.Current || b.Worktree != "" {
		t.Fatalf("the branch left behind %+v", b)
	}
	if b := byName["topic"]; !b.Current || b.Worktree != wt {
		t.Fatalf("the new branch %+v", b)
	}
	if b := byName["main"]; b.Current || b.Worktree != dir {
		t.Fatalf("main %+v", b)
	}
}

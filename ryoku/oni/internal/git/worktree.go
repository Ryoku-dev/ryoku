package git

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"ryoku/oni/wire"
)

// worktree is one record of git worktree list.
type worktree struct {
	path       string
	head       string
	branch     string
	detached   bool
	bare       bool
	locked     bool
	lockReason string
	prunable   bool
}

// listWorktrees lists the checkouts of the repository holding dir, main
// first.
func listWorktrees(ctx context.Context, dir string) ([]worktree, error) {
	out, err := read(ctx, dir, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return nil, err
	}
	var trees []worktree
	var cur *worktree
	for _, field := range strings.Split(string(out), "\x00") {
		if field == "" {
			cur = nil
			continue
		}
		key, value, _ := strings.Cut(field, " ")
		if key == "worktree" {
			trees = append(trees, worktree{path: canon(value)})
			cur = &trees[len(trees)-1]
			continue
		}
		if cur == nil {
			continue
		}
		switch key {
		case "HEAD":
			cur.head = value
		case "branch":
			cur.branch = strings.TrimPrefix(value, "refs/heads/")
		case "detached":
			cur.detached = true
		case "bare":
			cur.bare = true
		case "locked":
			cur.locked, cur.lockReason = true, value
		case "prunable":
			cur.prunable = true
		}
	}
	return trees, nil
}

// checkout is the wire shape of tree, with its status when its folder is
// there. A status that cannot be read leaves Status empty.
func (s *Service) checkout(ctx context.Context, p project, tree worktree, trees []worktree) wire.WorkCheckout {
	out := wire.WorkCheckout{
		Path: tree.path, Project: p.ID, Name: filepath.Base(tree.path), Branch: tree.branch, Head: tree.head,
		Detached: tree.detached, Locked: tree.locked, LockReason: tree.lockReason,
	}
	if len(trees) > 0 && trees[0].path == tree.path {
		out.Main, out.Name = true, p.Name
	}
	if s.Worktrees != "" && within(canon(s.Worktrees), tree.path) {
		out.Owned = true
	}
	for _, c := range s.chatsIn(tree, trees) {
		out.Sessions = append(out.Sessions, c.ID)
	}
	if tree.prunable || !isDir(tree.path) {
		out.Missing = true
		return out
	}
	if st, err := s.status(ctx, tree.path, ""); err == nil {
		out.Status = &st.Status
	}
	return out
}

// Checkouts lists a project's checkouts, main first.
func (s *Service) Checkouts(ctx context.Context, ref wire.WorkProjectRef) (wire.WorkCheckoutsResult, error) {
	p, err := s.find(ref.Project)
	if err != nil {
		return wire.WorkCheckoutsResult{}, err
	}
	if !isDir(p.Root) {
		return wire.WorkCheckoutsResult{}, wire.NewError(wire.CodeNotFound, "The project's folder "+p.Root+" is gone.")
	}
	trees, err := listWorktrees(ctx, p.Root)
	if err != nil {
		return wire.WorkCheckoutsResult{}, failed("list the checkouts of "+p.Name, err)
	}
	out := wire.WorkCheckoutsResult{Project: p.ID, Worktrees: []wire.WorkCheckout{}}
	for _, t := range trees {
		if !t.bare {
			out.Worktrees = append(out.Worktrees, s.checkout(ctx, p, t, trees))
		}
	}
	return out, nil
}

// worktreeName is a new worktree's name: it names a folder and, by
// default, a branch.
var worktreeName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// CreateWorktree adds a worktree on a new branch, an existing one, or
// detached.
func (s *Service) CreateWorktree(ctx context.Context, args wire.WorkWorktreeCreateArgs) (wire.WorkWorktreeCreated, error) {
	if !worktreeName.MatchString(args.Name) || strings.Contains(args.Name, "..") || strings.HasSuffix(args.Name, ".lock") {
		return wire.WorkWorktreeCreated{}, wire.NewError(wire.CodeInvalid, "A worktree name is up to 64 letters, digits, dots, dashes and underscores, starting with a letter or digit.")
	}
	if s.Worktrees == "" {
		return wire.WorkWorktreeCreated{}, wire.NewError(wire.CodeUnavailable, "Oni has no folder for worktrees.")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.find(args.Project)
	if err != nil {
		return wire.WorkWorktreeCreated{}, err
	}
	if !isDir(p.Root) {
		return wire.WorkWorktreeCreated{}, wire.NewError(wire.CodeNotFound, "The project's folder "+p.Root+" is gone.")
	}
	add, err := s.addArgs(ctx, p, args)
	if err != nil {
		return wire.WorkWorktreeCreated{}, err
	}
	folder := filepath.Join(canon(s.Worktrees), dirName(p.Name), args.Name)
	if _, err := os.Lstat(folder); err == nil {
		return wire.WorkWorktreeCreated{}, wire.NewError(wire.CodeInvalid, folder+" exists already; name the worktree differently.")
	}
	if err := os.MkdirAll(filepath.Dir(folder), 0o700); err != nil {
		return wire.WorkWorktreeCreated{}, wire.NewError(wire.CodeUnavailable, "Oni could not make the folder "+filepath.Dir(folder)+".")
	}
	if _, err := write(ctx, p.Root, add(folder)...); err != nil {
		removeEmpty(filepath.Dir(folder), canon(s.Worktrees))
		return wire.WorkWorktreeCreated{}, failed("add the worktree "+args.Name, err)
	}
	out := wire.WorkWorktreeCreated{}
	if args.CopyEnv {
		out.Copied = copyEnv(ctx, p.Root, folder)
	}
	trees, err := listWorktrees(ctx, p.Root)
	if err != nil {
		return wire.WorkWorktreeCreated{}, failed("list the checkouts of "+p.Name, err)
	}
	folder = canon(folder)
	for _, t := range trees {
		if t.path == folder {
			out.Worktree = s.checkout(ctx, p, t, trees)
			return out, nil
		}
	}
	return wire.WorkWorktreeCreated{}, wire.NewError(wire.CodeUnavailable, "Git added the worktree but does not list it.")
}

// addArgs checks what a new worktree is to check out and returns the git
// worktree add command for its folder.
func (s *Service) addArgs(ctx context.Context, p project, args wire.WorkWorktreeCreateArgs) (func(folder string) []string, error) {
	base := args.Base
	if base == "" {
		base = "HEAD"
	}
	switch args.Mode {
	case "", wire.WorkWorktreeNewBranch:
		branch := args.Branch
		if branch == "" {
			branch = wire.WorkBranchPrefix + args.Name
		}
		if err := checkBranchName(ctx, p.Root, branch); err != nil {
			return nil, err
		}
		if exists, err := refExists(ctx, p.Root, "refs/heads/"+branch); err != nil {
			return nil, failed("read the branches of "+p.Name, err)
		} else if exists {
			return nil, wire.NewError(wire.CodeInvalid, "A branch called "+branch+" exists already; name another.")
		}
		start, err := commitOf(ctx, p.Root, base)
		if err != nil {
			return nil, err
		}
		return func(folder string) []string {
			return []string{"worktree", "add", "--no-track", "-b", branch, folder, start}
		}, nil
	case wire.WorkWorktreeDetached:
		if args.Branch != "" {
			return nil, wire.NewError(wire.CodeInvalid, "A detached worktree has no branch; name where it starts as the base.")
		}
		start, err := commitOf(ctx, p.Root, base)
		if err != nil {
			return nil, err
		}
		return func(folder string) []string {
			return []string{"worktree", "add", "--detach", folder, start}
		}, nil
	case wire.WorkWorktreeExistingBranch:
	default:
		return nil, wire.NewError(wire.CodeInvalid, "A worktree is made on a new branch, an existing branch, or detached.")
	}
	if args.Base != "" {
		return nil, wire.NewError(wire.CodeInvalid, "An existing branch is checked out where it is; leave the base empty.")
	}
	if args.Branch == "" {
		return nil, wire.NewError(wire.CodeInvalid, "Name the branch to check out.")
	}
	if err := plainRef(args.Branch); err != nil {
		return nil, err
	}
	local, err := refExists(ctx, p.Root, "refs/heads/"+args.Branch)
	if err != nil {
		return nil, failed("read the branches of "+p.Name, err)
	}
	if local {
		trees, err := listWorktrees(ctx, p.Root)
		if err != nil {
			return nil, failed("list the checkouts of "+p.Name, err)
		}
		for _, t := range trees {
			if t.branch == args.Branch {
				return nil, wire.NewError(wire.CodeBusy, args.Branch+" is checked out in "+t.path+"; open that checkout instead.")
			}
		}
		branch := args.Branch
		return func(folder string) []string {
			return []string{"worktree", "add", folder, branch}
		}, nil
	}
	remote, err := refExists(ctx, p.Root, "refs/remotes/"+args.Branch)
	if err != nil {
		return nil, failed("read the branches of "+p.Name, err)
	}
	if !remote {
		return nil, wire.NewError(wire.CodeNotFound, "There is no branch called "+args.Branch+".")
	}
	_, name, _ := strings.Cut(args.Branch, "/")
	if err := checkBranchName(ctx, p.Root, name); err != nil {
		return nil, err
	}
	if exists, err := refExists(ctx, p.Root, "refs/heads/"+name); err != nil {
		return nil, failed("read the branches of "+p.Name, err)
	} else if exists {
		return nil, wire.NewError(wire.CodeInvalid, "A local branch called "+name+" exists already; check out that one instead.")
	}
	tracked := args.Branch
	return func(folder string) []string {
		return []string{"worktree", "add", "--track", "-b", name, folder, tracked}
	}, nil
}

// dirName is a project name made safe as one folder name.
func dirName(name string) string {
	name = strings.Map(func(r rune) rune {
		if r == '/' || r == 0 || r == '\\' {
			return '-'
		}
		return r
	}, name)
	if name == "" || name == "." || name == ".." {
		return "project"
	}
	return name
}

// removeEmpty removes dir when it is empty and inside root, not root.
func removeEmpty(dir, root string) {
	if dir != root && within(root, dir) {
		_ = os.Remove(dir)
	}
}

// Environment files copied into a new worktree when asked, at most so
// many and so large.
const (
	envFilesMax = 32
	envFileSize = 1 << 20
)

// isEnvFile names the files CopyEnv copies: .env, .env.<anything> and
// .envrc.
func isEnvFile(name string) bool {
	return name == ".env" || name == ".envrc" || strings.HasPrefix(name, ".env.")
}

// copyEnv copies the untracked environment files of the checkout at from
// into the one at to, keeping their relative paths. Files inside an
// ignored folder (node_modules and the like) are not the project's own and
// stay; so do links, large files and files already in the new checkout.
func copyEnv(ctx context.Context, from, to string) []string {
	out, err := read(ctx, from, "ls-files", "-z", "--others", "--ignored", "--exclude=.env", "--exclude=.env.*", "--exclude=.envrc")
	if err != nil && !errors.Is(err, errTruncated) {
		return nil
	}
	var found []string
	dirs := map[string]bool{}
	for _, rel := range strings.Split(string(out), "\x00") {
		if rel == "" || !isEnvFile(filepath.Base(rel)) || !filepath.IsLocal(rel) || strings.ContainsAny(rel, "\n\"\\") {
			continue
		}
		if len(found) == envFilesMax*4 {
			break
		}
		found = append(found, rel)
		if dir := filepath.Dir(rel); dir != "." {
			dirs[dir] = true
		}
	}
	ignored := map[string]bool{}
	if len(dirs) > 0 {
		args := []string{"-c", "core.quotePath=false", "check-ignore", "--"}
		for dir := range dirs {
			args = append(args, "./"+dir)
		}
		out, err := call{dir: from, args: args, okExits: []int{1}, magic: true}.run(ctx)
		if err != nil {
			return nil
		}
		for _, line := range strings.Split(string(out), "\n") {
			if line != "" {
				ignored[strings.TrimPrefix(line, "./")] = true
			}
		}
	}
	var copied []string
	for _, rel := range found {
		if ignored[filepath.Dir(rel)] {
			continue
		}
		if len(copied) == envFilesMax {
			break
		}
		if copyFile(filepath.Join(from, rel), filepath.Join(to, rel), to) {
			copied = append(copied, filepath.ToSlash(rel))
		}
	}
	return copied
}

func copyFile(src, dst, root string) bool {
	st, err := os.Lstat(src)
	if err != nil || !st.Mode().IsRegular() || st.Size() > envFileSize {
		return false
	}
	dir := filepath.Dir(dst)
	if err := os.MkdirAll(dir, 0o755); err != nil || !within(root, canon(dir)) {
		return false
	}
	in, err := os.Open(src)
	if err != nil {
		return false
	}
	defer in.Close()
	w, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, st.Mode().Perm())
	if err != nil {
		return false
	}
	_, err = io.Copy(w, io.LimitReader(in, envFileSize))
	if cerr := w.Close(); err != nil || cerr != nil {
		os.Remove(dst)
		return false
	}
	return true
}

// RemoveWorktree removes a worktree's folder and record; its branch stays.
func (s *Service) RemoveWorktree(ctx context.Context, args wire.WorkWorktreeRemoveArgs) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	at, err := s.locateAny(ctx, args.Path)
	if err != nil {
		return err
	}
	if at.tree.path == at.trees[0].path {
		return wire.NewError(wire.CodeDenied, at.tree.path+" is the main checkout of "+at.project.Name+"; Oni never removes it.")
	}
	if at.tree.path != canon(args.Path) {
		return wire.NewError(wire.CodeInvalid, "Name the worktree by its own folder, "+at.tree.path+".")
	}
	chats := s.chatsIn(at.tree, at.trees)
	var busy []Chat
	for _, c := range chats {
		if c.busy() {
			busy = append(busy, c)
		}
	}
	if len(busy) > 0 {
		return wire.NewError(wire.CodeBusy, names(busy)+" "+isAre(busy)+" working in this worktree. Stop it first, then remove the worktree.")
	}
	missing := at.tree.prunable || !isDir(at.tree.path)
	if !args.Force {
		if len(chats) > 0 {
			return wire.NewError(wire.CodeBusy, names(chats)+" "+worksWork(chats)+" in this worktree. Move or delete the chat first, or remove the worktree with force.")
		}
		if at.tree.locked {
			return wire.NewError(wire.CodeDenied, "This worktree is locked. Unlock it first, or remove it with force.")
		}
		if !missing {
			st, err := s.status(ctx, at.tree.path, "")
			if err != nil {
				return err
			}
			if n := st.Status.Changed; n > 0 {
				return wire.NewError(wire.CodeDenied, "This worktree has "+plural(n, "changed file")+". Remove it with force to lose them.")
			}
		}
	}
	root := at.trees[0].path
	if missing {
		if _, err := write(ctx, root, "worktree", "prune"); err != nil {
			return failed("forget the missing worktree", err)
		}
	} else {
		cmd := []string{"worktree", "remove"}
		if args.Force {
			cmd = append(cmd, "--force")
			if at.tree.locked {
				cmd = append(cmd, "--force")
			}
		}
		if _, err := write(ctx, root, append(cmd, at.tree.path)...); err != nil {
			return failed("remove the worktree", err)
		}
	}
	if s.Worktrees != "" {
		removeEmpty(filepath.Dir(at.tree.path), canon(s.Worktrees))
	}
	return nil
}

// locateAny is locate for a checkout whose folder may be gone.
func (s *Service) locateAny(ctx context.Context, path string) (place, error) {
	at, err := s.locate(ctx, path)
	if err == nil {
		return at, nil
	}
	if !filepath.IsAbs(path) {
		return place{}, err
	}
	want := canon(path)
	list, lerr := s.load()
	if lerr != nil {
		return place{}, lerr
	}
	for _, p := range list {
		if !isDir(p.Root) {
			continue
		}
		trees, terr := listWorktrees(ctx, p.Root)
		if terr != nil {
			continue
		}
		for _, t := range trees {
			if t.path == want && (t.prunable || !isDir(t.path)) {
				return place{project: p, trees: trees, tree: t}, nil
			}
		}
	}
	return place{}, err
}

func isAre(chats []Chat) string {
	if len(chats) == 1 {
		return "is"
	}
	return "are"
}

func worksWork(chats []Chat) string {
	if len(chats) == 1 {
		return "works"
	}
	return "work"
}

func plural(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return itoa(n) + " " + what + "s"
}

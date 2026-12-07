package git

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"ryoku/oni/wire"
)

func itoa(n int) string { return strconv.Itoa(n) }

// plainRef refuses a ref the person typed that git could read as an
// option or that cannot be one line.
func plainRef(ref string) error {
	if ref == "" || strings.HasPrefix(ref, "-") || strings.ContainsAny(ref, "\x00\n\r") || len(ref) > 255 {
		return wire.NewError(wire.CodeInvalid, "A branch or commit is one word that does not start with a dash.")
	}
	return nil
}

// checkBranchName refuses a name git would not take as a new branch.
func checkBranchName(ctx context.Context, dir, name string) error {
	if err := plainRef(name); err != nil {
		return err
	}
	if strings.Contains(name, "@{") || name == "HEAD" {
		return wire.NewError(wire.CodeInvalid, name+" is not a branch name Git takes.")
	}
	if _, err := read(ctx, dir, "check-ref-format", "--branch", name); err != nil {
		var re *runError
		if errors.As(err, &re) && !re.timedOut {
			return wire.NewError(wire.CodeInvalid, name+" is not a branch name Git takes.")
		}
		return failed("check the branch name", err)
	}
	return nil
}

// refExists reports whether the full ref name exists.
func refExists(ctx context.Context, dir, ref string) (bool, error) {
	out, err := read(ctx, dir, "for-each-ref", "--format=%(refname)", ref)
	if err != nil {
		return false, err
	}
	for _, line := range strings.Split(string(out), "\n") {
		if line == ref {
			return true, nil
		}
	}
	return false, nil
}

// commitOf resolves a branch or commit the person named to a commit.
func commitOf(ctx context.Context, dir, ref string) (string, error) {
	if err := plainRef(ref); err != nil {
		return "", err
	}
	line, err := readLine(ctx, dir, "rev-parse", "--verify", "--quiet", "--end-of-options", ref+"^{commit}")
	if err != nil || line == "" {
		var re *runError
		if err == nil || (errors.As(err, &re) && !re.timedOut) {
			return "", wire.NewError(wire.CodeNotFound, "There is no branch or commit called "+ref+".")
		}
		return "", failed("find "+ref, err)
	}
	return line, nil
}

// branchFormat is one for-each-ref record: fields split by NUL, records by
// newline (a ref name holds neither).
const branchFormat = "%(refname)%00%(objectname)%00%(upstream:short)%00%(upstream:track,nobracket)%00%(HEAD)%00%(worktreepath)%00%(symref)"

// Branches lists branches, most recently committed first.
func (s *Service) Branches(ctx context.Context, args wire.WorkBranchesArgs) (wire.WorkBranchesResult, error) {
	dir, err := s.dirOf(ctx, args.Path, args.Project)
	if err != nil {
		return wire.WorkBranchesResult{}, err
	}
	refs := []string{"refs/heads"}
	if args.Remote {
		refs = append(refs, "refs/remotes")
	}
	out, err := read(ctx, dir, append([]string{"for-each-ref", "--format=" + branchFormat, "--sort=-committerdate"}, refs...)...)
	if err != nil && !errors.Is(err, errTruncated) {
		return wire.WorkBranchesResult{}, failed("list the branches", err)
	}
	res := wire.WorkBranchesResult{Branches: []wire.WorkBranch{}, Truncated: err != nil}
	query := strings.ToLower(args.Query)
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Split(line, "\x00")
		if len(f) != 7 || f[6] != "" {
			continue
		}
		b := wire.WorkBranch{Target: f[1], Upstream: f[2], Current: f[4] == "*", Worktree: f[5]}
		if b.Worktree != "" {
			b.Worktree = canon(b.Worktree)
		}
		switch {
		case strings.HasPrefix(f[0], "refs/heads/"):
			b.Name, b.Kind = strings.TrimPrefix(f[0], "refs/heads/"), wire.WorkRefBranch
		case strings.HasPrefix(f[0], "refs/remotes/"):
			b.Name, b.Kind = strings.TrimPrefix(f[0], "refs/remotes/"), wire.WorkRefRemote
		default:
			continue
		}
		b.Ahead, b.Behind, b.Gone = parseTrack(f[3])
		if query != "" && !strings.Contains(strings.ToLower(b.Name), query) {
			continue
		}
		if len(res.Branches) == wire.WorkBranchesMax {
			res.Truncated = true
			break
		}
		res.Branches = append(res.Branches, b)
	}
	return res, nil
}

// parseTrack reads "ahead 2, behind 1" or "gone".
func parseTrack(track string) (ahead, behind int, gone bool) {
	if track == "gone" {
		return 0, 0, true
	}
	for _, part := range strings.Split(track, ",") {
		word, n, _ := strings.Cut(strings.TrimSpace(part), " ")
		v, _ := strconv.Atoi(n)
		switch word {
		case "ahead":
			ahead = v
		case "behind":
			behind = v
		}
	}
	return
}

// dirOf is the checkout a branch question is about: the one holding path,
// or the project's main checkout.
func (s *Service) dirOf(ctx context.Context, path, projectID string) (string, error) {
	if path != "" {
		at, err := s.locate(ctx, path)
		if err != nil {
			return "", err
		}
		return at.tree.path, nil
	}
	p, err := s.find(projectID)
	if err != nil {
		return "", err
	}
	if !isDir(p.Root) {
		return "", wire.NewError(wire.CodeNotFound, "The project's folder "+p.Root+" is gone.")
	}
	return p.Root, nil
}

// Switch switches a checkout to another branch.
func (s *Service) Switch(ctx context.Context, args wire.WorkSwitchArgs) (wire.WorkCheckout, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	at, err := s.locate(ctx, args.Path)
	if err != nil {
		return wire.WorkCheckout{}, err
	}
	dir := at.tree.path
	var busy []Chat
	for _, c := range s.chatsIn(at.tree, at.trees) {
		if c.busy() {
			busy = append(busy, c)
		}
	}
	if len(busy) > 0 {
		return wire.WorkCheckout{}, wire.NewError(wire.CodeBusy, names(busy)+" "+isAre(busy)+" working in this checkout. Wait for it to finish or stop it, then switch branches.")
	}
	if err := plainRef(args.Branch); err != nil {
		return wire.WorkCheckout{}, err
	}
	var cmd []string
	switch {
	case args.Create:
		if err := checkBranchName(ctx, dir, args.Branch); err != nil {
			return wire.WorkCheckout{}, err
		}
		if exists, err := refExists(ctx, dir, "refs/heads/"+args.Branch); err != nil {
			return wire.WorkCheckout{}, failed("read the branches", err)
		} else if exists {
			return wire.WorkCheckout{}, wire.NewError(wire.CodeInvalid, "A branch called "+args.Branch+" exists already.")
		}
		cmd = []string{"switch", "--no-track", "-c", args.Branch}
	default:
		local, err := refExists(ctx, dir, "refs/heads/"+args.Branch)
		if err != nil {
			return wire.WorkCheckout{}, failed("read the branches", err)
		}
		if local {
			if at.tree.branch == args.Branch {
				return s.checkout(ctx, at.project, at.tree, at.trees), nil
			}
			for _, t := range at.trees {
				if t.branch == args.Branch {
					return wire.WorkCheckout{}, wire.NewError(wire.CodeBusy, args.Branch+" is checked out in "+t.path+"; open that checkout instead.")
				}
			}
			cmd = []string{"switch", "--no-guess", args.Branch}
			break
		}
		remote, err := refExists(ctx, dir, "refs/remotes/"+args.Branch)
		if err != nil {
			return wire.WorkCheckout{}, failed("read the branches", err)
		}
		if !remote {
			return wire.WorkCheckout{}, wire.NewError(wire.CodeNotFound, "There is no branch called "+args.Branch+".")
		}
		_, name, _ := strings.Cut(args.Branch, "/")
		if exists, err := refExists(ctx, dir, "refs/heads/"+name); err != nil {
			return wire.WorkCheckout{}, failed("read the branches", err)
		} else if exists || name == "" {
			return wire.WorkCheckout{}, wire.NewError(wire.CodeInvalid, "A local branch called "+name+" exists already; switch to it instead.")
		}
		cmd = []string{"switch", "--track", args.Branch}
	}
	if _, err := write(ctx, dir, cmd...); err != nil {
		return wire.WorkCheckout{}, switchFailed(args.Branch, err)
	}
	trees, err := listWorktrees(ctx, at.trees[0].path)
	if err != nil {
		return wire.WorkCheckout{}, failed("list the checkouts", err)
	}
	for _, t := range trees {
		if t.path == dir {
			return s.checkout(ctx, at.project, t, trees), nil
		}
	}
	return wire.WorkCheckout{}, wire.NewError(wire.CodeUnavailable, "Git switched but no longer lists the checkout.")
}

// switchFailed says why git refused to switch, naming the files changes
// would be lost in.
func switchFailed(branch string, err error) error {
	var re *runError
	if !errors.As(err, &re) || re.timedOut {
		return failed("switch to "+branch, err)
	}
	if strings.Contains(re.stderr, "would be overwritten") {
		var files []string
		for _, line := range strings.Split(re.stderr, "\n") {
			if strings.HasPrefix(line, "\t") {
				files = append(files, strings.TrimSpace(line))
			}
		}
		list := strings.Join(files, ", ")
		if len(files) > 5 {
			list = strings.Join(files[:5], ", ") + " and " + itoa(len(files)-5) + " more"
		}
		if list == "" {
			return wire.NewError(wire.CodeDenied, "Switching to "+branch+" would overwrite changed files. Commit them or set them aside first.")
		}
		return wire.NewError(wire.CodeDenied, "Switching to "+branch+" would overwrite your changes to "+list+". Commit them or set them aside first.")
	}
	return failed("switch to "+branch, err)
}

package updater

import (
	"crypto/sha256"
	"fmt"
	"os/exec"
	"ryoku-cli/internal/sys"
	i18n "ryoku-i18n"
	"slices"
	"strings"
)

type checkoutEdits struct {
	files, staged []string
	fingerprint   string
	ambiguous     bool
}

// The status bytes distinguish staged edits even when a working copy matches
// HEAD again. A second version of a staged file cannot be restored unstaged.
func trackedEdits(repo string) (checkoutEdits, error) {
	var edits checkoutEdits
	status, err := sys.RunOut("git", "-C", repo, "status", "--porcelain=v1", "-z", "--no-renames", "--untracked-files=no", "--ignore-submodules=none")
	if err != nil {
		return edits, err
	}
	for _, entry := range nulPaths(status) {
		if len(entry) < 4 || entry[2] != ' ' {
			return edits, fmt.Errorf(i18n.T("Cannot read the checkout's local changes"))
		}
		edits.files = append(edits.files, entry[3:])
		switch entry[:2] {
		case "A ", "M ", "D ", "T ":
			edits.staged = append(edits.staged, entry[3:])
		case " M", " D", " T":
		default:
			edits.ambiguous = true
		}
	}
	if len(edits.files) == 0 || edits.ambiguous {
		return edits, nil
	}
	hash := sha256.New()
	hash.Write([]byte(status))
	for _, args := range [][]string{
		{"rev-parse", "--abbrev-ref", "HEAD"},
		{"rev-parse", "--verify", "HEAD"},
		{"diff", "--no-ext-diff", "--no-textconv", "--no-renames", "--binary", "HEAD", "--"},
	} {
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		cmd.Stdout = hash
		if err := cmd.Run(); err != nil {
			return edits, err
		}
	}
	edits.fingerprint = string(hash.Sum(nil))
	return edits, nil
}

func nulPaths(out string) []string {
	if out == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(out, "\x00"), "\x00")
}

// File/directory replacements also collide with files below the changed path.
func overlappingPaths(local, changed []string) []string {
	paths := map[string]bool{}
	for _, path := range changed {
		paths[path] = true
		for i, c := range path {
			if c == '/' {
				paths[path[:i+1]] = true
			}
		}
	}
	var overlap []string
	for _, path := range local {
		path = strings.TrimSuffix(path, "/")
		match := paths[path] || paths[path+"/"]
		for i, c := range path {
			if c == '/' && paths[path[:i]] {
				match = true
			}
		}
		if match {
			overlap = append(overlap, path)
		}
	}
	return overlap
}

func prepareCheckout(repo, ch, commit string) (bool, error) {
	edits, err := trackedEdits(repo)
	if err != nil {
		return false, err
	}
	if edits.ambiguous {
		progress.logf(i18n.T("Keeping the checkout as it is. Resolve or stash the separate staged and working copies first."))
		return false, nil
	}
	out, err := sys.RunOut("git", "-C", repo, "diff", "--name-only", "--no-renames", "-z", "HEAD", commit, "--")
	if err != nil {
		return false, err
	}
	changed := nulPaths(out)
	overlap := overlappingPaths(edits.files, changed)
	if len(edits.files) > 0 {
		if err := edits.checkUntracked(repo, changed); err != nil {
			return false, err
		}
		if !consentStash(repo, ch, edits.files) || (len(overlap) > 0 && !consentOverlap(repo, ch, overlap)) {
			progress.logf(i18n.T("Kept the uncommitted changes in %s, so the checkout stays on %s"), repo, gitShort(repo, "HEAD"))
			return false, nil
		}
	}
	if ok, err := edits.stillCurrent(repo, changed); err != nil || !ok || len(edits.files) == 0 {
		return ok, err
	}

	// create returns our exact object without touching the checkout or stash
	// stack. Leave unrelated worktree bytes in place. Only an approved overlap
	// needs a persistent stash, so no path ever pops another person's stash.
	stash, err := sys.RunOut("git", "-C", repo, "-c", "user.name=ryoku", "-c", "user.email=ryoku@localhost", "stash", "create")
	stash = strings.TrimSpace(stash)
	if err != nil || stash == "" {
		progress.logf(i18n.T("Could not save the local changes, so the checkout stays as it is"))
		return false, nil
	}
	if _, err := sys.RunOut("git", "-C", repo, "diff", "--quiet", "--no-ext-diff", "--ignore-submodules=none", stash, "--"); err != nil {
		progress.logf(i18n.T("The stash does not match the checkout. No local files were changed."))
		return false, nil
	}
	if len(overlap) > 0 {
		if err := sys.Run("git", "-C", repo, "-c", "user.name=ryoku", "-c", "user.email=ryoku@localhost",
			"stash", "store", "-m", "ryoku update: tracked local edits", stash); err != nil {
			return false, err
		}
		progress.logf(i18n.T("Saved the local edits to %s in stash %s"), previewPaths(overlap, 4), stash)
	}
	if ok, err := edits.stillCurrent(repo, changed); err != nil || !ok {
		return ok, err
	}
	if len(overlap) > 0 {
		args := []string{"-C", repo, "--literal-pathspecs", "restore", "--source=HEAD", "--staged", "--worktree", "--"}
		if err := sys.Run("git", append(args, overlap...)...); err != nil {
			return false, err
		}
		edits.staged = slices.DeleteFunc(edits.staged, func(path string) bool { return slices.Contains(overlap, path) })
	}
	if len(edits.staged) > 0 {
		args := []string{"-C", repo, "--literal-pathspecs", "restore", "--staged", "--source=HEAD", "--"}
		if err := sys.Run("git", append(args, edits.staged...)...); err != nil {
			return false, err
		}
	}
	return true, nil
}

func (edits checkoutEdits) checkUntracked(repo string, changed []string) error {
	// Include ignored files. Even reset --keep can overwrite one, and restoring
	// a staged deletion can overwrite a new, untracked copy of the same path.
	others, err := sys.RunOut("git", "-C", repo, "ls-files", "--others", "-z")
	if err != nil {
		return err
	}
	if collisions := overlappingPaths(nulPaths(others), append(slices.Clone(changed), edits.staged...)); len(collisions) > 0 {
		return fmt.Errorf(i18n.T("Move the untracked files in the way of the update first: %s"), previewPaths(collisions, len(collisions)))
	}
	return nil
}

func (edits checkoutEdits) stillCurrent(repo string, changed []string) (bool, error) {
	if err := edits.checkUntracked(repo, changed); err != nil {
		return false, err
	}
	current, err := trackedEdits(repo)
	if err != nil {
		return false, err
	}
	if current.ambiguous || edits.fingerprint != current.fingerprint {
		progress.logf(i18n.T("The checkout changed while waiting for confirmation. Run the update again to review the new changes."))
		return false, nil
	}

	return true, nil
}

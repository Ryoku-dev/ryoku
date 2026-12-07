package git

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"ryoku/oni/wire"
)

// entry is one changed path of git status --porcelain=v2.
type entry struct {
	kind byte // '1' changed, '2' renamed or copied, 'u' conflict, '?' untracked
	x, y byte
	path string
	orig string
}

// porcelain is what git status --porcelain=v2 --branch says.
type porcelain struct {
	oid      string
	branch   string
	detached bool
	upstream string
	ahead    int
	behind   int
	entries  []entry
}

func parsePorcelain(out []byte) porcelain {
	var p porcelain
	fields := strings.Split(string(out), "\x00")
	for i := 0; i < len(fields); i++ {
		f := fields[i]
		if f == "" {
			continue
		}
		switch f[0] {
		case '#':
			key, value, _ := strings.Cut(strings.TrimPrefix(f, "# "), " ")
			switch key {
			case "branch.oid":
				if value != "(initial)" {
					p.oid = value
				}
			case "branch.head":
				if value == "(detached)" {
					p.detached = true
				} else {
					p.branch = value
				}
			case "branch.upstream":
				p.upstream = value
			case "branch.ab":
				a, b, _ := strings.Cut(value, " ")
				p.ahead, _ = strconv.Atoi(strings.TrimPrefix(a, "+"))
				p.behind, _ = strconv.Atoi(strings.TrimPrefix(b, "-"))
			}
		case '1':
			if parts := strings.SplitN(f, " ", 9); len(parts) == 9 && len(parts[1]) == 2 {
				p.entries = append(p.entries, entry{kind: '1', x: parts[1][0], y: parts[1][1], path: parts[8]})
			}
		case '2':
			if parts := strings.SplitN(f, " ", 10); len(parts) == 10 && len(parts[1]) == 2 {
				e := entry{kind: '2', x: parts[1][0], y: parts[1][1], path: parts[9]}
				if i+1 < len(fields) {
					i++
					e.orig = fields[i]
				}
				p.entries = append(p.entries, e)
			}
		case 'u':
			if parts := strings.SplitN(f, " ", 11); len(parts) == 11 && len(parts[1]) == 2 {
				p.entries = append(p.entries, entry{kind: 'u', x: parts[1][0], y: parts[1][1], path: parts[10]})
			}
		case '?':
			p.entries = append(p.entries, entry{kind: '?', path: strings.TrimPrefix(f, "? ")})
		}
	}
	return p
}

// letter is the change kind of e.
func (e entry) letter() string {
	switch e.kind {
	case 'u':
		return wire.WorkChangeConflict
	case '?':
		return wire.WorkChangeUntracked
	case '2':
		if e.x == 'R' || e.x == 'C' {
			return string(e.x)
		}
	}
	if e.y != '.' {
		return string(e.y)
	}
	return string(e.x)
}

// numstat is one line count of git diff --numstat -z.
type numstat struct {
	added, removed int
	binary         bool
	orig           string
}

func parseNumstat(out []byte) map[string]numstat {
	stats := map[string]numstat{}
	fields := strings.Split(string(out), "\x00")
	for i := 0; i < len(fields); i++ {
		parts := strings.SplitN(fields[i], "\t", 3)
		if len(parts) != 3 {
			continue
		}
		n := numstat{binary: parts[0] == "-"}
		n.added, _ = strconv.Atoi(parts[0])
		n.removed, _ = strconv.Atoi(parts[1])
		path := parts[2]
		if path == "" && i+2 < len(fields) {
			n.orig, path = fields[i+1], fields[i+2]
			i += 2
		}
		stats[path] = n
	}
	return stats
}

// emptyTree is the hash of the empty tree in the repository's object
// format, what an unborn HEAD is compared with.
func emptyTree(ctx context.Context, dir string) (string, error) {
	return readLine(ctx, dir, "hash-object", "-t", "tree", os.DevNull)
}

// untrackedLines counts an untracked file's lines, as diff would show it
// added; large files and anything but a regular file count nothing.
func untrackedLines(dir, rel string) (int, bool) {
	if !filepath.IsLocal(rel) {
		return 0, false
	}
	f, err := os.Open(filepath.Join(dir, rel))
	if err != nil {
		return 0, false
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() > 1<<20 {
		return 0, false
	}
	data, err := io.ReadAll(io.LimitReader(f, 1<<20))
	if err != nil {
		return 0, false
	}
	if bytes.IndexByte(data[:min(len(data), 8000)], 0) >= 0 {
		return 0, true
	}
	n := bytes.Count(data, []byte{'\n'})
	if len(data) > 0 && data[len(data)-1] != '\n' {
		n++
	}
	return n, false
}

// untrackedCounted is how many untracked files get their lines counted.
const untrackedCounted = 200

// operation names a merge, rebase or the like stopped halfway in the
// checkout at dir.
func operation(dir string) string {
	gitDir := filepath.Join(dir, ".git")
	if st, err := os.Lstat(gitDir); err == nil && st.Mode().IsRegular() {
		data, err := os.ReadFile(gitDir)
		if err != nil {
			return ""
		}
		line, _, _ := strings.Cut(string(data), "\n")
		target, ok := strings.CutPrefix(strings.TrimSpace(line), "gitdir: ")
		if !ok {
			return ""
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(dir, target)
		}
		gitDir = target
	}
	for _, c := range []struct{ file, op string }{
		{"rebase-merge", wire.WorkOpRebase}, {"rebase-apply", wire.WorkOpRebase},
		{"MERGE_HEAD", wire.WorkOpMerge}, {"CHERRY_PICK_HEAD", wire.WorkOpCherryPick},
		{"REVERT_HEAD", wire.WorkOpRevert}, {"BISECT_LOG", wire.WorkOpBisect},
	} {
		if _, err := os.Lstat(filepath.Join(gitDir, c.file)); err == nil {
			return c.op
		}
	}
	return ""
}

// Status lists a checkout's changed files.
func (s *Service) Status(ctx context.Context, args wire.WorkStatusArgs) (wire.WorkStatusResult, error) {
	at, err := s.locate(ctx, args.Path)
	if err != nil {
		return wire.WorkStatusResult{}, err
	}
	return s.status(ctx, at.tree.path, args.Base)
}

// status reads the checkout at dir: uncommitted changes against HEAD, or
// everything since it left base.
func (s *Service) status(ctx context.Context, dir, base string) (wire.WorkStatusResult, error) {
	out, err := read(ctx, dir, "status", "--porcelain=v2", "-z", "--branch", "--untracked-files=all")
	truncated := errors.Is(err, errTruncated)
	if err != nil && !truncated {
		return wire.WorkStatusResult{}, failed("read the status of "+dir, err)
	}
	p := parsePorcelain(out)
	res := wire.WorkStatusResult{Path: dir, Branch: p.branch, Head: p.oid, Base: base, Files: []wire.WorkFileChange{}, Truncated: truncated}
	st := &res.Status
	st.Upstream, st.Ahead, st.Behind = p.upstream, p.ahead, p.behind
	st.Operation = operation(dir)
	st.Checked = time.Now().UTC()
	for _, e := range p.entries {
		switch e.kind {
		case '?':
			st.Untracked++
		case 'u':
			st.Conflicted++
		default:
			if e.x != '.' {
				st.Staged++
			}
			if e.y != '.' {
				st.Modified++
			}
		}
	}
	if base != "" {
		return s.statusSince(ctx, dir, base, res)
	}
	against := p.oid
	if against == "" {
		if against, err = emptyTree(ctx, dir); err != nil {
			return wire.WorkStatusResult{}, failed("read the status of "+dir, err)
		}
	}
	numOut, err := read(ctx, dir, "diff", "--numstat", "-z", "-M", "--no-ext-diff", "--no-textconv", against)
	if err != nil && !errors.Is(err, errTruncated) {
		return wire.WorkStatusResult{}, failed("count the changed lines in "+dir, err)
	}
	stats := parseNumstat(numOut)
	counted := 0
	for _, e := range p.entries {
		f := wire.WorkFileChange{Path: e.path, OldPath: e.orig, Status: e.letter(), Staged: e.kind != '?' && e.kind != 'u' && e.x != '.'}
		if n, ok := stats[e.path]; ok {
			f.Added, f.Removed, f.Binary = n.added, n.removed, n.binary
		} else if e.kind == '?' && counted < untrackedCounted {
			counted++
			f.Added, f.Binary = untrackedLines(dir, e.path)
		}
		addFile(&res, f)
	}
	return res, nil
}

// statusSince fills res with the changes since the checkout left base.
func (s *Service) statusSince(ctx context.Context, dir, base string, res wire.WorkStatusResult) (wire.WorkStatusResult, error) {
	commit, err := commitOf(ctx, dir, base)
	if err != nil {
		return wire.WorkStatusResult{}, err
	}
	mb, err := readLine(ctx, dir, "merge-base", commit, "HEAD")
	if err != nil || mb == "" {
		var re *runError
		if err == nil || (errors.As(err, &re) && !re.timedOut) {
			return wire.WorkStatusResult{}, wire.NewError(wire.CodeInvalid, "This checkout and "+base+" share no history.")
		}
		return wire.WorkStatusResult{}, failed("compare with "+base, err)
	}
	if counts, err := readLine(ctx, dir, "rev-list", "--left-right", "--count", commit+"...HEAD"); err == nil {
		b, a, _ := strings.Cut(counts, "\t")
		res.Status.BehindBase, _ = strconv.Atoi(b)
		res.Status.AheadBase, _ = strconv.Atoi(a)
	}
	names, err := read(ctx, dir, "diff", "--name-status", "-z", "-M", "--no-ext-diff", "--no-textconv", mb)
	if err != nil && !errors.Is(err, errTruncated) {
		return wire.WorkStatusResult{}, failed("compare with "+base, err)
	}
	res.Truncated = res.Truncated || err != nil
	numOut, err := read(ctx, dir, "diff", "--numstat", "-z", "-M", "--no-ext-diff", "--no-textconv", mb)
	if err != nil && !errors.Is(err, errTruncated) {
		return wire.WorkStatusResult{}, failed("count the changed lines in "+dir, err)
	}
	stats := parseNumstat(numOut)
	fields := strings.Split(string(names), "\x00")
	for i := 0; i+1 < len(fields); i++ {
		letter := fields[i]
		if letter == "" {
			continue
		}
		f := wire.WorkFileChange{Status: letter[:1], Path: fields[i+1]}
		i++
		if (f.Status == "R" || f.Status == "C") && i+1 < len(fields) {
			f.OldPath, f.Path = f.Path, fields[i+1]
			i++
		}
		if n, ok := stats[f.Path]; ok {
			f.Added, f.Removed, f.Binary = n.added, n.removed, n.binary
		}
		addFile(&res, f)
	}
	untracked, err := read(ctx, dir, "ls-files", "-z", "--others", "--exclude-standard")
	if err != nil && !errors.Is(err, errTruncated) {
		return wire.WorkStatusResult{}, failed("list the new files in "+dir, err)
	}
	counted := 0
	for _, path := range strings.Split(string(untracked), "\x00") {
		if path == "" {
			continue
		}
		f := wire.WorkFileChange{Path: path, Status: wire.WorkChangeUntracked}
		if counted < untrackedCounted {
			counted++
			f.Added, f.Binary = untrackedLines(dir, path)
		}
		addFile(&res, f)
	}
	return res, nil
}

// addFile counts f in r's totals and lists it while the list has room.
func addFile(r *wire.WorkStatusResult, f wire.WorkFileChange) {
	r.Status.Changed++
	r.Status.Added += f.Added
	r.Status.Removed += f.Removed
	if len(r.Files) == wire.WorkFilesMax {
		r.Truncated = true
		return
	}
	r.Files = append(r.Files, f)
}

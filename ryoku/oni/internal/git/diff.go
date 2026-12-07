package git

import (
	"context"
	"errors"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"ryoku/oni/wire"
)

// Caps of one file's diff: git's output read, and one line's text kept.
const (
	diffCap  = 2 << 20
	lineText = 4 << 10
)

var hunkHeader = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)

// parseDiff reads unified diff output into hunks, keeping at most limit
// lines.
func parseDiff(out []byte, limit int, d *wire.WorkFileDiff) {
	var h *wire.WorkHunk
	var oldN, newN, kept int
	for _, line := range strings.Split(string(out), "\n") {
		if m := hunkHeader.FindStringSubmatch(line); m != nil {
			if kept >= limit {
				d.Truncated = true
				return
			}
			d.Hunks = append(d.Hunks, wire.WorkHunk{
				Header: line, OldStart: atoi(m[1]), OldLines: count(m[2]), NewStart: atoi(m[3]), NewLines: count(m[4]), Lines: []wire.WorkDiffLine{},
			})
			h = &d.Hunks[len(d.Hunks)-1]
			oldN, newN = h.OldStart, h.NewStart
			continue
		}
		if strings.HasPrefix(line, "diff --git ") {
			h = nil
			continue
		}
		if h == nil {
			if strings.HasPrefix(line, "Binary files ") || strings.HasPrefix(line, "GIT binary patch") {
				d.Binary = true
			}
			continue
		}
		if line == "" {
			continue
		}
		var l wire.WorkDiffLine
		switch line[0] {
		case ' ':
			l = wire.WorkDiffLine{Kind: wire.WorkLineContext, Old: oldN, New: newN}
			oldN++
			newN++
		case '+':
			l = wire.WorkDiffLine{Kind: wire.WorkLineAdd, New: newN}
			newN++
			d.Added++
		case '-':
			l = wire.WorkDiffLine{Kind: wire.WorkLineDel, Old: oldN}
			oldN++
			d.Removed++
		default:
			// "\ No newline at end of file" and anything else git adds.
			continue
		}
		if kept >= limit {
			d.Truncated = true
			return
		}
		text := line[1:]
		if len(text) > lineText {
			text = strings.ToValidUTF8(text[:lineText], "")
		}
		l.Text = text
		h.Lines = append(h.Lines, l)
		kept++
	}
}

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }

// count is a hunk header's line count, 1 when git leaves it out.
func count(s string) int {
	if s == "" {
		return 1
	}
	return atoi(s)
}

// Diff returns one file's diff against HEAD, or against where the
// checkout left a base.
func (s *Service) Diff(ctx context.Context, args wire.WorkDiffArgs) (wire.WorkFileDiff, error) {
	at, err := s.locate(ctx, args.Path)
	if err != nil {
		return wire.WorkFileDiff{}, err
	}
	dir := at.tree.path
	file := args.File
	if filepath.IsAbs(file) {
		rel, err := filepath.Rel(dir, filepath.Join(canon(filepath.Dir(file)), filepath.Base(file)))
		if err != nil {
			rel = ".."
		}
		file = rel
	}
	file = filepath.ToSlash(filepath.Clean(file))
	if args.File == "" || !filepath.IsLocal(file) || strings.ContainsAny(file, "\x00\n") || file == ".git" || strings.HasPrefix(file, ".git/") {
		return wire.WorkFileDiff{}, wire.NewError(wire.CodeInvalid, "Name a file by its path inside the checkout.")
	}
	var against string
	if args.Base != "" {
		commit, err := commitOf(ctx, dir, args.Base)
		if err != nil {
			return wire.WorkFileDiff{}, err
		}
		if against, err = readLine(ctx, dir, "merge-base", commit, "HEAD"); err != nil || against == "" {
			return wire.WorkFileDiff{}, wire.NewError(wire.CodeInvalid, "This checkout and "+args.Base+" share no history.")
		}
	} else if against, err = readLine(ctx, dir, "rev-parse", "--verify", "--quiet", "HEAD"); err != nil || against == "" {
		if against, err = emptyTree(ctx, dir); err != nil {
			return wire.WorkFileDiff{}, failed("diff "+file, err)
		}
	}
	d := wire.WorkFileDiff{Path: file, Hunks: []wire.WorkHunk{}}
	st, err := read(ctx, dir, "status", "--porcelain=v2", "-z", "--untracked-files=all")
	if errors.Is(err, errTruncated) {
		err = nil
	}
	if err != nil {
		return wire.WorkFileDiff{}, failed("diff "+file, err)
	}
	paths := []string{file}
	untracked := false
	for _, e := range parsePorcelain(st).entries {
		if e.path != file {
			continue
		}
		d.Status = e.letter()
		untracked = e.kind == '?'
		if e.orig != "" {
			d.OldPath = e.orig
			paths = []string{e.orig, file}
		}
	}
	var c call
	if untracked {
		c = call{dir: dir, args: []string{"diff", "--no-index", "--no-color", "--no-ext-diff", "--no-textconv", "-U3", "--", "/dev/null", file}, okExits: []int{1}, cap: diffCap}
	} else {
		c = call{dir: dir, args: append([]string{"diff", "--no-color", "--no-ext-diff", "--no-textconv", "-M", "-U3", against, "--"}, paths...), cap: diffCap}
	}
	out, err := c.run(ctx)
	if errors.Is(err, errTruncated) {
		d.Truncated = true
	} else if err != nil {
		return wire.WorkFileDiff{}, failed("diff "+file, err)
	}
	parseDiff(out, wire.WorkDiffLinesMax, &d)
	if d.Status == "" {
		d.Status = diffStatus(out)
	}
	if d.Status == "" {
		return wire.WorkFileDiff{}, wire.NewError(wire.CodeNotFound, file+" has no changes.")
	}
	return d, nil
}

// diffStatus reads the change kind from a diff's header, for a file
// status does not list (changed since a base, committed).
func diffStatus(out []byte) string {
	for _, line := range strings.Split(string(out), "\n") {
		switch {
		case strings.HasPrefix(line, "@@"):
			return wire.WorkChangeModified
		case strings.HasPrefix(line, "new file mode"):
			return wire.WorkChangeAdded
		case strings.HasPrefix(line, "deleted file mode"):
			return wire.WorkChangeDeleted
		case strings.HasPrefix(line, "rename from"):
			return wire.WorkChangeRenamed
		case strings.HasPrefix(line, "Binary files"):
			return wire.WorkChangeModified
		}
	}
	return ""
}

// Log returns a checkout's latest commits, newest first.
func (s *Service) Log(ctx context.Context, args wire.WorkLogArgs) (wire.WorkLogResult, error) {
	at, err := s.locate(ctx, args.Path)
	if err != nil {
		return wire.WorkLogResult{}, err
	}
	limit := args.Limit
	if limit < 0 || limit > wire.WorkLogMax {
		return wire.WorkLogResult{}, wire.NewError(wire.CodeInvalid, "A log shows 1 to "+itoa(wire.WorkLogMax)+" commits.")
	}
	if limit == 0 {
		limit = 20
	}
	res := wire.WorkLogResult{Commits: []wire.WorkCommit{}}
	head, err := call{dir: at.tree.path, args: []string{"rev-parse", "--verify", "--quiet", "HEAD"}, okExits: []int{1}}.run(ctx)
	if err != nil {
		return wire.WorkLogResult{}, failed("read the log of "+at.tree.path, err)
	}
	if strings.TrimSpace(string(head)) == "" {
		return res, nil
	}
	out, err := read(ctx, at.tree.path, "log", "-n", itoa(limit), "--no-color", "--format=%H%x00%P%x00%an%x00%ae%x00%at%x00%s%x1e", "HEAD", "--")
	if err != nil && !errors.Is(err, errTruncated) {
		return wire.WorkLogResult{}, failed("read the log of "+at.tree.path, err)
	}
	for _, rec := range strings.Split(string(out), "\x1e") {
		f := strings.Split(strings.TrimLeft(rec, "\n"), "\x00")
		if len(f) != 6 {
			continue
		}
		c := wire.WorkCommit{Hash: f[0], Author: f[2], Email: f[3], Subject: f[5]}
		if f[1] != "" {
			c.Parents = strings.Fields(f[1])
		}
		if sec, err := strconv.ParseInt(f[4], 10, 64); err == nil {
			c.Time = time.Unix(sec, 0).UTC()
		}
		res.Commits = append(res.Commits, c)
	}
	return res, nil
}

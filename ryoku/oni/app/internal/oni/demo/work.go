package demo

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"ryoku/oni/app/internal/paths"
	"ryoku/oni/wire"
)

// Work in the demo: two projects with their checkouts, branches, changes
// and commits; the chats seeded in chat_threads.go work in its folders, kept in memory and changed by the work ops as onid would
// change the person's repositories. The folders are under the home this
// process started with, as the preview daemon's are, and nothing on disk
// is read or written.

// DemoWorkProject is the id of the demo's main Work project.
const DemoWorkProject = "hyperion"

var (
	workHome      = paths.Home()
	workRoot      = filepath.Join(workHome, "Work", "hyperion")
	workTunes     = filepath.Join(workHome, "Work", "ryotunes-gio")
	workTreesRoot = filepath.Join(workHome, ".local", "share", "ryoku", "oni", "worktrees")
)

type workBook struct {
	projects []wire.WorkProject
	// checkouts by project id, main first
	checkouts map[string][]*workCheckout
	branches  map[string][]wire.WorkBranch
	commits   []wire.WorkCommit
}

type workCheckout struct {
	info  wire.WorkCheckout
	files []wire.WorkFileChange
}

var workBooks = struct {
	sync.Mutex
	of map[*Daemon]*workBook
}{of: map[*Daemon]*workBook{}}

// work is d's projects, seeded on first use; call it with d's lock held.
func (d *Daemon) work() *workBook {
	workBooks.Lock()
	defer workBooks.Unlock()
	w := workBooks.of[d]
	if w == nil {
		w = d.seedWork()
		workBooks.of[d] = w
	}
	return w
}

func (d *Daemon) seedWork() *workBook {
	now := d.now().UTC()
	created := now.Add(-72 * time.Hour)
	w := &workBook{checkouts: map[string][]*workCheckout{}, branches: map[string][]wire.WorkBranch{}}
	w.projects = []wire.WorkProject{
		{ID: "hyperion", Name: "hyperion", Root: workRoot, Git: true, Branch: "hyperion", Created: created},
		{ID: "ryotunes", Name: "ryotunes-gio", Root: workTunes, Git: true, Branch: "main", Created: created},
	}
	tree := func(name string) string { return filepath.Join(workTreesRoot, "hyperion", name) }
	pnpm := []wire.WorkFileChange{
		{Path: "account/package.json", Status: wire.WorkChangeModified, Added: 4, Removed: 2},
		{Path: "package.json", Status: wire.WorkChangeModified, Added: 3, Removed: 1},
		{Path: "pnpm-workspace.yaml", Status: wire.WorkChangeAdded, Added: 4},
		{Path: "account/package-lock.json", Status: wire.WorkChangeDeleted, Removed: 212},
		{Path: ".github/workflows/build.yml", Status: wire.WorkChangeModified, Added: 6, Removed: 6},
	}
	w.checkouts["hyperion"] = []*workCheckout{
		{info: wire.WorkCheckout{Path: workRoot, Project: "hyperion", Name: "hyperion", Branch: "hyperion", Head: "c8a1f3e2d4b5", Main: true,
			Status: &wire.WorkCheckoutStatus{Upstream: "origin/hyperion", Checked: now}}},
		{info: wire.WorkCheckout{Path: tree("pnpm-ws"), Project: "hyperion", Name: "pnpm-ws", Branch: "ryoni/pnpm-ws", Head: "b7e2c9a10f33", Owned: true,
			Status: &wire.WorkCheckoutStatus{Upstream: "origin/ryoni/pnpm-ws", Ahead: 1, Checked: now}}, files: pnpm},
		{info: wire.WorkCheckout{Path: tree("docs-refresh"), Project: "hyperion", Name: "docs-refresh", Branch: "ryoni/docs-refresh", Head: "f5d0c1e2a3b4",
			Owned: true, Locked: true, LockReason: "Keep for the release notes",
			Status: &wire.WorkCheckoutStatus{Upstream: "origin/ryoni/docs-refresh", Behind: 2, Checked: now}}},
		{info: wire.WorkCheckout{Path: tree("old-try"), Project: "hyperion", Name: "old-try", Branch: "ryoni/old-try", Head: "a9e0d1c2b3a4", Owned: true,
			Status: &wire.WorkCheckoutStatus{Upstream: "origin/ryoni/old-try", Checked: now}}},
	}
	w.checkouts["ryotunes"] = []*workCheckout{
		{info: wire.WorkCheckout{Path: workTunes, Project: "ryotunes", Name: "ryotunes-gio", Branch: "main", Head: "e1f2a3b4c5d6", Main: true,
			Status: &wire.WorkCheckoutStatus{Upstream: "origin/main", Checked: now}}},
	}
	for _, list := range w.checkouts {
		for _, c := range list {
			c.count()
		}
	}
	w.branches["hyperion"] = []wire.WorkBranch{
		{Name: "hyperion", Kind: wire.WorkRefBranch, Target: "c8a1f3e2d4b5", Worktree: workRoot, Upstream: "origin/hyperion"},
		{Name: "ryoni/pnpm-ws", Kind: wire.WorkRefBranch, Target: "b7e2c9a10f33", Worktree: tree("pnpm-ws"), Upstream: "origin/ryoni/pnpm-ws", Ahead: 1},
		{Name: "ryoni/docs-refresh", Kind: wire.WorkRefBranch, Target: "f5d0c1e2a3b4", Worktree: tree("docs-refresh"), Upstream: "origin/ryoni/docs-refresh", Behind: 2},
		{Name: "ryoni/old-try", Kind: wire.WorkRefBranch, Target: "a9e0d1c2b3a4", Worktree: tree("old-try")},
		{Name: "feature/lockfile", Kind: wire.WorkRefBranch, Target: "d3c2b1a0e9f8", Upstream: "origin/feature/lockfile", Ahead: 2},
		{Name: "feature/ci-cache", Kind: wire.WorkRefBranch, Target: "e4d3c2b1a0f9"},
		{Name: "origin/hyperion", Kind: wire.WorkRefRemote, Target: "c8a1f3e2d4b5"},
		{Name: "origin/dev", Kind: wire.WorkRefRemote, Target: "f6e5d4c3b2a1"},
	}
	w.branches["ryotunes"] = []wire.WorkBranch{
		{Name: "main", Kind: wire.WorkRefBranch, Target: "e1f2a3b4c5d6", Worktree: workTunes, Upstream: "origin/main"},
	}
	subjects := []string{
		"Move the account app into the pnpm workspace", "Keep npm for the CI job until the workflow moves",
		"Show the checkout chip in the chat header", "Read the branch list once per menu", "Name the main checkout in refusals",
		"Draw the diff with line numbers", "Fold the file list on a spring", "Cut the log at sixty commits",
	}
	authors := []string{"Ren", "Aki", "Mio"}
	for i, subject := range subjects {
		w.commits = append(w.commits, wire.WorkCommit{
			Hash: fmt.Sprintf("%02x%038x", 0xc8-i, i+1), Author: authors[i%len(authors)], Email: strings.ToLower(authors[i%len(authors)]) + "@example.com",
			Time: now.Add(-time.Duration(i*3+1) * time.Hour), Subject: subject,
		})
	}
	return w
}

// count sums a checkout's files into its status.
func (c *workCheckout) count() {
	if c.info.Status == nil {
		return
	}
	s := c.info.Status
	s.Changed, s.Added, s.Removed, s.Modified, s.Untracked = len(c.files), 0, 0, 0, 0
	for _, f := range c.files {
		s.Added += f.Added
		s.Removed += f.Removed
		if f.Status == wire.WorkChangeUntracked {
			s.Untracked++
		} else {
			s.Modified++
		}
	}
}

func (w *workBook) project(id string) (wire.WorkProject, error) {
	for _, p := range w.projects {
		if p.ID == id {
			return p, nil
		}
	}
	return wire.WorkProject{}, notFound("There is no project %s.", id)
}

// locate finds the deepest checkout holding path.
func (w *workBook) locate(path string) (*workCheckout, error) {
	if !filepath.IsAbs(path) {
		return nil, invalid("A checkout is named by the full path of its folder.")
	}
	path = filepath.Clean(path)
	var best *workCheckout
	for _, list := range w.checkouts {
		for _, c := range list {
			if (path == c.info.Path || strings.HasPrefix(path, c.info.Path+"/")) && (best == nil || len(c.info.Path) > len(best.info.Path)) {
				best = c
			}
		}
	}
	if best == nil {
		return nil, notFound("%s is not in a checkout of a project you added.", path)
	}
	return best, nil
}

// view is a checkout as the wire carries it, with the chats working there.
func (d *Daemon) view(c *workCheckout) wire.WorkCheckout {
	info := c.info
	if info.Status != nil {
		status := *info.Status
		info.Status = &status
	}
	info.Sessions = nil
	for _, ch := range d.book().chats {
		if cwd := ch.info.Cwd; cwd != "" && (cwd == info.Path || strings.HasPrefix(cwd, info.Path+"/")) {
			info.Sessions = append(info.Sessions, ch.info.ID)
		}
	}
	slices.Sort(info.Sessions)
	return info
}

// busy names the chats at work in a checkout right now.
func (d *Daemon) busy(c *workCheckout) []string {
	var names []string
	for _, ch := range d.book().chats {
		if cwd := ch.info.Cwd; cwd != "" && (cwd == c.info.Path || strings.HasPrefix(cwd, c.info.Path+"/")) &&
			(ch.info.State == wire.ChatWorking || ch.info.State == wire.ChatWaiting) {
			names = append(names, "«"+ch.info.Title+"»")
		}
	}
	slices.Sort(names)
	return names
}

func init() {
	quick(wire.OpWorkProjects, func(c *call) (any, error) {
		return wire.WorkProjectsResult{Projects: slices.Clone(c.d.work().projects)}, nil
	})
	quick(wire.OpWorkProjectAdd, func(c *call) (any, error) {
		a, err := args[wire.WorkProjectAddArgs](c)
		if err != nil {
			return nil, err
		}
		if !filepath.IsAbs(a.Path) {
			return nil, invalid("A project needs the full path of a folder.")
		}
		w := c.d.work()
		root := filepath.Clean(a.Path)
		for _, p := range w.projects {
			if p.Root == root {
				return p, nil
			}
		}
		name := cmpOr(a.Name, filepath.Base(root))
		p := wire.WorkProject{ID: fmt.Sprintf("p%08x", len(w.projects)+1), Name: name, Root: root, Git: true, Branch: "main", Created: c.d.now().UTC()}
		w.projects = append(w.projects, p)
		w.checkouts[p.ID] = []*workCheckout{{info: wire.WorkCheckout{Path: root, Project: p.ID, Name: name, Branch: "main", Head: "0a1b2c3d4e5f", Main: true,
			Status: &wire.WorkCheckoutStatus{Checked: c.d.now().UTC()}}}}
		w.branches[p.ID] = []wire.WorkBranch{{Name: "main", Kind: wire.WorkRefBranch, Target: "0a1b2c3d4e5f", Worktree: root}}
		return p, nil
	})
	quick(wire.OpWorkProjectRemove, func(c *call) (any, error) {
		a, err := args[wire.WorkProjectRef](c)
		if err != nil {
			return nil, err
		}
		w := c.d.work()
		if _, err := w.project(a.Project); err != nil {
			return nil, err
		}
		w.projects = slices.DeleteFunc(w.projects, func(p wire.WorkProject) bool { return p.ID == a.Project })
		delete(w.checkouts, a.Project)
		delete(w.branches, a.Project)
		return wire.Empty{}, nil
	})
	quick(wire.OpWorkCheckouts, func(c *call) (any, error) {
		a, err := args[wire.WorkProjectRef](c)
		if err != nil {
			return nil, err
		}
		w := c.d.work()
		if _, err := w.project(a.Project); err != nil {
			return nil, err
		}
		out := wire.WorkCheckoutsResult{Project: a.Project, Worktrees: []wire.WorkCheckout{}}
		for _, co := range w.checkouts[a.Project] {
			out.Worktrees = append(out.Worktrees, c.d.view(co))
		}
		return out, nil
	})
	quick(wire.OpWorkWorktreeCreate, func(c *call) (any, error) {
		a, err := args[wire.WorkWorktreeCreateArgs](c)
		if err != nil {
			return nil, err
		}
		w := c.d.work()
		p, err := w.project(a.Project)
		if err != nil {
			return nil, err
		}
		if a.Name == "" || strings.ContainsAny(a.Name, "/ ") {
			return nil, invalid("A worktree name is up to 64 letters, digits, dots, dashes and underscores, starting with a letter or digit.")
		}
		folder := filepath.Join(workTreesRoot, p.Name, a.Name)
		for _, co := range w.checkouts[p.ID] {
			if co.info.Path == folder {
				return nil, invalid("%s exists already; name the worktree differently.", folder)
			}
		}
		info := wire.WorkCheckout{Path: folder, Project: p.ID, Name: a.Name, Head: "1f2e3d4c5b6a", Owned: true, Status: &wire.WorkCheckoutStatus{Checked: c.d.now().UTC()}}
		switch a.Mode {
		case "", wire.WorkWorktreeNewBranch:
			info.Branch = cmpOr(a.Branch, wire.WorkBranchPrefix+a.Name)
			for _, b := range w.branches[p.ID] {
				if b.Name == info.Branch {
					return nil, invalid("A branch called %s exists already; name another.", info.Branch)
				}
			}
			w.branches[p.ID] = append(w.branches[p.ID], wire.WorkBranch{Name: info.Branch, Kind: wire.WorkRefBranch, Target: info.Head, Worktree: folder})
		case wire.WorkWorktreeExistingBranch:
			if a.Branch == "" || a.Base != "" {
				return nil, invalid("Name the branch to check out, and no start point.")
			}
			index := slices.IndexFunc(w.branches[p.ID], func(b wire.WorkBranch) bool { return b.Name == a.Branch && b.Kind == wire.WorkRefBranch })
			if index < 0 {
				return nil, notFound("There is no branch called %s.", a.Branch)
			}
			if at := w.branches[p.ID][index].Worktree; at != "" {
				return nil, wire.NewError(wire.CodeBusy, a.Branch+" is checked out in "+at+"; open that checkout instead.")
			}
			info.Branch = a.Branch
			w.branches[p.ID][index].Worktree = folder
		case wire.WorkWorktreeDetached:
			if a.Branch != "" {
				return nil, invalid("A detached worktree has no branch.")
			}
			info.Detached = true
		default:
			return nil, invalid("A worktree is made on a new branch, an existing branch or detached.")
		}
		created := &workCheckout{info: info}
		w.checkouts[p.ID] = append(w.checkouts[p.ID], created)
		out := wire.WorkWorktreeCreated{Worktree: c.d.view(created)}
		if a.CopyEnv {
			out.Copied = []string{".env.local"}
		}
		return out, nil
	})
	quick(wire.OpWorkWorktreeRemove, func(c *call) (any, error) {
		a, err := args[wire.WorkWorktreeRemoveArgs](c)
		if err != nil {
			return nil, err
		}
		w := c.d.work()
		co, err := w.locate(a.Path)
		if err != nil {
			return nil, err
		}
		p, _ := w.project(co.info.Project)
		switch view := c.d.view(co); {
		case co.info.Main:
			return nil, denied("%s is the main checkout of %s; Oni never removes it.", co.info.Path, p.Name)
		case co.info.Path != filepath.Clean(a.Path):
			return nil, invalid("Name the worktree by its own folder, %s.", co.info.Path)
		case len(c.d.busy(co)) > 0:
			return nil, wire.NewError(wire.CodeBusy, strings.Join(c.d.busy(co), ", ")+" is working in this worktree. Stop it first, then remove the worktree.")
		case len(view.Sessions) > 0 && !a.Force:
			return nil, wire.NewError(wire.CodeBusy, "A chat works in this worktree. Move or delete the chat first, or remove the worktree with force.")
		case co.info.Locked && !a.Force:
			return nil, denied("This worktree is locked. Unlock it first, or remove it with force.")
		case len(co.files) > 0 && !a.Force:
			return nil, denied("This worktree has %d changed files. Remove it with force to lose them.", len(co.files))
		}
		w.checkouts[p.ID] = slices.DeleteFunc(w.checkouts[p.ID], func(x *workCheckout) bool { return x == co })
		for i := range w.branches[p.ID] {
			if w.branches[p.ID][i].Worktree == co.info.Path {
				w.branches[p.ID][i].Worktree = ""
			}
		}
		return wire.Empty{}, nil
	})
	quick(wire.OpWorkBranches, func(c *call) (any, error) {
		a, err := args[wire.WorkBranchesArgs](c)
		if err != nil {
			return nil, err
		}
		w := c.d.work()
		project, here := a.Project, ""
		if a.Path != "" {
			co, err := w.locate(a.Path)
			if err != nil {
				return nil, err
			}
			project, here = co.info.Project, co.info.Branch
		}
		if _, err := w.project(project); err != nil {
			return nil, err
		}
		out := wire.WorkBranchesResult{Branches: []wire.WorkBranch{}}
		query := strings.ToLower(a.Query)
		for _, b := range w.branches[project] {
			if (b.Kind == wire.WorkRefRemote && !a.Remote) || (query != "" && !strings.Contains(strings.ToLower(b.Name), query)) {
				continue
			}
			b.Current = b.Kind == wire.WorkRefBranch && b.Name == here
			out.Branches = append(out.Branches, b)
		}
		return out, nil
	})
	quick(wire.OpWorkSwitch, func(c *call) (any, error) {
		a, err := args[wire.WorkSwitchArgs](c)
		if err != nil {
			return nil, err
		}
		w := c.d.work()
		co, err := w.locate(a.Path)
		if err != nil {
			return nil, err
		}
		if busy := c.d.busy(co); len(busy) > 0 {
			return nil, wire.NewError(wire.CodeBusy, strings.Join(busy, ", ")+" is working in this checkout. Wait for it to finish or stop it, then switch branches.")
		}
		branches := w.branches[co.info.Project]
		name := a.Branch
		index := slices.IndexFunc(branches, func(b wire.WorkBranch) bool { return b.Name == name && b.Kind == wire.WorkRefBranch })
		switch {
		case a.Create:
			if index >= 0 {
				return nil, invalid("A branch called %s exists already.", name)
			}
			branches = append(branches, wire.WorkBranch{Name: name, Kind: wire.WorkRefBranch, Target: co.info.Head})
		case index < 0 && strings.HasPrefix(name, "origin/"):
			name = strings.TrimPrefix(name, "origin/")
			if slices.ContainsFunc(branches, func(b wire.WorkBranch) bool { return b.Name == name && b.Kind == wire.WorkRefBranch }) {
				return nil, invalid("A local branch called %s exists already; switch to it instead.", name)
			}
			branches = append(branches, wire.WorkBranch{Name: name, Kind: wire.WorkRefBranch, Target: co.info.Head, Upstream: a.Branch})
		case index < 0:
			return nil, notFound("There is no branch called %s.", name)
		case branches[index].Worktree != "" && branches[index].Worktree != co.info.Path:
			return nil, wire.NewError(wire.CodeBusy, name+" is checked out in "+branches[index].Worktree+"; open that checkout instead.")
		}
		for i := range branches {
			switch {
			case branches[i].Worktree == co.info.Path:
				branches[i].Worktree = ""
			}
			if branches[i].Name == name && branches[i].Kind == wire.WorkRefBranch {
				branches[i].Worktree = co.info.Path
			}
		}
		w.branches[co.info.Project] = branches
		co.info.Branch, co.info.Detached = name, false
		return c.d.view(co), nil
	})
	quick(wire.OpWorkStatus, func(c *call) (any, error) {
		a, err := args[wire.WorkStatusArgs](c)
		if err != nil {
			return nil, err
		}
		co, err := c.d.work().locate(a.Path)
		if err != nil {
			return nil, err
		}
		view := c.d.view(co)
		out := wire.WorkStatusResult{Path: co.info.Path, Branch: co.info.Branch, Head: co.info.Head, Base: a.Base, Files: slices.Clone(co.files)}
		if view.Status != nil {
			out.Status = *view.Status
		}
		if out.Files == nil {
			out.Files = []wire.WorkFileChange{}
		}
		if a.Base != "" {
			out.Status.AheadBase = out.Status.Ahead
		}
		return out, nil
	})
	quick(wire.OpWorkDiff, func(c *call) (any, error) {
		a, err := args[wire.WorkDiffArgs](c)
		if err != nil {
			return nil, err
		}
		co, err := c.d.work().locate(a.Path)
		if err != nil {
			return nil, err
		}
		for _, f := range co.files {
			if f.Path == a.File {
				return workDiff(f), nil
			}
		}
		return nil, notFound("%s has no changes.", a.File)
	})
	quick(wire.OpWorkLog, func(c *call) (any, error) {
		a, err := args[wire.WorkLogArgs](c)
		if err != nil {
			return nil, err
		}
		if _, err := c.d.work().locate(a.Path); err != nil {
			return nil, err
		}
		limit := a.Limit
		if limit == 0 {
			limit = 20
		}
		if limit < 0 || limit > wire.WorkLogMax {
			return nil, invalid("A log shows 1 to %d commits.", wire.WorkLogMax)
		}
		commits := c.d.work().commits
		return wire.WorkLogResult{Commits: slices.Clone(commits[:min(limit, len(commits))])}, nil
	})
}

// workDiff is a file's diff; the package files carry the hunk the mockups draw.
func workDiff(f wire.WorkFileChange) wire.WorkFileDiff {
	out := wire.WorkFileDiff{Path: f.Path, OldPath: f.OldPath, Status: f.Status, Added: f.Added, Removed: f.Removed}
	switch {
	case strings.HasSuffix(f.Path, "package.json"):
		lines := []wire.WorkDiffLine{
			{Kind: wire.WorkLineContext, Text: "{", Old: 1, New: 1},
			{Kind: wire.WorkLineContext, Text: `  "name": "account",`, Old: 2, New: 2},
			{Kind: wire.WorkLineDel, Text: `  "private": true,`, Old: 3},
			{Kind: wire.WorkLineAdd, Text: `  "private": true,`, New: 3},
			{Kind: wire.WorkLineAdd, Text: `  "packageManager": "pnpm@10.4.1",`, New: 4},
			{Kind: wire.WorkLineContext, Text: `  "scripts": {`, Old: 4, New: 5},
			{Kind: wire.WorkLineDel, Text: `    "build": "npm run build:app",`, Old: 5},
			{Kind: wire.WorkLineAdd, Text: `    "build": "pnpm run build:app",`, New: 6},
			{Kind: wire.WorkLineAdd, Text: `    "lint": "pnpm -r lint",`, New: 7},
			{Kind: wire.WorkLineContext, Text: `    "dev": "vite"`, Old: 6, New: 8},
			{Kind: wire.WorkLineContext, Text: "  },", Old: 7, New: 9},
		}
		out.Hunks = []wire.WorkHunk{{Header: "@@ -1,9 +1,11 @@", OldStart: 1, OldLines: 9, NewStart: 1, NewLines: 11, Lines: lines}}
	case f.Status == wire.WorkChangeDeleted:
		// a long deleted lockfile is cut at the cap, as onid cuts a diff
		var lines []wire.WorkDiffLine
		for i := 1; i <= f.Removed; i++ {
			lines = append(lines, wire.WorkDiffLine{Kind: wire.WorkLineDel, Text: fmt.Sprintf(`    "node_modules/dep-%03d": { "version": "1.%d.0" },`, i, i%9), Old: i})
		}
		out.Hunks = []wire.WorkHunk{{Header: fmt.Sprintf("@@ -1,%d +0,0 @@", f.Removed), OldStart: 1, OldLines: f.Removed, Lines: lines[:min(len(lines), 120)]}}
		out.Truncated = len(lines) > 120
	default:
		var lines []wire.WorkDiffLine
		for i := 1; i <= max(f.Added, f.Removed); i++ {
			if i <= f.Removed {
				lines = append(lines, wire.WorkDiffLine{Kind: wire.WorkLineDel, Text: fmt.Sprintf("line %d as it was", i), Old: i})
			}
			if i <= f.Added {
				lines = append(lines, wire.WorkDiffLine{Kind: wire.WorkLineAdd, Text: fmt.Sprintf("line %d as it is now", i), New: i})
			}
		}
		out.Hunks = []wire.WorkHunk{{Header: fmt.Sprintf("@@ -1,%d +1,%d @@", f.Removed, f.Added), OldStart: 1, OldLines: f.Removed, NewStart: 1, NewLines: f.Added, Lines: lines}}
	}
	return out
}

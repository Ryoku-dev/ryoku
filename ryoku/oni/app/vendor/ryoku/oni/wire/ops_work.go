package wire

import "time"

// Work is the person's Git projects as onid sees them: the repositories
// they added, every checkout of each (the main one and its worktrees), the
// branches, and what changed. Every op is the person's, on the admin side;
// a harness reaches none of them. onid runs the person's own git program
// with a fixed argument list and no shell, with repository hooks off, a
// time limit and an output cap on every call, and only in folders that
// belong to a project the person added. Nothing runs while no one asks:
// the app asks for status while a page or panel showing it is open.
//
// The types have the JSON shapes of Ryoni's work protocol
// (app/internal/protocol/work.go): WorkProject is a ProjectInfo,
// WorkCheckout a WorktreeInfo, WorkStatusResult a GitStatusResult,
// WorkFileDiff a FileDiff, WorkCommit a GitCommit, WorkBranch a GitRef.
const (
	// OpWorkProjects lists the projects, in the order they were added.
	OpWorkProjects = "work.projects"
	// OpWorkProjectAdd adds the Git repository holding a folder; the
	// project's root is the repository's main checkout. Adding a project
	// twice returns the one already there.
	OpWorkProjectAdd = "work.project.add"
	// OpWorkProjectRemove forgets a project; no file is touched.
	OpWorkProjectRemove = "work.project.remove"
	// OpWorkCheckouts lists a project's checkouts, main first, each with
	// its branch, its state against its upstream, its changed files and the
	// chats working in it.
	OpWorkCheckouts = "work.checkouts"
	// OpWorkWorktreeCreate adds a worktree on a new branch, in Oni's data
	// folder under worktrees/<project>/<name>.
	OpWorkWorktreeCreate = "work.worktree.create"
	// OpWorkWorktreeRemove removes a worktree folder and its record; its
	// branch stays. The main checkout is never removed.
	OpWorkWorktreeRemove = "work.worktree.remove"
	// OpWorkBranches lists the local branches, and the remote ones when
	// asked, most recently committed first.
	OpWorkBranches = "work.branches"
	// OpWorkSwitch switches a checkout to another branch.
	OpWorkSwitch = "work.switch"
	// OpWorkStatus lists a checkout's changed files with their line counts.
	OpWorkStatus = "work.status"
	// OpWorkDiff returns one file's diff as hunks with line numbers.
	OpWorkDiff = "work.diff"
	// OpWorkLog returns a checkout's latest commits.
	OpWorkLog = "work.log"
)

// Limits of the work ops.
const (
	// WorkFilesMax is the most changed files work.status lists.
	WorkFilesMax = 2000
	// WorkDiffLinesMax is the most diff lines work.diff returns.
	WorkDiffLinesMax = 5000
	// WorkLogMax is the most commits work.log returns; 0 asks for 20.
	WorkLogMax = 200
	// WorkBranchesMax is the most branches work.branches lists.
	WorkBranchesMax = 500
	// WorkBranchPrefix starts the branch a new worktree gets when none is
	// named: ryoni/<name>.
	WorkBranchPrefix = "ryoni/"
)

// WorkProject is one Git repository the person added. ID is a short hash
// of the root, which is the main checkout's folder.
type WorkProject struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Root    string    `json:"root"`
	Git     bool      `json:"git"`
	Branch  string    `json:"branch,omitempty"`
	Missing bool      `json:"missing,omitempty"`
	Created time.Time `json:"created"`
}

// WorkProjectsResult lists the projects.
type WorkProjectsResult struct {
	Projects []WorkProject `json:"projects"`
}

// WorkProjectAddArgs adds the repository holding Path, an absolute folder;
// Name defaults to the root's folder name.
type WorkProjectAddArgs struct {
	Path string `json:"path"`
	Name string `json:"name,omitempty"`
}

// WorkProjectRef names a project by id.
type WorkProjectRef struct {
	Project string `json:"project"`
}

// Operations a checkout can be in the middle of.
const (
	WorkOpMerge      = "merge"
	WorkOpRebase     = "rebase"
	WorkOpCherryPick = "cherry-pick"
	WorkOpRevert     = "revert"
	WorkOpBisect     = "bisect"
)

// WorkCheckoutStatus is a checkout's Git state. Ahead and Behind count
// commits against Upstream; AheadBase and BehindBase against the base a
// work.status call named. Changed counts the changed files, Added and
// Removed their lines.
type WorkCheckoutStatus struct {
	Upstream   string `json:"upstream,omitempty"`
	Ahead      int    `json:"ahead"`
	Behind     int    `json:"behind"`
	AheadBase  int    `json:"aheadBase"`
	BehindBase int    `json:"behindBase"`
	Changed    int    `json:"changed"`
	Staged     int    `json:"staged"`
	Modified   int    `json:"modified"`
	Untracked  int    `json:"untracked"`
	Conflicted int    `json:"conflicted"`
	// Operation is a WorkOp* when a merge, rebase or the like is stopped
	// halfway in the checkout.
	Operation string    `json:"operation,omitempty"`
	Added     int       `json:"added"`
	Removed   int       `json:"removed"`
	Checked   time.Time `json:"checked"`
}

// WorkCheckout is one checkout of a project: the main one or a worktree.
// Its absolute path is its identity. Sessions are the ids of the chats
// whose folder is in it. Owned marks a worktree Oni made in its own
// folder. Missing marks a worktree whose folder is gone; it has no Status.
type WorkCheckout struct {
	Path       string              `json:"path"`
	Project    string              `json:"project"`
	Name       string              `json:"name"`
	Branch     string              `json:"branch,omitempty"`
	Head       string              `json:"head"`
	Detached   bool                `json:"detached,omitempty"`
	Main       bool                `json:"main,omitempty"`
	Owned      bool                `json:"owned,omitempty"`
	Locked     bool                `json:"locked,omitempty"`
	LockReason string              `json:"lockReason,omitempty"`
	Missing    bool                `json:"missing,omitempty"`
	Sessions   []string            `json:"sessions,omitempty"`
	Status     *WorkCheckoutStatus `json:"status,omitempty"`
}

// WorkCheckoutsResult lists a project's checkouts, main first.
type WorkCheckoutsResult struct {
	Project   string         `json:"project"`
	Worktrees []WorkCheckout `json:"worktrees"`
}

// Worktree creation modes.
const (
	// WorkWorktreeNewBranch makes a new branch for the worktree; the
	// default.
	WorkWorktreeNewBranch = "new-branch"
	// WorkWorktreeExistingBranch checks out a branch as it is.
	WorkWorktreeExistingBranch = "existing-branch"
	// WorkWorktreeDetached checks out a commit with no branch.
	WorkWorktreeDetached = "detached"
)

// WorkWorktreeCreateArgs adds a worktree called Name (letters, digits,
// dot, dash and underscore) to a project. Mode says what it checks out:
//
//   - new-branch (the default): a new branch, Branch or ryoni/<name> when
//     empty, starting at Base (a branch or a commit; empty starts at the
//     main checkout's HEAD);
//   - existing-branch: Branch as it is, which no other checkout may have
//     checked out; a remote-tracking branch (origin/x) makes a local branch
//     tracking it. Base is not taken;
//   - detached: Base with no branch. Branch is not taken.
//
// CopyEnv copies the main checkout's untracked environment files (.env,
// .env.*, .envrc) into the new worktree; nothing else is copied.
type WorkWorktreeCreateArgs struct {
	Project string `json:"project"`
	Name    string `json:"name"`
	Mode    string `json:"mode,omitempty"`
	Branch  string `json:"branch,omitempty"`
	Base    string `json:"base,omitempty"`
	CopyEnv bool   `json:"copyEnv,omitempty"`
}

// WorkWorktreeCreated is the new worktree and the files copied into it.
type WorkWorktreeCreated struct {
	Worktree WorkCheckout `json:"worktree"`
	Copied   []string     `json:"copied,omitempty"`
}

// WorkWorktreeRemoveArgs removes the worktree at Path. A worktree with
// changed files, a lock, or a chat in it is refused unless Force; one a
// chat is working in right now is refused even then.
type WorkWorktreeRemoveArgs struct {
	Path  string `json:"path"`
	Force bool   `json:"force,omitempty"`
}

// Branch kinds.
const (
	WorkRefBranch = "branch"
	WorkRefRemote = "remote"
)

// WorkBranch is one branch. Worktree is the checkout it is checked out
// in, if any; Current marks the one checked out in the checkout asked
// about. Ahead and Behind count commits against Upstream; Gone marks an
// upstream that no longer exists.
type WorkBranch struct {
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Target   string `json:"target"`
	Worktree string `json:"worktree,omitempty"`
	Current  bool   `json:"current,omitempty"`
	Upstream string `json:"upstream,omitempty"`
	Ahead    int    `json:"ahead,omitempty"`
	Behind   int    `json:"behind,omitempty"`
	Gone     bool   `json:"gone,omitempty"`
}

// WorkBranchesArgs lists the branches of the checkout at Path, or of a
// project's main checkout. Remote adds the remote-tracking branches; Query
// keeps the names that contain it, in any case.
type WorkBranchesArgs struct {
	Path    string `json:"path,omitempty"`
	Project string `json:"project,omitempty"`
	Remote  bool   `json:"remote,omitempty"`
	Query   string `json:"query,omitempty"`
}

// WorkBranchesResult lists branches; Truncated says the list was cut.
type WorkBranchesResult struct {
	Branches  []WorkBranch `json:"branches"`
	Truncated bool         `json:"truncated,omitempty"`
}

// WorkSwitchArgs switches the checkout at Path to Branch: a local branch,
// or a remote-tracking one (origin/x), which makes a local branch tracking
// it. Create makes Branch as a new branch at the current HEAD. A checkout a
// chat is working in is refused, and so is a switch that would overwrite
// changed files.
type WorkSwitchArgs struct {
	Path   string `json:"path"`
	Branch string `json:"branch"`
	Create bool   `json:"create,omitempty"`
}

// File change kinds, as git letters plus ? for untracked and U for a
// conflict.
const (
	WorkChangeAdded     = "A"
	WorkChangeModified  = "M"
	WorkChangeDeleted   = "D"
	WorkChangeRenamed   = "R"
	WorkChangeCopied    = "C"
	WorkChangeType      = "T"
	WorkChangeConflict  = "U"
	WorkChangeUntracked = "?"
)

// WorkFileChange is one changed file with its line counts. Staged marks a
// change already in the index (uncommitted status only).
type WorkFileChange struct {
	Path    string `json:"path"`
	OldPath string `json:"oldPath,omitempty"`
	Status  string `json:"status"`
	Staged  bool   `json:"staged,omitempty"`
	Added   int    `json:"added"`
	Removed int    `json:"removed"`
	Binary  bool   `json:"binary,omitempty"`
}

// WorkStatusArgs asks for the changes in the checkout at Path: the
// uncommitted ones when Base is empty, or everything since the checkout
// left Base (a branch or commit), committed or not.
type WorkStatusArgs struct {
	Path string `json:"path"`
	Base string `json:"base,omitempty"`
}

// WorkStatusResult is a checkout's state and its changed files.
type WorkStatusResult struct {
	Path      string             `json:"path"`
	Branch    string             `json:"branch,omitempty"`
	Head      string             `json:"head"`
	Base      string             `json:"base,omitempty"`
	Status    WorkCheckoutStatus `json:"status"`
	Files     []WorkFileChange   `json:"files"`
	Truncated bool               `json:"truncated,omitempty"`
}

// WorkDiffArgs asks for File's diff (a path relative to the checkout at
// Path, or a full path inside it) against HEAD, or against where the checkout left Base when it is
// set, with three lines of context.
type WorkDiffArgs struct {
	Path string `json:"path"`
	File string `json:"file"`
	Base string `json:"base,omitempty"`
}

// Diff line kinds.
const (
	WorkLineContext = " "
	WorkLineAdd     = "+"
	WorkLineDel     = "-"
)

// WorkDiffLine is one line of a hunk with its old and new line numbers (0
// on the side it is absent from).
type WorkDiffLine struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
	Old  int    `json:"old,omitempty"`
	New  int    `json:"new,omitempty"`
}

// WorkHunk is one hunk of a diff.
type WorkHunk struct {
	Header   string         `json:"header"`
	OldStart int            `json:"oldStart"`
	OldLines int            `json:"oldLines"`
	NewStart int            `json:"newStart"`
	NewLines int            `json:"newLines"`
	Lines    []WorkDiffLine `json:"lines"`
}

// WorkFileDiff is one file's diff. Truncated says hunks were cut at the
// cap; the counts are of the lines returned.
type WorkFileDiff struct {
	Path      string     `json:"path"`
	OldPath   string     `json:"oldPath,omitempty"`
	Status    string     `json:"status"`
	Added     int        `json:"added"`
	Removed   int        `json:"removed"`
	Binary    bool       `json:"binary,omitempty"`
	Hunks     []WorkHunk `json:"hunks,omitempty"`
	Truncated bool       `json:"truncated,omitempty"`
}

// WorkLogArgs asks for the last Limit commits of the checkout at Path.
type WorkLogArgs struct {
	Path  string `json:"path"`
	Limit int    `json:"limit,omitempty"`
}

// WorkCommit is one commit.
type WorkCommit struct {
	Hash    string    `json:"hash"`
	Parents []string  `json:"parents,omitempty"`
	Author  string    `json:"author"`
	Email   string    `json:"email,omitempty"`
	Time    time.Time `json:"time"`
	Subject string    `json:"subject"`
}

// WorkLogResult lists commits, newest first.
type WorkLogResult struct {
	Commits []WorkCommit `json:"commits"`
}

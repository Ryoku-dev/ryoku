package prowl

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// Oni tracks the projects it has pointed at prowl so the desktop can report the
// tokens prowl saved while Oni was active. The list lives under the same state
// directory the source-lane pointer uses, and is capped so it cannot grow
// without bound.

const prowlProjectsCap = 50

// Hint is appended to a harness's Oni context when prowl is installed, so the
// agent knows to answer code questions from the index instead of reading whole
// files. prowl reindexes what changed before each query, so Oni only ever pays
// for the first cold init.
const Hint = " For code questions in this repository, use the `prowl` CLI (search/find/def/outline/references/impact); it is indexed and kept fresh, and Oni tracks the tokens it saves."

// Available reports whether the prowl engine is installed.
func Available() bool { return Binary() != "" }

func oniStateDir() (string, error) {
	state := os.Getenv("XDG_STATE_HOME")
	if state == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		state = filepath.Join(home, ".local", "state")
	}
	dir := filepath.Join(state, "ryoku", "oni")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

func prowlProjectsPath() (string, error) {
	dir, err := oniStateDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "prowl-projects.json"), nil
}

// loadProwlRoots returns the recorded project roots, oldest first. A missing or
// corrupt file is treated as empty rather than fatal.
func loadProwlRoots() []string {
	path, err := prowlProjectsPath()
	if err != nil {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var roots []string
	if json.Unmarshal(data, &roots) != nil {
		return nil
	}
	out := roots[:0]
	for _, r := range roots {
		if strings.TrimSpace(r) != "" {
			out = append(out, r)
		}
	}
	return out
}

// recordProwlRoot adds a root if it is new, keeping the newest at the end and
// the list within the cap. It is best-effort: a write failure is returned but
// never blocks a user action.
func recordProwlRoot(root string) error {
	root, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	roots := loadProwlRoots()
	for _, r := range roots {
		if r == root {
			return nil
		}
	}
	roots = append(roots, root)
	if len(roots) > prowlProjectsCap {
		roots = roots[len(roots)-prowlProjectsCap:]
	}
	path, err := prowlProjectsPath()
	if err != nil {
		return err
	}
	data, err := json.Marshal(roots)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// projectRoot walks up from cwd to the nearest VCS or package manifest, so Oni
// only treats real project checkouts as indexable. It stops at the filesystem
// root and at home, so the desktop or a temp dir never counts.
func projectRoot(cwd string) string {
	if cwd == "" {
		return ""
	}
	home, _ := os.UserHomeDir()
	dir := filepath.Clean(cwd)
	for {
		if dir == "/" || (home != "" && dir == home) {
			return ""
		}
		for _, marker := range []string{".git", "go.mod", "package.json", "Cargo.toml", "pyproject.toml", "meson.build", "Makefile"} {
			if _, err := os.Stat(filepath.Join(dir, marker)); err == nil {
				return dir
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// StartIndex records the project containing cwd and, if it has no workspace
// yet, starts a detached `prowl init`. Oni never waits on it: prowl reindexes
// what changed before each query, and prowl serializes concurrent cold inits
// with its own .prowl-setup.lock, so several harnesses starting at once is safe.
func StartIndex(cwd string) {
	root := projectRoot(cwd)
	if root == "" || Binary() == "" {
		return
	}
	if err := recordProwlRoot(root); err != nil {
		return
	}
	if indexed(root) {
		return
	}
	detachProwlInit(root)
}

func detachProwlInit(root string) {
	bin := Binary()
	if bin == "" {
		return
	}
	logPath := filepath.Join(root, ".prowl", "init.log")
	var w io.Writer = io.Discard
	if dir := filepath.Dir(logPath); dir != "" {
		_ = os.MkdirAll(dir, 0o700)
		if f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600); err == nil {
			defer f.Close()
			w = f
		}
	}
	cmd := exec.Command(bin, "init")
	cmd.Dir = root
	cmd.Stdout = w
	cmd.Stderr = w
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	_ = cmd.Start()
}

// Index first-indexes the project containing dir, or dir itself when it is in
// no project, records it, and returns the root it indexed.
func Index(dir string) (string, error) {
	root := projectRoot(dir)
	if root == "" {
		root = filepath.Clean(dir)
	}
	if Binary() == "" {
		return "", errors.New("prowl is not installed")
	}
	if err := EnsureIndexed(context.Background(), root); err != nil {
		return "", err
	}
	if err := recordProwlRoot(root); err != nil {
		return "", err
	}
	return root, nil
}

// Overview reports every project Oni has indexed with prowl's savings.
func Overview(ctx context.Context) Report {
	report := BuildReport(ctx, loadProwlRoots())
	report.Enabled = true
	return report
}

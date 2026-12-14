package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

const (
	contributeRepository = "https://github.com/Ryoku-dev/ryostore.git"
	// every pull request goes here first, whichever channel its author is on
	contributeBranch = "unstable-dev"
)

// contributeKit is the Store's own checks and starters, so a rule that changes there reaches
// people without a Ryoku update. Only these folders are fetched, never the catalogue's items.
var contributeKit = []string{"/tools/", "/schema/", "/templates/", "/security/", "/subshells/registry.json"}

// runContribute hands new, test and submit to the Store's tools/contribute.py.
func runContribute(args []string) error {
	python, err := exec.LookPath("python3")
	if err != nil {
		return fmt.Errorf("%s needs Python: install the python package", args[0])
	}
	kit := os.Getenv("RYOSTORE_KIT")
	if kit == "" {
		if kit, err = fetchContributeKit(filepath.Join(xdgCacheHome(), "ryoku", "ryostore", "kit"), contributeRepository); err != nil {
			return err
		}
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	// a Python cache inside the kit would count as a change to it
	env := append(os.Environ(), "RYOSTORE_BIN="+self, "PYTHONDONTWRITEBYTECODE=1")
	return syscall.Exec(python, append([]string{python, filepath.Join(kit, "tools", "contribute.py")}, args...), env)
}

// fetchContributeKit keeps dir at the Store's newest commit. Offline, the last copy still works.
func fetchContributeKit(dir, repository string) (string, error) {
	git := func(dir string, args ...string) error {
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
		cmd.WaitDelay = time.Second
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("git %s: %w: %s", args[0], err, out)
		}
		return nil
	}
	tool := filepath.Join(dir, "tools", "contribute.py")
	if _, err := os.Stat(tool); err == nil {
		err := git(dir, "fetch", "-q", "--depth", "1", "origin", contributeBranch)
		if err == nil {
			err = git(dir, "reset", "-q", "--hard", "FETCH_HEAD")
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "Could not reach the Store, so this uses the rules from last time.")
		}
		return dir, nil
	}
	parent := filepath.Dir(dir)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return "", err
	}
	fresh, err := os.MkdirTemp(parent, "kit-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(fresh)
	for _, step := range [][]string{
		{"clone", "-q", "--depth", "1", "--branch", contributeBranch, "--filter=blob:none", "--sparse", repository, "."},
		append([]string{"sparse-checkout", "set", "--no-cone"}, contributeKit...),
	} {
		if err := git(fresh, step...); err != nil {
			return "", fmt.Errorf("could not fetch the Store's checks: %w", err)
		}
	}
	if _, err := os.Stat(filepath.Join(fresh, "tools", "contribute.py")); err != nil {
		return "", fmt.Errorf("the Store has no contributor tools yet")
	}
	if err := os.RemoveAll(dir); err != nil {
		return "", err
	}
	return dir, os.Rename(fresh, dir)
}

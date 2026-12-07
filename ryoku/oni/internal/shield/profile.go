// Package shield runs a harness inside a bubblewrap sandbox: the host
// filesystem read-only, the user's secrets and Oni's own state hidden, an
// empty /run that shows only Oni's agent socket and what name resolution
// needs, its own PID, IPC, UTS, cgroup and user namespaces, and, where the
// kernel allows, a Landlock scope that keeps it from abstract unix sockets
// and from signalling anything outside it. The network stays shared.
//
// A path is hidden only if it exists when the shield starts: the rest of the
// home is one read-only view of the real one, and the shield never creates
// mount points in the user's home, so a secret that appears there later is
// readable. Limits says this, and the other limits, in plain sentences.
package shield

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Profile is one shielded run.
type Profile struct {
	// Home is the user's home directory; the default hidden list is
	// resolved against it, and it is read-only inside.
	Home string
	// Workspace is read-write and the start directory.
	Workspace string
	// ReadWrite are more read-write paths, such as the running harness's own
	// state directories.
	ReadWrite []string
	// Hide are more paths seen inside as an empty directory or an empty
	// file, on top of DefaultHide(Home, nil, nil). Missing paths are skipped.
	Hide []string
	// Env is the complete environment inside, as KEY=VALUE.
	Env []string
	// Sockets are host unix sockets shown inside at the same path.
	Sockets []string
	// RuntimeDir is the user's XDG_RUNTIME_DIR, replaced inside by an empty
	// private one (0700) that holds only the sockets placed in it.
	RuntimeDir string
}

// clean refuses a path that is not absolute and already clean, so what the
// caller asked for is exactly what gets mounted.
func clean(what, path string) error {
	if path == "" || !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return fmt.Errorf("The shield needs an absolute, clean path for %s, and %q is not one.", what, path)
	}
	return nil
}

// within reports whether path is dir or lies inside it.
func within(path, dir string) bool {
	return path == dir || inside(path, dir)
}

// inside reports whether path lies strictly inside dir.
func inside(path, dir string) bool {
	return path != dir && strings.HasPrefix(path, strings.TrimSuffix(dir, "/")+"/")
}

// validate checks p before anything is mounted. hidden is the full list of
// paths that will be hidden, secrets the always-hidden ones of
// DefaultHide.
func (p Profile) validate(self string, argv []string, hidden, secrets []string) error {
	if len(argv) == 0 {
		return errors.New("The shield was given no program to run.")
	}
	if err := clean("the onid program", self); err != nil {
		return err
	}
	if _, err := os.Stat(self); err != nil {
		return fmt.Errorf("The shield needs the onid program at %s, which cannot be found.", self)
	}
	if err := clean("the home directory", p.Home); err != nil {
		return err
	}
	if p.Home == "/" {
		return errors.New("The shield cannot use / as the home directory.")
	}
	if err := p.validateWorkspace(secrets); err != nil {
		return err
	}
	for _, path := range p.ReadWrite {
		if err := p.validateReadWrite(path, hidden, secrets); err != nil {
			return err
		}
	}
	for _, path := range p.Hide {
		if err := clean("a hidden path", path); err != nil {
			return err
		}
	}
	for _, path := range p.Sockets {
		if err := clean("a socket", path); err != nil {
			return err
		}
		info, err := os.Stat(path)
		if err != nil || info.Mode().Type() != fs.ModeSocket {
			return fmt.Errorf("The shield was asked to show the socket %s, which is not a socket.", path)
		}
	}
	if p.RuntimeDir != "" {
		if err := clean("the runtime directory", p.RuntimeDir); err != nil {
			return err
		}
	}
	return validateEnv(p.Env)
}

func (p Profile) validateWorkspace(secrets []string) error {
	if err := clean("the workspace", p.Workspace); err != nil {
		return err
	}
	info, err := os.Stat(p.Workspace)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("The workspace %s is not a directory.", p.Workspace)
	}
	if within(p.Home, p.Workspace) {
		return fmt.Errorf("The workspace %s holds the whole home directory, so the shield would not protect it.", p.Workspace)
	}
	for _, secret := range secrets {
		if within(p.Workspace, secret) {
			return fmt.Errorf("The workspace %s lies inside %s, which the shield always hides.", p.Workspace, secret)
		}
	}
	return nil
}

func (p Profile) validateReadWrite(path string, hidden, secrets []string) error {
	if err := clean("a read-write path", path); err != nil {
		return err
	}
	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf("The read-write path %s does not exist.", path)
	}
	if within(p.Home, path) {
		return fmt.Errorf("The read-write path %s holds the whole home directory, so the shield would not protect it.", path)
	}
	for _, h := range hidden {
		if within(h, path) {
			return fmt.Errorf("The read-write path %s holds %s, which the shield hides.", path, h)
		}
	}
	for _, secret := range secrets {
		if inside(path, secret) {
			return fmt.Errorf("The read-write path %s lies inside %s, which the shield always hides.", path, secret)
		}
	}
	return nil
}

// validateEnv refuses entries that are not KEY=VALUE, repeated keys and
// PWD, which bubblewrap would overwrite, so the environment inside is
// exactly the list given.
func validateEnv(env []string) error {
	seen := make(map[string]bool, len(env))
	for _, entry := range env {
		key, _, ok := strings.Cut(entry, "=")
		if !ok || key == "" || strings.ContainsRune(entry, 0) {
			return fmt.Errorf("The shield's environment entry %q is not KEY=VALUE.", entry)
		}
		if key == "PWD" {
			return errors.New("The shield's environment cannot set PWD; the program starts in the workspace.")
		}
		if seen[key] {
			return fmt.Errorf("The shield's environment sets %s twice.", key)
		}
		seen[key] = true
	}
	return nil
}

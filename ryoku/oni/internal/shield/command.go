package shield

import (
	"cmp"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// mount is one filesystem step, applied at target inside the sandbox.
// shows is whether the host's own path is readable there afterwards.
type mount struct {
	target string
	args   []string
	shows  bool
}

// namespaceArgs are the process steps every shielded run takes. The user
// namespace is what lets an unprivileged bubblewrap do the rest; disabling
// further ones keeps a program inside from making its own to undo them.
func namespaceArgs(disableUserns bool) []string {
	args := []string{
		"--die-with-parent",
		"--new-session",
		"--unshare-pid",
		"--unshare-ipc",
		"--unshare-uts",
		"--unshare-cgroup-try",
		"--unshare-user",
	}
	if disableUserns {
		args = append(args, "--disable-userns")
	}
	return args
}

// filesystemArgs are the host read-only, fresh /proc and /dev, and private
// /tmp, /dev/shm and run. The host's /run holds daemon sockets (the system
// and session buses, Docker, libvirt and more) that a read-only bind would
// not keep a program from connecting to, so it starts empty.
func filesystemArgs(run string) []string {
	return []string{
		"--ro-bind", "/", "/",
		"--proc", "/proc",
		"--dev", "/dev",
		"--tmpfs", "/tmp",
		"--tmpfs", "/dev/shm",
		"--tmpfs", run,
	}
}

// Prepared is a shielded run ready to start.
type Prepared struct {
	Cmd *exec.Cmd
	// Notes say in plain sentences what this run leaves readable that the
	// shield would otherwise hide, for the app to show.
	Notes []string
}

// Prepare returns the bubblewrap invocation that runs argv shielded by p,
// through `self shield-exec`, where self is the onid program, with its
// notes. It refuses when this machine cannot shield at all.
func Prepare(p Profile, self string, argv []string) (Prepared, error) {
	return build(p, self, argv, Probe(), realHost)
}

// Command is Prepare without the notes.
func Command(p Profile, self string, argv []string) (*exec.Cmd, error) {
	run, err := Prepare(p, self, argv)
	return run.Cmd, err
}

// build is Prepare at a given level on a given host. The environment inside
// is exactly p.Env; it travels as the command's environment rather than in
// its arguments, which every user on the machine can read.
func build(p Profile, self string, argv []string, level Level, h host) (Prepared, error) {
	if level.Name == LevelNone {
		return Prepared{}, fmt.Errorf("The shield cannot work on this machine, so Oni will not run the harness. %s", strings.Join(level.Reasons, " "))
	}
	args, notes, err := arguments(p, self, argv, level, h)
	if err != nil {
		return Prepared{}, err
	}
	cmd := exec.Command(level.bwrap, args...)
	cmd.Env = append([]string{}, p.Env...)
	return Prepared{Cmd: cmd, Notes: notes}, nil
}

// arguments builds bubblewrap's arguments for p on h at level, and the
// run's notes.
func arguments(p Profile, self string, argv []string, level Level, h host) ([]string, []string, error) {
	secrets := DefaultHide(p.Home, nil, nil)
	hidden := DefaultHide(p.Home, nil, p.Hide)
	var notes []string
	if clean("the workspace", p.Workspace) == nil {
		files, complete := envFiles(p.Workspace, envWalkDepth, envWalkDirs)
		hidden = append(hidden, files...)
		if !complete {
			notes = append(notes, envWalkNote)
		}
	}
	if err := p.validate(self, argv, hidden, secrets); err != nil {
		return nil, nil, err
	}

	private := []mount{{target: "/tmp"}, {target: "/dev/shm"}, {target: h.run}}
	mounts := h.runMounts()
	// A home under a private directory, as in a test, is shown read-only
	// again, as it would be anywhere else.
	if !visible(p.Home, private) && exists(p.Home) {
		mounts = append(mounts, readOnly(p.Home))
	}
	for _, path := range hidden {
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		mounts = append(mounts, hide(path, info.IsDir()))
	}
	if p.RuntimeDir != "" {
		mounts = append(mounts, mount{p.RuntimeDir, []string{"--perms", "0700", "--tmpfs", p.RuntimeDir}, false})
	}
	mounts = append(mounts, readWrite(p.Workspace))
	for _, path := range p.ReadWrite {
		mounts = append(mounts, readWrite(path))
	}
	// After the writable binds, so at the same depth the read-only one wins.
	guard, err := guardOni(p.Home, append([]string{p.Workspace}, p.ReadWrite...))
	if err != nil {
		return nil, nil, err
	}
	mounts = append(mounts, guard...)
	made := make(map[string]bool)
	for _, path := range p.Sockets {
		mounts = append(mounts, privateParents(path, p.RuntimeDir, made)...)
		mounts = append(mounts, readWrite(path))
	}
	byDepth(mounts)
	if !visible(self, append(slices.Clone(private), mounts...)) {
		mounts = append(mounts, readOnly(self))
		byDepth(mounts)
	}

	args := namespaceArgs(level.disableUserns)
	args = append(args, filesystemArgs(h.run)...)
	for _, m := range mounts {
		args = append(args, m.args...)
	}
	args = append(args, "--chdir", p.Workspace, "--", self, "shield-exec", "--")
	return append(args, argv...), notes, nil
}

// privateParents creates, 0700, each directory between the private runtime
// directory and path that bubblewrap would otherwise make with its default
// mode when binding path, because Oni's client refuses a runtime directory
// any other user could enter. made skips a directory already created.
func privateParents(path, runtimeDir string, made map[string]bool) []mount {
	if runtimeDir == "" || !inside(path, runtimeDir) {
		return nil
	}
	var dirs []string
	for dir := filepath.Dir(path); dir != runtimeDir; dir = filepath.Dir(dir) {
		dirs = append(dirs, dir)
	}
	var out []mount
	for _, dir := range slices.Backward(dirs) {
		if !made[dir] {
			made[dir] = true
			out = append(out, mount{dir, []string{"--perms", "0700", "--dir", dir}, false})
		}
	}
	return out
}

// byDepth orders mounts parent before child, so the most specific path
// wins: a workspace inside a hidden directory is seen again, and a hidden
// path inside the workspace stays hidden. Steps at the same depth keep
// their order.
func byDepth(mounts []mount) {
	slices.SortStableFunc(mounts, func(a, b mount) int {
		return cmp.Compare(depth(a.target), depth(b.target))
	})
}

// visible reports whether the host's own path can be read inside after
// mounts, given in the order they apply: the deepest step holding it
// decides, and the later of two at the same depth.
func visible(path string, mounts []mount) bool {
	shown, best := true, -1
	for _, m := range mounts {
		if within(path, m.target) && depth(m.target) >= best {
			shown, best = m.shows, depth(m.target)
		}
	}
	return shown
}

// hide covers path with an empty directory, or a file with /dev/null. The
// device bind is what lets /dev/null open there: a plain bind is nodev.
func hide(path string, dir bool) mount {
	if dir {
		return mount{path, []string{"--tmpfs", path}, false}
	}
	return mount{path, []string{"--dev-bind", "/dev/null", path}, false}
}

func readOnly(path string) mount {
	return mount{path, []string{"--ro-bind", path, path}, true}
}

func readWrite(path string) mount {
	return mount{path, []string{"--bind", path, path}, true}
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// depth is the number of components in a clean absolute path.
func depth(path string) int {
	if path == "/" {
		return 0
	}
	return strings.Count(path, "/")
}

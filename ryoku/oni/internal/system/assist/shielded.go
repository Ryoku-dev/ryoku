package assist

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"ryoku/oni/internal/harness"
	"ryoku/oni/internal/paths"
	"ryoku/oni/internal/shield"
	"ryoku/oni/wire"
)

// shieldedCommand is the bubblewrap command line and environment that run
// argv for s: the workspace and the harness's own state read-write, the
// other harnesses' state and the user's extra paths hidden, and only
// onid's agent socket reachable.
func (t *Sessions) shieldedCommand(rec harness.Record, s *Session, argv, caller, names, sessionEnv, readWrite, hide []string) ([]string, []string, error) {
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return nil, nil, wire.NewError(wire.CodeUnavailable, "Oni cannot find the home folder to shield the harness.")
	}
	home = filepath.Clean(home)
	self, err := t.self()
	if err != nil {
		return nil, nil, wire.NewError(wire.CodeUnavailable, err.Error())
	}
	own := existing(harness.DriverFor(rec).StateDirs(rec, home))
	var extra []string
	if t.deps.ShieldHide != nil {
		extra = t.deps.ShieldHide()
	}
	p := shield.Profile{
		Home:      home,
		Workspace: s.Workspace,
		ReadWrite: slices.Concat(own, existing(readWrite)),
		// every chat's folder is hidden; a chat's own work folder is its
		// workspace, which the shield binds back over the hidden one
		Hide:       slices.Concat(otherStateDirs(rec, home, own), expandHome(extra, home), []string{paths.ChatFolders()}, hide),
		Env:        shieldEnv(caller, slices.Concat(rec.Env, names), sessionEnv, s.Token),
		Sockets:    agentSocket(),
		RuntimeDir: runtimeBase(),
	}
	cmd, err := shield.Command(p, self, argv)
	if err != nil {
		return nil, nil, wire.NewError(wire.CodeUnavailable, err.Error())
	}
	s.Shield = &wire.ShieldProfile{Workspace: p.Workspace, ReadWrite: slices.Clone(p.ReadWrite), Hide: slices.Clone(p.Hide)}
	return cmd.Args, cmd.Env, nil
}

// otherStateDirs are the state directories of every other registered
// harness, less those that overlap the running one's: two records of one
// harness share their folders, and the shield refuses to hide what it must
// also let the harness write.
func otherStateDirs(rec harness.Record, home string, own []string) []string {
	list, err := harness.List()
	if err != nil {
		return nil
	}
	var out []string
	for _, other := range list {
		if other.ID == rec.ID {
			continue
		}
		for _, dir := range harness.DriverFor(other).StateDirs(other, home) {
			if !filepath.IsAbs(dir) || overlaps(dir, own) || slices.Contains(out, dir) {
				continue
			}
			out = append(out, dir)
		}
	}
	return out
}

func overlaps(dir string, own []string) bool {
	for _, o := range own {
		if within(dir, o) || within(o, dir) {
			return true
		}
	}
	return false
}

// within reports whether path is dir or lies inside it.
func within(path, dir string) bool {
	return path == dir || strings.HasPrefix(path, strings.TrimSuffix(dir, "/")+"/")
}

// existing keeps the paths that exist; the shield binds only those.
func existing(list []string) []string {
	var out []string
	for _, p := range list {
		if _, err := os.Stat(p); err == nil && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}

// expandHome reads a leading "~/" as the home folder. Anything else that
// is not absolute stays as given, so the shield refuses it instead of it
// being dropped unnoticed.
func expandHome(list []string, home string) []string {
	out := make([]string, 0, len(list))
	for _, p := range list {
		if rest, ok := strings.CutPrefix(p, "~/"); ok {
			p = filepath.Join(home, rest)
		}
		out = append(out, p)
	}
	return out
}

// agentSocket is onid.sock when it is listening; the shield shows it at
// its usual path and nothing else of the runtime directory.
func agentSocket() []string {
	path, err := paths.AgentSocket()
	if err != nil {
		return nil
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Type() != fs.ModeSocket {
		return nil
	}
	return []string{path}
}

// runtimeBase is the user's runtime directory, which the shield replaces
// with an empty private one.
func runtimeBase() string {
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if !filepath.IsAbs(dir) || filepath.Clean(dir) != dir {
		return ""
	}
	return dir
}

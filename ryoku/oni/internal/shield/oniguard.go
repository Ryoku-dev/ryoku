package shield

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// guarded are what a session must never change because later Oni runs
// trust them: the shell.json files Oni reads its switches from (fullAccess,
// the shield itself), and Oni's data folder, whose AGENTS.md every later
// ask is given to read. Each below the home's default layout and where an
// XDG variable moves it.
func guarded(home string) []string {
	bases := []struct{ env, fallback, sub string }{
		{"XDG_CONFIG_HOME", ".config", "ryoku/shell.json"},
		{"XDG_DATA_HOME", ".local/share", "ryoku/oni"},
	}
	var out []string
	for _, b := range bases {
		out = append(out, filepath.Join(home, b.fallback, b.sub))
		if dir := os.Getenv(b.env); filepath.IsAbs(dir) {
			if p := filepath.Join(filepath.Clean(dir), b.sub); !slices.Contains(out, p) {
				out = append(out, p)
			}
		}
	}
	return out
}

// maxLinkHops bounds how many links the guard follows from a guarded path.
const maxLinkHops = 8

// oniGuard keeps Oni's guarded paths unchangeable inside a shield whose
// writable paths would otherwise reach them. The rest of the home is
// already read-only, so it only acts inside a writable path.
type oniGuard struct {
	writable []string
	mounts   []mount
	seen     map[string]bool
}

// guardOni returns the read-only binds that keep each guarded path of home
// from being written, replaced, removed or created inside, given the paths
// that are writable there.
//
// A file that exists is bound read-only over itself: a write fails, and its
// entry, being a mount point, can be neither renamed over nor unlinked. A
// folder is bound read-only over itself, so nothing in it can be written,
// made, removed or replaced, while what the shield hides inside it (Kura)
// stays hidden. A path that does not exist has no entry to bind, and making
// one would create it in the user's home, so the nearest folder that would
// hold it is bound read-only instead, which stops any entry being made
// there. A link on the way has its own entry protected the same way,
// through the folder holding it. Where the folder to protect is itself a
// writable path, binding it would make the whole of it read-only, so the
// profile is refused instead.
func guardOni(home string, writable []string) ([]mount, error) {
	g := &oniGuard{seen: make(map[string]bool)}
	for _, w := range writable {
		g.writable = append(g.writable, w)
		if real, err := filepath.EvalSymlinks(w); err == nil && real != w {
			g.writable = append(g.writable, real)
		}
	}
	for _, path := range guarded(home) {
		if err := g.file(path); err != nil {
			return nil, err
		}
	}
	return g.mounts, nil
}

// reachable reports whether path lies in a writable path.
func (g *oniGuard) reachable(path string) bool {
	return slices.ContainsFunc(g.writable, func(w string) bool { return within(path, w) })
}

func (g *oniGuard) bind(path string) {
	if !g.seen[path] {
		g.seen[path] = true
		g.mounts = append(g.mounts, readOnly(path))
	}
}

// file protects one settings file: the links on its way, then the file
// itself where it exists, or the directory that would hold it.
func (g *oniGuard) file(path string) error {
	if err := g.links(path); err != nil {
		return err
	}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		info, err := os.Stat(real)
		switch {
		case err != nil:
			return nil
		case info.IsDir():
			return g.directory(real)
		case g.reachable(real):
			g.bind(real)
		}
		return nil
	}
	for dir := filepath.Dir(path); ; dir = filepath.Dir(dir) {
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			return g.directory(real)
		}
		if dir == "/" {
			return nil
		}
	}
}

// links walks path one name at a time and protects the entry of every link
// it passes, through the real directory holding that link.
func (g *oniGuard) links(path string) error {
	cur, rest, hops := "/", strings.Split(strings.TrimPrefix(path, "/"), "/"), 0
	for len(rest) > 0 {
		next := filepath.Join(cur, rest[0])
		rest = rest[1:]
		info, err := os.Lstat(next)
		if err != nil {
			return nil
		}
		if info.Mode().Type() != fs.ModeSymlink {
			cur = next
			continue
		}
		if hops++; hops > maxLinkHops {
			return nil
		}
		if err := g.directory(cur); err != nil {
			return err
		}
		target, err := os.Readlink(next)
		if err != nil {
			return nil
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(cur, target)
		}
		rest = append(strings.Split(strings.TrimPrefix(filepath.Clean(target), "/"), "/"), rest...)
		cur = "/"
	}
	return nil
}

// directory keeps any entry in the real directory dir from being made,
// removed or replaced, when dir lies in a writable path.
func (g *oniGuard) directory(dir string) error {
	switch {
	case !g.reachable(dir):
		return nil
	case slices.Contains(g.writable, dir):
		return fmt.Errorf("The writable path %s holds Oni's own settings or knowledge, and the shield could keep a session from changing them only by making all of %s read-only. Choose a folder inside it or another one.", dir, dir)
	default:
		g.bind(dir)
		return nil
	}
}

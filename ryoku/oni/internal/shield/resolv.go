package shield

import (
	"io/fs"
	"os"
	"path/filepath"
)

// host is what the sandbox reads of the machine it runs on; tests stand in
// for it.
type host struct {
	// resolv is where name resolution reads its servers.
	resolv string
	// run is the host's /run, empty in every sandbox.
	run string
	// runShown are shown again under the empty run where they exist.
	runShown []string
}

// realHost is this machine: systemd-resolved, NetworkManager or resolvconf
// may make /etc/resolv.conf a link into /run, and NixOS runs its system, its
// setuid wrappers and its graphics drivers from there.
var realHost = host{
	resolv:   "/etc/resolv.conf",
	run:      "/run",
	runShown: []string{"/run/current-system", "/run/booted-system", "/run/wrappers", "/run/opengl-driver", "/run/opengl-driver-32"},
}

// runMounts shows read-only again, under the empty run directory, the file
// resolv.conf leads to when it leads there, each link of the way as a link,
// and what of runShown exists. A link stays a link, so a system directory
// reached through one is never copied.
func (h host) runMounts() []mount {
	var out []mount
	seen := make(map[string]bool)
	add := func(m mount) {
		if !seen[m.target] {
			seen[m.target] = true
			out = append(out, m)
		}
	}
	path := h.resolv
	for range 16 {
		info, err := os.Lstat(path)
		if err != nil {
			break
		}
		if info.Mode().Type() != fs.ModeSymlink {
			if inside(path, h.run) && info.Mode().IsRegular() {
				add(mount{path, []string{"--ro-bind", path, path}, true})
			}
			break
		}
		target, err := os.Readlink(path)
		if err != nil {
			break
		}
		if inside(path, h.run) {
			add(mount{path, []string{"--symlink", target, path}, true})
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(path), target)
		}
		path = filepath.Clean(target)
	}
	for _, path := range h.runShown {
		info, err := os.Lstat(path)
		switch {
		case err != nil || !inside(path, h.run):
		case info.Mode().Type() == fs.ModeSymlink:
			if target, err := os.Readlink(path); err == nil {
				add(mount{path, []string{"--symlink", target, path}, true})
			}
		default:
			add(mount{path, []string{"--ro-bind", path, path}, true})
		}
	}
	return out
}

package peer

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Names are the names process pid runs under, as a person would call it:
// the base name of its program, its comm, and the base names of its first
// two arguments, since a script runs as its interpreter with its own path
// after it, as in "node /usr/bin/pi". Each is read on its own, so a process
// that hides its program still shows its comm and arguments; nil means
// nothing of it could be read. A process sets all of these itself, so they
// name it for people and never prove what it is.
func Names(pid int) []string {
	dir := filepath.Join("/proc", strconv.Itoa(pid))
	var out []string
	add := func(name string) {
		name = strings.TrimSpace(name)
		if name != "" && name != "." && name != "/" && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	if link, err := os.Readlink(filepath.Join(dir, "exe")); err == nil {
		add(filepath.Base(strings.TrimSuffix(link, " (deleted)")))
	}
	if comm, err := os.ReadFile(filepath.Join(dir, "comm")); err == nil {
		add(string(comm))
	}
	if cmdline, err := os.ReadFile(filepath.Join(dir, "cmdline")); err == nil {
		args := bytes.Split(bytes.TrimSuffix(cmdline, []byte{0}), []byte{0})
		for _, arg := range args[:min(len(args), 2)] {
			add(filepath.Base(string(arg)))
		}
	}
	return out
}

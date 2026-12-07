package shield

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// maxAncestors bounds the walk up a process's parents; real chains are a
// few dozen deep at most.
const maxAncestors = 256

// Inside reports whether process pid runs inside one of Oni's shields: some
// ancestor is Oni's own bubblewrap run, its program BwrapPath and its
// arguments carrying the hand-over to `shield-exec`, so another program's
// bubblewrap sandbox (a Flatpak application, say) does not count. A process
// that has vanished or cannot be read counts as inside, so a caller that
// trusts only what is outside fails closed.
//
// A shielded program cannot shed this ancestry: it has its own PID
// namespace, so a process that leaves its parent is adopted by that
// namespace's init, which is the shield's bubblewrap, and the namespace
// dies with it. A few /proc reads per ancestor make it cheap enough to ask
// for every connection.
func Inside(pid int) bool {
	bwrap := BwrapPath
	if real, err := filepath.EvalSymlinks(bwrap); err == nil {
		bwrap = real
	}
	uid := os.Getuid()
	for range maxAncestors {
		if pid <= 0 {
			return false
		}
		dir := "/proc/" + strconv.Itoa(pid)
		var st syscall.Stat_t
		if err := syscall.Stat(dir, &st); err != nil {
			return true
		}
		// Oni runs bubblewrap as the user, so a process of another user is
		// never its shield.
		if int(st.Uid) == uid {
			shield, err := isShield(dir, bwrap)
			if err != nil || shield {
				return true
			}
		}
		if pid == 1 {
			return false
		}
		parent, err := parentOf(dir)
		if err != nil {
			return true
		}
		pid = parent
	}
	return true
}

// isShield reports whether the process at dir is bubblewrap run with
// Oni's hand-over. Some of the user's own processes cannot be inspected
// (systemd --user is not dumpable, so its program cannot be read); such a
// process counts as a shield only when its arguments carry the hand-over,
// which leans to inside for a process that imitates one.
func isShield(dir, bwrap string) (bool, error) {
	cmdline, err := os.ReadFile(dir + "/cmdline")
	if err != nil {
		return false, err
	}
	if !handsOver(cmdline) {
		return false, nil
	}
	exe, err := os.Readlink(dir + "/exe")
	if err != nil {
		return true, nil
	}
	return exe == bwrap, nil
}

// handsOver reports whether NUL-separated arguments run `shield-exec --`.
func handsOver(cmdline []byte) bool {
	args := strings.Split(string(bytes.TrimSuffix(cmdline, []byte{0})), "\x00")
	for i := 1; i+1 < len(args); i++ {
		if args[i] == "shield-exec" && args[i+1] == "--" {
			return true
		}
	}
	return false
}

// parentOf reads the parent pid from dir/stat, after the command name,
// which may itself hold spaces and parentheses.
func parentOf(dir string) (int, error) {
	stat, err := os.ReadFile(dir + "/stat")
	if err != nil {
		return 0, err
	}
	end := bytes.LastIndexByte(stat, ')')
	if end < 0 {
		return 0, syscall.EINVAL
	}
	fields := strings.Fields(string(stat[end+1:]))
	if len(fields) < 2 {
		return 0, syscall.EINVAL
	}
	return strconv.Atoi(fields[1])
}

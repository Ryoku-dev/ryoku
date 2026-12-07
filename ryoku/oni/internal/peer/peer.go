// Package peer names the process on the other end of a unix socket from what
// the kernel says about it, never from what the process says about itself.
package peer

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// Info is one process as the kernel reports it. Start is its start time in
// clock ticks since boot, which with Pid names the process even after the
// pid is reused.
type Info struct {
	Pid   int
	Uid   int
	Gid   int
	Exe   string
	Start uint64
	// Replaced is true when the process's program file was removed or
	// replaced on disk after it started, as an upgrade does.
	Replaced bool
	// file is the program file the process runs, read with Exe, so Runs
	// never needs the process's /proc entry again.
	file os.FileInfo
}

// Cred reads only what the kernel attached to the socket: the pid and uid
// of the process that opened the other end. It reads nothing from /proc,
// so it also names a process this user may not inspect, such as the
// keeper, which makes itself undumpable.
func Cred(conn *net.UnixConn) (pid, uid int, err error) {
	cred, err := ucred(conn)
	if err != nil {
		return 0, 0, err
	}
	return int(cred.Pid), int(cred.Uid), nil
}

func ucred(conn *net.UnixConn) (*syscall.Ucred, error) {
	raw, err := conn.SyscallConn()
	if err != nil {
		return nil, err
	}
	var cred *syscall.Ucred
	var credErr error
	if err := raw.Control(func(fd uintptr) {
		cred, credErr = syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
	}); err != nil {
		return nil, err
	}
	if credErr != nil {
		return nil, fmt.Errorf("could not read the peer's credentials: %w", credErr)
	}
	if cred.Pid <= 0 {
		return nil, errors.New("the peer's process is not visible from here")
	}
	return cred, nil
}

// ErrHidden is a process whose program this one may not read: one that
// made itself undumpable, as the Oni app does outside the moment it dials.
var ErrHidden = errors.New("the program has made itself unreadable to other programs")

// Of reads the credentials of the process that opened the other end of conn.
// The executable and start time are read twice around each other, so a
// process that exited and had its pid reused in between is refused. A
// process whose executable is hidden is refused with ErrHidden, and the
// Info still names its pid, user and start time, so a server can tell its
// own user why.
func Of(conn *net.UnixConn) (Info, error) {
	cred, err := ucred(conn)
	if err != nil {
		return Info{}, err
	}
	pid := int(cred.Pid)
	_, start, err := stat(pid)
	if err != nil {
		return Info{}, err
	}
	info := Info{Pid: pid, Uid: int(cred.Uid), Gid: int(cred.Gid), Start: start}
	link, file, err := executable(pid)
	if errors.Is(err, ErrHidden) {
		return info, err
	}
	if err != nil {
		return Info{}, err
	}
	if _, again, err := stat(pid); err != nil || again != start {
		return Info{}, errors.New("the peer's process exited while it was being checked")
	}
	info.Exe, info.file = link, file
	// the kernel marks a link whose file is gone; a file that merely has
	// that suffix in its name still has a link to it
	if name, marked := strings.CutSuffix(link, " (deleted)"); marked && file.Sys().(*syscall.Stat_t).Nlink == 0 {
		info.Exe, info.Replaced = name, true
	}
	return info, nil
}

// Runs reports whether the process ran the program file at path when Of
// read it, compared by file identity with symlinks on path resolved. A
// program replaced on disk since it started still counts as its path, which
// only a process started from that path can show.
func (i Info) Runs(path string) bool {
	want, err := filepath.EvalSymlinks(path)
	if err != nil || i.file == nil {
		return false
	}
	if i.Replaced {
		return i.Exe == want
	}
	wantInfo, err := os.Stat(want)
	return err == nil && os.SameFile(i.file, wantInfo)
}

// SameUser reports whether the process runs as this process's user.
func (i Info) SameUser() bool { return i.Uid == os.Getuid() }

// IsParent reports whether the process is this process's parent.
func (i Info) IsParent() bool { return i.Pid > 0 && i.Pid == os.Getppid() }

// Alive reports whether the same process, not a later one with its pid, is
// still running.
func (i Info) Alive() bool {
	_, start, err := stat(i.Pid)
	return err == nil && start == i.Start
}

// Lineage is pid and then its parents' pids, at most max of them. It reads
// only /proc/<pid>/stat, which every process of this user may read even
// when it hides the rest of its entry. The walk ends at init or at a
// process that has gone.
func Lineage(pid int, max int) []int {
	var out []int
	for pid > 0 && len(out) < max {
		ppid, _, err := stat(pid)
		if err != nil {
			break
		}
		out = append(out, pid)
		pid = ppid
	}
	return out
}

// Label names a process for people: its executable's base name and pid.
func Label(i Info) string {
	if i.Exe == "" {
		return "pid " + strconv.Itoa(i.Pid)
	}
	return filepath.Base(i.Exe) + " (" + strconv.Itoa(i.Pid) + ")"
}

// executable is the link to the program a process runs and that program's
// file, both read while the process lets this one read them.
func executable(pid int) (string, os.FileInfo, error) {
	exe := filepath.Join("/proc", strconv.Itoa(pid), "exe")
	link, err := os.Readlink(exe)
	if errors.Is(err, fs.ErrPermission) {
		return "", nil, fmt.Errorf("could not read the executable of process %d: %w", pid, ErrHidden)
	}
	if err != nil {
		return "", nil, fmt.Errorf("could not read the executable of process %d: %w", pid, err)
	}
	file, err := os.Stat(exe)
	if errors.Is(err, fs.ErrPermission) {
		return "", nil, fmt.Errorf("could not read the executable of process %d: %w", pid, ErrHidden)
	}
	if err != nil {
		return "", nil, fmt.Errorf("could not read the executable of process %d: %w", pid, err)
	}
	if _, ok := file.Sys().(*syscall.Stat_t); !ok {
		return "", nil, fmt.Errorf("could not read the executable of process %d", pid)
	}
	return link, file, nil
}

// stat reads the parent pid and start time from /proc/<pid>/stat. The
// command name in parentheses may hold spaces and parentheses, so the fields
// are counted from the last closing parenthesis.
func stat(pid int) (ppid int, start uint64, err error) {
	b, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat"))
	if err != nil {
		return 0, 0, fmt.Errorf("process %d is not running: %w", pid, err)
	}
	end := bytes.LastIndexByte(b, ')')
	if end < 0 {
		return 0, 0, fmt.Errorf("could not read the status of process %d", pid)
	}
	// after the name: state(3) ppid(4) ... starttime(22)
	fields := strings.Fields(string(b[end+1:]))
	if len(fields) < 20 {
		return 0, 0, fmt.Errorf("could not read the status of process %d", pid)
	}
	ppid, err = strconv.Atoi(fields[1])
	if err != nil {
		return 0, 0, fmt.Errorf("could not read the status of process %d", pid)
	}
	start, err = strconv.ParseUint(fields[19], 10, 64)
	if err != nil {
		return 0, 0, fmt.Errorf("could not read the status of process %d", pid)
	}
	return ppid, start, nil
}

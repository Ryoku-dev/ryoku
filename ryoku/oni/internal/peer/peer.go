// Package peer names the process on the other end of a unix socket from what
// the kernel says about it, never from what the process says about itself.
package peer

import (
	"bytes"
	"errors"
	"fmt"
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

// Of reads the credentials of the process that opened the other end of conn.
// The executable and start time are read twice around each other, so a
// process that exited and had its pid reused in between is refused.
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
	exe, err := executable(pid)
	if err != nil {
		return Info{}, err
	}
	if _, again, err := stat(pid); err != nil || again != start {
		return Info{}, errors.New("the peer's process exited while it was being checked")
	}
	return Info{Pid: pid, Uid: int(cred.Uid), Gid: int(cred.Gid), Exe: exe, Start: start}, nil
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

// Ancestry is the process pid and then its parents, at most max of them,
// for naming who asked. A process this user may not inspect has an empty
// Exe; the walk ends at init or at a process that has gone.
func Ancestry(pid int, max int) []Info {
	var out []Info
	for pid > 0 && len(out) < max {
		ppid, start, err := stat(pid)
		if err != nil {
			break
		}
		info := Info{Pid: pid, Uid: -1, Gid: -1, Start: start}
		if fi, err := os.Stat(filepath.Join("/proc", strconv.Itoa(pid))); err == nil {
			if st, ok := fi.Sys().(*syscall.Stat_t); ok {
				info.Uid, info.Gid = int(st.Uid), int(st.Gid)
			}
		}
		info.Exe, _ = executable(pid)
		out = append(out, info)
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

// executable is the binary a process runs. One replaced on disk since the
// process started, as by an upgrade, still counts as the path it ran from.
func executable(pid int) (string, error) {
	exe, err := os.Readlink(filepath.Join("/proc", strconv.Itoa(pid), "exe"))
	if err != nil {
		return "", fmt.Errorf("could not read the executable of process %d: %w", pid, err)
	}
	return strings.TrimSuffix(exe, " (deleted)"), nil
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

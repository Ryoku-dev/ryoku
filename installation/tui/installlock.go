package main

// installlock.go is the one-install-at-a-time lock the text installer and the
// Shinkigen bridge share: a flock on ryoku-install.lock. The front end that
// starts an install takes it and hands the locked fd to the backend, so the
// lock lives as long as the backend does, even when the front end is killed
// (the GUI's watchdog takes the bridge down with it). The file records the
// install's log and the backend's pid for whoever looks next.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// runtimePath is where a run file lives: /run on the live system, the user's
// runtime dir for an unprivileged dry run.
func runtimePath(name string) string {
	if bridgeIsRoot() {
		return filepath.Join("/run", name)
	}
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		dir = os.TempDir()
	}
	return filepath.Join(dir, name)
}

func installLockPath() string { return runtimePath("ryoku-install.lock") }

var errInstallRunning = errors.New("install running")

// installLock is a held lock: the open file the flock belongs to.
type installLock struct{ f *os.File }

// takeInstallLock holds the install lock until Close, or reports that another
// install holds it. A lock kept only by a stray child of a finished backend (a
// daemon that inherited the fd) is stale: the file is replaced, not waited on.
func takeInstallLock(logPath string) (*installLock, error) {
	for range 2 {
		f, err := os.OpenFile(installLockPath(), os.O_CREATE|os.O_RDWR, 0o644)
		if err != nil {
			return nil, err
		}
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			l := &installLock{f}
			l.record(logPath, 0)
			return l, nil
		}
		_, pid := readLockInfo(f)
		f.Close()
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, err
		}
		if pid == 0 || processAlive(pid) {
			return nil, errInstallRunning
		}
		if err := os.Remove(installLockPath()); err != nil {
			return nil, err
		}
	}
	return nil, errInstallRunning
}

// record writes the install's log and, once it started, the backend's pid.
func (l *installLock) record(logPath string, pid int) {
	_ = l.f.Truncate(0)
	_, _ = l.f.WriteAt(fmt.Appendf(nil, "%s\n%d\n", logPath, pid), 0)
}

// file is the locked fd, for exec.Cmd.ExtraFiles: the backend inherits the
// lock and keeps it until it exits.
func (l *installLock) file() *os.File { return l.f }

func (l *installLock) Close() error { return l.f.Close() }

// installLockHeld reports whether an install is running and the log it writes,
// whoever started it and whether that front end is still alive.
func installLockHeld() (bool, string) {
	f, err := os.Open(installLockPath())
	if err != nil {
		return false, ""
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH|syscall.LOCK_NB); err == nil {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		return false, ""
	}
	logPath, pid := readLockInfo(f)
	if pid != 0 && !processAlive(pid) {
		return false, "" // only a stray inheritor holds it; the install is over
	}
	return true, logPath
}

// readLockInfo reads the log path and backend pid (0 before the backend
// started) a lock file records.
func readLockInfo(f *os.File) (string, int) {
	buf := make([]byte, 4096)
	n, _ := f.ReadAt(buf, 0)
	lines := strings.SplitN(string(buf[:n]), "\n", 3)
	logPath, pid := strings.TrimSpace(lines[0]), 0
	if len(lines) > 1 {
		pid, _ = strconv.Atoi(strings.TrimSpace(lines[1]))
	}
	return logPath, pid
}

func processAlive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

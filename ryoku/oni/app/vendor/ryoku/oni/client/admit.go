package client

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"syscall"

	"ryoku/oni/wire"
)

// impostor is the sentence for a listener that is not Oni's.
const impostor = "Something else is answering on Oni's socket, so nothing was sent."

// DaemonPath names the onid file the admin sockets must be served by. The
// default is the onid beside the caller's own executable; tests and unusual
// installs replace it.
var DaemonPath = func() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("could not find this program's own file: %w", err)
	}
	return filepath.Join(filepath.Dir(exe), "onid"), nil
}

// DefaultAdmit returns the check Dial applies to side's listener: the uid on
// every side, and on the admin side the daemon's executable. A socket is
// trusted by who the kernel says listens on it, never by its name: any
// program of this user could bind the name while Oni is down.
func DefaultAdmit(side wire.Side) func(*net.UnixConn) error {
	return func(uc *net.UnixConn) error {
		cred, err := peerCred(uc)
		if err != nil {
			return err
		}
		if cred.Uid != uint32(os.Getuid()) {
			return wire.NewError(wire.CodeDenied, impostor)
		}
		// Inside the Shield onid's process is not visible, so on the agent
		// side the uid is all that can be checked. The keeper is checked by
		// pid when Dial reaches Kura's admin side.
		if side != wire.SideAdmin {
			return nil
		}
		return isDaemon(cred.Pid)
	}
}

// isDaemon compares the peer's executable with DaemonPath by file identity.
// A daemon started before an update replaced its file still counts: its
// link names the expected path marked deleted, which only a process started
// from that path can show.
func isDaemon(pid int32) error {
	want, err := DaemonPath()
	if err != nil {
		return err
	}
	exe := fmt.Sprintf("/proc/%d/exe", pid)
	link, err := os.Readlink(exe)
	if err != nil {
		return wire.NewError(wire.CodeDenied, impostor)
	}
	if link == want+" (deleted)" {
		return nil
	}
	wantInfo, err := os.Stat(want)
	if err != nil {
		return fmt.Errorf("could not check Oni's daemon file %s: %w", want, err)
	}
	gotInfo, err := os.Stat(exe)
	if err != nil || !os.SameFile(gotInfo, wantInfo) {
		return wire.NewError(wire.CodeDenied, impostor)
	}
	return nil
}

// admitKeeper admits only the keeper control reported. The keeper is not
// dumpable, so its executable cannot be read; its pid, vouched for by the
// control role that started it, is what identifies it.
func admitKeeper(pid int) func(*net.UnixConn) error {
	return func(uc *net.UnixConn) error {
		cred, err := peerCred(uc)
		if err != nil {
			return err
		}
		if pid <= 0 || cred.Pid != int32(pid) || cred.Uid != uint32(os.Getuid()) {
			return wire.NewError(wire.CodeDenied, impostor)
		}
		return nil
	}
}

func peerCred(uc *net.UnixConn) (*syscall.Ucred, error) {
	raw, err := uc.SyscallConn()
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
		return nil, fmt.Errorf("could not learn who serves Oni's socket: %w", credErr)
	}
	return cred, nil
}

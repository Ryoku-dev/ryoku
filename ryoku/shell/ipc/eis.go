package main

import (
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

// The session's libei socket. Agents that bring their own computer use, such
// as OMP, find input through LIBEI_SOCKET, because none of Ryoku's
// compositors has a RemoteDesktop portal. Each client gets its own `ryoku agent eis`, which
// holds the protocol and checks the owner's opt-in, so nothing idles here but
// the socket.

const eisSocket = "ryoku-eis-0"

// eisCommand serves one client on fd 3; tests swap it.
var eisCommand = []string{"ryoku", "agent", "eis", "--fd", "3"}

func (d *daemon) startEIS() {
	path := filepath.Join(filepath.Dir(sockPath()), eisSocket)
	_ = os.Remove(path)
	old := syscall.Umask(0o077)
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	syscall.Umask(old)
	if err != nil {
		log.Printf("ryoku-shell: libei socket: %v", err)
		return
	}
	go func() {
		<-d.quit
		_ = ln.Close()
	}()
	go serveEIS(ln)
	// Browsers look for a reader of their controls once, when they start, so a
	// desktop with computer use on says so at login, not at the first task.
	go func() { _ = exec.Command("ryoku", "agent", "ready").Run() }()
}

func serveEIS(ln *net.UnixListener) {
	for {
		conn, err := ln.AcceptUnix()
		if err != nil {
			return
		}
		handOffEIS(conn)
	}
}

func handOffEIS(conn *net.UnixConn) {
	defer conn.Close()
	file, err := conn.File()
	if err != nil {
		return
	}
	defer file.Close()
	cmd := exec.Command(eisCommand[0], eisCommand[1:]...)
	cmd.ExtraFiles = []*os.File{file}
	if err := cmd.Start(); err != nil {
		log.Printf("ryoku-shell: libei client: %v", err)
		return
	}
	go func() { _ = cmd.Wait() }()
}

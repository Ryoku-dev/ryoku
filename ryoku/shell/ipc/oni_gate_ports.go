package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const (
	oniGateDefaultPort = 4102
	oniGateRetries     = 5
	oniRetireLimit     = 20 * time.Second
)

// oniGateState is what the shell knows of the Gate: the switches as last read
// from shell.json and the listeners it holds for onid while onid sleeps.
type oniGateState struct {
	seen    bool
	oniOn   bool
	gateOn  bool
	port    int
	portOK  bool
	held    *oniGateHold
	retry   *time.Timer
	retries int
}

// oniGateHold is one bound pair of listeners. The shell never accepts on them;
// it only notices a waiting client and starts onid, which inherits them.
type oniGateHold struct {
	port  int
	files []*os.File // 127.0.0.1 first, then ::1 when the machine has IPv6
	fds   []int32
	wakeR *os.File
	wakeW *os.File
	stop  chan struct{}
	done  chan struct{}
}

// oniGatePort reads oni.gate.port: absent means the default, and a value out
// of range is refused rather than silently replaced.
func oniGatePort(raw *float64) (int, bool) {
	if raw == nil {
		return oniGateDefaultPort, true
	}
	port := int(*raw)
	return port, float64(port) == *raw && port >= 1024 && port <= 65535
}

func oniGateListen(family, port int) (*os.File, error) {
	fd, err := unix.Socket(family, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	var addr unix.Sockaddr = &unix.SockaddrInet4{Port: port, Addr: [4]byte{127, 0, 0, 1}}
	if family == unix.AF_INET6 {
		if err := unix.SetsockoptInt(fd, unix.IPPROTO_IPV6, unix.IPV6_V6ONLY, 1); err != nil {
			unix.Close(fd)
			return nil, err
		}
		addr = &unix.SockaddrInet6{Port: port, Addr: [16]byte{15: 1}}
	}
	if err := unix.SetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_REUSEADDR, 1); err != nil {
		unix.Close(fd)
		return nil, err
	}
	if err := unix.Bind(fd, addr); err != nil {
		unix.Close(fd)
		return nil, err
	}
	if err := unix.Listen(fd, 128); err != nil {
		unix.Close(fd)
		return nil, err
	}
	return os.NewFile(uintptr(fd), fmt.Sprintf("oni-gate-%d", port)), nil
}

func bindOniGate(port int) (*oniGateHold, error) {
	v4, err := oniGateListen(unix.AF_INET, port)
	if err != nil {
		return nil, err
	}
	files := []*os.File{v4}
	v6, err := oniGateListen(unix.AF_INET6, port)
	switch {
	case err == nil:
		files = append(files, v6)
	case errors.Is(err, unix.EAFNOSUPPORT) || errors.Is(err, unix.EADDRNOTAVAIL):
	default:
		v4.Close()
		return nil, err
	}
	wakeR, wakeW, err := os.Pipe()
	if err != nil {
		for _, f := range files {
			f.Close()
		}
		return nil, err
	}
	h := &oniGateHold{port: port, files: files, wakeR: wakeR, wakeW: wakeW, stop: make(chan struct{}), done: make(chan struct{})}
	for _, f := range files {
		h.fds = append(h.fds, int32(f.Fd()))
	}
	return h, nil
}

func oniGateBindMessage(port int, err error) string {
	if errors.Is(err, unix.EADDRINUSE) {
		return fmt.Sprintf("Another program is using port %d, so the Oni Gate cannot open there.", port)
	}
	return fmt.Sprintf("The Oni Gate could not open port %d.", port)
}

// release stops the watcher before closing, so poll never waits on a closed
// descriptor. onid keeps its own copies until it exits.
func (h *oniGateHold) release() {
	close(h.stop)
	_, _ = h.wakeW.Write([]byte{0})
	<-h.done
	for _, f := range h.files {
		_ = f.Close()
	}
	_ = h.wakeR.Close()
	_ = h.wakeW.Close()
}

// gateFilesLocked lists the descriptors onid inherits after the lifeline and
// the link, and the value of ONID_GATE_FDS that names them.
func (s *oniService) gateFilesLocked() ([]*os.File, string) {
	h := s.gate.held
	if h == nil {
		return nil, ""
	}
	names := make([]string, len(h.files))
	for i := range h.files {
		names[i] = fmt.Sprint(5 + i)
	}
	return h.files, strings.Join(names, ",")
}

func (s *oniService) gateWantedLocked() bool {
	return s.gate.oniOn && s.gate.gateOn && !s.brokerStopped
}

func (s *oniService) stopGateRetryLocked() {
	if s.gate.retry != nil {
		s.gate.retry.Stop()
		s.gate.retry = nil
	}
}

// syncGateLocked makes the held listeners match the switches. A hold it takes
// down is returned so the caller releases it after unlocking: its watcher may
// be waiting on s.mu. A running onid is told at once, since it only inherits
// listeners when it starts.
func (s *oniService) syncGateLocked() *oniGateHold {
	g := &s.gate
	want := s.gateWantedLocked()
	var drop, fresh *oniGateHold
	if g.held != nil && (!want || !g.portOK || g.held.port != g.port) {
		drop, g.held = g.held, nil
	}
	message := ""
	switch {
	case !want:
		s.stopGateRetryLocked()
	case !g.portOK:
		message = "Choose a port from 1024 to 65535 for the Oni Gate."
	case g.held == nil:
		hold, err := bindOniGate(g.port)
		if err != nil {
			message = oniGateBindMessage(g.port, err)
			s.scheduleGateRetryLocked(err)
			break
		}
		s.stopGateRetryLocked()
		g.held, fresh = hold, hold
		go s.watchGate(hold)
	}
	if s.board != nil {
		s.board.setGateBindError(message)
	}
	if s.link != nil {
		switch {
		case fresh != nil:
			_ = s.link.sendGate(fresh.port, fresh.fds)
		case drop != nil:
			_ = s.link.sendGate(0, nil)
		}
	}
	return drop
}

// scheduleGateRetryLocked covers the port still being held by the shell
// daemon this one replaced, which lets go of it moments later.
func (s *oniService) scheduleGateRetryLocked(err error) {
	g := &s.gate
	if !errors.Is(err, unix.EADDRINUSE) || g.retry != nil || g.retries >= oniGateRetries {
		return
	}
	delay := time.Second << g.retries
	g.retries++
	g.retry = time.AfterFunc(delay, func() {
		s.mu.Lock()
		s.gate.retry = nil
		drop := s.syncGateLocked()
		s.mu.Unlock()
		if drop != nil {
			drop.release()
		}
	})
}

// configureGate applies oni.on, oni.gate.on and oni.gate.port. Turning either
// switch off asks onid to undo the Gate wiring it wrote into harness configs;
// the first settings read only records where things stand.
func (s *oniService) configureGate(oniOn, gateOn bool, port int, portOK bool) {
	s.mu.Lock()
	g := &s.gate
	retire := g.seen && ((g.oniOn && !oniOn) || (g.gateOn && !gateOn))
	g.seen, g.oniOn, g.gateOn, g.port, g.portOK = true, oniOn, gateOn, port, portOK
	g.retries = 0
	s.stopGateRetryLocked()
	drop := s.syncGateLocked()
	var cmd *exec.Cmd
	if retire {
		if s.retireCommand != nil {
			cmd = s.retireCommand()
		} else if path, err := onidExecutable(); err != nil {
			s.noteStartProblemLocked(err.Error())
		} else {
			cmd = exec.Command(path, "retire")
		}
	}
	s.mu.Unlock()
	if drop != nil {
		drop.release()
	}
	if cmd != nil {
		go s.runRetire(cmd)
	}
}

// runRetire gives `onid retire` a lifeline like any onid and a fixed time to
// finish; retirements run one at a time.
func (s *oniService) runRetire(cmd *exec.Cmd) {
	s.retireMu.Lock()
	defer s.retireMu.Unlock()
	reader, writer, err := os.Pipe()
	if err != nil {
		log.Printf("ryoku-shell: onid retire: %v", err)
		return
	}
	defer writer.Close()
	cmd.ExtraFiles = []*os.File{reader}
	cmd.Env = append(oniChildEnv(cmd.Env), "ONID_LIFELINE_FD=3")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	err = cmd.Start()
	_ = reader.Close()
	if err != nil {
		log.Printf("ryoku-shell: onid retire: %v", err)
		return
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	select {
	case err = <-exited:
	case <-time.After(oniRetireLimit):
		_ = cmd.Process.Kill()
		err = <-exited
	}
	if err != nil {
		log.Printf("ryoku-shell: onid retire: %v", err)
	}
}

// oniChildEnv is the environment an onid child starts from, without any ONID_
// variable it did not get from this daemon.
func oniChildEnv(base []string) []string {
	if base == nil {
		base = os.Environ()
	}
	env := make([]string, 0, len(base)+3)
	for _, kv := range base {
		if !strings.HasPrefix(kv, "ONID_") {
			env = append(env, kv)
		}
	}
	return env
}

// watchGate starts onid for the first client that knocks while onid is not
// running. While onid runs it serves the same sockets, so this only waits.
func (s *oniService) watchGate(h *oniGateHold) {
	defer close(h.done)
	fds := make([]unix.PollFd, 0, len(h.fds)+1)
	for _, fd := range h.fds {
		fds = append(fds, unix.PollFd{Fd: fd, Events: unix.POLLIN})
	}
	fds = append(fds, unix.PollFd{Fd: int32(h.wakeR.Fd()), Events: unix.POLLIN})
	for {
		s.mu.Lock()
		running, exited := s.child != nil, s.childExit
		s.mu.Unlock()
		if running {
			select {
			case <-exited:
			case <-h.stop:
				return
			}
			continue
		}
		for i := range fds {
			fds[i].Revents = 0
		}
		if _, err := unix.Poll(fds, -1); err != nil {
			if errors.Is(err, unix.EINTR) {
				continue
			}
			return
		}
		select {
		case <-h.stop:
			return
		default:
		}
		knocked := false
		for _, fd := range fds[:len(h.fds)] {
			if fd.Revents&unix.POLLNVAL != 0 {
				return
			}
			knocked = knocked || fd.Revents&unix.POLLIN != 0
		}
		if !knocked {
			continue
		}
		s.ensureDaemon()
		s.mu.Lock()
		started := s.child != nil
		s.mu.Unlock()
		if !started {
			select {
			case <-h.stop:
				return
			case <-time.After(time.Second):
			}
		}
	}
}

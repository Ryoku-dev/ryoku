package e2e

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// shell plays the desktop shell's side of Oni exactly as ryoku/shell/ipc
// does it: it owns start.sock, starts onid with the lifeline on fd 3, the
// supervisor link on fd 4 and the Gate's listeners on fds 5 and 6, shows
// approvals by answering them from a script, and runs `onid retire`.
type shell struct {
	t *testing.T
	h *home

	mu        sync.Mutex
	child     *exec.Cmd
	childExit chan struct{}
	exitErr   error
	lifeline  *os.File
	link      net.Conn
	linkMu    sync.Mutex
	broker    *net.UnixListener
	gate      []*os.File
	gatePort  int
	starts    int
	// knocks counts start requests on start.sock; a client knocks only
	// when a dial found no daemon that admitted it.
	knocks int

	// answer picks the verdict for an approval; "" leaves it waiting.
	answer    func(a linkApproval) string
	approvals []linkApproval
	ended     []string
	statuses  []linkStatus
	hellos    []linkHello
	notices   []json.RawMessage
	broken    []string
	seen      chan struct{}
}

type linkHello struct {
	V   int `json:"v"`
	Pid int `json:"pid"`
}

type linkApproval struct {
	ID        string   `json:"id"`
	Kind      string   `json:"kind"`
	Title     string   `json:"title"`
	Subject   string   `json:"subject"`
	Detail    []string `json:"detail"`
	Risk      string   `json:"risk"`
	Requester string   `json:"requester"`
	Options   []string `json:"options"`
	Expires   int64    `json:"expires"`
}

type linkStatus struct {
	Gate    string `json:"gate"`
	Kura    string `json:"kura"`
	Pending int    `json:"pending"`
	Harness string `json:"harness"`
	Wired   int    `json:"wired"`
}

func newShell(t *testing.T, h *home) *shell {
	s := &shell{t: t, h: h, seen: make(chan struct{}, 1)}
	t.Cleanup(s.shutdown)
	return s
}

// startBroker serves start.sock in Oni's runtime directory.
func (s *shell) startBroker() {
	dir := filepath.Join(s.h.runtime, "onid")
	if err := os.Mkdir(dir, 0o700); err != nil && !os.IsExist(err) {
		s.t.Fatal(err)
	}
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: filepath.Join(dir, "start.sock"), Net: "unix"})
	if err != nil {
		s.t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(dir, "start.sock"), 0o600); err != nil {
		s.t.Fatal(err)
	}
	s.broker = ln
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
				line, err := bufio.NewReader(io.LimitReader(conn, 7)).ReadString('\n')
				if err == nil && line == "start\n" {
					s.mu.Lock()
					s.knocks++
					s.mu.Unlock()
					_, _ = io.WriteString(conn, s.ensure())
					return
				}
				_, _ = io.WriteString(conn, "error\n")
			}()
		}
	}()
}

// ensure starts onid when none runs and says ok only once onid.sock is
// served by that child, as the shell's ensureDaemon does.
func (s *shell) ensure() string {
	if !s.h.oniOn() {
		return "disabled\n"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.child == nil {
		if err := s.startLocked(); err != nil {
			s.t.Logf("shell: could not start onid: %v", err)
			return "error\n"
		}
	}
	conn, err := net.DialTimeout("unix", filepath.Join(s.h.runtime, "onid", "onid.sock"), 100*time.Millisecond)
	if err != nil {
		return "wait\n"
	}
	defer conn.Close()
	cred, err := peerCred(conn.(*net.UnixConn))
	if err != nil || int(cred.Pid) != s.child.Process.Pid {
		return "wait\n"
	}
	return "ok\n"
}

// start runs onid now.
func (s *shell) start() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.child != nil {
		return
	}
	if err := s.startLocked(); err != nil {
		s.t.Fatal(err)
	}
}

func (s *shell) startLocked() error {
	cmd := exec.Command(filepath.Join(s.h.bin, "onid"))
	reader, writer, err := os.Pipe()
	if err != nil {
		return err
	}
	pair, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		return err
	}
	ours := os.NewFile(uintptr(pair[0]), "onid-link")
	theirs := os.NewFile(uintptr(pair[1]), "onid-link")
	conn, err := net.FileConn(ours)
	ours.Close()
	if err != nil {
		return err
	}
	env := append(s.h.daemonEnv(), "ONID_LIFELINE_FD=3", "ONID_LINK_FD=4")
	files := []*os.File{reader, theirs}
	if len(s.gate) > 0 {
		names := "5"
		if len(s.gate) == 2 {
			names = "5,6"
		}
		files = append(files, s.gate...)
		env = append(env, "ONID_GATE_FDS="+names)
	}
	cmd.Env = env
	cmd.ExtraFiles = files
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Stdout = s.h.daemonLog
	cmd.Stderr = s.h.daemonLog
	err = cmd.Start()
	reader.Close()
	theirs.Close()
	if err != nil {
		writer.Close()
		conn.Close()
		return err
	}
	s.starts++
	s.h.track(cmd.Process.Pid)
	exit := make(chan struct{})
	s.child, s.lifeline, s.link, s.childExit = cmd, writer, conn, exit
	go s.readLink(conn)
	_ = s.send(conn, map[string]any{"t": "hello", "v": 1})
	go func() {
		err := cmd.Wait()
		conn.Close()
		s.mu.Lock()
		s.exitErr = err
		if s.lifeline == writer {
			s.lifeline.Close()
			s.lifeline = nil
		}
		s.child, s.link = nil, nil
		close(exit)
		s.mu.Unlock()
	}()
	return nil
}

// running reports the onid the shell started, if it still runs.
func (s *shell) running() (*exec.Cmd, chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.child, s.childExit
}

// waitExit waits for the running onid to end and returns its error.
func (s *shell) waitExit(limit time.Duration) (error, bool) {
	_, exit := s.running()
	if exit == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.exitErr, true
	}
	select {
	case <-exit:
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.exitErr, true
	case <-time.After(limit):
		return nil, false
	}
}

// closeLifeline lets go of onid as the shell does when Oni is switched off.
func (s *shell) closeLifeline() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lifeline != nil {
		s.lifeline.Close()
		s.lifeline = nil
	}
}

func (s *shell) send(conn net.Conn, v any) error {
	line, err := json.Marshal(v)
	if err != nil {
		return err
	}
	s.linkMu.Lock()
	defer s.linkMu.Unlock()
	_ = conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
	_, err = conn.Write(append(line, '\n'))
	return err
}

// readLink reads onid's lines and closes the link on a broken one, as the
// shell does.
func (s *shell) readLink(conn net.Conn) {
	defer conn.Close()
	r := bufio.NewReaderSize(conn, 64*1024+1)
	for {
		line, err := r.ReadSlice('\n')
		if err != nil {
			return
		}
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		if !s.handle(conn, line) {
			s.mu.Lock()
			s.broken = append(s.broken, string(line))
			s.mu.Unlock()
			return
		}
	}
}

func (s *shell) handle(conn net.Conn, line []byte) bool {
	var head struct {
		T string `json:"t"`
	}
	if json.Unmarshal(line, &head) != nil {
		return false
	}
	defer s.poke()
	switch head.T {
	case "hello":
		var h linkHello
		if json.Unmarshal(line, &h) != nil || h.V != 1 {
			return false
		}
		s.mu.Lock()
		s.hellos = append(s.hellos, h)
		s.mu.Unlock()
	case "approval":
		var a linkApproval
		if json.Unmarshal(line, &a) != nil || len(a.ID) != 32 {
			return false
		}
		s.mu.Lock()
		s.approvals = append(s.approvals, a)
		answer := s.answer
		s.mu.Unlock()
		if answer != nil {
			if verdict := answer(a); verdict != "" {
				go func() { _ = s.send(conn, map[string]string{"t": "answer", "id": a.ID, "verdict": verdict}) }()
			}
		}
	case "approval.end":
		var e struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(line, &e) != nil || e.ID == "" {
			return false
		}
		s.mu.Lock()
		s.ended = append(s.ended, e.ID)
		s.mu.Unlock()
	case "status":
		var st linkStatus
		if json.Unmarshal(line, &st) != nil {
			return false
		}
		s.mu.Lock()
		s.statuses = append(s.statuses, st)
		s.mu.Unlock()
	case "notice":
		s.mu.Lock()
		s.notices = append(s.notices, append(json.RawMessage(nil), line...))
		s.mu.Unlock()
	case "wake":
		// the earliest moment a bot needs onid; zero for none
		var w struct {
			At *int64 `json:"at"`
		}
		if json.Unmarshal(line, &w) != nil || w.At == nil || *w.At < 0 {
			return false
		}
	case "triggers":
		// what the bots' event schedules and webhooks ask the shell to watch
		var tr struct {
			Port   int               `json:"port"`
			Hooks  []json.RawMessage `json:"hooks"`
			Events []json.RawMessage `json:"events"`
		}
		if json.Unmarshal(line, &tr) != nil || tr.Port < 0 || tr.Port > 65535 || (len(tr.Hooks) > 0 && tr.Port == 0) {
			return false
		}
	default:
		return false
	}
	return true
}

func (s *shell) poke() {
	select {
	case s.seen <- struct{}{}:
	default:
	}
}

// setAnswer sets how approvals are answered from now on.
func (s *shell) setAnswer(fn func(a linkApproval) string) {
	s.mu.Lock()
	s.answer = fn
	s.mu.Unlock()
}

// shown returns the approvals the link has shown so far.
func (s *shell) shown() []linkApproval {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]linkApproval(nil), s.approvals...)
}

// reply answers one approval now, as the person clicking on the desktop.
func (s *shell) reply(id, verdict string) {
	s.mu.Lock()
	conn := s.link
	s.mu.Unlock()
	if conn == nil {
		s.t.Fatal("no onid is running to answer")
	}
	if err := s.send(conn, map[string]string{"t": "answer", "id": id, "verdict": verdict}); err != nil {
		s.t.Fatal(err)
	}
}

// sessionState sends a desktop session line.
func (s *shell) sessionState(state string) {
	s.mu.Lock()
	conn := s.link
	s.mu.Unlock()
	if conn == nil {
		s.t.Fatal("no onid is running to tell")
	}
	if err := s.send(conn, map[string]string{"t": "session", "state": state}); err != nil {
		s.t.Fatal(err)
	}
}

// gateOff tells a running onid the Gate is off, as the shell does when the
// switch turns off, and lets go of the shell's own listeners.
func (s *shell) gateOff() {
	s.mu.Lock()
	conn := s.link
	for _, f := range s.gate {
		f.Close()
	}
	s.gate = nil
	s.mu.Unlock()
	if conn != nil {
		if err := s.send(conn, map[string]any{"t": "gate", "on": false}); err != nil {
			s.t.Fatal(err)
		}
	}
}

// holdGate binds the Gate's listeners, 127.0.0.1 first and [::1] when the
// machine has IPv6, on port or, when port is 0, on a free one.
func (s *shell) holdGate(port int) int {
	for range 20 {
		want := port
		if want == 0 {
			probe, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				s.t.Fatal(err)
			}
			want = probe.Addr().(*net.TCPAddr).Port
			probe.Close()
		}
		v4, err := gateListen(unix.AF_INET, want)
		if err != nil {
			if port != 0 {
				time.Sleep(100 * time.Millisecond)
			}
			continue
		}
		files := []*os.File{v4}
		v6, err := gateListen(unix.AF_INET6, want)
		switch {
		case err == nil:
			files = append(files, v6)
		case errors.Is(err, unix.EAFNOSUPPORT) || errors.Is(err, unix.EADDRNOTAVAIL):
		default:
			v4.Close()
			continue
		}
		s.mu.Lock()
		s.gate, s.gatePort = files, want
		s.mu.Unlock()
		return want
	}
	s.t.Fatal("no port for the Gate")
	return 0
}

// gateOn hands a running onid the listeners it holds, as the shell does
// when the Gate turns on while onid runs: the descriptors ride the same
// sendmsg as the gate line.
func (s *shell) gateOn() error {
	s.mu.Lock()
	conn, files, port := s.link, s.gate, s.gatePort
	s.mu.Unlock()
	if conn == nil || len(files) == 0 {
		return errors.New("no running onid or no held listeners to hand over")
	}
	fds := make([]int, len(files))
	for i, f := range files {
		fds[i] = int(f.Fd())
	}
	line, err := json.Marshal(map[string]any{"t": "gate", "on": true, "port": port, "listeners": len(fds)})
	if err != nil {
		return err
	}
	line = append(line, '\n')
	s.linkMu.Lock()
	defer s.linkMu.Unlock()
	_ = conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
	n, _, err := conn.(*net.UnixConn).WriteMsgUnix(line, unix.UnixRights(fds...), nil)
	if err == nil && n != len(line) {
		err = io.ErrShortWrite
	}
	return err
}

func gateListen(family, port int) (*os.File, error) {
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

// retire runs `onid retire` with a lifeline, as the shell does when Oni or
// the Gate is switched off.
func (s *shell) retire() (string, error) {
	cmd := exec.Command(filepath.Join(s.h.bin, "onid"), "retire")
	reader, writer, err := os.Pipe()
	if err != nil {
		return "", err
	}
	defer writer.Close()
	cmd.ExtraFiles = []*os.File{reader}
	cmd.Env = append(s.h.daemonEnv(), "ONID_LIFELINE_FD=3")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Start(); err != nil {
		reader.Close()
		return "", err
	}
	reader.Close()
	s.h.track(cmd.Process.Pid)
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err = <-done:
	case <-time.After(20 * time.Second):
		_ = cmd.Process.Kill()
		err = <-done
	}
	s.h.capture("onid retire", out.String())
	return out.String(), err
}

// shutdown ends what the shell started: the lifeline, the broker and the
// Gate's listeners; an onid that outlives its lifeline is killed by pid.
func (s *shell) shutdown() {
	s.closeLifeline()
	if s.broker != nil {
		s.broker.Close()
	}
	s.mu.Lock()
	for _, f := range s.gate {
		f.Close()
	}
	s.gate = nil
	s.mu.Unlock()
	if _, ok := s.waitExit(15 * time.Second); !ok {
		if cmd, _ := s.running(); cmd != nil {
			s.t.Errorf("onid %d did not end within 15 s of its lifeline closing; killing it", cmd.Process.Pid)
			_ = cmd.Process.Kill()
		}
	}
}

func peerCred(uc *net.UnixConn) (*unix.Ucred, error) {
	raw, err := uc.SyscallConn()
	if err != nil {
		return nil, err
	}
	var cred *unix.Ucred
	var credErr error
	if err := raw.Control(func(fd uintptr) {
		cred, credErr = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
	}); err != nil {
		return nil, err
	}
	return cred, credErr
}

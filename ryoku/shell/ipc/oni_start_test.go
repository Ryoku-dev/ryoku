package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// TestOniStartHelper is the program the tests start in place of onid and of a
// quickshell bar. ONI_HELPER_MODE picks the part; the parent reads what it saw
// from ONI_HELPER_RECORD.
func TestOniStartHelper(t *testing.T) {
	if os.Getenv("ONI_START_HELPER") != "1" {
		return
	}
	if os.Getenv("ONI_HELPER_MODE") == "qs" {
		oniHelperAnswer()
		return
	}
	if os.Getenv("ONID_LIFELINE_FD") != "3" || os.Getenv("ONID_LINK_FD") != "4" {
		os.Exit(2)
	}
	life := os.NewFile(3, "lifeline")
	done := make(chan struct{})
	go func() { _, _ = io.Copy(io.Discard, life); close(done) }()
	linkFile := os.NewFile(4, "link")
	linkConn, err := net.FileConn(linkFile)
	_ = linkFile.Close()
	if err != nil {
		os.Exit(2)
	}
	link := linkConn.(*net.UnixConn)
	defer link.Close()
	fmt.Fprintf(link, "{\"t\":\"hello\",\"v\":1,\"pid\":%d}\n", os.Getpid())
	lines := make(chan oniHelperLine, 16)
	go oniHelperReadLink(link, lines)
	greeting := ""
	select {
	case first, ok := <-lines:
		if ok {
			greeting = first.text
		}
	case <-time.After(3 * time.Second):
	}
	go oniHelperServeLink(lines, os.Getenv("ONI_HELPER_LINK"))
	fds, gateSet := os.LookupEnv("ONID_GATE_FDS")
	record := oniHelperRecord{Hello: greeting, GateSet: gateSet, GateFDs: fds}
	if fds != "" {
		for _, name := range strings.Split(fds, ",") {
			fd, err := strconv.Atoi(name)
			if err != nil {
				os.Exit(2)
			}
			record.Listeners = append(record.Listeners, oniHelperListener(fd))
		}
		if os.Getenv("ONI_HELPER_ACCEPT") == "1" {
			if client, _, err := unix.Accept(5); err == nil {
				_, _ = unix.Write(client, []byte("gate\n"))
				_ = unix.Close(client)
			}
		}
	}
	if path := os.Getenv("ONI_HELPER_RECORD"); path != "" {
		body, _ := json.Marshal(record)
		_ = os.WriteFile(path+".tmp", body, 0600)
		_ = os.Rename(path+".tmp", path)
	}
	path := filepath.Join(oniRuntimeDir(), "onid.sock")
	var ln net.Listener
	for ln == nil {
		var err error
		ln, err = net.Listen("unix", path)
		if err != nil {
			select {
			case <-done:
				return
			case <-time.After(5 * time.Millisecond):
			}
		}
	}
	defer ln.Close()
	<-done
}

type oniHelperRecord struct {
	Hello     string   `json:"hello"`
	GateSet   bool     `json:"gateSet"`
	GateFDs   string   `json:"gateFds"`
	Listeners []string `json:"listeners"`
}

type oniHelperLine struct {
	text string
	fds  []int
}

// oniHelperReadLink reads the link as onid must, with recvmsg, so descriptors
// the shell attaches arrive with the line they belong to.
func oniHelperReadLink(link *net.UnixConn, lines chan<- oniHelperLine) {
	defer close(lines)
	buf, oob := make([]byte, oniLinkLineMax+1), make([]byte, syscall.CmsgSpace(8*4))
	var pending []byte
	var fds []int
	for {
		n, oobn, _, _, err := link.ReadMsgUnix(buf, oob)
		if oobn > 0 {
			messages, _ := syscall.ParseSocketControlMessage(oob[:oobn])
			for i := range messages {
				rights, _ := syscall.ParseUnixRights(&messages[i])
				fds = append(fds, rights...)
			}
		}
		pending = append(pending, buf[:n]...)
		for {
			i := strings.IndexByte(string(pending), '\n')
			if i < 0 {
				break
			}
			lines <- oniHelperLine{text: string(pending[:i]), fds: fds}
			pending, fds = pending[i+1:], nil
		}
		if err != nil {
			return
		}
	}
}

// oniHelperServeLink logs each gate line to path and serves every listener a
// gate line hands over, answering "gate" to each client, until the next gate
// line replaces them.
func oniHelperServeLink(lines <-chan oniHelperLine, path string) {
	var stop chan struct{}
	for line := range lines {
		var gate struct {
			T         string `json:"t"`
			On        bool   `json:"on"`
			Port      int    `json:"port"`
			Listeners int    `json:"listeners"`
		}
		if json.Unmarshal([]byte(line.text), &gate) != nil || gate.T != "gate" {
			for _, fd := range line.fds {
				_ = unix.Close(fd)
			}
			continue
		}
		if stop != nil {
			close(stop)
			stop = nil
		}
		entry := "gate off"
		if gate.On {
			described := make([]string, len(line.fds))
			for i, fd := range line.fds {
				described[i] = oniHelperListener(fd)
			}
			entry = fmt.Sprintf("gate on %d %d %s", gate.Port, gate.Listeners, strings.Join(described, "|"))
			stop = make(chan struct{})
			for _, fd := range line.fds {
				go oniHelperServeGate(fd, stop)
			}
		}
		if path != "" {
			if file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600); err == nil {
				_, _ = file.WriteString(entry + "\n")
				_ = file.Close()
			}
		}
	}
}

func oniHelperServeGate(fd int, stop <-chan struct{}) {
	defer unix.Close(fd)
	for {
		select {
		case <-stop:
			return
		default:
		}
		ready := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
		if n, err := unix.Poll(ready, 20); err != nil || n == 0 {
			continue
		}
		client, _, err := unix.Accept(fd)
		if err != nil {
			return
		}
		_, _ = unix.Write(client, []byte("gate\n"))
		_ = unix.Close(client)
	}
}

// oniHelperListener describes an inherited descriptor as address and whether
// it is a listening socket, as "127.0.0.1:4102 listening".
func oniHelperListener(fd int) string {
	sa, err := unix.Getsockname(fd)
	if err != nil {
		return "invalid"
	}
	listening, _ := unix.GetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_ACCEPTCONN)
	state := "idle"
	if listening == 1 {
		state = "listening"
	}
	switch addr := sa.(type) {
	case *unix.SockaddrInet4:
		return fmt.Sprintf("%s %s", net.JoinHostPort(net.IP(addr.Addr[:]).String(), strconv.Itoa(addr.Port)), state)
	case *unix.SockaddrInet6:
		return fmt.Sprintf("%s %s", net.JoinHostPort(net.IP(addr.Addr[:]).String(), strconv.Itoa(addr.Port)), state)
	}
	return "other"
}

// oniHelperAnswer is a quickshell bar answering an approval over the bus. It
// waits for a line on stdin so the parent can register it first.
func oniHelperAnswer() {
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
	conn, err := net.Dial("unix", os.Getenv("ONI_HELPER_BUS"))
	if err != nil {
		os.Exit(3)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	fmt.Fprintf(conn, "bus {\"v\":1,\"client\":\"shell\",\"pid\":1}\n{\"op\":\"call\",\"id\":7,\"method\":\"oni.approval.answer\",\"args\":%s}\n", os.Getenv("ONI_HELPER_CALL"))
	reader := bufio.NewReader(conn)
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			os.Exit(4)
		}
		if strings.Contains(line, `"op":"reply"`) {
			_ = os.WriteFile(os.Getenv("ONI_HELPER_RECORD"), []byte(line), 0600)
			return
		}
	}
}

func oniStartRequest(path, request string) (string, error) {
	conn, err := net.DialTimeout("unix", path, time.Second)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := fmt.Fprint(conn, request); err != nil {
		return "", err
	}
	return bufio.NewReader(conn).ReadString('\n')
}

func oniWait(t *testing.T, predicate func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !predicate() {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for Oni state")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// oniHelperCommand starts the test binary as a fake onid that writes what it
// inherited to record.
func oniHelperCommand(t *testing.T, starts *atomic.Int32, record string, extra ...string) func() *exec.Cmd {
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return func() *exec.Cmd {
		starts.Add(1)
		cmd := exec.Command(binary, "-test.run=^TestOniStartHelper$")
		cmd.Env = append(os.Environ(), append([]string{"ONI_START_HELPER=1", "ONI_HELPER_RECORD=" + record}, extra...)...)
		return cmd
	}
}

func oniReadRecord(t *testing.T, path string) oniHelperRecord {
	t.Helper()
	var record oniHelperRecord
	oniWait(t, func() bool {
		body, err := os.ReadFile(path)
		return err == nil && json.Unmarshal(body, &record) == nil
	})
	return record
}

func oniStopChild(t *testing.T, s *oniService, d *daemon) {
	t.Helper()
	s.setEnabled(false, d)
	oniWait(t, func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.child == nil
	})
}

func TestOniDaemonEnsure(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", base)
	var starts atomic.Int32
	s := &oniService{startCommand: oniHelperCommand(t, &starts, filepath.Join(base, "record"))}
	d := &daemon{oni: s}
	s.activateBroker()
	defer s.stopBroker()
	path := filepath.Join(base, "onid", "start.sock")
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("broker exists while disabled: %v", err)
	}
	s.setEnabled(true, d)
	info, err := os.Lstat(path)
	if err != nil || info.Mode()&os.ModeSocket == 0 || info.Mode().Perm() != 0600 {
		t.Fatalf("unsafe start socket: %v, %v", info, err)
	}
	dir, err := os.Lstat(filepath.Dir(path))
	if err != nil || !dir.IsDir() || dir.Mode().Perm() != 0700 {
		t.Fatalf("unsafe runtime directory: %v, %v", dir, err)
	}
	if reply, err := oniStartRequest(path, "start extra\n"); err != nil || reply != "error\n" || starts.Load() != 0 {
		t.Fatalf("invalid request: %q, %v", reply, err)
	}
	lock, err := os.OpenFile(filepath.Join(filepath.Dir(path), "onid.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	if reply, err := oniStartRequest(path, "start\n"); err != nil || reply != "wait\n" || starts.Load() != 0 {
		t.Fatalf("locked daemon: %q, %v, starts %d", reply, err, starts.Load())
	}
	_ = syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	_ = lock.Close()
	last := ""
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		last, _ = oniStartRequest(path, "start\n")
		if last == "ok\n" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if last != "ok\n" {
		t.Fatalf("daemon not ready: reply=%q starts=%d", last, starts.Load())
	}
	daemonPath := filepath.Join(filepath.Dir(path), "onid.sock")
	if err := os.Remove(daemonPath); err != nil {
		t.Fatal(err)
	}
	foreign, err := net.Listen("unix", daemonPath)
	if err != nil {
		t.Fatal(err)
	}
	if reply, err := oniStartRequest(path, "start\n"); err != nil || reply != "wait\n" {
		t.Fatalf("foreign daemon accepted: %q, %v", reply, err)
	}
	const callers = 32
	var wg sync.WaitGroup
	errs := make(chan error, callers)
	for range callers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			reply, err := oniStartRequest(path, "start\n")
			if err == nil && reply != "wait\n" {
				err = fmt.Errorf("unexpected response %q", reply)
			}
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Error(err)
		}
	}
	if starts.Load() != 1 {
		t.Fatalf("started %d children, want 1", starts.Load())
	}
	_ = foreign.Close()
	s.mu.Lock()
	child := s.child
	s.mu.Unlock()
	s.setEnabled(false, d)
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("broker remains while disabled: %v", err)
	}
	oniWait(t, func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.child == nil
	})
	if child.ProcessState == nil {
		t.Fatal("child exited without being reaped")
	}
	s.setEnabled(true, d)
	oniWait(t, func() bool {
		reply, err := oniStartRequest(path, "start\n")
		return err == nil && reply == "ok\n"
	})
	if starts.Load() != 2 {
		t.Fatalf("restart count: %d", starts.Load())
	}
}

// oniFreePort finds a loopback port nothing listens on right now.
func oniFreePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

func oniPortHeld(port int) bool {
	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return true
	}
	_ = ln.Close()
	return false
}

func TestOniStartPassesLinkAndGateListeners(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", base)
	record := filepath.Join(base, "record")
	var starts atomic.Int32
	linkLog := filepath.Join(base, "link")
	s := &oniService{startCommand: oniHelperCommand(t, &starts, record, "ONI_HELPER_LINK="+linkLog)}
	d := &daemon{oni: s}
	d.startOni()
	s.activateBroker()
	defer s.stopBroker()
	port := oniFreePort(t)
	s.setEnabled(true, d)
	s.configureGate(true, true, port, true)
	if reply, err := oniStartRequest(s.startPath, "start\n"); err != nil {
		t.Fatalf("start: %q, %v", reply, err)
	}
	got := oniReadRecord(t, record)
	if got.Hello != `{"t":"hello","v":1}` {
		t.Fatalf("onid did not hear the shell on fd 4: %q", got.Hello)
	}
	want := []string{net.JoinHostPort("127.0.0.1", strconv.Itoa(port)) + " listening"}
	if got.GateFDs == "5,6" {
		want = append(want, net.JoinHostPort("::1", strconv.Itoa(port))+" listening")
	} else if got.GateFDs != "5" {
		t.Fatalf("ONID_GATE_FDS = %q", got.GateFDs)
	}
	if strings.Join(got.Listeners, "|") != strings.Join(want, "|") {
		t.Fatalf("gate descriptors %v, want %v", got.Listeners, want)
	}
	oniWait(t, func() bool {
		var status struct {
			Running bool `json:"running"`
		}
		return json.Unmarshal(oniTopicLast(d.topic("oni_status")), &status) == nil && status.Running
	})
	s.configureGate(true, false, port, true)
	if got := oniLinkLog(t, linkLog, 1); got[0] != "gate off" {
		t.Fatalf("onid that inherited the listeners was also sent %q", got[0])
	}
	oniStopChild(t, s, d)

	_ = os.Remove(record)
	s.setEnabled(true, d)
	s.configureGate(true, false, port, true)
	oniWait(t, func() bool {
		reply, err := oniStartRequest(s.startPath, "start\n")
		return err == nil && reply == "ok\n"
	})
	if got := oniReadRecord(t, record); got.GateSet || len(got.Listeners) != 0 {
		t.Fatalf("gate off still passed listeners: %+v", got)
	}
	oniStopChild(t, s, d)
}

func TestOniGateKnockStartsDaemon(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", base)
	var starts atomic.Int32
	s := &oniService{startCommand: oniHelperCommand(t, &starts, filepath.Join(base, "record"), "ONI_HELPER_ACCEPT=1")}
	d := &daemon{oni: s}
	s.activateBroker()
	defer s.stopBroker()
	port := oniFreePort(t)
	s.setEnabled(true, d)
	s.configureGate(true, true, port, true)
	if starts.Load() != 0 {
		t.Fatal("onid started before anyone knocked")
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil || line != "gate\n" {
		t.Fatalf("the knock was not served by onid: %q, %v", line, err)
	}
	if starts.Load() != 1 {
		t.Fatalf("started %d children, want 1", starts.Load())
	}
	oniStopChild(t, s, d)
}

// oniLinkLog waits until the fake onid has logged n gate lines and returns them.
func oniLinkLog(t *testing.T, path string, n int) []string {
	t.Helper()
	var lines []string
	oniWait(t, func() bool {
		body, _ := os.ReadFile(path)
		lines = strings.Split(strings.TrimSuffix(string(body), "\n"), "\n")
		return len(body) > 0 && len(lines) >= n
	})
	if len(lines) != n {
		t.Fatalf("onid got %d gate lines, want %d: %q", len(lines), n, lines)
	}
	return lines
}

// oniGateAnswers reports whether a client on port is served by the fake onid.
func oniGateAnswers(port int) bool {
	conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), time.Second)
	if err != nil {
		return false
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	line, err := bufio.NewReader(conn).ReadString('\n')
	return err == nil && line == "gate\n"
}

func TestOniGateHandedToRunningDaemon(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", base)
	linkLog := filepath.Join(base, "link")
	var starts atomic.Int32
	s := &oniService{
		startCommand:  oniHelperCommand(t, &starts, filepath.Join(base, "record"), "ONI_HELPER_LINK="+linkLog),
		retireCommand: func() *exec.Cmd { return exec.Command("/bin/true") },
	}
	d := &daemon{oni: s}
	d.startOni()
	s.activateBroker()
	defer s.stopBroker()
	s.setEnabled(true, d)
	first, second, busyPort, last := oniFreePort(t), oniFreePort(t), oniFreePort(t), oniFreePort(t)
	s.configureGate(true, false, first, true)
	if reply, err := oniStartRequest(s.startPath, "start\n"); err != nil || reply == "error\n" {
		t.Fatalf("start: %q, %v", reply, err)
	}
	oniReadRecord(t, filepath.Join(base, "record"))

	described := func(port int, line string) {
		t.Helper()
		fields := strings.SplitN(line, " ", 5)
		if len(fields) != 5 || fields[0] != "gate" || fields[1] != "on" || fields[2] != strconv.Itoa(port) {
			t.Fatalf("gate line %q, want on with port %d", line, port)
		}
		want := []string{net.JoinHostPort("127.0.0.1", strconv.Itoa(port)) + " listening"}
		if fields[3] == "2" {
			want = append(want, net.JoinHostPort("::1", strconv.Itoa(port))+" listening")
		} else if fields[3] != "1" {
			t.Fatalf("listener count %q", fields[3])
		}
		if fields[4] != strings.Join(want, "|") {
			t.Fatalf("descriptors that came with the line: %s, want %v", fields[4], want)
		}
	}

	s.configureGate(true, true, first, true)
	described(first, oniLinkLog(t, linkLog, 1)[0])
	if !oniGateAnswers(first) {
		t.Fatal("the running onid did not serve the port it was handed")
	}

	s.configureGate(true, true, second, true)
	described(second, oniLinkLog(t, linkLog, 2)[1])
	if !oniGateAnswers(second) {
		t.Fatal("the running onid did not serve the new port")
	}
	oniWait(t, func() bool { return !oniPortHeld(first) })

	s.configureGate(true, false, second, true)
	if got := oniLinkLog(t, linkLog, 3)[2]; got != "gate off" {
		t.Fatalf("switch off sent %q", got)
	}
	oniWait(t, func() bool { return !oniPortHeld(second) })

	busy, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(busyPort)))
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	s.configureGate(true, true, busyPort, true)
	var status struct {
		GateBindError string `json:"gateBindError"`
	}
	if json.Unmarshal(oniTopicLast(d.topic("oni_status")), &status) != nil || !strings.Contains(status.GateBindError, strconv.Itoa(busyPort)) {
		t.Fatalf("bind failure not reported: %s", oniTopicLast(d.topic("oni_status")))
	}
	s.configureGate(true, false, busyPort, true)
	s.configureGate(true, true, last, true)
	described(last, oniLinkLog(t, linkLog, 4)[3])
	if !oniGateAnswers(last) {
		t.Fatal("the running onid did not serve the port after a failed bind")
	}
	oniStopChild(t, s, d)
}

func TestOniGatePortFollowsSwitches(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", base)
	record := filepath.Join(base, "record")
	var starts atomic.Int32
	s := &oniService{startCommand: oniHelperCommand(t, &starts, record)}
	d := &daemon{oni: s}
	d.startOni()
	s.activateBroker()
	defer s.stopBroker()
	s.setEnabled(true, d)
	first, second := oniFreePort(t), oniFreePort(t)
	s.configureGate(true, true, first, true)
	if !oniPortHeld(first) {
		t.Fatal("gate port is not held while the Gate is on")
	}
	s.configureGate(true, true, second, true)
	if oniPortHeld(first) || !oniPortHeld(second) {
		t.Fatal("gate did not move to the new port")
	}
	s.configureGate(true, false, second, true)
	if oniPortHeld(second) {
		t.Fatal("gate port is still held after the Gate was switched off")
	}
	s.configureGate(true, true, second, true)
	s.configureGate(false, true, second, true)
	if oniPortHeld(second) {
		t.Fatal("gate port is still held after Oni was switched off")
	}

	bindError := func() string {
		var status struct {
			GateBindError string `json:"gateBindError"`
		}
		_ = json.Unmarshal(oniTopicLast(d.topic("oni_status")), &status)
		return status.GateBindError
	}
	s.configureGate(true, true, 80, false)
	if bindError() == "" {
		t.Fatal("an out of range port was not reported")
	}
	busy, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(second)))
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	s.configureGate(true, true, second, true)
	if !strings.Contains(bindError(), strconv.Itoa(second)) {
		t.Fatalf("bind failure not reported: %q", bindError())
	}
	if _, err := oniStartRequest(s.startPath, "start\n"); err != nil {
		t.Fatal(err)
	}
	if got := oniReadRecord(t, record); got.GateSet {
		t.Fatalf("onid got gate descriptors although the bind failed: %+v", got)
	}
	oniStopChild(t, s, d)
}

func TestOniRetireRunsOnlyWhenSwitchedOff(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "retire.log")
	script := filepath.Join(dir, "onid")
	body := "#!/bin/sh\nfd=closed\n[ -e /proc/$$/fd/3 ] && fd=open\nprintf '%s %s %s\\n' \"$*\" \"$ONID_LIFELINE_FD\" \"$fd\" >> '" + log + "'\n"
	if err := os.WriteFile(script, []byte(body), 0700); err != nil {
		t.Fatal(err)
	}
	var runs atomic.Int32
	s := &oniService{retireCommand: func() *exec.Cmd {
		runs.Add(1)
		return exec.Command(script, "retire")
	}}
	port := oniFreePort(t)
	for _, step := range []struct {
		oni, gate bool
		runs      int32
	}{
		{true, true, 0},
		{true, true, 0},
		{true, false, 1},
		{true, false, 1},
		{false, false, 2},
		{true, true, 2},
		{false, false, 3},
		{false, false, 3},
	} {
		s.configureGate(step.oni, step.gate, port, true)
		if runs.Load() != step.runs {
			t.Fatalf("after oni=%t gate=%t: %d retirements, want %d", step.oni, step.gate, runs.Load(), step.runs)
		}
	}
	var log3 string
	oniWait(t, func() bool {
		body, _ := os.ReadFile(log)
		log3 = string(body)
		return strings.Count(log3, "\n") == 3
	})
	for _, line := range strings.Split(strings.TrimSpace(log3), "\n") {
		if line != "retire 3 open" {
			t.Fatalf("retire ran as %q, want argument retire with the lifeline on fd 3", line)
		}
	}
}

func TestOniBrokerRejectsUnsafePaths(t *testing.T) {
	for _, tc := range []struct {
		name    string
		prepare func(t *testing.T, base, dir string)
	}{
		{"symlink directory", func(t *testing.T, base, dir string) {
			if err := os.Symlink(base, dir); err != nil {
				t.Fatal(err)
			}
		}},
		{"permissive directory", func(t *testing.T, _, dir string) {
			if err := os.Mkdir(dir, 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(dir, 0755); err != nil {
				t.Fatal(err)
			}
		}},
		{"symlink socket", func(t *testing.T, base, dir string) {
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Join(base, "victim"), filepath.Join(dir, "start.sock")); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := t.TempDir()
			t.Setenv("XDG_RUNTIME_DIR", base)
			tc.prepare(t, base, filepath.Join(base, "onid"))
			s := &oniService{}
			if err := s.startBroker(); err == nil {
				s.stopBroker()
				t.Fatal("accepted unsafe path")
			}
		})
	}
}

func TestOniBrokerBoundsConnections(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	s := &oniService{}
	if err := s.startBroker(); err != nil {
		t.Fatal(err)
	}
	defer s.stopBroker()
	var connections []net.Conn
	defer func() {
		for _, conn := range connections {
			_ = conn.Close()
		}
	}()
	for range cap(s.startSlots) {
		conn, err := net.DialTimeout("unix", s.startPath, time.Second)
		if err != nil {
			t.Fatal(err)
		}
		connections = append(connections, conn)
	}
	oniWait(t, func() bool { return len(s.startSlots) == cap(s.startSlots) })
	extra, err := net.DialTimeout("unix", s.startPath, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer extra.Close()
	_ = extra.SetReadDeadline(time.Now().Add(time.Second))
	var b [1]byte
	if _, err := extra.Read(b[:]); err == nil {
		t.Fatal("excess connection was not closed")
	} else if nerr, ok := err.(net.Error); ok && nerr.Timeout() {
		t.Fatal("excess connection was left open")
	}
	_ = connections[0].Close()
	oniWait(t, func() bool { return len(s.startSlots) < cap(s.startSlots) })
	if reply, err := oniStartRequest(s.startPath, "start\n"); err != nil || reply != "disabled\n" {
		t.Fatalf("request after slot release: %q, %v", reply, err)
	}
}

func TestOniBrokerBoundsFastExitRestarts(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	var starts atomic.Int32
	s := &oniService{startCommand: func() *exec.Cmd {
		starts.Add(1)
		return exec.Command("/usr/bin/false")
	}}
	d := &daemon{oni: s}
	s.activateBroker()
	defer s.stopBroker()
	s.setEnabled(true, d)
	if _, err := oniStartRequest(s.startPath, "start\n"); err != nil {
		t.Fatal(err)
	}
	oniWait(t, func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.child == nil
	})
	for range 32 {
		if got, err := oniStartRequest(s.startPath, "start\n"); err != nil || got != "wait\n" {
			t.Fatalf("fast exit retry: %q, %v", got, err)
		}
	}
	if starts.Load() != 1 {
		t.Fatalf("spawned %d children after a fast failure", starts.Load())
	}
}

func TestOniDaemonEnsureStartFailure(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	s := &oniService{enabled: true, startCommand: func() *exec.Cmd {
		return exec.Command("/nonexistent/oni-test-command")
	}}
	if err := s.startBroker(); err != nil {
		t.Fatal(err)
	}
	defer s.stopBroker()
	if reply, err := oniStartRequest(s.startPath, "start\n"); err != nil || reply != "error\n" {
		t.Fatalf("failed launch: %q, %v", reply, err)
	}
}

func TestOniBrokerRealDaemon(t *testing.T) {
	binary := os.Getenv("ONI_INTEGRATION_BIN")
	if binary == "" {
		t.Skip("set ONI_INTEGRATION_BIN to a built onid executable with ryoni beside it")
	}
	binary, err := filepath.Abs(binary)
	if err != nil {
		t.Fatal(err)
	}
	cli := filepath.Join(filepath.Dir(binary), "ryoni")
	root := t.TempDir()
	config := filepath.Join(root, "config")
	if err := os.MkdirAll(filepath.Join(config, "ryoku"), 0700); err != nil {
		t.Fatal(err)
	}
	settings := filepath.Join(config, "ryoku", "shell.json")
	if err := os.WriteFile(settings, []byte(`{"oni":{"on":true}}`), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", root)
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("XDG_RUNTIME_DIR", root)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(root, "cache"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(root, "data"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))
	t.Setenv("PATH", root)
	s := &oniService{startCommand: func() *exec.Cmd {
		return exec.Command(binary)
	}}
	d := &daemon{oni: s}
	s.activateBroker()
	defer s.stopBroker()
	s.setEnabled(true, d)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, cli, "context")
	cmd.Stdin = strings.NewReader(`{"text":"How is this system configured?"}`)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("context: %v: %s", err, output)
	}
	var result struct {
		Machine struct {
			Architecture string `json:"architecture"`
		} `json:"machine"`
	}
	if err := json.Unmarshal(output, &result); err != nil || result.Machine.Architecture == "" {
		t.Fatalf("invalid context: %s (%v)", output, err)
	}
	s.mu.Lock()
	child := s.child
	s.mu.Unlock()
	if child == nil {
		t.Fatal("context did not start an owned daemon")
	}
	port := oniFreePort(t)
	if err := os.WriteFile(settings, []byte(fmt.Sprintf(`{"oni":{"on":true,"gate":{"on":true,"port":%d}}}`, port)), 0600); err != nil {
		t.Fatal(err)
	}
	s.configureGate(true, true, port, true)
	client := &http.Client{Timeout: 3 * time.Second}
	status := 0
	for deadline := time.Now().Add(10 * time.Second); status != http.StatusUnauthorized && time.Now().Before(deadline); {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+net.JoinHostPort("127.0.0.1", strconv.Itoa(port))+"/v1/models", nil)
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", "Bearer oni-"+strings.Repeat("A", 32))
		if response, err := client.Do(request); err == nil {
			status = response.StatusCode
			_ = response.Body.Close()
		}
		if status != http.StatusUnauthorized {
			time.Sleep(50 * time.Millisecond)
		}
	}
	if status != http.StatusUnauthorized {
		t.Fatalf("the running onid did not answer on the Gate it was handed: last status %d", status)
	}
	s.mu.Lock()
	same := s.child == child
	s.mu.Unlock()
	if !same {
		t.Fatal("onid was restarted instead of taking the Gate while running")
	}
	// The file remains enabled: shutdown here proves the pipe, not the settings watcher.
	s.setEnabled(false, d)
	oniWait(t, func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.child == nil
	})
	if child.ProcessState == nil {
		t.Fatal("daemon was not reaped")
	}
	if _, err := os.Lstat(s.startPath); !os.IsNotExist(err) {
		t.Fatalf("broker remains after master-off: %v", err)
	}
	if err := os.WriteFile(settings, []byte(`{"oni":{"on":false}}`), 0600); err != nil {
		t.Fatal(err)
	}
	cmd = exec.CommandContext(ctx, cli, "context")
	cmd.Stdin = strings.NewReader(`{"text":"How is this system configured?"}`)
	if output, err := cmd.CombinedOutput(); err == nil {
		t.Fatalf("context accepted while disabled: %s", output)
	}
}

// oniFastRestarts shrinks restart pacing for one test.
func oniFastRestarts(t *testing.T, quick, steady, first, longest time.Duration) {
	q, s, f, l := oniQuickExit, oniSteadyRun, oniRestartFirst, oniRestartLongest
	oniQuickExit, oniSteadyRun, oniRestartFirst, oniRestartLongest = quick, steady, first, longest
	t.Cleanup(func() { oniQuickExit, oniSteadyRun, oniRestartFirst, oniRestartLongest = q, s, f, l })
}

func TestOniRestartsBackOffAfterQuickExits(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	oniFastRestarts(t, 150*time.Millisecond, 250*time.Millisecond, 40*time.Millisecond, 160*time.Millisecond)
	var starts atomic.Int32
	var mu sync.Mutex
	var startedAt []time.Time
	program := []string{"/usr/bin/false"}
	s := &oniService{startCommand: func() *exec.Cmd {
		mu.Lock()
		defer mu.Unlock()
		starts.Add(1)
		startedAt = append(startedAt, time.Now())
		return exec.Command(program[0], program[1:]...)
	}}
	d := &daemon{oni: s}
	s.activateBroker()
	defer s.stopBroker()
	s.setEnabled(true, d)
	knockUntil := func(n int32) {
		t.Helper()
		oniWait(t, func() bool {
			_, _ = oniStartRequest(s.startPath, "start\n")
			return starts.Load() >= n
		})
		oniWait(t, func() bool {
			s.mu.Lock()
			defer s.mu.Unlock()
			return s.child == nil
		})
	}
	wait := func() time.Duration {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.restartWait
	}
	steps := []time.Duration{40 * time.Millisecond, 80 * time.Millisecond, 160 * time.Millisecond, 160 * time.Millisecond}
	for i, want := range steps {
		knockUntil(int32(i + 1))
		if got := wait(); got != want {
			t.Fatalf("after quick exit %d the next start waits %v, want %v", i+1, got, want)
		}
	}
	before := starts.Load()
	for range 20 {
		if reply, err := oniStartRequest(s.startPath, "start\n"); err != nil || reply != "wait\n" {
			t.Fatalf("knock during the wait: %q, %v", reply, err)
		}
	}
	if starts.Load() != before {
		t.Fatal("knocks during the wait started onid")
	}
	mu.Lock()
	for i := 1; i < len(startedAt); i++ {
		if gap := startedAt[i].Sub(startedAt[i-1]); gap < steps[i-1] {
			t.Fatalf("start %d came %v after the previous one, sooner than the %v wait", i+1, gap, steps[i-1])
		}
	}
	mu.Unlock()

	s.noteSettings(json.RawMessage(`{"on":true}`))
	s.noteSettings(json.RawMessage(`{"on":true,"model":"local/qwen"}`))
	if got := wait(); got != 0 {
		t.Fatalf("a settings change kept the wait at %v", got)
	}
	before = starts.Load()
	if _, err := oniStartRequest(s.startPath, "start\n"); err != nil || starts.Load() != before+1 {
		t.Fatalf("no immediate start after a settings change: %v, starts %d", err, starts.Load())
	}
	knockUntil(before + 1)

	mu.Lock()
	program = []string{"/bin/sleep", "0.4"}
	mu.Unlock()
	knockUntil(before + 2)
	if got := wait(); got != 0 {
		t.Fatalf("a run past the steady mark kept the wait at %v", got)
	}
	mu.Lock()
	program = []string{"/usr/bin/false"}
	mu.Unlock()
	before = starts.Load()
	if _, err := oniStartRequest(s.startPath, "start\n"); err != nil || starts.Load() != before+1 {
		t.Fatalf("no immediate start after a steady run: %v, starts %d", err, starts.Load())
	}
	knockUntil(before + 1)
	if got := wait(); got != 40*time.Millisecond {
		t.Fatalf("the wait after a steady run restarted at %v, want 40ms", got)
	}
}

func TestOnidStartsOnlyFromItsFixedFile(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", base)
	bin := filepath.Join(base, "bin")
	if err := os.Mkdir(bin, 0700); err != nil {
		t.Fatal(err)
	}
	ran := filepath.Join(base, "ran")
	if err := os.WriteFile(filepath.Join(bin, "onid"), []byte("#!/bin/sh\nprintf 'path %s\\n' \"$*\" >> '"+ran+"'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	fixed := filepath.Join(base, "lib", "onid")
	previous := onidPath
	onidPath = fixed
	t.Cleanup(func() { onidPath = previous })
	var logged strings.Builder
	var logMu sync.Mutex
	writer := log.Writer()
	log.SetOutput(oniLockedWriter{&logMu, &logged})
	t.Cleanup(func() { log.SetOutput(writer) })

	s := &oniService{}
	d := &daemon{oni: s}
	d.startOni()
	s.activateBroker()
	defer s.stopBroker()
	s.setEnabled(true, d)
	s.configureGate(true, false, oniGateDefaultPort, true)
	startError := func() string {
		var status struct {
			StartError string `json:"startError"`
		}
		_ = json.Unmarshal(oniTopicLast(d.topic("oni_status")), &status)
		return status.StartError
	}
	for range 2 {
		s.mu.Lock()
		s.retryAfter = time.Time{}
		s.mu.Unlock()
		if reply, err := oniStartRequest(s.startPath, "start\n"); err != nil || reply != "error\n" {
			t.Fatalf("start without onid: %q, %v", reply, err)
		}
	}
	if !strings.Contains(startError(), fixed) {
		t.Fatalf("oni_status does not name the missing onid: %q", startError())
	}
	s.configureGate(false, false, oniGateDefaultPort, true)
	logMu.Lock()
	count := strings.Count(logged.String(), fixed)
	logMu.Unlock()
	if count != 1 {
		t.Fatalf("the missing onid was logged %d times, want once", count)
	}

	if err := os.MkdirAll(filepath.Dir(fixed), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fixed, []byte("#!/bin/sh\nprintf 'fixed %s\\n' \"$*\" >> '"+ran+"'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	s.configureGate(true, false, oniGateDefaultPort, true)
	s.mu.Lock()
	s.retryAfter = time.Time{}
	s.mu.Unlock()
	if _, err := oniStartRequest(s.startPath, "start\n"); err != nil {
		t.Fatal(err)
	}
	oniWait(t, func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.child == nil
	})
	s.configureGate(false, false, oniGateDefaultPort, true)
	oniWait(t, func() bool {
		body, _ := os.ReadFile(ran)
		return string(body) == "fixed \nfixed retire\n"
	})
	if startError() != "" {
		t.Fatalf("a successful start left the error %q", startError())
	}

	onidPath = ""
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := onidExecutable(); err == nil || !strings.Contains(err.Error(), filepath.Join(filepath.Dir(self), "onid")) {
		t.Fatalf("default onid is not the one beside the daemon: %v", err)
	}
}

type oniLockedWriter struct {
	mu  *sync.Mutex
	out *strings.Builder
}

func (w oniLockedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.out.Write(p)
}

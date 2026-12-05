package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func TestOniStartHelper(t *testing.T) {
	if os.Getenv("ONI_START_HELPER") != "1" {
		return
	}
	life := os.NewFile(3, "lifeline")
	if life == nil || os.Getenv("RYOKU_ONI_LIFELINE_FD") != "3" {
		os.Exit(2)
	}
	done := make(chan struct{})
	go func() { _, _ = io.Copy(io.Discard, life); close(done) }()
	path := filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), fmt.Sprintf("ryoku-oni-%d", os.Getuid()), "daemon.sock")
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

func TestOniDaemonEnsure(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", base)
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var starts atomic.Int32
	s := &oniService{startCommand: func() *exec.Cmd {
		starts.Add(1)
		cmd := exec.Command(binary, "-test.run=^TestOniStartHelper$")
		cmd.Env = append(os.Environ(), "ONI_START_HELPER=1")
		return cmd
	}}
	d := &daemon{oni: s}
	s.activateBroker()
	defer s.stopBroker()
	path := filepath.Join(base, fmt.Sprintf("ryoku-oni-%d", os.Getuid()), "start.sock")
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
	lock, err := os.OpenFile(filepath.Join(filepath.Dir(path), "daemon.lock"), os.O_CREATE|os.O_RDWR, 0600)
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
		s.mu.Lock()
		child := s.child
		s.mu.Unlock()
		info, statErr := os.Lstat(filepath.Join(filepath.Dir(path), "daemon.sock"))
		t.Fatalf("daemon not ready: reply=%q starts=%d child=%v socket=%v error=%v", last, starts.Load(), child, info, statErr)
	}
	daemonPath := filepath.Join(filepath.Dir(path), "daemon.sock")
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
			dir := filepath.Join(base, fmt.Sprintf("ryoku-oni-%d", os.Getuid()))
			tc.prepare(t, base, dir)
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
		t.Skip("set ONI_INTEGRATION_BIN to a built ryoku-oni executable")
	}
	binary, err := filepath.Abs(binary)
	if err != nil {
		t.Fatal(err)
	}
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
	t.Setenv("PATH", root)
	s := &oniService{startCommand: func() *exec.Cmd {
		return exec.Command(binary, "_serve")
	}}
	d := &daemon{oni: s}
	s.activateBroker()
	defer s.stopBroker()
	s.setEnabled(true, d)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, "context")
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
	cmd = exec.CommandContext(ctx, binary, "context")
	cmd.Stdin = strings.NewReader(`{"text":"How is this system configured?"}`)
	if output, err := cmd.CombinedOutput(); err == nil {
		t.Fatalf("context accepted while disabled: %s", output)
	}
}

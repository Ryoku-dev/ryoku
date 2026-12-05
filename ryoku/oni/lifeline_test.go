package main

import (
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestLifelineHelper(t *testing.T) {
	if os.Getenv("ONI_LIFELINE_TEST") != "1" {
		return
	}
	if err := serve(); err != nil {
		t.Fatal(err)
	}
}

func TestLifelineStopsDaemon(t *testing.T) {
	runtime := startFixtureRuntime(t)
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	defer writer.Close()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-test.run=^TestLifelineHelper$")
	cmd.ExtraFiles = []*os.File{reader}
	cmd.Env = append(os.Environ(), "ONI_LIFELINE_TEST=1", "RYOKU_ONI_LIFELINE_FD=3")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	_ = reader.Close()
	finished := make(chan error, 1)
	go func() { finished <- cmd.Wait() }()
	deadline := time.Now().Add(3 * time.Second)
	path := filepath.Join(runtime, "ryoku-oni-"+strconv.Itoa(os.Getuid()), "daemon.sock")
	for {
		if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSocket != 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("daemon did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-finished:
		if err != nil {
			t.Fatalf("daemon did not stop cleanly: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("daemon survived its shell lifeline")
	}
}

func TestLifelineRejectsRequestAfterRevocation(t *testing.T) {
	runtime := startFixtureRuntime(t)
	config := filepath.Join(runtime, "config", "ryoku", "shell.json")
	if err := os.WriteFile(config, []byte(`{"oni":{"on":true,"fullAccess":true}}`), 0600); err != nil {
		t.Fatal(err)
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	defer writer.Close()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-test.run=^TestLifelineHelper$")
	cmd.ExtraFiles = []*os.File{reader}
	cmd.Env = append(os.Environ(), "ONI_LIFELINE_TEST=1", "RYOKU_ONI_LIFELINE_FD=3")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	_ = reader.Close()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	path := filepath.Join(runtime, "ryoku-oni-"+strconv.Itoa(os.Getuid()), "daemon.sock")
	var conn net.Conn
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		conn, err = net.DialTimeout("unix", path, 100*time.Millisecond)
		if err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if conn == nil {
		t.Fatal("daemon did not start")
	}
	defer conn.Close()
	var ready [1]byte
	if _, err := io.ReadFull(conn, ready[:]); err != nil || ready[0] != 1 {
		t.Fatalf("daemon did not accept request: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(runtime, "executed")
	data, _ := json.Marshal(request{Op: "tool", Args: []string{"exec", "/usr/bin/touch", marker}})
	var size [4]byte
	binary.BigEndian.PutUint32(size[:], uint32(len(data)))
	_, _ = conn.Write(append(size[:], data...))
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("daemon survived revocation")
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("command ran after shell revoked its lifeline: %v", err)
	}
}

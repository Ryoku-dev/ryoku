package main

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func startFixtureRuntime(t *testing.T) string {
	t.Helper()
	runtime, err := os.MkdirTemp("", "oni-start-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(runtime) })
	t.Setenv("XDG_RUNTIME_DIR", runtime)
	config := filepath.Join(runtime, "config")
	t.Setenv("XDG_CONFIG_HOME", config)
	if err := os.MkdirAll(filepath.Join(config, "ryoku"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(config, "ryoku", "shell.json"), []byte(`{"oni":{"on":true}}`), 0600); err != nil {
		t.Fatal(err)
	}
	return runtime
}

func testStartBroker(t *testing.T, dir string) {
	t.Helper()
	broker, err := net.Listen("unix", filepath.Join(dir, "start.sock"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = broker.Close() })
	go func() {
		for {
			conn, err := broker.Accept()
			if err != nil {
				return
			}
			_ = conn.SetDeadline(time.Now().Add(time.Second))
			line, err := bufio.NewReaderSize(conn, 64).ReadSlice('\n')
			if err == nil && string(line) == "start\n" {
				_, _ = io.WriteString(conn, "ok\n")
			}
			_ = conn.Close()
		}
	}()
}

func TestDaemonStartRequiresDesktopBroker(t *testing.T) {
	startFixtureRuntime(t)
	_, err := callDaemon(request{Op: "context", Text: "desktop"})
	if err == nil || !strings.Contains(err.Error(), "Ryoku shell") {
		t.Fatalf("without a desktop broker Oni must fail closed: %v", err)
	}
}

func TestDaemonStartUsesDesktopBroker(t *testing.T) {
	startFixtureRuntime(t)
	dir, err := runtimeDir()
	if err != nil {
		t.Fatal(err)
	}
	broker, err := net.Listen("unix", filepath.Join(dir, "start.sock"))
	if err != nil {
		t.Fatal(err)
	}
	defer broker.Close()
	outcome := make(chan error, 1)
	go func() {
		conn, err := broker.Accept()
		if err != nil {
			outcome <- err
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
		line, err := bufio.NewReaderSize(conn, 64).ReadSlice('\n')
		if err != nil || string(line) != "start\n" {
			outcome <- io.ErrUnexpectedEOF
			return
		}
		listener, err := net.Listen("unix", filepath.Join(dir, "daemon.sock"))
		if err != nil {
			outcome <- err
			return
		}
		defer listener.Close()
		if _, err = io.WriteString(conn, "ok\n"); err != nil {
			outcome <- err
			return
		}
		agent, err := listener.Accept()
		if err != nil {
			outcome <- err
			return
		}
		defer agent.Close()
		if _, err = agent.Write([]byte{1}); err != nil {
			outcome <- err
			return
		}
		var size [4]byte
		if _, err = io.ReadFull(agent, size[:]); err != nil {
			outcome <- err
			return
		}
		data := make([]byte, binary.BigEndian.Uint32(size[:]))
		if _, err = io.ReadFull(agent, data); err != nil {
			outcome <- err
			return
		}
		var req request
		if json.Unmarshal(data, &req) != nil || req.Op != "context" || req.Text != "desktop" {
			outcome <- io.ErrUnexpectedEOF
			return
		}
		_, err = io.WriteString(agent, `{"result":{"fixture":"ready"}}`)
		outcome <- err
	}()
	result, err := callDaemon(request{Op: "context", Text: "desktop"})
	if err != nil || string(result) != `{"fixture":"ready"}` {
		t.Fatalf("response %s: %v", result, err)
	}
	if err := <-outcome; err != nil {
		t.Fatal(err)
	}
}

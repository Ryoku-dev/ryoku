package client

import (
	"bufio"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"ryoku/oni/wire"
)

// runtimeDir points the package at a private runtime directory.
func runtimeDir(t *testing.T) string {
	t.Helper()
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	// The in-test servers run in this process, so this test binary is the
	// daemon the admin side must find.
	expectDaemon(t, func() (string, error) { return os.Executable() })
	dir, err := RuntimeDir()
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func expectDaemon(t *testing.T, path func() (string, error)) {
	old := DaemonPath
	DaemonPath = path
	t.Cleanup(func() { DaemonPath = old })
}

func setStartWait(t *testing.T, d time.Duration) {
	old := startWait
	startWait = d
	t.Cleanup(func() { startWait = old })
}

// serve answers side's socket with handle, after the ready byte.
func serve(t *testing.T, side wire.Side, handle func(c *wire.Conn)) {
	t.Helper()
	path, err := SocketPath(side)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			nc, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				c := wire.NewConn(nc)
				defer c.Close()
				if c.WriteReady() == nil {
					handle(c)
				}
			}()
		}
	}()
}

// fakeStart plays the shell's start.sock. answer gets the 1-based count of
// start requests and returns the reply line; "" never answers.
func fakeStart(t *testing.T, dir string, answer func(n int64) string) *atomic.Int64 {
	t.Helper()
	ln, err := net.Listen("unix", filepath.Join(dir, "start.sock"))
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	t.Cleanup(func() {
		close(done)
		ln.Close()
	})
	var count atomic.Int64
	go func() {
		for {
			nc, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer nc.Close()
				line, err := bufio.NewReader(nc).ReadString('\n')
				if err != nil || line != "start\n" {
					return
				}
				reply := answer(count.Add(1))
				if reply == "" {
					<-done
					return
				}
				_, _ = nc.Write([]byte(reply + "\n"))
			}()
		}
	}()
	return &count
}

// requests reads requests and answers each with reply.
func requests(reply func(c *wire.Conn, req *wire.Request) wire.Message) func(c *wire.Conn) {
	return func(c *wire.Conn) {
		for {
			m, err := c.ReadMessage()
			if err != nil {
				return
			}
			req, ok := m.(*wire.Request)
			if !ok {
				return
			}
			if out := reply(c, req); out != nil {
				if c.WriteMessage(out) != nil {
					return
				}
			}
		}
	}
}

func ok(id uint64, result any) wire.Message {
	r, err := wire.NewReply(id, result)
	if err != nil {
		panic(err)
	}
	return r
}

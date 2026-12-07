package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"ryoku/oni/client"
	"ryoku/oni/wire"
)

// isolate gives the test its own home, XDG directories and runtime
// directory, so nothing reaches a real daemon or real settings.
func isolate(t *testing.T) (runtime string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, "state"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	runtime = shortDir(t)
	t.Setenv("XDG_RUNTIME_DIR", runtime)
	t.Setenv("ONI_SESSION", "")
	return runtime
}

// shortDir is a temporary directory with a short path: a unix socket path
// must fit in 108 bytes, and test names make t.TempDir paths long.
func shortDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "ryoni")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

// writeSettings writes the oni object of the desktop settings.
func writeSettings(t *testing.T, oni map[string]any) {
	t.Helper()
	path := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "ryoku", "shell.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(map[string]any{"oni": oni})
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
}

// noDaemonTouched fails when anything created Oni's runtime directory,
// which every dial does first.
func noDaemonTouched(t *testing.T, runtime string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(runtime, "onid")); err == nil {
		t.Fatal("the verb dialled onid")
	}
}

// request is one request the fake daemon received.
type request struct {
	side wire.Side
	req  *wire.Request
}

// handler answers one request; it may read input frames and write output
// frames on c before returning the result or the error to reply with.
type handler func(side wire.Side, req *wire.Request, c *wire.Conn) (any, error)

// fakeOni plays onid on both of its sockets.
type fakeOni struct {
	mu       sync.Mutex
	requests []request
	dials    map[wire.Side]int
	handle   handler
}

func newFakeOni(t *testing.T, h handler) *fakeOni {
	t.Helper()
	return newFakeOniOn(t, h, wire.SideAgent, wire.SideAdmin)
}

// newFakeOniOn serves only the named sides, as a shield exposes only the
// agent socket.
func newFakeOniOn(t *testing.T, h handler, sides ...wire.Side) *fakeOni {
	t.Helper()
	daemonIs(t, os.Executable)
	f := &fakeOni{dials: map[wire.Side]int{}, handle: h}
	for _, side := range sides {
		path, err := client.SocketPath(side)
		if err != nil {
			t.Fatal(err)
		}
		ln, err := net.Listen("unix", path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { ln.Close() })
		go f.accept(ln, side)
	}
	return f
}

// daemonIs makes the client accept the program path names as onid: the
// fake daemon is this test binary.
func daemonIs(t *testing.T, path func() (string, error)) {
	t.Helper()
	old := client.DaemonPath
	client.DaemonPath = path
	t.Cleanup(func() { client.DaemonPath = old })
}

func (f *fakeOni) accept(ln net.Listener, side wire.Side) {
	for {
		nc, err := ln.Accept()
		if err != nil {
			return
		}
		f.mu.Lock()
		f.dials[side]++
		f.mu.Unlock()
		go f.serve(wire.NewConn(nc), side)
	}
}

func (f *fakeOni) serve(c *wire.Conn, side wire.Side) {
	defer c.Close()
	if c.WriteReady() != nil {
		return
	}
	for {
		m, err := c.ReadMessage()
		if err != nil {
			return
		}
		req, ok := m.(*wire.Request)
		if !ok {
			continue
		}
		if !wire.Accepts(side, req.Op) {
			_ = c.WriteMessage(wire.FailReply(req.ID, wire.NewError(wire.CodeDenied, "That op is not served on this side.")))
			continue
		}
		f.mu.Lock()
		f.requests = append(f.requests, request{side: side, req: req})
		f.mu.Unlock()
		result, err := f.handle(side, req, c)
		var reply *wire.Reply
		if err != nil {
			reply = wire.FailReply(req.ID, err)
		} else if reply, err = wire.NewReply(req.ID, result); err != nil {
			panic(err)
		}
		if c.WriteMessage(reply) != nil {
			return
		}
	}
}

func (f *fakeOni) seen() []request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]request(nil), f.requests...)
}

func (f *fakeOni) dialled(side wire.Side) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.dials[side]
}

// answer replies to every op with the result results names for it.
func answer(results map[string]any) handler {
	return func(_ wire.Side, req *wire.Request, _ *wire.Conn) (any, error) {
		if r, ok := results[req.Op]; ok {
			return r, nil
		}
		return wire.Empty{}, nil
	}
}

// readInput collects the request's input frames up to the closing C frame.
func readInput(c *wire.Conn) ([]byte, error) {
	var in bytes.Buffer
	for {
		f, err := c.ReadFrame()
		if err != nil {
			return nil, err
		}
		switch f.Type {
		case wire.FrameInput:
			in.Write(f.Payload)
		case wire.FrameInputEnd:
			return in.Bytes(), nil
		}
	}
}

// ryoni runs one invocation and returns its exit status and output.
func ryoni(t *testing.T, stdin string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = run(args, strings.NewReader(stdin), &out, &errOut)
	return code, out.String(), errOut.String()
}

// sameJSON compares a raw JSON value with what want encodes to.
func sameJSON(t *testing.T, got json.RawMessage, want any) bool {
	t.Helper()
	wantRaw, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var a, b any
	if len(got) == 0 {
		got = json.RawMessage("{}")
	}
	if json.Unmarshal(got, &a) != nil || json.Unmarshal(wantRaw, &b) != nil {
		return false
	}
	return reflect.DeepEqual(a, b)
}

// fakeStart plays the shell's start.sock, answering every start with reply,
// and counts the knocks.
func fakeStart(t *testing.T, reply string) *atomic.Int64 {
	t.Helper()
	dir, err := client.RuntimeDir()
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("unix", filepath.Join(dir, "start.sock"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	var knocks atomic.Int64
	go func() {
		for {
			nc, err := ln.Accept()
			if err != nil {
				return
			}
			knocks.Add(1)
			line, _ := bufio.NewReader(nc).ReadString('\n')
			if line == "start\n" {
				_, _ = io.WriteString(nc, reply+"\n")
			}
			nc.Close()
		}
	}()
	return &knocks
}

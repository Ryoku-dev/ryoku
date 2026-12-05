package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"net"
	"path/filepath"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	wm "ryoku-wm"
)

// The installed 0.1.0 binary speaks the legacy msg dialect over JSON-lines, not
// the typed action request newer docs show. These tests pin the exact wire bytes
// so a dialect or framing regression is caught without a live compositor.

func listenUmbriel(t *testing.T) net.Listener {
	t.Helper()
	sock := filepath.Join(t.TempDir(), "u.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	t.Setenv("UMBRIEL_SOCKET", sock)
	return ln
}

// serveOne answers the first real request, skipping the liveness probe conn that
// socketPath() opens and closes without sending anything.
func serveOne(ln net.Listener, requests chan<- string, reply string) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		line, err := bufio.NewReader(conn).ReadBytes('\n')
		if err != nil || len(line) == 0 {
			conn.Close()
			continue
		}
		requests <- string(line)
		_, _ = io.WriteString(conn, reply)
		conn.Close()
		return
	}
}

func TestClientPinsInstalledWireBytes(t *testing.T) {
	cases := []struct {
		name string
		send func() error
		want string
	}{
		{"action no arg", func() error { return action("window-close", nil) },
			"{\"action\":\"window-close\",\"cmd\":\"action\"}\n"},
		{"action with a field", func() error { return action("output-enable", map[string]any{"output": "eDP-1"}) },
			"{\"action\":\"output-enable\",\"cmd\":\"action\",\"output\":\"eDP-1\"}\n"},
		{"query", func() error { _, err := query("windows"); return err },
			"{\"cmd\":\"windows\"}\n"},
		{"subscribe", func() error { _, err := subscribe([]string{"windows"}); return err },
			"{\"cmd\":\"subscribe\",\"events\":[\"windows\"]}\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ln := listenUmbriel(t)
			requests := make(chan string, 1)
			go serveOne(ln, requests, "{\"ok\":null}\n")
			if err := tc.send(); err != nil {
				t.Fatal(err)
			}
			if got := <-requests; got != tc.want {
				t.Fatalf("wire = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestClientReplyEnvelope(t *testing.T) {
	ln := listenUmbriel(t)
	requests := make(chan string, 1)
	go serveOne(ln, requests, "{\"err\":\"boom\"}\n")
	err := action("window-close", nil)
	if err == nil {
		t.Fatal("an err reply must surface as an error")
	}
	if !bytes.Contains([]byte(err.Error()), []byte("boom")) {
		t.Fatalf("error %q does not carry the compositor's err text", err)
	}
}

// kEventNames in the compositor's ipc.h defines exactly these nine subscribable
// families, in bit order. P5 wires them into runWatch; this pins the contract
// surface so a renamed or dropped family is caught before it reaches the shell.
func TestSubscribeCarriesTheNineEventFamilies(t *testing.T) {
	families := []string{
		"theme", "overview", "keyboard_layout", "windows", "workspaces",
		"submap", "screencast", "layers", "outputs",
	}
	if !reflect.DeepEqual(eventFamilies, families) {
		t.Fatalf("runWatch subscribes to %v, want the nine ipc.h families %v", eventFamilies, families)
	}
	ln := listenUmbriel(t)
	requests := make(chan string, 1)
	go serveOne(ln, requests, "{\"ok\":null}\n")
	if _, err := subscribe(families); err != nil {
		t.Fatal(err)
	}
	want := "{\"cmd\":\"subscribe\",\"events\":[\"theme\",\"overview\",\"keyboard_layout\"," +
		"\"windows\",\"workspaces\",\"submap\",\"screencast\",\"layers\",\"outputs\"]}\n"
	if got := <-requests; got != want {
		t.Fatalf("wire = %q, want %q", got, want)
	}
}

// Umbriel event payloads are full snapshots, not deltas: the newest event
// replaces local state. Drive runWatch against a fake compositor that sends two
// windows snapshots and assert the second replaces the first rather than merging.
func TestWatchReplacesSnapshots(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "u.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	t.Setenv("UMBRIEL_SOCKET", sock)

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
				line, err := bufio.NewReader(conn).ReadBytes('\n')
				if err != nil || len(line) == 0 {
					return // liveness probe
				}
				var req struct {
					Cmd string `json:"cmd"`
				}
				_ = json.Unmarshal(line, &req)
				if req.Cmd == "subscribe" {
					_, _ = io.WriteString(conn, "{\"event\":\"windows\",\"data\":[{\"id\":\"a\"},{\"id\":\"b\"}]}\n")
					_, _ = io.WriteString(conn, "{\"event\":\"windows\",\"data\":[{\"id\":\"c\"}]}\n")
					return
				}
				_, _ = io.WriteString(conn, "{\"ok\":[]}\n")
			}(conn)
		}
	}()

	var buf bytes.Buffer
	old := stdout
	stdout = bufio.NewWriter(&buf)
	defer func() { stdout = old }()

	if err := runWatch(); err != nil {
		t.Fatal(err)
	}
	stdout.Flush()

	var lastWindows []wm.Window
	sawTwo := false
	for _, line := range bytes.Split(bytes.TrimSpace(buf.Bytes()), []byte("\n")) {
		var f wm.Frame
		if json.Unmarshal(line, &f) != nil || f.Kind != wm.FrameWindows {
			continue
		}
		if len(f.Windows) == 2 {
			sawTwo = true
		}
		lastWindows = f.Windows
	}
	if !sawTwo {
		t.Fatal("never published the first two-window snapshot")
	}
	if len(lastWindows) != 1 || lastWindows[0].ID != "c" {
		t.Fatalf("final windows = %+v, want the second snapshot [c] replacing the first", lastWindows)
	}
}

// The liveness probe is a real connection, so resolving the socket per call
// doubled the compositor's accept load. One process resolves it once.
func TestSocketProbeHappensOncePerProcess(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "u.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	t.Setenv("UMBRIEL_SOCKET", sock)

	var accepted int64
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			atomic.AddInt64(&accepted, 1)
			go func(conn net.Conn) {
				defer conn.Close()
				_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
				line, err := bufio.NewReader(conn).ReadBytes('\n')
				if err != nil || len(line) == 0 {
					return // liveness probe
				}
				_, _ = io.WriteString(conn, "{\"ok\":null}\n")
			}(conn)
		}
	}()

	for i := 0; i < 3; i++ {
		if err := action("window-close", nil); err != nil {
			t.Fatal(err)
		}
	}
	// one probe plus one connection per request, not a probe per request
	if got := atomic.LoadInt64(&accepted); got != 4 {
		t.Fatalf("accepted %d connections, want 4", got)
	}
}

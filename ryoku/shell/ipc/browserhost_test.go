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

// hostHarness runs a browser host against pipes standing in for the
// browser's stdin/stdout and a fake shell daemon on a unix socket.
type hostHarness struct {
	t        *testing.T
	toHost   *io.PipeWriter
	fromHost *io.PipeReader
	frames   chan map[string]any
	host     *browserHost
	exited   chan int
	ln       net.Listener
	daemon   chan *fakeBusPeer
	cfg      string
}

type fakeBusPeer struct {
	conn  net.Conn
	r     *bufio.Reader
	lines chan map[string]any
}

func newHostHarness(t *testing.T, shellJSON string) *hostHarness {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(dir, "run"))
	if err := os.MkdirAll(filepath.Join(dir, "config", "ryoku"), 0o755); err != nil {
		t.Fatal(err)
	}
	hh := &hostHarness{t: t, frames: make(chan map[string]any, 32), exited: make(chan int, 1), daemon: make(chan *fakeBusPeer, 4)}
	hh.cfg = filepath.Join(dir, "config", "ryoku", "shell.json")
	hh.writeSettings(shellJSON)

	sock := filepath.Join(dir, "bus.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	hh.ln = ln
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			p := &fakeBusPeer{conn: c, r: bufio.NewReader(c), lines: make(chan map[string]any, 32)}
			go func() {
				first, err := p.r.ReadString('\n')
				if err != nil || !strings.HasPrefix(first, "bus ") {
					c.Close()
					return
				}
				c.Write([]byte(`{"op":"hello","v":1,"topics":[],"methods":[]}` + "\n"))
				hh.daemon <- p
				for {
					line, err := p.r.ReadBytes('\n')
					if err != nil {
						close(p.lines)
						return
					}
					var m map[string]any
					json.Unmarshal(line, &m)
					p.lines <- m
				}
			}()
		}
	}()

	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	hh.toHost, hh.fromHost = inW, outR
	hh.host = newBrowserHost(inR, outW, "firefox", 4242)
	hh.host.poll = 20 * time.Millisecond
	hh.host.helper.backoff = 20 * time.Millisecond
	hh.host.helper.dial = func() (net.Conn, error) { return net.Dial("unix", sock) }
	go func() {
		var hdr [4]byte
		for {
			if _, err := io.ReadFull(outR, hdr[:]); err != nil {
				close(hh.frames)
				return
			}
			buf := make([]byte, binary.LittleEndian.Uint32(hdr[:]))
			if _, err := io.ReadFull(outR, buf); err != nil {
				close(hh.frames)
				return
			}
			var m map[string]any
			json.Unmarshal(buf, &m)
			hh.frames <- m
		}
	}()
	go func() { hh.exited <- hh.host.run() }()
	t.Cleanup(func() {
		inW.Close()
		select {
		case <-hh.exited:
		case <-time.After(3 * time.Second):
			t.Error("host did not exit on stdin EOF")
		}
		outW.Close()
		ln.Close()
	})
	return hh
}

func (hh *hostHarness) writeSettings(body string) {
	hh.t.Helper()
	if err := os.WriteFile(hh.cfg, []byte(body), 0o644); err != nil {
		hh.t.Fatal(err)
	}
	// A rewrite inside one mtime tick must still be seen: the size differs
	// in these tests, and the stamp covers both.
}

func (hh *hostHarness) toBrowser(v any) {
	hh.t.Helper()
	b, _ := json.Marshal(v)
	var hdr [4]byte
	binary.LittleEndian.PutUint32(hdr[:], uint32(len(b)))
	if _, err := hh.toHost.Write(append(hdr[:], b...)); err != nil {
		hh.t.Fatal(err)
	}
}

func (hh *hostHarness) frame() map[string]any {
	hh.t.Helper()
	select {
	case m := <-hh.frames:
		return m
	case <-time.After(3 * time.Second):
		hh.t.Fatal("no frame from the host")
	}
	return nil
}

func (hh *hostHarness) peer() *fakeBusPeer {
	hh.t.Helper()
	select {
	case p := <-hh.daemon:
		return p
	case <-time.After(3 * time.Second):
		hh.t.Fatal("host never connected to the daemon")
	}
	return nil
}

func (p *fakeBusPeer) next(t *testing.T) map[string]any {
	t.Helper()
	select {
	case m, ok := <-p.lines:
		if !ok {
			t.Fatal("daemon connection closed")
		}
		return m
	case <-time.After(3 * time.Second):
		t.Fatal("nothing from the host on the bus")
	}
	return nil
}

// nextCall skips bus lines until a call whose msg has the given type.
func (p *fakeBusPeer) nextCall(t *testing.T, typ string) map[string]any {
	t.Helper()
	for {
		m := p.next(t)
		if m["op"] != "call" {
			continue
		}
		args := m["args"].(map[string]any)
		if args["msg"].(map[string]any)["type"] == typ {
			if m["method"] != browserHelperMethod || args["host"] != "firefox-4242" || args["browser"] != "firefox" {
				t.Fatalf("call = %v", m)
			}
			return args["msg"].(map[string]any)
		}
	}
}

func TestBrowserHostRelaysWhileHelperOn(t *testing.T) {
	hh := newHostHarness(t, `{"oni":{"on":true,"helper":{"on":true,"disabledSites":[" Bank.Test ","bank.test"]}}}`)
	set := hh.frame()
	if set["type"] != "settings" || set["enabled"] != true {
		t.Fatalf("settings = %v", set)
	}
	if sites := set["disabledSites"].([]any); len(sites) != 1 || sites[0] != "bank.test" {
		t.Fatalf("sites = %v", sites)
	}
	p := hh.peer()
	if sub := p.next(t); sub["op"] != "sub" || sub["topics"].([]any)[0] != browserHelperTopic {
		t.Fatalf("sub = %v", sub)
	}
	p.nextCall(t, "hello")

	hh.toBrowser(map[string]any{"type": "selection", "tab": 7, "text": "pick me", "point": map[string]any{"x": 1, "y": 2}})
	if m := p.nextCall(t, "selection"); m["text"] != "pick me" || m["tab"].(float64) != 7 {
		t.Fatalf("selection = %v", m)
	}
	// Unknown types never reach the daemon.
	hh.toBrowser(map[string]any{"type": "exec", "cmd": "x"})
	hh.toBrowser(map[string]any{"type": "clear", "tab": 7})
	p.nextCall(t, "clear")

	// Acts for another host and unknown acts are dropped; ours arrive with the tab.
	p.conn.Write([]byte(`{"op":"event","topic":"oni_helper_browser","seq":1,"data":{"host":"chromium-1","tab":3,"msg":{"type":"insert","text":"no"}}}` + "\n"))
	p.conn.Write([]byte(`{"op":"event","topic":"oni_helper_browser","seq":2,"data":{"host":"firefox-4242","tab":3,"msg":{"type":"navigate","url":"x"}}}` + "\n"))
	p.conn.Write([]byte(`{"op":"event","topic":"oni_helper_browser","seq":3,"data":{"host":"firefox-4242","tab":3,"msg":{"type":"replace","text":"new","expect":"old","req":"r1"}}}` + "\n"))
	got := hh.frame()
	if got["type"] != "replace" || got["text"] != "new" || got["expect"] != "old" || got["tab"].(float64) != 3 {
		t.Fatalf("act = %v", got)
	}

	// The extension's hello leaves a mark status reads; the host's exit removes it.
	hh.toBrowser(map[string]any{"type": "hello"})
	p.nextCall(t, "hello")
	mark := filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), "ryoku", "oni-helper", "browsers", "firefox-4242")
	if b, err := os.ReadFile(mark); err != nil || strings.TrimSpace(string(b)) != "4242" {
		t.Fatalf("mark = %q %v", b, err)
	}

	// Turning the helper off tells the extension and drops the link.
	hh.writeSettings(`{"oni":{"on":true,"helper":{"on":false}}}`)
	if off := hh.frame(); off["type"] != "settings" || off["enabled"] != false {
		t.Fatalf("off = %v", off)
	}
	for {
		if _, ok := <-p.lines; !ok {
			break
		}
	}
	hh.toHost.Close()
	<-hh.exited
	hh.exited <- 0
	if _, err := os.Stat(mark); !os.IsNotExist(err) {
		t.Fatalf("mark left behind: %v", err)
	}
}

func TestBrowserHostStaysOffTheBusWhileHelperOff(t *testing.T) {
	hh := newHostHarness(t, `{"oni":{"on":false,"helper":{"on":true}}}`)
	if set := hh.frame(); set["type"] != "settings" || set["enabled"] != false {
		t.Fatalf("settings = %v", set)
	}
	hh.toBrowser(map[string]any{"type": "selection", "tab": 1, "text": "x"})
	select {
	case <-hh.daemon:
		t.Fatal("host reached the daemon while the helper is off")
	case <-time.After(150 * time.Millisecond):
	}
	// Turned on later: the link opens.
	hh.writeSettings(`{"oni":{"on":true,"helper":{"on":true}}}`)
	if set := hh.frame(); set["enabled"] != true {
		t.Fatalf("settings = %v", set)
	}
	hh.peer()
}

func TestBrowserHostReconnectsToARestartedDaemon(t *testing.T) {
	hh := newHostHarness(t, `{"oni":{"on":true,"helper":{"on":true}}}`)
	hh.frame()
	p := hh.peer()
	p.conn.Close()
	p2 := hh.peer()
	if sub := p2.next(t); sub["op"] != "sub" {
		t.Fatalf("sub after reconnect = %v", sub)
	}
}

func TestBrowserIDFromExe(t *testing.T) {
	for exe, want := range map[string]string{
		"/usr/lib/firefox/firefox":           "firefox",
		"/usr/lib64/firefox/firefox":         "firefox",
		"/usr/lib/librewolf/librewolf":       "librewolf",
		"/opt/zen-browser-bin/zen-bin":       "zen",
		"/usr/lib/chromium/chromium":         "chromium",
		"/usr/lib64/chromium-browser/chrome": "chromium",
		"/opt/google/chrome/chrome":          "google-chrome",
		"/opt/brave.com/brave/brave":         "brave",
		"/opt/vivaldi/vivaldi-bin":           "vivaldi",
		"/opt/microsoft/msedge/msedge":       "microsoft-edge",
		"/usr/lib/firefox/firefox (deleted)": "firefox",
		"/usr/bin/bash":                      "",
	} {
		if got := browserIDFromExe(exe); got != want {
			t.Errorf("%s: %q, want %q", exe, got, want)
		}
	}
	if got := browserIdentify(-1, []string{"chrome-extension://abc/"}); got != "chromium" {
		t.Errorf("origin arg: %q", got)
	}
	if got := browserIdentify(-1, []string{"/home/u/.mozilla/native-messaging-hosts/ryoku_theme.json", "ryoku-theme@ryoku.arch"}); got != "firefox" {
		t.Errorf("gecko args: %q", got)
	}
}

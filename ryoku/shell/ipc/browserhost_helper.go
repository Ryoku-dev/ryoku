package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Oni Helper inside the browser host.
//
// The host reads the switch from shell.json itself (oni.on && oni.helper.on,
// plus oni.helper.disabledSites) and tells the extension, so the extension
// stays dormant while the helper is off and the host never wakes the daemon
// for it. While the helper is on, the host is a bus client of the shell
// daemon: page events go out as the call oni.helper.browser, and the daemon's
// acts for this host come back on the event topic oni_helper_browser. The
// daemon names the caller from the kernel; the host id carries this process's
// own pid so the daemon can match it.

const (
	browserHelperTopic  = "oni_helper_browser"
	browserHelperMethod = "oni.helper.browser"
	// The daemon's acts carry answer text up to 512 KiB; JSON escaping can
	// double it.
	browserHelperLineMax = 2 << 20
)

// Messages the extension may send on, and acts the daemon may send back.
var (
	browserHelperOut = map[string]bool{"hello": true, "selection": true, "clear": true, "page": true, "done": true, "site": true}
	browserHelperIn  = map[string]bool{"insert": true, "replace": true, "undo": true, "highlight": true, "collect": true, "dismiss": true}
)

type browserHelperSettings struct {
	On    bool
	Sites []string
}

func (s browserHelperSettings) equal(o browserHelperSettings) bool {
	return s.On == o.On && strings.Join(s.Sites, "\n") == strings.Join(o.Sites, "\n")
}

type browserHelper struct {
	h  *browserHost
	id string

	// dial reaches the shell daemon; a test points it elsewhere.
	dial func() (net.Conn, error)
	// backoff is the first reconnect wait; it doubles to 30 s.
	backoff time.Duration

	mu       sync.Mutex
	settings browserHelperSettings
	sent     bool // the extension has the current settings
	stamp    string
	linkStop chan struct{}
	linkDone chan struct{}
	conn     net.Conn
	callID   uint64
	marked   string
}

func newBrowserHelper(h *browserHost) *browserHelper {
	return &browserHelper{
		h:       h,
		id:      h.browser + "-" + strconv.Itoa(h.pid),
		backoff: time.Second,
		dial: func() (net.Conn, error) {
			return net.DialTimeout("unix", sockPath(), 2*time.Second)
		},
	}
}

func browserHelperShellJSON() string {
	return filepath.Join(ryokuConfigDir(), "shell.json")
}

// readBrowserHelperSettings reads the switch and the off list. A missing or
// broken file means off.
func readBrowserHelperSettings(path string) browserHelperSettings {
	b, err := os.ReadFile(path)
	if err != nil {
		return browserHelperSettings{}
	}
	var doc struct {
		Oni struct {
			On     bool `json:"on"`
			Helper struct {
				On            bool     `json:"on"`
				DisabledSites []string `json:"disabledSites"`
			} `json:"helper"`
		} `json:"oni"`
	}
	if json.Unmarshal(b, &doc) != nil {
		return browserHelperSettings{}
	}
	s := browserHelperSettings{On: doc.Oni.On && doc.Oni.Helper.On}
	seen := map[string]bool{}
	for _, site := range doc.Oni.Helper.DisabledSites {
		site = strings.ToLower(strings.TrimSpace(site))
		if site != "" && !seen[site] {
			seen[site] = true
			s.Sites = append(s.Sites, site)
		}
	}
	return s
}

// refresh rereads shell.json when it changed, tells the extension, and opens
// or closes the daemon link to match the switch.
func (b *browserHelper) refresh() {
	path := browserHelperShellJSON()
	stamp := ""
	if fi, err := os.Stat(path); err == nil {
		stamp = fi.ModTime().String() + "/" + strconv.FormatInt(fi.Size(), 10)
	}
	b.mu.Lock()
	if stamp == b.stamp && b.sent {
		b.mu.Unlock()
		return
	}
	b.stamp = stamp
	next := readBrowserHelperSettings(path)
	changed := !b.sent || !next.equal(b.settings)
	b.settings = next
	b.mu.Unlock()
	if !changed {
		return
	}
	if next.On {
		b.startLink()
	} else {
		b.stopLink(false)
	}
	sites := next.Sites
	if sites == nil {
		sites = []string{}
	}
	if b.h.send(map[string]any{"type": "settings", "enabled": next.On, "disabledSites": sites}) {
		b.mu.Lock()
		b.sent = true
		b.mu.Unlock()
	}
}

// fromBrowser takes one frame from the extension.
func (b *browserHelper) fromBrowser(frame []byte) {
	var head struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(frame, &head) != nil || !browserHelperOut[head.Type] {
		return
	}
	if head.Type == "hello" {
		b.mark()
	}
	b.mu.Lock()
	on := b.settings.On
	b.mu.Unlock()
	if on {
		b.call(json.RawMessage(frame))
	}
}

// call sends one event to the daemon; with no link it is dropped, as page
// events only matter now.
func (b *browserHelper) call(msg json.RawMessage) bool {
	b.mu.Lock()
	conn := b.conn
	b.callID++
	id := b.callID
	b.mu.Unlock()
	if conn == nil {
		return false
	}
	line, err := json.Marshal(map[string]any{
		"op": "call", "id": id, "method": browserHelperMethod,
		"args": map[string]any{"host": b.id, "browser": b.h.browser, "msg": msg},
	})
	if err != nil {
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.conn != conn {
		return false
	}
	_ = conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
	_, err = conn.Write(append(line, '\n'))
	return err == nil
}

func (b *browserHelper) startLink() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.linkStop != nil {
		return
	}
	stop, done := make(chan struct{}), make(chan struct{})
	b.linkStop, b.linkDone = stop, done
	go b.linkLoop(stop, done)
}

// stopLink closes the daemon link; bye first tells the daemon this browser
// left.
func (b *browserHelper) stopLink(bye bool) {
	if bye {
		b.call(json.RawMessage(`{"type":"bye"}`))
	}
	b.mu.Lock()
	stop, done, conn := b.linkStop, b.linkDone, b.conn
	b.linkStop, b.linkDone, b.conn = nil, nil, nil
	b.mu.Unlock()
	if stop == nil {
		return
	}
	close(stop)
	if conn != nil {
		_ = conn.Close()
	}
	<-done
}

func (b *browserHelper) linkLoop(stop, done chan struct{}) {
	defer close(done)
	wait := b.backoff
	for {
		if conn, err := b.dial(); err == nil {
			if b.serve(conn, stop) {
				wait = b.backoff
			}
		}
		select {
		case <-stop:
			return
		case <-time.After(wait):
		}
		if wait *= 2; wait > 30*time.Second {
			wait = 30 * time.Second
		}
	}
}

// serve runs one daemon connection until it fails or the link stops. It
// reports whether the handshake got through.
func (b *browserHelper) serve(conn net.Conn, stop chan struct{}) bool {
	defer conn.Close()
	r := bufio.NewReaderSize(conn, 64<<10)
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	hello := fmt.Sprintf("bus {\"v\":1,\"client\":\"browser-host\",\"pid\":%d}\n", b.h.pid)
	if _, err := conn.Write([]byte(hello)); err != nil {
		return false
	}
	line, err := r.ReadBytes('\n')
	if err != nil {
		return false
	}
	var first struct {
		Op string `json:"op"`
	}
	if json.Unmarshal(line, &first) != nil || first.Op != "hello" {
		return false
	}
	if _, err := conn.Write([]byte(`{"op":"sub","topics":["` + browserHelperTopic + `"]}` + "\n")); err != nil {
		return false
	}
	_ = conn.SetDeadline(time.Time{})
	b.mu.Lock()
	select {
	case <-stop:
		b.mu.Unlock()
		return true
	default:
	}
	b.conn = conn
	b.mu.Unlock()
	// The extension's hello predates the link: repeat it so the daemon learns
	// this browser is here.
	b.call(json.RawMessage(`{"type":"hello"}`))
	for {
		line, err := readBusLine(r, browserHelperLineMax)
		if err != nil {
			break
		}
		b.fromDaemon(line)
	}
	b.mu.Lock()
	if b.conn == conn {
		b.conn = nil
	}
	b.mu.Unlock()
	return true
}

// readBusLine reads one newline-terminated line, refusing one longer than max.
func readBusLine(r *bufio.Reader, max int) ([]byte, error) {
	var buf []byte
	for {
		part, err := r.ReadSlice('\n')
		buf = append(buf, part...)
		if len(buf) > max {
			return nil, fmt.Errorf("bus line over %d bytes", max)
		}
		if err == bufio.ErrBufferFull {
			continue
		}
		return buf, err
	}
}

// fromDaemon forwards the daemon's acts for this host to the extension.
func (b *browserHelper) fromDaemon(line []byte) {
	var m struct {
		Op    string `json:"op"`
		Topic string `json:"topic"`
		Data  struct {
			Host string                     `json:"host"`
			Tab  *int                       `json:"tab"`
			Msg  map[string]json.RawMessage `json:"msg"`
		} `json:"data"`
	}
	if json.Unmarshal(line, &m) != nil || m.Op != "event" || m.Topic != browserHelperTopic {
		return
	}
	if m.Data.Host != b.id && m.Data.Host != "*" {
		return
	}
	var typ string
	if json.Unmarshal(m.Data.Msg["type"], &typ) != nil || !browserHelperIn[typ] || m.Data.Tab == nil {
		return
	}
	out := make(map[string]json.RawMessage, len(m.Data.Msg)+1)
	for k, v := range m.Data.Msg {
		out[k] = v
	}
	out["tab"] = json.RawMessage(strconv.Itoa(*m.Data.Tab))
	b.h.send(out)
}

// browserHelperMarkDir holds one file per running host, so status can say
// which browsers have the extension connected right now.
func browserHelperMarkDir() string {
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "ryoku", "oni-helper", "browsers")
}

func (b *browserHelper) mark() {
	b.mu.Lock()
	defer b.mu.Unlock()
	dir := browserHelperMarkDir()
	if dir == "" || b.marked != "" {
		return
	}
	if os.MkdirAll(dir, 0o700) != nil {
		return
	}
	path := filepath.Join(dir, b.id)
	if os.WriteFile(path, []byte(strconv.Itoa(b.h.pid)+"\n"), 0o600) == nil {
		b.marked = path
	}
}

func (b *browserHelper) stop() {
	b.stopLink(true)
	b.mu.Lock()
	marked := b.marked
	b.marked = ""
	b.mu.Unlock()
	if marked != "" {
		_ = os.Remove(marked)
	}
}

// browserIdentify names the browser that started the host, from its parent's
// executable, so the daemon and status can tell browsers apart. args are the
// browser's own arguments: an origin for Chromium, a manifest path and add-on
// id for the Firefox family.
func browserIdentify(ppid int, args []string) string {
	exe, _ := os.Readlink("/proc/" + strconv.Itoa(ppid) + "/exe")
	if id := browserIDFromExe(exe); id != "" {
		return id
	}
	for _, a := range args {
		if strings.HasPrefix(a, "chrome-extension://") {
			return "chromium"
		}
	}
	if len(args) >= 2 {
		return "firefox"
	}
	return "browser"
}

// browserIDFromExe maps a browser executable to the ids ryoku-host
// oni-helper uses.
func browserIDFromExe(exe string) string {
	exe = strings.TrimSuffix(exe, " (deleted)")
	base := filepath.Base(exe)
	dir := strings.ToLower(filepath.Dir(exe))
	switch {
	case base == "librewolf" || strings.Contains(dir, "librewolf"):
		return "librewolf"
	case strings.HasPrefix(base, "zen") || strings.Contains(dir, "zen"):
		return "zen"
	case base == "firefox" || base == "firefox-bin" || base == "firefox-esr":
		return "firefox"
	case base == "brave" || strings.Contains(dir, "brave"):
		return "brave"
	case strings.HasPrefix(base, "vivaldi"):
		return "vivaldi"
	case base == "msedge" || strings.Contains(dir, "microsoft"):
		return "microsoft-edge"
	case base == "chrome" && strings.Contains(dir, "google"):
		return "google-chrome"
	case base == "chromium" || base == "chromium-browser" || base == "chrome":
		return "chromium"
	}
	return ""
}

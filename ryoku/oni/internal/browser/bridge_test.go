package browser

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// wsClient is the client side of a WebSocket, enough to test the bridge.
type wsClient struct {
	conn net.Conn
	r    *bufio.Reader
}

func dialWS(t *testing.T, addr string) *wsClient {
	t.Helper()
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	conn.SetDeadline(time.Now().Add(10 * time.Second))
	req := "GET " + bridgePath + " HTTP/1.1\r\nHost: " + addr + "\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\nSec-WebSocket-Version: 13\r\n\r\n"
	if _, err := io.WriteString(conn, req); err != nil {
		t.Fatal(err)
	}
	r := bufio.NewReader(conn)
	resp, err := http.ReadResponse(r, nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusSwitchingProtocols || resp.Header.Get("Sec-WebSocket-Accept") != "s3pPLMBiTxaQ9kYGzzhZRbK+xOo=" {
		t.Fatalf("handshake: %s %v", resp.Status, resp.Header)
	}
	return &wsClient{conn: conn, r: r}
}

func (c *wsClient) send(t *testing.T, op byte, payload []byte) {
	t.Helper()
	var head []byte
	head = append(head, 0x80|op)
	switch n := len(payload); {
	case n < 126:
		head = append(head, 0x80|byte(n))
	case n <= 0xffff:
		head = append(head, 0x80|126, byte(n>>8), byte(n))
	default:
		head = append(head, 0x80|127)
		head = binary.BigEndian.AppendUint64(head, uint64(n))
	}
	var mask [4]byte
	rand.Read(mask[:])
	head = append(head, mask[:]...)
	masked := make([]byte, len(payload))
	for i := range payload {
		masked[i] = payload[i] ^ mask[i%4]
	}
	if _, err := c.conn.Write(append(head, masked...)); err != nil {
		t.Fatal(err)
	}
}

func (c *wsClient) read(t *testing.T) (byte, []byte) {
	t.Helper()
	var head [2]byte
	if _, err := io.ReadFull(c.r, head[:]); err != nil {
		t.Fatal(err)
	}
	n := uint64(head[1] & 0x7f)
	switch n {
	case 126:
		var ext [2]byte
		io.ReadFull(c.r, ext[:])
		n = uint64(binary.BigEndian.Uint16(ext[:]))
	case 127:
		var ext [8]byte
		io.ReadFull(c.r, ext[:])
		n = binary.BigEndian.Uint64(ext[:])
	}
	payload := make([]byte, n)
	if _, err := io.ReadFull(c.r, payload); err != nil {
		t.Fatal(err)
	}
	return head[0] & 0x0f, payload
}

// echoBrowser answers each command on the pipe with its own id and a
// payload of the size the command asks for.
func echoBrowser(t *testing.T) (*bridge, func()) {
	t.Helper()
	cmdR, cmdW := io.Pipe()
	evR, evW := io.Pipe()
	go func() {
		in := bufio.NewReader(cmdR)
		for {
			msg, err := in.ReadBytes(0)
			if err != nil {
				evW.Close()
				return
			}
			var c struct {
				ID     int64 `json:"id"`
				Params struct {
					Size int `json:"size"`
				} `json:"params"`
			}
			json.Unmarshal(msg[:len(msg)-1], &c)
			reply, _ := json.Marshal(map[string]any{"id": c.ID, "result": map[string]any{"product": "Fake/1.0", "data": strings.Repeat("x", c.Params.Size)}})
			evW.Write(append(reply, 0))
		}
	}()
	b := newBridge(evR, cmdW)
	return b, func() { cmdW.Close() }
}

func TestBridgeRelaysBetweenWebSocketAndPipe(t *testing.T) {
	b, done := echoBrowser(t)
	defer done()
	version, err := b.probe(5 * time.Second)
	if err != nil || !bytes.Contains(version, []byte("Fake/1.0")) {
		t.Fatalf("probe: %s %v", version, err)
	}
	b.version = version
	srv := httptest.NewServer(b)
	defer srv.Close()
	addr := strings.TrimPrefix(srv.URL, "http://")

	resp, err := http.Get(srv.URL + "/json/version")
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]string
	json.NewDecoder(resp.Body).Decode(&v)
	resp.Body.Close()
	if v["Browser"] != "Fake/1.0" || v["webSocketDebuggerUrl"] != "ws://"+addr+bridgePath {
		t.Fatalf("/json/version %v", v)
	}
	if resp, _ := http.Get(srv.URL + "/json/list"); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("/json/list answered %s", resp.Status)
	}

	c := dialWS(t, addr)
	c.send(t, 0x9, []byte("hi"))
	if op, p := c.read(t); op != 0xA || string(p) != "hi" {
		t.Fatalf("pong %x %q", op, p)
	}
	for _, size := range []int{10, 70000, 3 << 20} {
		c.send(t, 0x1, []byte(`{"id":7,"method":"Page.captureScreenshot","params":{"size":`+itoaTest(size)+`}}`))
		op, p := c.read(t)
		var r struct {
			ID     int64 `json:"id"`
			Result struct {
				Data string `json:"data"`
			} `json:"result"`
		}
		if op != 0x1 || json.Unmarshal(p, &r) != nil || r.ID != 7 || len(r.Result.Data) != size {
			t.Fatalf("size %d: op %x, %d bytes", size, op, len(p))
		}
	}
	// a second client replaces the first
	c2 := dialWS(t, addr)
	c2.send(t, 0x1, []byte(`{"id":8,"method":"Browser.getVersion"}`))
	if _, p := c2.read(t); !bytes.Contains(p, []byte(`"id":8`)) {
		t.Fatalf("second client got %s", p)
	}
	c.conn.SetReadDeadline(time.Now().Add(time.Second))
	if _, err := c.r.ReadByte(); err == nil {
		t.Fatal("the first client still receives")
	}
}

func itoaTest(n int) string { b, _ := json.Marshal(n); return string(b) }

// The bridge refuses to run without the browser's pipe, and refuses to
// listen in this machine's own network namespace.
func TestBridgeRunsOnlyInItsOwnNamespace(t *testing.T) {
	cmd := exec.Command(os.Args[0])
	cmd.Env = []string{"ONID_ROLE=" + BridgeRole}
	out, err := cmd.CombinedOutput()
	if code := exitCode(err); code != 2 || !strings.Contains(string(out), "no pipe") {
		t.Fatalf("without a pipe: %d %s", code, out)
	}
	r1, w1, _ := os.Pipe()
	r2, w2, _ := os.Pipe()
	defer r1.Close()
	defer w1.Close()
	defer r2.Close()
	defer w2.Close()
	cmd = exec.Command(os.Args[0])
	cmd.Env = []string{"ONID_ROLE=" + BridgeRole}
	cmd.ExtraFiles = []*os.File{r1, w2}
	out, err = cmd.CombinedOutput()
	if code := exitCode(err); code != 2 || !strings.Contains(string(out), "network namespace of its own") {
		t.Fatalf("in the host namespace: %d %s", code, out)
	}
}

func exitCode(err error) int {
	if e, ok := err.(*exec.ExitError); ok {
		return e.ExitCode()
	}
	if err != nil {
		return -1
	}
	return 0
}

// While the browser runs, neither it nor the bridge listens on this
// machine's network, and the bridge's address leads nowhere from here.
func TestNoDevToolsListenerOnTheHost(t *testing.T) {
	f := newFixture(t, time.Hour)
	if _, err := f.m.Run(t.Context(), f.req("a", Command{Verb: VerbGetURL})); err != nil {
		t.Fatal(err)
	}
	p := f.m.cur.proc
	self, _ := os.Readlink("/proc/self/ns/net")
	theirs, err := os.Readlink("/proc/" + itoaTest(p.ns) + "/ns/net")
	if err != nil || theirs == self {
		t.Fatalf("the bridge shares this network namespace: %s %v", theirs, err)
	}
	for _, pid := range []int{p.cmd.Process.Pid, p.bridge.Process.Pid} {
		if inodes := listeningInodes(t); len(inodes) > 0 && ownsSocket(pid, inodes) {
			t.Fatalf("process %d listens on the host", pid)
		}
	}
	addr := strings.TrimSuffix(strings.TrimPrefix(p.cdp, "ws://"), bridgePath)
	if conn, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
		// something else of this machine may hold that port number; it is
		// not the bridge
		conn.SetDeadline(time.Now().Add(2 * time.Second))
		io.WriteString(conn, "GET /json/version HTTP/1.1\r\nHost: x\r\n\r\n")
		body, _ := io.ReadAll(io.LimitReader(conn, 4096))
		conn.Close()
		if bytes.Contains(body, []byte(bridgePath)) {
			t.Fatalf("the bridge answered on the host: %s", body)
		}
	}
}

// listeningInodes are the socket inodes in LISTEN state in this network
// namespace, from /proc/net/tcp and tcp6.
func listeningInodes(t *testing.T) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	for _, f := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(b), "\n")[1:] {
			fields := strings.Fields(line)
			if len(fields) > 9 && fields[3] == "0A" {
				out[fields[9]] = true
			}
		}
	}
	return out
}

func ownsSocket(pid int, inodes map[string]bool) bool {
	dir := "/proc/" + itoaTest(pid) + "/fd"
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		link, err := os.Readlink(dir + "/" + e.Name())
		if inode, ok := strings.CutPrefix(link, "socket:["); err == nil && ok && inodes[strings.TrimSuffix(inode, "]")] {
			return true
		}
	}
	return false
}

// Without a private namespace (no user namespaces, no nsenter) browser use
// refuses to start; it never falls back to a port on the host.
func TestNoNamespaceRefusesToStart(t *testing.T) {
	f := newFixture(t, time.Hour)
	f.m.opts.Bridge = []string{"/nonexistent/onid"}
	if _, err := f.m.Run(t.Context(), f.req("a", Command{Verb: VerbGetURL})); err != errNoNamespace {
		t.Fatalf("no bridge: %v", err)
	}
	if f.m.Running() || len(profilePids(f.m.lay.profile())) != 0 {
		t.Fatal("a browser was left running")
	}
	f.m.opts.Bridge = []string{os.Args[0]}
	f.m.opts.LookPath = func(name string) (string, error) {
		switch name {
		case "chromium":
			return f.chrome, nil
		case "agent-browser":
			return f.agent, nil
		}
		return "", os.ErrNotExist
	}
	if _, err := f.m.Run(t.Context(), f.req("a", Command{Verb: VerbGetURL})); err != errNoNamespace {
		t.Fatalf("no nsenter: %v", err)
	}
	if f.m.Running() {
		t.Fatal("a browser runs without nsenter")
	}
}

func profilePids(profile string) []int {
	var pids []int
	for _, pid := range ownPids() {
		b, err := os.ReadFile("/proc/" + itoaTest(pid) + "/cmdline")
		if err == nil && NamesProfile(b, profile) {
			pids = append(pids, pid)
		}
	}
	return pids
}

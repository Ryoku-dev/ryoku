package control

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"ryoku/oni/client"
	"ryoku/oni/internal/gate/catalog"
	"ryoku/oni/internal/harness/harnesstest"
	"ryoku/oni/internal/paths"
	"ryoku/oni/wire"
)

// TestMain lets a test run this binary as control.Main with descriptors
// it chose, which is how the shell starts onid.
func TestMain(m *testing.M) {
	if os.Getenv("ONID_CONTROL_TEST_ASK") == "1" {
		// a separate process that asks for a tool approval and waits
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		c, err := client.Dial(ctx, wire.SideAgent)
		if err != nil {
			os.Exit(2)
		}
		_ = c.Call(ctx, wire.OpTool, wire.ToolArgs{Argv: []string{"exec", "/bin/true"}}, nil)
		os.Exit(0)
	}
	if role := os.Getenv(viaRole); role != "" {
		os.Exit(viaChild(role))
	}
	if role := os.Getenv(hiddenRole); role != "" {
		os.Exit(hiddenChild(role))
	}
	if os.Getenv("ONID_CONTROL_TEST_MAIN") == "1" {
		if err := Main(); err != nil {
			fmt.Fprintln(os.Stderr, "onid:", err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// home makes an isolated home with Oni on and a short runtime directory,
// since a unix socket path must stay under 108 bytes.
func home(t *testing.T, oni map[string]any) string {
	t.Helper()
	h := harnesstest.Home(t)
	run, err := os.MkdirTemp("", "r")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(run) })
	if err := os.Chmod(run, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_RUNTIME_DIR", run)
	if oni == nil {
		oni = map[string]any{}
	}
	oni["on"] = true
	harnesstest.Settings(t, h, oni)
	writeGate(t, h, nil)
	// the daemon under test runs in this test binary
	old := client.DaemonPath
	client.DaemonPath = os.Executable
	t.Cleanup(func() { client.DaemonPath = old })
	return h
}

// writeGate writes a gate.json that turns every built-in provider off and
// points the local servers at a closed port, so the Gate never leaves this
// test or reaches a model server running on the machine; custom are the
// only providers it has.
func writeGate(t *testing.T, h string, custom []catalog.Provider) {
	t.Helper()
	builtin, err := catalog.Builtin()
	if err != nil {
		t.Fatal(err)
	}
	providers := map[string]any{}
	for _, id := range builtin.IDs() {
		providers[id] = map[string]bool{"disabled": true}
	}
	closedPort := "http://127.0.0.1:1/v1"
	conf := map[string]any{
		"providers": providers,
		"local":     map[string]string{catalog.LlamaCpp: closedPort, catalog.OllamaLocal: closedPort},
		"custom":    custom,
	}
	b, err := json.Marshal(conf)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(h, "config", "ryoku", "oni", "gate.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
}

// shell is the fake desktop on the other end of the lifeline and the link.
type shell struct {
	lifeline *os.File
	link     net.Conn
	lines    chan map[string]any
}

// sendFDs writes one line with fds attached, as the shell hands over the
// Gate's listeners.
func (s *shell) sendFDs(t *testing.T, v any, fds ...int) {
	t.Helper()
	b, _ := json.Marshal(v)
	if _, _, err := s.link.(*net.UnixConn).WriteMsgUnix(append(b, '\n'), unix.UnixRights(fds...), nil); err != nil {
		t.Fatal(err)
	}
}

func (s *shell) send(t *testing.T, v any) {
	t.Helper()
	b, _ := json.Marshal(v)
	if _, err := s.link.Write(append(b, '\n')); err != nil {
		t.Fatal(err)
	}
}

// next waits for the next link line whose t is kind.
func (s *shell) next(t *testing.T, kind string) map[string]any {
	t.Helper()
	timeout := time.After(10 * time.Second)
	for {
		select {
		case line, ok := <-s.lines:
			if !ok {
				t.Fatalf("the link closed while waiting for %q", kind)
			}
			if line["t"] == kind {
				return line
			}
		case <-timeout:
			t.Fatalf("no %q line on the link", kind)
		}
	}
}

type running struct {
	shell *shell
	done  chan struct{}
	err   error
	opts  *Options
}

// wait returns Run's result, failing when it takes longer than limit.
func (r *running) wait(t *testing.T, limit time.Duration) error {
	t.Helper()
	select {
	case <-r.done:
		return r.err
	case <-time.After(limit):
		t.Fatal("the daemon did not end")
		return nil
	}
}

func (r *running) alive() bool {
	select {
	case <-r.done:
		return false
	default:
		return true
	}
}

// start runs the control role in this process with a fake shell, and
// waits until both sockets answer.
func start(t *testing.T, tune func(*Options)) *running {
	t.Helper()
	pr, pw, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	ours, theirs := fdConn(t, fds[0]), fdConn(t, fds[1])
	sh := &shell{lifeline: pw, link: ours, lines: make(chan map[string]any, 256)}
	go func() {
		defer close(sh.lines)
		sc := bufio.NewScanner(ours)
		sc.Buffer(make([]byte, 64<<10), 128<<10)
		for sc.Scan() {
			var m map[string]any
			if json.Unmarshal(sc.Bytes(), &m) == nil {
				sh.lines <- m
			}
		}
	}()
	opts := Options{Lifeline: pr, Link: theirs, Log: &testLog{t: t}, Focus: func(context.Context) (wire.WindowFocusResult, error) {
		return wire.WindowFocusResult{}, noFocus()
	}}
	if tune != nil {
		tune(&opts)
	}
	r := &running{shell: sh, done: make(chan struct{}), opts: &opts}
	go func() {
		r.err = Run(context.Background(), opts)
		close(r.done)
	}()
	t.Cleanup(func() {
		pw.Close()
		ours.Close()
		select {
		case <-r.done:
		case <-time.After(15 * time.Second):
			t.Error("the daemon did not stop after its lifeline closed")
		}
	})
	for _, side := range []wire.Side{wire.SideAgent, wire.SideAdmin} {
		path, _ := client.SocketPath(side)
		deadline := time.Now().Add(10 * time.Second)
		for {
			c, err := net.Dial("unix", path)
			if err == nil {
				c.Close()
				break
			}
			if !r.alive() || time.Now().After(deadline) {
				t.Fatalf("the %s socket never answered: %v", side, err)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	sh.next(t, "hello")
	return r
}

func fdConn(t *testing.T, fd int) net.Conn {
	t.Helper()
	f := os.NewFile(uintptr(fd), "pair")
	c, err := net.FileConn(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

type testLog struct {
	t  *testing.T
	mu sync.Mutex
	b  strings.Builder
}

func (l *testLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.b.Write(p)
	return len(p), nil
}

func (l *testLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// dial connects to one side as this test process.
func dial(t *testing.T, side wire.Side) *client.Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	c, err := client.Dial(ctx, side)
	if err != nil {
		t.Fatalf("dial %s: %v", side, err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func do(t *testing.T, c *client.Conn, op string, args, result any) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return c.Call(ctx, op, args, result)
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	if wire.CodeOf(err) != code {
		t.Fatalf("got %v, want an error with code %q", err, code)
	}
}

// fakeKeeper stands in for the keeper role: it takes the channel control
// hands it, serves kura-link.sock and records every link request.
type fakeKeeper struct {
	ch   *wire.Conn
	ln   *net.UnixListener
	done chan struct{}
	once sync.Once

	mu       sync.Mutex
	state    wire.KuraState
	seen     []*wire.Request
	handle   func(c *wire.Conn, req *wire.Request)
	replies  map[uint64]chan *wire.Reply
	nextID   uint64
	linkConn chan struct{}
}

// keepers starts fake keepers on demand and lists every one it started.
type keepers struct {
	mu     sync.Mutex
	all    []*fakeKeeper
	state  wire.KuraState
	handle func(c *wire.Conn, req *wire.Request)
}

func (ks *keepers) start(channel *os.File) (KeeperProcess, error) {
	nc, err := net.FileConn(channel)
	if err != nil {
		return nil, err
	}
	path, err := paths.KuraLinkSocket()
	if err != nil {
		return nil, err
	}
	os.Remove(path)
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	ks.mu.Lock()
	k := &fakeKeeper{ch: wire.NewConn(nc), ln: ln, done: make(chan struct{}), state: ks.state, handle: ks.handle,
		replies: map[uint64]chan *wire.Reply{}, linkConn: make(chan struct{}, 16)}
	ks.all = append(ks.all, k)
	ks.mu.Unlock()
	go k.serveLink()
	go k.readChannel()
	if err := k.publish(); err != nil {
		return nil, err
	}
	return k, nil
}

func (ks *keepers) count() int {
	ks.mu.Lock()
	defer ks.mu.Unlock()
	return len(ks.all)
}

func (ks *keepers) last() *fakeKeeper {
	ks.mu.Lock()
	defer ks.mu.Unlock()
	return ks.all[len(ks.all)-1]
}

func (k *fakeKeeper) Wait() error { <-k.done; return nil }
func (k *fakeKeeper) Pid() int    { return os.Getpid() }
func (k *fakeKeeper) Kill() error {
	k.once.Do(func() {
		k.ln.Close()
		k.ch.Close()
		close(k.done)
	})
	return nil
}

func (k *fakeKeeper) publish() error {
	k.mu.Lock()
	st := k.state
	k.mu.Unlock()
	ev, err := wire.NewEvent(0, wire.TopicKura, st)
	if err != nil {
		return err
	}
	return k.ch.WriteMessage(ev)
}

func (k *fakeKeeper) setState(st wire.KuraState) error {
	k.mu.Lock()
	k.state = st
	k.mu.Unlock()
	return k.publish()
}

// readChannel ends the fake when control closes the channel, as the real
// keeper locks and exits.
func (k *fakeKeeper) readChannel() {
	defer k.Kill()
	for {
		m, err := k.ch.ReadMessage()
		if err != nil {
			return
		}
		if r, ok := m.(*wire.Reply); ok {
			k.mu.Lock()
			w := k.replies[r.ID]
			k.mu.Unlock()
			if w != nil {
				w <- r
			}
		}
	}
}

// ask sends control a question on the channel, as the keeper does.
func (k *fakeKeeper) ask(op string, args any) (*wire.Reply, error) {
	k.mu.Lock()
	k.nextID++
	id := k.nextID
	w := make(chan *wire.Reply, 1)
	k.replies[id] = w
	k.mu.Unlock()
	req, err := wire.NewRequest(id, op, args)
	if err != nil {
		return nil, err
	}
	if err := k.ch.WriteMessage(req); err != nil {
		return nil, err
	}
	select {
	case r := <-w:
		return r, nil
	case <-time.After(10 * time.Second):
		return nil, errors.New("control did not answer")
	}
}

func (k *fakeKeeper) requests() []*wire.Request {
	k.mu.Lock()
	defer k.mu.Unlock()
	return append([]*wire.Request(nil), k.seen...)
}

func (k *fakeKeeper) serveLink() {
	for {
		nc, err := k.ln.AcceptUnix()
		if err != nil {
			return
		}
		go func() {
			defer nc.Close()
			wc := wire.NewConn(nc)
			if wc.WriteReady() != nil {
				return
			}
			select {
			case k.linkConn <- struct{}{}:
			default:
			}
			for {
				m, err := wc.ReadMessage()
				if err != nil {
					return
				}
				req, ok := m.(*wire.Request)
				if !ok {
					continue
				}
				k.mu.Lock()
				k.seen = append(k.seen, req)
				handle, st := k.handle, k.state
				k.mu.Unlock()
				if handle != nil {
					handle(wc, req)
					continue
				}
				linkDefault(wc, req, st)
			}
		}()
	}
}

// linkDefault answers a link request as an open keeper with one item.
func linkDefault(wc *wire.Conn, req *wire.Request, st wire.KuraState) {
	var result any = wire.Empty{}
	switch req.Op {
	case wire.OpLinkState, wire.OpLinkLock:
		result = st
	case wire.OpLinkNames:
		result = wire.KuraNamesResult{Items: []wire.NameEntry{{Name: "API_KEY", Kind: "key", Hosts: []string{"example.com"}, Programs: []string{}, Windows: []string{}}}}
	case wire.OpLinkScrub:
		var text wire.Text
		_ = wire.DecodeArgs(req.Args, &text)
		result = text
	}
	reply, _ := wire.NewReply(req.ID, result)
	_ = wc.WriteMessage(reply)
}

// find returns the last link request for op.
func (k *fakeKeeper) find(op string) *wire.Request {
	reqs := k.requests()
	for i := len(reqs) - 1; i >= 0; i-- {
		if reqs[i].Op == op {
			return reqs[i]
		}
	}
	return nil
}

func unixPath(t *testing.T, side wire.Side) string {
	t.Helper()
	p, err := client.SocketPath(side)
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Clean(p)
}

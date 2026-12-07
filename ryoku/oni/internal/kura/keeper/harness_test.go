package keeper

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"ryoku/oni/internal/kura/connect"
	"ryoku/oni/internal/kura/store"
	"ryoku/oni/internal/shield"
	"ryoku/oni/wire"
)

const testPassphrase = "correct horse battery staple"

// The values the fixture store holds. Every byte the keeper writes to a
// socket, a log, the prompt window or a child's argv is searched for them.
const (
	apiKey     = "sk-live-apikey-SECRET-0001"
	askKey     = "ask-key-SECRET-0002"
	looseKey   = "loose-key-SECRET-0003"
	dbPassword = "db-password-SECRET-0004"
	dbUser     = "db-user-SECRET-0005"
	unboundVar = "unbound-SECRET-0006"
	loginPass  = "login-password-SECRET-0007"
	varHosted  = "var-hosted-SECRET-0008"
	slowVar    = "slow-SECRET-0009"
	shieldVar  = "shield-SECRET-0010"
	otpSeed    = "JBSWY3DPEHPK3PXP"
	loginUser  = "ana@example.com"
	loginLabel = "Example login"
	// codeLabel is a login whose one-time codes use SHA-256, 8 digits and
	// 60 seconds; its seed is "12345678901234567890" in base32.
	codeLabel  = "Code login"
	codeSeed   = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	browserApp = "org.example.browser"
)

var secrets = []string{apiKey, askKey, looseKey, dbPassword, dbUser, unboundVar, loginPass, varHosted, slowVar, shieldVar, otpSeed, codeSeed, testPassphrase}

// fixture is built once: programs to bind and a store to copy, since every
// passphrase derivation costs real time.
var fixture struct {
	dir      string
	store    string
	show     string
	slow     string
	recovery string
}

// helperRole is set in the environment of a test binary started as the
// keeper itself.
const helperRole = "ONI_KEEPER_TEST_MAIN"

func TestMain(m *testing.M) {
	switch {
	case len(os.Args) == 3 && os.Args[1] == "fake-prompt":
		os.Exit(fakePrompt(os.Args[2]))
	case len(os.Args) > 1 && os.Args[1] == "shield-exec":
		os.Exit(shield.ExecMain(os.Args[2:]))
	case os.Getenv(hiddenRole) != "":
		os.Exit(hiddenChild(os.Getenv(hiddenRole)))
	case os.Getenv(helperRole) == "1":
		os.Exit(Main(context.Background(), Options{}))
	}
	code, err := runTests(m)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(code)
}

func runTests(m *testing.M) (int, error) {
	dir, err := os.MkdirTemp("", "kfix")
	if err != nil {
		return 0, err
	}
	defer os.RemoveAll(dir)
	fixture.dir = dir
	fixture.show = filepath.Join(dir, "show.sh")
	fixture.slow = filepath.Join(dir, "slow.sh")
	// show logs its argv to $1 and writes the variable's value to $2, since
	// a run gets no variable from its caller but terminal and locale ones
	show := "#!/bin/sh\nprintf '%s\\n' \"$0 $*\" >> \"$1\"\nprintf 'db=%s user=%s\\n' \"$DB_PASSWORD\" \"$DB_USER\"\nprintf '%s' \"$DB_PASSWORD\" > \"$2\"\n"
	slow := "#!/bin/sh\necho started\nexec sleep 30\n"
	for path, text := range map[string]string{fixture.show: show, fixture.slow: slow} {
		if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
			return 0, err
		}
	}
	fixture.store = filepath.Join(dir, "kura.db")
	if err := buildStore(fixture.store); err != nil {
		return 0, err
	}
	return m.Run(), nil
}

func hostBinding(mode store.Mode) []store.Binding {
	return []store.Binding{{Kind: store.BindHost, Mode: mode, Host: "example.com", Attach: &store.Attach{Type: store.AttachBearer}}}
}

func programBinding(program string) []store.Binding {
	return []store.Binding{{Kind: store.BindProgram, Mode: store.ModeAllow, Program: program}}
}

func buildStore(path string) error {
	v, recovery, err := store.Create(path, "", []byte(testPassphrase))
	fixture.recovery = recovery
	if err != nil {
		return err
	}
	defer v.Lock()
	if _, err := v.PutSet(store.Set{Name: "web"}); err != nil {
		return err
	}
	inputs := []store.ItemInput{
		{Kind: store.KindKey, Name: new("API_KEY"), Value: []byte(apiKey), Bindings: new(hostBinding(store.ModeAllow))},
		{Kind: store.KindKey, Name: new("ASK_KEY"), Value: []byte(askKey), Bindings: new(hostBinding(store.ModeAsk))},
		{Kind: store.KindKey, Name: new("LOOSE_KEY"), Value: []byte(looseKey)},
		{Kind: store.KindVariable, Name: new("DB_PASSWORD"), Set: new("web"), Value: []byte(dbPassword), Bindings: new(programBinding(fixture.show))},
		{Kind: store.KindVariable, Name: new("DB_USER"), Set: new("web"), Value: []byte(dbUser), Bindings: new(programBinding(fixture.show))},
		{Kind: store.KindVariable, Name: new("UNBOUND_VAR"), Value: []byte(unboundVar)},
		{Kind: store.KindVariable, Name: new("VAR_HOSTED"), Value: []byte(varHosted), Bindings: new(hostBinding(store.ModeAllow))},
		{Kind: store.KindVariable, Name: new("SLOW_VAR"), Value: []byte(slowVar), Bindings: new(programBinding(fixture.slow))},
		{Kind: store.KindLogin, Name: new(loginLabel), Username: new(loginUser), Password: []byte(loginPass),
			OTP: &store.OTPInput{Seed: otpSeed}, Bindings: new([]store.Binding{{Kind: store.BindWindow, Mode: store.ModeAsk, AppID: browserApp}})},
		{Kind: store.KindLogin, Name: new(codeLabel), Username: new(loginUser), Password: []byte(loginPass),
			OTP: &store.OTPInput{Seed: "otpauth://totp/Example:ana?secret=" + codeSeed + "&algorithm=SHA256&digits=8&period=60"}},
	}
	for _, in := range inputs {
		if _, err := v.Put(in); err != nil {
			return fmt.Errorf("fixture item: %w", err)
		}
	}
	return nil
}

// recorder keeps every byte the keeper wrote somewhere the sweep reads.
type recorder struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (r *recorder) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.buf.Write(p)
}

func (r *recorder) String() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.buf.String()
}

type recConn struct {
	net.Conn
	rec io.Writer
}

func (c recConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	if n > 0 && c.rec != nil {
		c.rec.Write(p[:n])
	}
	return n, err
}

// clock is the keeper's time, moved only by the test.
type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) Add(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

// memKeyring stands in for the login keyring.
type memKeyring struct {
	mu   sync.Mutex
	keys map[string][]byte
}

func (m *memKeyring) Store(id string, key []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.keys[id] = bytes.Clone(key)
	return nil
}

func (m *memKeyring) Lookup(id string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key, ok := m.keys[id]
	if !ok {
		return nil, store.ErrKeyringMissing
	}
	return bytes.Clone(key), nil
}

func (m *memKeyring) Clear(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.keys, id)
	return nil
}

// fakeControl answers the keeper's requests on its channel.
type fakeControl struct {
	wc *wire.Conn

	mu      sync.Mutex
	verdict string
	focus   wire.WindowFocusResult
	// focusAt, when set, answers the n-th focus question of the current
	// focus setting, counted from 1.
	focusAt   func(n int) wire.WindowFocusResult
	focusAsks int
	approvals []wire.Approval
	states    []wire.KuraState
	rawStates []string
	notices   []wire.NotifyArgs
	// swallowNotify makes the stand-in never answer a notice, like a
	// control process that hangs.
	swallowNotify bool
}

func (f *fakeControl) serve() {
	for {
		m, err := f.wc.ReadMessage()
		if err != nil {
			return
		}
		switch m := m.(type) {
		case *wire.Event:
			if m.Event == wire.TopicKura {
				var st wire.KuraState
				if wire.DecodeArgs(m.Data, &st) == nil {
					f.mu.Lock()
					f.states = append(f.states, st)
					f.rawStates = append(f.rawStates, string(m.Data))
					f.mu.Unlock()
				}
			}
		case *wire.Request:
			var result any = wire.Empty{}
			switch m.Op {
			case wire.OpSoftApprove:
				var a wire.SoftApproveArgs
				_ = wire.DecodeArgs(m.Args, &a)
				f.mu.Lock()
				f.approvals = append(f.approvals, a.Approval)
				result = wire.SoftApproveResult{Verdict: f.verdict}
				f.mu.Unlock()
			case wire.OpWindowFocus:
				f.mu.Lock()
				f.focusAsks++
				result = f.focus
				if f.focusAt != nil {
					result = f.focusAt(f.focusAsks)
				}
				f.mu.Unlock()
			case wire.OpNotify:
				var a wire.NotifyArgs
				_ = wire.DecodeArgs(m.Args, &a)
				f.mu.Lock()
				f.notices = append(f.notices, a)
				swallow := f.swallowNotify
				f.mu.Unlock()
				if swallow {
					continue
				}
			}
			reply, _ := wire.NewReply(m.ID, result)
			_ = f.wc.WriteMessage(reply)
		}
	}
}

func (f *fakeControl) setVerdict(v string) {
	f.mu.Lock()
	f.verdict = v
	f.mu.Unlock()
}

func (f *fakeControl) setFocus(focus wire.WindowFocusResult) {
	f.mu.Lock()
	f.focus, f.focusAt, f.focusAsks = focus, nil, 0
	f.mu.Unlock()
}

// setFocusSequence answers the n-th focus question with at(n).
func (f *fakeControl) setFocusSequence(at func(n int) wire.WindowFocusResult) {
	f.mu.Lock()
	f.focusAt, f.focusAsks = at, 0
	f.mu.Unlock()
}

func (f *fakeControl) approvalCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.approvals)
}

func (f *fakeControl) lastApproval() wire.Approval {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.approvals[len(f.approvals)-1]
}

func (f *fakeControl) lastState() (wire.KuraState, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.states) == 0 {
		return wire.KuraState{}, false
	}
	return f.states[len(f.states)-1], true
}

// harness is one keeper in temp directories with fakes all around it.
type harness struct {
	t       *testing.T
	k       *Keeper
	dir     string
	clock   *clock
	control *fakeControl
	ctlConn net.Conn
	keyring *memKeyring
	seen    *recorder
	log     *recorder
	cancel  context.CancelFunc
	done    chan struct{}
	server  *httptest.Server
	hits    atomic.Int32
	tracer  atomic.Int32
	// closed counts connections to the bound host the keeper closed.
	closed   atomic.Int32
	auth     atomic.Value
	prompt   string
	promptLg string
	keyArgs  string
	keyIn    string
	runArgv  string
	runOut   string
}

type harnessOption func(*config)

func withParent(pid int) harnessOption {
	return func(c *config) { c.parentPid = func() int { return pid } }
}

func newHarness(t *testing.T, opts ...harnessOption) *harness {
	t.Helper()
	dir := t.TempDir()
	runtime, err := os.MkdirTemp("", "kr")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(runtime) })
	t.Setenv("HOME", filepath.Join(dir, "home"))
	t.Setenv("XDG_RUNTIME_DIR", runtime)
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "data"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(dir, "state"))
	kuraDir := filepath.Join(dir, "data", "ryoku", "oni", "kura")
	if err := os.MkdirAll(kuraDir, 0o700); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(fixture.store)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(kuraDir, "kura.db"), raw, 0o600); err != nil {
		t.Fatal(err)
	}

	h := &harness{
		t: t, dir: dir, clock: &clock{now: time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)},
		keyring: &memKeyring{keys: map[string][]byte{}}, seen: &recorder{}, log: &recorder{},
		done:     make(chan struct{}),
		prompt:   filepath.Join(dir, "prompt.json"),
		promptLg: filepath.Join(dir, "prompt.log"),
		keyArgs:  filepath.Join(dir, "key.args"),
		keyIn:    filepath.Join(dir, "key.stdin"),
		runArgv:  filepath.Join(dir, "run.argv"),
		runOut:   filepath.Join(dir, "run.out"),
	}
	h.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.hits.Add(1)
		auth := r.Header.Get("Authorization")
		h.auth.Store(auth)
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("X-Echo", auth)
		fmt.Fprintf(w, "auth=%s body=%s", auth, body)
	}))
	t.Cleanup(h.server.Close)
	keyboard := filepath.Join(dir, "onid-keyboard")
	script := fmt.Sprintf("#!/bin/sh\nprintf '%%s\\n' \"$*\" >> %q\nif [ \"$1\" = type ]; then cat >> %q; fi\n", h.keyArgs, h.keyIn)
	if err := os.WriteFile(keyboard, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	keeperEnd := fileConn(t, fds[0]).(*net.UnixConn)
	h.ctlConn = fileConn(t, fds[1])
	h.control = &fakeControl{wc: wire.NewConn(recConn{Conn: h.ctlConn, rec: h.seen}), verdict: wire.VerdictOnce}
	go h.control.serve()

	pool := x509.NewCertPool()
	pool.AddCert(h.server.Certificate())
	cfg := config{
		control:  keeperEnd,
		self:     exe,
		prompt:   []string{exe, "fake-prompt", h.prompt},
		keyboard: keyboard,
		keyring:  h.keyring,
		log:      h.log,
		connect: connect.Options{
			Resolve: func(context.Context, string) ([]netip.Addr, error) {
				return []netip.Addr{netip.MustParseAddr("93.184.216.34")}, nil
			},
			Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
				var d net.Dialer
				conn, err := d.DialContext(ctx, network, h.server.Listener.Addr().String())
				if err != nil {
					return nil, err
				}
				return &countedConn{Conn: conn, closed: &h.closed}, nil
			},
			RootCAs: pool,
		},
		now:        h.clock.Now,
		parentPid:  os.Getpid,
		tracer:     func() int { return int(h.tracer.Load()) },
		tick:       10 * time.Millisecond,
		flushEvery: time.Hour,
	}
	for _, o := range opts {
		o(&cfg)
	}
	k, err := newKeeper(cfg)
	if err != nil {
		t.Fatal(err)
	}
	h.k = k
	ctx, cancel := context.WithCancel(context.Background())
	h.cancel = cancel
	go func() {
		if err := k.Run(ctx); err != nil {
			t.Errorf("the keeper failed: %v", err)
		}
		close(h.done)
	}()
	h.waitFor("the sockets", func() bool {
		_, err := os.Stat(filepath.Join(runtime, "onid", "kura-admin.sock"))
		return err == nil
	})
	t.Cleanup(h.stop)
	t.Cleanup(h.sweep)
	return h
}

func fileConn(t *testing.T, fd int) net.Conn {
	f := os.NewFile(uintptr(fd), "pair")
	defer f.Close()
	c, err := net.FileConn(f)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func (h *harness) stop() {
	h.cancel()
	select {
	case <-h.done:
	case <-time.After(20 * time.Second):
		h.t.Error("the keeper did not stop")
	}
	h.ctlConn.Close()
}

func (h *harness) waitFor(what string, cond func() bool) {
	h.t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			h.t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// sweep fails the test when any test value reached a place it must never
// reach, in any of the forms a scrubber looks for.
func (h *harness) sweep() {
	places := map[string]string{
		"sockets and the control channel": h.seen.String(),
		"the keeper's log":                h.log.String(),
		"the prompt window":               readFile(h.promptLg),
		"the keyboard helper's argv":      readFile(h.keyArgs),
		"a run's argv":                    readFile(h.runArgv),
	}
	for where, text := range places {
		for _, s := range append(secrets, fixture.recovery) {
			for _, form := range []string{s, base64.StdEncoding.EncodeToString([]byte(s)), base64.RawURLEncoding.EncodeToString([]byte(s)), hex.EncodeToString([]byte(s))} {
				if strings.Contains(text, form) {
					h.t.Errorf("a stored value or the passphrase reached %s", where)
				}
			}
		}
	}
}

func readFile(path string) string {
	b, _ := os.ReadFile(path)
	return string(b)
}

// setPrompt says how the next prompt window answers.
func (h *harness) setPrompt(answers ...scriptAnswer) {
	h.t.Helper()
	data, _ := json.Marshal(promptScript{Log: h.promptLg, Answers: answers})
	if err := os.WriteFile(h.prompt, data, 0o600); err != nil {
		h.t.Fatal(err)
	}
}

// prompts reads what every prompt window received, one record per window.
func (h *harness) prompts() []promptRecord {
	var out []promptRecord
	dec := json.NewDecoder(strings.NewReader(readFile(h.promptLg)))
	for {
		var r promptRecord
		if dec.Decode(&r) != nil {
			return out
		}
		out = append(out, r)
	}
}

// client is a test connection to one of the keeper's sockets.
type client struct {
	t  *testing.T
	wc *wire.Conn
	id uint64
}

var errNoReady = errors.New("the keeper closed the connection without its ready byte")

func (h *harness) dial(side wire.Side, record bool) (*client, error) {
	name := "kura-admin.sock"
	if side == wire.SideLink {
		name = "kura-link.sock"
	}
	nc, err := net.Dial("unix", filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), "onid", name))
	if err != nil {
		return nil, err
	}
	rc := recConn{Conn: nc}
	if record {
		rc.rec = h.seen
	}
	wc := wire.NewConn(rc)
	_ = wc.SetReadDeadline(time.Now().Add(5 * time.Second))
	if err := wc.ReadReady(); err != nil {
		wc.Close()
		return nil, errNoReady
	}
	_ = wc.SetReadDeadline(time.Time{})
	c := &client{t: h.t, wc: wc}
	h.t.Cleanup(func() { wc.Close() })
	return c, nil
}

func (h *harness) mustDial(side wire.Side) *client {
	h.t.Helper()
	c, err := h.dial(side, true)
	if err != nil {
		h.t.Fatal(err)
	}
	return c
}

// answer is everything a request sent back.
type answer struct {
	reply  *wire.Reply
	events []*wire.Event
	stdout []byte
	stderr []byte
}

func (a answer) code() string {
	if a.reply.OK {
		return ""
	}
	return a.reply.Error.Code
}

func (a answer) decode(t *testing.T, v any) {
	t.Helper()
	if !a.reply.OK {
		t.Fatalf("the request failed: %s: %s", a.reply.Error.Code, a.reply.Error.Message)
	}
	if err := wire.DecodeArgs(a.reply.Result, v); err != nil {
		t.Fatal(err)
	}
}

func (c *client) send(op string, args any) uint64 {
	c.t.Helper()
	c.id++
	req, err := wire.NewRequest(c.id, op, args)
	if err != nil {
		c.t.Fatal(err)
	}
	if err := c.wc.WriteMessage(req); err != nil {
		c.t.Fatal(err)
	}
	return c.id
}

// read collects frames until the reply; onOutput sees each output chunk.
func (c *client) read(onOutput func([]byte)) (answer, error) {
	var a answer
	_ = c.wc.SetReadDeadline(time.Now().Add(30 * time.Second))
	defer c.wc.SetReadDeadline(time.Time{})
	for {
		f, err := c.wc.ReadFrame()
		if err != nil {
			return a, err
		}
		switch f.Type {
		case wire.FrameOutput:
			a.stdout = append(a.stdout, f.Payload...)
			if onOutput != nil {
				onOutput(a.stdout)
			}
		case wire.FrameError:
			a.stderr = append(a.stderr, f.Payload...)
		case wire.FrameMessage:
			m, err := wire.DecodeMessage(f.Payload)
			if err != nil {
				return a, err
			}
			switch m := m.(type) {
			case *wire.Event:
				a.events = append(a.events, m)
			case *wire.Reply:
				a.reply = m
				return a, nil
			}
		}
	}
}

// call sends op, then input and its end when input is not nil, and reads
// to the reply.
func (c *client) call(op string, args any, input []byte) answer {
	c.t.Helper()
	c.send(op, args)
	if input != nil {
		if len(input) > 0 {
			if err := c.wc.WriteChunk(wire.FrameInput, input); err != nil {
				c.t.Fatal(err)
			}
		}
		if err := c.wc.WriteChunk(wire.FrameInputEnd, nil); err != nil {
			c.t.Fatal(err)
		}
	}
	a, err := c.read(nil)
	if err != nil {
		c.t.Fatalf("%s: %v", op, err)
	}
	return a
}

// requester is the harness session every use names.
func requester(session string) wire.Requester {
	return wire.Requester{Session: session, Harness: "claude", Exe: "/usr/bin/claude", Pid: 4242}
}

func (h *harness) httpUse(link *client, item, role, session string) answer {
	h.t.Helper()
	return link.call(wire.OpLinkUseHTTP, wire.LinkUseHTTPArgs{
		Item: item, Method: "GET", URL: "https://example.com/v1/echo", Role: role, Requester: requester(session),
	}, nil)
}

// unlock opens Kura on an admin connection and returns it, proven.
func (h *harness) unlock() *client {
	h.t.Helper()
	admin := h.mustDial(wire.SideKuraAdmin)
	if a := admin.call(wire.OpKuraUnlock, wire.KuraUnlockArgs{Passphrase: testPassphrase}, nil); a.code() != "" {
		h.t.Fatalf("unlock failed: %s", a.reply.Error.Message)
	}
	return admin
}

func (h *harness) item(admin *client, name string) wire.Item {
	h.t.Helper()
	var items wire.KuraItemsResult
	admin.call(wire.OpKuraItems, wire.KuraItemsArgs{}, nil).decode(h.t, &items)
	for _, it := range items.Items {
		if it.Name == name {
			return it
		}
	}
	h.t.Fatalf("no item %s", name)
	return wire.Item{}
}

func (h *harness) events(admin *client) []wire.KuraEvent {
	h.t.Helper()
	var res wire.KuraEventsResult
	admin.call(wire.OpKuraEvents, wire.EventsArgs{}, nil).decode(h.t, &res)
	return res.Events
}

func otpKey(t *testing.T) []byte {
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(otpSeed)
	if err != nil {
		t.Fatal(err)
	}
	return key
}
